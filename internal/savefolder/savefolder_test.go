package savefolder_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/apphome"
	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/proc"
	"github.com/bot-bbio/legaj/internal/resume"
	"github.com/bot-bbio/legaj/internal/savefolder"
	"github.com/bot-bbio/legaj/internal/store"
	"github.com/bot-bbio/legaj/internal/testenv"
)

func TestMain(m *testing.M) { testenv.Main(m) }

var ctx = context.Background()

type fixture struct {
	dir     string // the data folder
	db      *store.DB
	resumes *resume.Service
	svc     *savefolder.Service
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	dir := testenv.Isolate(t)
	db, st, err := store.Open(ctx, store.Options{Dir: dir})
	if err != nil || st.Kind != store.StartupReady {
		t.Fatalf("open: %v %+v", err, st)
	}
	t.Cleanup(func() { _ = db.Close() })
	bus := events.NewBus(&events.Recorder{})
	r := resume.NewService(resume.Config{DB: db, Bus: bus, Dir: dir, Now: time.Now})
	return &fixture{dir: dir, db: db, resumes: r, svc: savefolder.New(savefolder.Config{
		DB: db, Bus: bus, DataDir: dir, Resume: r.CurrentFile,
	})}
}

// cv is a resume's bytes: a minimal, complete PDF.
const cv = "%PDF-1.7\nAda's resume\n%%EOF\n"

