// Package documents writes approved cover letters as versioned PDFs (R22,
// R55).
//
// Once the user has chosen a save folder, every approval is a new file in
// its Cover Letters folder: "<Company> - <Role>.pdf", then " v2", " v3";
// a second live application with the same company and role adds its
// location or a count (D61). Until then, letters go to the data folder as
// in V2: documents/<appID>_<Company>/<Company>_<Role>_Cover_Letter_v<N>.pdf.
// No file is ever written over, so a second letter can't destroy the first
// (V1 bug U3), and a v1 held open by a PDF viewer can't block v2.
package documents

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/files"
	"github.com/bot-bbio/legaj/internal/pdf"
	"github.com/bot-bbio/legaj/internal/store"
)

// Folder holds all documents inside the data folder.
const Folder = "documents"

// Version is one written letter.
type Version struct {
	DocumentID int64  `json:"documentId"`
	AppID      int64  `json:"appId"`
	Version    int    `json:"version"`
	Path       string `json:"path"` // relative to its folder: the data folder (slash-separated) or the save folder
}

// ApprovedHook runs inside the transaction that records an approved
// letter. The pipeline uses it to apply the Ready rule (R26), so the
// approval and the stage change commit together.
type ApprovedHook func(ctx context.Context, tx *sql.Tx, appID int64) error

// Service writes and records documents.
type Service struct {
	db         *store.DB
	bus        *events.Bus
	dir        string
	now        func() time.Time
	onApproved ApprovedHook
	saveFolder SaveFolder
	files      Binner

	moving sync.Mutex // one MoveToSaveFolder at a time (R56)
	lastMu sync.Mutex
	last   Migration
}

// NewService creates the service. dir is the data folder.
func NewService(db *store.DB, bus *events.Bus, dir string, now func() time.Time) *Service {
	return &Service{db: db, bus: bus, dir: dir, now: now}
}

// OnApproved sets the hook run when a letter is approved. Call it while
// wiring the app, before any letter is written.
func (s *Service) OnApproved(h ApprovedHook) { s.onApproved = h }

var errAppGone = apperr.New(apperr.CodeNotFound, "That application no longer exists, so no letter was saved.")

var errDraftGone = apperr.New(apperr.CodeConflict, "This draft was already approved or has changed. Reopen the review to see the latest.")

// WriteLetter renders the letter to the application's next version and
// records it. In one transaction it checks the application is still live
// (a deleted row gets no file, R13), picks the next unused version, writes
// the PDF atomically, and inserts the document row; if any step fails,
// nothing is recorded. A letter that doesn't fit on one page fails before
// any file is written (R24).
func (s *Service) WriteLetter(ctx context.Context, appID int64, l pdf.Letter) (Version, error) {
	return s.write(ctx, appID, 0, 0, l)
}

// ApproveDraft is WriteLetter for a reviewed draft: in the same
// transaction it retires the draft row, so a draft becomes exactly one
// version even if Approve is clicked twice or Approve all races a single
// Approve. The row must still hold the same draft revision (draftRev, the
// "rev" in its body, or its row ID for drafts saved before revisions):
// a draft that's gone or was replaced, even under a reused row ID, is a
// conflict.
func (s *Service) ApproveDraft(ctx context.Context, appID, draftID, draftRev int64, l pdf.Letter) (Version, error) {
	if draftID <= 0 || draftRev <= 0 {
		return Version{}, errDraftGone
	}
	return s.write(ctx, appID, draftID, draftRev, l)
}

