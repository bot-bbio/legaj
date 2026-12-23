package main

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/ai"
	"github.com/bot-bbio/legaj/internal/ai/aitest"
	"github.com/bot-bbio/legaj/internal/core"
	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/secrets"
	"github.com/bot-bbio/legaj/internal/testenv"
)

// listingFake is the AI fake with a model listing the test can change.
type listingFake struct {
	aitest.Fake
	mu     sync.Mutex
	models []ai.ModelInfo
}

func (l *listingFake) ListModels(context.Context) ([]ai.ModelInfo, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.models), nil
}

func (l *listingFake) set(ids ...string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.models = nil
	for _, id := range ids {
		l.models = append(l.models, ai.ModelInfo{ID: id})
	}
}

// TestR67_SavingAKeyListsItsModels: a key saved in Settings or in setup
// brings its own model list to Settings › Models at once, not up to a day
// later (G3-S1A-4).
func TestR67_SavingAKeyListsItsModels(t *testing.T) {
	const lite, flash = "gemini-9.9-flash-lite", "gemini-9.9-flash" // test data, not real models
	fake := &listingFake{}
	fake.set(lite, flash)
	c, st, err := core.Boot(context.Background(), core.Options{
		Dir: testenv.Isolate(t), Now: time.Now, Emitter: &events.Recorder{},
		Secrets: secrets.NewMemory(), Autostart: noAutostart{}, AI: fake, KeyTester: func(context.Context, string) error { return nil },
		Exe:      func() (string, error) { return `C:\LeGaJ\legaj.exe`, nil },
		Launcher: &launches{},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	app := NewApp()
	app.ctx = context.Background()
	app.updates = noUpdates{}
	app.setStartup(c, toStartupView(st))
	close(app.booted)
	settingsAPI, setup := &SettingsAPI{app: app}, &OnboardingAPI{app: app}
	order := func() []string {
		t.Helper()
		v, err := settingsAPI.Models()
		if err != nil {
			t.Fatal(err)
		}
		return v.Order
	}
	if got := order(); !slices.Contains(got, flash) {
		t.Fatalf("first list = %v", got)
	}
	fake.set(lite)
	if err := settingsAPI.SaveAPIKey(sentinelKey); err != nil {
		t.Fatal(err)
	}
	if got := order(); !slices.Equal(got, []string{lite}) {
		t.Fatalf("after a key saved in Settings: %v, want the new key's list", got)
	}
	fake.set(flash)
	if _, err := setup.SaveKey(sentinelKey); err != nil {
		t.Fatal(err)
	}
	if got := order(); !slices.Equal(got, []string{flash}) {
		t.Fatalf("after a key saved in setup: %v, want the new key's list", got)
	}
}

// TestR68_ModelNoticeShownUntilDismissed: the banner reads the models that
// went away and clears them when the user dismisses it. An empty notice is
// an empty list, never null, so the banner needn't guard for it.
func TestR68_ModelNoticeShownUntilDismissed(t *testing.T) {
	app, _ := newTestApp(t)
	api := &SettingsAPI{app: app}
	if got, err := api.ModelNotice(); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("before: %#v %v, want an empty list", got, err)
	}
	_, svc, err := app.services()
	if err != nil {
		t.Fatal(err)
	}
	const gone = "gemini-9.9-flash" // test data
	if err := svc.Models.Forget(context.Background(), gone); err != nil {
		t.Fatal(err)
	}
	if got, err := api.ModelNotice(); err != nil || !slices.Equal(got, []string{gone}) {
		t.Fatalf("after a 404: %v %v", got, err)
	}
	if err := api.DismissModelNotice(); err != nil {
		t.Fatal(err)
	}
	if got, err := api.ModelNotice(); err != nil || len(got) != 0 {
		t.Fatalf("after dismissing: %v %v", got, err)
	}
}
