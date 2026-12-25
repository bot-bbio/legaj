package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/followups"
	"github.com/bot-bbio/legaj/internal/pipeline"
	"github.com/bot-bbio/legaj/internal/profile"
)

// TestR84_FollowupListsAreEmptyNotNull: a draft with nothing to fix and
// nothing to warn about reaches the UI with empty lists, never null, which
// the composer would fail on (G44R2-R1); so does a switched one, and the
// draft says which due item it answers.
func TestR84_FollowupListsAreEmptyNotNull(t *testing.T) {
	app, _, _ := newTestAppWithLaunches(t)
	_, svc, err := app.services()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := svc.Profile.Save(ctx, profile.Profile{FullName: "Ada Lovelace"}); err != nil {
		t.Fatal(err)
	}
	res, err := svc.Pipeline.PasteJob(ctx, pipeline.PasteInput{Company: "Acme", Role: "Dev"})
	if err != nil {
		t.Fatal(err)
	}
	api := &FollowupsAPI{app: app}
	asJSON := func(v followups.DraftView) string {
		t.Helper()
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	empty := func(when, got string) {
		t.Helper()
		if !strings.Contains(got, `"problems":[]`) || !strings.Contains(got, `"warnings":[]`) {
			t.Fatalf("%s: %s, want empty lists", when, got)
		}
	}

	d, err := api.Draft("custom", res.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := asJSON(d)
	empty("a new custom draft", got)
	if !strings.Contains(got, `"due":{"kind":"none","roundId":0}`) {
		t.Fatalf("a custom draft answers no due item: %s", got)
	}
	in := followups.DraftInput{Kind: d.Kind, AppID: d.AppID, RoundID: d.RoundID, To: d.To, Subject: d.Subject, Body: d.Body, Due: d.Due}
	saved, err := api.SaveDraft(in)
	if err != nil {
		t.Fatal(err)
	}
	empty("a saved draft", asJSON(saved))

	sw, err := api.Switch(in, "check_in")
	if err != nil {
		t.Fatal(err)
	}
	got = asJSON(sw)
	empty("a switched draft", got)
	if !strings.Contains(got, `"kind":"check_in"`) {
		t.Fatalf("switched: %s", got)
	}
	if _, err := api.Switch(in, "postcard"); apperr.CodeOf(err) != apperr.CodeInvalid {
		t.Fatalf("a switch to an unknown kind: err = %v, want invalid", err)
	}
}
