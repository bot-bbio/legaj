package opener_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/files"
	"github.com/bot-bbio/legaj/internal/opener"
	"github.com/bot-bbio/legaj/internal/proc"
	"github.com/bot-bbio/legaj/internal/testenv"
)

func TestMain(m *testing.M) { testenv.Main(m) }

// recorder stands in for ShellExecute: it records instead of launching.
type recorder struct{ launched []string }

func (r *recorder) Launch(target string) error {
	r.launched = append(r.launched, target)
	return nil
}

func newOpener(t *testing.T) (*opener.Opener, *recorder, string) {
	t.Helper()
	dir := testenv.Isolate(t)
	rec := &recorder{}
	return opener.New(func(context.Context) ([]string, error) { return []string{dir}, nil }, rec), rec, dir
}

// final is what Windows calls path: what the opener launches.
func final(t *testing.T, path string) string {
	t.Helper()
	p, err := files.FinalPath(path)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestR33_RejectsFileAmpersandAndJavascript(t *testing.T) {
	o, rec, _ := newOpener(t)
	payloads := []string{
		`file:///x&cd>pwned.txt`, // A8
		`file:///C:/Windows/System32/calc.exe`,
		`javascript:alert(1)`,
		`JavaScript:alert(1)`,
		`vbscript:msgbox(1)`,
		`data:text/html,<script>alert(1)</script>`,
		`ms-settings:privacy`,
		`search-ms:query=x`,
		`\\attacker\share\run.exe`,
		`C:\Windows\System32\calc.exe`,
		`calc.exe`,
		`https://user:pass@example.com/`,
		"https://example.com/\x00evil",
		"https://example.com/a\nb",
		`https://`,
		``,
	}
	for _, p := range payloads {
		err := o.OpenURL(p)
		if apperr.CodeOf(err) != apperr.CodeInvalid {
			t.Errorf("OpenURL(%q) err = %v, want invalid", p, err)
		}
	}
	if len(rec.launched) != 0 {
		t.Fatalf("launched %q; nothing may execute", rec.launched)
	}
}

func TestR33_AllowsHTTPSAndMailto(t *testing.T) {
	o, rec, _ := newOpener(t)
	for _, u := range []string{
		"https://jobs.lever.co/acme/abc?x=1&y=2",
		"http://example.com/jobs",
		"mailto:hr@example.com?subject=Follow%20up&body=Hi%20there",
	} {
		if err := o.OpenURL(u); err != nil {
			t.Fatalf("OpenURL(%q): %v", u, err)
		}
	}
	want := []string{
		"https://jobs.lever.co/acme/abc?x=1&y=2",
		"http://example.com/jobs",
		"mailto:hr@example.com?subject=Follow%20up&body=Hi%20there",
	}
	for i := range want {
		if rec.launched[i] != want[i] {
			t.Fatalf("launched %q, want %q", rec.launched[i], want[i])
		}
	}
}

func TestR33_AllowsDataDirFiles(t *testing.T) {
	o, rec, dir := newOpener(t)
	pdf := filepath.Join(dir, "documents", "Acme & Co_v1.pdf")
	if err := os.MkdirAll(filepath.Dir(pdf), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pdf, []byte("%PDF-1.7"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := o.OpenFile(pdf); err != nil {
		t.Fatal(err)
	}
	if len(rec.launched) != 1 || rec.launched[0] != final(t, pdf) {
		t.Fatalf("launched %q, want the absolute path (an & in a name is just a character)", rec.launched)
	}
}

func TestR33_RejectsFilesOutsideDataDirOrOfUnsafeType(t *testing.T) {
	o, rec, dir := newOpener(t)
	exe := filepath.Join(dir, "evil.exe")
	if err := os.WriteFile(exe, []byte("MZ"), 0o600); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside.pdf")
	if err := os.WriteFile(outside, []byte("%PDF"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{
		exe,                               // inside, but executable
		outside,                           // a real PDF outside the data folder
		filepath.Join(dir, "..", "x.pdf"), // traversal
		filepath.Join(dir, "missing.pdf"), // doesn't exist
		dir,                               // a folder
		`C:\Windows\System32\calc.exe`,
		`relative.pdf`,
	} {
		if err := o.OpenFile(p); err == nil {
			t.Errorf("OpenFile(%q) allowed", p)
		}
	}
	if len(rec.launched) != 0 {
		t.Fatalf("launched %q", rec.launched)
	}
}

func TestR33_OpenFolderOnlyInsideTheDataDir(t *testing.T) {
	o, rec, dir := newOpener(t)
	inside := filepath.Join(dir, "documents", "12_Acme")
	if err := os.MkdirAll(inside, 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(inside, "letter.pdf")
	if err := os.WriteFile(file, []byte("%PDF-"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := o.OpenFolder(inside); err != nil {
		t.Fatalf("a folder inside the data dir: %v", err)
	}
	if err := o.OpenFolder(dir); err != nil {
		t.Fatalf("the data folder itself: %v", err)
	}
	for _, bad := range []string{
		filepath.Dir(dir),             // outside
		file,                          // a file, not a folder
		filepath.Join(inside, "nope"), // missing
		filepath.Join(inside, "..", "..", "..", "Windows"),
		"documents",                 // relative
		inside + `\..\..\..` + `\x`, // escapes after cleaning
	} {
		if err := o.OpenFolder(bad); err == nil {
			t.Errorf("OpenFolder(%q) accepted", bad)
		}
	}
	if len(rec.launched) != 2 || rec.launched[0] != final(t, inside) || rec.launched[1] != final(t, dir) {
		t.Fatalf("launched %v", rec.launched)
	}
}

// TestR57_OpenerReachesTheSaveFolderOnly: files and folders in the save
// folder open too, as resolved paths; a junction in it that leads
// elsewhere doesn't. The save folder itself opens as a folder, never as a
// file. A roots error opens nothing.
func TestR57_OpenerReachesTheSaveFolderOnly(t *testing.T) {
	data, save, elsewhere := testenv.Isolate(t), t.TempDir(), t.TempDir()
	rec := &recorder{}
	o := opener.New(func(context.Context) ([]string, error) { return []string{data, save}, nil }, rec)
	notes := filepath.Join(save, "Resumes", "cv.md")
	if err := os.MkdirAll(filepath.Dir(notes), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(notes, []byte("# CV"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(elsewhere, "theirs.pdf"), []byte("%PDF"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(save, "Cover Letters")
	if out, err := proc.Command(context.Background(), "cmd", "/c", "mklink", "/J", link, elsewhere).CombinedOutput(); err != nil {
		t.Fatalf("mklink /J: %v %s", err, out)
	}
	t.Cleanup(func() { _ = os.Remove(link) })
	if err := o.OpenFile(filepath.Dir(notes) + `\..\Resumes\cv.md`); err != nil {
		t.Fatalf("a Markdown file in the save folder: %v", err)
	}
	if err := o.OpenFolder(filepath.Dir(notes) + `\..\Resumes`); err != nil {
		t.Fatalf("a folder in the save folder: %v", err)
	}
	if err := o.OpenFile(save); err == nil {
		t.Error("OpenFile opened the save folder")
	}
	for _, bad := range []string{filepath.Join(link, "theirs.pdf"), link} {
		if err := o.OpenFile(bad); err == nil {
			t.Errorf("OpenFile(%q) allowed", bad)
		}
		if err := o.OpenFolder(bad); err == nil {
			t.Errorf("OpenFolder(%q) allowed", bad)
		}
	}
	if err := o.OpenFolder(save); err != nil {
		t.Fatalf("the save folder itself: %v", err)
	}
	if len(rec.launched) != 3 || rec.launched[0] != final(t, notes) || rec.launched[1] != final(t, filepath.Dir(notes)) || rec.launched[2] != final(t, save) {
		t.Fatalf("launched %q", rec.launched)
	}
	broken := opener.New(func(context.Context) ([]string, error) { return nil, errors.New("no roots") }, rec)
	if err := broken.OpenFile(notes); err == nil {
		t.Fatal("opened with no roots")
	}
}
