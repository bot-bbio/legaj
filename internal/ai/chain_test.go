package ai_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/ai"
	"github.com/bot-bbio/legaj/internal/apperr"
)

// The model names are test data: the chain only ever gets them from Order.
const (
	modelA = "model-a"
	modelB = "model-b"
	modelC = "model-c"
)

// quota is a rate-limit cause that says which quota ran out, as an
// adapter's does.
type quota struct {
	daily bool
	delay time.Duration
}

func (q quota) Error() string                { return "quota" }
func (q quota) Quota() (bool, time.Duration) { return q.daily, q.delay }
func rateLimited(daily bool, delay time.Duration) error {
	return apperr.Wrap(quota{daily, delay}, apperr.CodeAIRateLimited, "rate limited")
}

var (
	errGone     = apperr.New(apperr.CodeAIModelGone, "The selected Gemini model isn't available.")
	errRejected = apperr.New(apperr.CodeAIRequestRejected, "Gemini couldn't accept LeGaJ's request.")
)

// models answers per model: each model's queue of errors, nil meaning a
// success. A model with an empty queue succeeds.
type models struct {
	mu      sync.Mutex
	replies map[string][]error
	calls   []string
	// onCall, when set, runs during each call (to cancel it mid-way).
	onCall func()
}

func (m *models) Generate(_ context.Context, req ai.Request) (ai.Response, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.onCall != nil {
		m.onCall()
	}
	m.calls = append(m.calls, req.Model)
	if q := m.replies[req.Model]; len(q) > 0 {
		m.replies[req.Model] = q[1:]
		if q[0] != nil {
			return ai.Response{}, q[0]
		}
	}
	return ai.Response{Text: "from " + req.Model}, nil
}

func (m *models) called() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.calls)
}

type chainHarness struct {
	models *models
	now    time.Time
	order  []string
	gone   []string
	chain  *ai.Chain
}

func newChain(t *testing.T, order []string, replies map[string][]error) *chainHarness {
	t.Helper()
	h := &chainHarness{
		models: &models{replies: replies},
		now:    time.Date(2026, 12, 21, 23, 0, 0, 0, time.UTC), // 3 PM in Los Angeles
		order:  order,
	}
	h.chain = ai.NewChain(ai.ChainConfig{
		Provider: h.models,
		Order:    func(context.Context) []string { return slices.Clone(h.order) },
		Gone:     func(_ context.Context, model string) { h.gone = append(h.gone, model) },
		Now:      func() time.Time { return h.now },
	})
	return h
}

func (h *chainHarness) generate(t *testing.T) (ai.Response, error) {
	t.Helper()
	return h.chain.Generate(context.Background(), ai.Request{Parts: []ai.Part{ai.Text("hi")}})
}

// TestR68_QuotaMovesToTheNextModelAtOnce: a 429 sends the request on to the
// next model, with no wait and no second try on the exhausted one; the
// answer says which model wrote it.
func TestR68_QuotaMovesToTheNextModelAtOnce(t *testing.T) {
	h := newChain(t, []string{modelA, modelB}, map[string][]error{modelA: {rateLimited(false, 38*time.Second)}})
	resp, err := h.generate(t)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Model != modelB || resp.Text != "from "+modelB {
		t.Fatalf("response = %+v, want model-b's", resp)
	}
	if got := h.models.called(); !slices.Equal(got, []string{modelA, modelB}) {
		t.Fatalf("calls = %v", got)
	}
}

// TestR68_ExhaustedModelRests: the model that ran out is skipped for the
// server's delay, then tried again.
func TestR68_ExhaustedModelRests(t *testing.T) {
	h := newChain(t, []string{modelA, modelB}, map[string][]error{modelA: {rateLimited(false, 38*time.Second)}})
	start := h.now
	if _, err := h.generate(t); err != nil {
		t.Fatal(err)
	}
	h.now = start.Add(37 * time.Second)
	if resp, _ := h.generate(t); resp.Model != modelB {
		t.Fatalf("within the rest: answered by %q, want model-b", resp.Model)
	}
	h.now = start.Add(38 * time.Second)
	if resp, _ := h.generate(t); resp.Model != modelA {
		t.Fatalf("after the rest: answered by %q, want model-a again", resp.Model)
	}
	if got := h.models.called(); !slices.Equal(got, []string{modelA, modelB, modelB, modelA}) {
		t.Fatalf("calls = %v", got)
	}
}

