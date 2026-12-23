package catalog_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/ai"
	"github.com/bot-bbio/legaj/internal/ai/catalog"
	"github.com/bot-bbio/legaj/internal/testenv"
)

func TestMain(m *testing.M) { testenv.Main(m) }

var ctx = context.Background()

// The IDs below are test data: the catalog never names a model itself, it
// gets its seed, default and eligibility rule from the caller.
const (
	seedID    = "gemini-3.1-flash-lite"
	newLite   = "gemini-3.5-flash-lite"
	oldLite   = "gemini-2.5-flash-lite"
	newFlash  = "gemini-3.8-flash"
	oldFlash  = "gemini-2.5-flash"
	notListed = "gemini-3.6-flash-lite"
)

var t0 = time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)

// memMeta is app_meta in memory.
type memMeta struct {
	mu   sync.Mutex
	vals map[string]string
	sets int
}

func (m *memMeta) GetMeta(_ context.Context, key string) (string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.vals[key]
	return v, ok, nil
}

func (m *memMeta) SetMeta(_ context.Context, key, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.vals == nil {
		m.vals = map[string]string{}
	}
	m.vals[key] = value
	m.sets++
	return nil
}

// fakeLister returns its models or its error and counts the calls. during,
// when set, runs while a listing is under way.
type fakeLister struct {
	mu     sync.Mutex
	models []ai.ModelInfo
	err    error
	calls  int
	during func()
}

