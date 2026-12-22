package main

import (
	"context"
	"slices"
	"testing"
)

// TestR68_ModelNoticeShownUntilDismissed: the banner reads the models that
// went away and clears them when the user dismisses it. An empty notice is
// an empty list, never null, so the banner needn't guard for it.
func TestR68_ModelNoticeShownUntilDismissed(t *testing.T) {
	app, _ := newTestApp(t)
	api := &SettingsAPI{app: app}
	if got, err := api.ModelNotice(); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("before: %#v %v, want an empty list", got, err)
	}
	_, svc, err := app.services()
	if err != nil {
		t.Fatal(err)
	}
	const gone = "gemini-9.9-flash" // test data
	if err := svc.Models.Forget(context.Background(), gone); err != nil {
		t.Fatal(err)
	}
	if got, err := api.ModelNotice(); err != nil || !slices.Equal(got, []string{gone}) {
		t.Fatalf("after a 404: %v %v", got, err)
	}
	if err := api.DismissModelNotice(); err != nil {
		t.Fatal(err)
	}
	if got, err := api.ModelNotice(); err != nil || len(got) != 0 {
		t.Fatalf("after dismissing: %v %v", got, err)
	}
}