func (f *fixture) upload(t *testing.T, name, content string) {
	t.Helper()
	if _, err := f.resumes.Store(ctx, name, []byte(content)); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) savedPaths(t *testing.T) []string {
	t.Helper()
	rows, err := f.db.Reader().QueryContext(ctx, `SELECT saved_path FROM resume_files WHERE saved_path IS NOT NULL ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			t.Fatal(err)
		}
		out = append(out, p)
	}
	return out
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

// junction makes link a junction to target (mklink /J, no admin rights).
func junction(t *testing.T, link, target string) {
	t.Helper()
	if out, err := proc.Command(ctx, "cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Fatalf("mklink /J: %v %s", err, out)
	}
	t.Cleanup(func() { _ = os.Remove(link) })
}

// TestR54_DefaultIsDocumentsLeGaJ: until the user chooses, the save folder
// is Documents\LeGaJ, from the known-folder API (a scratch folder in
// tests), and nothing is created there.
func TestR54_DefaultIsDocumentsLeGaJ(t *testing.T) {
	f := newFixture(t)
	f.upload(t, "Ada CV.pdf", cv)
	docs := os.Getenv(apphome.DocumentsEnvVar)
	got, err := f.svc.Current(ctx)
	if err != nil || got.Chosen || got.Path != filepath.Join(docs, "LeGaJ") {
		t.Fatalf("current = %+v, %v; want the unchosen default under %s", got, err, docs)
	}
	if exists(got.Path) || len(f.savedPaths(t)) != 0 {
		t.Fatal("the default folder was created, or the resume copied, before a choice (D62)")
	}
}

// TestR54_ChoosingMakesFoldersAndCopiesTheResume: a chosen folder is made
// with its subfolders, and the current resume is copied into Resumes
// beside, never over, a file of the user's with the same name.
func TestR54_ChoosingMakesFoldersAndCopiesTheResume(t *testing.T) {
	f := newFixture(t)
	f.upload(t, "Ada CV.pdf", cv)
	target := filepath.Join(t.TempDir(), "My Jobs")
	write(t, filepath.Join(target, "Resumes", "Ada CV.pdf"), "the user's own file")
	if c := f.svc.Check(filepath.Join(t.TempDir(), "new", "LeGaJ")); !c.OK || c.Exists {
		t.Fatalf("a folder still to make: %+v", c)
	}
	got, err := f.svc.Choose(ctx, target+`\.\`)
	if err != nil || !got.Chosen || got.Path != target {
		t.Fatalf("choose: %+v, %v", got, err)
	}
	if entries, err := os.ReadDir(target); err != nil || len(entries) != 3 {
		t.Fatalf("the folder holds %v, %v; want only its 3 subfolders (no write-test file left)", entries, err)
	}
	for _, sub := range []string{"Cover Letters", "Resumes", "Old Docs"} {
		if !exists(filepath.Join(target, sub)) {
			t.Errorf("%s wasn't made", sub)
		}
	}
	if read(t, filepath.Join(target, "Resumes", "Ada CV.pdf")) != "the user's own file" {
		t.Fatal("the user's file was replaced")
	}
	if read(t, filepath.Join(target, "Resumes", "Ada CV (2).pdf")) != cv {
		t.Fatal("the resume wasn't copied beside it")
	}
	if p := f.savedPaths(t); len(p) != 1 || p[0] != filepath.Join("Resumes", "Ada CV (2).pdf") {
		t.Fatalf("saved paths = %v", p)
	}
	if again, err := f.svc.Current(ctx); err != nil || again != got {
		t.Fatalf("read back %+v, %v", again, err)
	}
	if _, err := f.svc.Choose(ctx, target); err != nil || exists(filepath.Join(target, "Resumes", "Ada CV (3).pdf")) {
		t.Fatalf("choosing the same folder again copied the resume again: %v", err)
	}
}

// TestR54_FoldersLeGaJCantUseAreRefused: a folder LeGaJ can't write, a
// missing one it can't make, a file, a relative path, a missing drive, or
// one overlapping the data folder is refused with the reason, and nothing
// is recorded.
func TestR54_FoldersLeGaJCantUseAreRefused(t *testing.T) {
	f := newFixture(t)
	locked := t.TempDir()
	testenv.DenyNewFiles(t, locked)
	sealed := t.TempDir()
	testenv.DenyNewEntries(t, sealed)
	file := filepath.Join(t.TempDir(), "notes.txt")
	write(t, file, "x")
	toData := filepath.Join(t.TempDir(), "Jobs")
	junction(t, toData, f.dir)
	refused := map[string]string{
		locked:                          "doesn't let LeGaJ save files",
		filepath.Join(sealed, "LeGaJ"):  "doesn't let LeGaJ make that folder",
		file:                            "a file, not a folder",
		`Documents\LeGaJ`:               "full path",
		"":                              "full path",
		`\\?\C:\Users`:                  "full path",
		f.dir:                           "LeGaJ's own data",
		filepath.Join(f.dir, "Letters"): "LeGaJ's own data",
		filepath.Dir(f.dir):             "LeGaJ's own data",
		toData:                          "LeGaJ's own data",
	}
	for d := 'Z'; d > 'D'; d-- { // a drive letter this PC doesn't have
		if root := string(d) + `:\`; !exists(root) {
			refused[root+`LeGaJ`] = "drive isn't available"
			break
		}
	}
	for path, reason := range refused {
		c := f.svc.Check(path)
		if c.OK || !strings.Contains(c.Reason, reason) {
			t.Errorf("check %q = %+v, want refused: %q", path, c, reason)
		}
		if _, err := f.svc.Choose(ctx, path); apperr.CodeOf(err) != apperr.CodeInvalid || !strings.Contains(apperr.UserMessage(err), reason) {
			t.Errorf("choose %q: %v, want refused: %q", path, err, reason)
		}
	}
	if got, _ := f.svc.Current(ctx); got.Chosen {
		t.Fatalf("a refused folder was recorded: %+v", got)
	}
}

// TestR54_AMissingFolderIsCheckedAsChooseMakesIt: a folder that doesn't
// exist yet, under a parent that lets users make folders but not files
// (as C:\ does), passes the check, since Choose makes it and saves inside
// it; the check leaves nothing behind (G3-CR3).
func TestR54_AMissingFolderIsCheckedAsChooseMakesIt(t *testing.T) {
	f := newFixture(t)
	f.upload(t, "cv.pdf", cv)
	parent := t.TempDir()
	testenv.DenyNewFiles(t, parent)
	target := filepath.Join(parent, "Job Docs")
	if c := f.svc.Check(target); !c.OK || c.Exists {
		t.Fatalf("check = %+v, want a folder Choose can make", c)
	}
	if left, err := os.ReadDir(parent); err != nil || len(left) != 0 {
		t.Fatalf("the check left %v behind (%v)", left, err)
	}
	if _, err := f.svc.Choose(ctx, target); err != nil {
		t.Fatalf("choose: %v", err)
	}
	if len(f.savedPaths(t)) != 1 {
		t.Fatalf("the resume wasn't copied into the new folder: %v", f.savedPaths(t))
	}
}

// TestR54_SyncedFoldersAreNamed: a folder under OneDrive is reported, so
// the user is told before confirming (the rule: files.SyncedBy).
func TestR54_SyncedFoldersAreNamed(t *testing.T) {
	oneDrive := t.TempDir()
	t.Setenv("OneDrive", oneDrive)
	t.Setenv("OneDriveConsumer", "")
	t.Setenv("OneDriveCommercial", "")
	f := newFixture(t)
	if c := f.svc.Check(filepath.Join(oneDrive, "LeGaJ")); !c.OK || c.Synced != "OneDrive" {
		t.Fatalf("check under OneDrive = %+v", c)
	}
	// Chosen with no resume on file yet: nothing to copy, and the folder
	// is still named as synced.
	if got, err := f.svc.Choose(ctx, filepath.Join(oneDrive, "LeGaJ")); err != nil || got.Synced != "OneDrive" {
		t.Fatalf("choose under OneDrive = %+v, %v", got, err)
	}
	if got, err := f.svc.Current(ctx); err != nil || got.Synced != "OneDrive" {
		t.Fatalf("current = %+v, %v", got, err)
	}
}

// TestR54_ChangingFoldersMovesLeGaJsFilesOnly: LeGaJ's files move to the
// new folder, beside any file of the user's with the same name, and their
// records follow; the user's own files stay where they were.
func TestR54_ChangingFoldersMovesLeGaJsFilesOnly(t *testing.T) {
	f := newFixture(t)
	f.upload(t, "Old CV.pdf", cv+"old")
	f.upload(t, "Ada CV.pdf", cv)
	root := t.TempDir()
	a, b := filepath.Join(root, "A"), filepath.Join(t.TempDir(), "B")
	if _, err := f.svc.Choose(ctx, a); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(a, "Resumes", "mine.txt"), "the user's")
	// A record pointing outside the folder (a damaged database) is never
	// followed: the file it names stays put.
	write(t, filepath.Join(root, "outside.pdf"), "not LeGaJ's")
	if err := f.db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE resume_files SET saved_path = ? WHERE file_name = 'Old CV.pdf'`, `..\outside.pdf`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(b, "Resumes", "Ada CV.pdf"), "the user's own file in B")
	if _, err := f.svc.Choose(ctx, b); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(a, "Resumes", "Ada CV.pdf")) || !exists(filepath.Join(a, "Resumes", "mine.txt")) {
		t.Fatal("want LeGaJ's copy gone from A and the user's file kept")
	}
	if read(t, filepath.Join(b, "Resumes", "Ada CV.pdf")) != "the user's own file in B" || read(t, filepath.Join(b, "Resumes", "Ada CV (2).pdf")) != cv {
		t.Fatal("the move replaced the user's file, or the copy didn't arrive")
	}
	if read(t, filepath.Join(root, "outside.pdf")) != "not LeGaJ's" || exists(filepath.Join(b, "..", "outside.pdf")) {
		t.Fatal("a record pointing outside the folder was followed")
	}
	if p := f.savedPaths(t); len(p) != 2 || p[1] != filepath.Join("Resumes", "Ada CV (2).pdf") {
		t.Fatalf("saved paths = %v", p)
	}
	if got, _ := f.svc.Current(ctx); got.Path != b {
		t.Fatalf("current = %+v", got)
	}

	// A copy deleted by the user is left alone: its record keeps its name.
	if err := os.Remove(filepath.Join(b, "Resumes", "Ada CV (2).pdf")); err != nil {
		t.Fatal(err)
	}
	c := filepath.Join(t.TempDir(), "C")
	if _, err := f.svc.Choose(ctx, c); err != nil {
		t.Fatalf("moving with a missing file: %v", err)
	}
	if p := f.savedPaths(t); len(p) != 2 || p[1] != filepath.Join("Resumes", "Ada CV (2).pdf") {
		t.Fatalf("saved paths = %v", p)
	}
}

