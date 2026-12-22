package answers_test

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/bot-bbio/legaj/internal/letters"
	"github.com/bot-bbio/legaj/internal/pipeline"
	"github.com/bot-bbio/legaj/internal/profile"
	"github.com/bot-bbio/legaj/internal/store"
)

// TestR60_AnswerPromptHasProjectsAndSections: answers draw on projects and
// extra sections too, and name the role without a job board's extras.
func TestR60_AnswerPromptHasProjectsAndSections(t *testing.T) {
	f := newFixture(t)
	if _, err := f.prof.Save(ctx, profile.Profile{
		FullName: "Ada Lovelace", Summary: "First programmer.",
		Projects: []profile.Project{{Name: "Bernoulli numbers program"}},
		Sections: []profile.Section{{Title: "Translations", Items: []string{"Menabrea's memoir, 1843"}}},
	}); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := f.db.Tx(ctx, func(tx *sql.Tx) error {
		var err error
		id, err = f.m.CreateLead(ctx, tx, pipeline.NewLead{
			Company: "Acme", Role: "Data Analyst | Remote | $80k", Description: "JD", Source: store.SourcePaste, Materials: store.MaterialsAnswers,
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	f.ai.Push(reply(t, words(120, "Acme"), words(90, "Acme"), words(100, "Acme")))
	if _, err := f.svc.Generate(ctx, id, "Why Acme?"); err != nil {
		t.Fatal(err)
	}
	text := allText(f.ai.Requests()[0])
	i, j := strings.Index(text, letters.BeginProfile), strings.Index(text, letters.EndProfile)
	if i < 0 || j < i {
		t.Fatalf("no profile block:\n%s", text)
	}
	for _, want := range []string{"Bernoulli numbers program", "Translations", "Menabrea's memoir, 1843"} {
		if !strings.Contains(text[i:j], want) {
			t.Errorf("profile block lacks %q", want)
		}
	}
	if !strings.Contains(text, `the "Data Analyst" role at "Acme"`) || strings.Contains(text, "$80k") {
		t.Errorf("task = %q, want the role without the board's extras", text[:i])
	}
}
