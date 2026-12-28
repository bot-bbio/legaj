package main

import (
	"context"
	"fmt"
	"testing"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/jobs"
	"github.com/bot-bbio/legaj/internal/letters"
	"github.com/bot-bbio/legaj/internal/pipeline"
	"github.com/bot-bbio/legaj/internal/store"
)

func TestR23_ReviewQueueMergesJobsAndDrafts(t *testing.T) {
	live := map[int64]store.Application{}
	for id := int64(1); id <= 6; id++ {
		live[id] = store.Application{ID: id, Company: fmt.Sprint("Co", id), Role: "Dev"}
	}
	js := []jobs.Job{
		{ID: 1, AppID: 1, Status: jobs.Failed, Error: "Gemini is busy."}, // retried below
		{ID: 2, AppID: 2, Status: jobs.Failed, Error: "The letter doesn't fit on one page."},
		{ID: 3, AppID: 3, Status: jobs.Done},
		{ID: 4, AppID: 4, Status: jobs.Running},
		{ID: 5, AppID: 1, Status: jobs.Queued},
		{ID: 6, AppID: 5, Status: jobs.Failed, Error: "Gemini is unavailable."},
		{ID: 7, AppID: 99, Status: jobs.Running}, // deleted row
		{ID: 8, AppID: 6, Status: jobs.Done},     // approved directly (Skip review): nothing left
	}
	pending := []letters.Pending{{AppID: 2}, {AppID: 3}, {AppID: 4}, {AppID: 99}}

	got := reviewItems(js, pending, nil, live)
	want := []ReviewItem{
		{AppID: 1, Company: "Co1", Role: "Dev", Status: "queued"},
		{AppID: 2, Company: "Co2", Role: "Dev", Status: "draft", Reason: "The letter doesn't fit on one page."},
		{AppID: 3, Company: "Co3", Role: "Dev", Status: "draft"},
		{AppID: 4, Company: "Co4", Role: "Dev", Status: "running"},
		{AppID: 5, Company: "Co5", Role: "Dev", Status: "failed", Reason: "Gemini is unavailable."},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("review items:\n got %+v\nwant %+v", got, want)
	}
}

// TestR99_StoredFailureJoinsTheQueue: a failure stored on the application
// (R91) is listed when no job or draft says more: after a restart, the
// session's jobs are gone but the reason stays.
func TestR99_StoredFailureJoinsTheQueue(t *testing.T) {
	live := map[int64]store.Application{}
	for id := int64(1); id <= 4; id++ {
		live[id] = store.Application{ID: id, Company: fmt.Sprint("Co", id), Role: "Dev"}
	}
	js := []jobs.Job{{ID: 1, AppID: 1, Status: jobs.Running}}
	failures := map[int64]string{
		1:  "Gemini is busy.",        // being drafted again: running wins
		3:  "Gemini is unavailable.", // only the stored reason
		4:  "",                       // no failure
		99: "Gone.",                  // deleted row
	}
	got := reviewItems(js, nil, failures, live)
	want := []ReviewItem{
		{AppID: 1, Company: "Co1", Role: "Dev", Status: "running"},
		{AppID: 3, Company: "Co3", Role: "Dev", Status: "failed", Reason: "Gemini is unavailable."},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("review items:\n got %+v\nwant %+v", got, want)
	}
}

// TestR99_FailedRowListedWithReason: a letter that couldn't be drafted is
// listed with its stored reason, and its row carries it for Waiting for
// review, until it's dismissed (R91, R99).
func TestR99_FailedRowListedWithReason(t *testing.T) {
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
	// No job: the draft fails outside the session's queue, as after a restart.
	_, derr := svc.Letters.Draft(ctx, res.ID)
	if derr == nil {
		t.Fatal("the draft should fail: no reply is queued")
	}
	reason := apperr.UserMessage(derr)
	l := &LettersAPI{app: app}
	row := func() ApplicationRow {
		t.Helper()
		rows, err := (&PipelineAPI{app: app}).ListApplications()
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			if r.ID == res.ID {
				return r
			}
		}
		t.Fatal("row missing")
		return ApplicationRow{}
	}
	items, err := l.ReviewQueue()
	if err != nil || len(items) != 1 || items[0].Status != "failed" || items[0].Reason != reason {
		t.Fatalf("review queue = %+v, %v; want the failure with %q", items, err, reason)
	}
	if r := row(); r.LetterFailure != reason || r.DraftWaiting {
		t.Fatalf("row = %+v, want its letter failure %q and no draft", r, reason)
	}
	if err := l.Dismiss(res.ID); err != nil {
		t.Fatal(err)
	}
	if items, err := l.ReviewQueue(); err != nil || len(items) != 0 {
		t.Fatalf("after Dismiss: %+v, %v", items, err)
	}
	if r := row(); r.LetterFailure != "" {
		t.Fatalf("after Dismiss the row still carries %q", r.LetterFailure)
	}
}

