// Package savefolder is the folder the user's documents are saved to (R54):
// Documents\LeGaJ unless they choose another, with Cover Letters, Resumes
// and Old Docs inside. Nothing is created, copied or moved before the user
// has chosen it (D62): a V2 upgrade asks first.
package savefolder

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/apphome"
	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/store"
)

// The folders LeGaJ makes in the save folder.
const (
	CoverLetters = "Cover Letters"
	Resumes      = "Resumes"
	OldDocs      = "Old Docs"
)

// Subfolders are made in this order.
var Subfolders = []string{CoverLetters, Resumes, OldDocs}

// folderName is the default save folder's name inside Documents.
const folderName = "LeGaJ"

// settingsKey is the chosen folder's row in the settings table.
const settingsKey = "save_folder"

// Folder is the save folder.
type Folder struct {
	Path string `json:"path"`
	// Chosen is false until the user picks a folder: until then Path is
	// the default, and nothing has been created there.
	Chosen bool `json:"chosen"`
	// Synced names the cloud service the folder syncs to ("OneDrive",
	// "Google Drive"), or is empty.
	Synced string `json:"synced"`
}

// Check is a folder the user is about to choose.
type Check struct {
	Path string `json:"path"`
	// OK means LeGaJ can save there; Reason says why not.
	OK     bool   `json:"ok"`
	Reason string `json:"reason"`
	// Synced names the cloud service the folder syncs to, so the user is
	// told before they confirm (R54).
	Synced string `json:"synced"`
	// Exists is false when choosing it will create it.
	Exists bool `json:"exists"`
}

// CurrentResume returns the stored file of the current resume and the
// name to save it under, or empty strings when there's no resume.
type CurrentResume func(ctx context.Context) (id int64, path, name string, err error)

// Config wires the service.
type Config struct {
	DB  *store.DB
	Bus *events.Bus
	// DataDir is LeGaJ's data folder; the save folder can't overlap it.
	DataDir string
	// Resume is the current resume, copied into Resumes on a choice.
	Resume CurrentResume
}

// Service manages the save folder.
type Service struct{ cfg Config }

// New returns the service.
func New(cfg Config) *Service { return &Service{cfg: cfg} }

// Default returns Documents\LeGaJ. It does no I/O.
func Default() (string, error) {
	docs, err := apphome.DocumentsDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(docs, folderName), nil
}

type stored struct {
	Path string `json:"path"`
}

// Current returns the chosen folder, or the default when none is chosen.
func (s *Service) Current(ctx context.Context) (Folder, error) {
	path, chosen, err := s.chosen(ctx, s.cfg.DB.Reader())
	if err != nil {
		return Folder{}, err
	}
	if !chosen {
		if path, err = Default(); err != nil {
			return Folder{}, apperr.Wrap(err, apperr.CodeInternal, "LeGaJ couldn't find your Documents folder.")
		}
	}
	return Folder{Path: path, Chosen: chosen, Synced: SyncedBy(path)}, nil
}

type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func (s *Service) chosen(ctx context.Context, q querier) (string, bool, error) {
	var raw string
	err := q.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, settingsKey).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't read the save folder setting.")
	}
	var v stored
	if json.Unmarshal([]byte(raw), &v) != nil || !filepath.IsAbs(v.Path) {
		return "", false, nil // unreadable: ask again rather than guess
	}
	return v.Path, true, nil
}

// Check tells whether LeGaJ can save to path, without creating anything:
// a folder that doesn't exist yet is checked through its nearest existing
// parent.
func (s *Service) Check(path string) Check {
	c := Check{Path: path}
	clean, err := s.validPath(path)
	if err != nil {
		c.Reason = apperr.UserMessage(err)
		return c
	}
	c.Path, c.Synced = clean, SyncedBy(clean)
	probeIn := clean
	for {
		fi, err := os.Stat(probeIn)
		if err == nil {
			if !fi.IsDir() {
				c.Reason = "That's a file, not a folder. Choose a folder."
				return c
			}
			break
		}
		parent := filepath.Dir(probeIn)
		if parent == probeIn {
			c.Reason = "That drive isn't available. Choose a folder on a drive this PC can reach."
			return c
		}
		probeIn = parent
	}
	c.Exists = probeIn == clean
	if err := probe(probeIn); err != nil {
		c.Reason = apperr.UserMessage(err)
		return c
	}
	c.OK = true
	return c
}

