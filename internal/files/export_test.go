package files

// Test hooks.

// BinOn is HasRecycleBin's rule, given what Windows said of the drive.
var BinOn = binOn

// DOSPath is dosPath.
var DOSPath = dosPath

// SetHasBin replaces the Recycle Bin check.
func (o *Ops) SetHasBin(f func(path string) bool) { o.hasBin = f }

// SetMaxEntries lowers List's cap, and returns what puts it back.
func SetMaxEntries(n int) (restore func()) {
	old := maxEntries
	maxEntries = n
	return func() { maxEntries = old }
}
