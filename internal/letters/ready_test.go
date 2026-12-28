package letters_test

import (
	"testing"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/letters"
	"github.com/bot-bbio/legaj/internal/profile"
)

// TestR66_NoLetterFromAnEmptyProfile: with too little in the profile, no
// letter is drafted, regenerated or generated in bulk, and nothing is
// sent to Gemini.
func TestR66_NoLetterFromAnEmptyProfile(t *testing.T) {
	for name, p := range map[string]profile.Profile{
		"no name":               {Experiences: []profile.Experience{{Company: "Babbage & Co", Title: "Analyst"}}},
		"nothing to write from": {FullName: "Ada Lovelace", Email: "ada@example.com"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			id := f.app(t, "Acme", "Build engines.")
			f.ai.Push(reply(t, "Acme"))
			if _, err := f.svc.Draft(ctx, id); err != nil {
				t.Fatal(err) // a draft from the full profile, to regenerate below
			}
			if _, err := f.prof.Save(ctx, p); err != nil {
				t.Fatal(err)
			}
			sent := len(f.ai.Requests())
			_, draftErr := f.svc.Draft(ctx, id)
			genErr := f.svc.Generate(ctx, id) // the bulk job
			_, regenErr := f.svc.RegenerateParagraph(ctx, id, letters.PartOpening, 0)
			for what, err := range map[string]error{"draft": draftErr, "bulk": genErr, "regenerate": regenErr} {
				if apperr.CodeOf(err) != apperr.CodeProfileIncomplete {
					t.Errorf("%s: err = %v, want profile incomplete", what, err)
				}
			}
			if n := len(f.ai.Requests()); n != sent {
				t.Fatalf("%d requests sent from an incomplete profile", n-sent)
			}
		})
	}
}