func (f *fakeLister) ListModels(context.Context) ([]ai.ModelInfo, error) {
	f.mu.Lock()
	during := f.during
	f.mu.Unlock()
	if during != nil {
		during()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return slices.Clone(f.models), nil
}

func (f *fakeLister) set(models []ai.ModelInfo, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.models, f.err = models, err
}

func (f *fakeLister) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func infos(ids ...string) []ai.ModelInfo {
	out := make([]ai.ModelInfo, len(ids))
	for i, id := range ids {
		out[i] = ai.ModelInfo{ID: id, DisplayName: "Model " + id}
	}
	return out
}

// wellFormed stands in for gemini.ValidModel: any safe model ID.
func wellFormed(id string) bool {
	return id != "" && len(id) <= 64 && strings.Trim(id, "abcdefghijklmnopqrstuvwxyz0123456789.-") == ""
}

// eligible stands in for gemini.Eligible: stable Flash and Flash-Lite IDs.
func eligible(id string) bool {
	rest, ok := strings.CutPrefix(id, "gemini-")
	if !ok {
		return false
	}
	rest = strings.TrimSuffix(rest, "-lite")
	version, ok := strings.CutSuffix(rest, "-flash")
	return ok && version != "" && strings.Trim(version, "0123456789.") == ""
}

type harness struct {
	meta    *memMeta
	lister  *fakeLister
	now     time.Time
	choices []catalog.Choice
}

func newHarness() *harness {
	return &harness{meta: &memMeta{}, lister: &fakeLister{}, now: t0}
}

func (h *harness) catalog() *catalog.Catalog {
	return catalog.New(catalog.Config{
		Meta:    h.meta,
		Lister:  h.lister,
		Seed:    []string{seedID},
		Valid:   eligible,
		SafeID:  wellFormed,
		Choices: func(context.Context) []catalog.Choice { return h.choices },
		Now:     func() time.Time { return h.now },
	})
}

func ids(models []ai.ModelInfo) []string {
	out := make([]string, len(models))
	for i, m := range models {
		out[i] = m.ID
	}
	return out
}

func TestR67_SeedWhenNothingWasEverListed(t *testing.T) {
	h := newHarness()
	h.lister.set(nil, errors.New("offline"))
	c := h.catalog()
	if err := c.RefreshIfStale(ctx); err == nil {
		t.Fatal("a failed listing reported no error")
	}
	if got := c.Order(ctx); !slices.Equal(got, []string{seedID}) {
		t.Fatalf("Order = %v, want the seed", got)
	}
	if got := ids(c.Models(ctx)); !slices.Equal(got, []string{seedID}) {
		t.Fatalf("Models = %v, want the seed", got)
	}
	if h.meta.sets != 0 {
		t.Fatal("a failed listing wrote the cache")
	}
}

func TestR67_ListingSetsTheAutomaticOrder(t *testing.T) {
	h := newHarness()
	h.lister.set(infos(newLite, oldLite, newFlash, oldFlash), nil)
	c := h.catalog()
	if err := c.RefreshIfStale(ctx); err != nil {
		t.Fatal(err)
	}
	want := []string{newLite, oldLite, newFlash, oldFlash}
	if got := c.Order(ctx); !slices.Equal(got, want) {
		t.Fatalf("Order = %v, want the listing's order %v", got, want)
	}
	if got := c.Models(ctx); got[0].DisplayName != "Model "+newLite {
		t.Fatalf("display name lost: %+v", got[0])
	}
}

func TestR67_ListedAtMostOncePer24Hours(t *testing.T) {
	h := newHarness()
	h.lister.set(infos(newLite), nil)
	c := h.catalog()
	if err := c.RefreshIfStale(ctx); err != nil {
		t.Fatal(err)
	}
	h.now = t0.Add(24*time.Hour - time.Second)
	if err := c.RefreshIfStale(ctx); err != nil {
		t.Fatal(err)
	}
	if n := h.lister.count(); n != 1 {
		t.Fatalf("%d listings within 24 h, want 1", n)
	}
	h.now = t0.Add(24 * time.Hour)
	if err := c.RefreshIfStale(ctx); err != nil {
		t.Fatal(err)
	}
	if n := h.lister.count(); n != 2 {
		t.Fatalf("%d listings after 24 h, want 2", n)
	}
}

// TestR67_ResetListsAgainAndDropsNothing: a new key's catalog lists again
// at once, within the 24 hours too, and a model the old key's list had
// isn't announced as gone: the two lists belong to different keys. A
// listing that was under way when the key changed is the old key's, so
// it's dropped (G3-S1A-4).
func TestR67_ResetListsAgainAndDropsNothing(t *testing.T) {
	h := newHarness()
	h.lister.set(infos(newLite, newFlash), nil)
	h.choices = []catalog.Choice{{ID: newFlash, On: true}}
	c := h.catalog()
	if err := c.RefreshIfStale(ctx); err != nil {
		t.Fatal(err)
	}
	if err := c.Reset(ctx); err != nil {
		t.Fatal(err)
	}
	if got := c.Order(ctx); !slices.Equal(got, []string{seedID}) {
		t.Fatalf("Order after a reset = %v, want the seed until the new key lists", got)
	}
	if again := h.catalog(); !slices.Equal(again.Order(ctx), []string{seedID}) {
		t.Fatalf("a restart after a reset ordered %v: the reset isn't on disk", again.Order(ctx))
	}
	h.now = t0.Add(time.Hour)
	h.lister.set(infos(newLite), nil)
	if err := c.RefreshIfStale(ctx); err != nil {
		t.Fatal(err)
	}
	if n := h.lister.count(); n != 2 {
		t.Fatalf("%d listings, want a new one for the new key", n)
	}
	if got := c.Order(ctx); !slices.Equal(got, []string{newLite}) {
		t.Fatalf("Order = %v, want the new key's list", got)
	}
	if gone := c.Gone(ctx); len(gone) != 0 {
		t.Fatalf("gone = %v; a model the old key had isn't gone", gone)
	}

	// The key changes while a listing is under way: its answer is dropped.
	h.lister.set(infos(oldLite), nil)
	h.lister.during = func() {
		if err := c.Reset(ctx); err != nil {
			t.Error(err)
		}
	}
	h.now = t0.Add(26 * time.Hour)
	if err := c.RefreshIfStale(ctx); err != nil {
		t.Fatal(err)
	}
	h.lister.during = nil
	if got := c.Order(ctx); !slices.Equal(got, []string{seedID}) {
		t.Fatalf("Order = %v; the old key's listing was kept", got)
	}
	h.lister.set(infos(newFlash), nil)
	if err := c.RefreshIfStale(ctx); err != nil {
		t.Fatal(err)
	}
	if got := c.Order(ctx); !slices.Equal(got, []string{newFlash}) {
		t.Fatalf("Order = %v, want the new key's list after the dropped one", got)
	}
}

func TestR67_CacheSurvivesARestart(t *testing.T) {
	h := newHarness()
	h.lister.set(infos(newLite, newFlash), nil)
	if err := h.catalog().RefreshIfStale(ctx); err != nil {
		t.Fatal(err)
	}
	h.lister.set(nil, errors.New("offline"))
	h.now = t0.Add(time.Hour)
	again := h.catalog() // a new start over the same app_meta
	if err := again.RefreshIfStale(ctx); err != nil {
		t.Fatal(err)
	}
	if n := h.lister.count(); n != 1 {
		t.Fatalf("a restart within 24 h listed again (%d calls)", n)
	}
	if got := again.Order(ctx); !slices.Equal(got, []string{newLite, newFlash}) {
		t.Fatalf("Order after restart = %v", got)
	}
}

func TestR67_FailedRefreshKeepsTheLastGoodList(t *testing.T) {
	h := newHarness()
	h.lister.set(infos(newLite, newFlash), nil)
	c := h.catalog()
	if err := c.RefreshIfStale(ctx); err != nil {
		t.Fatal(err)
	}
	stored := h.meta.vals[catalog.MetaKey]
	h.now = t0.Add(25 * time.Hour)
	h.lister.set(nil, errors.New("offline"))
	if err := c.RefreshIfStale(ctx); err == nil {
		t.Fatal("a failed listing reported no error")
	}
	if got := c.Order(ctx); !slices.Equal(got, []string{newLite, newFlash}) {
		t.Fatalf("Order = %v, want the last good list", got)
	}
	if h.meta.vals[catalog.MetaKey] != stored {
		t.Fatal("a failed listing changed the cache")
	}
	// Still stale, so the next tick tries again.
	_ = c.RefreshIfStale(ctx)
	if n := h.lister.count(); n != 3 {
		t.Fatalf("%d listings, want a retry after the failure (3)", n)
	}
}

func TestR67_EmptyListingIsNotStored(t *testing.T) {
	h := newHarness()
	h.lister.set(infos(newLite), nil)
	c := h.catalog()
	if err := c.RefreshIfStale(ctx); err != nil {
		t.Fatal(err)
	}
	h.now = t0.Add(25 * time.Hour)
	h.lister.set(nil, nil)
	if err := c.RefreshIfStale(ctx); err == nil {
		t.Fatal("an empty listing reported no error")
	}
	if got := c.Order(ctx); !slices.Equal(got, []string{newLite}) {
		t.Fatalf("Order = %v, want the last good list", got)
	}
}

func TestR67_CachedNamesAreCheckedWhenReadBack(t *testing.T) {
	cases := map[string]string{
		"bad entries dropped": `{"listedAt":"2026-12-21T09:00:00Z","models":[` +
			`{"id":"gemini-3.5-flash-preview","displayName":"x"},` +
			`{"id":"../../etc","displayName":"x"},` +
			`{"id":"gemini-3.5-flash-lite","displayName":"ok"},` +
			`{"id":"gemini-3.5-flash-lite","displayName":"duplicate"}]}`,
		"all bad":       `{"listedAt":"2026-12-21T09:00:00Z","models":[{"id":"evil","displayName":"x"}]}`,
		"not JSON":      `{{{`,
		"no timestamp":  `{"models":[{"id":"gemini-3.5-flash-lite"}]}`,
		"future stamp":  `{"listedAt":"2099-01-01T00:00:00Z","models":[{"id":"gemini-3.5-flash-lite"}]}`,
		"no models key": `{"listedAt":"2026-12-21T09:00:00Z"}`,
	}
	want := map[string][]string{
		"bad entries dropped": {newLite},
		"all bad":             {seedID},
		"not JSON":            {seedID},
		"no timestamp":        {newLite},
		"future stamp":        {newLite},
		"no models key":       {seedID},
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			h := newHarness()
			h.now = t0.Add(time.Hour)
			h.lister.set(nil, errors.New("offline"))
			h.meta.vals = map[string]string{catalog.MetaKey: raw}
			c := h.catalog()
			if got := c.Order(ctx); !slices.Equal(got, want[name]) {
				t.Fatalf("Order = %v, want %v", got, want[name])
			}
		})
	}
}

