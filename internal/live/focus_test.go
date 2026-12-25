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

// TestLive_LetterFocus (R94, R69): with a profile tagged Research and
// Sales whose current job is in sales, a research job's letter names the
// Research-tagged employers (the two LeGaJ features) in at least 4 of 6
// runs. If it fails, nothing is cut: the build stops and brings it to the
// user (D101).
func TestLive_LetterFocus(t *testing.T) {
	w := newWriting(t, liveClient(t))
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
