package settings_test

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/settings"
	"github.com/bot-bbio/legaj/internal/store"
	"github.com/bot-bbio/legaj/internal/testenv"
)

func TestMain(m *testing.M) { testenv.Main(m) }

var ctx = context.Background()

// fakeAutostart records registry calls instead of touching HKCU.
type fakeAutostart struct {
	enabled  bool
	command  string
	failNext error
	calls    []string
}

func (f *fakeAutostart) Enable(command string) error {
	f.calls = append(f.calls, "enable")
	if err := f.failNext; err != nil {
		f.failNext = nil
		return err
	}
	f.enabled, f.command = true, command
	return nil
}

func (f *fakeAutostart) Disable() error {
	f.calls = append(f.calls, "disable")
	f.enabled, f.command = false, ""
	return nil
}

func (f *fakeAutostart) Current() (string, bool, error) {
	return f.command, f.enabled, nil
}

type fixture struct {
	db   *store.DB
	svc  *settings.Service
	rec  *events.Recorder
	auto *fakeAutostart
	dir  string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	dir := testenv.Isolate(t)
	db, st, err := store.Open(ctx, store.Options{Dir: dir})
	if err != nil || st.Kind != store.StartupReady {
		t.Fatalf("open: %v %+v", err, st)
	}
	t.Cleanup(func() { _ = db.Close() })
	f := &fixture{db: db, rec: &events.Recorder{}, auto: &fakeAutostart{}, dir: dir}
	f.svc = settings.New(db, events.NewBus(f.rec), f.auto, func() (string, error) { return `C:\Users\Łukasz Ż\AppData\Local\Programs\LeGaJ\legaj.exe`, nil })
	return f
}

func TestR37_DefaultsBeforeAnythingIsSaved(t *testing.T) {
	f := newFixture(t)
	got, err := f.svc.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := settings.Defaults()
	if !got.Equal(want) {
		t.Fatalf("Get = %+v, want defaults %+v", got, want)
	}
	if want.StartWithWindows {
		t.Fatal("Start with Windows must be off by default (R37)")
	}
	// Automatic is the default model choice (D65).
	if len(want.Models) != 0 || want.FollowUpDays != 7 || !want.SkipReview {
		t.Fatalf("unexpected defaults: %+v", want)
	}
}

// TestR99_SkipReviewOnByDefault: letters go straight to PDF until the user
// turns Skip review off, and off stays off (D100).
func TestR99_SkipReviewOnByDefault(t *testing.T) {
	f := newFixture(t)
	got, err := f.svc.Get(ctx)
	if err != nil || !got.SkipReview {
		t.Fatalf("before anything is saved: %+v, %v; want Skip review on", got, err)
	}
	got.SkipReview = false
	if _, err := f.svc.Save(ctx, got); err != nil {
		t.Fatal(err)
	}
	if got, err := f.svc.Get(ctx); err != nil || got.SkipReview {
		t.Fatalf("after turning it off: %+v, %v", got, err)
	}
}