// TestR68_NoDelayRestsAMinute: a quota error that names no delay rests
// the model for 60 s.
func TestR68_NoDelayRestsAMinute(t *testing.T) {
	h := newChain(t, []string{modelA, modelB}, map[string][]error{modelA: {rateLimited(false, 0)}})
	start := h.now
	_, _ = h.generate(t)
	h.now = start.Add(59 * time.Second)
	if resp, _ := h.generate(t); resp.Model != modelB {
		t.Fatalf("at 59 s: answered by %q, want model-b", resp.Model)
	}
	h.now = start.Add(60 * time.Second)
	if resp, _ := h.generate(t); resp.Model != modelA {
		t.Fatalf("at 60 s: answered by %q, want model-a", resp.Model)
	}
}

// TestR68_DailyQuotaRestsUntilMidnightPacific: a daily quota resets at
// midnight in Los Angeles, whatever delay the error suggests, on the days
// the clocks change too.
func TestR68_DailyQuotaRestsUntilMidnightPacific(t *testing.T) {
	cases := []struct {
		name       string
		now, reset time.Time
	}{
		{"winter", time.Date(2026, 12, 21, 23, 0, 0, 0, time.UTC), time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC)},
		{"summer", time.Date(2026, 7, 1, 18, 0, 0, 0, time.UTC), time.Date(2026, 7, 2, 7, 0, 0, 0, time.UTC)},
		{"just after midnight", time.Date(2026, 12, 22, 8, 0, 1, 0, time.UTC), time.Date(2026, 12, 23, 8, 0, 0, 0, time.UTC)},
		// 2026-03-08: clocks go forward at 2 AM, so the next midnight is PDT.
		{"the day clocks go forward", time.Date(2026, 3, 8, 20, 0, 0, 0, time.UTC), time.Date(2026, 3, 9, 7, 0, 0, 0, time.UTC)},
		{"the night before they go forward", time.Date(2026, 3, 8, 6, 0, 0, 0, time.UTC), time.Date(2026, 3, 8, 8, 0, 0, 0, time.UTC)},
		// 2026-11-01: clocks go back at 2 AM, so the next midnight is PST.
		{"the day clocks go back", time.Date(2026, 11, 1, 20, 0, 0, 0, time.UTC), time.Date(2026, 11, 2, 8, 0, 0, 0, time.UTC)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := newChain(t, []string{modelA, modelB}, map[string][]error{modelA: {rateLimited(true, 41*time.Second)}})
			h.now = c.now
			_, _ = h.generate(t)
			h.now = c.reset.Add(-time.Second)
			if resp, _ := h.generate(t); resp.Model != modelB {
				t.Fatalf("a second before %s: answered by %q, want model-b", c.reset, resp.Model)
			}
			h.now = c.reset
			if resp, _ := h.generate(t); resp.Model != modelA {
				t.Fatalf("at %s: answered by %q, want model-a", c.reset, resp.Model)
			}
		})
	}
}

// TestR68_GoneModelIsDroppedOnce: a 404 moves on, reports the model once
// (the caller drops it from the list and tells the user), and the model
// isn't tried again.
func TestR68_GoneModelIsDroppedOnce(t *testing.T) {
	h := newChain(t, []string{modelA, modelB}, map[string][]error{modelA: {errGone, errGone}})
	for range 2 {
		if resp, err := h.generate(t); err != nil || resp.Model != modelB {
			t.Fatalf("response %+v, err %v: want model-b's", resp, err)
		}
	}
	if !slices.Equal(h.gone, []string{modelA}) {
		t.Fatalf("gone = %v, want model-a once", h.gone)
	}
	if got := h.models.called(); !slices.Equal(got, []string{modelA, modelB, modelB}) {
		t.Fatalf("calls = %v: a gone model was tried again", got)
	}
}

