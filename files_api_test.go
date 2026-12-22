package main

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bot-bbio/legaj/internal/files"
	"github.com/bot-bbio/legaj/internal/pipeline"
	"github.com/bot-bbio/legaj/internal/testenv"
)

// TestR58_FilesThroughTheBindings: the Files tab's list, preview, open,
// show, rename (the letter stays known), Copy to… and delete, through the
// app's own wiring. The test removes its own Recycle Bin entry.
func TestR58_FilesThroughTheBindings(t *testing.T) {
	app, _, opened := newTestAppWithLaunches(t)
	c, svc, err := app.services()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	api := &FilesAPI{app: app}
	before, err := api.ListFiles()
	if err != nil || before.Chosen || len(before.Files) != 0 {
		t.Fatalf("before a choice: %+v, %v", before, err)
	}
	// Nothing previews before a folder is chosen, not even a PDF in the
	// default one.
	def, err := (&SettingsAPI{app: app}).SaveFolder()
	if err != nil || def.Chosen || !filepath.IsAbs(def.Path) {
		t.Fatalf("default folder = %+v, %v", def, err)
	}
	early := filepath.Join(def.Path, "early.pdf")
	if err := os.MkdirAll(def.Path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(early, []byte("%PDF early"), 0o600); err != nil {
		t.Fatal(err)
	}
	if url, err := api.PreviewFile(early); err == nil {
		t.Fatalf("previewed %q before a folder was chosen", url)
	}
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
	l, err := api.ListFiles()
	if err != nil {
		t.Fatal(err)
	}
	var letter string
	for _, f := range l.Files {
		if f.Name == "Acme - Dev.pdf" && f.Kind == "letter" && f.AppID == res.ID {
			letter = f.Path
		}
	}
	if letter == "" {
		t.Fatalf("the letter isn't listed with its job: %+v", l.Files)
	}

	url, err := api.PreviewFile(letter)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	previewHandler{app: app}.ServeHTTP(w, httptest.NewRequest(http.MethodGet, url, nil))
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "application/pdf" || !strings.HasPrefix(w.Body.String(), "%PDF") {
		t.Fatalf("preview = %d %v", w.Code, w.Header())
	}
	w = httptest.NewRecorder()
	previewHandler{app: app}.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/preview/unknown", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("an unknown preview = %d", w.Code)
	}
	if _, err := api.PreviewFile(filepath.Join(c.Dir, "documents", "x.pdf")); err == nil {
		t.Fatal("previewed a file outside the save folder")
	}

	if err := api.OpenFile(letter); err != nil {
		t.Fatal(err)
	}
	if err := api.ShowInExplorer(letter); err != nil {
		t.Fatal(err)
	}
	if len(opened.targets) != 2 || !files.Same(opened.targets[0], letter) || !files.Same(opened.targets[1], filepath.Dir(letter)) {
		t.Fatalf("opened %q", opened.targets)
	}

	renamed, err := api.RenameFile(letter, "Acme - Dev (sent).pdf")
	if err != nil || filepath.Base(renamed) != "Acme - Dev (sent).pdf" {
		t.Fatalf("rename = %q, %v", renamed, err)
	}
	if lf, err := (&LettersAPI{app: app}).LetterFile(res.ID); err != nil || lf.Missing || !files.Same(lf.Path, renamed) {
		t.Fatalf("after a rename the letter = %+v, %v", lf, err)
	}

	var asked []fileDialog
	app.pickFile = func(_ context.Context, d fileDialog) (string, error) { asked = append(asked, d); return "", nil }
	if r, err := api.CopyFileTo(renamed); err != nil || !r.Cancelled {
		t.Fatalf("a closed dialog: %+v, %v", r, err)
	}
	outside := t.TempDir()
	app.pickFile = func(_ context.Context, d fileDialog) (string, error) { asked = append(asked, d); return outside, nil }
	r, err := api.CopyFileTo(renamed)
	if err != nil || r.Cancelled || !files.Same(filepath.Dir(r.Path), outside) {
		t.Fatalf("copy = %+v, %v", r, err)
	}
	if len(asked) != 2 || asked[0] != copyDialog || !asked[1].Folder {
		t.Fatalf("dialogs asked = %+v", asked)
	}

	final, err := files.Resolve(renamed)
	if err != nil {
		t.Fatal(err)
	}
	if files.HasRecycleBin(final) {
		if err := api.DeleteFile(renamed); err != nil {
			t.Fatal(err)
		}
		if iFile, _ := testenv.Recycled(t, final); iFile == "" {
			t.Fatal("the deleted letter isn't in the Recycle Bin")
		}
		if lf, err := (&LettersAPI{app: app}).LetterFile(res.ID); err != nil || !lf.Missing {
			t.Fatalf("after a delete the letter = %+v, %v", lf, err)
		}
	}
	mine := filepath.Join(save, "mine.txt")
	if err := os.WriteFile(mine, []byte("the user's"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Deleting for good is only for a drive without a Recycle Bin (G44-C9).
	if files.HasRecycleBin(final) {
		if err := api.DeleteFilePermanently(mine); err == nil {
			t.Fatal("deleted for good on a drive with a Recycle Bin")
		}
		if _, err := os.Stat(mine); err != nil {
			t.Fatalf("a refused delete removed the file: %v", err)
		}
		return
	}
	if err := api.DeleteFilePermanently(mine); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(mine); !os.IsNotExist(err) {
		t.Fatalf("a file deleted for good is still there: %v", err)
	}
}

// TestR58_ARenameWhoseRecordFailsIsUndone: if LeGaJ can't record a kept
// letter's new name, the file gets its old name back, so the file and its
// record never disagree.
func TestR58_ARenameWhoseRecordFailsIsUndone(t *testing.T) {
	app, _, _ := newTestAppWithLaunches(t)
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
	letters := &LettersAPI{app: app}
	lf, err := letters.LetterFile(res.ID)
	if err != nil || lf.Missing {
		t.Fatalf("letter = %+v, %v", lf, err)
	}
	if err := svc.DB.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `CREATE TRIGGER no_rename BEFORE UPDATE OF file_path ON documents BEGIN SELECT RAISE(ABORT, 'refused'); END`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if renamed, err := (&FilesAPI{app: app}).RenameFile(lf.Path, "Acme - Dev (sent).pdf"); err == nil {
		t.Fatalf("a rename whose record failed returned %q", renamed)
	}
	if _, err := os.Stat(lf.Path); err != nil {
		t.Fatalf("the letter didn't get its name back: %v", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(lf.Path), "Acme - Dev (sent).pdf")); !os.IsNotExist(err) {
		t.Fatalf("the new name is left: %v", err)
	}
	if after, err := letters.LetterFile(res.ID); err != nil || after.Missing || !files.Same(after.Path, lf.Path) {
		t.Fatalf("letter after = %+v, %v", after, err)
	}
}
