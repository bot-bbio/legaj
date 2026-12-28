package files

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// MoveNoReplace moves src to dst, across drives if need be, and fails with
// an error matching fs.ErrExist when dst exists: MoveFileEx without
// MOVEFILE_REPLACE_EXISTING, where os.Rename would replace the file.
func MoveNoReplace(src, dst string) error {
	from, err := windows.UTF16PtrFromString(src)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(dst)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(from, to, windows.MOVEFILE_COPY_ALLOWED|windows.MOVEFILE_WRITE_THROUGH)
}

// MoveAll is MoveNoReplace for a move that must take the file away: across
// drives MoveFileEx copies, then deletes the source, and reports success
// even when the delete failed (the file open in a program that lets others
// read it but not delete it). The copy is removed again then and the move
// fails, matching fs.ErrPermission, so only the source is left (G3-S3-3).
// A move on one drive is a rename, and isn't checked.
func MoveAll(src, dst string) error { return moveAll(src, dst, MoveNoReplace) }

func moveAll(src, dst string, move func(src, dst string) error) error {
	if err := move(src, dst); err != nil {
		return err
	}
	if strings.EqualFold(filepath.VolumeName(src), filepath.VolumeName(dst)) {
		return nil
	}
	left, err := os.Lstat(src)
	if err != nil {
		return nil // gone, as a move leaves it
	}
	if moved, err := os.Lstat(dst); err == nil && os.SameFile(left, moved) {
		return nil // one file, named two ways
	}
	if err := os.Remove(dst); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("files: %s was copied but not removed, and removing the copy failed too: %w", filepath.Base(src), err)
	}
	return fmt.Errorf("files: %s was copied but couldn't be removed: %w", filepath.Base(src), fs.ErrPermission)
}
