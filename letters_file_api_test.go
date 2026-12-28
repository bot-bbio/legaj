package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/files"
	"github.com/bot-bbio/legaj/internal/pdf"
	"github.com/bot-bbio/legaj/internal/pipeline"
	"github.com/bot-bbio/legaj/internal/testenv"
)

var testLetter = pdf.Letter{Name: "Ada", Salutation: "Dear Hiring Team,", Paragraphs: []string{"Hello."}, Closing: "Sincerely,", Signature: "Ada"}

// TestR55_LettersInTheSaveFolderThroughTheBindings: once a folder is
// chosen, an approved letter is "<Company> - <Role>.pdf" in Cover Letters
// and opens from there. Renamed outside LeGaJ it's reported missing and
// won't open; Locate… (a PDF dialog) points the letter at the renamed
// file, and Make it again writes it afresh under its name.
func TestR55_LettersInTheSaveFolderThroughTheBindings(t *testing.T) {
	app, _, opened := newTestAppWithLaunches(t)
	_, svc, err := app.services()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	save := filepath.Join(t.TempDir(), "Jobs")
	if _, err := (&SettingsAPI{app: app}).ChooseSaveFolder(save); err != nil {
		t.Fatal(err)
	}
	res, err := svc.Pipeline.PasteJob(ctx, pipeline.PasteInput{Company: "Acme", Role: "Dev"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Documents.WriteLetter(ctx, res.ID, testLetter); err != nil {
		t.Fatal(err)
	}
	api := &LettersAPI{app: app}
	want := filepath.Join(save, "Cover Letters", "Acme - Dev.pdf")
	lf, err := api.LetterFile(res.ID)
	if err != nil || lf.Missing || !strings.EqualFold(lf.Path, want) {
		t.Fatalf("letter file = %+v, %v; want %s", lf, err, want)
	}
	if err := api.OpenLetter(res.ID); err != nil {
		t.Fatal(err)
	}
	if len(opened.targets) != 1 || !files.Same(opened.targets[0], want) {
		t.Fatalf("opened %q, want %s", opened.targets, want)
	}

	moved := filepath.Join(save, "Cover Letters", "Acme letter (sent).pdf")
	if err := os.Rename(want, moved); err != nil {
		t.Fatal(err)
	}
	if lf, err := api.LetterFile(res.ID); err != nil || !lf.Missing {
		t.Fatalf("a renamed letter: %+v, %v; want missing", lf, err)
	}
	if err := api.OpenLetter(res.ID); apperr.CodeOf(err) != apperr.CodeNotFound || !strings.Contains(apperr.UserMessage(err), "Locate") {
		t.Fatalf("opening a renamed letter: %v, want not found, with Locate… offered", err)
	}

	var asked []fileDialog
	app.pickFile = func(_ context.Context, d fileDialog) (string, error) { asked = append(asked, d); return "", nil }
	if r, err := api.LocateLetter(res.ID); err != nil || !r.Cancelled {
		t.Fatalf("a closed dialog: %+v, %v", r, err)
	}
	app.pickFile = func(_ context.Context, d fileDialog) (string, error) { asked = append(asked, d); return moved, nil }
	r, err := api.LocateLetter(res.ID)
	if err != nil || r.Cancelled || !files.Same(r.File.Path, moved) {
		t.Fatalf("locate: %+v, %v", r, err)
	}
	if len(asked) != 2 || asked[0] != pdfDialog || asked[1] != pdfDialog {
		t.Fatalf("dialogs asked = %+v, want the PDF dialog", asked)
	}
	if lf, err := api.LetterFile(res.ID); err != nil || lf.Missing || !files.Same(lf.Path, moved) {
		t.Fatalf("after locating: %+v, %v", lf, err)
	}

	if err := os.Remove(moved); err != nil {
		t.Fatal(err)
	}
	lf, err = api.RemakeLetter(res.ID)
	if err != nil || !strings.EqualFold(lf.Path, want) {
		t.Fatalf("make it again: %+v, %v", lf, err)
	}
	if fi, err := os.Stat(want); err != nil || fi.Size() == 0 {
		t.Fatalf("the letter wasn't written again: %v", err)
	}
}

// TestR81_APurgedLetterGoesToTheRecycleBin: through the app's own wiring,
// purging an application sends the letter LeGaJ saved in the save folder
// to the Recycle Bin, where the user can restore it. The test removes its
// own entry afterwards.
func TestR81_APurgedLetterGoesToTheRecycleBin(t *testing.T) {
	app, _ := newTestApp(t)
	_, svc, err := app.services()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	save := filepath.Join(t.TempDir(), "Jobs")
	if _, err := (&SettingsAPI{app: app}).ChooseSaveFolder(save); err != nil {
		t.Fatal(err)
	}
	final, err := files.Resolve(save)
	if err != nil {
		t.Fatal(err)
	}
	if !files.HasRecycleBin(final) {
		t.Skip("the temp folder's drive has no Recycle Bin")
	}
	var nonce [8]byte
	_, _ = rand.Read(nonce[:])
	company := "LeGaJ recycle test " + hex.EncodeToString(nonce[:])
	res, err := svc.Pipeline.PasteJob(ctx, pipeline.PasteInput{Company: company, Role: "Dev"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Documents.WriteLetter(ctx, res.ID, testLetter); err != nil {
		t.Fatal(err)
	}
	letter := filepath.Join(final, "Cover Letters", company+" - Dev.pdf")
	if _, err := os.Stat(letter); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Pipeline.Delete(ctx, []int64{res.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Pipeline.PurgeDeleted(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(letter); !os.IsNotExist(err) {
		t.Fatalf("the purged application's letter is still in its folder: %v", err)
	}
	if iFile, _ := testenv.Recycled(t, letter); iFile == "" {
		t.Fatal("the letter isn't in the Recycle Bin")
	}
}

// TestR55_ANewResumeFilesTheOldOneThroughTheBindings: with a folder
// chosen, uploading a new resume moves the old copy to Old Docs, dated,
// and puts the new one in Resumes.
func TestR55_ANewResumeFilesTheOldOneThroughTheBindings(t *testing.T) {
	app, _ := newTestApp(t)
	dir := t.TempDir()
	upload := func(name, content string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		app.pickFile = func(context.Context, fileDialog) (string, error) { return path, nil }
		if res, err := (&OnboardingAPI{app: app}).UploadResume(); err != nil || res.File.ID == 0 {
			t.Fatalf("upload %s: %+v, %v", name, res, err)
		}
	}
	upload("Old CV.pdf", "%PDF-1.7\nthe old resume\n%%EOF\n")
	save := filepath.Join(t.TempDir(), "Jobs")
	if _, err := (&SettingsAPI{app: app}).ChooseSaveFolder(save); err != nil {
		t.Fatal(err)
	}
	upload("New CV.pdf", "%PDF-1.7\nthe new resume\n%%EOF\n")
	if _, err := os.Stat(filepath.Join(save, "Resumes", "New CV.pdf")); err != nil {
		t.Fatalf("the new resume isn't in Resumes: %v", err)
	}
	if _, err := os.Stat(filepath.Join(save, "Resumes", "Old CV.pdf")); !os.IsNotExist(err) {
		t.Fatalf("the old resume is still in Resumes: %v", err)
	}
	old, err := filepath.Glob(filepath.Join(save, "Old Docs", "Old CV (*).pdf"))
	if err != nil || len(old) != 1 {
		t.Fatalf("Old Docs holds %q, %v; want the old resume, dated", old, err)
	}
}
