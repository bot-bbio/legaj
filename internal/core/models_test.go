package core_test

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/ai"
	"github.com/bot-bbio/legaj/internal/ai/aitest"
	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/core"
	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/settings"
	"github.com/bot-bbio/legaj/internal/testenv"
)

// listingAI is the AI fake plus a model listing (R67). With block set, the
// listing never answers until it's cancelled.
type listingAI struct {
	aitest.Fake
	block   bool
	started chan struct{}
	once    sync.Once

	mu       sync.Mutex
	models   []ai.ModelInfo
	listings int
}

func (l *listingAI) ListModels(ctx context.Context) ([]ai.ModelInfo, error) {
	l.once.Do(func() { close(l.started) })
	if l.block {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.listings++
	return slices.Clone(l.models), nil
}

func (l *listingAI) setModels(models ...ai.ModelInfo) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.models = models
}

func (l *listingAI) count() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.listings
}

// waitFor polls cond for up to 10 s; the listing runs in the background.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// bootListing boots LeGaJ over fake, once the background listing has
// reached the catalog.
func bootListing(t *testing.T, fake *listingAI, rec *events.Recorder) *core.Services {
	t.Helper()
	first := fake.models[0].ID // read before the background listing starts
	o := opts(testenv.Isolate(t), time.Now())
	o.AI = fake
	if rec != nil {
		o.Emitter = rec
	}
	c, _, err := core.Boot(ctx, o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	svc, err := c.Ready()
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the listing", func() bool { return svc.Models.Order(ctx)[0] == first })
	return svc
}

// parseAny runs one resume read: it's the simplest AI call to start.
func parseAny(t *testing.T, svc *core.Services) {
	t.Helper()
	file, err := svc.Resume.Store(ctx, "cv.pdf", []byte("%PDF-1.7 x\n%%EOF\n"))
	if err != nil {
		t.Fatal(err)
	}
	_, _ = svc.Resume.Parse(ctx, file.ID) // the requests matter, not the reply
}

func models(reqs []ai.Request) []string {
	var out []string
	for _, r := range reqs {
		out = append(out, r.Model)
	}
	return out
}

// TestR67_StartupNeverWaitsForTheModelList: the listing runs in the
// background, and closing LeGaJ cancels one that hangs.
func TestR67_StartupNeverWaitsForTheModelList(t *testing.T) {
	fake := &listingAI{block: true, started: make(chan struct{})}
	o := opts(testenv.Isolate(t), time.Now())
	o.AI = fake
	booted := make(chan *core.Core, 1)
	go func() {
		c, _, err := core.Boot(ctx, o)
		if err != nil {
			t.Error(err)
		}
		booted <- c
	}()
	var c *core.Core
	select {
	case c = <-booted:
	case <-time.After(30 * time.Second):
		t.Fatal("Boot waited for the model listing")
	}
	select {
	case <-fake.started:
	case <-time.After(10 * time.Second):
		t.Fatal("the model list was never refreshed in the background")
	}
	closed := make(chan error, 1)
	go func() { closed <- c.Close() }()
	select {
	case err := <-closed:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Close waited for a hanging model listing")
	}
}

// TestR67_AIRequestsUseTheCatalogsFirstModel: with V2's default Settings
// model (D65), a request goes to the first model of the Automatic order.
func TestR67_AIRequestsUseTheCatalogsFirstModel(t *testing.T) {
	const listedFirst = "gemini-9.9-flash-lite" // test data, not a real model
	fake := &listingAI{
		models:  []ai.ModelInfo{{ID: listedFirst}, {ID: "gemini-9.9-flash"}},
		started: make(chan struct{}),
	}
	o := opts(testenv.Isolate(t), time.Now())
	o.AI = fake
	c, _, err := core.Boot(ctx, o)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	svc, err := c.Ready()
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for svc.Models.Order(ctx)[0] != listedFirst {
		if time.Now().After(deadline) {
			t.Fatalf("the background listing never reached the catalog: %v", svc.Models.Order(ctx))
		}
		time.Sleep(10 * time.Millisecond)
	}
	file, err := svc.Resume.Store(ctx, "cv.pdf", []byte("%PDF-1.7 x\n%%EOF\n"))
	if err != nil {
		t.Fatal(err)
	}
	fake.Push(`{}`)
	_, _ = svc.Resume.Parse(ctx, file.ID) // the reply doesn't matter, the request does
	reqs := fake.Requests()
	if len(reqs) == 0 {
		t.Fatal("no AI request was made")
	}
	if reqs[0].Model != listedFirst {
		t.Fatalf("request went to %q, want the catalog's first model %q", reqs[0].Model, listedFirst)
	}
}

// TestR67_SettingsOrderIsTheChainsOrder: the user's model order, saved
// through the real Settings service (R67, D65), is the order the AI
// services try: the models turned on, in that order; one turned off never.
func TestR67_SettingsOrderIsTheChainsOrder(t *testing.T) {
	const lite, flash = "gemini-9.9-flash-lite", "gemini-9.9-flash" // test data, not real models
	fake := &listingAI{models: []ai.ModelInfo{{ID: lite}, {ID: flash}}, started: make(chan struct{})}
	o := opts(testenv.Isolate(t), time.Now())
	o.AI = fake
	c, _, err := core.Boot(ctx, o)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	svc, err := c.Ready()
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the background listing", func() bool { return slices.Contains(svc.Models.Order(ctx), lite) })
	st, err := svc.Settings.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	st.Models = []settings.ModelChoice{{ID: flash, On: true}, {ID: lite, On: false}}
	if _, err := svc.Settings.Save(ctx, st); err != nil {
		t.Fatal(err)
	}
	if got := svc.Models.Order(ctx); !slices.Equal(got, []string{flash}) {
		t.Fatalf("Order = %v, want %s alone (%s is turned off)", got, flash, lite)
	}
}

// TestR68_ServicesGoThroughTheChain: a model out of quota hands the request
// to the next one at once, for every AI feature (resume read shown here).
func TestR68_ServicesGoThroughTheChain(t *testing.T) {
	const first, second = "gemini-9.9-flash-lite", "gemini-9.9-flash" // test data
	fake := &listingAI{models: []ai.ModelInfo{{ID: first}, {ID: second}}, started: make(chan struct{})}
	fake.Respond = func(req ai.Request) (string, error) {
		if req.Model == first {
			return "", apperr.New(apperr.CodeAIRateLimited, "quota")
		}
		return `{}`, nil
	}
	svc := bootListing(t, fake, nil)
	parseAny(t, svc)
	if got := models(fake.Requests()); !slices.Equal(got, []string{first, second}) {
		t.Fatalf("requests went to %v, want %s then %s", got, first, second)
	}
}

// TestR68_GoneModelIsDroppedAndTheUserTold: a model that answers 404 leaves
// the list, the list is fetched again at once (not in an hour), and the
// user is told through a settings change and the notice.
func TestR68_GoneModelIsDroppedAndTheUserTold(t *testing.T) {
	const gone, kept = "gemini-9.9-flash-lite", "gemini-9.9-flash" // test data
	fake := &listingAI{models: []ai.ModelInfo{{ID: gone}, {ID: kept}}, started: make(chan struct{})}
	fake.Respond = func(req ai.Request) (string, error) {
		if req.Model == gone {
			return "", apperr.New(apperr.CodeAIModelGone, "gone")
		}
		return `{}`, nil
	}
	rec := &events.Recorder{}
	svc := bootListing(t, fake, rec)
	fake.setModels(ai.ModelInfo{ID: kept}) // what Google lists once the model is retired
	before := len(rec.Events())
	parseAny(t, svc)
	if got := models(fake.Requests()); !slices.Equal(got, []string{gone, kept}) {
		t.Fatalf("requests went to %v", got)
	}
	if got := svc.Models.Order(ctx); slices.Contains(got, gone) {
		t.Fatalf("Order = %v still has the gone model", got)
	}
	if got := svc.Models.Gone(ctx); !slices.Equal(got, []string{gone}) {
		t.Fatalf("Gone = %v, want the notice", got)
	}
	waitFor(t, "a new listing", func() bool { return fake.count() >= 2 })
	settingsChanged := false
	for _, e := range rec.Events()[before:] {
		if ch, ok := e.Payload.(events.Changed); ok && ch.Entity == events.EntitySettings {
			settingsChanged = true
		}
	}
	if !settingsChanged {
		t.Fatal("no settings change was announced")
	}
}

// TestR67_ADroppedChoiceIsAnnounced: a model turned on in Settings that a
// later listing no longer has goes on the notice, and the user is told
// through a settings change (D65; gate 44, G44-C12).
func TestR67_ADroppedChoiceIsAnnounced(t *testing.T) {
	const lite, flash = "gemini-9.9-flash-lite", "gemini-9.9-flash" // test data, not real models
	dir, t0 := testenv.Isolate(t), time.Now()
	o := opts(dir, t0)
	o.AI = &listingAI{models: []ai.ModelInfo{{ID: lite}, {ID: flash}}, started: make(chan struct{})}
	c, _, err := core.Boot(ctx, o)
	if err != nil {
		t.Fatal(err)
	}
	svc, err := c.Ready()
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the first listing", func() bool { return slices.Contains(svc.Models.Order(ctx), flash) })
	st, err := svc.Settings.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	st.Models = []settings.ModelChoice{{ID: flash, On: true}, {ID: lite, On: true}}
	if _, err := svc.Settings.Save(ctx, st); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}

	// A day later Google no longer lists the model the user put first.
	rec := &events.Recorder{}
	o = opts(dir, t0.Add(25*time.Hour))
	o.AI, o.Emitter = &listingAI{models: []ai.ModelInfo{{ID: lite}}, started: make(chan struct{})}, rec
	c, _, err = core.Boot(ctx, o)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if svc, err = c.Ready(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the notice", func() bool { return slices.Equal(svc.Models.Gone(ctx), []string{flash}) })
	waitFor(t, "a settings change", func() bool {
		for _, e := range rec.Events() {
			if ch, ok := e.Payload.(events.Changed); ok && ch.Entity == events.EntitySettings {
				return true
			}
		}
		return false
	})
}

// TestR67_ANewKeyListsItsOwnModels: once a new key is saved, the model list
// is the new key's at once, not up to a day later, and a model only the
// old key's list had isn't announced as gone (G3-S1A-4).
func TestR67_ANewKeyListsItsOwnModels(t *testing.T) {
	const lite, flash = "gemini-9.9-flash-lite", "gemini-9.9-flash" // test data, not real models
	fake := &listingAI{models: []ai.ModelInfo{{ID: lite}, {ID: flash}}, started: make(chan struct{})}
	o := opts(testenv.Isolate(t), time.Now())
	o.AI = fake
	c, _, err := core.Boot(ctx, o)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	svc, err := c.Ready()
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the first listing", func() bool { return slices.Contains(svc.Models.Order(ctx), flash) })
	st, err := svc.Settings.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	st.Models = []settings.ModelChoice{{ID: flash, On: true}}
	if _, err := svc.Settings.Save(ctx, st); err != nil {
		t.Fatal(err)
	}

	fake.setModels(ai.ModelInfo{ID: lite}) // the new key can't use flash
	c.KeyChanged(ctx)
	waitFor(t, "the new key's list", func() bool { return slices.Equal(svc.Models.Order(ctx), []string{lite}) })
	if gone := svc.Models.Gone(ctx); len(gone) != 0 {
		t.Fatalf("gone = %v; the old key's model isn't gone, the key changed", gone)
	}
}