// A cache with no usable timestamp, or one from the future (a clock that
// was wrong), is stale: it's listed again rather than trusted for 24 h.
func TestR67_UntrustedTimestampIsStale(t *testing.T) {
	models, _ := json.Marshal(infos(newLite))
	for name, raw := range map[string]string{
		"missing": `{"models":` + string(models) + `}`,
		"future":  `{"listedAt":"2099-01-01T00:00:00Z","models":` + string(models) + `}`,
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness()
			h.meta.vals = map[string]string{catalog.MetaKey: raw}
			if got := h.catalog().Order(ctx); !slices.Equal(got, []string{newLite}) {
				t.Fatalf("the cached models weren't read (%v): the test would pass for the wrong reason", got)
			}
			h.lister.set(infos(newLite, newFlash), nil)
			c := h.catalog()
			if err := c.RefreshIfStale(ctx); err != nil {
				t.Fatal(err)
			}
			if n := h.lister.count(); n != 1 {
				t.Fatalf("cache with a %s timestamp trusted (%d listings)", name, n)
			}
		})
	}
}

func TestR67_CacheIsBounded(t *testing.T) {
	h := newHarness()
	var many []ai.ModelInfo
	for i := range 500 { // distinct, eligible IDs
		many = append(many, ai.ModelInfo{ID: fmt.Sprintf("gemini-%d.%d-flash", i/10+1, i%10)})
	}
	h.lister.set(many, nil)
	c := h.catalog()
	if err := c.RefreshIfStale(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(c.Models(ctx)); n > catalog.MaxModels {
		t.Fatalf("%d models kept, want at most %d", n, catalog.MaxModels)
	}
}

// A display name read back from app_meta gets the listing's cleanup again:
// no control or format characters, bounded length, the ID when empty.
func TestR67_CachedDisplayNamesAreCleaned(t *testing.T) {
	h := newHarness()
	h.meta.vals = map[string]string{catalog.MetaKey: `{"listedAt":"2026-12-21T09:00:00Z","models":[` +
		`{"id":"gemini-3.5-flash-lite","displayName":"Flash\u202eLite\u0007"},` +
		`{"id":"gemini-2.5-flash-lite","displayName":"` + strings.Repeat("x", 500) + `"},` +
		`{"id":"gemini-3.8-flash","displayName":"  "}]}`}
	got := h.catalog().Models(ctx)
	if got[0].DisplayName != "FlashLite" {
		t.Errorf("control/format characters kept: %q", got[0].DisplayName)
	}
	if n := len([]rune(got[1].DisplayName)); n > catalog.MaxDisplayName {
		t.Errorf("display name of %d runes kept", n)
	}
	if got[2].DisplayName != newFlash {
		t.Errorf("blank display name = %q, want the ID", got[2].DisplayName)
	}
}

// D64: V2's single Settings model, when the user chose one, goes first and
// the Automatic order follows. V2's field is free text, so a choice that's
// valid but not listed, or not one the listing would keep, is still the
// user's choice. D65: the shipped default counts as no choice.
func on(ids ...string) []catalog.Choice {
	out := make([]catalog.Choice, len(ids))
	for i, id := range ids {
		out[i] = catalog.Choice{ID: id, On: true}
	}
	return out
}

func TestR67_CustomOrderWithToggles(t *testing.T) {
	listed := []string{newLite, oldLite, newFlash, oldFlash}
	cases := []struct {
		name    string
		choices []catalog.Choice
		want    []string
	}{
		{"Automatic", nil, listed},
		{"the user's order first, then models it doesn't name", on(oldFlash, newLite), []string{oldFlash, newLite, oldLite, newFlash}},
		{"a model turned off is never tried", []catalog.Choice{{ID: newLite}}, []string{oldLite, newFlash, oldFlash}},
		{"a chosen model no longer listed is skipped (D65)", on(notListed, oldFlash), []string{oldFlash, newLite, oldLite, newFlash}},
		{"a model named twice counts once", on(oldFlash, oldFlash), []string{oldFlash, newLite, oldLite, newFlash}},
		{"nothing left falls back to Automatic", []catalog.Choice{{ID: newLite}, {ID: oldLite}, {ID: newFlash}, {ID: oldFlash}}, listed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness()
			h.lister.set(infos(listed...), nil)
			h.choices = tc.choices
			c := h.catalog()
			if err := c.RefreshIfStale(ctx); err != nil {
				t.Fatal(err)
			}
			if got := c.Order(ctx); !slices.Equal(got, tc.want) {
				t.Fatalf("Order = %v, want %v", got, tc.want)
			}
		})
	}
}