func TestR37_SettingsPersistAndEmit(t *testing.T) {
	f := newFixture(t)
	in := settings.Settings{
		Models:           []settings.ModelChoice{{ID: "gemini-2.5-flash", On: true}, {ID: "gemini-2.5-flash-lite"}},
		SkipReview:       true,
		DefaultMaterials: settings.MaterialsBoth,
		FollowUpDays:     10,
		UpdateCheck:      false,
		StartWithWindows: false,
		Appearance:       settings.AppearanceDark,
	}
	saved, err := f.svc.Save(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if !saved.Equal(in) {
		t.Fatalf("Save returned %+v", saved)
	}
	got, err := f.svc.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Equal(in) {
		t.Fatalf("Get after Save = %+v, want %+v", got, in)
	}
	evs := f.rec.Events()
	if len(evs) != 1 || evs[0].Payload.(events.Changed).Entity != events.EntitySettings {
		t.Fatalf("events = %+v, want one settings change (R3)", evs)
	}
}

func TestR37_InvalidSettingsRejectedAndNothingSaved(t *testing.T) {
	f := newFixture(t)
	bad := map[string]func(*settings.Settings){
		"model with path":  func(s *settings.Settings) { s.Models = []settings.ModelChoice{{ID: "../x", On: true}} },
		"empty model":      func(s *settings.Settings) { s.Models = []settings.ModelChoice{{ID: "", On: true}} },
		"ineligible model": func(s *settings.Settings) { s.Models = []settings.ModelChoice{{ID: "gemini-2.5-pro", On: true}} },
		"model twice": func(s *settings.Settings) {
			s.Models = []settings.ModelChoice{{ID: "gemini-2.5-flash", On: true}, {ID: "gemini-2.5-flash"}}
		},
		"unknown materials":  func(s *settings.Settings) { s.DefaultMaterials = "resume" },
		"zero days":          func(s *settings.Settings) { s.FollowUpDays = 0 },
		"too many days":      func(s *settings.Settings) { s.FollowUpDays = 400 },
		"unknown appearance": func(s *settings.Settings) { s.Appearance = "neon" },
		"empty appearance":   func(s *settings.Settings) { s.Appearance = "" },
	}
	for name, mutate := range bad {
		t.Run(name, func(t *testing.T) {
			s := settings.Defaults()
			s.SkipReview = false // a valid change riding along must not persist either
			mutate(&s)
			if _, err := f.svc.Save(ctx, s); apperr.CodeOf(err) != apperr.CodeInvalid {
				t.Fatalf("err = %v, want invalid", err)
			}
			if got, _ := f.svc.Get(ctx); !got.Equal(settings.Defaults()) {
				t.Fatalf("partial save: %+v", got)
			}
		})
	}
	if len(f.rec.Events()) != 0 {
		t.Fatal("rejected saves emitted change events")
	}
}

func TestR37_StartWithWindowsWritesHKCURun(t *testing.T) {
	f := newFixture(t)
	s := settings.Defaults()
	s.StartWithWindows = true
	if _, err := f.svc.Save(ctx, s); err != nil {
		t.Fatal(err)
	}
	if !f.auto.enabled || f.auto.command != `"C:\Users\Łukasz Ż\AppData\Local\Programs\LeGaJ\legaj.exe"` {
		t.Fatalf("Run entry = %v %q; want the quoted exe path", f.auto.enabled, f.auto.command)
	}

	// Saving again without a change doesn't rewrite the registry.
	if _, err := f.svc.Save(ctx, s); err != nil {
		t.Fatal(err)
	}
	if strings.Count(strings.Join(f.auto.calls, ","), "enable") != 1 {
		t.Fatalf("calls = %v", f.auto.calls)
	}

	s.StartWithWindows = false
	if _, err := f.svc.Save(ctx, s); err != nil {
		t.Fatal(err)
	}
	if f.auto.enabled {
		t.Fatal("turning the setting off left the Run entry")
	}
}

func TestR37_ReconcileAppliesStoredSetting(t *testing.T) {
	f := newFixture(t)
	f.auto.enabled = true // the Run entry exists, but the saved setting is off
	if err := f.svc.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if f.auto.enabled {
		t.Fatal("Reconcile left a Run entry the setting says shouldn't exist")
	}
}

func TestR37_ReconcileOnlyRepairsAMismatch(t *testing.T) {
	f := newFixture(t)
	s := settings.Defaults()
	s.StartWithWindows = true
	if _, err := f.svc.Save(ctx, s); err != nil {
		t.Fatal(err)
	}

	// Another copy of LeGaJ (an installed build vs a dev build) owns the
	// entry: starting this one must not take autostart over.
	f.auto.command = `"D:\other\legaj.exe"`
	f.auto.calls = nil
	if err := f.svc.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if len(f.auto.calls) != 0 || f.auto.command != `"D:\other\legaj.exe"` {
		t.Fatalf("Reconcile rewrote a matching entry: calls %v, command %q", f.auto.calls, f.auto.command)
	}

	// The entry vanished while the setting is on: put it back.
	f.auto.enabled, f.auto.command = false, ""
	if err := f.svc.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if !f.auto.enabled {
		t.Fatal("Reconcile didn't restore a missing entry")
	}
}

func TestR37_RegistryFailureSavesNothing(t *testing.T) {
	f := newFixture(t)
	f.auto.failNext = errors.New("access denied")
	s := settings.Defaults()
	s.StartWithWindows = true
	s.FollowUpDays = 12
	if _, err := f.svc.Save(ctx, s); err == nil {
		t.Fatal("Save succeeded although the registry write failed")
	}
	if got, _ := f.svc.Get(ctx); !got.Equal(settings.Defaults()) {
		t.Fatalf("settings changed despite the failure: %+v", got)
	}
}

// TestR76_AppearanceIsSystemUntilChosen: Appearance starts at System,
// settings saved before it existed read as System, and a choice is kept.
func TestR76_AppearanceIsSystemUntilChosen(t *testing.T) {
	f := newFixture(t)
	if got := settings.Defaults().Appearance; got != settings.AppearanceSystem {
		t.Fatalf("default appearance = %q", got)
	}
	// V2 stored every setting it knew; Appearance wasn't one of them.
	v2 := settings.Defaults()
	v2.FollowUpDays = 9
	if _, err := f.svc.Save(ctx, v2); err != nil {
		t.Fatal(err)
	}
	if err := f.db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM settings WHERE key = 'appearance'`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if got, err := f.svc.Get(ctx); err != nil || got.Appearance != settings.AppearanceSystem || got.FollowUpDays != 9 {
		t.Fatalf("Get = %+v, %v", got, err)
	}
	for _, a := range []settings.Appearance{settings.AppearanceLight, settings.AppearanceDark, settings.AppearanceSystem} {
		in := settings.Defaults()
		in.Appearance = a
		if _, err := f.svc.Save(ctx, in); err != nil {
			t.Fatalf("save %q: %v", a, err)
		}
		if got, err := f.svc.Get(ctx); err != nil || got.Appearance != a {
			t.Fatalf("after saving %q: %+v, %v", a, got, err)
		}
	}
}

func TestR67_EqualComparesTheModelOrder(t *testing.T) {
	a, b := settings.Defaults(), settings.Defaults()
	b.Models = []settings.ModelChoice{{ID: "gemini-2.5-flash", On: true}}
	if a.Equal(b) {
		t.Fatal("settings with different model orders compare equal")
	}
	a.Models = []settings.ModelChoice{{ID: "gemini-2.5-flash"}}
	if a.Equal(b) {
		t.Fatal("a model turned off compares equal to it turned on")
	}
}
