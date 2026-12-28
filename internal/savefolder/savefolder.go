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
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/apphome"
	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/files"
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
	// Now dates the copies filed in Old Docs; time.Now when nil.
	Now func() time.Time
}

// Service manages the save folder.
type Service struct {
	cfg         Config
	afterChoose func(ctx context.Context)
}

// AfterChoose sets what runs once a folder is chosen: the data folder's
// letters move into it (R56). Call it while wiring the app.
func (s *Service) AfterChoose(f func(ctx context.Context)) { s.afterChoose = f }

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
	return Folder{Path: path, Chosen: chosen, Synced: files.SyncedBy(path)}, nil
}

// Querier reads a row: the database's reader, or a transaction.
type Querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// ChosenIn returns the folder the user chose, read through q. Read in a
// write transaction, it's the folder as it is while the writer is held,
// after any change of folder has committed (G3-S3-2).
func (s *Service) ChosenIn(ctx context.Context, q Querier) (path string, chosen bool, err error) {
	return s.chosen(ctx, q)
}

func (s *Service) chosen(ctx context.Context, q Querier) (string, bool, error) {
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

// Resolve turns a folder the user picked into the save folder it stands for
// (R101, D104): picked\LeGaJ, except picked itself when it's named LeGaJ
// (any case), the LeGaJ folder it holds when it holds one, and picked itself
// when it already holds Cover Letters, Resumes and Old Docs. current is true
// when picked is the save folder or lies inside it (Windows' folder dialog
// reopens the last folder used), or the result is the save folder: then
// path is the save folder, unchanged. Nothing is created, and a path Check
// would refuse comes back as it is, for Check to say why.
func (s *Service) Resolve(ctx context.Context, picked string) (path string, current bool, err error) {
	clean := strings.TrimSpace(picked)
	if !filepath.IsAbs(clean) || strings.HasPrefix(clean, `\\?\`) {
		return picked, false, nil
	}
	clean = filepath.Clean(clean)
	cur, chosen, err := s.chosen(ctx, s.cfg.DB.Reader())
	if err != nil {
		return "", false, err
	}
	if chosen && inside(cur, clean) {
		return cur, true, nil
	}
	path = saveFolderFor(clean)
	if chosen && files.Same(path, cur) {
		return cur, true, nil
	}
	return path, false, nil
}

// inside reports whether path is base or a folder inside it, once both are
// resolved through links and junctions.
func inside(base, path string) bool {
	rb, errB := files.Resolve(base)
	rp, errP := files.Resolve(path)
	return errB == nil && errP == nil && files.Contains(rb, rp)
}

// saveFolderFor applies D104's rules to a picked folder. A folder it can't
// list gets a LeGaJ folder, and Check says whether that can be made.
func saveFolderFor(picked string) string {
	if strings.EqualFold(filepath.Base(picked), folderName) {
		return picked
	}
	entries, _ := os.ReadDir(picked)
	subs := 0
	for _, e := range entries {
		name := e.Name()
		isSub := false
		for _, sub := range Subfolders {
			isSub = isSub || strings.EqualFold(name, sub)
		}
		if !isSub && !strings.EqualFold(name, folderName) {
			continue
		}
		// Stat follows a junction, which Windows opens as a folder.
		if fi, err := os.Stat(filepath.Join(picked, name)); err != nil || !fi.IsDir() {
			continue
		}
		if strings.EqualFold(name, folderName) {
			return filepath.Join(picked, name)
		}
		subs++
	}
	if subs == len(Subfolders) {
		return picked
	}
	return filepath.Join(picked, folderName)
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
	c.Path, c.Synced = clean, files.SyncedBy(clean)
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
	check := probe
	if !c.Exists {
		check = probeNew
	}
	if err := check(probeIn); err != nil {
		c.Reason = apperr.UserMessage(err)
		return c
	}
	c.OK = true
	return c
}

// validPath cleans a candidate and refuses one that isn't a full path or
// that overlaps LeGaJ's data folder (uninstalling can delete that one),
// even through a junction.
func (s *Service) validPath(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" || !filepath.IsAbs(path) || strings.HasPrefix(path, `\\?\`) {
		return "", apperr.New(apperr.CodeInvalid, "Choose a folder by its full path, such as C:\\Users\\you\\Documents\\LeGaJ.")
	}
	clean := filepath.Clean(path)
	if files.Overlap(clean, s.cfg.DataDir) {
		return "", apperr.New(apperr.CodeInvalid, "That folder holds LeGaJ's own data. Choose a folder of yours, such as Documents\\LeGaJ.")
	}
	return clean, nil
}

// probe creates and deletes a file in dir: the only sure test that
// LeGaJ can write there (R54).
// probeNew checks that a folder can be made in dir and a file saved in
// it, as Choose does for a folder that doesn't exist yet: a drive root
// such as C:\ lets users make folders but not files (G3-CR3).
func probeNew(dir string) error {
	sub, err := os.MkdirTemp(dir, ".legaj-write-test-*")
	if err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return apperr.Wrap(err, apperr.CodeInvalid, "Windows doesn't let LeGaJ make that folder. Choose another one.")
		}
		return apperr.Wrap(err, apperr.CodeInvalid, "LeGaJ couldn't make that folder. Choose another one.")
	}
	err = probe(sub)
	if rmErr := os.Remove(sub); rmErr != nil && err == nil {
		err = apperr.Wrap(rmErr, apperr.CodeInvalid, "LeGaJ could make a folder there but not delete it. Choose another one.")
	}
	return err
}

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

// tracked is one file LeGaJ keeps in the save folder.
type tracked struct {
	table string // the table and row recording it
	id    int64
	rel   string // its path inside the save folder
}

// pathColumn is each tracking table's column holding the file's path.
var pathColumn = map[string]string{"resume_files": "saved_path", "documents": "file_path"}

// trackedFiles lists every file LeGaJ keeps in the save folder: resume
// copies and letters, the ones the user located included.
func trackedFiles(ctx context.Context, tx *sql.Tx) ([]tracked, error) {
	rows, err := tx.QueryContext(ctx, `SELECT 'resume_files', id, saved_path FROM resume_files WHERE saved_path IS NOT NULL
		UNION ALL SELECT 'documents', id, file_path FROM documents WHERE file_root = 'save' AND file_path IS NOT NULL
		ORDER BY 1, 2`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []tracked
	for rows.Next() {
		var t tracked
		if err := rows.Scan(&t.table, &t.id, &t.rel); err != nil {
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
		if wasChosen && !files.Same(old, c.Path) {
			if err := s.move(ctx, tx, old, c.Path, &done); err != nil {
				return err
			}
		}
		if err := s.copyResume(ctx, tx, c.Path, false, &done); err != nil {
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
	if s.afterChoose != nil {
		s.afterChoose(ctx)
	}
	return Folder{Path: c.Path, Chosen: true, Synced: c.Synced}, nil
}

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
	list, err := trackedFiles(ctx, tx)
	if err != nil {
		return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't list its files.")
	}
	for _, f := range list {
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
		// MoveAll: across drives, a file that couldn't leave the old folder
		// fails the move rather than staying behind as a copy (G3-S3-3).
		rel, err := files.FreeName(to, f.rel, func(dst string) error { return files.MoveAll(src, dst) })
		if err != nil {
			return apperr.Wrap(err, apperr.CodeStorage, fmt.Sprintf("LeGaJ couldn't move %s. If it's open in another program, close it and try again. Nothing was moved.", filepath.Base(f.rel)))
		}
		dst := filepath.Join(to, rel)
		done.add(func() { _ = files.MoveNoReplace(dst, src) })
		if rel != f.rel {
			if _, err := tx.ExecContext(ctx, `UPDATE `+f.table+` SET `+pathColumn[f.table]+` = ? WHERE id = ?`, rel, f.id); err != nil {
				return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't record where its files went. Nothing was moved.")
			}
		}
	}
	return nil
}

// copyResume puts the current resume into Resumes unless it already has a
// copy in the save folder. With restore, a copy the user deleted counts as
// none: the resume was just made current again (uploaded or exported again),
// so the copy comes back. A folder move leaves a deleted copy alone.
func (s *Service) copyResume(ctx context.Context, tx *sql.Tx, folder string, restore bool, done *undo) error {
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
	if have.Valid && inResumes(have.String) && !(restore && missing(filepath.Join(folder, have.String))) {
		return nil
	}
	// Resumes may be gone with the copy. Only it is made again: a missing
	// save folder fails the copy, as it should.
	if err := os.Mkdir(filepath.Join(folder, Resumes), 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't copy your resume into the Resumes folder.")
	}
	rel, err := files.FreeName(folder, filepath.Join(Resumes, files.SafeName(name)), func(dst string) error { return files.CopyNew(src, dst) })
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

// missing reports whether nothing is at path. Any other error counts as
// there: copyResume then leaves the record as it is.
func missing(path string) bool {
	_, err := os.Lstat(path)
	return errors.Is(err, fs.ErrNotExist)
}

// inResumes reports whether a tracked path is in the Resumes folder.
func inResumes(rel string) bool {
	dir, _, ok := strings.Cut(filepath.Clean(rel), string(filepath.Separator))
	return ok && strings.EqualFold(dir, Resumes)
}

// NewResume files the previous resumes' copies in Old Docs, as "<name>
// (<yyyy-mm-dd>)<ext>" with a counter for a second move on the same day,
// and copies the current one into Resumes (R55). It does nothing until a
// save folder is chosen. A pinned application (R10) points at the resume's
// record, which stays, so the pin follows the file.
func (s *Service) NewResume(ctx context.Context) error {
	folder, chosen, err := s.chosen(ctx, s.cfg.DB.Reader())
	if err != nil || !chosen {
		return err
	}
	now := time.Now
	if s.cfg.Now != nil {
		now = s.cfg.Now
	}
	day := now().Format("2006-01-02")
	var done undo
	err = events.Mutate(ctx, s.cfg.DB, s.cfg.Bus, events.Change(events.EntityResume), func(tx *sql.Tx) error {
		if s.cfg.Resume == nil {
			return nil
		}
		cur, _, _, err := s.cfg.Resume(ctx)
		if err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `SELECT id, saved_path FROM resume_files WHERE saved_path IS NOT NULL AND id != ? ORDER BY id`, cur)
		if err != nil {
			return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't list your resumes.")
		}
		var old []tracked
		for rows.Next() {
			t := tracked{table: "resume_files"}
			if err := rows.Scan(&t.id, &t.rel); err != nil {
				_ = rows.Close()
				return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't list your resumes.")
			}
			if filepath.IsLocal(t.rel) && inResumes(t.rel) {
				old = append(old, t)
			}
		}
		if err := rows.Close(); err != nil {
			return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't list your resumes.")
		}
		for _, t := range old {
			src := filepath.Join(folder, t.rel)
			if _, err := os.Lstat(src); errors.Is(err, fs.ErrNotExist) {
				continue // the user moved it: theirs now
			}
			base := filepath.Base(t.rel)
			ext := filepath.Ext(base)
			name := files.SafeName(strings.TrimSuffix(base, ext) + " (" + day + ")" + ext)
			if err := os.MkdirAll(filepath.Join(folder, OldDocs), 0o700); err != nil {
				return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't create its folders there.")
			}
			rel, err := files.FreeName(folder, filepath.Join(OldDocs, name), func(dst string) error { return files.MoveNoReplace(src, dst) })
			if err != nil {
				return apperr.Wrap(err, apperr.CodeStorage, fmt.Sprintf("LeGaJ couldn't move %s to Old Docs. If it's open in another program, close it and try again.", base))
			}
			dst := filepath.Join(folder, rel)
			done.add(func() { _ = files.MoveNoReplace(dst, src) })
			if _, err := tx.ExecContext(ctx, `UPDATE resume_files SET saved_path = ? WHERE id = ?`, rel, t.id); err != nil {
				return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't record where your old resume went.")
			}
		}
		return s.copyResume(ctx, tx, folder, true, &done)
	})
	if err != nil {
		done.revert()
	}
	return err
}
