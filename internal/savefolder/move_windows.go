package savefolder

import "golang.org/x/sys/windows"

// moveNoReplace moves src to dst, across drives if need be, and fails with
// an error matching fs.ErrExist when dst exists: MoveFileEx without
// MOVEFILE_REPLACE_EXISTING, where os.Rename would replace the file.
func moveNoReplace(src, dst string) error {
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
