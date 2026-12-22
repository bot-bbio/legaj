package testenv

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// Recycled finds original's entry in the user's Recycle Bin on its drive,
// the $I file that records its path and the $R file holding it, and
// removes both when the test ends. Only the test's own file is matched:
// nothing else in the Recycle Bin is read out or reported. original must
// be the file's final path (files.Resolve), as the Recycle Bin records it.
func Recycled(t testing.TB, original string) (iFile, rFile string) {
	t.Helper()
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.VolumeName(original) + `\$Recycle.Bin\` + user.User.Sid.String()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("can't read this user's Recycle Bin: %v", err)
	}
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), "$I") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		// Version 2 ($I files since Windows 10): version, size, deletion
		// time, then the path's length in UTF-16 units and the path.
		if err != nil || len(b) < 28 || binary.LittleEndian.Uint64(b) != 2 {
			continue
		}
		n := int(binary.LittleEndian.Uint32(b[24:28]))
		if len(b) < 28+2*n {
			continue
		}
		u := make([]uint16, n)
		for i := range u {
			u[i] = binary.LittleEndian.Uint16(b[28+2*i:])
		}
		if strings.EqualFold(windows.UTF16ToString(u), original) {
			iFile = filepath.Join(dir, e.Name())
			rFile = filepath.Join(dir, "$R"+strings.TrimPrefix(e.Name(), "$I"))
			t.Cleanup(func() { _ = os.Remove(rFile); _ = os.Remove(iFile) })
			return iFile, rFile
		}
	}
	return "", ""
}
