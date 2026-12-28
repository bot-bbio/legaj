package main

import (
	"strings"
	"testing"

	"github.com/bot-bbio/legaj/internal/profile"
)

// TestR66_WritingReadyThroughTheBinding: the letter and answers screens can
// ask, before any request, whether the profile is enough to write from,
// and show the reason with a link to Profile.
func TestR66_WritingReadyThroughTheBinding(t *testing.T) {
	app, _ := newRereadApp(t)
	api := &ProfileAPI{app: app}
	got, err := api.WritingReady()
	if err != nil || got.Ready || !strings.Contains(got.Reason, "Profile") {
		t.Fatalf("empty profile: %+v, %v; want not ready, naming Profile", got, err)
	}
	if _, err := api.SaveProfile(profile.Profile{FullName: "Ada Lovelace", Summary: "First programmer."}); err != nil {
		t.Fatal(err)
	}
	if got, err := api.WritingReady(); err != nil || !got.Ready || got.Reason != "" {
		t.Fatalf("filled profile: %+v, %v; want ready, no reason", got, err)
	}
}
