package letters_test

import "testing"

// TestR68_LetterRecordsTheModel: a draft records the model that answered
// (the fake answers as "fake"; the request named "gemini-test", and the
// chain may pick another), and its approved version keeps it.
func TestR68_LetterRecordsTheModel(t *testing.T) {
	f := newFixture(t)
	id := f.app(t, "Acme", "JD")
	f.draft(t, id, "Acme")
	var model string
	if err := f.db.Reader().QueryRowContext(ctx, `SELECT model FROM documents WHERE application_id = ? AND status = 'draft'`, id).Scan(&model); err != nil {
		t.Fatal(err)
	}
	if model != "fake" {
		t.Fatalf("draft model = %q, want the model that answered", model)
	}
	if _, err := f.svc.Approve(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := f.db.Reader().QueryRowContext(ctx, `SELECT model FROM documents WHERE application_id = ? AND status = 'approved'`, id).Scan(&model); err != nil {
		t.Fatal(err)
	}
	if model != "fake" {
		t.Fatalf("approved letter model = %q, want the draft's", model)
	}
}
