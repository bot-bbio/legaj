package main

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/pipeline"
	"github.com/bot-bbio/legaj/internal/store"
)

// TestR47_RowsCarryANotesPreviewAndTheirDraftWaiting: each Pipeline row
// carries its notes as one short line for the Notes column (R46), and
// whether a letter waits for review, for the "Waiting for review" filter.
func TestR47_RowsCarryANotesPreviewAndTheirDraftWaiting(t *testing.T) {
	app, _ := newTestApp(t)
	_, svc, err := app.services()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	add := func(company, notes string) int64 {
		res, err := svc.Pipeline.PasteJob(ctx, pipeline.PasteInput{Company: company, Role: "Dev"})
		if err != nil {
			t.Fatal(err)
		}
		if notes != "" {
			if err := svc.DB.Tx(ctx, func(tx *sql.Tx) error {
				_, err := tx.ExecContext(ctx, `UPDATE applications SET notes = ? WHERE id = ?`, notes, res.ID)
				return err
			}); err != nil {
				t.Fatal(err)
			}
		}
		return res.ID
	}
	long := strings.Repeat("ż", 300)
	waiting := add("Acme", "Called Mia.\n\n  Second round  next week ")
	reviewed := add("Globex", long)
	plain := add("Initech", "")

	now := store.FormatTime(time.Now())
	letter := func(id int64, status string, version any) {
		if err := svc.DB.Tx(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `INSERT INTO documents (application_id, kind, status, version, body, created_at, updated_at)
				VALUES (?, 'letter', ?, ?, '{}', ?, ?)`, id, status, version, now, now)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	letter(waiting, "draft", nil)
	letter(reviewed, "approved", 1)

	rows, err := (&PipelineAPI{app: app}).ListApplications()
	if err != nil {
		t.Fatal(err)
	}
	byID := map[int64]ApplicationRow{}
	for _, r := range rows {
		byID[r.ID] = r
	}
	if got := byID[waiting]; got.Notes != "Called Mia. Second round next week" || !got.DraftWaiting {
		t.Errorf("Acme: notes %q, waiting %v; want one line and a draft waiting", got.Notes, got.DraftWaiting)
	}
	got := byID[reviewed]
	if got.DraftWaiting || got.LetterVersion != 1 {
		t.Errorf("Globex: waiting %v, letter v%d; want no draft and v1", got.DraftWaiting, got.LetterVersion)
	}
	if want := strings.Repeat("ż", notesPreview-1) + "…"; got.Notes != want {
		t.Errorf("Globex: notes of %d characters, want %d ending in an ellipsis", len([]rune(got.Notes)), notesPreview)
	}
	if got := byID[plain]; got.Notes != "" || got.DraftWaiting {
		t.Errorf("Initech: %+v, want no notes and no draft", got)
	}
}
