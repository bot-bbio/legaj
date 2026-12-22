package savefolder_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/files"
	"github.com/bot-bbio/legaj/internal/pipeline"
	"github.com/bot-bbio/legaj/internal/savefolder"
	"github.com/bot-bbio/legaj/internal/store"
)

// letterRecord adds an application and an approved letter recorded at rel
// in the save folder, and returns the application's ID.
func (f *fixture) letterRecord(t *testing.T, company, rel string) int64 {
	t.Helper()
	var id int64
	if err := f.db.Tx(ctx, func(tx *sql.Tx) error {
		var err error
		if id, err = pipeline.NewMachine(time.Now).CreateLead(ctx, tx, pipeline.NewLead{Company: company, Role: "Dev", Source: store.SourcePaste}); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO documents (application_id, kind, status, version, body, file_root, file_path, created_at, updated_at)
			VALUES (?, 'letter', 'approved', 1, '{}', 'save', ?, '', '')`, id, rel)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return id
}

func byName(l savefolder.Listing) map[string]savefolder.File {
	out := map[string]savefolder.File{}
	for _, f := range l.Files {
		out[f.Name] = f
	}
	return out
}

// TestR58_FilesListsTheFolderWithJobLinks: the Files tab lists every file
// in the save folder with its folder, and knows LeGaJ's own: a live
// application's letter (with its job), the resume copy. A deleted
// application's letter and the user's files are plain files. Before a
// choice the list is empty and nothing is made.
func TestR58_FilesListsTheFolderWithJobLinks(t *testing.T) {
	f := newFixture(t)
	l, err := f.svc.Files(ctx)
	if err != nil || l.Chosen || len(l.Files) != 0 {
		t.Fatalf("before a choice: %+v, %v", l, err)
	}
	if _, err := os.Stat(l.Folder); !os.IsNotExist(err) {
		t.Fatalf("listing made the default folder: %v", err)
	}
	f.upload(t, "CV.pdf", cv)
	save := filepath.Join(t.TempDir(), "Jobs")
	if _, err := f.svc.Choose(ctx, save); err != nil {
		t.Fatal(err)
	}
	live := f.letterRecord(t, "Acme", filepath.Join("cover letters", "ACME - Dev.pdf")) // Windows ignores case
	gone := f.letterRecord(t, "Globex", filepath.Join("Cover Letters", "Globex - Dev.pdf"))
	if err := f.db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE applications SET deleted_at = ? WHERE id = ?`, store.FormatTime(time.Now()), gone)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(save, "Cover Letters", "Acme - Dev.pdf"), "%PDF Acme")
	write(t, filepath.Join(save, "Cover Letters", "Globex - Dev.pdf"), "%PDF Globex")
	write(t, filepath.Join(save, "mine.docx"), "the user's")
	write(t, filepath.Join(save, "Old Docs", "2025", "old.pdf"), "%PDF old")

	l, err = f.svc.Files(ctx)
	if err != nil || !l.Chosen || l.Folder != save || l.Truncated || len(l.Files) != 5 {
		t.Fatalf("listing = %+v, %v", l, err)
	}
	got := byName(l)
	want := map[string]savefolder.File{
		"Acme - Dev.pdf":   {Folder: "Cover Letters", Kind: "letter", AppID: live, Company: "Acme", Role: "Dev"},
		"Globex - Dev.pdf": {Folder: "Cover Letters"},
		"CV.pdf":           {Folder: "Resumes", Kind: "resume"},
		"mine.docx":        {},
		"old.pdf":          {Folder: "Old Docs"},
	}
	for name, w := range want {
		g, ok := got[name]
		if !ok {
			t.Errorf("%s isn't listed", name)
			continue
		}
		if g.Folder != w.Folder || g.Kind != w.Kind || g.AppID != w.AppID || g.Company != w.Company || g.Role != w.Role {
			t.Errorf("%s = %+v, want %+v", name, g, w)
		}
	}
	if g := got["mine.docx"]; g.Path != filepath.Join(save, "mine.docx") || g.Size != int64(len("the user's")) || g.Modified.IsZero() {
		t.Errorf("mine.docx = %+v", g)
	}

	// A subfolder renamed in another case is still that subfolder, under
	// its own name.
	if err := os.Rename(filepath.Join(save, "Old Docs"), filepath.Join(save, "old docs")); err != nil {
		t.Fatal(err)
	}
	if l, err := f.svc.Files(ctx); err != nil || byName(l)["old.pdf"].Folder != "Old Docs" {
		t.Fatalf("after a case-only rename: %+v, %v", byName(l)["old.pdf"], err)
	}

	// A folder removed outside LeGaJ lists nothing, and isn't made again.
	if err := os.RemoveAll(save); err != nil {
		t.Fatal(err)
	}
	if l, err := f.svc.Files(ctx); err != nil || len(l.Files) != 0 {
		t.Fatalf("a removed folder: %+v, %v", l, err)
	}
	if _, err := os.Stat(save); !os.IsNotExist(err) {
		t.Fatal("listing made the removed folder again")
	}
}