func (s *Service) write(ctx context.Context, appID, draftID, draftRev int64, l pdf.Letter) (Version, error) {
	// Fit and render first: up to four full layouts, outside the write
	// transaction, so the single database writer isn't held meanwhile.
	data, _, err := pdf.Fit(l)
	if err != nil {
		return Version{}, err
	}
	body, err := json.Marshal(l)
	if err != nil {
		return Version{}, apperr.Wrap(err, apperr.CodeInternal, apperr.GenericMessage)
	}
	var out Version
	written := "" // the PDF this approval wrote, removed if it doesn't commit
	err = s.db.Tx(ctx, func(tx *sql.Tx) error {
		// Where the letter goes is read here, with the writer held: a
		// change of folder that committed meanwhile is the one used
		// (G3-S3-2).
		saveDir, err := s.saveDir(ctx, tx)
		if err != nil {
			return storageErr(err)
		}
		var company, role string
		err = tx.QueryRowContext(ctx, `SELECT company, role FROM applications WHERE id = ? AND deleted_at IS NULL`, appID).Scan(&company, &role)
		if errors.Is(err, sql.ErrNoRows) {
			return errAppGone
		}
		if err != nil {
			return storageErr(err)
		}
		// The approved letter keeps the model that wrote its draft (R68); a
		// letter written by hand has none.
		model := ""
		if draftID > 0 {
			err := tx.QueryRowContext(ctx, `DELETE FROM documents
				WHERE id = ? AND application_id = ? AND kind = 'letter' AND status = 'draft'
				  AND coalesce(nullif(json_extract(body, '$.rev'), 0), id) = ?
				RETURNING model`, draftID, appID, draftRev).Scan(&model)
			if errors.Is(err, sql.ErrNoRows) {
				return errDraftGone
			}
			if err != nil {
				return storageErr(err)
			}
		}
		var maxV int
		if err := tx.QueryRowContext(ctx, `SELECT coalesce(max(version), 0) FROM documents
			WHERE application_id = ? AND kind = 'letter'`, appID).Scan(&maxV); err != nil {
			return storageErr(err)
		}
		v := maxV + 1
		root, rel, abs := rootData, "", ""
		if saveDir != "" {
			root = rootSave
			if rel, err = saveLetter(ctx, tx, saveDir, appID, v, data); err != nil {
				return storageErr(err)
			}
			abs = filepath.Join(saveDir, rel)
		} else {
			if rel, v, err = s.dataLetter(appID, company, role, v, data); err != nil {
				return err
			}
			abs = s.abs(rel)
		}
		written = abs
		now := store.FormatTime(s.now())
		res, err := tx.ExecContext(ctx, `INSERT INTO documents
			(application_id, kind, status, version, body, file_root, file_path, file_sha256, created_at, updated_at, approved_at, model)
			VALUES (?, 'letter', 'approved', ?, ?, ?, ?, ?, ?, ?, ?, ?)`, appID, v, string(body), root, rel, sum(data), now, now, now, model)
		if err != nil {
			return storageErr(err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			return storageErr(err)
		}
		if s.onApproved != nil {
			if err := s.onApproved(ctx, tx, appID); err != nil {
				return err
			}
		}
		out = Version{DocumentID: id, AppID: appID, Version: v, Path: rel}
		return nil
	})
	if err != nil {
		if written != "" {
			_ = os.Remove(written) // the row didn't land; don't leave an orphan
		}
		return Version{}, apperr.Public(err)
	}
	// The approval may also have moved the row to Ready (R26).
	s.bus.Emit(events.Change(events.EntityDocument, appID))
	s.bus.Emit(events.Change(events.EntityApplication, appID))
	return out, nil
}

// dataLetter writes a letter into the data folder, V2's way, until a save
// folder is chosen: documents/<appID>_<Company>/<…>_v<N>.pdf, skipping any
// version whose file exists (left by a commit that failed after the
// write), and returns its path and version.
func (s *Service) dataLetter(appID int64, company, role string, v int, data []byte) (string, int, error) {
	folder := path.Join(Folder, appFolder(appID, company))
	if err := os.MkdirAll(s.abs(folder), 0o700); err != nil {
		return "", 0, storageErr(err)
	}
	for tries := 0; tries < maxSkips; tries++ {
		rel := path.Join(folder, letterFile(appID, company, role, v))
		err := files.WriteNew(s.abs(rel), data)
		if errors.Is(err, fs.ErrExist) {
			v++
			continue
		}
		if err != nil {
			return "", 0, storageErr(err)
		}
		return rel, v, nil
	}
	return "", 0, storageErr(fmt.Errorf("no free version under %s", folder))
}

// maxSkips bounds the versions dataLetter skips past files already there.
const maxSkips = 1000

// abs turns a stored relative path into an absolute one.
func (s *Service) abs(rel string) string {
	return filepath.Join(s.dir, filepath.FromSlash(rel))
}

func storageErr(err error) error {
	return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't save the letter. Try again.")
}

// RemoveFiles deletes the letter folders of applications that were purged
// for good (R13, PRIVACY.md). It runs after the purge commits, so it's best
// effort: errors are returned for the log, and nothing is retried.
func (s *Service) RemoveFiles(appIDs []int64) error {
	root := filepath.Join(s.dir, Folder)
	entries, err := os.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var errs []error
	for _, id := range appIDs {
		prefix := fmt.Sprintf("%d_", id)
		for _, e := range entries {
			if e.IsDir() && strings.HasPrefix(e.Name(), prefix) {
				errs = append(errs, os.RemoveAll(filepath.Join(root, e.Name())))
			}
		}
	}
	return errors.Join(errs...)
}

// Latest returns each live application's newest approved letter version.
func (s *Service) Latest(ctx context.Context) (map[int64]Version, error) {
	rows, err := s.db.Reader().QueryContext(ctx, `SELECT d.id, d.application_id, d.version, d.file_path
		FROM documents d JOIN applications a ON a.id = d.application_id
		WHERE d.kind = 'letter' AND d.status = 'approved' AND a.deleted_at IS NULL
		  AND d.version = (SELECT max(version) FROM documents x
		                   WHERE x.application_id = d.application_id AND x.kind = 'letter' AND x.status = 'approved')`)
	if err != nil {
		return nil, readErr(err)
	}
	defer rows.Close()
	out := map[int64]Version{}
	for rows.Next() {
		var v Version
		var path sql.NullString
		if err := rows.Scan(&v.DocumentID, &v.AppID, &v.Version, &path); err != nil {
			return nil, readErr(err)
		}
		v.Path = path.String
		out[v.AppID] = v
	}
	if err := rows.Err(); err != nil {
		return nil, readErr(err)
	}
	return out, nil
}

var errNoLetter = apperr.New(apperr.CodeNotFound, "This application has no approved letter yet.")

// LatestFor returns an application's newest approved letter as an
// absolute path, for opening it or its folder; a letter that isn't where
// LeGaJ saved it is CodeNotFound, with Locate… and Make it again offered.
func (s *Service) LatestFor(ctx context.Context, appID int64) (string, error) {
	lf, err := s.LatestFile(ctx, appID)
	if err != nil {
		return "", err
	}
	if lf.Missing {
		return "", errLetterMissing
	}
	return lf.Path, nil
}

var errLetterMissing = apperr.New(apperr.CodeNotFound, "That letter isn't where LeGaJ saved it: it was renamed, moved or deleted. Use Locate… to find it, or Make it again.")

func readErr(err error) error {
	return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't read your letters.")
}
