package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// TestR56_NoLettersStayedIsAnEmptyList: with nothing left in the data
// folder (no move yet, or every letter moved), the move reaches the UI
// with an empty list, never null, which Settings would fail on (gate 44,
// G44R2-R1).
func TestR56_NoLettersStayedIsAnEmptyList(t *testing.T) {
	app, _, _ := newTestAppWithLaunches(t)
	api := &SettingsAPI{app: app}
	check := func(when string) {
		t.Helper()
		m, err := api.LetterMove()
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), `"failed":[]`) {
			t.Fatalf("%s: %s", when, raw)
		}
	}
	check("before any folder is chosen")
	if _, err := api.ChooseSaveFolder(filepath.Join(t.TempDir(), "Jobs")); err != nil {
		t.Fatal(err)
	}
	check("after a move with nothing to move")
}
