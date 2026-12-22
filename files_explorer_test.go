package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/bot-bbio/legaj/internal/files"
)

// TestR80_ShowInExplorerOpensTheSaveFolderItself: Settings' Show in
// Explorer opens the chosen save folder, and Files' Show in Explorer opens
// it for a file at its top level (gate 44, G44-R1).
func TestR80_ShowInExplorerOpensTheSaveFolderItself(t *testing.T) {
	app, _, opened := newTestAppWithLaunches(t)
	save := filepath.Join(t.TempDir(), "Jobs")
	settings := &SettingsAPI{app: app}
	if _, err := settings.ChooseSaveFolder(save); err != nil {
		t.Fatal(err)
	}
	if err := settings.ShowSaveFolder(); err != nil {
		t.Fatalf("Show in Explorer for the save folder: %v", err)
	}
	top := filepath.Join(save, "notes.txt")
	if err := os.WriteFile(top, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (&FilesAPI{app: app}).ShowInExplorer(top); err != nil {
		t.Fatalf("Show in Explorer for a file at the top: %v", err)
	}
	if len(opened.targets) != 2 || !files.Same(opened.targets[0], save) || !files.Same(opened.targets[1], save) {
		t.Fatalf("opened %q", opened.targets)
	}
}
