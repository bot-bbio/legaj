// Package files is how LeGaJ touches the files the user can see (R57).
// Every rename, delete and copy goes through Ops, and each accepts only a
// path that resolves, after "..", links and junctions, inside the roots
// it's given: the save folder. Nothing here ever replaces a file (R55):
// creates are exclusive and a taken name gets a counter.
package files

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"github.com/bot-bbio/legaj/internal/apperr"
)

// maxPath is Windows' path limit for programs that haven't opted into
// long paths, the terminating NUL excluded.
const maxPath = 259

// Resolve returns the path Windows really opens for path, through every
// link and junction: an existing path is asked of Windows itself; one that
// doesn't exist yet is resolved through its nearest existing parent.
// path must be absolute; "..", "." and doubled separators are cleaned
// first.
func Resolve(path string) (string, error) {
	if !filepath.IsAbs(path) || strings.HasPrefix(path, `\\?\`) || strings.HasPrefix(path, `\\.\`) {
		return "", errors.New("not a full path")
	}
	existing, rest := filepath.Clean(path), ""
	for {
		if _, err := os.Lstat(existing); err == nil {
			break
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(existing)
		if parent == existing {
			return "", fs.ErrNotExist
		}
		rest = filepath.Join(filepath.Base(existing), rest)
		existing = parent
	}
	final, err := FinalPath(existing)
	if err != nil {
		return "", err
	}
	return filepath.Join(final, rest), nil
}

// Contains reports whether path is base or inside it. Both must already
// be resolved; the comparison is Windows', ignoring case.
func Contains(base, path string) bool {
	base, path = filepath.Clean(base), filepath.Clean(path)
	if strings.EqualFold(base, path) {
		return true
	}
	if !strings.HasSuffix(base, string(filepath.Separator)) {
		base += string(filepath.Separator)
	}
	return len(path) > len(base) && strings.EqualFold(path[:len(base)], base)
}

// Overlap reports whether a and b, once resolved, are one folder or one
// holds the other. A path that can't be resolved overlaps nothing: no
// file can be written there either, which the caller's own check finds.
func Overlap(a, b string) bool {
	ra, errA := Resolve(a)
	rb, errB := Resolve(b)
	return errA == nil && errB == nil && (Contains(ra, rb) || Contains(rb, ra))
}

// Under resolves path and returns it when it lies inside one of roots,
// once they are resolved too: a root itself doesn't count.
func Under(path string, roots []string) (string, bool) {
	final, err := Resolve(path)
	if err != nil {
		return "", false
	}
	for _, root := range roots {
		if r, err := Resolve(root); err == nil && Contains(r, final) && !strings.EqualFold(r, final) {
			return final, true
		}
	}
	return "", false
}

// Same reports whether a and b resolve to one folder.
func Same(a, b string) bool {
	ra, errA := Resolve(a)
	rb, errB := Resolve(b)
	return errA == nil && errB == nil && strings.EqualFold(ra, rb)
}

// Roots returns the folders a caller may reach: for Ops, the save folder
// once the user has chosen one; for the opener, LeGaJ's data folder too.
type Roots func(ctx context.Context) ([]string, error)

// Ops renames, deletes and copies files inside the roots.
type Ops struct {
	roots Roots
	// hasBin tells whether a path's volume has a Recycle Bin; tests
	// replace it.
	hasBin func(path string) bool
}

// New returns the operations, confined to roots.
func New(roots Roots) *Ops { return &Ops{roots: roots, hasBin: HasRecycleBin} }

func outside() error {
	return apperr.New(apperr.CodeInvalid, "LeGaJ only changes files in your save folder.")
}

// file resolves path to a file, not a folder or a link, inside a root.
func (o *Ops) file(ctx context.Context, path string) (string, error) {
	roots, err := o.roots(ctx)
	if err != nil {
		return "", err
	}
	final, ok := Under(path, roots)
	if !ok {
		return "", outside()
	}
	fi, err := os.Lstat(final)
	if errors.Is(err, fs.ErrNotExist) {
		return "", apperr.New(apperr.CodeNotFound, "That file isn't there any more.")
	}
	if err != nil || !fi.Mode().IsRegular() {
		return "", apperr.New(apperr.CodeInvalid, "LeGaJ only renames, deletes and copies files, not folders or links.")
	}
	return final, nil
}

// Rename gives a file a new name in the same folder, never over another
// file, and returns its new path.
func (o *Ops) Rename(ctx context.Context, path, name string) (string, error) {
	src, err := o.file(ctx, path)
	if err != nil {
		return "", err
	}
	if err := ValidName(name); err != nil {
		return "", err
	}
	dst := filepath.Join(filepath.Dir(src), name)
	if len(utf16.Encode([]rune(dst))) > maxPath {
		return "", apperr.New(apperr.CodeInvalid, "That name makes the file's path longer than Windows allows. Choose a shorter name.")
	}
	if err := MoveNoReplace(src, dst); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return "", apperr.New(apperr.CodeConflict, "A file named "+name+" is already in that folder.")
		}
		return "", apperr.Wrap(err, apperr.CodeStorage, "Windows couldn't rename that file. If it's open in another program, close it and try again.")
	}
	return dst, nil
}

// Delete moves a file to the Recycle Bin. On a drive without one (a
// network share, a USB stick, Google Drive) it deletes nothing and
// returns CodeNoRecycleBin, so the user can be asked first (R57).
func (o *Ops) Delete(ctx context.Context, path string) error {
	p, err := o.file(ctx, path)
	if err != nil {
		return err
	}
	if !o.hasBin(p) {
		return apperr.New(apperr.CodeNoRecycleBin, "That file's drive has no Recycle Bin, so deleting it can't be undone.")
	}
	if err := recycle(p); err != nil {
		return apperr.Wrap(err, apperr.CodeStorage, "Windows couldn't move that file to the Recycle Bin. If it's open in another program, close it and try again.")
	}
	return nil
}

// DeletePermanently deletes a file for good: only on a drive without a
// Recycle Bin, after the user said yes. Elsewhere it deletes nothing.
func (o *Ops) DeletePermanently(ctx context.Context, path string) error {
	p, err := o.file(ctx, path)
	if err != nil {
		return err
	}
	if o.hasBin(p) {
		return apperr.New(apperr.CodeInvalid, "That file's drive has a Recycle Bin. Delete it to move it there.")
	}
	if err := os.Remove(p); err != nil {
		return apperr.Wrap(err, apperr.CodeStorage, "Windows couldn't delete that file. If it's open in another program, close it and try again.")
	}
	return nil
}

// CopyTo copies a file into dir, a folder the user picked anywhere,
// beside any file there with the same name, and returns the copy's path.
func (o *Ops) CopyTo(ctx context.Context, path, dir string) (string, error) {
	src, err := o.file(ctx, path)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(dir) {
		return "", apperr.New(apperr.CodeInvalid, "Choose a folder to copy it to.")
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return "", apperr.New(apperr.CodeInvalid, "That folder isn't there any more. Choose another one.")
	}
	name, err := FreeName(dir, filepath.Base(src), func(dst string) error { return CopyNew(src, dst) })
	if err != nil {
		return "", apperr.Wrap(err, apperr.CodeStorage, "Windows couldn't copy that file there.")
	}
	return filepath.Join(dir, name), nil
}
