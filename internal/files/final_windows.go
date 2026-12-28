package files

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// GetFinalPathNameByHandle's flags (fileapi.h); x/sys/windows doesn't
// name them. Both are the defaults: a normalized path with a drive letter.
const (
	fileNameNormalized = 0x0
	volumeNameDOS      = 0x0
)

// FinalPath asks Windows where an existing file or folder really is,
// through every link and junction (GetFinalPathNameByHandle): Go's
// EvalSymlinks doesn't follow junctions. On a file system that can't
// answer, the path is used as written, but only if no part of it is a
// link or junction.
func FinalPath(path string) (string, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	// No access asked: this only reads where the file is, so a file open
	// in another program doesn't stop it. Backup semantics open folders.
	h, err := windows.CreateFile(p, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_PATH)
	for {
		n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), fileNameNormalized|volumeNameDOS)
		if errors.Is(err, windows.ERROR_INVALID_FUNCTION) || errors.Is(err, windows.ERROR_NOT_SUPPORTED) || errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			return asWrittenIfNoLinks(path)
		}
		if err != nil {
			return "", err
		}
		if n < uint32(len(buf)) {
			return dosPath(windows.UTF16ToString(buf[:n])), nil
		}
		buf = make([]uint16, n)
	}
}

// dosPath turns Windows' \\?\C:\x and \\?\UNC\server\share\x into the
// usual C:\x and \\server\share\x.
func dosPath(p string) string {
	if rest, ok := strings.CutPrefix(p, `\\?\UNC\`); ok {
		return `\\` + rest
	}
	return strings.TrimPrefix(p, `\\?\`)
}

// asWrittenIfNoLinks returns path, cleaned, when none of its parts is a
// link, a junction or another reparse point.
func asWrittenIfNoLinks(path string) (string, error) {
	path = filepath.Clean(path)
	for p := path; ; {
		fi, err := os.Lstat(p)
		if err != nil {
			return "", err
		}
		if fi.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			return "", errors.New("a link on a file system that can't resolve it")
		}
		parent := filepath.Dir(p)
		if parent == p {
			return path, nil
		}
		p = parent
	}
}
