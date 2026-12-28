package pdf

import "testing"

// TextWidth measures text in a face as the resume sets it, for the layout
// tests: the PDF reader they use gives glyphs no width. Tinos and Times New
// Roman share their widths.
func TextWidth(f Face, size float64, s string) (float64, error) {
	d, err := newResumeDoc(tinos)
	if err != nil {
		return 0, err
	}
	return d.width(f, size, s)
}

// UseFontDir points the resume's font lookup at dir for one test.
func UseFontDir(t testing.TB, dir string) {
	t.Helper()
	old := fontDir
	fontDir = func() string { return dir }
	t.Cleanup(func() { fontDir = old })
}
