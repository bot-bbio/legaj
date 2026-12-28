//go:build live

package live_test

import (
	"context"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/bot-bbio/legaj/internal/ai"
	"github.com/bot-bbio/legaj/internal/documents"
	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/letters"
	"github.com/bot-bbio/legaj/internal/profile"
	"github.com/bot-bbio/legaj/internal/store"
	"github.com/bot-bbio/legaj/internal/testenv"
)

// The synthetic letter: a made-up writer and companies, an example.com
// address and a 555 number, and two lines the template must lose (where
// the job was listed, and links below the name).
const (
	letterName  = "Jordan Blake"
	letterEmail = "jordan.blake@example.com"
	letterPhone = "(555) 010-0142"
	letterText  = `Dear Hiring Manager,

My name is Jordan Blake and I am writing about the Operations Analyst role at Northwind Traders, which I saw on LinkedIn. Six years of running logistics data at Contoso Freight taught me to turn messy shipment records into decisions people trust, and Northwind's focus on reliable regional delivery is exactly the work I want to do next.

At Contoso Freight I rebuilt the weekly carrier scorecard in SQL and Power BI, cutting late deliveries by 18% over two quarters. Before that, at Fabrikam Retail, I automated stock reconciliation across 40 stores, which saved the finance team about 30 hours a month.

I would welcome the chance to bring the same care to Northwind's operations team. You can reach me at jordan.blake@example.com or (555) 010-0142.

Sincerely,

Jordan Blake
linkedin.com/in/jordan-blake-example`
)

// newLettersService is the production letters service on a scratch
// database, with the synthetic writer's profile saved.
func newLettersService(t *testing.T, provider ai.Provider) *letters.Service {
	t.Helper()
	dir := testenv.Isolate(t)
	db, st, err := store.Open(context.Background(), store.Options{Dir: dir})
	if err != nil || st.Kind != store.StartupReady {
		t.Fatalf("open: %v %+v", err, st)
	}
	t.Cleanup(func() { _ = db.Close() })
	bus := events.NewBus(&events.Recorder{})
	prof := profile.NewService(db, bus, time.Now)
	if _, err := prof.Save(context.Background(), profile.Profile{
		FullName: letterName, Email: letterEmail, Phone: letterPhone, Summary: "Operations analyst.",
	}); err != nil {
		t.Fatal(err)
	}
	return letters.NewService(letters.Config{
		DB: db, Bus: bus, AI: provider, Profile: prof, Now: time.Now,
		Documents:  documents.NewService(db, bus, dir, time.Now),
		Model:      func(context.Context) string { return liveModel() },
		SkipReview: func(context.Context) bool { return false },
	})
}

// TestLive_VoiceTemplate (R69, R71): a real letter becomes a template that
// keeps its paragraphs, holds none of the writer's or the companies'
// details, breaks no letter rule, and saves.
func TestLive_VoiceTemplate(t *testing.T) {
	svc := newLettersService(t, liveClient(t))
	ctx := liveCtx(t)
	d, err := svc.TemplateFromText(ctx, letterText)
	if err != nil {
		explain(t, "making a template", err)
	}
	t.Logf("template (synthetic data):\n%s", d.Text)
	lower := strings.ToLower(d.Text)
	for _, bad := range []string{"jordan", "blake", "example.com", "555", "northwind", "contoso", "fabrikam"} {
		if strings.Contains(lower, bad) {
			t.Errorf("the template still has %q", bad)
		}
	}
	if !strings.Contains(d.Text, "[") {
		t.Error("the template has no placeholders")
	}
	if paragraphs := len(strings.Split(strings.TrimSpace(d.Text), "\n\n")); paragraphs < 5 {
		t.Errorf("%d blocks, want the salutation, three paragraphs and the sign-off kept", paragraphs)
	}
	if n := utf8.RuneCountInString(d.Text); n > letters.MaxTemplate {
		t.Errorf("template is %d characters", n)
	}
	for _, f := range d.Flags {
		t.Errorf("flagged line %d %q: %s", f.Line, f.Text, f.Reason)
	}
	if len(d.Flags) == 0 {
		if _, err := svc.SaveTemplate(ctx, letters.Template{Source: letters.TemplateOwn, Text: d.Text}); err != nil {
			t.Fatalf("save: %v", err)
		}
	}
}
