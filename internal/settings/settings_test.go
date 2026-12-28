package settings_test

import (
	"context"
	"database/sql"
	"encoding/json"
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

type fixture struct {
	db  *store.DB
	svc *settings.Service
	rec *events.Recorder
	dir string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	dir := testenv.Isolate(t)
	db, st, err := store.Open(ctx, store.Options{Dir: dir})
	if err != nil || st.Kind != store.StartupReady {
		t.Fatalf("open: %v %+v", err, st)
	}
	t.Cleanup(func() { _ = db.Close() })
	f := &fixture{db: db, rec: &events.Recorder{}, dir: dir}
	f.svc = settings.New(db, events.NewBus(f.rec))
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
	// Automatic is the default model choice (D65).
	if len(want.Models) != 0 || want.FollowUpDays != 7 || !want.SkipReview {
		t.Fatalf("unexpected defaults: %+v", want)
	}
}

// TestR102_NoAutostartSetting: Start with Windows is gone (D79). The
// settings carry no such key, and the one an older LeGaJ stored is ignored.
func TestR102_NoAutostartSetting(t *testing.T) {
	f := newFixture(t)
	data, err := json.Marshal(settings.Defaults())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(string(data)), "windows") {
		t.Fatalf("the settings still carry Start with Windows: %s", data)
	}
	if err := f.db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO settings(key, value) VALUES ('startWithWindows', 'true')`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	got, err := f.svc.Get(ctx)
	if err != nil || !got.Equal(settings.Defaults()) {
		t.Fatalf("with an old stored key: %+v, %v; want the defaults", got, err)
	}
	got.FollowUpDays = 12
	if saved, err := f.svc.Save(ctx, got); err != nil || saved.FollowUpDays != 12 {
		t.Fatalf("Save with an old stored key: %+v, %v", saved, err)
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
