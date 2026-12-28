package files

import (
	"errors"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

// Entry is a file found under a folder (R58).
type Entry struct {
	Path     string    // absolute: the folder's path joined with Rel
	Rel      string    // inside the folder
	Size     int64     // bytes
	Modified time.Time // last written
}

// MaxEntries bounds a listing, so a save folder pointed at a huge tree
// can't stall the app; List reports when it stopped there.
const MaxEntries = 20000

// maxEntries is the cap List applies: MaxEntries, lowered by tests.
var maxEntries = MaxEntries

// workPrefix starts the names of LeGaJ's own work files: a file being
// written (WriteNew) and the save folder's write test.
const workPrefix = ".legaj-"

// List returns the files in dir and its subfolders, newest first, and
// whether it stopped at MaxEntries. It never follows a link or junction
// (one could lead anywhere), and leaves out hidden and system files
// (desktop.ini) and LeGaJ's own work files. A subfolder it can't read is
// skipped; dir itself must be readable. dir may itself be reached
// through a link or junction (a redirected Documents folder): its real
// folder is walked, and the paths are reported under dir.
func List(dir string) ([]Entry, bool, error) {
	root := dir
	if r, err := Resolve(dir); err == nil {
		root = r
	}
	var out []Entry
	truncated := false
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == root {
				return err
			}
			return fs.SkipDir
		}
		if path == root {
			return nil
		}
		if hidden(d) || strings.HasPrefix(d.Name(), workPrefix) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil // a link or junction is neither: never followed
		}
		if len(out) == maxEntries {
			truncated = true
			return fs.SkipAll
		}
		fi, err := d.Info()
		if err != nil {
			return nil // gone since the folder was read
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		out = append(out, Entry{Path: filepath.Join(dir, rel), Rel: rel, Size: fi.Size(), Modified: fi.ModTime()})
		return nil
	})
	if err != nil && !errors.Is(err, fs.SkipAll) {
		return nil, false, err
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].Modified.Equal(out[j].Modified) {
			return out[i].Modified.After(out[j].Modified)
		}
		return strings.ToLower(out[i].Rel) < strings.ToLower(out[j].Rel)
	})
	return out, truncated, nil
}

// hidden reports whether Explorer hides the entry by default.
func hidden(d fs.DirEntry) bool {
	fi, err := d.Info()
	if err != nil {
		return false
	}
	a, ok := fi.Sys().(*syscall.Win32FileAttributeData)
	return ok && a.FileAttributes&(syscall.FILE_ATTRIBUTE_HIDDEN|syscall.FILE_ATTRIBUTE_SYSTEM) != 0
}
