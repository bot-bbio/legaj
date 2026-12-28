package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/apphome"
)

// TestR54_SaveFolderThroughTheBindings: until the user chooses, the save
// folder is Documents\LeGaJ and nothing is made there, even with a resume
// on file (an upgrade asks first, D62). The dialog asks for a folder; a
// pick is checked; a choice makes the folders and copies the resume.
func TestR54_SaveFolderThroughTheBindings(t *testing.T) {
	app, _ := newTestApp(t)
	const resumePDF = "%PDF-1.7\nGrace's resume\n%%EOF\n"
	pdf := filepath.Join(t.TempDir(), "My CV.pdf")
	if err := os.WriteFile(pdf, []byte(resumePDF), 0o600); err != nil {
		t.Fatal(err)
	}
	app.pickFile = func(context.Context, fileDialog) (string, error) { return pdf, nil }
	if res, err := (&OnboardingAPI{app: app}).UploadResume(); err != nil || res.File.ID == 0 {
		t.Fatalf("upload: %+v, %v", res, err)
	}

	s := &SettingsAPI{app: app}
	f, err := s.SaveFolder()
	if err != nil || f.Chosen || f.Path != filepath.Join(os.Getenv(apphome.DocumentsEnvVar), "LeGaJ") {
		t.Fatalf("save folder = %+v, %v; want the unchosen default", f, err)
	}
	if _, err := os.Stat(f.Path); !os.IsNotExist(err) {
		t.Fatalf("the default folder was made before a choice: %v", err)
	}

	var asked []fileDialog
	picked := ""
	app.pickFile = func(_ context.Context, d fileDialog) (string, error) {
		asked = append(asked, d)
		return picked, nil
	}
	if p, err := s.PickSaveFolder(); err != nil || !p.Cancelled {
		t.Fatalf("a closed dialog: %+v, %v", p, err)
	}
	// A picked folder saves to a LeGaJ folder inside it (R101).
	picked = filepath.Join(t.TempDir(), "Jobs")
	target := filepath.Join(picked, "LeGaJ")
	p, err := s.PickSaveFolder()
	if err != nil || p.Cancelled || p.Current || !p.Check.OK || p.Check.Exists || p.Check.Path != target {
		t.Fatalf("pick = %+v, %v; want %s", p, err, target)
	}
	picked = pdf // a file, not a folder: checked, and refused with the reason
	if p, err := s.PickSaveFolder(); err != nil || p.Cancelled || p.Check.OK || !strings.Contains(p.Check.Reason, "file") {
		t.Fatalf("pick a file = %+v, %v", p, err)
	}
	if len(asked) != 3 || !asked[0].Folder || asked[0].Title == "" {
		t.Fatalf("dialogs asked = %+v, want a folder dialog", asked)
	}
	if c, err := s.CheckSaveFolder(`Documents\Jobs`); err != nil || c.OK || c.Reason == "" {
		t.Fatalf("check a relative path = %+v, %v", c, err)
	}

	if _, err := s.ChooseSaveFolder(`Documents\Jobs`); !strings.Contains(apperr.UserMessage(err), "full path") {
		t.Fatalf("choose a relative path: %v", err)
	}
	got, err := s.ChooseSaveFolder(target)
	if err != nil || !got.Chosen || got.Path != target {
		t.Fatalf("choose = %+v, %v", got, err)
	}
	if b, err := os.ReadFile(filepath.Join(target, "Resumes", "My CV.pdf")); err != nil || string(b) != resumePDF {
		t.Fatalf("the resume wasn't copied: %q, %v", b, err)
	}
	if again, err := s.SaveFolder(); err != nil || again != got {
		t.Fatalf("read back %+v, %v", again, err)
	}

	// The save folder, a folder inside it, or the folder holding it picked
	// again changes nothing (R101, SR3-11).
	for _, again := range []string{target, filepath.Join(target, "Resumes"), filepath.Dir(target)} {
		picked = again
		if p, err := s.PickSaveFolder(); err != nil || !p.Current || p.Check.Path != target {
			t.Errorf("pick %s = %+v, %v; want the save folder, unchanged", again, p, err)
		}
	}
}
