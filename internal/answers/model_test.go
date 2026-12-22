package answers_test

import (
	"testing"

	"github.com/bot-bbio/legaj/internal/store"
)

// TestR68_AnswerSetRecordsTheModel: generated options record the model
// that answered (the fake answers as "fake").
func TestR68_AnswerSetRecordsTheModel(t *testing.T) {
	f := newFixture(t)
	id := f.app(t, "Acme", "Acme builds engines.", store.MaterialsAnswers)
	f.ai.Push(reply(t, words(120, "Acme"), words(80, "Acme"), words(160, "Acme")))
	a, err := f.svc.Generate(ctx, id, "")
	if err != nil {
		t.Fatal(err)
	}
	var model string
	if err := f.db.Reader().QueryRowContext(ctx, `SELECT model FROM answers WHERE id = ?`, a.ID).Scan(&model); err != nil {
		t.Fatal(err)
	}
	if model != "fake" {
		t.Fatalf("answer model = %q, want the model that answered", model)
	}

	// Answering the same question again replaces the options, and the
	// model with them.
	f.ai.Model = "gemini-9.9-flash"
	f.ai.Push(reply(t, words(120, "Acme"), words(80, "Acme"), words(160, "Acme")))
	again, err := f.svc.Generate(ctx, id, "")
	if err != nil {
		t.Fatal(err)
	}
	if again.ID != a.ID {
		t.Fatalf("regenerated answer is row %d, want the same row %d", again.ID, a.ID)
	}
	if err := f.db.Reader().QueryRowContext(ctx, `SELECT model FROM answers WHERE id = ?`, a.ID).Scan(&model); err != nil {
		t.Fatal(err)
	}
	if model != "gemini-9.9-flash" {
		t.Fatalf("regenerated answer model = %q, want the model that answered again", model)
	}
}
