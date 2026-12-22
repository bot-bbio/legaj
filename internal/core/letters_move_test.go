package core_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/bot-bbio/legaj/internal/core"
	"github.com/bot-bbio/legaj/internal/pdf"
	"github.com/bot-bbio/legaj/internal/pipeline"
	"github.com/bot-bbio/legaj/internal/testenv"
)

// TestR56_ALetterLeftBehindMovesAtTheNextStart: a letter that couldn't
// move when the folder was chosen (open in another program) stays in the
// data folder, reported, and moves the next time LeGaJ starts.
func TestR56_ALetterLeftBehindMovesAtTheNextStart(t *testing.T) {
	dir := testenv.Isolate(t)
	now := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	c, _, err := core.Boot(ctx, opts(dir, now))
	if err != nil {
		t.Fatal(err)
	}
	svc, err := c.Ready()
	if err != nil {
		t.Fatal(err)
	}
	res, err := svc.Pipeline.PasteJob(ctx, pipeline.PasteInput{Company: "Acme", Role: "Dev"})
	if err != nil {
		t.Fatal(err)
	}
	l := pdf.Letter{Name: "Ada", Salutation: "Dear Hiring Team,", Paragraphs: []string{"Hello."}, Closing: "Sincerely,", Signature: "Ada"}
	v, err := svc.Documents.WriteLetter(ctx, res.ID, l)
	if err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(dir, filepath.FromSlash(v.Path))
	p, err := windows.UTF16PtrFromString(old)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	save := filepath.Join(t.TempDir(), "Jobs")
	_, chooseErr := svc.SaveFolder.Choose(ctx, save)
	_ = windows.CloseHandle(h)
	if chooseErr != nil {
		t.Fatal(chooseErr)
	}
	if m := svc.Documents.LastMove(); m.Moved != 0 || len(m.Failed) != 1 {
		t.Fatalf("with the letter open: %+v", m)
	}
	if _, err := os.Stat(old); err != nil {
		t.Fatalf("the open letter left the data folder: %v", err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}

	c, _, err = core.Boot(ctx, opts(dir, now.Add(time.Hour)))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := os.Stat(filepath.Join(save, "Cover Letters", "Acme - Dev.pdf")); err != nil {
		t.Fatalf("the letter didn't move at the next start: %v", err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("the data folder's copy is still there: %v", err)
	}
}
