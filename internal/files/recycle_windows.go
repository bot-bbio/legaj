package files

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// HasRecycleBin reports whether deleting a file at path can be undone
// from the Recycle Bin: only on a fixed NTFS or ReFS drive, and not in
// Google Drive's folders. Network shares, USB sticks, memory cards and
// Google Drive's drive have none, so a delete there would be permanent.
// When unsure it says no: the user is asked rather than a file lost.
func HasRecycleBin(path string) bool {
	vol := filepath.VolumeName(path)
	if len(vol) != 2 || vol[1] != ':' { // a network share, or no drive letter
		return false
	}
	root, err := windows.UTF16PtrFromString(vol + `\`)
	if err != nil {
		return false
	}
	var label, fsName [windows.MAX_PATH + 1]uint16
	if windows.GetVolumeInformation(root, &label[0], uint32(len(label)), nil, nil, nil, &fsName[0], uint32(len(fsName))) != nil {
		return false
	}
	return binOn(windows.GetDriveType(root), windows.UTF16ToString(fsName[:]), windows.UTF16ToString(label[:]), path)
}

// binOn is HasRecycleBin's rule, given what Windows said of the drive.
func binOn(driveType uint32, fsName, label, path string) bool {
	if driveType != windows.DRIVE_FIXED || strings.EqualFold(label, "Google Drive") || SyncedBy(path) == "Google Drive" {
		return false
	}
	return strings.EqualFold(fsName, "NTFS") || strings.EqualFold(fsName, "ReFS")
}

// shFileOpStruct is SHFILEOPSTRUCTW, laid out for 64-bit Windows.
type shFileOpStruct struct {
	hwnd                  uintptr
	wFunc                 uint32
	pFrom                 *uint16
	pTo                   *uint16
	fFlags                uint16
	fAnyOperationsAborted int32
	hNameMappings         uintptr
	lpszProgressTitle     *uint16
}

const (
	sFalse             = 0x1
	foDelete           = 0x3
	fofSilent          = 0x4
	fofNoConfirmation  = 0x10
	fofAllowUndo       = 0x40
	fofNoErrorUI       = 0x400
	fofWantNukeWarning = 0x4000
)

var procSHFileOperationW = windows.NewLazySystemDLL("shell32.dll").NewProc("SHFileOperationW")

// recycle moves one file to the Recycle Bin, with no dialog. Should
// Windows find it too big for the bin, it asks the user rather than
// deleting it for good (FOF_WANTNUKEWARNING).
func recycle(path string) error {
	// SHFileOperation is a shell call: it wants COM, on one thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// S_FALSE: COM was already on for this thread, and still needs its
	// matching uninitialize. Any other failure (COM on in another mode)
	// leaves COM as it was, which the call works with.
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err == nil || err == windows.Errno(sFalse) {
		defer windows.CoUninitialize()
	}
	from, err := windows.UTF16FromString(path)
	if err != nil {
		return err
	}
	from = append(from, 0) // the list of paths ends with a second NUL
	op := shFileOpStruct{
		wFunc:  foDelete,
		pFrom:  &from[0],
		fFlags: fofAllowUndo | fofSilent | fofNoConfirmation | fofNoErrorUI | fofWantNukeWarning,
	}
	r, _, _ := procSHFileOperationW.Call(uintptr(unsafe.Pointer(&op)))
	if r != 0 {
		return fmt.Errorf("SHFileOperation: 0x%x", r)
	}
	if op.fAnyOperationsAborted != 0 {
		return fmt.Errorf("SHFileOperation: cancelled")
	}
	return nil
}
