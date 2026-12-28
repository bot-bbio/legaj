package ai

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"
	_ "time/tzdata" // America/Los_Angeles on machines without Go installed

	"github.com/bot-bbio/legaj/internal/apperr"
)

// DefaultRest is how long a model rests after a quota error that names no
// delay (R68).
const DefaultRest = 60 * time.Second

// pacific is where Gemini's daily quotas reset, at midnight.
var pacific = func() *time.Location {
	loc, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		return time.FixedZone("PST", -8*60*60) // unreachable with tzdata embedded
	}
	return loc
}()

// ChainConfig wires a Chain.
type ChainConfig struct {
	// Provider makes each call, one model at a time.
	Provider Provider
	// Order returns the models to try, best first.
	Order func(ctx context.Context) []string
	// Gone hears once about each model the provider no longer offers (a
	// 404), so it can be dropped from the list and the user told. May be nil.
	Gone func(ctx context.Context, model string)
	// Now is the clock.
	Now func() time.Time
	// Log records model switches; nil discards them.
	Log *slog.Logger
}

// Chain is a Provider that tries models in turn (R68, D42). A model that
// runs out of quota rests, and the request moves to the next one at once;
// a model the provider no longer offers is dropped. Every other error comes
// back as it is: a 400 above all must not switch models, or another model
// would only hide LeGaJ's bug. It's safe for concurrent use.
type Chain struct {
	cfg ChainConfig

	mu      sync.Mutex
	resting map[string]time.Time // model → when it may be tried again
	gone    map[string]bool
}

var _ Provider = (*Chain)(nil)

// NewChain returns a Chain over cfg.Provider.
func NewChain(cfg ChainConfig) *Chain {
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	return &Chain{cfg: cfg, resting: map[string]time.Time{}, gone: map[string]bool{}}
}

// Generate sends req to the first model that isn't resting or gone:
// req.Model when it's set, then the Order. The response's Model names the
// one that answered.
func (c *Chain) Generate(ctx context.Context, req Request) (Response, error) {
	var lastErr error
	var earliest time.Time
	for _, model := range c.candidates(ctx, req.Model) {
		if err := ctx.Err(); err != nil {
			return Response{}, apperr.Wrap(err, apperr.CodeAIUnavailable, "The Gemini request was cancelled.")
		}
		if c.isGone(model) {
			continue
		}
		if until, ok := c.restingUntil(model); ok {
			earliest = earlier(earliest, until)
			continue
		}
		r := req
		r.Model = model
		resp, err := c.cfg.Provider.Generate(ctx, r)
		switch {
		case err == nil:
			if resp.Model == "" {
				resp.Model = model
			}
			return resp, nil
		case ctx.Err() != nil:
			return Response{}, err // cancelled during the call: no model is to blame
		case apperr.CodeOf(err) == apperr.CodeAIRateLimited:
			earliest = earlier(earliest, c.rest(model, err))
			lastErr = err
		case apperr.CodeOf(err) == apperr.CodeAIModelGone:
			c.drop(ctx, model)
			lastErr = err
		default:
			return Response{}, err
		}
	}
	switch {
	case !earliest.IsZero():
		return Response{}, exhausted(earliest, c.cfg.Now())
	case lastErr != nil:
		return Response{}, lastErr
	default: // every model was dropped earlier
		return Response{}, apperr.New(apperr.CodeAIModelGone, "None of the Gemini models LeGaJ can use is available right now. Try again later.")
	}
}

// candidates is first, when set, then the order without it.
func (c *Chain) candidates(ctx context.Context, first string) []string {
	order := c.cfg.Order(ctx)
	if first == "" {
		return order
	}
	order = slices.DeleteFunc(order, func(m string) bool { return m == first })
	return append([]string{first}, order...)
}

func (c *Chain) isGone(model string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.gone[model]
}

// restingUntil reports when a resting model may be tried again; a rest
// that has ended is forgotten.
func (c *Chain) restingUntil(model string) (time.Time, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	until, ok := c.resting[model]
	if ok && !c.cfg.Now().Before(until) {
		delete(c.resting, model)
		return time.Time{}, false
	}
	return until, ok
}

// rest puts model to rest after a quota error: a daily quota until the
// next midnight Pacific, whatever delay the error suggests; otherwise the
// provider's delay, or DefaultRest.
func (c *Chain) rest(model string, err error) time.Time {
	now := c.cfg.Now()
	until := now.Add(DefaultRest)
	daily := false
	var q QuotaReset
	if errors.As(err, &q) {
		var delay time.Duration
		daily, delay = q.Quota()
		switch {
		case daily:
			until = nextMidnightPacific(now)
		case delay > 0:
			until = now.Add(delay)
		}
	}
	c.mu.Lock()
	if prev, ok := c.resting[model]; !ok || until.After(prev) {
		c.resting[model] = until
	}
	c.mu.Unlock()
	c.cfg.Log.Info("model out of quota; trying the next", "model", model, "daily", daily, "until", until.UTC().Format(time.RFC3339))
	return until
}

// drop marks model gone and tells cfg.Gone, once per model.
func (c *Chain) drop(ctx context.Context, model string) {
	c.mu.Lock()
	first := !c.gone[model]
	c.gone[model] = true
	c.mu.Unlock()
	if !first {
		return
	}
	c.cfg.Log.Warn("model no longer offered; dropped", "model", model)
	if c.cfg.Gone != nil {
		c.cfg.Gone(ctx, model)
	}
}

func nextMidnightPacific(now time.Time) time.Time {
	y, m, d := now.In(pacific).Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, pacific) // time.Date normalizes the day and the DST offset
}

func earlier(a, b time.Time) time.Time {
	if a.IsZero() || b.Before(a) {
		return b
	}
	return a
}

// exhausted is the error when every model is resting: it names when the
// first one is back, in the user's time zone (R63, R68).
func exhausted(at, now time.Time) error {
	return apperr.New(apperr.CodeAIRateLimited, "Every Gemini model LeGaJ can use has reached its limit. The first one is available again "+when(at, now)+".")
}

func when(at, now time.Time) string {
	if at.Sub(now) < 2*time.Minute {
		return "in about a minute"
	}
	at = at.In(now.Location())
	clock := at.Format("3:04 PM")
	switch {
	case sameDay(at, now):
		return "at " + clock
	case sameDay(at, now.AddDate(0, 0, 1)):
		return "tomorrow at " + clock
	default:
		return at.Format("Jan 2") + " at " + clock
	}
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}
