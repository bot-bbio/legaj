package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"testing"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/pipeline"
)

// TestR85_QuestionsThroughTheBindings: the job page reads an application's
// questions to ask and whether it has a description to write them from;
// an empty list reaches the UI as [], never null (Wails would send null);
// with no description, Suggest is refused with the reason.
func TestR85_QuestionsThroughTheBindings(t *testing.T) {
	app, _, _ := newTestAppWithLaunches(t)
	_, svc, err := app.services()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	res, err := svc.Pipeline.PasteJob(ctx, pipeline.PasteInput{Company: "Acme", Role: "Dev"})
	if err != nil {
		t.Fatal(err)
	}
	api := &InterviewsAPI{app: app}
	read := func() string {
		t.Helper()
		q, err := api.Questions(res.ID)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(q)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}

	if got := read(); !strings.Contains(got, `"questions":[]`) || !strings.Contains(got, `"hasDescription":false`) {
		t.Fatalf("a new job's questions: %s, want an empty list and no description", got)
	}
	_, err = api.SuggestQuestions(res.ID, 0)
	if apperr.CodeOf(err) != apperr.CodeInvalid || !strings.Contains(apperr.UserMessage(err), "description") {
		t.Fatalf("no description: err = %v, want the reason", err)
	}

	if err := svc.DB.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE applications SET description = 'Build things.',
			questions = '["What does a good first month look like?"]' WHERE id = ?`, res.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if got := read(); !strings.Contains(got, `"questions":["What does a good first month look like?"]`) ||
		!strings.Contains(got, `"hasDescription":true`) {
		t.Fatalf("a saved list: %s, want it with the description noted", got)
	}
	// The picked round reaches the service: one that isn't the job's is
	// refused before any AI call.
	if _, err := api.SuggestQuestions(res.ID, 9999); apperr.CodeOf(err) != apperr.CodeNotFound {
		t.Fatalf("a round that isn't the job's: err = %v, want not found", err)
	}
	if _, err := api.Questions(9999); apperr.CodeOf(err) != apperr.CodeNotFound {
		t.Fatalf("missing row: err = %v, want not found", err)
	}
}
