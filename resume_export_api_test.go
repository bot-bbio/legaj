package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	readpdf "github.com/ledongthuc/pdf"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/profile"
)

// TestR104_ExportsTheSavedProfile: the binding builds the resume from the
// saved profile, not from anything the screen holds, into the chosen save
// folder's Resumes, and asks for a name, then a folder, before making
// anything.
func TestR104_ExportsTheSavedProfile(t *testing.T) {
	app, _ := newTestApp(t)
	api := &ProfileAPI{app: app}

	if _, err := api.ExportResume(true); apperr.UserMessage(err) != "Add your name first." {
		t.Fatalf("no name: %v", err)
	}
	if _, err := api.SaveProfile(profile.Profile{FullName: "Ada Quill", Email: "ada.quill@example.com"}); err != nil {
		t.Fatal(err)
	}
	if _, err := api.ExportResume(true); apperr.UserMessage(err) != "Choose a save folder first." {
		t.Fatalf("no folder: %v", err)
	}
	save := filepath.Join(t.TempDir(), "Jobs")
	if _, err := (&SettingsAPI{app: app}).ChooseSaveFolder(save); err != nil {
		t.Fatal(err)
	}

	got, err := api.ExportResume(false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Path != filepath.Join(save, "Resumes", "Ada Quill - Resume.pdf") || !got.Current {
		t.Fatalf("export = %+v", got)
	}
	data, err := os.ReadFile(got.Path)
	if err != nil {
		t.Fatal(err)
	}
	r, err := readpdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	tr, err := r.GetPlainText()
	if err != nil {
		t.Fatal(err)
	}
	text, _ := io.ReadAll(tr)
	if !strings.Contains(string(text), "Ada Quill") || !strings.Contains(string(text), "ada.quill@example.com") {
		t.Fatalf("the PDF lacks the saved profile: %q", text)
	}
	cur, err := api.CurrentResume()
	if err != nil || cur.FileName != "Ada Quill - Resume.pdf" {
		t.Fatalf("current = %+v, %v", cur, err)
	}
}