// TestR68_OtherErrorsNeverSwitch: only quota and a missing model move on. A
// 400 above all must not, or another model would hide LeGaJ's bug (D42).
func TestR68_OtherErrorsNeverSwitch(t *testing.T) {
	for name, err := range map[string]error{
		"request rejected (400)": errRejected,
		"key rejected":           apperr.New(apperr.CodeAIKeyRejected, "key"),
		"no key":                 apperr.New(apperr.CodeAIKeyMissing, "no key"),
		"billing":                apperr.New(apperr.CodeAIBilling, "billing"),
		"unavailable":            apperr.New(apperr.CodeAIUnavailable, "busy"),
		"invalid output":         apperr.New(apperr.CodeAIInvalidOutput, "format"),
		"plain error":            errors.New("boom"),
	} {
		t.Run(name, func(t *testing.T) {
			h := newChain(t, []string{modelA, modelB}, map[string][]error{modelA: {err}})
			if _, got := h.generate(t); !errors.Is(got, err) {
				t.Fatalf("err = %v, want %v back unchanged", got, err)
			}
			if got := h.models.called(); !slices.Equal(got, []string{modelA}) {
				t.Fatalf("calls = %v: switched models", got)
			}
		})
	}
}

// TestR68_AllExhaustedNamesTheEarliestReset: when every model is out of
// quota, the error says when the first one is back, in local time.
func TestR68_AllExhaustedNamesTheEarliestReset(t *testing.T) {
	local := time.FixedZone("test", -5*3600)
	cases := []struct {
		name    string
		now     time.Time
		replies map[string][]error
		want    string
	}{
		{"today", time.Date(2026, 12, 21, 14, 30, 0, 0, local), map[string][]error{
			modelA: {rateLimited(true, 0)}, modelB: {rateLimited(false, 30*time.Minute)},
		}, "Every Gemini model LeGaJ can use has reached its limit. The first one is available again at 3:00 PM."},
		{"tomorrow", time.Date(2026, 12, 21, 23, 30, 0, 0, local), map[string][]error{
			modelA: {rateLimited(true, 0)}, modelB: {rateLimited(true, 0)},
		}, "Every Gemini model LeGaJ can use has reached its limit. The first one is available again tomorrow at 3:00 AM."},
		{"within a minute", time.Date(2026, 12, 21, 14, 30, 0, 0, local), map[string][]error{
			modelA: {rateLimited(false, 20*time.Second)}, modelB: {rateLimited(true, 0)},
		}, "Every Gemini model LeGaJ can use has reached its limit. The first one is available again in about a minute."},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := newChain(t, []string{modelA, modelB}, c.replies)
			h.now = c.now
			_, err := h.generate(t)
			if apperr.CodeOf(err) != apperr.CodeAIRateLimited || err.Error() != c.want {
				t.Fatalf("got %q %q\nwant %q", apperr.CodeOf(err), err, c.want)
			}
			// While all rest, nothing is sent at all.
			before := len(h.models.called())
			if _, err := h.generate(t); apperr.CodeOf(err) != apperr.CodeAIRateLimited {
				t.Fatalf("second call: %v", err)
			}
			if after := len(h.models.called()); after != before {
				t.Fatal("a resting model was called")
			}
		})
	}
}

// TestR68_RequestModelGoesFirst: a request that names a model tries it
// first, then the order, without trying it twice.
func TestR68_RequestModelGoesFirst(t *testing.T) {
	h := newChain(t, []string{modelA, modelB, modelC}, map[string][]error{
		modelB: {rateLimited(false, 0)}, modelA: {rateLimited(false, 0)},
	})
	resp, err := h.chain.Generate(context.Background(), ai.Request{Model: modelB})
	if err != nil {
		t.Fatal(err)
	}
	if got := h.models.called(); !slices.Equal(got, []string{modelB, modelA, modelC}) || resp.Model != modelC {
		t.Fatalf("calls = %v, answered by %q", got, resp.Model)
	}
}