// Before any listing the seed is the list: a choice outside it is skipped,
// and the order is never empty.
func TestR67_ChoicesBeforeAnyListing(t *testing.T) {
	h := newHarness()
	h.lister.set(nil, errors.New("offline"))
	h.choices = on(oldFlash)
	if got := h.catalog().Order(ctx); !slices.Equal(got, []string{seedID}) {
		t.Fatalf("Order = %v, want the seed", got)
	}
	h.choices = []catalog.Choice{{ID: seedID}}
	if got := h.catalog().Order(ctx); !slices.Equal(got, []string{seedID}) {
		t.Fatalf("Order = %v, want the seed even when it's turned off", got)
	}
}

// flakyMeta fails its reads or writes while told to.
type flakyMeta struct {
	memMeta
	failGet, failSet bool
}

func (f *flakyMeta) GetMeta(ctx context.Context, key string) (string, bool, error) {
	if f.failGet {
		return "", false, errors.New("disk busy")
	}
	return f.memMeta.GetMeta(ctx, key)
}

func (f *flakyMeta) SetMeta(ctx context.Context, key, value string) error {
	if f.failSet {
		return errors.New("disk full")
	}
	return f.memMeta.SetMeta(ctx, key, value)
}

// A cache that can't be read now is read again later, not given up on.
func TestR67_UnreadableCacheIsReadAgain(t *testing.T) {
	meta := &flakyMeta{failGet: true}
	meta.vals = map[string]string{catalog.MetaKey: `{"listedAt":"2026-12-21T09:00:00Z","models":[{"id":"gemini-3.5-flash-lite"}]}`}
	c := catalog.New(catalog.Config{
		Meta: meta, Seed: []string{seedID}, Valid: eligible,
		Choices: func(context.Context) []catalog.Choice { return nil },
		Now:     func() time.Time { return t0.Add(time.Hour) },
	})
	if got := c.Order(ctx); !slices.Equal(got, []string{seedID}) {
		t.Fatalf("Order with an unreadable cache = %v, want the seed", got)
	}
	meta.failGet = false
	if got := c.Order(ctx); !slices.Equal(got, []string{newLite}) {
		t.Fatalf("Order once the cache reads = %v, want the cached list", got)
	}
}

