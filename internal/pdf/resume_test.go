package pdf_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	readpdf "github.com/ledongthuc/pdf"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/pdf"
)

// A made-up candidate: the reference resume and its words never enter the
// repo (R104, D105).
func job(company, place, title, dates string, bullets ...string) pdf.ResumeEntry {
	e := pdf.ResumeEntry{Lines: []pdf.ResumeLine{
		{Kind: pdf.LineSplit, Runs: []pdf.Run{{Text: company, Face: pdf.FaceBold}}, Right: pdf.Run{Text: place, Face: pdf.FaceBold}},
		{Kind: pdf.LineSplit, Runs: []pdf.Run{{Text: title, Face: pdf.FaceItalic}}, Right: pdf.Run{Text: dates, Face: pdf.FaceItalic}},
	}}
	for _, b := range bullets {
		e.Lines = append(e.Lines, pdf.ResumeLine{Kind: pdf.LineBullet, Runs: []pdf.Run{{Text: b}}})
	}
	return e
}

func sampleResume(bullets int) pdf.Resume {
	var many []string
	for i := 1; i <= bullets; i++ {
		many = append(many, fmt.Sprintf("Point %02d: reconciled the quarterly ledger for the northern and southern depots each month, and cut the close from five days to three.", i))
	}
	return pdf.Resume{
		Name:    "Ada Quill",
		Contact: []string{"(555) 010-0199", "ada.quill@example.com", "Springfield, IL", "linkedin.com/in/adaquill"},
		Sections: []pdf.ResumeSection{
			{Title: "Professional Experience", Entries: []pdf.ResumeEntry{
				job("Northwind Traders", "Riverside, IL", "Senior Analyst", "September 2023 – Present", many...),
				job("Contoso Ltd", "Shelbyville, IL", "Analyst", "June 2019 – August 2023", "Built the weekly stock report.", "Trained four new hires."),
			}},
			{Title: "Education and Research", Entries: []pdf.ResumeEntry{
				{Lines: []pdf.ResumeLine{
					{Kind: pdf.LineSplit, Runs: []pdf.Run{{Text: "Springfield State University", Face: pdf.FaceBold}}, Right: pdf.Run{Text: "May 2019", Face: pdf.FaceItalic}},
					{Kind: pdf.LineText, Runs: []pdf.Run{{Text: "Bachelor of Science", Face: pdf.FaceItalic}, {Text: ", "}, {Text: "Economics", Face: pdf.FaceItalic}}},
				}},
				{Lines: []pdf.ResumeLine{
					{Kind: pdf.LineSub, Runs: []pdf.Run{{Text: "Research", Face: pdf.FaceBold}}},
					{Kind: pdf.LineHanging, Runs: []pdf.Run{{Text: "Depot demand study.", Face: pdf.FaceBold}, {Text: " A two-year look at how weather moves orders across the region's depots, with a forecast the planners still use, presented to the regional board."}}},
				}},
			}},
		},
	}
}

type page struct {
	text  []readpdf.Text
	rects []readpdf.Rect
}

func pages(t *testing.T, data []byte) []page {
	t.Helper()
	r, err := readpdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("not a readable PDF: %v", err)
	}
	var out []page
	for i := 1; i <= r.NumPage(); i++ {
		c := r.Page(i).Content()
		out = append(out, page{text: c.Text, rects: c.Rect})
	}
	return out
}

func allText(t *testing.T, data []byte) string {
	t.Helper()
	r, err := readpdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("not a readable PDF: %v", err)
	}
	tr, err := r.GetPlainText()
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(tr)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// span is a piece of text found on a page: where it starts and ends, its
// baseline, and the size and font of its first glyph.
type span struct {
	x0, x1, y, size float64
	font            string
}

// faceOf reads a face back from a font's name.
func faceOf(font string) pdf.Face {
	switch {
	case strings.Contains(font, "Italic"):
		return pdf.FaceItalic
	case strings.Contains(font, "Bold"):
		return pdf.FaceBold
	}
	return pdf.FaceRegular
}