// TestR68_AllGoneReturnsTheLastError: if every model is gone there's no
// reset to name; the provider's own message stands.
func TestR68_AllGoneReturnsTheLastError(t *testing.T) {
	h := newChain(t, []string{modelA, modelB}, map[string][]error{modelA: {errGone}, modelB: {errGone}})
	if _, err := h.generate(t); !errors.Is(err, errGone) {
		t.Fatalf("err = %v, want the 404's", err)
	}
}

// TestR68_CancelledRequestRestsNothing: a cancelled call returns at once
// and blames no model.
func TestR68_CancelledRequestRestsNothing(t *testing.T) {
	h := newChain(t, []string{modelA, modelB}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := h.chain.Generate(ctx, ai.Request{}); err == nil {
		t.Fatal("a cancelled call succeeded")
	}
	if got := h.models.called(); len(got) != 0 {
		t.Fatalf("calls = %v after cancellation", got)
	}
}

// TestR68_CancelledMidCallRestsNothing: a request cancelled while Gemini
// is answering ends there, whatever the answer was. The model isn't rested
// for it, and the next model isn't tried.
func TestR68_CancelledMidCallRestsNothing(t *testing.T) {
	h := newChain(t, []string{modelA, modelB}, map[string][]error{modelA: {rateLimited(false, 0)}})
	ctx, cancel := context.WithCancel(context.Background())
	h.models.onCall = cancel
	if _, err := h.chain.Generate(ctx, ai.Request{}); err == nil {
		t.Fatal("a call cancelled mid-way succeeded")
	}
	if got := h.models.called(); !slices.Equal(got, []string{modelA}) {
		t.Fatalf("calls = %v, want only %s: a cancelled request tried the next model", got, modelA)
	}
	h.models.onCall = nil
	resp, err := h.chain.Generate(context.Background(), ai.Request{})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Model != modelA {
		t.Fatalf("next request answered by %s, want %s: the cancelled call rested it", resp.Model, modelA)
	}
}

// TestR68_ChainIsSafeForConcurrentUse: two generations run at once (R23).
func TestR68_ChainIsSafeForConcurrentUse(t *testing.T) {
	h := newChain(t, []string{modelA, modelB}, map[string][]error{modelA: {rateLimited(false, 0), errGone}})
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() { _, _ = h.chain.Generate(context.Background(), ai.Request{}) })
	}
	wg.Wait()
}

// bothGone answers modelA with a 404 only once two calls to it are in
// flight, so both requests learn it's gone before either has dropped it.
type bothGone struct{ inFlight sync.WaitGroup }

func (b *bothGone) Generate(_ context.Context, req ai.Request) (ai.Response, error) {
	if req.Model == modelA {
		b.inFlight.Done()
		b.inFlight.Wait()
		return ai.Response{}, errGone
	}
	return ai.Response{Text: "from " + req.Model}, nil
}

// TestR68_GoneIsToldOnceForConcurrentRequests: two requests that both hit
// the 404 drop the model once, so the user is told once.
func TestR68_GoneIsToldOnceForConcurrentRequests(t *testing.T) {
	p := &bothGone{}
	p.inFlight.Add(2)
	var mu sync.Mutex
	var told []string
	chain := ai.NewChain(ai.ChainConfig{
		Provider: p,
		Order:    func(context.Context) []string { return []string{modelA, modelB} },
		Gone: func(_ context.Context, model string) {
			mu.Lock()
			defer mu.Unlock()
			told = append(told, model)
		},
		Now: time.Now,
	})
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			if resp, err := chain.Generate(context.Background(), ai.Request{}); err != nil || resp.Model != modelB {
				t.Errorf("got %q, %v; want an answer from %s", resp.Model, err, modelB)
			}
		})
	}
	wg.Wait()
	if !slices.Equal(told, []string{modelA}) {
		t.Fatalf("told about %v, want %s once", told, modelA)
	}
}
