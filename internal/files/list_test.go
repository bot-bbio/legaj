package files_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/files"
)

func names(es []files.Entry) []string {
	var out []string
	for _, e := range es {
		out = append(out, e.Rel)
	}
	return out
}

func setHidden(t *testing.T, path string) {
	t.Helper()
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.SetFileAttributes(p, syscall.FILE_ATTRIBUTE_HIDDEN|syscall.FILE_ATTRIBUTE_SYSTEM); err != nil {
		t.Fatal(err)
	}
}

// TestR58_ListShowsTheUsersFilesOnly: every file in the folder and its
// subfolders, newest first, with size and time; never through a link or
// junction, and never hidden or system files or LeGaJ's work files.
func TestR58_ListShowsTheUsersFilesOnly(t *testing.T) {
	dir, elsewhere := t.TempDir(), t.TempDir()
	base := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	for i, rel := range []string{`Cover Letters\Acme - Dev.pdf`, `Resumes\CV.pdf`, `notes.txt`, `Old Docs\2025\old.pdf`} {
		path := filepath.Join(dir, rel)
		write(t, path, strings.Repeat("x", i+1))
		at := base.Add(time.Duration(i) * time.Hour)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(elsewhere, "theirs.pdf"), "elsewhere")
	junction(t, filepath.Join(dir, "Shortcut"), elsewhere)
	write(t, filepath.Join(dir, "desktop.ini"), "[.ShellClassInfo]")
	setHidden(t, filepath.Join(dir, "desktop.ini"))
	write(t, filepath.Join(dir, "Cover Letters", ".legaj-123.tmp"), "half a letter")
	write(t, filepath.Join(dir, ".legaj-write-test-9"), "")

	got, truncated, err := files.List(dir)
	if err != nil || truncated {
		t.Fatalf("list: %v, truncated %v", err, truncated)
	}
	want := []string{`Old Docs\2025\old.pdf`, `notes.txt`, `Resumes\CV.pdf`, `Cover Letters\Acme - Dev.pdf`}
	if !slices.Equal(names(got), want) {
		t.Fatalf("listed %q, want %q", names(got), want)
	}
	if e := got[3]; e.Path != filepath.Join(dir, e.Rel) || e.Size != 1 || !e.Modified.Equal(base) {
		t.Fatalf("entry = %+v", e)
	}
	if _, _, err := files.List(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("a missing folder listed")
	}

	// A save folder reached through a junction lists its real folder,
	// under the path it was chosen by.
	link := filepath.Join(t.TempDir(), "Documents")
	junction(t, link, dir)
	got, _, err = files.List(link)
	if err != nil || !slices.Equal(names(got), want) || got[0].Path != filepath.Join(link, want[0]) {
		t.Fatalf("through a junction: %q, %v", names(got), err)
	}
}

// TestR58_AThousandFilesListQuickly: 1,000 files list in under 200 ms.
func TestR58_AThousandFilesListQuickly(t *testing.T) {
	dir := t.TempDir()
	for i := range 1000 {
		write(t, filepath.Join(dir, []string{"Cover Letters", "Resumes", "Old Docs", "Misc"}[i%4], fmt.Sprintf("file %04d.pdf", i)), "%PDF")
	}
	best := time.Hour
	for range 3 { // the best of three: a busy PC slows one run, not the code
		start := time.Now()
		got, _, err := files.List(dir)
		if err != nil || len(got) != 1000 {
			t.Fatalf("listed %d, %v", len(got), err)
		}
		best = min(best, time.Since(start))
	}
	if best > 200*time.Millisecond {
		t.Fatalf("1,000 files took %v, want < 200 ms", best)
	}
}

