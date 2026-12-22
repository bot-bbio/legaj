package savefolder

import "github.com/bot-bbio/legaj/internal/files"

// SetList replaces how Files lists the folder (R58), and returns what puts
// files.List back.
func SetList(f func(dir string) ([]files.Entry, bool, error)) (restore func()) {
	old := list
	list = f
	return func() { list = old }
}