// TestR55_MadeCurrentAgainPutsBackADeletedCopy: the same resume stored
// again (uploaded again, or exported again as the current one) gets back
// the copy in Resumes the user deleted. A folder move still leaves a
// deleted copy alone (TestR54_ChangingFoldersMovesLeGaJsFilesOnly).
func TestR55_MadeCurrentAgainPutsBackADeletedCopy(t *testing.T) {
	f := newFixture(t)
	a := filepath.Join(t.TempDir(), "A")
	f.upload(t, "Ada CV.pdf", cv)
	if _, err := f.svc.Choose(ctx, a); err != nil {
		t.Fatal(err)
	}
	copied := filepath.Join(a, "Resumes", "Ada CV.pdf")
	if err := os.Remove(copied); err != nil {
		t.Fatal(err)
	}
	f.upload(t, "Ada CV.pdf", cv)
	if err := f.svc.NewResume(ctx); err != nil {
		t.Fatal(err)
	}
	if !exists(copied) || read(t, copied) != cv {
		t.Fatal("the deleted copy didn't come back")
	}
	if p := f.savedPaths(t); len(p) != 1 || p[0] != filepath.Join("Resumes", "Ada CV.pdf") {
		t.Fatalf("saved paths = %v", p)
	}
}

// TestR54_AFileThatWontMoveStopsTheChange: if one file can't be moved
// (open in another program), the ones already moved go back and the
// folder stays as it was.
func TestR54_AFileThatWontMoveStopsTheChange(t *testing.T) {
	f := newFixture(t)
	a, b := filepath.Join(t.TempDir(), "A"), filepath.Join(t.TempDir(), "B")
	f.upload(t, "First.pdf", cv)
	if _, err := f.svc.Choose(ctx, a); err != nil {
		t.Fatal(err)
	}
	f.upload(t, "Second.pdf", cv+"v2")
	if _, err := f.svc.Choose(ctx, a); err != nil { // copies the new resume
		t.Fatal(err)
	}
	second := filepath.Join(a, "Resumes", "Second.pdf")
	p, err := windows.UTF16PtrFromString(second)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.svc.Choose(ctx, b)
	// Choosing the folder it's already in moves nothing, so the open file
	// doesn't stop it.
	_, again := f.svc.Choose(ctx, a)
	_ = windows.CloseHandle(h)
	if apperr.CodeOf(err) != apperr.CodeStorage || !strings.Contains(apperr.UserMessage(err), "Second.pdf") {
		t.Fatalf("err = %v, want the file named", err)
	}
	if again != nil {
		t.Fatalf("choosing the same folder again: %v", again)
	}
	if !exists(filepath.Join(a, "Resumes", "First.pdf")) || !exists(second) || exists(filepath.Join(b, "Resumes", "First.pdf")) {
		t.Fatal("the files that moved didn't go back")
	}
	if got, _ := f.svc.Current(ctx); got.Path != a {
		t.Fatalf("current = %+v, want A still", got)
	}
}

