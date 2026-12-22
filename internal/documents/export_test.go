package documents

// SetAfterCopy replaces what runs on each moved letter's copy before it's
// checked (R56), and returns what puts the old one back.
func SetAfterCopy(f func(path string)) (restore func()) {
	old := afterCopy
	afterCopy = f
	return func() { afterCopy = old }
}

// SetBeforeMove replaces what runs as each letter's move starts (R56), and
// returns what puts the old one back.
func SetBeforeMove(f func(id int64)) (restore func()) {
	old := beforeMove
	beforeMove = f
	return func() { beforeMove = old }
}