// A listing that can't be stored is reported and changes nothing, so the
// next tick tries again: a refresh either fully lands or not at all.
func TestR67_UnstoredListingIsTriedAgain(t *testing.T) {
	meta := &flakyMeta{failSet: true}
	lister := &fakeLister{models: infos(newLite)}
	c := catalog.New(catalog.Config{
		Meta: meta, Lister: lister, Seed: []string{seedID}, Valid: eligible,
		Choices: func(context.Context) []catalog.Choice { return nil },
		Now:     func() time.Time { return t0 },
	})
	if err := c.RefreshIfStale(ctx); err == nil {
		t.Fatal("a listing that wasn't stored reported no error")
	}
	if got := c.Order(ctx); !slices.Equal(got, []string{seedID}) {
		t.Fatalf("Order after a failed store = %v, want the seed still", got)
	}
	meta.failSet = false
	if err := c.RefreshIfStale(ctx); err != nil {
		t.Fatal(err)
	}
	if n := lister.count(); n != 2 {
		t.Fatalf("%d listings, want a retry after the failed store (2)", n)
	}
	if _, ok := meta.vals[catalog.MetaKey]; !ok {
		t.Fatal("the retried listing wasn't stored")
	}
}

func TestR67_OrderIsNeverEmpty(t *testing.T) {
	c := catalog.New(catalog.Config{
		Meta: &memMeta{}, Seed: []string{seedID}, Valid: eligible,
		Choices: func(context.Context) []catalog.Choice { return nil },
		Now:     func() time.Time { return t0 },
	})
	if got := c.Order(ctx); len(got) == 0 || got[0] == "" {
		t.Fatalf("Order = %v", got)
	}
	// No lister (a provider that can't list): refreshing is a no-op.
	if err := c.RefreshIfStale(ctx); err != nil {
		t.Fatalf("refresh without a lister: %v", err)
	}
}

// Order runs on every AI call while a refresh may be writing: no race.
func TestR67_ConcurrentOrderAndRefresh(t *testing.T) {
	h := newHarness()
	h.lister.set(infos(newLite, newFlash), nil)
	c := h.catalog()
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(2)
		go func() { defer wg.Done(); _ = c.RefreshIfStale(ctx) }()
		go func() { defer wg.Done(); _ = c.Order(ctx) }()
	}
	wg.Wait()
}

// TestR68_ForgetDropsAModelAndListsAgain: a model the provider no longer
// offers leaves the list, on disk too, and the list is due again at once.
func TestR68_ForgetDropsAModelAndListsAgain(t *testing.T) {
	h := newHarness()
	h.lister.set(infos(newLite, newFlash), nil)
	c := h.catalog()
	if err := c.RefreshIfStale(ctx); err != nil {
		t.Fatal(err)
	}
	if err := c.Forget(ctx, newLite); err != nil {
		t.Fatal(err)
	}
	if got := c.Order(ctx); !slices.Equal(got, []string{newFlash}) {
		t.Fatalf("Order = %v, want the model gone", got)
	}
	if got := h.catalog().Order(ctx); !slices.Equal(got, []string{newFlash}) {
		t.Fatalf("Order after a restart = %v, want the model still gone", got)
	}
	h.now = t0.Add(time.Hour) // well within 24 h
	h.lister.set(infos(newFlash), nil)
	if err := c.RefreshIfStale(ctx); err != nil {
		t.Fatal(err)
	}
	if n := h.lister.count(); n != 2 {
		t.Fatalf("%d listings, want a new one after a model went away", n)
	}
}

