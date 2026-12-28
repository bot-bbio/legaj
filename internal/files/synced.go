package files

import (
	"os"
	"path/filepath"
	"strings"
)

// SyncedBy names the cloud service a folder syncs to: one under OneDrive's
// folders (the OneDrive environment variables, or a folder named OneDrive
// or "OneDrive - <organisation>"), or under Google Drive's ("My Drive",
// "Shared drives" or "Google Drive"). It does no I/O.
func SyncedBy(path string) string {
	for _, env := range []string{"OneDrive", "OneDriveConsumer", "OneDriveCommercial"} {
		if root := strings.TrimSpace(os.Getenv(env)); root != "" && filepath.IsAbs(root) && Contains(filepath.Clean(root), filepath.Clean(path)) {
			return "OneDrive"
		}
	}
	for _, part := range strings.FieldsFunc(filepath.Clean(path), func(r rune) bool { return r == '\\' || r == '/' }) {
		lower := strings.ToLower(part)
		switch {
		case lower == "onedrive" || strings.HasPrefix(lower, "onedrive - "):
			return "OneDrive"
		case lower == "my drive" || lower == "shared drives" || lower == "google drive":
			return "Google Drive"
		}
	}
	return ""
}