// TestR54_AFailedSaveUndoesTheFiles: when the choice can't be recorded,
// the files moved and the resume copied go back, so the records and the
// files never disagree.
func TestR54_AFailedSaveUndoesTheFiles(t *testing.T) {
	f := newFixture(t)
	a, b := filepath.Join(t.TempDir(), "A"), filepath.Join(t.TempDir(), "B")
	f.upload(t, "First.pdf", cv)
	if _, err := f.svc.Choose(ctx, a); err != nil {
		t.Fatal(err)
	}
	f.upload(t, "Second.pdf", cv+"v2")
	if err := f.db.Tx(ctx, func(tx *sql.Tx) error {
		for _, on := range []string{"INSERT", "UPDATE"} {
			if _, err := tx.ExecContext(ctx, `CREATE TRIGGER refuse_`+on+` BEFORE `+on+` ON settings
				WHEN NEW.key = 'save_folder' BEGIN SELECT RAISE(ABORT, 'refused'); END`); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Choose(ctx, b); apperr.CodeOf(err) != apperr.CodeStorage {
		t.Fatalf("err = %v, want a storage error", err)
	}
	if !exists(filepath.Join(a, "Resumes", "First.pdf")) || exists(filepath.Join(b, "Resumes", "First.pdf")) {
		t.Fatal("the moved file didn't go back")
	}
	if exists(filepath.Join(b, "Resumes", "Second.pdf")) || exists(filepath.Join(a, "Resumes", "Second.pdf")) {
		t.Fatal("the resume's copy was left behind")
	}
	if p := f.savedPaths(t); len(p) != 1 || p[0] != filepath.Join("Resumes", "First.pdf") {
		t.Fatalf("saved paths = %v", p)
	}
	if got, _ := f.svc.Current(ctx); got.Path != a {
		t.Fatalf("current = %+v, want A still", got)
	}
}

// TestR55_ResumeCopyNameIsSafe: a resume named in a way Windows refuses is
// copied under a safe name.
func TestR55_ResumeCopyNameIsSafe(t *testing.T) {
	f := newFixture(t)
	f.upload(t, "Lead: R&D?.pdf", cv)
	target := filepath.Join(t.TempDir(), "Jobs")
	if _, err := f.svc.Choose(ctx, target); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(target, "Resumes", "Lead_ R&D_.pdf")) != cv {
		t.Fatal("the resume wasn't copied under a safe name")
	}
}

// TestR54_UnreadableSettingAsksAgain: a stored value LeGaJ can't read
// counts as no choice, so the user is asked rather than a folder guessed.
func TestR54_UnreadableSettingAsksAgain(t *testing.T) {
	f := newFixture(t)
	for _, raw := range []string{`{"path":"relative\\folder"}`, `[1]`, `{"path":""}`} {
		if err := f.db.Tx(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `INSERT INTO settings(key, value) VALUES ('save_folder', ?)
				ON CONFLICT(key) DO UPDATE SET value = excluded.value`, raw)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if got, err := f.svc.Current(ctx); err != nil || got.Chosen {
			t.Errorf("%s: %+v, %v; want not chosen", raw, got, err)
		}
	}
}
