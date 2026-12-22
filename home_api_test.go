package main

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/pipeline"
	"github.com/bot-bbio/legaj/internal/store"
)

// TestR45_HomeCountsEveryStageAndTheDraftsWaiting: Home's numbers come from
// one call: a count for every stage, the closed ones included, and the
// letters waiting for review on live applications only.
func TestR45_HomeCountsEveryStageAndTheDraftsWaiting(t *testing.T) {
	app, _ := newTestApp(t)
	_, svc, err := app.services()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	add := func(company string, stage store.Stage) int64 {
		res, err := svc.Pipeline.PasteJob(ctx, pipeline.PasteInput{Company: company, Role: "Dev"})
		if err != nil {
			t.Fatal(err)
		}
		if stage != store.StageLead {
			if _, err := svc.Pipeline.SetStage(ctx, []int64{res.ID}, stage); err != nil {
				t.Fatal(err)
			}
		}
		return res.ID
	}
	acme, globex := add("Acme", store.StageLead), add("Globex", store.StageReady)
	approved := add("Initech", store.StageApplied)
	add("Umbrella", store.StageGhosted)
	add("Hooli", store.StageRejected)
	gone := add("Vandelay", store.StageLead)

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
	letter(acme, "draft", nil)
	letter(globex, "draft", nil)
	letter(approved, "approved", 1) // reviewed already
	letter(gone, "draft", nil)
	if _, err := svc.Pipeline.Delete(ctx, []int64{gone}); err != nil {
		t.Fatal(err)
	}

	st, err := (&PipelineAPI{app: app}).PipelineStats()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"lead": 1, "ready": 1, "applied": 1, "interviewing": 0, "offer": 0, "rejected": 1, "withdrawn": 0, "ghosted": 1}
	for stage, n := range want {
		if got, ok := st.Counts[stage]; !ok || got != n {
			t.Errorf("%s: %d (listed %v), want %d", stage, got, ok, n)
		}
	}
	if st.Total != 5 {
		t.Errorf("total %d, want 5 (the deleted row doesn't count)", st.Total)
	}
	if st.DraftsWaiting != 2 {
		t.Errorf("drafts waiting %d, want 2 (Acme and Globex; not the approved letter or the deleted row's)", st.DraftsWaiting)
	}
}