// validPath cleans a candidate and refuses one that isn't a full path or
// that overlaps LeGaJ's data folder (uninstalling can delete that one).
func (s *Service) validPath(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" || !filepath.IsAbs(path) || strings.HasPrefix(path, `\\?\`) {
		return "", apperr.New(apperr.CodeInvalid, "Choose a folder by its full path, such as C:\\Users\\you\\Documents\\LeGaJ.")
	}
	clean := filepath.Clean(path)
	if apphome.Within(clean, s.cfg.DataDir) || apphome.Within(s.cfg.DataDir, clean) {
		return "", apperr.New(apperr.CodeInvalid, "That folder holds LeGaJ's own data. Choose a folder of yours, such as Documents\\LeGaJ.")
	}
	return clean, nil
}

// probe creates and deletes a file in dir: the only sure test that
// LeGaJ can write there (R54).
func probe(dir string) error {
	f, err := os.CreateTemp(dir, ".legaj-write-test-*")
	if err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return apperr.Wrap(err, apperr.CodeInvalid, "Windows doesn't let LeGaJ save files in that folder. Choose another one.")
		}
		return apperr.Wrap(err, apperr.CodeInvalid, "LeGaJ couldn't save a test file in that folder. Choose another one.")
	}
	name := f.Name()
	closeErr := f.Close()
	if err := errors.Join(closeErr, os.Remove(name)); err != nil {
		return apperr.Wrap(err, apperr.CodeInvalid, "LeGaJ could save a file in that folder but not delete it. Choose another one.")
	}
	return nil
}

// SyncedBy names the cloud service a folder syncs to: one under OneDrive's
// folders (the OneDrive environment variables, or a folder named OneDrive
// or "OneDrive - <organisation>"), or under Google Drive's ("My Drive",
// "Shared drives" or "Google Drive"). It does no I/O.
func SyncedBy(path string) string {
	for _, env := range []string{"OneDrive", "OneDriveConsumer", "OneDriveCommercial"} {
		if root := strings.TrimSpace(os.Getenv(env)); root != "" && filepath.IsAbs(root) && apphome.Within(path, root) {
			return "OneDrive"
		}
	}
	for _, part := range strings.FieldsFunc(filepath.Clean(path), func(r rune) bool { return r == '\\' || r == '/' }) {
		lower := strings.ToLower(part)
		switch {
		case lower == "onedrive" || strings.HasPrefix(lower, "onedrive - "):
			return "OneDrive"
		case lower == "my drive" || lower == "shared drives" || lower == "google drive":
			return "Google Drive"
		}
	}
	return ""
}

// tracked is one file LeGaJ keeps in the save folder.
type tracked struct {
	table string // the table and row recording it
	id    int64
	rel   string // its path inside the save folder
}

