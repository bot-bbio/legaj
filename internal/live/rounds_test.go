//go:build live

package live_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/clip"
	"github.com/bot-bbio/legaj/internal/clip/extract"
	"github.com/bot-bbio/legaj/internal/interviews"
	"github.com/bot-bbio/legaj/internal/pipeline"
	"github.com/bot-bbio/legaj/internal/store"
)

// TestLive_InterviewQuestions (R69, R32): questions to ask in a round of
// the synthetic job, 8 to 12 of them, that pass LeGaJ's checks.
func TestLive_InterviewQuestions(t *testing.T) {
	provider := liveClient(t)
	w := newWriting(t, provider)
	ctx := liveCtx(t)
	id := w.job(t)
	if err := w.db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE applications SET stage = ? WHERE id = ?`, string(store.StageInterviewing), id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	svc := interviews.NewService(interviews.Config{
		DB: w.db, Bus: w.bus, Machine: w.machine, Now: time.Now, AI: provider, Profile: w.profile,
		Model: func(context.Context) string { return liveModel() },
	})
	r, err := svc.Add(ctx, interviews.RoundInput{AppID: id, Local: "2026-11-03T18:00", Zone: "America/Chicago", DurationMin: 45, Kind: "video"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.SuggestQuestions(ctx, r.ID)
	if err != nil {
		explain(t, "suggesting questions to ask", err)
	}
	for i, q := range got.Questions {
		t.Logf("question %d: %s", i+1, q)
	}
	if n := len(got.Questions); n < interviews.MinQuestions || n > interviews.MaxQuestions {
		t.Fatalf("%d questions, want %d to %d", n, interviews.MinQuestions, interviews.MaxQuestions)
	}
}

// TestLive_ClipEnrichment (R69, R19): a clip whose page gives neither the
// company nor the role gets both from Gemini, as the posting writes them.
func TestLive_ClipEnrichment(t *testing.T) {
	provider := liveClient(t)
	w := newWriting(t, provider)
	ctx := liveCtx(t)
	pipe := pipeline.NewService(pipeline.Config{DB: w.db, Bus: w.bus, Machine: w.machine, Now: time.Now})
	in := clip.New(clip.Config{
		Pipeline: pipe, AI: provider, Profile: w.profile,
		Model: func(context.Context) string { return liveModel() },
	})
	t.Cleanup(in.Close)
	res, err := in.Save(ctx, extract.Page{URL: "https://careers.example.com/jobs/4821", Text: liveJD})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Enriching {
		t.Fatalf("nothing was left to ask Gemini: the page gave %q and %q", res.Company, res.Role)
	}
	deadline := time.Now().Add(2 * time.Minute)
	for {
		app, err := pipe.Get(ctx, res.ID)
		if err != nil {
			t.Fatal(err)
		}
		if app.Company != "" && app.Role != "" {
			t.Logf("enriched: %q, %q, %q", app.Company, app.Role, app.Location)
			if !strings.Contains(app.Company, "Northwind") || !strings.Contains(app.Role, "Operations Analyst") {
				t.Fatalf("enriched with %q and %q, not the posting's company and role", app.Company, app.Role)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("not enriched within 2 minutes (a failure is only logged): %+v", app)
		}
		time.Sleep(time.Second)
	}
}
