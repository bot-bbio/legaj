package core_test

import (
	"strings"
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/ai/aitest"
	"github.com/bot-bbio/legaj/internal/core"
	"github.com/bot-bbio/legaj/internal/jobs"
	"github.com/bot-bbio/legaj/internal/pipeline"
	"github.com/bot-bbio/legaj/internal/profile"
	"github.com/bot-bbio/legaj/internal/store"
	"github.com/bot-bbio/legaj/internal/testenv"
)

// TestR66_BulkLettersFromAnEmptyProfileFailWithTheReason: in a bulk run,
// every letter from an incomplete profile fails with the reason and
// nothing reaches Gemini; the queue goes on, and once the profile is
// filled in the next letter is written.
func TestR66_BulkLettersFromAnEmptyProfileFailWithTheReason(t *testing.T) {
	fake := &aitest.Fake{}
	o := opts(testenv.Isolate(t), time.Now())
	o.AI = fake
	c, _, err := core.Boot(ctx, o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	svc, err := c.Ready()
	if err != nil {
		t.Fatal(err)
	}
	lead := func(company string) int64 {
		t.Helper()
		id, err := svc.Pipeline.Create(ctx, pipeline.NewLead{
			Company: company, Role: "Engineer", Description: "Build engines.", Source: store.SourcePaste,
		})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	settled := func(ids ...int64) map[int64]jobs.Job {
		t.Helper()
		got := map[int64]jobs.Job{}
		waitFor(t, "the jobs to finish", func() bool {
			for _, j := range svc.Jobs.List() {
				if j.Status == jobs.Failed || j.Status == jobs.Done {
					got[j.AppID] = j
				}
			}
			for _, id := range ids {
				if _, ok := got[id]; !ok {
					return false
				}
			}
			return true
		})
		return got
	}

	a, b := lead("Acme"), lead("Globex")
	svc.Jobs.Enqueue([]int64{a, b})
	for _, j := range settled(a, b) {
		if j.Status != jobs.Failed || !strings.Contains(j.Error, "Profile") || j.Attempts != 1 {
			t.Errorf("job %+v: want failed once, naming Profile", j)
		}
	}
	if n := len(fake.Requests()); n != 0 {
		t.Fatalf("%d requests sent from an empty profile", n)
	}

	if _, err := svc.Profile.Save(ctx, profile.Profile{FullName: "Ada Lovelace", Summary: "First programmer."}); err != nil {
		t.Fatal(err)
	}
	next := lead("Initech")
	svc.Jobs.Enqueue([]int64{next})
	if j := settled(next)[next]; strings.Contains(j.Error, "Profile") {
		t.Fatalf("job %+v still refused after the profile was filled in", j)
	}
	if len(fake.Requests()) == 0 {
		t.Fatal("no request sent once the profile was filled in")
	}
}
