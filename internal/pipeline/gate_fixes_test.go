package pipeline_test

import (
	"database/sql"
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/store"
)

// TestR49_BulkMoveFromAnyStage: one bulk move takes rows from Rejected,
// Ghosted, Offer and Lead to Applied; none is refused (R49, R12).
func TestR49_BulkMoveFromAnyStage(t *testing.T) {
	sf := newSvc(t)
	rejected := sf.add(t, "A", "r", "")
	ghosted := sf.add(t, "B", "r", "")
	offer := sf.add(t, "C", "r", "")
	lead := sf.add(t, "D", "r", "")
	for id, stage := range map[int64]store.Stage{rejected: store.StageRejected, ghosted: store.StageGhosted, offer: store.StageOffer} {
		if _, err := sf.svc.SetStage(ctx, []int64{id}, stage); err != nil {
			t.Fatal(err)
		}
	}

	res, err := sf.svc.SetStage(ctx, []int64{offer, lead, ghosted, rejected}, store.StageApplied)
	if err != nil {
		t.Fatal(err)
	}
	if !eq(res.Changed, []int64{rejected, ghosted, offer, lead}) || len(res.Skipped) != 0 {
		t.Fatalf("bulk move = %+v; want every row moved", res)
	}
	for _, id := range []int64{rejected, ghosted, offer, lead} {
		if a, _ := sf.svc.Get(ctx, id); a.Stage != store.StageApplied {
			t.Fatalf("row %d is %s", id, a.Stage)
		}
	}
}

func TestR10_ResumePinnedOnlyAtFirstApply(t *testing.T) {
	sf := newSvc(t)
	id := sf.add(t, "Acme", "Dev", "")
	if _, err := sf.svc.SetStage(ctx, []int64{id}, store.StageApplied); err != nil {
		t.Fatal(err)
	}
	// The user uploads a resume only after applying...
	sf.uploadResume(t, "resumes/later.pdf", sf.t0.Add(time.Hour))
	// ...and the row moves on.
	if _, err := sf.svc.SetStage(ctx, []int64{id}, store.StageInterviewing); err != nil {
		t.Fatal(err)
	}
	var pin sql.NullInt64
	if err := sf.db.Reader().QueryRowContext(ctx, `SELECT resume_file_id FROM applications WHERE id = ?`, id).Scan(&pin); err != nil {
		t.Fatal(err)
	}
	if pin.Valid {
		t.Fatal("a resume uploaded after applying was pinned as the one applied with")
	}
	_, err := sf.svc.ResumeFor(ctx, id)
	if apperr.CodeOf(err) != apperr.CodeNotFound {
		t.Fatalf("err = %v; LeGaJ must say it doesn't know which resume was sent", err)
	}
}

func TestR13_UndoMergeKeepsTheLiveRowConsistentAndAnnounced(t *testing.T) {
	sf := newSvc(t)
	const u = "https://jobs.example/10"
	first := sf.add(t, "Acme", "Dev", u)
	if _, err := sf.svc.SetStage(ctx, []int64{first}, store.StageApplied); err != nil {
		t.Fatal(err)
	}
	sf.round(t, first, sf.t0.Add(48*time.Hour))
	res, err := sf.svc.Delete(ctx, []int64{first})
	if err != nil {
		t.Fatal(err)
	}
	second := sf.add(t, "Acme", "Dev", u)
	before := len(sf.rec.Events())

	if _, err := sf.svc.Undo(ctx, res.UndoID); err != nil {
		t.Fatal(err)
	}
	// The live row now owns an interview round, so it moved to Interviewing
	// through the state machine, as adding a round does (R30)...
	a, err := sf.svc.Get(ctx, second)
	if err != nil {
		t.Fatal(err)
	}
	if a.Stage != store.StageInterviewing {
		t.Fatalf("live row stage = %s, want interviewing", a.Stage)
	}
	// ...without importing the old row's contradictory history.
	if n := count(t, sf.db, `SELECT count(*) FROM stage_events WHERE application_id = ? AND from_stage IS NULL`, second); n != 1 {
		t.Fatalf("live row has %d creation events, want 1", n)
	}
	// And open views of the live row hear about it.
	found := false
	for _, e := range sf.rec.Events()[before:] {
		for _, id := range e.Payload.(events.Changed).IDs {
			if id == second {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("no change event for the row that received the merged children")
	}
}

func TestR13_UndoMovesChildrenOfAReaddedRowInsteadOfLosingThem(t *testing.T) {
	sf := newSvc(t)
	const u = "https://jobs.example/9"
	first := sf.add(t, "Acme", "Dev", u)
	addChildren(t, sf, first)
	// an approved letter v1 on the old row
	now := store.FormatTime(sf.t0)
	if err := sf.db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO documents (application_id, kind, status, version, body, file_path, created_at, updated_at, approved_at)
			VALUES (?, 'letter', 'approved', 1, '{}', 'documents/a_v1.pdf', ?, ?, ?)`, first, now, now, now)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	res, err := sf.svc.Delete(ctx, []int64{first})
	if err != nil {
		t.Fatal(err)
	}
	second := sf.add(t, "Acme", "Dev", u) // re-pasted within the window
	if err := sf.db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO documents (application_id, kind, status, version, body, file_path, created_at, updated_at, approved_at)
			VALUES (?, 'letter', 'approved', 1, '{}', 'documents/b_v1.pdf', ?, ?, ?)`, second, now, now, now)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	undo, err := sf.svc.Undo(ctx, res.UndoID)
	if err != nil {
		t.Fatal(err)
	}
	if len(undo.Skipped) != 1 || undo.Skipped[0] != first || len(undo.MergedInto) != 1 || undo.MergedInto[0] != second {
		t.Fatalf("undo = %+v", undo)
	}
	sf.timers.fireAll() // the old row is purged...
	// ...but nothing it owned is lost.
	if n := count(t, sf.db, `SELECT count(*) FROM rounds WHERE application_id = ?`, second); n != 1 {
		t.Fatalf("%d rounds on the re-added row, want the old row's 1", n)
	}
	if n := count(t, sf.db, `SELECT count(*) FROM documents WHERE application_id = ? AND version IS NOT NULL`, second); n != 2 {
		t.Fatalf("%d approved letters, want both versions kept", n)
	}
	if n := count(t, sf.db, `SELECT count(DISTINCT version) FROM documents WHERE application_id = ? AND version IS NOT NULL`, second); n != 2 {
		t.Fatal("moved letter versions collide with the re-added row's")
	}
}
