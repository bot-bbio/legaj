package apphome

import "golang.org/x/sys/windows"

// knownDocuments asks Windows for the Documents folder, which follows a
// folder the user moved to another drive or into OneDrive. It doesn't
// create or check the folder.
func knownDocuments() (string, error) {
	return windows.KnownFolderPath(windows.FOLDERID_Documents, windows.KF_FLAG_DONT_VERIFY)
}
