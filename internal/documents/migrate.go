package documents

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/files"
)

// Migration is one run of MoveToSaveFolder (R56): how many letters moved
// from the data folder into the save folder, and the ones that stayed.
type Migration struct {
	Moved  int       `json:"moved"`
	Failed []Unmoved `json:"failed"`
}

// Unmoved is a letter left in the data folder, and why. LeGaJ tries it
// again the next time it starts.
type Unmoved struct {
	AppID   int64  `json:"appId"`
	Company string `json:"company"`
	Role    string `json:"role"`
	Version int    `json:"version"`
	Reason  string `json:"reason"`
}

// Why a letter stayed in the data folder.
const (
	reasonOpen    = "It's open in another program. Close it, and LeGaJ moves it the next time it starts."
	reasonMissing = "Its file isn't in LeGaJ's data folder any more."
	reasonOutside = "Its record points outside LeGaJ's data folder, so LeGaJ left it alone."
	reasonCopy    = "LeGaJ couldn't copy it into your save folder. It tries again the next time it starts."
)

// asideSuffix marks a letter set aside while it moves.
const asideSuffix = ".moving"

// afterCopy runs on each copy before it's checked; tests change the copy
// here to prove a bad copy is caught.
var afterCopy = func(path string) {}

// beforeMove runs as each letter's move starts; tests change its record
// here, the way a letter made again meanwhile would.
var beforeMove = func(id int64) {}

// errCopyDiffers is a copy whose size or SHA-256 isn't the original's.
var errCopyDiffers = errors.New("the copy differs from the original")

// v2Letter is a letter still in the data folder.
type v2Letter struct {
	id, appID     int64
	version       int
	rel           string
	company, role string
}

// MoveToSaveFolder moves the letters still in the data folder (V2's, and
// any approved before a save folder was chosen) into the save folder's
// Cover Letters, named by R55's rules, oldest application first. It does
// nothing until a save folder is chosen (R54). Each letter is set aside
// first, so one another program holds open stays where it is; then it's
// copied beside, never over, any file there, checked by size and SHA-256,
// recorded, and only then removed. A letter that fails, or whose record
// changed meanwhile, is put back, reported, and tried again next time;
// running it again once all have moved does nothing.
func (s *Service) MoveToSaveFolder(ctx context.Context) (Migration, error) {
	s.moving.Lock()
	defer s.moving.Unlock()
	dir, err := s.saveDir(ctx, s.db.Reader())
	if err != nil {
		return Migration{}, readErr(err)
	}
	if dir == "" {
		return Migration{}, nil
	}
	todo, err := s.v2Letters(ctx)
	if err != nil {
		return Migration{}, readErr(err)
	}
	var out Migration
	for _, l := range todo {
		if reason := s.moveOne(ctx, dir, l); reason != "" {
			out.Failed = append(out.Failed, Unmoved{AppID: l.appID, Company: l.company, Role: l.role, Version: l.version, Reason: reason})
			continue
		}
		out.Moved++
	}
	s.lastMu.Lock()
	s.last = out
	s.lastMu.Unlock()
	if out.Moved > 0 {
		s.bus.Emit(events.Change(events.EntityDocument))
	}
	return out, nil
}

// LastMove is the outcome of the latest MoveToSaveFolder, for Settings to
// list the letters that stayed. None stayed is an empty list, never nil:
// the UI reads its length.
func (s *Service) LastMove() Migration {
	s.lastMu.Lock()
	defer s.lastMu.Unlock()
	m := s.last
	if m.Failed == nil {
		m.Failed = []Unmoved{}
	}
	return m
}

func (s *Service) v2Letters(ctx context.Context) ([]v2Letter, error) {
	rows, err := s.db.Reader().QueryContext(ctx, `SELECT d.id, d.application_id, d.version, d.file_path, a.company, a.role
		FROM documents d JOIN applications a ON a.id = d.application_id
		WHERE d.kind = 'letter' AND d.status = 'approved' AND d.file_root = 'data' AND d.file_path IS NOT NULL
			AND d.version IS NOT NULL AND a.deleted_at IS NULL
		ORDER BY d.application_id, d.version`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []v2Letter
	for rows.Next() {
		var l v2Letter
		if err := rows.Scan(&l.id, &l.appID, &l.version, &l.rel, &l.company, &l.role); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// moveOne moves one letter, returning why it stayed, or "" once moved.
func (s *Service) moveOne(ctx context.Context, saveDir string, l v2Letter) string {
	beforeMove(l.id)
	rel := filepath.FromSlash(l.rel)
	if !filepath.IsLocal(rel) {
		return reasonOutside
	}
	src := filepath.Join(s.dir, rel)
	aside := src + asideSuffix
	if _, err := os.Lstat(src); errors.Is(err, fs.ErrNotExist) {
		// An earlier run stopped with it set aside: put it back first.
		if err := files.MoveNoReplace(aside, src); err != nil {
			return reasonMissing
		}
	}
	if err := files.MoveNoReplace(src, aside); err != nil {
		return reasonOpen
	}
	putBack := func() { _ = files.MoveNoReplace(aside, src) }
	data, err := os.ReadFile(aside)
	if err != nil {
		putBack()
		return reasonOpen
	}
	want := sum(data)
	written := ""
	err = s.db.Tx(ctx, func(tx *sql.Tx) error {
		newRel, err := saveLetter(ctx, tx, saveDir, l.appID, l.version, data)
		if err != nil {
			return err
		}
		written = filepath.Join(saveDir, newRel)
		afterCopy(written)
		got, err := os.ReadFile(written)
		if err != nil || len(got) != len(data) || sum(got) != want {
			return errCopyDiffers
		}
		res, err := tx.ExecContext(ctx, `UPDATE documents SET file_root = ?, file_path = ?, file_sha256 = ?, located = 0
			WHERE id = ? AND file_root = ? AND file_path = ?`, rootSave, newRel, want, l.id, rootData, l.rel)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n != 1 {
			return errors.Join(err, errors.New("the letter's record changed"))
		}
		return nil
	})
	if err != nil {
		if written != "" {
			_ = os.Remove(written)
		}
		putBack()
		return reasonCopy
	}
	_ = os.Remove(aside)
	// The application's folder goes once it's empty; never the documents
	// folder itself, whatever the record says.
	if d := filepath.Dir(rel); filepath.Dir(d) == Folder {
		_ = os.Remove(filepath.Join(s.dir, d))
	}
	return ""
}