// TestR58_PreviewServesOnlyGrantedFilesInTheSaveFolder: a preview link is
// granted only for a PDF, text or Markdown file inside the chosen save
// folder; it's served with its type, nosniff and no-store, checked again on
// every request, and it expires. Anything else is 404, and only GET and
// HEAD are answered.
func TestR58_PreviewServesOnlyGrantedFilesInTheSaveFolder(t *testing.T) {
	save, elsewhere, data := t.TempDir(), t.TempDir(), t.TempDir()
	chosen := true
	now := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	p := files.NewPreviews(func(context.Context) (string, bool, error) { return save, chosen, nil }, func() time.Time { return now })
	letter := filepath.Join(save, "Cover Letters", "Acme - Dev.pdf")
	notes := filepath.Join(save, "notes.md")
	write(t, letter, "%PDF-1.7 the letter")
	write(t, notes, "# <script>alert(1)</script>")
	write(t, filepath.Join(save, "tool.exe"), "MZ")
	write(t, filepath.Join(data, "x.pdf"), "%PDF data")
	write(t, filepath.Join(elsewhere, "theirs.pdf"), "%PDF theirs")
	junction(t, filepath.Join(save, "Link"), elsewhere)
	if err := os.MkdirAll(filepath.Join(save, "folder.pdf"), 0o700); err != nil {
		t.Fatal(err)
	}

	for _, bad := range []string{
		filepath.Join(save, "folder.pdf"),
		filepath.Join(data, "x.pdf"), filepath.Join(save, "Link", "theirs.pdf"), filepath.Join(save, "Cover Letters"),
		filepath.Join(save, "tool.exe"), filepath.Join(save, "missing.pdf"), filepath.Join(save, `..\`+filepath.Base(elsewhere), "theirs.pdf"), "notes.md",
	} {
		if url, err := p.Grant(ctx, bad); err == nil {
			t.Errorf("Grant(%q) = %q", bad, url)
		}
	}
	serve := func(method, url string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		p.ServeHTTP(w, httptest.NewRequest(method, url, nil))
		return w
	}
	url, err := p.Grant(ctx, letter)
	if err != nil || !strings.HasPrefix(url, files.PreviewPrefix) {
		t.Fatalf("grant = %q, %v", url, err)
	}
	w := serve(http.MethodGet, url)
	h := w.Result().Header
	if w.Code != http.StatusOK || w.Body.String() != "%PDF-1.7 the letter" || h.Get("Content-Type") != "application/pdf" ||
		h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Cache-Control") != "no-store" {
		t.Fatalf("served %d %q %v", w.Code, w.Body.String(), h)
	}
	if w := serve(http.MethodHead, url); w.Code != http.StatusOK {
		t.Fatalf("HEAD = %d", w.Code)
	}
	if w := serve(http.MethodPost, url); w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST = %d", w.Code)
	}
	md, err := p.Grant(ctx, notes)
	if err != nil {
		t.Fatal(err)
	}
	w = serve(http.MethodGet, md)
	if h := w.Result().Header; w.Code != http.StatusOK || h.Get("Content-Type") != "text/plain; charset=utf-8" || !strings.Contains(h.Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("Markdown served %d %v", w.Code, h)
	}
	for _, bad := range []string{files.PreviewPrefix + "0123456789abcdef0123456789abcdef", files.PreviewPrefix, "/other/" + strings.TrimPrefix(url, files.PreviewPrefix)} {
		if w := serve(http.MethodGet, bad); w.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", bad, w.Code)
		}
	}

	// Checked again on every request: a file gone, a folder no longer
	// chosen, a link past its time.
	if err := os.Remove(notes); err != nil {
		t.Fatal(err)
	}
	if w := serve(http.MethodGet, md); w.Code != http.StatusNotFound {
		t.Fatalf("a deleted file served: %d", w.Code)
	}
	chosen = false
	if w := serve(http.MethodGet, url); w.Code != http.StatusNotFound {
		t.Fatalf("served with no save folder: %d", w.Code)
	}
	if _, err := p.Grant(ctx, letter); apperr.CodeOf(err) != apperr.CodeInvalid {
		t.Fatalf("granted with no save folder: %v", err)
	}
	chosen = true
	now = now.Add(11 * time.Minute)
	if w := serve(http.MethodGet, url); w.Code != http.StatusNotFound {
		t.Fatalf("an expired link served: %d", w.Code)
	}

	// A link stays with its file: once its path leads somewhere else, even
	// inside the save folder, it's 404.
	fresh, err := p.Grant(ctx, letter)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(save, "Cover Letters"), filepath.Join(save, "Real")); err != nil {
		t.Fatal(err)
	}
	junction(t, filepath.Join(save, "Cover Letters"), filepath.Join(save, "Real"))
	if w := serve(http.MethodGet, fresh); w.Code != http.StatusNotFound {
		t.Fatalf("a link whose path now leads elsewhere served: %d", w.Code)
	}
}

// TestR58_PreviewLinksStayFew: granting many previews keeps at most 64
// live links, dropping the oldest first.
func TestR58_PreviewLinksStayFew(t *testing.T) {
	save := t.TempDir()
	now := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	p := files.NewPreviews(func(context.Context) (string, bool, error) { return save, true, nil }, func() time.Time { return now })
	letter := filepath.Join(save, "a.pdf")
	write(t, letter, "%PDF")
	var urls []string
	for range 65 {
		u, err := p.Grant(ctx, letter)
		if err != nil {
			t.Fatal(err)
		}
		urls = append(urls, u)
		now = now.Add(time.Second)
	}
	w := httptest.NewRecorder()
	p.ServeHTTP(w, httptest.NewRequest(http.MethodGet, urls[0], nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("the oldest of 65 links still served: %d", w.Code)
	}
	w = httptest.NewRecorder()
	p.ServeHTTP(w, httptest.NewRequest(http.MethodGet, urls[64], nil))
	if w.Code != http.StatusOK {
		t.Fatalf("the newest link: %d", w.Code)
	}
}

// TestR58_AListStopsAtItsCap: a folder with more files than the cap lists
// the cap's worth and says it stopped; one at the cap lists them all.
func TestR58_AListStopsAtItsCap(t *testing.T) {
	dir := t.TempDir()
	for i := range 4 {
		write(t, filepath.Join(dir, fmt.Sprintf("f%d.txt", i)), "x")
	}
	restore := files.SetMaxEntries(3)
	defer func() { restore() }() // the latest one: the cap changes twice
	got, truncated, err := files.List(dir)
	if err != nil || !truncated || len(got) != 3 {
		t.Fatalf("over the cap: %d listed, truncated %v, %v", len(got), truncated, err)
	}
	restore()
	restore = files.SetMaxEntries(4)
	if got, truncated, err := files.List(dir); err != nil || truncated || len(got) != 4 {
		t.Fatalf("at the cap: %d listed, truncated %v, %v", len(got), truncated, err)
	}
}
