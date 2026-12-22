package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/bot-bbio/legaj/internal/pipeline"
)

// TestR56_V2LettersMoveWhenTheFolderIsChosen: through the app's wiring, a
// letter saved before a folder was chosen moves into Cover Letters when
// the user chooses one, and LetterMove reports it.
func TestR56_V2LettersMoveWhenTheFolderIsChosen(t *testing.T) {
	app, _ := newTestApp(t)
	c, svc, err := app.services()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	s := &SettingsAPI{app: app}
	if m, err := s.LetterMove(); err != nil || m.Moved != 0 || len(m.Failed) != 0 {
		t.Fatalf("before a choice: %+v, %v", m, err)
	}
	res, err := svc.Pipeline.PasteJob(ctx, pipeline.PasteInput{Company: "Acme", Role: "Dev"})
	if err != nil {
		t.Fatal(err)
	}
	v, err := svc.Documents.WriteLetter(ctx, res.ID, testLetter)
	if err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(c.Dir, filepath.FromSlash(v.Path))
	if _, err := os.Stat(old); err != nil {
		t.Fatalf("before a choice the letter is in the data folder: %v", err)
	}
	save := filepath.Join(t.TempDir(), "Jobs")
	if _, err := s.ChooseSaveFolder(save); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(save, "Cover Letters", "Acme - Dev.pdf")); err != nil {
		t.Fatalf("the letter didn't move into Cover Letters: %v", err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("the data folder's copy is still there: %v", err)
	}
	if m, err := s.LetterMove(); err != nil || m.Moved != 1 || len(m.Failed) != 0 {
		t.Fatalf("letter move = %+v, %v", m, err)
	}
}
