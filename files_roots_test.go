package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/bot-bbio/legaj/internal/apphome"
)

// TestR57_TheSaveFolderJoinsTheRootsOnceChosen: until the user chooses a
// save folder, LeGaJ opens files only in its data folder and changes none
// (the default Documents\LeGaJ included); once chosen, the save folder
// opens and changes too.
func TestR57_TheSaveFolderJoinsTheRootsOnceChosen(t *testing.T) {
	app, _, opened := newTestAppWithLaunches(t)
	c, svc, err := app.services()
	if err != nil {
		t.Fatal(err)
	}
	put := func(path string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("%PDF-1.7\n%%EOF\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	atDefault := filepath.Join(os.Getenv(apphome.DocumentsEnvVar), "LeGaJ", "Cover Letters", "a.pdf")
	put(atDefault)
	if err := c.Opener.OpenFile(atDefault); err == nil {
		t.Fatal("opened a file in the default folder before it was chosen")
	}
	if _, err := svc.Files.Rename(context.Background(), atDefault, "b.pdf"); err == nil {
		t.Fatal("renamed a file in the default folder before it was chosen")
	}
	target := filepath.Join(t.TempDir(), "Jobs")
	if _, err := (&SettingsAPI{app: app}).ChooseSaveFolder(target); err != nil {
		t.Fatal(err)
	}
	inside := filepath.Join(target, "Cover Letters", "a.pdf")
	put(inside)
	if err := c.Opener.OpenFile(inside); err != nil {
		t.Fatalf("open in the chosen folder: %v", err)
	}
	if _, err := svc.Files.Rename(context.Background(), inside, "b.pdf"); err != nil {
		t.Fatalf("rename in the chosen folder: %v", err)
	}
	if len(opened.targets) != 1 {
		t.Fatalf("launched %q", opened.targets)
	}
}

// TestR57_FileChangesStayInTheSaveFolder: the Files tab's rename, delete
// and copy reach only the save folder; LeGaJ's own data folder (its
// database, backups, logs and stored resumes) never goes through them
// (gate 44, G44-R4).
func TestR57_FileChangesStayInTheSaveFolder(t *testing.T) {
	app, _, _ := newTestAppWithLaunches(t)
	c, svc, err := app.services()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (&SettingsAPI{app: app}).ChooseSaveFolder(filepath.Join(t.TempDir(), "Jobs")); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	own := filepath.Join(c.Dir, "resumes", "cv.pdf")
	if err := os.MkdirAll(filepath.Dir(own), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(own, []byte("%PDF-1.7\n%%EOF\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	api := &FilesAPI{app: app}
	for _, path := range []string{own, filepath.Join(c.Dir, "legaj.db")} {
		if _, err := api.RenameFile(path, "x.pdf"); err == nil {
			t.Errorf("renamed %s", path)
		}
		if err := api.DeleteFile(path); err == nil {
			t.Errorf("binned %s", path)
		}
		if err := api.DeleteFilePermanently(path); err == nil {
			t.Errorf("deleted %s", path)
		}
		if _, err := svc.Files.CopyTo(ctx, path, t.TempDir()); err == nil {
			t.Errorf("copied %s", path)
		}
		if _, err := os.Stat(path); err != nil {
			t.Errorf("%s is gone: %v", path, err)
		}
	}
}
