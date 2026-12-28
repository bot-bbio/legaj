package savefolder_test

import (
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/apphome"
	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/pipeline"
	"github.com/bot-bbio/legaj/internal/savefolder"
	"github.com/bot-bbio/legaj/internal/store"
)

func list(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

// TestR55_ANewResumeFilesTheOldOneInOldDocs: once a folder is chosen, a
// new resume moves the old copy to Old Docs as "<name> (<date>)" and
// copies the new one into Resumes; a second move on the same day gets a
// counter, and a copy the user moved away is theirs and left alone.
// Before a choice nothing is written anywhere.
func TestR55_ANewResumeFilesTheOldOneInOldDocs(t *testing.T) {
	f := newFixture(t)
	day := time.Date(2026, 12, 22, 9, 30, 0, 0, time.Local)
	svc := savefolder.New(savefolder.Config{
		DB: f.db, Bus: events.NewBus(&events.Recorder{}), DataDir: f.dir, Resume: f.resumes.CurrentFile,
		Now: func() time.Time { return day },
	})
	f.upload(t, "CV.pdf", cv+"one")
	if err := svc.NewResume(ctx); err != nil || len(f.savedPaths(t)) != 0 {
		t.Fatalf("before a choice: %v, saved %v", err, f.savedPaths(t))
	}
	if _, err := os.Stat(filepath.Join(os.Getenv(apphome.DocumentsEnvVar), "LeGaJ")); !os.IsNotExist(err) {
		t.Fatalf("the default folder was made before a choice: %v", err)
	}
	save := filepath.Join(t.TempDir(), "Jobs")
	if _, err := svc.Choose(ctx, save); err != nil {
		t.Fatal(err)
	}
	resumes, old := filepath.Join(save, "Resumes"), filepath.Join(save, "Old Docs")

	f.upload(t, "CV.pdf", cv+"two")
	if err := svc.NewResume(ctx); err != nil {
		t.Fatal(err)
	}
	f.upload(t, "Ada CV.pdf", cv+"three")
	if err := svc.NewResume(ctx); err != nil {
		t.Fatal(err)
	}
	if got := list(t, resumes); !slices.Equal(got, []string{"Ada CV.pdf"}) {
		t.Fatalf("Resumes holds %q, want only the current resume", got)
	}
	if read(t, filepath.Join(old, "CV (2026-12-22).pdf")) != cv+"one" || read(t, filepath.Join(old, "CV (2026-12-22) (2).pdf")) != cv+"two" {
		t.Fatalf("Old Docs holds %q", list(t, old))
	}
	want := []string{
		filepath.Join("Old Docs", "CV (2026-12-22).pdf"),
		filepath.Join("Old Docs", "CV (2026-12-22) (2).pdf"),
		filepath.Join("Resumes", "Ada CV.pdf"),
	}
	if got := f.savedPaths(t); !slices.Equal(got, want) {
		t.Fatalf("saved paths = %q, want %q", got, want)
	}

	if err := os.Rename(filepath.Join(resumes, "Ada CV.pdf"), filepath.Join(save, "kept.pdf")); err != nil {
		t.Fatal(err)
	}
	f.upload(t, "Last.pdf", cv+"four")
	if err := svc.NewResume(ctx); err != nil {
		t.Fatalf("with the old copy moved away: %v", err)
	}
	if read(t, filepath.Join(save, "kept.pdf")) != cv+"three" || read(t, filepath.Join(resumes, "Last.pdf")) != cv+"four" || len(list(t, old)) != 2 {
		t.Fatalf("Resumes %q, Old Docs %q", list(t, resumes), list(t, old))
	}

	// Uploading the current resume again changes nothing.
	time.Sleep(2 * time.Millisecond)
	f.upload(t, "Last.pdf", cv+"four")
	if err := svc.NewResume(ctx); err != nil {
		t.Fatal(err)
	}
	if got := list(t, resumes); !slices.Equal(got, []string{"Last.pdf"}) || len(list(t, old)) != 2 {
		t.Fatalf("the current resume again: Resumes %q, Old Docs %q", got, list(t, old))
	}

	// A resume uploaded again (the same file) comes back from Old Docs as
	// a fresh copy in Resumes. (The newest upload is the current resume,
	// to the millisecond: wait one out so the order is certain.)
	time.Sleep(2 * time.Millisecond)
	f.upload(t, "CV.pdf", cv+"one")
	if err := svc.NewResume(ctx); err != nil {
		t.Fatal(err)
	}
	if got := list(t, resumes); !slices.Equal(got, []string{"CV.pdf"}) || read(t, filepath.Join(resumes, "CV.pdf")) != cv+"one" {
		t.Fatalf("Resumes holds %q, want the re-uploaded resume", got)
	}
}

// TestR55_ChangingFoldersMovesTheLetters: letters in the save folder move
// with it, beside, never over, a file already there, and their records
// follow; a letter in the data folder stays where it is.
func TestR55_ChangingFoldersMovesTheLetters(t *testing.T) {
	f := newFixture(t)
	a, b := filepath.Join(t.TempDir(), "A"), filepath.Join(t.TempDir(), "B")
	if _, err := f.svc.Choose(ctx, a); err != nil {
		t.Fatal(err)
	}
	rel := filepath.Join("Cover Letters", "Acme - Dev.pdf")
	dataRel := "documents/1_Acme/Acme_Dev_Cover_Letter_v1.pdf"
	write(t, filepath.Join(a, rel), "%PDF the letter")
	write(t, filepath.Join(b, rel), "the user's own file in B")
	write(t, filepath.Join(f.dir, filepath.FromSlash(dataRel)), "%PDF from V2")
	if err := f.db.Tx(ctx, func(tx *sql.Tx) error {
		id, err := pipeline.NewMachine(time.Now).CreateLead(ctx, tx, pipeline.NewLead{Company: "Acme", Role: "Dev", Source: store.SourcePaste})
		if err != nil {
			return err
		}
		for _, d := range []struct {
			v          int
			root, path string
		}{{1, "data", dataRel}, {2, "save", rel}} {
			if _, err := tx.ExecContext(ctx, `INSERT INTO documents (application_id, kind, status, version, body, file_root, file_path, created_at, updated_at)
				VALUES (?, 'letter', 'approved', ?, '{}', ?, ?, '', '')`, id, d.v, d.root, d.path); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Choose(ctx, b); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join("Cover Letters", "Acme - Dev (2).pdf")
	if exists(filepath.Join(a, rel)) || read(t, filepath.Join(b, rel)) != "the user's own file in B" || read(t, filepath.Join(b, moved)) != "%PDF the letter" {
		t.Fatal("the letter didn't move beside the user's file")
	}
	if read(t, filepath.Join(f.dir, filepath.FromSlash(dataRel))) != "%PDF from V2" {
		t.Fatal("a letter in the data folder moved")
	}
	rows, err := f.db.Reader().QueryContext(ctx, `SELECT file_path FROM documents ORDER BY version`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			t.Fatal(err)
		}
		got = append(got, p)
	}
	if !slices.Equal(got, []string{dataRel, moved}) {
		t.Fatalf("file paths = %q", got)
	}
}

// TestR55_AFailedFilingPutsEverythingBack: if the new resume can't be
// copied (its stored file is gone), the old copy goes back to Resumes and
// the records stay as they were.
func TestR55_AFailedFilingPutsEverythingBack(t *testing.T) {
	f := newFixture(t)
	save := filepath.Join(t.TempDir(), "Jobs")
	f.upload(t, "Old CV.pdf", cv+"old")
	if _, err := f.svc.Choose(ctx, save); err != nil {
		t.Fatal(err)
	}
	info, err := f.resumes.Store(ctx, "New CV.pdf", []byte(cv+"new"))
	if err != nil {
		t.Fatal(err)
	}
	stored, err := f.resumes.Path(info)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(stored); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.NewResume(ctx); err == nil {
		t.Fatal("filing succeeded with the new resume's file gone")
	}
	if read(t, filepath.Join(save, "Resumes", "Old CV.pdf")) != cv+"old" || len(list(t, filepath.Join(save, "Old Docs"))) != 0 {
		t.Fatalf("Resumes %q, Old Docs %q: the old copy must be back", list(t, filepath.Join(save, "Resumes")), list(t, filepath.Join(save, "Old Docs")))
	}
	if got := f.savedPaths(t); !slices.Equal(got, []string{filepath.Join("Resumes", "Old CV.pdf")}) {
		t.Fatalf("saved paths = %q", got)
	}
}
