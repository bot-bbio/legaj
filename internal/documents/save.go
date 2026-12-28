package documents

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/files"
	"github.com/bot-bbio/legaj/internal/pdf"
)

// Where a letter's file is: a document row's file_root.
const (
	rootData = "data" // the data folder (V2's letters, and any approved before a save folder was chosen)
	rootSave = "save" // the save folder (R54)
)

// SaveFolder returns the save folder and whether the user has chosen it,
// read through q.
type SaveFolder func(ctx context.Context, q Querier) (path string, chosen bool, err error)

// Querier reads a row: the database's reader, or a write transaction.
// Where a letter goes is read in the transaction that records it, so a
// change of folder that commits meanwhile is the one used (G3-S3-2).
type Querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// UseSaveFolder sets where approved letters go once chosen (R55). Call it
// while wiring the app; until then letters stay in the data folder.
func (s *Service) UseSaveFolder(f SaveFolder) { s.saveFolder = f }

// Binner sends a file to the Recycle Bin, or refuses with
// apperr.CodeNoRecycleBin on a drive without one (files.Ops).
type Binner interface {
	Delete(ctx context.Context, path string) error
}

// UseFiles sets what a purge sends letters to the Recycle Bin with (R81).
func (s *Service) UseFiles(b Binner) { s.files = b }

// saveDir is the chosen save folder, or "" when there's none (yet), read
// through q.
func (s *Service) saveDir(ctx context.Context, q Querier) (string, error) {
	if s.saveFolder == nil {
		return "", nil
	}
	dir, chosen, err := s.saveFolder(ctx, q)
	if err != nil || !chosen {
		return "", err
	}
	return dir, nil
}

