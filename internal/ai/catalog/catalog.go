// Package catalog keeps the models LeGaJ may use and decides which to try
// first (R67). It caches the provider's model list in app_meta for 24 hours;
// the last good list is also the offline fallback, and the built-in seed is
// used only when nothing was ever listed. It never names a model itself: the
// seed, the shipped default and the eligibility rule come from the caller.
package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/bot-bbio/legaj/internal/ai"
)

const (
	// MetaKey is the app_meta key holding the cached list.
	MetaKey = "ai_models"
	// GoneKey holds the models the provider stopped offering that the user
	// hasn't been told about yet (R68).
	GoneKey = "ai_models_gone"
	// TTL is how long a listed model set is trusted before it's listed again.
	TTL = 24 * time.Hour
	// MaxModels bounds the cached list; the listing is untrusted input.
	MaxModels = 50
	// MaxDisplayName caps a display name, in runes (the listing's own cap).
	MaxDisplayName = 80
)

// Meta reads and writes small app state (store.DB implements it).
type Meta interface {
	GetMeta(ctx context.Context, key string) (string, bool, error)
	SetMeta(ctx context.Context, key, value string) error
}

// Config wires a Catalog.
type Config struct {
	// Meta stores the cached list.
	Meta Meta
	// Lister lists the models the key can use, already filtered and in
	// Automatic order. Nil when the provider can't list: the cache or the
	// seed is all there is.
	Lister ai.ModelLister
	// Seed is the built-in list, used only when nothing was ever listed.
	// It must not be empty.
	Seed []string
	// Valid is the eligibility rule; listed and cached IDs must pass it.
	Valid func(id string) bool
	// SafeID accepts any well-formed model ID, for the notice of a model
	// that went away: the Settings model may be outside Valid (D64). Nil
	// means Valid.
	SafeID func(id string) bool
	// Choices returns Settings › Models (R67): the user's own order with
	// on/off toggles, IDs the caller has already checked are eligible. Nil
	// or empty means Automatic (D65).
	Choices func(ctx context.Context) []Choice
	// Now is the clock.
	Now func() time.Time
	// Log receives cache problems; nil discards them.
	Log *slog.Logger
}

// Choice is one model in the user's own order (R67).
type Choice struct {
	ID string
	On bool
}

// Catalog is safe for concurrent use: Order runs on every AI call while a
// refresh may be writing.
type Catalog struct {
	cfg Config

	mu     sync.Mutex
	loaded bool
	list   cached // valid entries only
	key    int    // counts Resets: a listing begun under another key is dropped
}

// cached is the app_meta value.
type cached struct {
	ListedAt time.Time      `json:"listedAt"`
	Models   []ai.ModelInfo `json:"models"`
}

var errEmptyListing = errors.New("catalog: the listing returned no model LeGaJ can use")

