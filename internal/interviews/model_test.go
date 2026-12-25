package interviews_test

import (
	"testing"

	"github.com/bot-bbio/legaj/internal/store"
)

// TestR68_QuestionSetRecordsTheModel: suggested questions record the model
// that answered (the fake answers as "fake"), on the application they
// belong to (R85).
func TestR68_QuestionSetRecordsTheModel(t *testing.T) {
	f := newFixture(t)
	fake := f.withAI(t)
	id := f.app(t, store.StageInterviewing)
	f.describe(t, id, posting)
	r, err := f.svc.Add(ctx, round(id, "2026-11-03T18:00"))
	if err != nil {
		t.Fatal(err)
	}
	fake.Push(questions(t, 10))
	if _, err := f.svc.SuggestQuestions(ctx, id, r.ID); err != nil {
		t.Fatal(err)
	}
	var model string
	if err := f.db.Reader().QueryRowContext(ctx, `SELECT questions_model FROM applications WHERE id = ?`, id).Scan(&model); err != nil {
		t.Fatal(err)
	}
	if model != "fake" {
		t.Fatalf("questions model = %q, want the model that answered", model)
	}
}
