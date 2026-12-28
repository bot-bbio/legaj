package documents_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/bot-bbio/legaj/internal/documents"
	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/store"
	"github.com/bot-bbio/legaj/internal/testenv"
)

type record struct {
	root, path, sha string
}

func (f *fixture) records(t *testing.T) []record {
	t.Helper()
	rows, err := f.db.Reader().QueryContext(ctx, `SELECT file_root, file_path, coalesce(file_sha256, '') FROM documents ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []record
	for rows.Next() {
		var r record
		if err := rows.Scan(&r.root, &r.path, &r.sha); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func hash(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// lock holds path open the way a PDF viewer does: others may read it, but
// it can't be moved or deleted until the returned func closes it.
func lock(t *testing.T, path string) func() {
	t.Helper()
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	closed := false
	unlock := func() {
		if !closed {
			closed = true
			_ = windows.CloseHandle(h)
		}
	}
	t.Cleanup(unlock)
	return unlock
}

// TestR56_NothingMovesBeforeAFolderIsChosen: until the user chooses a save
// folder, the data folder's letters stay where they are (P-F3).
func TestR56_NothingMovesBeforeAFolderIsChosen(t *testing.T) {
	f := newFixture(t)
	path := f.approve(t, f.app(t, "Acme", "Dev"), "Hi.")
	check := func(when string) {
		t.Helper()
		m, err := f.svc.MoveToSaveFolder(ctx)
		if err != nil || m.Moved != 0 || len(m.Failed) != 0 {
			t.Fatalf("%s: %+v, %v", when, m, err)
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("%s: the letter moved: %v", when, err)
		}
	}
	check("no save folder")
	dir := t.TempDir()
	f.svc.UseSaveFolder(func(context.Context, documents.Querier) (string, bool, error) { return dir, false, nil })
	check("the default folder, not chosen yet")
	if got := names(t, dir); len(got) != 0 {
		t.Fatalf("the unchosen folder holds %q", got)
	}
	if r := f.records(t); len(r) != 1 || r[0].root != "data" {
		t.Fatalf("records = %+v", r)
	}
}

// TestR56_LettersMoveIntoCoverLetters: once a folder is chosen, the data
// folder's letters are copied byte for byte into Cover Letters under
// R55's names, twins told apart, recorded with their hash, and removed
// from the data folder. A soft-deleted application's letter waits for its
// purge. Running it again moves nothing.
func TestR56_LettersMoveIntoCoverLetters(t *testing.T) {
	f := newFixture(t)
	first := f.appAt(t, "Amazon", "Software Engineer | Remote", "Seattle")
	twin := f.appAt(t, "Amazon", "Software Engineer", "Austin")
	gone := f.app(t, "Globex", "Dev")
	v1 := readFile(t, f.approve(t, first, "One."))
	v2 := readFile(t, f.approve(t, first, "Two."))
	v3 := readFile(t, f.approve(t, twin, "Three."))
	gonePath := f.approve(t, gone, "Gone.")
	if err := f.db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE applications SET deleted_at = ? WHERE id = ?`, store.FormatTime(time.Now()), gone)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	save, _ := f.withSaveFolder(t)
	before := f.docChanges()
	m, err := f.svc.MoveToSaveFolder(ctx)
	if err != nil || m.Moved != 3 || len(m.Failed) != 0 {
		t.Fatalf("move = %+v, %v", m, err)
	}
	moved := f.docChanges()
	if moved == before {
		t.Fatal("moving letters announced no change to the documents (R3)")
	}
	letters := filepath.Join(save, documents.CoverLetters)
	want := map[string][]byte{
		"Amazon - Software Engineer.pdf":          v1,
		"Amazon - Software Engineer v2.pdf":       v2,
		"Amazon - Software Engineer (Austin).pdf": v3,
	}
	for name, b := range want {
		if !bytes.Equal(readFile(t, filepath.Join(letters, name)), b) {
			t.Errorf("%s isn't the letter byte for byte", name)
		}
	}
	if got := names(t, letters); len(got) != 3 {
		t.Fatalf("Cover Letters holds %q", got)
	}
	if left := filesUnder(t, filepath.Join(f.dir, documents.Folder)); len(left) != 1 || left[0] != gonePath {
		t.Fatalf("the data folder holds %q, want only the deleted application's letter", left)
	}
	r := f.records(t)
	wantRecords := []record{
		{"save", filepath.Join(documents.CoverLetters, "Amazon - Software Engineer.pdf"), hash(v1)},
		{"save", filepath.Join(documents.CoverLetters, "Amazon - Software Engineer v2.pdf"), hash(v2)},
		{"save", filepath.Join(documents.CoverLetters, "Amazon - Software Engineer (Austin).pdf"), hash(v3)},
	}
	if len(r) != 4 || !slices.Equal(r[:3], wantRecords) || r[3].root != "data" {
		t.Fatalf("records = %+v", r)
	}
	if lf, err := f.svc.LatestFile(ctx, first); err != nil || lf.Missing || filepath.Base(lf.Path) != "Amazon - Software Engineer v2.pdf" {
		t.Fatalf("latest = %+v, %v", lf, err)
	}
	again, err := f.svc.MoveToSaveFolder(ctx)
	if err != nil || again.Moved != 0 || len(again.Failed) != 0 || len(names(t, letters)) != 3 {
		t.Fatalf("a second run: %+v, %v", again, err)
	}
	if f.docChanges() != moved {
		t.Fatal("a run that moved nothing announced a change")
	}
	if last := f.svc.LastMove(); last.Moved != 0 || len(last.Failed) != 0 {
		t.Fatalf("last move = %+v", last)
	}
}