// New returns a Catalog. It reads nothing until first used.
func New(cfg Config) *Catalog {
	if len(cfg.Seed) == 0 {
		panic("catalog: Config.Seed is empty")
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	if cfg.SafeID == nil {
		cfg.SafeID = cfg.Valid
	}
	return &Catalog{cfg: cfg}
}

// Models returns the last good list in Automatic order, or the seed when
// nothing was ever listed. It never calls the network.
func (c *Catalog) Models(ctx context.Context) []ai.ModelInfo {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load(ctx)
	if len(c.list.Models) == 0 {
		out := make([]ai.ModelInfo, len(c.cfg.Seed))
		for i, id := range c.cfg.Seed {
			out[i] = ai.ModelInfo{ID: id, DisplayName: id}
		}
		return out
	}
	return slices.Clone(c.list.Models)
}

// Order returns the model IDs to try, best first; it's never empty.
// With no choice it's the Automatic order. With the user's own order
// (R67), the models turned on come first, in that order, while they're in
// the current list (D65); a listed model the order doesn't name yet (a new
// one) follows, in Automatic order; a model turned off is never tried.
// When nothing is left, Automatic order is used: every chosen model went
// away, which the gone-models notice tells the user (R68).
func (c *Catalog) Order(ctx context.Context) []string {
	models := c.Models(ctx)
	auto := make([]string, 0, len(models))
	listed := make(map[string]bool, len(models))
	for _, m := range models {
		auto = append(auto, m.ID)
		listed[m.ID] = true
	}
	choices := c.cfg.Choices(ctx)
	if len(choices) == 0 {
		return auto
	}
	named := make(map[string]bool, len(choices))
	order := make([]string, 0, len(auto))
	for _, ch := range choices {
		if named[ch.ID] {
			continue
		}
		named[ch.ID] = true
		if ch.On && listed[ch.ID] {
			order = append(order, ch.ID)
		}
	}
	for _, id := range auto {
		if !named[id] {
			order = append(order, id)
		}
	}
	if len(order) == 0 {
		return auto
	}
	return order
}

// RefreshIfStale lists the models when the cached list is missing, older
// than TTL or stamped in the future. A failed or empty listing keeps the
// last good list and returns the error; the list stays stale, so the next
// call tries again. A model turned on in the user's own order that the
// last list had and the new one doesn't goes on the gone notice (D65).
func (c *Catalog) RefreshIfStale(ctx context.Context) error {
	if c.cfg.Lister == nil {
		return nil
	}
	key, stale := c.staleUnder(ctx)
	if !stale {
		return nil
	}
	listed, err := c.cfg.Lister.ListModels(ctx)
	if err != nil {
		return err
	}
	fresh := cached{ListedAt: c.cfg.Now().UTC(), Models: c.clean(listed)}
	if len(fresh.Models) == 0 {
		return errEmptyListing
	}
	raw, err := json.Marshal(fresh)
	if err != nil {
		return err
	}
	choices := c.cfg.Choices(ctx) // before the lock: it reads Settings
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.key != key {
		return nil // the old key's models: the list is due again for the new one
	}
	c.load(ctx)
	before := c.list.Models
	if err := c.cfg.Meta.SetMeta(ctx, MetaKey, string(raw)); err != nil {
		return err
	}
	c.list, c.loaded = fresh, true
	var dropped []string
	for _, ch := range choices {
		if ch.On && hasModel(before, ch.ID) && !hasModel(fresh.Models, ch.ID) {
			dropped = append(dropped, ch.ID)
		}
	}
	return c.addGone(ctx, dropped...)
}

func hasModel(models []ai.ModelInfo, id string) bool {
	return slices.ContainsFunc(models, func(m ai.ModelInfo) bool { return m.ID == id })
}

// Reset forgets the list for a new key, whose models may differ: it's due
// for a listing at once, and until then Models is the seed. The next list
// isn't compared with the old key's, so nothing on it is announced as
// gone, and a listing under way is dropped (G3-S1A-4).
func (c *Catalog) Reset(ctx context.Context) error {
	raw, err := json.Marshal(cached{})
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.key++
	c.list, c.loaded = cached{}, true // this session lists again even if the write fails
	return c.cfg.Meta.SetMeta(ctx, MetaKey, string(raw))
}

// Forget drops a model the provider no longer offers (a 404, R68). It
// leaves the list, on disk too; the list is due for a new listing at once;
// and the model is kept for the user's notice until DismissGone.
func (c *Catalog) Forget(ctx context.Context, id string) error {
	if !c.cfg.SafeID(id) {
		return errors.New("catalog: not a model ID")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load(ctx)
	// A zero ListedAt makes the list stale, so the next refresh lists again.
	next := cached{Models: slices.DeleteFunc(slices.Clone(c.list.Models), func(m ai.ModelInfo) bool { return m.ID == id })}
	raw, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err := c.cfg.Meta.SetMeta(ctx, MetaKey, string(raw)); err != nil {
		return err
	}
	c.list, c.loaded = next, true
	return c.addGone(ctx, id)
}

// addGone puts ids on the gone notice, each once. Callers hold c.mu.
func (c *Catalog) addGone(ctx context.Context, ids ...string) error {
	gone := c.gone(ctx)
	n := len(gone)
	for _, id := range ids {
		if !slices.Contains(gone, id) {
			gone = append(gone, id)
		}
	}
	if len(gone) == n {
		return nil
	}
	raw, err := json.Marshal(gone)
	if err != nil {
		return err
	}
	return c.cfg.Meta.SetMeta(ctx, GoneKey, string(raw))
}

// Gone returns the models that went away since the user last dismissed
// the notice, oldest first.
func (c *Catalog) Gone(ctx context.Context) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.gone(ctx)
}

// DismissGone clears the notice: the user has been told.
func (c *Catalog) DismissGone(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cfg.Meta.SetMeta(ctx, GoneKey, "[]")
}

// gone reads the notice, checking each entry again: it's shown in the UI.
// Callers hold c.mu.
func (c *Catalog) gone(ctx context.Context) []string {
	raw, ok, err := c.cfg.Meta.GetMeta(ctx, GoneKey)
	if err != nil {
		c.cfg.Log.Warn("gone-model notice unreadable", "err", err)
		return nil
	}
	if !ok {
		return nil
	}
	var entries []json.RawMessage
	if err := json.Unmarshal([]byte(raw), &entries); err != nil {
		c.cfg.Log.Warn("gone-model notice is not valid JSON; ignoring it", "err", err)
		return nil
	}
	var out []string
	for _, e := range entries {
		var id string
		if json.Unmarshal(e, &id) == nil && c.cfg.SafeID(id) && !slices.Contains(out, id) && len(out) < MaxModels {
			out = append(out, id)
		}
	}
	return out
}

// staleUnder reports whether the list is due, and the Reset count it was
// judged under.
func (c *Catalog) staleUnder(ctx context.Context) (key int, stale bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load(ctx)
	now := c.cfg.Now()
	at := c.list.ListedAt // a missing stamp is year 1: always older than TTL
	return c.key, len(c.list.Models) == 0 || at.After(now) || now.Sub(at) >= TTL
}

// load reads the cache once. Every entry is checked again on the way back
// in: app_meta is a file on disk, and a bad entry must never reach a request.
// Callers hold c.mu.
func (c *Catalog) load(ctx context.Context) {
	if c.loaded {
		return
	}
	raw, ok, err := c.cfg.Meta.GetMeta(ctx, MetaKey)
	if err != nil {
		c.cfg.Log.Warn("model list cache unreadable", "err", err)
		return // try again next time
	}
	c.loaded = true
	if !ok {
		return
	}
	var stored cached
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		c.cfg.Log.Warn("model list cache is not valid JSON; ignoring it", "err", err)
		return
	}
	stored.Models = c.clean(stored.Models)
	c.list = stored
}

// clean keeps eligible, distinct IDs, at most MaxModels, in their order.
func (c *Catalog) clean(models []ai.ModelInfo) []ai.ModelInfo {
	out := make([]ai.ModelInfo, 0, min(len(models), MaxModels))
	seen := map[string]bool{}
	for _, m := range models {
		if len(out) == MaxModels {
			break
		}
		if seen[m.ID] || !c.cfg.Valid(m.ID) {
			continue
		}
		seen[m.ID] = true
		m.DisplayName = displayName(m.DisplayName, m.ID)
		out = append(out, m)
	}
	return out
}

// displayName keeps a name short and printable, falling back to the ID. The
// listing already does this; it's done again for names read back from disk.
func displayName(name, id string) string {
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp) {
			return -1
		}
		return r
	}, name))
	if name == "" {
		return id
	}
	if utf8.RuneCountInString(name) > MaxDisplayName {
		name = string([]rune(name)[:MaxDisplayName])
	}
	return name
}