func TestR23_BulkGenerateSkipsRowsThatDontNeedALetter(t *testing.T) {
	app, _, _ := newTestAppWithLaunches(t)
	_, svc, err := app.services()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	add := func(company string) int64 {
		res, err := svc.Pipeline.PasteJob(ctx, pipeline.PasteInput{Company: company, Role: "Dev"})
		if err != nil {
			t.Fatal(err)
		}
		return res.ID
	}
	lead, applied, answersOnly := add("Acme"), add("Globex"), add("Initech")
	if _, err := svc.Pipeline.SetStage(ctx, []int64{applied}, store.StageApplied); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Pipeline.SetMaterials(ctx, answersOnly, store.MaterialsAnswers); err != nil {
		t.Fatal(err)
	}
	res, err := (&LettersAPI{app: app}).Generate([]int64{lead, applied, answersOnly, 999})
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(res.Queued) != fmt.Sprint([]int64{lead}) {
		t.Fatalf("queued %v, want only the Lead that needs a letter", res.Queued)
	}
	skipped := map[int64]string{}
	for _, s := range res.Skipped {
		skipped[s.AppID] = s.Reason
	}
	for _, id := range []int64{applied, answersOnly, 999} {
		if skipped[id] == "" {
			t.Errorf("row %d not reported as skipped: %+v", id, res.Skipped)
		}
	}
}

// TestR99_RedraftQueuesAReviewJob: Redraft queues a job that stops at
// review, and a row that doesn't need a letter is skipped with its reason.
func TestR99_RedraftQueuesAReviewJob(t *testing.T) {
	app, _, _ := newTestAppWithLaunches(t)
	_, svc, err := app.services()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	add := func(company string) int64 {
		res, err := svc.Pipeline.PasteJob(ctx, pipeline.PasteInput{Company: company, Role: "Dev"})
		if err != nil {
			t.Fatal(err)
		}
		return res.ID
	}
	lead, applied := add("Acme"), add("Globex")
	if _, err := svc.Pipeline.SetStage(ctx, []int64{applied}, store.StageApplied); err != nil {
		t.Fatal(err)
	}
	l := &LettersAPI{app: app}
	res, err := l.Redraft(lead)
	if err != nil || fmt.Sprint(res.Queued) != fmt.Sprint([]int64{lead}) || len(res.Skipped) != 0 {
		t.Fatalf("Redraft(lead) = %+v, %v; want it queued", res, err)
	}
	var review bool
	for _, j := range svc.Jobs.List() {
		if j.AppID == lead {
			review = j.Review
		}
	}
	if !review {
		t.Fatalf("jobs = %+v, want a review job for row %d", svc.Jobs.List(), lead)
	}
	res, err = l.Redraft(applied)
	if err != nil || len(res.Queued) != 0 || len(res.Skipped) != 1 || res.Skipped[0].AppID != applied || res.Skipped[0].Reason == "" {
		t.Fatalf("Redraft(applied) = %+v, %v; want it skipped with a reason", res, err)
	}
}

// TestR52_AWaitingDraftNamesItsModel: the Letter section shows the model
// that wrote the draft; a job running again for the same row hides it until
// the new draft lands.
func TestR52_AWaitingDraftNamesItsModel(t *testing.T) {
	live := map[int64]store.Application{1: {ID: 1, Company: "Acme"}, 2: {ID: 2, Company: "Globex"}}
	js := []jobs.Job{{ID: 1, AppID: 2, Status: jobs.Running}}
	pending := []letters.Pending{{AppID: 1, Model: "gemini-3.1-flash-lite"}, {AppID: 2, Model: "gemini-2.5-flash"}}

	got := reviewItems(js, pending, nil, live)
	want := []ReviewItem{
		{AppID: 2, Company: "Globex", Status: "running"},
		{AppID: 1, Company: "Acme", Status: "draft", Model: "gemini-3.1-flash-lite"},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("review items:\n got %+v\nwant %+v", got, want)
	}
}
