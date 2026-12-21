package core_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/ai"
	"github.com/bot-bbio/legaj/internal/ai/aitest"
	"github.com/bot-bbio/legaj/internal/core"
	"github.com/bot-bbio/legaj/internal/testenv"
)

// listingAI is the AI fake plus a model listing (R67). With block set, the
// listing never answers until it's cancelled.
type listingAI struct {
	aitest.Fake
	models  []ai.ModelInfo
	block   bool
	started chan struct{}
	once    sync.Once
}

func (l *listingAI) ListModels(ctx context.Context) ([]ai.ModelInfo, error) {
	l.once.Do(func() { close(l.started) })
	if l.block {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return l.models, nil
}

// TestR67_StartupNeverWaitsForTheModelList: the listing runs in the
// background, and closing LeGaJ cancels one that hangs.
func TestR67_StartupNeverWaitsForTheModelList(t *testing.T) {
	fake := &listingAI{block: true, started: make(chan struct{})}
	o := opts(testenv.Isolate(t), time.Now())
	o.AI = fake
	booted := make(chan *core.Core, 1)
	go func() {
		c, _, err := core.Boot(ctx, o)
		if err != nil {
			t.Error(err)
		}
		booted <- c
	}()
	var c *core.Core
	select {
	case c = <-booted:
	case <-time.After(30 * time.Second):
		t.Fatal("Boot waited for the model listing")
	}
	select {
	case <-fake.started:
	case <-time.After(10 * time.Second):
		t.Fatal("the model list was never refreshed in the background")
	}
	closed := make(chan error, 1)
	go func() { closed <- c.Close() }()
	select {
	case err := <-closed:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Close waited for a hanging model listing")
	}
}

// TestR67_AIRequestsUseTheCatalogsFirstModel: with V2's default Settings
// model (D65), a request goes to the first model of the Automatic order.
func TestR67_AIRequestsUseTheCatalogsFirstModel(t *testing.T) {
	const listedFirst = "gemini-9.9-flash-lite" // test data, not a real model
	fake := &listingAI{
		models:  []ai.ModelInfo{{ID: listedFirst}, {ID: "gemini-9.9-flash"}},
		started: make(chan struct{}),
	}
	o := opts(testenv.Isolate(t), time.Now())
	o.AI = fake
	c, _, err := core.Boot(ctx, o)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	svc, err := c.Ready()
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for svc.Models.Order(ctx)[0] != listedFirst {
		if time.Now().After(deadline) {
			t.Fatalf("the background listing never reached the catalog: %v", svc.Models.Order(ctx))
		}
		time.Sleep(10 * time.Millisecond)
	}
	file, err := svc.Resume.Store(ctx, "cv.pdf", []byte("%PDF-1.7 x\n%%EOF\n"))
	if err != nil {
		t.Fatal(err)
	}
	fake.Push(`{}`)
	_, _ = svc.Resume.Parse(ctx, file.ID) // the reply doesn't matter, the request does
	reqs := fake.Requests()
	if len(reqs) == 0 {
		t.Fatal("no AI request was made")
	}
	if reqs[0].Model != listedFirst {
		t.Fatalf("request went to %q, want the catalog's first model %q", reqs[0].Model, listedFirst)
	}
}

// TestR67_SettingsModelIsTheFirstChoice: a model the user chose in V2's
// Settings goes in front of the Automatic order (D64), through the real
// Settings service.
func TestR67_SettingsModelIsTheFirstChoice(t *testing.T) {
	const chosen = "gemini-9.8-flash" // test data, not a real model
	c, _, err := core.Boot(ctx, opts(testenv.Isolate(t), time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	svc, err := c.Ready()
	if err != nil {
		t.Fatal(err)
	}
	st, err := svc.Settings.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	st.Model = chosen
	if _, err := svc.Settings.Save(ctx, st); err != nil {
		t.Fatal(err)
	}
	if got := svc.Models.Order(ctx); got[0] != chosen {
		t.Fatalf("Order = %v, want the Settings model first", got)
	}
}