// TestR58_RenamingAKeptFileKeepsItKnown: when LeGaJ renames a letter or
// the resume copy, its record follows; renaming the user's own file, or
// a path outside the save folder, changes no record.
func TestR58_RenamingAKeptFileKeepsItKnown(t *testing.T) {
	f := newFixture(t)
	f.upload(t, "CV.pdf", cv)
	save := filepath.Join(t.TempDir(), "Jobs")
	if _, err := f.svc.Choose(ctx, save); err != nil {
		t.Fatal(err)
	}
	app := f.letterRecord(t, "Acme", filepath.Join("Cover Letters", "Acme - Dev.pdf"))
	write(t, filepath.Join(save, "Cover Letters", "Acme - Dev.pdf"), "%PDF Acme")
	write(t, filepath.Join(save, "mine.txt"), "the user's")
	ops := files.New(func(context.Context) ([]string, error) { return []string{save}, nil })
	rename := func(rel, name string) {
		t.Helper()
		from, err := files.Resolve(filepath.Join(save, rel))
		if err != nil {
			t.Fatal(err)
		}
		to, err := ops.Rename(ctx, from, name)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.svc.Renamed(ctx, from, to); err != nil {
			t.Fatal(err)
		}
	}
	rename(filepath.Join("Cover Letters", "Acme - Dev.pdf"), "Acme - Dev (sent).pdf")
	rename(filepath.Join("Resumes", "CV.pdf"), "My CV.pdf")
	rename("mine.txt", "still mine.txt")
	if err := f.svc.Renamed(ctx, filepath.Join(filepath.Dir(save), "x.pdf"), filepath.Join(filepath.Dir(save), "y.pdf")); err != nil {
		t.Fatal(err)
	}
	if got := f.savedPaths(t); !slices.Equal(got, []string{filepath.Join("Resumes", "My CV.pdf")}) {
		t.Fatalf("resume copy = %q", got)
	}
	var letter string
	if err := f.db.Reader().QueryRowContext(ctx, `SELECT file_path FROM documents WHERE application_id = ?`, app).Scan(&letter); err != nil {
		t.Fatal(err)
	}
	if letter != filepath.Join("Cover Letters", "Acme - Dev (sent).pdf") {
		t.Fatalf("letter = %q", letter)
	}
	l, err := f.svc.Files(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if g := byName(l)["Acme - Dev (sent).pdf"]; g.Kind != "letter" || g.AppID != app {
		t.Fatalf("the renamed letter = %+v", g)
	}
}

// TestR58_ACutListSaysSo: a save folder holding more files than LeGaJ
// lists says the list was cut.
func TestR58_ACutListSaysSo(t *testing.T) {
	f := newFixture(t)
	save := filepath.Join(t.TempDir(), "Jobs")
	if _, err := f.svc.Choose(ctx, save); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(save, "mine.txt"), "the user's")
	restore := savefolder.SetList(func(dir string) ([]files.Entry, bool, error) {
		entries, _, err := files.List(dir)
		return entries, true, err
	})
	defer restore()
	if l, err := f.svc.Files(ctx); err != nil || !l.Truncated || len(l.Files) != 1 {
		t.Fatalf("listing = %+v, %v", l, err)
	}
}
