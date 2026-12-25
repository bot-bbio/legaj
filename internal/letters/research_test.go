package letters_test

import (
	"strings"
	"testing"

	"github.com/bot-bbio/legaj/internal/letters"
	"github.com/bot-bbio/legaj/internal/profile"
	"github.com/bot-bbio/legaj/internal/store"
)

// TestR93_PromptCarriesResearch: the PROFILE block that letters, answers
// and questions all carry has the Research entries, inside the block and
// without their tags. A profile with no research sends no research key,
// so its prompts are as they were.
func TestR93_PromptCarriesResearch(t *testing.T) {
	app := store.Application{Company: "Acme", Role: "Analyst", Description: "Analyse."}
	p := profile.Profile{
		FullName: "Ada King",
		Research: []profile.Project{{
			Name: "Ridership & weather study", Description: "Bus ridership against rainfall.", Technologies: []string{"R"},
			Details: []string{"Found a 12% drop on wet days."}, Tags: []string{"Zeppelinwork"},
		}},
	}
	blocks, err := letters.DataBlocks(app, p)
	if err != nil {
		t.Fatal(err)
	}
	begin, end := strings.Index(blocks, letters.BeginProfile), strings.Index(blocks, letters.EndProfile)
	if begin < 0 || end < begin {
		t.Fatalf("no PROFILE block:\n%s", blocks)
	}
	inside := blocks[begin:end]
	for _, kept := range []string{`"research"`, "Ridership & weather study", "Bus ridership against rainfall.", "Found a 12% drop on wet days."} {
		if !strings.Contains(inside, kept) {
			t.Errorf("the PROFILE block lacks %s:\n%s", kept, blocks)
		}
	}
	if strings.Contains(blocks, "Zeppelinwork") || strings.Contains(blocks, `"tags"`) {
		t.Errorf("research tags were sent:\n%s", blocks)
	}

	p.Research = nil
	none, err := letters.DataBlocks(app, p)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(none, "research") {
		t.Errorf("a profile without research sends a research key:\n%s", none)
	}
}

// TestR93_AResearchNameMayBeNamed: a Research entry the profile names is
// the user's own history, as a project is (R72): a letter may name it,
// even when the name holds words for a job site ("Job Board").
func TestR93_AResearchNameMayBeNamed(t *testing.T) {
	f := newFixture(t)
	if _, err := f.prof.Save(ctx, profile.Profile{
		FullName: "Ada Lovelace", Summary: "Researcher.",
		Research: []profile.Project{{Name: "Campus Job Board Survey"}},
	}); err != nil {
		t.Fatal(err)
	}
	id := f.app(t, "Acme", "JD")
	f.ai.Push(reply(t, "Acme", func(m map[string]any) {
		m["body"] = []any{"My Campus Job Board Survey measured how students find work.", "I can bring that rigour to Acme."}
	}))
	if _, err := f.svc.Draft(ctx, id); err != nil || len(f.ai.Requests()) != 1 {
		t.Fatalf("a letter naming the profile's research: %v, %d requests", err, len(f.ai.Requests()))
	}
}