// trackedFiles lists every file LeGaJ keeps in the save folder.
func trackedFiles(ctx context.Context, tx *sql.Tx) ([]tracked, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, saved_path FROM resume_files WHERE saved_path IS NOT NULL ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []tracked
	for rows.Next() {
		t := tracked{table: "resume_files"}
		if err := rows.Scan(&t.id, &t.rel); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// Choose makes path the save folder: it checks it, creates it and its
// subfolders, moves LeGaJ's files from the previous folder (the user's own
// files stay), and copies the current resume into Resumes. Nothing is ever
// written over an existing file. If a file can't be moved, everything moved
// so far goes back and the folder stays as it was.
func (s *Service) Choose(ctx context.Context, path string) (Folder, error) {
	c := s.Check(path)
	if !c.OK {
		return Folder{}, apperr.New(apperr.CodeInvalid, c.Reason)
	}
	for _, sub := range Subfolders {
		if err := os.MkdirAll(filepath.Join(c.Path, sub), 0o700); err != nil {
			return Folder{}, apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't create its folders there.")
		}
	}
	// The files are moved and copied inside the transaction, so that a
	// failure before the commit puts them all back: the records and the
	// files never disagree.
	var done undo
	err := events.Mutate(ctx, s.cfg.DB, s.cfg.Bus, events.Change(events.EntitySettings), func(tx *sql.Tx) error {
		old, wasChosen, err := s.chosen(ctx, tx)
		if err != nil {
			return err
		}
		if wasChosen && !sameFolder(old, c.Path) {
			if err := s.move(ctx, tx, old, c.Path, &done); err != nil {
				return err
			}
		}
		if err := s.copyResume(ctx, tx, c.Path, &done); err != nil {
			return err
		}
		value, err := json.Marshal(stored{Path: c.Path})
		if err != nil {
			return apperr.Wrap(err, apperr.CodeInternal, apperr.GenericMessage)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO settings(key, value) VALUES (?, ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value`, settingsKey, string(value)); err != nil {
			return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't save the folder setting.")
		}
		return nil
	})
	if err != nil {
		done.revert()
		return Folder{}, err
	}
	return Folder{Path: c.Path, Chosen: true, Synced: c.Synced}, nil
}

// sameFolder reports whether a and b are one folder, however written.
func sameFolder(a, b string) bool { return apphome.Within(a, b) && apphome.Within(b, a) }

// undo is what puts back the files a change moved or copied, newest first.
type undo []func()

func (u *undo) add(f func()) { *u = append(*u, f) }

func (u undo) revert() {
	for i := len(u) - 1; i >= 0; i-- {
		u[i]()
	}
}

// move takes every tracked file from the old folder to the new one, under
// the same relative path or, if that's taken, a counted name, and records
// where it went. A file already missing is left to the "File not found"
// flow, and a record pointing outside the folder is never followed. Each
// move is added to done, so a failure can put the files back.
func (s *Service) move(ctx context.Context, tx *sql.Tx, from, to string, done *undo) error {
	files, err := trackedFiles(ctx, tx)
	if err != nil {
		return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't list its files.")
	}
	for _, f := range files {
		if !filepath.IsLocal(f.rel) {
			continue
		}
		src := filepath.Join(from, f.rel)
		if _, err := os.Lstat(src); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(filepath.Join(to, f.rel)), 0o700); err != nil {
			return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't create its folders there.")
		}
		rel, err := freeName(to, f.rel, func(dst string) error { return moveNoReplace(src, dst) })
		if err != nil {
			return apperr.Wrap(err, apperr.CodeStorage, fmt.Sprintf("LeGaJ couldn't move %s. If it's open in another program, close it and try again. Nothing was moved.", filepath.Base(f.rel)))
		}
		dst := filepath.Join(to, rel)
		done.add(func() { _ = moveNoReplace(dst, src) })
		if rel != f.rel {
			if _, err := tx.ExecContext(ctx, `UPDATE `+f.table+` SET saved_path = ? WHERE id = ?`, rel, f.id); err != nil {
				return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't record where its files went. Nothing was moved.")
			}
		}
	}
	return nil
}

// copyResume puts the current resume into Resumes unless it already has a
// copy in the save folder.
func (s *Service) copyResume(ctx context.Context, tx *sql.Tx, folder string, done *undo) error {
	if s.cfg.Resume == nil {
		return nil
	}
	id, src, name, err := s.cfg.Resume(ctx)
	if err != nil || src == "" {
		return err
	}
	var have sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT saved_path FROM resume_files WHERE id = ?`, id).Scan(&have); err != nil {
		return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't read your resume's record.")
	}
	if have.Valid {
		return nil
	}
	rel, err := freeName(folder, filepath.Join(Resumes, SafeName(name)), func(dst string) error { return copyNew(src, dst) })
	if err != nil {
		return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't copy your resume into the Resumes folder.")
	}
	dst := filepath.Join(folder, rel)
	done.add(func() { _ = os.Remove(dst) })
	if _, err := tx.ExecContext(ctx, `UPDATE resume_files SET saved_path = ? WHERE id = ?`, rel, id); err != nil {
		return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't record your resume's copy.")
	}
	return nil
}

// maxCounter bounds the counted names tried for a taken name.
const maxCounter = 999

// freeName runs create on folder\rel, then on "name (2).ext", "name
// (3).ext" and so on while the name is taken (R55: no write ever replaces
// a file), and returns the relative path that worked.
func freeName(folder, rel string, create func(dst string) error) (string, error) {
	ext := filepath.Ext(rel)
	stem := strings.TrimSuffix(rel, ext)
	for n := 1; n <= maxCounter; n++ {
		try := rel
		if n > 1 {
			try = fmt.Sprintf("%s (%d)%s", stem, n, ext)
		}
		err := create(filepath.Join(folder, try))
		if err == nil {
			return try, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
	}
	return "", fmt.Errorf("no free name for %s", rel)
}

// copyNew copies src to dst, which must not exist yet (exclusive create),
// and flushes it to disk. A failed copy leaves nothing behind.
func copyNew(src, dst string) (err error) {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			_ = os.Remove(dst)
		}
	}()
	if _, err = io.Copy(out, in); err != nil {
		return err
	}
	return out.Sync()
}
