package pdf

// TextWidth measures text in a face as the resume sets it, for the layout
// tests: the PDF reader they use gives glyphs no width.
func TextWidth(f Face, size float64, s string) (float64, error) {
	d, err := newResumeDoc()
	if err != nil {
		return 0, err
	}
	return d.width(f, size, s)
}