func sum(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

// fileSum hashes a file on disk, "" when it can't be read.
func fileSum(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

// olderTwins lists the live applications older than appID with the same
// company and role (D61).
func olderTwins(ctx context.Context, tx *sql.Tx, appID int64, company, role string) ([]twin, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, role, location FROM applications
		WHERE deleted_at IS NULL AND id < ? AND lower(trim(company)) = lower(trim(?)) ORDER BY id`, appID, company)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []twin
	for rows.Next() {
		var t twin
		var r string
		if err := rows.Scan(&t.id, &r, &t.location); err != nil {
			return nil, err
		}
		if strings.EqualFold(CleanRole(r), CleanRole(role)) {
			out = append(out, t)
		}
	}
	return out, rows.Err()
}

// saveLetter writes a letter's PDF into the save folder's Cover Letters
// under its R55 name, beside, never over, any file already there, and
// returns its path relative to the save folder.
func saveLetter(ctx context.Context, tx *sql.Tx, saveDir string, appID int64, v int, data []byte) (string, error) {
	var company, role, location string
	if err := tx.QueryRowContext(ctx, `SELECT company, role, location FROM applications WHERE id = ?`, appID).Scan(&company, &role, &location); err != nil {
		return "", err
	}
	older, err := olderTwins(ctx, tx, appID, company, role)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(saveDir, CoverLetters)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	name, err := files.FreeName(dir, letterName(company, role, location, older, v), func(dst string) error {
		return files.WriteNew(dst, data)
	})
	if err != nil {
		return "", err
	}
	return filepath.Join(CoverLetters, name), nil
}

// LetterFile is an application's newest approved letter on disk.
type LetterFile struct {
	DocumentID int64  `json:"documentId"`
	Path       string `json:"path"`
	// Missing: the file was renamed, moved or deleted outside LeGaJ; the
	// job page offers Locate… and Make it again (R55).
	Missing bool `json:"missing"`
}

type latestRow struct {
	id         int64
	root, path string
	body       string
	version    int
}

func (s *Service) latest(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, appID int64) (latestRow, error) {
	var r latestRow
	var path sql.NullString
	err := q.QueryRowContext(ctx, `SELECT d.id, d.file_root, d.file_path, d.body, d.version FROM documents d
		JOIN applications a ON a.id = d.application_id
		WHERE d.application_id = ? AND d.kind = 'letter' AND d.status = 'approved' AND a.deleted_at IS NULL
		ORDER BY d.version DESC LIMIT 1`, appID).Scan(&r.id, &r.root, &path, &r.body, &r.version)
	if errors.Is(err, sql.ErrNoRows) {
		return latestRow{}, errNoLetter
	}
	if err != nil {
		return latestRow{}, readErr(err)
	}
	r.path = path.String
	return r, nil
}

// abs turns a document's stored path into an absolute one: under the data
// folder, slash-separated (V2's layout), or under the save folder.
func (s *Service) absFor(ctx context.Context, root, rel string) (string, error) {
	if root != rootSave {
		return s.abs(rel), nil
	}
	dir, err := s.saveDir(ctx, s.db.Reader())
	if err != nil {
		return "", readErr(err)
	}
	if dir == "" || !filepath.IsLocal(rel) {
		return "", apperr.New(apperr.CodeNotFound, "LeGaJ can't find this letter's save folder. Choose it again in Settings.")
	}
	return filepath.Join(dir, rel), nil
}

// LatestFile returns an application's newest approved letter, and whether
// its file is still where LeGaJ put it.
func (s *Service) LatestFile(ctx context.Context, appID int64) (LetterFile, error) {
	r, err := s.latest(ctx, s.db.Reader(), appID)
	if err != nil {
		return LetterFile{}, err
	}
	if r.path == "" {
		return LetterFile{}, errNoLetter
	}
	p, err := s.absFor(ctx, r.root, r.path)
	if err != nil {
		return LetterFile{}, err
	}
	fi, err := os.Stat(p)
	return LetterFile{DocumentID: r.id, Path: p, Missing: err != nil || !fi.Mode().IsRegular()}, nil
}

// Locate points an application's newest letter at a file the user found
// inside the save folder, after renaming or moving it themselves (R55).
// LeGaJ never deletes a located file: a purge only forgets it (R81). A
// PDF LeGaJ keeps for another letter is refused: purging that one would
// bin it.
func (s *Service) Locate(ctx context.Context, appID int64, path string) (LetterFile, error) {
	dir, err := s.saveDir(ctx, s.db.Reader())
	if err != nil {
		return LetterFile{}, readErr(err)
	}
	if dir == "" {
		return LetterFile{}, apperr.New(apperr.CodeInvalid, "Choose a save folder in Settings first.")
	}
	final, ok := files.Under(path, []string{dir})
	if !ok || !strings.EqualFold(filepath.Ext(final), ".pdf") {
		return LetterFile{}, apperr.New(apperr.CodeInvalid, "Choose the letter's PDF inside your save folder.")
	}
	if fi, err := os.Stat(final); err != nil || !fi.Mode().IsRegular() {
		return LetterFile{}, apperr.New(apperr.CodeNotFound, "That file isn't there any more.")
	}
	base, err := files.Resolve(dir)
	if err != nil {
		return LetterFile{}, readErr(err)
	}
	rel, err := filepath.Rel(base, final)
	if err != nil || !filepath.IsLocal(rel) {
		return LetterFile{}, apperr.New(apperr.CodeInvalid, "Choose the letter's PDF inside your save folder.")
	}
	var out LetterFile
	err = events.Mutate(ctx, s.db, s.bus, events.Change(events.EntityDocument, appID), func(tx *sql.Tx) error {
		// The file was checked against the folder as it was: a change of
		// folder since then means choosing it again (G3-S3-2).
		if now, err := s.saveDir(ctx, tx); err != nil {
			return storageErr(err)
		} else if !files.Same(now, dir) {
			return apperr.New(apperr.CodeConflict, "Your save folder changed meanwhile. Choose the letter again, in the new folder.")
		}
		r, err := s.latest(ctx, tx, appID)
		if err != nil {
			return err
		}
		taken, err := keptElsewhere(ctx, tx, r.id, rel)
		if err != nil {
			return storageErr(err)
		}
		if taken {
			return apperr.New(apperr.CodeInvalid, "That PDF is another letter LeGaJ keeps. Choose this job's own letter.")
		}
		if taken, err = isResumeCopy(ctx, tx, rel); err != nil {
			return storageErr(err)
		}
		if taken {
			return apperr.New(apperr.CodeInvalid, "That PDF is the copy of your resume LeGaJ keeps. Choose this job's own letter.")
		}
		if _, err := tx.ExecContext(ctx, `UPDATE documents SET file_root = ?, file_path = ?, located = 1 WHERE id = ?`,
			rootSave, rel, r.id); err != nil {
			return storageErr(err)
		}
		out = LetterFile{DocumentID: r.id, Path: filepath.Join(dir, rel)}
		return nil
	})
	return out, apperr.Public(err)
}

// keptElsewhere reports whether a document other than id keeps rel in the
// save folder, a deleted job's included: its purge is still to come.
// Windows compares paths without case.
func keptElsewhere(ctx context.Context, tx *sql.Tx, id int64, rel string) (bool, error) {
	return anyIs(ctx, tx, rel, `SELECT file_path FROM documents
		WHERE file_root = 'save' AND file_path IS NOT NULL AND id != ?`, id)
}

// isResumeCopy reports whether rel is the copy of a resume LeGaJ keeps in
// the save folder (R54): the next resume files it in Old Docs, so a
// letter located there would go missing (G3-CR4).
func isResumeCopy(ctx context.Context, tx *sql.Tx, rel string) (bool, error) {
	return anyIs(ctx, tx, rel, `SELECT saved_path FROM resume_files WHERE saved_path IS NOT NULL`)
}

// anyIs reports whether a save-folder path the query selects is rel.
// Windows compares paths without case.
func anyIs(ctx context.Context, tx *sql.Tx, rel, query string, args ...any) (bool, error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return false, err
		}
		if strings.EqualFold(filepath.Clean(filepath.FromSlash(p)), rel) {
			return true, nil
		}
	}
	return false, rows.Err()
}

// Remake writes an application's newest approved letter again, from the
// text that was approved, under its R55 name (R55: Make it again).
func (s *Service) Remake(ctx context.Context, appID int64) (LetterFile, error) {
	r, err := s.latest(ctx, s.db.Reader(), appID)
	if err != nil {
		return LetterFile{}, err
	}
	var l pdf.Letter
	if err := json.Unmarshal([]byte(r.body), &l); err != nil {
		return LetterFile{}, apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't read the approved letter.")
	}
	data, _, err := pdf.Fit(l)
	if err != nil {
		return LetterFile{}, err
	}
	var out LetterFile
	written := "" // the PDF written again, removed if it doesn't commit
	err = events.Mutate(ctx, s.db, s.bus, events.Change(events.EntityDocument, appID), func(tx *sql.Tx) error {
		dir, err := s.saveDir(ctx, tx) // the folder as it is now (G3-S3-2)
		if err != nil {
			return storageErr(err)
		}
		cur, err := s.latest(ctx, tx, appID)
		if err != nil {
			return err
		}
		if cur.id != r.id {
			return errDraftGone
		}
		root, rel, abs := rootSave, "", ""
		if dir != "" {
			if rel, err = saveLetter(ctx, tx, dir, appID, r.version, data); err != nil {
				return storageErr(err)
			}
			abs = filepath.Join(dir, rel)
		} else {
			var company, role string
			if err := tx.QueryRowContext(ctx, `SELECT company, role FROM applications WHERE id = ?`, appID).Scan(&company, &role); err != nil {
				return storageErr(err)
			}
			root = rootData
			if rel, _, err = s.dataLetter(appID, company, role, r.version, data); err != nil {
				return err
			}
			abs = s.abs(rel)
		}
		written = abs
		if _, err := tx.ExecContext(ctx, `UPDATE documents SET file_root = ?, file_path = ?, located = 0, file_sha256 = ? WHERE id = ?`,
			root, rel, sum(data), r.id); err != nil {
			return storageErr(err)
		}
		out = LetterFile{DocumentID: r.id, Path: abs}
		return nil
	})
	if err != nil && written != "" {
		_ = os.Remove(written)
	}
	return out, apperr.Public(err)
}

// purgeFiles lists, inside the purge's transaction, the letters of
// applications being purged, and returns what to do with them once it
// commits (R81): a letter LeGaJ made in the save folder and nobody changed
// goes to the Recycle Bin; one the user located, or changed, stays and is
// only forgotten; on a drive with no Recycle Bin everything stays. The
// data folder's letters go with their folders, by RemoveFiles (R13).
func (s *Service) purgeFiles(ctx context.Context, tx *sql.Tx, ids []int64) (func(), error) {
	type saved struct{ rel, sha string }
	var bin []saved
	for _, id := range ids {
		rows, err := tx.QueryContext(ctx, `SELECT file_path, coalesce(file_sha256, '') FROM documents
			WHERE application_id = ? AND file_root = 'save' AND located = 0 AND file_path IS NOT NULL ORDER BY id`, id)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var f saved
			if err := rows.Scan(&f.rel, &f.sha); err != nil {
				_ = rows.Close()
				return nil, err
			}
			bin = append(bin, f)
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
	}
	return func() {
		dir, err := s.saveDir(context.WithoutCancel(ctx), s.db.Reader()) // after the commit
		if err != nil || dir == "" || s.files == nil {
			return
		}
		for _, f := range bin {
			p := filepath.Join(dir, f.rel)
			if !filepath.IsLocal(f.rel) || f.sha == "" || fileSum(p) != f.sha {
				continue // not LeGaJ's as it made it: the user's now
			}
			if err := s.files.Delete(context.WithoutCancel(ctx), p); err != nil && !errors.Is(err, fs.ErrNotExist) {
				continue // no Recycle Bin, or it's open: it stays, forgotten
			}
		}
	}, nil
}

// PurgeHook is purgeFiles, for the pipeline's purge (R81).
func (s *Service) PurgeHook() func(ctx context.Context, tx *sql.Tx, ids []int64) (func(), error) {
	return s.purgeFiles
}
