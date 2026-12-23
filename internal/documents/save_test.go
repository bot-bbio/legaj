package documents_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	readpdf "github.com/ledongthuc/pdf"
	"golang.org/x/sys/windows"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/documents"
	"github.com/bot-bbio/legaj/internal/pipeline"
	"github.com/bot-bbio/legaj/internal/store"
)

// binner stands in for the Recycle Bin: it records what was sent there,
// or refuses like a drive without one.
type binner struct {
	mu     sync.Mutex
	binned []string
	noBin  bool
}

func (b *binner) Delete(_ context.Context, path string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.noBin {
		return apperr.New(apperr.CodeNoRecycleBin, "no Recycle Bin")
	}
	b.binned = append(b.binned, path)
	return os.Remove(path)
}

// withSaveFolder chooses a save folder for the fixture's letters.
func (f *fixture) withSaveFolder(t *testing.T) (string, *binner) {
	t.Helper()
	save := t.TempDir()
	b := &binner{}
	f.svc.UseSaveFolder(func(context.Context, documents.Querier) (string, bool, error) { return save, true, nil })
	f.svc.UseFiles(b)
	return save, b
}

func (f *fixture) appAt(t *testing.T, company, role, location string) int64 {
	t.Helper()
	var id int64
	err := f.db.Tx(ctx, func(tx *sql.Tx) error {
		var err error
		id, err = pipeline.NewMachine(time.Now).CreateLead(ctx, tx, pipeline.NewLead{Company: company, Role: role, Location: location, Source: store.SourcePaste})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (f *fixture) approve(t *testing.T, appID int64, text string) string {
	t.Helper()
	if _, err := f.svc.WriteLetter(ctx, appID, letter(text)); err != nil {
		t.Fatal(err)
	}
	lf, err := f.svc.LatestFile(ctx, appID)
	if err != nil || lf.Missing {
		t.Fatalf("latest = %+v, %v", lf, err)
	}
	return lf.Path
}

func pdfText(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	r, err := readpdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("not a readable PDF: %v", err)
	}
	tr, err := r.GetPlainText()
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(tr)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// filesUnder lists the files in dir and its subfolders.
func filesUnder(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out = append(out, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func names(t *testing.T, dir string) []string {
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

// TestR55_LettersAreNamedCompanyAndRole: once a save folder is chosen, an
// approved letter is "Cover Letters\<Company> - <Role>.pdf", made safe for
// Windows, and later versions add " v2"; version 1 stays.
func TestR55_LettersAreNamedCompanyAndRole(t *testing.T) {
	f := newFixture(t)
	save, _ := f.withSaveFolder(t)
	id := f.app(t, "AT&T", "R&D Lead | Remote | $150k")
	v1 := f.approve(t, id, "First.")
	v2 := f.approve(t, id, "Second.")
	letters := filepath.Join(save, documents.CoverLetters)
	if v1 != filepath.Join(letters, "AT&T - R&D Lead.pdf") || v2 != filepath.Join(letters, "AT&T - R&D Lead v2.pdf") {
		t.Fatalf("paths = %q, %q", v1, v2)
	}
	if !strings.Contains(pdfText(t, v1), "First.") || !strings.Contains(pdfText(t, v2), "Second.") {
		t.Fatal("a version lost its text")
	}
	if entries, _ := os.ReadDir(filepath.Join(f.dir, documents.Folder)); len(entries) != 0 {
		t.Fatal("a letter was also written to the data folder")
	}
	for company, want := range map[string]string{
		"CON":                    "CON - Dev.pdf", // a device name only when it's the whole name
		`Wayne: "Enterprises"?`:  "Wayne_ _Enterprises__ - Dev.pdf",
		strings.Repeat("Z", 300): strings.Repeat("Z", 146) + ".pdf",
		"":                       "Dev.pdf",
	} {
		got := f.approve(t, f.app(t, company, "Dev"), "Hi.")
		if filepath.Base(got) != want {
			t.Errorf("company %q: %q, want %q", company, filepath.Base(got), want)
		}
	}
	if got := filepath.Base(f.approve(t, f.app(t, "", "CON"), "Hi.")); got != "_CON.pdf" {
		t.Errorf("a letter named only for a device: %q, want _CON.pdf", got)
	}
	if got := filepath.Base(f.approve(t, f.app(t, "", " | "), "Hi.")); got != "Cover letter.pdf" {
		t.Errorf("a letter with no company or role: %q, want Cover letter.pdf", got)
	}
	long := f.app(t, strings.Repeat("L", 300), "Dev")
	f.approve(t, long, "One.")
	if got := filepath.Base(f.approve(t, long, "Two.")); got != strings.Repeat("L", 146)+" v2.pdf" {
		t.Fatalf("a long name's v2 = %q", got)
	}
}

// TestR55_TwinsNeverOverwriteEachOther: a second live application with the
// same company and role adds its location, or a count when the location
// doesn't tell them apart; a deleted twin doesn't count (D61).
func TestR55_TwinsNeverOverwriteEachOther(t *testing.T) {
	f := newFixture(t)
	save, _ := f.withSaveFolder(t)
	gone := f.appAt(t, "Amazon", "Software Engineer", "Denver")
	if err := f.db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE applications SET deleted_at = ? WHERE id = ?`, store.FormatTime(time.Now()), gone)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	seattle := f.appAt(t, "Amazon", "Software Engineer", "Seattle")
	austin := f.appAt(t, "amazon ", "Software Engineer | Hybrid", "Austin")
	austin2 := f.appAt(t, "Amazon", "Software Engineer", "austin")
	plain := f.appAt(t, "Amazon", "Software Engineer", "")
	paths := map[int64]string{}
	for _, id := range []int64{seattle, austin, austin2, plain} {
		paths[id] = f.approve(t, id, "Letter for "+string(rune('A'+id)))
	}
	want := map[int64]string{
		seattle: "Amazon - Software Engineer.pdf",
		austin:  "amazon - Software Engineer (Austin).pdf",
		austin2: "Amazon - Software Engineer (3).pdf",
		plain:   "Amazon - Software Engineer (4).pdf",
	}
	for id, name := range want {
		if filepath.Base(paths[id]) != name {
			t.Errorf("app %d: %q, want %q", id, filepath.Base(paths[id]), name)
		}
		if !strings.Contains(pdfText(t, paths[id]), "Letter for "+string(rune('A'+id))) {
			t.Errorf("app %d's file holds another letter", id)
		}
	}
	if got := names(t, filepath.Join(save, documents.CoverLetters)); len(got) != 4 {
		t.Fatalf("Cover Letters holds %v", got)
	}
}

// TestR55_NoWriteReplacesAFile: a file of the user's with the letter's
// name stays; the letter goes beside it. Version 1 open in a viewer
// doesn't stop version 2 (U3).
func TestR55_NoWriteReplacesAFile(t *testing.T) {
	f := newFixture(t)
	save, _ := f.withSaveFolder(t)
	letters := filepath.Join(save, documents.CoverLetters)
	if err := os.MkdirAll(letters, 0o700); err != nil {
		t.Fatal(err)
	}
	mine := filepath.Join(letters, "Acme - Dev.pdf")
	if err := os.WriteFile(mine, []byte("the user's own letter"), 0o600); err != nil {
		t.Fatal(err)
	}
	id := f.app(t, "Acme", "Dev")
	v1 := f.approve(t, id, "One.")
	if b, _ := os.ReadFile(mine); string(b) != "the user's own letter" || filepath.Base(v1) != "Acme - Dev (2).pdf" {
		t.Fatalf("v1 = %q; the user's file holds %q", v1, b)
	}
	p, err := windows.UTF16PtrFromString(v1)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	v2 := f.approve(t, id, "Two.")
	_ = windows.CloseHandle(h)
	if filepath.Base(v2) != "Acme - Dev v2.pdf" {
		t.Fatalf("v2 = %q", v2)
	}
}

// TestR55_UntilAFolderIsChosenLettersStayInTheDataFolder: before the user
// chooses a save folder, letters are written as in V2, and migrated later
// (R56).
func TestR55_UntilAFolderIsChosenLettersStayInTheDataFolder(t *testing.T) {
	f := newFixture(t)
	f.svc.UseSaveFolder(func(context.Context, documents.Querier) (string, bool, error) { return `C:\never`, false, nil })
	got := f.approve(t, f.app(t, "Acme", "Dev"), "Hi.")
	if !strings.HasPrefix(got, filepath.Join(f.dir, documents.Folder)+`\`) {
		t.Fatalf("path = %q, want the data folder", got)
	}
}

// TestR55_FileNotFoundThenLocateOrMakeItAgain: a letter renamed outside
// LeGaJ is reported missing; Locate accepts the PDF only inside the save
// folder; Make it again re-renders the approved text under its name.
func TestR55_FileNotFoundThenLocateOrMakeItAgain(t *testing.T) {
	f := newFixture(t)
	save, _ := f.withSaveFolder(t)
	id := f.app(t, "Acme", "Dev")
	made := f.approve(t, id, "The approved text.")
	moved := filepath.Join(save, "Old Docs", "acme letter.pdf")
	if err := os.MkdirAll(filepath.Dir(moved), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(made, moved); err != nil {
		t.Fatal(err)
	}
	if lf, err := f.svc.LatestFile(ctx, id); err != nil || !lf.Missing {
		t.Fatalf("after an outside rename: %+v, %v", lf, err)
	}
	outside := filepath.Join(t.TempDir(), "elsewhere.pdf")
	if err := os.WriteFile(outside, []byte("%PDF"), 0o600); err != nil {
		t.Fatal(err)
	}
	notes := filepath.Join(save, "notes.txt")
	if err := os.WriteFile(notes, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{outside, notes, filepath.Join(save, "missing.pdf"), `relative.pdf`} {
		if _, err := f.svc.Locate(ctx, id, bad); err == nil {
			t.Errorf("Locate(%q) accepted", bad)
		}
	}
	lf, err := f.svc.Locate(ctx, id, moved)
	if err != nil || lf.Missing || !strings.EqualFold(lf.Path, moved) {
		t.Fatalf("locate = %+v, %v", lf, err)
	}
	if again, err := f.svc.LatestFile(ctx, id); err != nil || again.Missing {
		t.Fatalf("after Locate: %+v, %v", again, err)
	}

	if err := os.Remove(moved); err != nil {
		t.Fatal(err)
	}
	remade, err := f.svc.Remake(ctx, id)
	if err != nil || remade.Missing || remade.Path != made {
		t.Fatalf("remake = %+v, %v; want %q", remade, err, made)
	}
	if !strings.Contains(pdfText(t, remade.Path), "The approved text.") {
		t.Fatal("Make it again changed the text")
	}
	if _, err := f.svc.Remake(ctx, f.app(t, "No", "Letter")); apperr.CodeOf(err) != apperr.CodeNotFound {
		t.Fatalf("remake with no letter: %v", err)
	}
}

// TestR81_PurgeBinsOnlyLeGaJsUnchangedLetters: purging an application
// sends the letters LeGaJ made, unchanged, to the Recycle Bin; a located
// file or one the user edited stays, as does a twin's letter; on a drive
// without a Recycle Bin everything stays.
func TestR81_PurgeBinsOnlyLeGaJsUnchangedLetters(t *testing.T) {
	f := newFixture(t)
	save, bin := f.withSaveFolder(t)
	made := f.app(t, "Acme", "Dev")
	madeV1 := f.approve(t, made, "One.")
	madeV2 := f.approve(t, made, "Two.")
	// The user moved LeGaJ's own letter and located it: unchanged, but
	// theirs now.
	located := f.app(t, "Globex", "Dev")
	theirs := filepath.Join(save, "Globex letter (mine).pdf")
	if err := os.Rename(f.approve(t, located, "Hi."), theirs); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Locate(ctx, located, theirs); err != nil {
		t.Fatal(err)
	}
	// A letter located, then made again: the new file is LeGaJ's.
	remade := f.app(t, "Umbrella", "Dev")
	away := filepath.Join(save, "Umbrella (sent).pdf")
	if err := os.Rename(f.approve(t, remade, "Hi."), away); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Locate(ctx, remade, away); err != nil {
		t.Fatal(err)
	}
	again, err := f.svc.Remake(ctx, remade)
	if err != nil {
		t.Fatal(err)
	}
	edited := f.app(t, "Initech", "Dev")
	editedPath := f.approve(t, edited, "Hi.")
	if err := os.WriteFile(editedPath, []byte("%PDF edited by the user"), 0o600); err != nil {
		t.Fatal(err)
	}
	twin := f.app(t, "Acme", "Dev")
	twinPath := f.approve(t, twin, "Twin.")

	purge(t, f, made, located, edited, remade)
	if len(bin.binned) != 3 || !strings.EqualFold(bin.binned[0], madeV1) || !strings.EqualFold(bin.binned[1], madeV2) || !strings.EqualFold(bin.binned[2], again.Path) {
		t.Fatalf("binned %q, want the three letters LeGaJ made", bin.binned)
	}
	for _, kept := range []string{theirs, away, editedPath, twinPath} {
		if _, err := os.Stat(kept); err != nil {
			t.Errorf("%s is gone", kept)
		}
	}

	bin.noBin = true
	gone := f.app(t, "Hooli", "Dev")
	stays := f.approve(t, gone, "Hi.")
	purge(t, f, gone)
	if _, err := os.Stat(stays); err != nil {
		t.Fatal("a letter on a drive without a Recycle Bin was deleted")
	}
}

// purge runs the documents' purge hook as the pipeline's purge does:
// inside the transaction that deletes the rows, its work after the commit.
func purge(t *testing.T, f *fixture, ids ...int64) {
	t.Helper()
	var after func()
	err := f.db.Tx(ctx, func(tx *sql.Tx) error {
		var err error
		if after, err = f.svc.PurgeHook()(ctx, tx, ids); err != nil {
			return err
		}
		for _, id := range ids {
			if _, err := tx.ExecContext(ctx, `DELETE FROM applications WHERE id = ?`, id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	after()
}

// TestR55_TheDataFolderNeverReplacesAFile: until a folder is chosen, a
// file already at the next version's name (left by an earlier failure, or
// put there by hand) is skipped, never written over.
func TestR55_TheDataFolderNeverReplacesAFile(t *testing.T) {
	f := newFixture(t)
	id := f.app(t, "Acme", "Dev")
	v1 := f.approve(t, id, "One.")
	if !strings.HasSuffix(v1, "_v1.pdf") {
		t.Fatalf("v1 = %s", v1)
	}
	v2 := strings.TrimSuffix(v1, "_v1.pdf") + "_v2.pdf"
	if err := os.WriteFile(v2, []byte("not LeGaJ's"), 0o600); err != nil {
		t.Fatal(err)
	}
	v, err := f.svc.WriteLetter(ctx, id, letter("Two."))
	if err != nil || v.Version != 3 || !strings.HasSuffix(v.Path, "_v3.pdf") {
		t.Fatalf("the next letter = %+v, %v; want v3 beside the file at v2's name", v, err)
	}
	if b, err := os.ReadFile(v2); err != nil || string(b) != "not LeGaJ's" {
		t.Fatalf("the file at v2's name was written over: %q, %v", b, err)
	}
}

// TestR55_AFailedSaveLeavesNoFile: a letter whose record doesn't commit
// leaves no PDF behind, in the data folder or the save folder, and
// neither does a Make it again that fails.
func TestR55_AFailedSaveLeavesNoFile(t *testing.T) {
	f := newFixture(t)
	f.svc.OnApproved(func(context.Context, *sql.Tx, int64) error { return errors.New("the Ready rule failed") })
	id := f.app(t, "Acme", "Dev")
	if _, err := f.svc.WriteLetter(ctx, id, letter("Hi.")); err == nil {
		t.Fatal("the failed approval was reported as saved")
	}
	if got := filesUnder(t, filepath.Join(f.dir, documents.Folder)); len(got) != 0 {
		t.Fatalf("the data folder holds %q after a failed approval", got)
	}
	save, _ := f.withSaveFolder(t)
	if _, err := f.svc.WriteLetter(ctx, id, letter("Hi.")); err == nil {
		t.Fatal("the failed approval was reported as saved")
	}
	if got := names(t, filepath.Join(save, documents.CoverLetters)); len(got) != 0 {
		t.Fatalf("Cover Letters holds %q after a failed approval", got)
	}

	f.svc.OnApproved(nil)
	path := f.approve(t, id, "Hi.")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := f.db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `CREATE TRIGGER no_update BEFORE UPDATE ON documents BEGIN SELECT RAISE(ABORT, 'refused'); END`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Remake(ctx, id); err == nil {
		t.Fatal("the failed remake was reported as saved")
	}
	if got := names(t, filepath.Join(save, documents.CoverLetters)); len(got) != 0 {
		t.Fatalf("Cover Letters holds %q after a failed remake", got)
	}
}

// TestR55_ARecordPointingOutsideIsNeverFollowed: a letter record that
// points outside the save folder (a damaged database) is neither opened
// nor sent to the Recycle Bin, even when the file there matches.
func TestR55_ARecordPointingOutsideIsNeverFollowed(t *testing.T) {
	f := newFixture(t)
	save, bin := f.withSaveFolder(t)
	id := f.app(t, "Acme", "Dev")
	path := f.approve(t, id, "Hi.")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(filepath.Dir(save), "outside.pdf")
	if err := os.WriteFile(outside, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE documents SET file_path = ? WHERE application_id = ?`, `..\outside.pdf`, id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if lf, err := f.svc.LatestFile(ctx, id); err == nil {
		t.Fatalf("a record pointing outside resolved to %+v", lf)
	}
	purge(t, f, id)
	if len(bin.binned) != 0 {
		t.Fatalf("binned %q", bin.binned)
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatal("the file outside the save folder was deleted")
	}
}

// TestR55_TheSaveFolderIsReadWhereTheLetterIsRecorded: an approval, Make
// it again and Locate… read the save folder inside their write
// transaction, so a change of folder that commits while they wait for the
// writer is the one they use: a letter is never written into the old
// folder and recorded against the new one (G3-S3-2). The callback answers
// the reader with the old folder, as a reader's snapshot can during the
// change, and the transaction with the new one.
func TestR55_TheSaveFolderIsReadWhereTheLetterIsRecorded(t *testing.T) {
	f := newFixture(t)
	old, moved := t.TempDir(), t.TempDir()
	f.svc.UseSaveFolder(func(_ context.Context, q documents.Querier) (string, bool, error) {
		if _, inTx := q.(*sql.Tx); inTx {
			return moved, true, nil
		}
		return old, true, nil
	})
	f.svc.UseFiles(&binner{})
	letters := func(dir string) []string {
		t.Helper()
		found, err := filepath.Glob(filepath.Join(dir, "*", "*.pdf"))
		if err != nil {
			t.Fatal(err)
		}
		return found
	}
	id := f.app(t, "Acme", "Dev")
	if _, err := f.svc.WriteLetter(ctx, id, letter("One.")); err != nil {
		t.Fatal(err)
	}
	if got := letters(moved); len(got) != 1 || len(letters(old)) != 0 {
		t.Fatalf("approval: %v in the new folder, %v in the old one; want it in the new one", got, letters(old))
	}
	if err := os.Remove(letters(moved)[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Remake(ctx, id); err != nil {
		t.Fatal(err)
	}
	if got := letters(moved); len(got) != 1 || len(letters(old)) != 0 {
		t.Fatalf("Make it again: %v in the new folder, %v in the old one; want it in the new one", got, letters(old))
	}
	// Locate… checked the file against the old folder: it's refused, to
	// be chosen again in the new one.
	stray := filepath.Join(old, "Cover Letters", "Acme.pdf")
	if err := os.MkdirAll(filepath.Dir(stray), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stray, []byte("%PDF-1.7\nx\n%%EOF\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Locate(ctx, id, stray); apperr.CodeOf(err) != apperr.CodeConflict {
		t.Fatalf("Locate across a change of folder = %v, want a conflict", err)
	}
}

// TestR81_LocateRefusesTheResumeCopy: Locate… never points a letter at the
// copy of a resume LeGaJ keeps in the save folder, whatever its case: the
// next resume files that copy in Old Docs, and the letter would go
// missing (G3-CR4).
func TestR81_LocateRefusesTheResumeCopy(t *testing.T) {
	f := newFixture(t)
	save, _ := f.withSaveFolder(t)
	mine := f.app(t, "Acme", "Dev")
	if err := os.Remove(f.approve(t, mine, "One.")); err != nil {
		t.Fatal(err)
	}
	copied := filepath.Join(save, "Resumes", "Ada CV.pdf")
	if err := os.MkdirAll(filepath.Dir(copied), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(copied, []byte("%PDF-1.7\nAda\n%%EOF\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := f.db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO resume_files (file_name, stored_path, mime_type, sha256, size_bytes, uploaded_at, saved_path)
			VALUES ('Ada CV.pdf', 'resumes/ada.pdf', 'application/pdf', 'ada', 1, '2026-12-22T09:00:00.000Z', ?)`, filepath.Join("Resumes", "ada cv.pdf"))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Locate(ctx, mine, copied); apperr.CodeOf(err) != apperr.CodeInvalid || !strings.Contains(apperr.UserMessage(err), "resume") {
		t.Fatalf("Locate(the resume's copy) = %v, want refused, naming the resume", err)
	}
	if lf, err := f.svc.LatestFile(ctx, mine); err != nil || !lf.Missing {
		t.Fatalf("a refused Locate changed the letter: %+v, %v", lf, err)
	}
}

// TestR81_LocateRefusesAnotherLettersFile: Locate… never points a letter
// at a PDF LeGaJ keeps for another letter, this job's older ones included,
// or purging that one would bin a located file (gate 44, G44-R2).
func TestR81_LocateRefusesAnotherLettersFile(t *testing.T) {
	f := newFixture(t)
	f.withSaveFolder(t)
	mine := f.app(t, "Acme", "Dev")
	older := f.approve(t, mine, "One.")
	newest := f.approve(t, mine, "Two.")
	other := f.app(t, "Globex", "Dev")
	theirs := f.approve(t, other, "Hi.")
	if err := os.Remove(newest); err != nil {
		t.Fatal(err)
	}
	for _, taken := range []string{theirs, older} {
		if _, err := f.svc.Locate(ctx, mine, taken); apperr.CodeOf(err) != apperr.CodeInvalid {
			t.Errorf("Locate(%q) = %v, want refused", taken, err)
		}
	}
	// Renamed in Explorer by case alone, it's still the other job's file:
	// Windows ignores case, and so does the check.
	shouted := filepath.Join(filepath.Dir(theirs), strings.ToUpper(filepath.Base(theirs)))
	if err := os.Rename(theirs, shouted); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Locate(ctx, mine, shouted); apperr.CodeOf(err) != apperr.CodeInvalid {
		t.Errorf("Locate(%q) = %v, want refused", shouted, err)
	}
	if lf, err := f.svc.LatestFile(ctx, mine); err != nil || !lf.Missing {
		t.Fatalf("a refused Locate changed the letter: %+v, %v", lf, err)
	}
	if lf, err := f.svc.LatestFile(ctx, other); err != nil || lf.Missing || !strings.EqualFold(lf.Path, theirs) {
		t.Fatalf("the other job's letter = %+v, %v", lf, err)
	}
}
