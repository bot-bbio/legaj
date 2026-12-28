//go:build live

package live_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/ai"
	"github.com/bot-bbio/legaj/internal/answers"
	"github.com/bot-bbio/legaj/internal/documents"
	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/letters"
	"github.com/bot-bbio/legaj/internal/pipeline"
	"github.com/bot-bbio/legaj/internal/profile"
	"github.com/bot-bbio/legaj/internal/store"
	"github.com/bot-bbio/legaj/internal/testenv"
)

// liveJob is a synthetic job: a made-up company, and a title the way a job
// board writes it.
const (
	liveCompany = "Northwind Traders"
	liveRole    = "Operations Analyst | Remote | $80k"
	liveJD      = `Northwind Traders delivers groceries to 200 towns across the Midwest, and our mission is that every order arrives on time and complete.
We are hiring an Operations Analyst to own our delivery performance reporting: build dashboards in SQL and Power BI, find the causes of late deliveries, and work with carriers to fix them.
You have 3+ years in logistics or supply-chain analytics, strong SQL, and you can explain data to people who don't live in spreadsheets.`
)

// writing is the production letter and answer services on a scratch
// database, with the synthetic writer's full profile saved.
type writing struct {
	db      *store.DB
	bus     *events.Bus
	profile *profile.Service
	letters *letters.Service
	answers *answers.Service
	machine *pipeline.Machine
}

func newWriting(t *testing.T, provider ai.Provider) *writing {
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
		FullName: letterName, Email: letterEmail, Phone: letterPhone,
		Summary: "Operations analyst who turns shipment data into decisions.",
		Experiences: []profile.Experience{
			{Company: "Contoso Freight", Title: "Logistics Data Analyst", Bullets: []string{
				"Rebuilt the weekly carrier scorecard in SQL and Power BI, cutting late deliveries by 18% over two quarters",
				"Ran root-cause reviews of missed deliveries with three regional carriers",
			}},
			{Company: "Fabrikam Retail", Title: "Inventory Analyst", Bullets: []string{
				"Automated stock reconciliation across 40 stores, saving the finance team about 30 hours a month",
			}},
		},
		Projects: []profile.Project{{Name: "Route delay explorer", Description: "A public dashboard of bus delays", Technologies: []string{"Python", "SQL"}}},
		Skills:   []profile.SkillGroup{{Category: "Data", Items: []string{"SQL", "Power BI", "Python"}}},
	}); err != nil {
		t.Fatal(err)
	}
	machine := pipeline.NewMachine(time.Now)
	model := func(context.Context) string { return liveModel() }
	return &writing{
		db: db, bus: bus, profile: prof, machine: machine,
		letters: letters.NewService(letters.Config{
			DB: db, Bus: bus, AI: provider, Profile: prof, Now: time.Now,
			Documents: documents.NewService(db, bus, dir, time.Now), Model: model,
			SkipReview: func(context.Context) bool { return false },
		}),
		answers: answers.NewService(answers.Config{
			DB: db, Bus: bus, AI: provider, Profile: prof, Machine: machine, Now: time.Now, Model: model,
		}),
	}
}

func (w *writing) job(t *testing.T) int64 {
	t.Helper()
	var id int64
	if err := w.db.Tx(context.Background(), func(tx *sql.Tx) error {
		var err error
		id, err = w.machine.CreateLead(context.Background(), tx, pipeline.NewLead{
			Company: liveCompany, Role: liveRole, Description: liveJD, Source: store.SourcePaste, Materials: store.MaterialsBoth,
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return id
}

func draftText(d letters.Draft) string {
	parts := append([]string{d.Salutation, d.Opening}, d.Body...)
	return strings.Join(append(parts, d.Closing, d.SignOff), "\n\n")
}

// TestLive_Letter (R69, R71, R72, R90, R91): a real letter from V1's
// prompt splits into a greeting, four paragraphs and a sign-off, and
// follows V1's rules: the role without the board's extras, the company
// named, no listing source, a sign-off alone, one page.
func TestLive_Letter(t *testing.T) {
	w := newWriting(t, liveClient(t))
	ctx := liveCtx(t)
	d, err := w.letters.Draft(ctx, w.job(t))
	if err != nil {
		explain(t, "drafting a letter", err)
	}
	text := draftText(d)
	t.Logf("letter (synthetic data):\n%s", text)
	if !strings.Contains(text, "Northwind") || !strings.Contains(text, "Operations Analyst") {
		t.Error("the letter doesn't name the company and the role")
	}
	for _, bad := range []string{"$80k", "| Remote", "LinkedIn", "Indeed", letterEmail, "555"} {
		if strings.Contains(text, bad) {
			t.Errorf("the letter has %q", bad)
		}
	}
	if len(d.Body) != 2 || d.Opening == "" || d.Closing == "" {
		t.Errorf("the letter isn't four paragraphs: %d body paragraphs", len(d.Body))
	}
	if d.TooLong {
		t.Error("the letter doesn't fit on one page, even redrafted")
	}
}

// TestLive_ParagraphRegen (R69, R22): one paragraph is rewritten and the
// rest stays as it was.
func TestLive_ParagraphRegen(t *testing.T) {
	w := newWriting(t, liveClient(t))
	ctx := liveCtx(t)
	id := w.job(t)
	before, err := w.letters.Draft(ctx, id)
	if err != nil {
		explain(t, "drafting a letter", err)
	}
	after, err := w.letters.RegenerateParagraph(ctx, id, letters.PartOpening, 0)
	if err != nil {
		explain(t, "rewriting the opening", err)
	}
	t.Logf("opening before:\n%s\nafter:\n%s", before.Opening, after.Opening)
	if after.Opening == before.Opening || strings.TrimSpace(after.Opening) == "" {
		t.Error("the opening wasn't rewritten")
	}
	if after.Closing != before.Closing || strings.Join(after.Body, "\n") != strings.Join(before.Body, "\n") {
		t.Error("other paragraphs changed")
	}
}

// TestLive_Answers (R69, R25, R97): one answer to a form question, grounded
// in the profile, that passes LeGaJ's checks.
func TestLive_Answers(t *testing.T) {
	w := newWriting(t, liveClient(t))
	ctx := liveCtx(t)
	a, err := w.answers.Generate(ctx, w.job(t), "")
	if err != nil {
		explain(t, "answering a form question", err)
	}
	for i, o := range a.Options {
		t.Logf("answer %d (synthetic data):\n%s", i+1, o)
	}
	if len(a.Options) != 1 {
		t.Fatalf("%d answers, want 1 (R97)", len(a.Options))
	}
}
