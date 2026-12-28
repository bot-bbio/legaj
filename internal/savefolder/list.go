package savefolder

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/files"
)

// File is a file in the save folder and what LeGaJ knows of it (R58).
type File struct {
	Path string `json:"path"`
	Name string `json:"name"`
	// Folder is the save folder's folder it's in: Cover Letters, Resumes
	// or Old Docs, or "" anywhere else.
	Folder string `json:"folder"`
	// Kind is "letter" or "resume" for a file LeGaJ keeps, "" for the
	// user's own.
	Kind string `json:"kind"`
	// AppID is a letter's job, for the Job column's link; 0 for none.
	AppID    int64     `json:"appId"`
	Company  string    `json:"company"`
	Role     string    `json:"role"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

// Listing is the Files tab's list.
type Listing struct {
	Folder string `json:"folder"`
	Chosen bool   `json:"chosen"`
	Files  []File `json:"files"`
	// Truncated: the folder holds more than files.MaxEntries files.
	Truncated bool `json:"truncated"`
}

// list is files.List; tests replace it.
var list = files.List

type knownFile struct {
	kind          string
	appID         int64
	company, role string
}

// key compares paths inside the save folder the way Windows does.
func key(rel string) string { return strings.ToLower(filepath.Clean(rel)) }

// Files lists the save folder and its subfolders, newest first, with the
// job each letter belongs to (R58). Before a folder is chosen, or once it's
// gone, the list is empty, and nothing is made.
func (s *Service) Files(ctx context.Context) (Listing, error) {
	folder, chosen, err := s.chosen(ctx, s.cfg.DB.Reader())
	if err != nil {
		return Listing{}, err
	}
	out := Listing{Folder: folder, Chosen: chosen, Files: []File{}}
	if !chosen {
		return out, nil
	}
	entries, truncated, err := list(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return Listing{}, apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't read your save folder.")
	}
	known, err := s.known(ctx)
	if err != nil {
		return Listing{}, apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't read its records of your files.")
	}
	for _, e := range entries {
		f := File{Path: e.Path, Name: filepath.Base(e.Rel), Folder: subfolder(e.Rel), Size: e.Size, Modified: e.Modified}
		if k, ok := known[key(e.Rel)]; ok {
			f.Kind, f.AppID, f.Company, f.Role = k.kind, k.appID, k.company, k.role
		}
		out.Files = append(out.Files, f)
	}
	out.Truncated = truncated
	return out, nil
}

// subfolder names the save folder's own folder rel is in, or "".
func subfolder(rel string) string {
	first, _, ok := strings.Cut(filepath.Clean(rel), string(filepath.Separator))
	if !ok {
		return ""
	}
	for _, name := range Subfolders {
		if strings.EqualFold(first, name) {
			return name
		}
	}
	return ""
}

// known maps the save folder's files LeGaJ keeps to what they are: a live
// application's letters, and resume copies.
func (s *Service) known(ctx context.Context) (map[string]knownFile, error) {
	rows, err := s.cfg.DB.Reader().QueryContext(ctx, `SELECT 'resume', 0, '', '', saved_path FROM resume_files WHERE saved_path IS NOT NULL
		UNION ALL SELECT 'letter', a.id, a.company, a.role, d.file_path FROM documents d JOIN applications a ON a.id = d.application_id
		WHERE d.file_root = 'save' AND d.file_path IS NOT NULL AND a.deleted_at IS NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]knownFile{}
	for rows.Next() {
		var k knownFile
		var rel string
		if err := rows.Scan(&k.kind, &k.appID, &k.company, &k.role, &rel); err != nil {
			return nil, err
		}
		out[key(rel)] = k
	}
	return out, rows.Err()
}

// Renamed records that LeGaJ renamed a file in the save folder from one
// final path to another, so a letter or resume copy it keeps is known by
// its new name (R58). A file LeGaJ doesn't keep changes nothing.
func (s *Service) Renamed(ctx context.Context, from, to string) error {
	folder, chosen, err := s.chosen(ctx, s.cfg.DB.Reader())
	if err != nil || !chosen {
		return err
	}
	base, err := files.Resolve(folder)
	if err != nil {
		return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't find your save folder.")
	}
	oldRel, err1 := filepath.Rel(base, from)
	newRel, err2 := filepath.Rel(base, to)
	if err1 != nil || err2 != nil || !filepath.IsLocal(oldRel) || !filepath.IsLocal(newRel) {
		return nil
	}
	return events.Mutate(ctx, s.cfg.DB, s.cfg.Bus, events.Change(events.EntityDocument), func(tx *sql.Tx) error {
		list, err := trackedFiles(ctx, tx)
		if err != nil {
			return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't list its files.")
		}
		for _, t := range list {
			if key(t.rel) != key(oldRel) {
				continue
			}
			if _, err := tx.ExecContext(ctx, `UPDATE `+t.table+` SET `+pathColumn[t.table]+` = ? WHERE id = ?`, newRel, t.id); err != nil {
				return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't record the file's new name.")
			}
		}
		return nil
	})
}
