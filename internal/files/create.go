package files

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// maxCounter bounds the counted names tried for a taken name.
const maxCounter = 999

// FreeName runs create on folder\rel, then on "name (2).ext", "name
// (3).ext" and so on while the name is taken (R55: no write ever replaces
// a file), and returns the relative path that worked. create must fail
// with an error matching fs.ErrExist when its target exists.
func FreeName(folder, rel string, create func(dst string) error) (string, error) {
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

// CopyNew copies src to dst, which must not exist yet (exclusive create),
// and flushes it to disk. A failed copy leaves nothing behind.
func CopyNew(src, dst string) (err error) {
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

// WriteNew writes data to dst, which must not exist yet: to a temp file
// beside it first, flushed, then moved into place without replacing
// anything. A reader never sees half a file, and a taken name fails with
// an error matching fs.ErrExist.
func WriteNew(dst string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".legaj-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // a no-op once moved
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return MoveNoReplace(tmp.Name(), dst)
}
