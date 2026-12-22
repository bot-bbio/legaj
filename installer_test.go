package main

import (
	"os"
	"strings"
	"testing"

	"github.com/bot-bbio/legaj/internal/documents"
	"github.com/bot-bbio/legaj/internal/interviews"
	"github.com/bot-bbio/legaj/internal/logx"
	"github.com/bot-bbio/legaj/internal/store"
)

// TestR82_UninstallDeletesOnlyItsOwnFiles reads the installer script.
// Answering No deletes LeGaJ's own entries in its data folder one by one,
// never the folder as a whole, so a file LeGaJ didn't make survives; the
// question says the save folder is kept. The sweep (item 42) runs the real
// uninstaller.
func TestR82_UninstallDeletesOnlyItsOwnFiles(t *testing.T) {
	b, err := os.ReadFile("packaging/legaj.iss")
	if err != nil {
		t.Fatal(err)
	}
	iss := string(b)
	if strings.Contains(iss, `DelTree(ExpandConstant('{localappdata}\{#MyAppName}')`) ||
		strings.Contains(iss, "DelTree(Dir,") {
		t.Error("No deletes the whole data folder, files LeGaJ didn't make included")
	}
	if !strings.Contains(iss, `DeleteOwnData(ExpandConstant('{localappdata}\{#MyAppName}'));`) {
		t.Error("No doesn't delete LeGaJ's own files in its data folder")
	}
	// The database and what it sets aside, then each folder the app writes
	// (resume's folder name is unexported there: "resumes").
	own := []string{
		`DelTree(Dir + '\` + store.FileName + `*', False, True, False);`,
		`DelTree(Dir + '\` + store.BackupDir + `', True, True, True);`,
		`DelTree(Dir + '\` + logx.LogDir + `', True, True, True);`,
		`DelTree(Dir + '\resumes', True, True, True);`,
		`DelTree(Dir + '\` + documents.Folder + `', True, True, True);`,
		`DelTree(Dir + '\` + interviews.ExportFolder + `', True, True, True);`,
		// The folder goes only once it's empty.
		"RemoveDir(Dir);",
	}
	for _, line := range own {
		if !strings.Contains(iss, line) {
			t.Errorf("the uninstaller doesn't have %s", line)
		}
	}
	for _, said := range []string{"Keep your applications and documents?", "your save folder and the documents in it are kept"} {
		if !strings.Contains(iss, said) {
			t.Errorf("the uninstall question doesn't say %q", said)
		}
	}
}