// width measures text as the resume sets it. The reader can't: it gives
// every glyph of a string the string's start and no width.
func width(t *testing.T, font string, size float64, s string) float64 {
	t.Helper()
	w, err := pdf.TextWidth(faceOf(font), size, s)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// find locates s on one line of the page, glyphs being joined in order. Its
// end is measured in its first glyph's face.
func find(t *testing.T, p page, s string) span {
	t.Helper()
	for i := range p.text {
		var b strings.Builder
		for j := i; j < len(p.text) && p.text[j].Y == p.text[i].Y; j++ {
			b.WriteString(p.text[j].S)
			if b.String() == s {
				first := p.text[i]
				return span{x0: first.X, x1: first.X + width(t, first.Font, first.FontSize, s), y: first.Y, size: first.FontSize, font: first.Font}
			}
			if !strings.HasPrefix(s, b.String()) {
				break
			}
		}
	}
	t.Fatalf("%q isn't on the page", s)
	return span{}
}

// str is one string as it was drawn: its glyphs share a start, a font and a size.
type str struct {
	x, y, size float64
	font, s    string
}

// strs joins the page's glyphs back into strings. The reader ends each
// string with a U+FFFD that isn't in the PDF (its content shows only the
// drawn glyphs), so that is dropped.
func strs(p page) []str {
	var out []str
	for _, g := range p.text {
		if g.S == "\uFFFD" {
			continue
		}
		if n := len(out); n > 0 && out[n-1].x == g.X && out[n-1].y == g.Y && out[n-1].font == g.Font && out[n-1].size == g.FontSize {
			out[n-1].s += g.S
			continue
		}
		out = append(out, str{x: g.X, y: g.Y, size: g.FontSize, font: g.Font, s: g.S})
	}
	return out
}

// lineStart is where the text on the line at baseline y starts.
func lineStart(t *testing.T, p page, y float64) float64 {
	t.Helper()
	start := math.Inf(1)
	for _, s := range strs(p) {
		if near(s.y, y, 0.3) {
			start = math.Min(start, s.x)
		}
	}
	if math.IsInf(start, 1) {
		t.Fatalf("no line at y=%.1f", y)
	}
	return start
}

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

// tinosOnly sets the resume in LeGaJ's own Tinos for one test, whatever
// fonts the machine has (D137), so the measurements don't depend on it.
func tinosOnly(t *testing.T) { pdf.UseFontDir(t, t.TempDir()) }

// timesStandIn is a fonts folder holding LeGaJ's Tinos under Times New
// Roman's file names, less skip: Windows' Fonts folder, in a test.
func timesStandIn(t *testing.T, skip string) string {
	t.Helper()
	dir := t.TempDir()
	for file, src := range map[string]string{"times.ttf": "Tinos-Regular.ttf", "timesbd.ttf": "Tinos-Bold.ttf", "timesi.ttf": "Tinos-Italic.ttf"} {
		if file == skip {
			continue
		}
		data, err := os.ReadFile(filepath.Join("fonts", src))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, file), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// setFsType rewrites a font file's embedding permissions (OS/2 fsType).
func setFsType(t *testing.T, path string, fsType uint16) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	n := int(binary.BigEndian.Uint16(data[4:6]))
	for i := 0; i < n; i++ {
		rec := data[12+16*i:]
		if string(rec[:4]) == "OS/2" {
			off := binary.BigEndian.Uint32(rec[8:12])
			binary.BigEndian.PutUint16(data[off+8:], fsType)
			if err := os.WriteFile(path, data, 0o600); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatal("no OS/2 table")
}

// fontsUsed lists the fonts a PDF's text is drawn in.
func fontsUsed(t *testing.T, data []byte) []string {
	t.Helper()
	seen := map[string]bool{}
	var out []string
	for _, p := range pages(t, data) {
		for _, g := range p.text {
			if !seen[g.Font] {
				seen[g.Font] = true
				out = append(out, g.Font)
			}
		}
	}
	return out
}

// setIn reports whether the PDF is set in Times New Roman's three faces
// alone, or in Tinos's alone; anything else fails the test.
func setIn(t *testing.T, data []byte) string {
	t.Helper()
	fonts := fontsUsed(t, data)
	has := func(names ...string) bool {
		for _, want := range names {
			found := false
			for _, f := range fonts {
				found = found || strings.HasSuffix(f, want)
			}
			if !found {
				return false
			}
		}
		return len(fonts) == len(names)
	}
	switch {
	case has("TimesNewRomanPSMT", "TimesNewRomanPS-BoldMT", "TimesNewRomanPS-ItalicMT"):
		return "Times New Roman"
	case has("Tinos", "Tinos-Bold", "Tinos-Italic"):
		return "Tinos"
	}
	t.Fatalf("set in %v: neither Times New Roman's three faces nor Tinos's", fonts)
	return ""
}

// TestD137_SetInTimesNewRomanWhenWindowsHasIt: the reference resume's font,
// read from Windows' Fonts folder, named as Word names it.
func TestD137_SetInTimesNewRomanWhenWindowsHasIt(t *testing.T) {
	pdf.UseFontDir(t, timesStandIn(t, ""))
	data, err := pdf.RenderResume(sampleResume(2))
	if err != nil {
		t.Fatal(err)
	}
	if got := setIn(t, data); got != "Times New Roman" {
		t.Fatalf("set in %s, want Times New Roman", got)
	}
}

// TestD137_ReadsWindowsOwnFontsFolder: by default the fonts come from
// %WINDIR%\Fonts.
func TestD137_ReadsWindowsOwnFontsFolder(t *testing.T) {
	if _, err := os.Stat(filepath.Join(os.Getenv("WINDIR"), "Fonts", "timesi.ttf")); err != nil {
		t.Skip("this machine has no Times New Roman")
	}
	data, err := pdf.RenderResume(sampleResume(2))
	if err != nil {
		t.Fatal(err)
	}
	if got := setIn(t, data); got != "Times New Roman" {
		t.Fatalf("set in %s, want Windows' Times New Roman", got)
	}
}

// TestD137_TinosWhenAFaceIsMissing: all three faces or none, so a resume is
// never set in two fonts.
func TestD137_TinosWhenAFaceIsMissing(t *testing.T) {
	for _, gone := range []string{"times.ttf", "timesbd.ttf", "timesi.ttf"} {
		pdf.UseFontDir(t, timesStandIn(t, gone))
		data, err := pdf.RenderResume(sampleResume(2))
		if err != nil {
			t.Fatal(err)
		}
		if got := setIn(t, data); got != "Tinos" {
			t.Errorf("without %s: set in %s, want Tinos", gone, got)
		}
	}
}

// TestD137_TinosWhenAFaceForbidsEmbedding: a face whose licence bars it
// from a document (restricted), from a subset or from outlines stays out.
func TestD137_TinosWhenAFaceForbidsEmbedding(t *testing.T) {
	for _, c := range []struct {
		fsType uint16
		want   string
	}{
		{0x0000, "Times New Roman"}, // installable
		{0x0004, "Times New Roman"}, // preview and print
		{0x0008, "Times New Roman"}, // editable: Windows' own
		{0x0006, "Times New Roman"}, // restricted, but print allowed too
		{0x0002, "Tinos"},           // restricted licence
		{0x0108, "Tinos"},           // no subsetting
		{0x0208, "Tinos"},           // bitmaps only
	} {
		dir := timesStandIn(t, "")
		setFsType(t, filepath.Join(dir, "timesbd.ttf"), c.fsType)
		pdf.UseFontDir(t, dir)
		data, err := pdf.RenderResume(sampleResume(2))
		if err != nil {
			t.Fatal(err)
		}
		if got := setIn(t, data); got != c.want {
			t.Errorf("fsType %#04x: set in %s, want %s", c.fsType, got, c.want)
		}
	}
}

// TestD137_TinosWhenAFaceIsntAFont: a damaged or stray file is passed over.
func TestD137_TinosWhenAFaceIsntAFont(t *testing.T) {
	for name, garble := range map[string]func([]byte) []byte{
		"not a font": func([]byte) []byte { return bytes.Repeat([]byte("not a font "), 400) },
		"cut short":  func(b []byte) []byte { return b[:len(b)/3] },
		"empty":      func([]byte) []byte { return nil },
	} {
		dir := timesStandIn(t, "")
		path := filepath.Join(dir, "timesi.ttf")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, garble(data), 0o600); err != nil {
			t.Fatal(err)
		}
		pdf.UseFontDir(t, dir)
		out, err := pdf.RenderResume(sampleResume(2))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := setIn(t, out); got != "Tinos" {
			t.Errorf("%s: set in %s, want Tinos", name, got)
		}
	}
}

// TestR104_LayoutFollowsTheReference pins the measurements read from the
// author's own resume (PLAN item 82): Letter paper, half-inch margins, the
// name and headings centred, right-aligned places and dates, the rule under
// each heading, bullets at 0.75 in with their text at 1 in.
func TestR104_LayoutFollowsTheReference(t *testing.T) {
	tinosOnly(t)
	data, err := pdf.RenderResume(sampleResume(2))
	if err != nil {
		t.Fatal(err)
	}
	ps := pages(t, data)
	if len(ps) != 1 {
		t.Fatalf("%d pages, want 1", len(ps))
	}
	p := ps[0]
	check := func(what string, got span, size, y, x0, x1 float64, font string) {
		t.Helper()
		if !near(got.size, size, 0.05) {
			t.Errorf("%s: size %.2f, want %.2f", what, got.size, size)
		}
		if !near(got.y, y, 0.3) {
			t.Errorf("%s: baseline %.2f, want %.2f", what, got.y, y)
		}
		if x0 >= 0 && !near(got.x0, x0, 0.3) {
			t.Errorf("%s: starts at x=%.2f, want %.2f", what, got.x0, x0)
		}
		if x1 >= 0 && !near(got.x1, x1, 0.3) {
			t.Errorf("%s: ends at x=%.2f, want %.2f", what, got.x1, x1)
		}
		if !strings.Contains(got.font, font) {
			t.Errorf("%s: font %q, want %s", what, got.font, font)
		}
	}
	centred := func(what string, got span) {
		t.Helper()
		if mid := (got.x0 + got.x1) / 2; !near(mid, 306, 0.5) {
			t.Errorf("%s: centred on x=%.2f, want 306", what, mid)
		}
	}

	name := find(t, p, "Ada Quill")
	check("name", name, 16, 741.1, -1, -1, "Bold")
	centred("name", name)
	contact := find(t, p, "(555) 010-0199 | ada.quill@example.com | Springfield, IL | linkedin.com/in/adaquill")
	check("contact", contact, 11, 726.0, -1, -1, "Tinos")
	centred("contact", contact)
	heading := find(t, p, "PROFESSIONAL EXPERIENCE")
	check("heading", heading, 12, 705.5, -1, -1, "Bold")
	centred("heading", heading)
	check("employer", find(t, p, "Northwind Traders"), 11, 684.7, 36, -1, "Bold")
	check("location", find(t, p, "Riverside, IL"), 11, 684.7, -1, 576, "Bold")
	check("title", find(t, p, "Senior Analyst"), 11, 672.1, 36, -1, "Italic")
	check("dates", find(t, p, "September 2023 – Present"), 11, 672.1, -1, 576, "Italic")
	check("bullet", find(t, p, "•"), 11, 658.6, 54, -1, "Tinos")
	check("bullet text", find(t, p, "Point 01:"), 11, 658.6, 72, -1, "Tinos")
	if x := lineStart(t, p, 646.0); !near(x, 72, 0.3) {
		t.Errorf("the bullet's wrapped line starts at x=%.2f, want 72", x)
	}
	check("second bullet", find(t, p, "Point 02:"), 11, 632.5, 72, -1, "Tinos")

	// The rule under each heading: 0.48 pt, full width, 3.76 pt under the baseline.
	rules := 0
	for _, r := range p.rects {
		if near(r.Max.Y-r.Min.Y, 0.48, 0.02) && near(r.Min.X, 34.56, 0.1) && near(r.Max.X, 577.54, 0.1) {
			rules++
			if rules == 1 && !near(r.Max.Y, 705.5-3.76, 0.1) {
				t.Errorf("the first rule's top is at %.2f, want %.2f", r.Max.Y, 705.5-3.76)
			}
		}
	}
	if rules != 2 {
		t.Errorf("%d rules under headings, want 2", rules)
	}

	// The sub-heading is bold and underlined, its citation hangs half an inch.
	sub := find(t, p, "Research")
	underlined := false
	for _, r := range p.rects {
		if near(r.Max.Y-r.Min.Y, 1.08, 0.02) && near(r.Min.X, 36, 0.1) && near(r.Max.X, sub.x1, 0.3) && near(r.Max.Y, sub.y-1.17, 0.1) {
			underlined = true
		}
	}
	if !underlined || !strings.Contains(sub.font, "Bold") {
		t.Errorf("the sub-heading isn't bold and underlined: %+v", sub)
	}
	lead := find(t, p, "Depot demand study.")
	if !near(lead.x0, 36, 0.3) || !strings.Contains(lead.font, "Bold") {
		t.Errorf("the citation's lead: %+v", lead)
	}
	if x := lineStart(t, p, lead.y-12.6); !near(x, 72, 0.3) {
		t.Errorf("the citation's second line starts at x=%.2f, want 72 (a hanging indent)", x)
	}
}

// filler is the sample with n more one-line entries, to fill the page a
// line at a time.
func filler(n int) pdf.Resume { return fillerWith(0, n) }

// fillerWith puts b short bullets before the n lines. A bullet sits 0.9 pt
// lower than a line, so b moves where the lines fall by 0.9 pt steps.
func fillerWith(b, n int) pdf.Resume {
	r := sampleResume(2)
	var entries []pdf.ResumeEntry
	for i := 1; i <= b; i++ {
		entries = append(entries, pdf.ResumeEntry{Lines: []pdf.ResumeLine{{Kind: pdf.LineBullet, Runs: []pdf.Run{{Text: fmt.Sprintf("Prize %02d", i)}}}}})
	}
	for i := 1; i <= n; i++ {
		entries = append(entries, pdf.ResumeEntry{Lines: []pdf.ResumeLine{{Kind: pdf.LineText, Runs: []pdf.Run{{Text: fmt.Sprintf("Award %02d", i)}}}}})
	}
	r.Sections = append(r.Sections, pdf.ResumeSection{Title: "Awards", Entries: entries})
	return r
}

// fullPage is the most filler lines that still fit on one page.
func fullPage(t *testing.T) int { return fullPageWith(t, 0) }

// fullPageWith is the most lines that fit after b bullets.
func fullPageWith(t *testing.T, b int) int {
	t.Helper()
	for n := 0; n < 80; n++ {
		if _, err := pdf.RenderResume(fillerWith(b, n+1)); err != nil {
			return n
		}
	}
	t.Fatal("80 more lines still fit on one page")
	return 0
}

// TestD137_ExactlyOnePagePrints: a resume that fills the page prints on one
// page, inside the margins, its last line just above the bottom margin.
func TestD137_ExactlyOnePagePrints(t *testing.T) {
	tinosOnly(t)
	n := fullPage(t)
	r := filler(n)
	data, err := pdf.RenderResume(r)
	if err != nil {
		t.Fatal(err)
	}
	ps := pages(t, data)
	if len(ps) != 1 {
		t.Fatalf("%d pages, want 1", len(ps))
	}
	got := squash(allText(t, data))
	for _, s := range r.Sections {
		for _, e := range s.Entries {
			for _, l := range e.Lines {
				for _, run := range append(l.Runs, l.Right) {
					if !strings.Contains(got, squash(run.Text)) {
						t.Errorf("%q was dropped", run.Text)
					}
				}
			}
		}
	}
	for _, s := range strs(ps[0]) {
		if end := s.x + width(t, s.font, s.size, s.s); s.x < 35.5 || end > 576.5 {
			t.Errorf("%q at x=%.1f..%.1f, outside the margins", s.s, s.x, end)
		}
	}
	last := find(t, ps[0], fmt.Sprintf("Award %02d", n))
	if bottom := last.y - 0.216*11; bottom < 36-0.05 || bottom >= 36+12.6 {
		t.Errorf("the last line's bottom is at y=%.2f, want within a line above the 36 pt margin", bottom)
	}
}

// TestD137_ThePageFillsToTheBottomMargin: wherever the lines fall, the page
// takes lines down to the 36 pt margin and no further: the last line's
// bottom is within a line of it, for each 0.9 pt step across a line.
func TestD137_ThePageFillsToTheBottomMargin(t *testing.T) {
	tinosOnly(t)
	for b := 0; b <= 14; b++ {
		n := fullPageWith(t, b)
		data, err := pdf.RenderResume(fillerWith(b, n))
		if err != nil {
			t.Fatal(err)
		}
		p := pages(t, data)[0]
		lowest := math.Inf(1)
		for _, s := range strs(p) {
			lowest = math.Min(lowest, s.y)
		}
		if bottom := lowest - 0.216*11; bottom < 36-0.05 || bottom >= 36+12.6 {
			t.Errorf("%d bullets, %d lines: the last line's bottom is at y=%.2f, want within a line above the 36 pt margin", b, n, bottom)
		}
	}
}

// TestD137_RefusedPastOnePageSaysHowMuch: one page is a hard cap. A resume
// past it isn't printed, and the message says by about how many lines.
func TestD137_RefusedPastOnePageSaysHowMuch(t *testing.T) {
	tinosOnly(t)
	n := fullPage(t)
	for _, c := range []struct {
		more int
		want string
	}{
		{1, "Your resume runs about 1 line past one page."},
		{3, "Your resume runs about 3 lines past one page."},
	} {
		data, err := pdf.RenderResume(filler(n + c.more))
		if apperr.CodeOf(err) != apperr.CodeInvalid || !strings.HasPrefix(apperr.UserMessage(err), c.want) || data != nil {
			t.Errorf("%d lines over: err = %v, %d bytes; want %q", c.more, err, len(data), c.want)
		}
		if msg := apperr.UserMessage(err); !strings.Contains(msg, "Arrange sections") {
			t.Errorf("the message doesn't say how to fit it: %q", msg)
		}
	}
	if _, err := pdf.RenderResume(sampleResume(60)); apperr.CodeOf(err) != apperr.CodeInvalid {
		t.Errorf("60 bullets: err = %v, want refused", err)
	}
}

// TestR104_SameProfileSamePDF: no AI and no clock, so the same input gives
// the same bytes.
func TestR104_SameProfileSamePDF(t *testing.T) {
	tinosOnly(t)
	a, err := pdf.RenderResume(sampleResume(5))
	if err != nil {
		t.Fatal(err)
	}
	b, err := pdf.RenderResume(sampleResume(5))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("the same resume gave two different PDFs")
	}
}

// TestR104_CharactersTheFontCantPrintAreNamed: as for letters (R24), a
// character the font lacks is named, not silently left out.
func TestR104_CharactersTheFontCantPrintAreNamed(t *testing.T) {
	tinosOnly(t)
	r := sampleResume(1)
	r.Name = "Ada 名 Quill"
	_, err := pdf.RenderResume(r)
	if apperr.CodeOf(err) != apperr.CodeInvalid || !strings.Contains(apperr.UserMessage(err), "名") {
		t.Fatalf("err = %v, want an invalid-input error naming 名", err)
	}
}
