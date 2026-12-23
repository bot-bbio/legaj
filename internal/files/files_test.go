package files_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/files"
	"github.com/bot-bbio/legaj/internal/proc"
	"github.com/bot-bbio/legaj/internal/testenv"
)

func TestMain(m *testing.M) { testenv.Main(m) }

var ctx = context.Background()

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func exists(path string) bool { _, err := os.Lstat(path); return err == nil }

// junction makes link a junction to target, as mklink /J does (no admin
// rights needed), and removes it before the temp folders go.
func junction(t *testing.T, link, target string) {
	t.Helper()
	if out, err := proc.Command(ctx, "cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Fatalf("mklink /J: %v %s", err, out)
	}
	t.Cleanup(func() { _ = os.Remove(link) })
}

// final is what Windows calls path.
func final(t *testing.T, path string) string {
	t.Helper()
	p, err := files.FinalPath(path)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// setup is a save folder and a data folder, with ops confined to them.
func setup(t *testing.T) (ops *files.Ops, save, data string) {
	t.Helper()
	save, data = t.TempDir(), testenv.Isolate(t)
	return files.New(func(context.Context) ([]string, error) { return []string{data, save}, nil }), save, data
}

// TestR57_ResolveSeesThroughJunctions: a junction is followed to where it
// leads, ".." is cleaned away, and a path not made yet resolves through
// its nearest parent.
func TestR57_ResolveSeesThroughJunctions(t *testing.T) {
	root, elsewhere := t.TempDir(), t.TempDir()
	write(t, filepath.Join(elsewhere, "f.txt"), "x")
	junction(t, filepath.Join(root, "link"), elsewhere)
	for in, want := range map[string]string{
		filepath.Join(root, "link", "f.txt"):              filepath.Join(final(t, elsewhere), "f.txt"),
		filepath.Join(root, "link", "new", "g.txt"):       filepath.Join(final(t, elsewhere), "new", "g.txt"),
		root + `\sub\..\link\f.txt`:                       filepath.Join(final(t, elsewhere), "f.txt"),
		filepath.Join(root, "missing", "deeper", "x.pdf"): filepath.Join(final(t, root), "missing", "deeper", "x.pdf"),
	} {
		if got, err := files.Resolve(in); err != nil || got != want {
			t.Errorf("Resolve(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{`relative\f.txt`, `\\?\` + root, `\\.\` + root, ""} {
		if got, err := files.Resolve(bad); err == nil {
			t.Errorf("Resolve(%q) = %q, want refused", bad, got)
		}
	}
	if !files.Overlap(filepath.Join(root, "link"), elsewhere) || files.Overlap(root, elsewhere) {
		t.Fatal("Overlap doesn't see through the junction")
	}
	if !files.Same(filepath.Join(root, "link"), strings.ToUpper(elsewhere)) || files.Same(root, elsewhere) {
		t.Fatal("Same doesn't see through the junction")
	}
	for _, c := range []struct {
		base, path string
		want       bool
	}{
		{`C:\Jobs`, `C:\Jobs`, true},
		{`C:\Jobs`, `c:\jobs\Cover Letters\a.pdf`, true},
		{`C:\Jobs`, `C:\Jobs2\a.pdf`, false},
		{`C:\Jobs\`, `C:\Jobs\a.pdf`, true},
		{`C:\`, `C:\a.pdf`, true},
		{`C:\Jobs\Sub`, `C:\Jobs`, false},
	} {
		if got := files.Contains(c.base, c.path); got != c.want {
			t.Errorf("Contains(%q, %q) = %v, want %v", c.base, c.path, got, c.want)
		}
	}
	for in, want := range map[string]string{`\\?\C:\x\y.pdf`: `C:\x\y.pdf`, `\\?\UNC\srv\share\y.pdf`: `\\srv\share\y.pdf`} {
		if got := files.DOSPath(in); got != want {
			t.Errorf("DOSPath(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestR57_OperationsStayInsideTheFolders: a path that leaves the save and
// data folders, by "..", a full path elsewhere or a junction, is refused
// by every operation, as are folders and the folders themselves; nothing
// is touched.
func TestR57_OperationsStayInsideTheFolders(t *testing.T) {
	ops, save, data := setup(t)
	elsewhere := t.TempDir()
	outside := filepath.Join(elsewhere, "theirs.pdf")
	write(t, outside, "not LeGaJ's")
	junction(t, filepath.Join(save, "Cover Letters"), elsewhere)
	write(t, filepath.Join(save, "Resumes", "cv.pdf"), "cv")
	dest := t.TempDir()
	for _, path := range []string{
		outside,
		filepath.Join(save, "Cover Letters", "theirs.pdf"), // through the junction
		save + `\Resumes\..\..\` + filepath.Base(elsewhere) + `\theirs.pdf`,
		`Resumes\cv.pdf`,
		`\\?\` + filepath.Join(save, "Resumes", "cv.pdf"),
		filepath.Join(save, "Resumes"), // a folder
		save,
		data,
	} {
		if _, err := ops.Rename(ctx, path, "renamed.pdf"); err == nil {
			t.Errorf("Rename(%q) allowed", path)
		}
		if err := ops.Delete(ctx, path); err == nil {
			t.Errorf("Delete(%q) allowed", path)
		}
		if err := ops.DeletePermanently(ctx, path); err == nil {
			t.Errorf("DeletePermanently(%q) allowed", path)
		}
		if _, err := ops.CopyTo(ctx, path, dest); err == nil {
			t.Errorf("CopyTo(%q) allowed", path)
		}
	}
	if read(t, outside) != "not LeGaJ's" || read(t, filepath.Join(save, "Resumes", "cv.pdf")) != "cv" {
		t.Fatal("a refused operation touched a file")
	}
	if entries, _ := os.ReadDir(dest); len(entries) != 0 {
		t.Fatalf("a refused copy arrived: %v", entries)
	}
	// Inside the data folder works too.
	write(t, filepath.Join(data, "exports", "round.ics"), "ics")
	if _, err := ops.CopyTo(ctx, filepath.Join(data, "exports", "round.ics"), dest); err != nil {
		t.Fatalf("copy from the data folder: %v", err)
	}
	if _, err := ops.Rename(ctx, filepath.Join(save, "gone.pdf"), "x.pdf"); apperr.CodeOf(err) != apperr.CodeNotFound {
		t.Fatalf("rename a missing file: %v", err)
	}
}

// TestR57_RenameRefusesBadNames: separators, "." and "..", characters and
// device names Windows refuses, a trailing dot or space and over-long
// names are refused with the reason, and the file keeps its name.
func TestR57_RenameRefusesBadNames(t *testing.T) {
	ops, save, _ := setup(t)
	cv := filepath.Join(save, "Resumes", "cv.pdf")
	write(t, cv, "cv")
	for name, reason := range map[string]string{
		"":                                "Type a name",
		"   ":                             "Type a name",
		`a\b.pdf`:                         `\ or /`,
		"a/b.pdf":                         `\ or /`,
		`..\cv.pdf`:                       `\ or /`,
		"..":                              `\ or /`,
		".":                               `\ or /`,
		"a:b.pdf":                         "can't contain",
		"a<b>.pdf":                        "can't contain",
		"what?.pdf":                       "can't contain",
		"tab\there.pdf":                   "can't contain",
		"cv.pdf.":                         "end with a dot or a space",
		"cv.pdf ":                         "end with a dot or a space",
		"CON":                             "device",
		"con.pdf":                         "device",
		"NUL.txt":                         "device",
		"Lpt9 .pdf":                       "device",
		strings.Repeat("é", 256):          "too long",
		strings.Repeat("\U0001F600", 128): "too long", // 128 characters, 256 UTF-16 units
		strings.Repeat("a", 252) + ".pdf": "too long",
	} {
		_, err := ops.Rename(ctx, cv, name)
		if apperr.CodeOf(err) != apperr.CodeInvalid || !strings.Contains(apperr.UserMessage(err), reason) {
			t.Errorf("Rename to %q: %v, want refused: %q", name, err, reason)
		}
	}
	if read(t, cv) != "cv" {
		t.Fatal("a refused rename moved the file")
	}
	if err := files.ValidName("Ada Lovelace - Resume (2024).pdf"); err != nil {
		t.Fatalf("a good name refused: %v", err)
	}
}

// TestR57_RenameNeverReplaces: a rename stays in the file's folder and is
// refused when the name is taken; changing only the case works; a name
// that makes the path too long for Windows is refused.
func TestR57_RenameNeverReplaces(t *testing.T) {
	ops, save, _ := setup(t)
	cv, other := filepath.Join(save, "Resumes", "cv.pdf"), filepath.Join(save, "Resumes", "other.pdf")
	write(t, cv, "cv")
	write(t, other, "other")
	got, err := ops.Rename(ctx, cv, "Ada CV.pdf")
	if err != nil || got != filepath.Join(final(t, save), "Resumes", "Ada CV.pdf") || read(t, got) != "cv" || exists(cv) {
		t.Fatalf("rename = %q, %v", got, err)
	}
	if _, err := ops.Rename(ctx, got, "other.pdf"); apperr.CodeOf(err) != apperr.CodeConflict {
		t.Fatalf("rename onto a taken name: %v", err)
	}
	if read(t, got) != "cv" || read(t, other) != "other" {
		t.Fatal("a rename replaced a file")
	}
	upper, err := ops.Rename(ctx, got, "ADA CV.pdf")
	if err != nil || filepath.Base(final(t, upper)) != "ADA CV.pdf" {
		t.Fatalf("case-only rename = %q, %v", upper, err)
	}
	deep := filepath.Join(save, strings.Repeat("d", 100), strings.Repeat("e", 60), "x.pdf")
	write(t, deep, "deep")
	if _, err := ops.Rename(ctx, deep, strings.Repeat("n", 120)+".pdf"); apperr.CodeOf(err) != apperr.CodeInvalid || !strings.Contains(apperr.UserMessage(err), "longer than Windows allows") {
		t.Fatalf("a too-long path: %v", err)
	}
}

// TestR57_DeleteGoesToTheRecycleBin: a deleted file is in the Recycle Bin,
// where the user can restore it. The test removes its own entry after.
func TestR57_DeleteGoesToTheRecycleBin(t *testing.T) {
	ops, save, _ := setup(t)
	if !files.HasRecycleBin(final(t, save)) {
		t.Skip("the temp folder's drive has no Recycle Bin")
	}
	var nonce [8]byte
	_, _ = rand.Read(nonce[:])
	path := filepath.Join(save, "Cover Letters", "legaj-recycle-test-"+hex.EncodeToString(nonce[:])+".txt")
	write(t, path, "restore me")
	resolved := final(t, path)
	if err := ops.Delete(ctx, path); err != nil {
		t.Fatal(err)
	}
	if exists(path) {
		t.Fatal("the file is still in its folder")
	}
	iFile, rFile := testenv.Recycled(t, resolved)
	if iFile == "" {
		t.Fatal("the file isn't in the Recycle Bin")
	}
	if read(t, rFile) != "restore me" {
		t.Fatal("the Recycle Bin's copy differs")
	}
}

// TestR57_TheNoRecycleBinMessageIsTheOneFilesAsksOn: Wails gives the
// frontend only an error's message, and the Files tab asks before deleting
// for good when the message matches its NO_RECYCLE_BIN pattern, so the
// backend's wording must keep matching it (G3-S3-5).
func TestR57_TheNoRecycleBinMessageIsTheOneFilesAsksOn(t *testing.T) {
	src, err := os.ReadFile("../../frontend/src/views/Files.svelte")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`const NO_RECYCLE_BIN = /([^/]+)/i;`).FindSubmatch(src)
	if m == nil {
		t.Fatal("Files.svelte has no NO_RECYCLE_BIN pattern")
	}
	ops, save, _ := setup(t)
	ops.SetHasBin(func(string) bool { return false })
	path := filepath.Join(save, "Old Docs", "cv.pdf")
	write(t, path, "cv")
	err = ops.Delete(ctx, path)
	if msg := apperr.UserMessage(err); apperr.CodeOf(err) != apperr.CodeNoRecycleBin || !regexp.MustCompile(`(?i)`+string(m[1])).MatchString(msg) {
		t.Fatalf("Delete said %q (%v); the Files tab asks first only on /%s/i", msg, err, m[1])
	}
}

// TestR57_NoRecycleBinAsksFirst: on a drive without a Recycle Bin, Delete
// deletes nothing and says so, so the user can be asked; only then does
// DeletePermanently delete. The rule: a fixed NTFS or ReFS drive, not
// Google Drive's.
func TestR57_NoRecycleBinAsksFirst(t *testing.T) {
	ops, save, _ := setup(t)
	ops.SetHasBin(func(string) bool { return false })
	path := filepath.Join(save, "Old Docs", "cv.pdf")
	write(t, path, "cv")
	if err := ops.Delete(ctx, path); apperr.CodeOf(err) != apperr.CodeNoRecycleBin || !exists(path) {
		t.Fatalf("delete without a Recycle Bin: %v (file there: %v)", err, exists(path))
	}
	if err := ops.DeletePermanently(ctx, path); err != nil || exists(path) {
		t.Fatalf("delete permanently: %v (file there: %v)", err, exists(path))
	}
	type drive struct {
		kind          uint32
		fs, label, at string
	}
	for d, want := range map[drive]bool{
		{windows.DRIVE_FIXED, "NTFS", "", `C:\Users\ada\Documents\LeGaJ\x.pdf`}:          true,
		{windows.DRIVE_FIXED, "ReFS", "Data", `D:\LeGaJ\x.pdf`}:                          true,
		{windows.DRIVE_FIXED, "FAT32", "", `E:\LeGaJ\x.pdf`}:                             false,
		{windows.DRIVE_REMOVABLE, "NTFS", "USB", `E:\LeGaJ\x.pdf`}:                       false,
		{windows.DRIVE_REMOTE, "NTFS", "", `Z:\LeGaJ\x.pdf`}:                             false,
		{windows.DRIVE_CDROM, "UDF", "", `F:\x.pdf`}:                                     false,
		{windows.DRIVE_RAMDISK, "NTFS", "", `R:\x.pdf`}:                                  false,
		{windows.DRIVE_FIXED, "NTFS", "Google Drive", `G:\LeGaJ\x.pdf`}:                  false,
		{windows.DRIVE_FIXED, "NTFS", "", `G:\My Drive\LeGaJ\x.pdf`}:                     false,
		{windows.DRIVE_FIXED, "NTFS", "", `C:\Users\ada\OneDrive\Documents\LeGaJ\x.pdf`}: true,
	} {
		if got := files.BinOn(d.kind, d.fs, d.label, d.at); got != want {
			t.Errorf("%+v: has a Recycle Bin = %v, want %v", d, got, want)
		}
	}
	if files.HasRecycleBin(`\\server\share\LeGaJ\x.pdf`) {
		t.Fatal("a network share has no Recycle Bin")
	}
}

// TestR57_CopyToNeverReplaces: a copy goes beside a file of the same name
// in the folder picked, and the source stays.
func TestR57_CopyToNeverReplaces(t *testing.T) {
	ops, save, _ := setup(t)
	src := filepath.Join(save, "Cover Letters", "Acme - Engineer.pdf")
	write(t, src, "letter")
	dest := t.TempDir()
	write(t, filepath.Join(dest, "Acme - Engineer.pdf"), "the user's own")
	got, err := ops.CopyTo(ctx, src, dest)
	if err != nil || got != filepath.Join(dest, "Acme - Engineer (2).pdf") || read(t, got) != "letter" {
		t.Fatalf("copy = %q, %v", got, err)
	}
	if read(t, filepath.Join(dest, "Acme - Engineer.pdf")) != "the user's own" || read(t, src) != "letter" {
		t.Fatal("the copy replaced a file or moved the source")
	}
	for _, bad := range []string{`relative\dir`, filepath.Join(dest, "missing"), src} {
		if _, err := ops.CopyTo(ctx, src, bad); apperr.CodeOf(err) != apperr.CodeInvalid {
			t.Errorf("copy to %q: %v", bad, err)
		}
	}
}

// TestR55_WriteNewNeverReplaces: a write lands whole under a free name,
// and a taken one fails without touching the file there or leaving a temp
// file behind.
func TestR55_WriteNewNeverReplaces(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "Acme - Engineer.pdf")
	if err := files.WriteNew(dst, []byte("v1")); err != nil || read(t, dst) != "v1" {
		t.Fatalf("write: %v", err)
	}
	if err := files.WriteNew(dst, []byte("v2")); !errors.Is(err, fs.ErrExist) || read(t, dst) != "v1" {
		t.Fatalf("a second write onto the name: %v, content %q", err, read(t, dst))
	}
	got, err := files.FreeName(dir, "Acme - Engineer.pdf", func(p string) error { return files.WriteNew(p, []byte("v2")) })
	if err != nil || got != "Acme - Engineer (2).pdf" || read(t, filepath.Join(dir, got)) != "v2" {
		t.Fatalf("free name = %q, %v", got, err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Fatalf("the folder holds %d files, want 2 (no temp file left)", len(entries))
	}
}

// TestR54_SyncedBy: a folder under OneDrive's or Google Drive's folders is
// named, so the user is told before confirming a save folder there.
func TestR54_SyncedBy(t *testing.T) {
	oneDrive := t.TempDir()
	t.Setenv("OneDrive", oneDrive)
	t.Setenv("OneDriveConsumer", "")
	t.Setenv("OneDriveCommercial", "")
	for path, want := range map[string]string{
		filepath.Join(oneDrive, "Documents", "LeGaJ"): "OneDrive",
		`C:\Users\ada\OneDrive - Contoso\LeGaJ`:       "OneDrive",
		`G:\My Drive\LeGaJ`:                           "Google Drive",
		`G:\Shared drives\Team\LeGaJ`:                 "Google Drive",
		`C:\Users\ada\Google Drive\LeGaJ`:             "Google Drive",
		`C:\Users\ada\Documents\LeGaJ`:                "",
		`C:\Users\ada\My Drive Backups\LeGaJ`:         "",
	} {
		if got := files.SyncedBy(path); got != want {
			t.Errorf("SyncedBy(%q) = %q, want %q", path, got, want)
		}
	}
}

// TestR55_SafeNames: names Windows refuses are made safe.
func TestR55_SafeNames(t *testing.T) {
	for in, want := range map[string]string{
		"Ada CV.pdf":            "Ada CV.pdf",
		`AT&T: R/D <Lead>?.pdf`: "AT&T_ R_D _Lead__.pdf",
		"CON.pdf":               "_CON.pdf",
		"nul":                   "_nul",
		"Lpt1.txt":              "_Lpt1.txt",
		"report. . .":           "report",
		"  spaced  .pdf":        "spaced.pdf",
		"tab\there.pdf":         "tab_here.pdf",
		"con.tar.gz":            "_con.tar.gz",
		"nul .tar.gz":           "_nul .tar.gz",
		strings.Repeat("a", 10) + "." + strings.Repeat("b", 200): strings.Repeat("a", 10) + "." + strings.Repeat("b", 139),
		"":                                "file",
		"...":                             "file",
		strings.Repeat("a", 300) + ".pdf": strings.Repeat("a", 146) + ".pdf",
	} {
		if got := files.SafeName(in); got != want {
			t.Errorf("SafeName(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestR57_DeleteForGoodOnlyWithoutARecycleBin: on a drive with a Recycle
// Bin, DeletePermanently deletes nothing: Delete is the way there (gate
// 44, G44-C9).
func TestR57_DeleteForGoodOnlyWithoutARecycleBin(t *testing.T) {
	ops, save, _ := setup(t)
	ops.SetHasBin(func(string) bool { return true })
	path := filepath.Join(save, "Old Docs", "cv.pdf")
	write(t, path, "cv")
	if err := ops.DeletePermanently(ctx, path); apperr.CodeOf(err) != apperr.CodeInvalid || !exists(path) {
		t.Fatalf("delete for good with a Recycle Bin: %v (file there: %v)", err, exists(path))
	}
}

// TestR54_ACrossDriveMoveThatKeepsItsSourceFails: across drives Windows
// copies, then deletes the source, and says the move worked even when the
// delete failed (the file open in a program that lets others read it but
// not delete it). MoveAll then removes the copy and fails, so only the
// source is left. A move on one drive is a rename and isn't checked
// (G3-S3-3).
func TestR54_ACrossDriveMoveThatKeepsItsSourceFails(t *testing.T) {
	copyOnly := func(src, dst string) error { return files.CopyNew(src, dst) }
	src := filepath.Join(t.TempDir(), "letter.pdf")
	write(t, src, "letter")
	dst := filepath.Join(t.TempDir(), "letter.pdf")
	other := `\\?\` + src // the drive named another way, as another drive is
	if err := files.MoveAllWith(other, dst, copyOnly); err == nil {
		t.Fatal("a move that kept its source reported success")
	}
	if _, err := os.Stat(dst); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the copy stayed: %v", err)
	}
	if got, err := os.ReadFile(src); err != nil || string(got) != "letter" {
		t.Fatalf("the source = %q, %v", got, err)
	}

	if err := files.MoveAllWith(other, dst, files.MoveNoReplace); err != nil {
		t.Fatalf("a move that took its source: %v", err)
	}
	if _, err := os.Stat(src); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the source stayed: %v", err)
	}
	if got, err := os.ReadFile(dst); err != nil || string(got) != "letter" {
		t.Fatalf("the moved file = %q, %v", got, err)
	}

	back := filepath.Join(filepath.Dir(src), "again.pdf")
	if err := files.MoveAllWith(dst, back, copyOnly); err != nil {
		t.Fatalf("a move on one drive was checked: %v", err)
	}
}