// TestR56_AnOpenLetterStaysAndMovesNextTime: a letter another program
// holds open stays where it is, record and all, and is reported; the
// others move. Once it's closed, the next run moves it.
func TestR56_AnOpenLetterStaysAndMovesNextTime(t *testing.T) {
	f := newFixture(t)
	id := f.app(t, "Acme", "Dev")
	path := f.approve(t, id, "Hi.")
	orig := readFile(t, path)
	f.approve(t, f.app(t, "Globex", "Dev"), "Hi.")
	save, _ := f.withSaveFolder(t)
	letters := filepath.Join(save, documents.CoverLetters)
	unlock := lock(t, path)
	m, err := f.svc.MoveToSaveFolder(ctx)
	unlock()
	if err != nil || m.Moved != 1 || len(m.Failed) != 1 {
		t.Fatalf("move = %+v, %v", m, err)
	}
	if u := m.Failed[0]; u.AppID != id || u.Company != "Acme" || u.Role != "Dev" || u.Version != 1 || !strings.Contains(u.Reason, "open in another program") {
		t.Fatalf("reported %+v", u)
	}
	if last := f.svc.LastMove(); last.Moved != 1 || len(last.Failed) != 1 {
		t.Fatalf("last move = %+v", last)
	}
	if !bytes.Equal(readFile(t, path), orig) || f.records(t)[0].root != "data" {
		t.Fatal("the open letter didn't stay as it was")
	}
	if got := names(t, letters); !slices.Equal(got, []string{"Globex - Dev.pdf"}) {
		t.Fatalf("Cover Letters holds %q", got)
	}
	m, err = f.svc.MoveToSaveFolder(ctx)
	if err != nil || m.Moved != 1 || len(m.Failed) != 0 {
		t.Fatalf("the next run: %+v, %v", m, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) || !bytes.Equal(readFile(t, filepath.Join(letters, "Acme - Dev.pdf")), orig) {
		t.Fatal("the closed letter didn't move")
	}
}

// TestR56_AFailedCopyLeavesEverythingAsItWas: a save folder that refuses
// new files, or a copy that doesn't match the original (in size, or in one
// byte at the same size), leaves the letter where it was with its record,
// and nothing in Cover Letters.
func TestR56_AFailedCopyLeavesEverythingAsItWas(t *testing.T) {
	f := newFixture(t)
	path := f.approve(t, f.app(t, "Acme", "Dev"), "Hi.")
	orig := readFile(t, path)
	save, _ := f.withSaveFolder(t)
	letters := filepath.Join(save, documents.CoverLetters)
	if err := os.MkdirAll(letters, 0o700); err != nil {
		t.Fatal(err)
	}
	unchanged := func(when string) {
		t.Helper()
		if !bytes.Equal(readFile(t, path), orig) || f.records(t)[0].root != "data" || len(filesUnder(t, filepath.Join(f.dir, documents.Folder))) != 1 {
			t.Fatalf("%s: the letter didn't stay as it was", when)
		}
		if got := names(t, letters); len(got) != 0 {
			t.Fatalf("%s: Cover Letters holds %q", when, got)
		}
	}
	allow := testenv.DenyNewFiles(t, letters)
	m, err := f.svc.MoveToSaveFolder(ctx)
	allow()
	if err != nil || m.Moved != 0 || len(m.Failed) != 1 || !strings.Contains(m.Failed[0].Reason, "couldn't copy") {
		t.Fatalf("a folder refusing files: %+v, %v", m, err)
	}
	unchanged("a folder refusing files")

	restore := documents.SetAfterCopy(func(p string) { _ = os.WriteFile(p, []byte("%PDF not the letter"), 0o600) })
	m, err = f.svc.MoveToSaveFolder(ctx)
	restore()
	if err != nil || m.Moved != 0 || len(m.Failed) != 1 {
		t.Fatalf("a bad copy: %+v, %v", m, err)
	}
	unchanged("a bad copy")

	restore = documents.SetAfterCopy(func(p string) {
		if b, err := os.ReadFile(p); err == nil && len(b) > 0 {
			b[len(b)-1] ^= 0xff
			_ = os.WriteFile(p, b, 0o600)
		}
	})
	m, err = f.svc.MoveToSaveFolder(ctx)
	restore()
	if err != nil || m.Moved != 0 || len(m.Failed) != 1 {
		t.Fatalf("a copy with one byte changed: %+v, %v", m, err)
	}
	unchanged("a copy with one byte changed")

	if m, err := f.svc.MoveToSaveFolder(ctx); err != nil || m.Moved != 1 {
		t.Fatalf("once it can: %+v, %v", m, err)
	}
}

// TestR56_AnInterruptedMoveIsPickedUp: a letter left set aside by a run
// that stopped midway is put back and moved; a record pointing outside the
// data folder is never followed.
func TestR56_AnInterruptedMoveIsPickedUp(t *testing.T) {
	f := newFixture(t)
	path := f.approve(t, f.app(t, "Acme", "Dev"), "Hi.")
	orig := readFile(t, path)
	if err := os.Rename(path, path+".moving"); err != nil {
		t.Fatal(err)
	}
	outsideID := f.app(t, "Globex", "Dev")
	f.approve(t, outsideID, "Hi.")
	outside := filepath.Join(filepath.Dir(f.dir), "outside.pdf")
	if err := os.WriteFile(outside, []byte("%PDF not LeGaJ's"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE documents SET file_path = '../outside.pdf' WHERE application_id = ?`, outsideID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	save, _ := f.withSaveFolder(t)
	m, err := f.svc.MoveToSaveFolder(ctx)
	if err != nil || m.Moved != 1 || len(m.Failed) != 1 || m.Failed[0].AppID != outsideID || !strings.Contains(m.Failed[0].Reason, "outside") {
		t.Fatalf("move = %+v, %v", m, err)
	}
	if !bytes.Equal(readFile(t, filepath.Join(save, documents.CoverLetters, "Acme - Dev.pdf")), orig) {
		t.Fatal("the interrupted letter didn't move")
	}
	if _, err := os.Stat(path + ".moving"); !os.IsNotExist(err) {
		t.Fatalf("the set-aside file is left: %v", err)
	}
	if string(readFile(t, outside)) != "%PDF not LeGaJ's" {
		t.Fatal("a record pointing outside was followed")
	}
}

// TestR56_MovingClearsTheApplicationsFolderOnly: once its letters move, an
// application's own folder in the data folder goes, but the documents
// folder stays, even for a record that names a file right inside it.
func TestR56_MovingClearsTheApplicationsFolderOnly(t *testing.T) {
	f := newFixture(t)
	path := f.approve(t, f.app(t, "Acme", "Dev"), "Hi.")
	topID := f.app(t, "Globex", "Dev")
	top := f.approve(t, topID, "Hi.")
	documentsDir := filepath.Join(f.dir, documents.Folder)
	moved := filepath.Join(documentsDir, "top.pdf")
	if err := os.Rename(top, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Dir(top)); err != nil {
		t.Fatal(err)
	}
	if err := f.db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE documents SET file_path = ? WHERE application_id = ?`, documents.Folder+"/top.pdf", topID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	f.withSaveFolder(t)
	if m, err := f.svc.MoveToSaveFolder(ctx); err != nil || m.Moved != 2 || len(m.Failed) != 0 {
		t.Fatalf("move = %+v, %v", m, err)
	}
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatalf("the application's emptied folder is left: %v", err)
	}
	if fi, err := os.Stat(documentsDir); err != nil || !fi.IsDir() {
		t.Fatalf("the documents folder went with its last letter: %v", err)
	}
}

// docChanges counts the document changes announced so far.
func (f *fixture) docChanges() int {
	n := 0
	for _, e := range f.rec.Events() {
		if c, ok := e.Payload.(events.Changed); ok && c.Entity == events.EntityDocument {
			n++
		}
	}
	return n
}

// TestR56_ALetterMadeAgainMidwayIsNotLost: a letter whose record changes
// while it moves (made again meanwhile) stays where it is, its new file
// untouched and nothing left in Cover Letters; the next run moves the new
// file.
func TestR56_ALetterMadeAgainMidwayIsNotLost(t *testing.T) {
	f := newFixture(t)
	path := f.approve(t, f.app(t, "Acme", "Dev"), "Hi.")
	remade := filepath.Join(filepath.Dir(path), "remade.pdf")
	newer := []byte("%PDF the letter made again")
	save, _ := f.withSaveFolder(t)
	restore := documents.SetBeforeMove(func(id int64) {
		if err := os.WriteFile(remade, newer, 0o600); err != nil {
			t.Error(err)
		}
		rel, err := filepath.Rel(f.dir, remade)
		if err != nil {
			t.Error(err)
		}
		if err := f.db.Tx(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `UPDATE documents SET file_path = ? WHERE id = ?`, filepath.ToSlash(rel), id)
			return err
		}); err != nil {
			t.Error(err)
		}
	})
	m, err := f.svc.MoveToSaveFolder(ctx)
	restore()
	if err != nil || m.Moved != 0 || len(m.Failed) != 1 {
		t.Fatalf("move = %+v, %v", m, err)
	}
	letters := filepath.Join(save, documents.CoverLetters)
	if got := filesUnder(t, save); len(got) != 0 {
		t.Fatalf("the save folder holds %q", got)
	}
	if !bytes.Equal(readFile(t, remade), newer) {
		t.Fatal("the letter made again changed")
	}
	if r := f.records(t); len(r) != 1 || r[0].root != "data" || filepath.Base(r[0].path) != "remade.pdf" {
		t.Fatalf("records = %+v", r)
	}
	if m, err := f.svc.MoveToSaveFolder(ctx); err != nil || m.Moved != 1 {
		t.Fatalf("the next run: %+v, %v", m, err)
	}
	if !bytes.Equal(readFile(t, filepath.Join(letters, "Acme - Dev.pdf")), newer) {
		t.Fatal("the next run didn't move the letter made again")
	}
}
