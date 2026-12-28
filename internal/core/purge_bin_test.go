package core_test

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/core"
	"github.com/bot-bbio/legaj/internal/files"
	"github.com/bot-bbio/legaj/internal/pdf"
	"github.com/bot-bbio/legaj/internal/pipeline"
	"github.com/bot-bbio/legaj/internal/store"
	"github.com/bot-bbio/legaj/internal/testenv"
)

// TestR81_TheStartupPurgeBinsSaveFolderLetters: an application deleted in
// an earlier session is purged at the next start, and its letter in the
// save folder goes to the Recycle Bin, though the purge runs before the
// services are published. The test removes its own Recycle Bin entry.
func TestR81_TheStartupPurgeBinsSaveFolderLetters(t *testing.T) {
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
	save := filepath.Join(t.TempDir(), "Jobs")
	if _, err := svc.SaveFolder.Choose(ctx, save); err != nil {
		t.Fatal(err)
	}
	final, err := files.Resolve(save)
	if err != nil {
		t.Fatal(err)
	}
	if !files.HasRecycleBin(final) {
		_ = c.Close()
		t.Skip("the temp folder's drive has no Recycle Bin")
	}
	var nonce [8]byte
	_, _ = rand.Read(nonce[:])
	company := "LeGaJ recycle test " + hex.EncodeToString(nonce[:])
	res, err := svc.Pipeline.PasteJob(ctx, pipeline.PasteInput{Company: company, Role: "Dev"})
	if err != nil {
		t.Fatal(err)
	}
	l := pdf.Letter{Name: "Ada", Salutation: "Dear Hiring Team,", Paragraphs: []string{"Hello."}, Closing: "Sincerely,", Signature: "Ada"}
	if _, err := svc.Documents.WriteLetter(ctx, res.ID, l); err != nil {
		t.Fatal(err)
	}
	letter := filepath.Join(final, "Cover Letters", company+" - Dev.pdf")
	if _, err := os.Stat(letter); err != nil {
		t.Fatal(err)
	}
	// Deleted in this session, past its undo window by the next start.
	if err := c.DB().Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE applications SET deleted_at = ? WHERE id = ?`, store.FormatTime(now), res.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}

	c, _, err = core.Boot(ctx, opts(dir, now.Add(time.Hour)))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := os.Stat(letter); !os.IsNotExist(err) {
		t.Fatalf("the purged application's letter is still in its folder: %v", err)
	}
	if iFile, _ := testenv.Recycled(t, letter); iFile == "" {
		t.Fatal("the letter isn't in the Recycle Bin")
	}
}
