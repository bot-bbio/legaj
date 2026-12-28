package answers_test

import (
	"testing"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/profile"
	"github.com/bot-bbio/legaj/internal/store"
)

// TestR66_NoAnswersFromAnEmptyProfile: with too little in the profile, no
// answers are generated and nothing is sent to Gemini.
func TestR66_NoAnswersFromAnEmptyProfile(t *testing.T) {
	f := newFixture(t)
	id := f.app(t, "Acme", "Build engines.", store.MaterialsAnswers)
	if _, err := f.prof.Save(ctx, profile.Profile{FullName: "Ada Lovelace"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Generate(ctx, id, "Why Acme?"); apperr.CodeOf(err) != apperr.CodeProfileIncomplete {
		t.Fatalf("err = %v, want profile incomplete", err)
	}
	if n := len(f.ai.Requests()); n != 0 {
		t.Fatalf("%d requests sent from an incomplete profile", n)
	}
}