// TestR68_GoneModelsAreNoticedUntilDismissed: each dropped model is kept for
// the user to be told once, across restarts, until they dismiss it.
func TestR68_GoneModelsAreNoticedUntilDismissed(t *testing.T) {
	h := newHarness()
	h.lister.set(infos(newLite, oldLite, newFlash), nil)
	c := h.catalog()
	if err := c.RefreshIfStale(ctx); err != nil {
		t.Fatal(err)
	}
	if got := c.Gone(ctx); len(got) != 0 {
		t.Fatalf("Gone = %v before anything went", got)
	}
	for _, id := range []string{newLite, oldLite, newLite} {
		if err := c.Forget(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	if got := h.catalog().Gone(ctx); !slices.Equal(got, []string{newLite, oldLite}) {
		t.Fatalf("Gone after a restart = %v, want each model once", got)
	}
	if err := c.DismissGone(ctx); err != nil {
		t.Fatal(err)
	}
	if got := h.catalog().Gone(ctx); len(got) != 0 {
		t.Fatalf("Gone after dismissing = %v", got)
	}
}

// TestR68_ForgetChecksTheID: the notice is shown in the UI, so only a
// well-formed model ID is stored for it. That's wider than eligible: a
// model that went away may be any well-formed ID.
func TestR68_ForgetChecksTheID(t *testing.T) {
	h := newHarness()
	c := h.catalog()
	if err := c.Forget(ctx, "<script>"); err == nil {
		t.Fatal("a malformed ID was accepted")
	}
	if err := c.Forget(ctx, "gemini-2.5-pro"); err != nil {
		t.Fatalf("a well-formed ID that isn't eligible: %v", err)
	}
	if got := c.Gone(ctx); !slices.Equal(got, []string{"gemini-2.5-pro"}) {
		t.Fatalf("Gone = %v, want gemini-2.5-pro only", got)
	}
	// Read back from disk, the notice is checked again.
	h.meta.vals[catalog.GoneKey] = `["gemini-2.5-pro", "\u202eevil", 7]`
	if got := h.catalog().Gone(ctx); !slices.Equal(got, []string{"gemini-2.5-pro"}) {
		t.Fatalf("Gone from a tampered cache = %v", got)
	}
}

// TestR67_DroppedChoiceIsNoticedOnce: a model turned on in the user's own
// order that a new listing no longer has goes on the gone notice, once
// (D65: the order falls back and says so once); one turned off, or one the
// order doesn't name, doesn't (gate 44, G44-C12).
func TestR67_DroppedChoiceIsNoticedOnce(t *testing.T) {
	h := newHarness()
	h.lister.set(infos(newLite, newFlash, oldLite, oldFlash), nil)
	h.choices = append(on(newFlash, newLite), catalog.Choice{ID: oldLite})
	c := h.catalog()
	if err := c.RefreshIfStale(ctx); err != nil {
		t.Fatal(err)
	}
	if got := c.Gone(ctx); len(got) != 0 {
		t.Fatalf("Gone = %v before anything went", got)
	}
	h.now = t0.Add(25 * time.Hour)
	h.lister.set(infos(newLite), nil)
	if err := c.RefreshIfStale(ctx); err != nil {
		t.Fatal(err)
	}
	if got := h.catalog().Gone(ctx); !slices.Equal(got, []string{newFlash}) {
		t.Fatalf("Gone = %v, want only the turned-on model that went", got)
	}
	if got := c.Order(ctx); !slices.Equal(got, []string{newLite}) {
		t.Fatalf("Order = %v", got)
	}
	if err := c.DismissGone(ctx); err != nil {
		t.Fatal(err)
	}
	h.now = t0.Add(50 * time.Hour)
	if err := c.RefreshIfStale(ctx); err != nil {
		t.Fatal(err)
	}
	if got := c.Gone(ctx); len(got) != 0 {
		t.Fatalf("Gone = %v after it was dismissed: told twice", got)
	}
}
