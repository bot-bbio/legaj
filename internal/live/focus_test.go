//go:build live

package live_test

import (
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/pipeline"
	"github.com/bot-bbio/legaj/internal/profile"
	"github.com/bot-bbio/legaj/internal/store"
)

// focusJD is a synthetic research job: no tag's word is in the company's
// name, so only the role and the description choose the kind.
const (
	focusCompany = "Fabrikam Health"
	focusRole    = "Research Analyst"
	focusJD      = `Fabrikam Health runs clinics in 30 towns and studies how patients use them.
We are hiring a Research Analyst to design patient surveys, run the field research behind them and turn the results into reports for our clinic managers.
You have 3+ years in applied research, you are at home with survey design and statistics, and you write clearly for people who aren't researchers.`
)

// researchJob saves a profile tagged Research and Sales whose current job
// is in sales, and adds the synthetic research job; R94's and R97's live
// checks share them.
func researchJob(t *testing.T, w *writing) int64 {
	t.Helper()
	ctx := liveCtx(t)
	ym := func(y, m int) profile.YearMonth { return profile.YearMonth{Year: y, Month: m} }
	if _, err := w.profile.Save(ctx, profile.Profile{
		FullName: letterName, Email: letterEmail, Phone: letterPhone,
		Summary: "Analyst with years in applied research and, lately, in business-to-business sales.",
		Experiences: []profile.Experience{
			{Company: "Contoso Retail", Title: "Account Manager", Current: true, Start: ym(2022, 3), Tags: []string{"Sales"}, Bullets: []string{
				"Grew a book of 40 business accounts by 22% in two years",
				"Ran quarterly reviews with each account's buyers",
			}},
			{Company: "Lumen Labs", Title: "Research Analyst", Start: ym(2019, 3), End: ym(2022, 2), Tags: []string{"Research"}, Bullets: []string{
				"Designed and ran a 2,000-person survey of commuters, with a 61% response rate",
				"Wrote the statistical reports behind three city transport decisions",
			}},
			{Company: "Tidewater Institute", Title: "Research Assistant", Start: ym(2016, 7), End: ym(2019, 2), Tags: []string{"Research"}, Bullets: []string{
				"Ran field interviews in 12 coastal towns for a study of fishing incomes",
			}},
			{Company: "Northwind Traders", Title: "Sales Associate", Start: ym(2014, 1), End: ym(2016, 6), Tags: []string{"Sales"}, Bullets: []string{
				"Top seller in the store for six months of 2015",
			}},
		},
		Skills: []profile.SkillGroup{{Category: "Methods", Items: []string{"Survey design", "Statistics", "SQL"}}},
	}); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := w.db.Tx(ctx, func(tx *sql.Tx) error {
		var err error
		id, err = w.machine.CreateLead(ctx, tx, pipeline.NewLead{
			Company: focusCompany, Role: focusRole, Description: focusJD, Source: store.SourcePaste, Materials: store.MaterialsBoth,
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return id
}

// TestLive_LetterFocus (R94, R69): with a profile tagged Research and
// Sales whose current job is in sales, a research job's letter names the
// Research-tagged employers (the two LeGaJ features) in at least 4 of 6
// runs. If it fails, nothing is cut: the build stops and brings it to the
// user (D101).
func TestLive_LetterFocus(t *testing.T) {
	w := newWriting(t, liveClient(t))
	ctx := liveCtx(t)
	id := researchJob(t, w)
	focus, err := w.letters.Focus(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if focus.Kind != "Research" || len(focus.Featured) != 2 {
		t.Fatalf("the job's focus is %+v, want Research with its two roles", focus.Focus)
	}
	want := []string{"Lumen Labs", "Tidewater Institute"}
	const runs = 6
	named := 0
	for run := 1; run <= runs; run++ {
		if run > 1 {
			time.Sleep(evalPause) // the free tier's requests per minute
		}
		d, err := w.letters.Draft(liveCtx(t), id) // each draft its own time limit
		if err != nil {
			explain(t, "drafting a letter", err)
		}
		body := strings.Join(d.Body, "\n\n")
		all := true
		for _, employer := range want {
			all = all && strings.Contains(body, employer)
		}
		if all {
			named++
		}
		// The letters are synthetic: they may go to the log.
		t.Logf("run %d (names both: %v):\n%s", run, all, body)
	}
	if named < 4 {
		t.Errorf("the body named both Research-tagged employers in %d of %d runs, want at least 4 (R94)", named, runs)
	}
}

// focusEmployers are researchJob's profile's employers.
var focusEmployers = []string{"Contoso Retail", "Lumen Labs", "Tidewater Institute", "Northwind Traders"}

// firstEmployer is the employer the text names first, or "".
func firstEmployer(text string, employers []string) string {
	first, at := "", -1
	for _, e := range employers {
		if i := strings.Index(text, e); i >= 0 && (at < 0 || i < at) {
			first, at = e, i
		}
	}
	return first
}

// TestLive_AnswersLeadWithFeatured (R97, R69): on researchJob's profile, the
// first employer an answer names is the job's featured one (Lumen Labs,
// the newest Research-tagged role, not the current sales job) in at least
// 4 of 6 runs of each of 2 questions.
func TestLive_AnswersLeadWithFeatured(t *testing.T) {
	w := newWriting(t, liveClient(t))
	id := researchJob(t, w)
	focus, err := w.letters.Focus(liveCtx(t), id)
	if err != nil {
		t.Fatal(err)
	}
	if len(focus.Featured) == 0 || !strings.Contains(focus.Featured[0].Label, "Lumen Labs") {
		t.Fatalf("the job's focus is %+v, want Lumen Labs featured first", focus.Focus)
	}
	const runs = 6
	for _, question := range []string{"", "Tell us about a piece of work you are proud of."} {
		led := 0
		for run := 1; run <= runs; run++ {
			time.Sleep(evalPause) // the free tier's requests per minute
			// Each answer gets its own time limit.
			a, err := w.answers.Generate(liveCtx(t), id, question)
			if err != nil {
				explain(t, "answering a form question", err)
			}
			text := a.Options[0]
			first := firstEmployer(text, focusEmployers)
			if first == "Lumen Labs" {
				led++
			}
			// The answers are synthetic: they may go to the log.
			t.Logf("%q run %d (first employer %q):\n%s", a.Question, run, first, text)
		}
		if led < 4 {
			t.Errorf("%q: the first employer named was the featured one in %d of %d runs, want at least 4 (R97)", question, led, runs)
		}
	}
}
