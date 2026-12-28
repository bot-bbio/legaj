package pdf

import (
	_ "embed"
	"fmt"
	"strings"
	"sync"
	"unicode"

	"github.com/signintech/gopdf"
	"github.com/signintech/gopdf/fontmaker/core"

	"github.com/bot-bbio/legaj/internal/apperr"
)

// The resume prints italics, which letters never use (R104).
//
//go:embed fonts/Tinos-Italic.ttf
var italicTTF []byte

// The resume's layout, in points, measured from the user's own resume
// (PLAN item 82; none of its words are kept). Distances run down the page
// from its top edge, between baselines.
const (
	resumeMargin = 36.0 // every side: text runs from x=36 to x=576
	textRight    = pageW - resumeMargin
	textWidth    = textRight - resumeMargin

	nameSize    = 16.0
	headingSize = 12.0
	bodySize    = 11.0

	nameBaseline = 50.9 // the name's baseline, below the page top
	namePitch    = 18.4 // a name too long for one line
	contactGap   = 15.1 // the name's baseline to the contact line's
	headingGap   = 20.5 // the previous line to a section heading
	afterHeading = 20.8 // a heading to the first line under it
	pitch        = 12.6 // body lines; entries have no extra space between them
	bulletDrop   = 0.9  // a bullet's first line sits this much lower
	subGap       = 19.5 // the previous line to a sub-heading

	bulletX = 54.0 // the bullet sign
	indentX = 72.0 // bullet text, and a citation's wrapped lines

	// The rule under a section heading.
	ruleX, ruleW, ruleDrop, ruleH = 34.56, 542.98, 3.76, 0.48
	// The line under a sub-heading.
	underDrop, underH = 1.17, 1.08
	// The least space between a split line's two sides.
	splitGap = 11.0

	contactSep = " | "
	bulletSign = "•"
)

// Face is one of the resume's three type faces.
type Face int

const (
	FaceRegular Face = iota
	FaceBold
	FaceItalic
)

var faceFamily = [...]string{FaceRegular: "Tinos", FaceBold: "Tinos-Bold", FaceItalic: "Tinos-Italic"}

// Run is text in one face. Text is plain: nothing in it is markup.
type Run struct {
	Text string
	Face Face
}

// LineKind is how a resume line is set.
type LineKind int

const (
	// LineText wraps at the margins.
	LineText LineKind = iota
	// LineSplit has Runs on the left and Right right-aligned: an employer
	// and its place, a title and its dates.
	LineSplit
	// LineHanging starts at the margin and wraps half an inch in: a citation.
	LineHanging
	// LineBullet is a bullet point.
	LineBullet
	// LineSub is a bold, underlined sub-heading inside a section.
	LineSub
)

// ResumeLine is one line of an entry, which may wrap onto more.
type ResumeLine struct {
	Kind  LineKind
	Runs  []Run
	Right Run // LineSplit only
}

// ResumeEntry is one job, school, project or the like.
type ResumeEntry struct {
	Lines []ResumeLine
}

// ResumeSection is a headed part of the resume.
type ResumeSection struct {
	Title   string // printed in capitals
	Entries []ResumeEntry
}

// Resume is a resume's content, in order. Empty sections are the caller's
// to leave out.
type Resume struct {
	Name     string
	Contact  []string // joined by " | ", wrapped between items
	Sections []ResumeSection
}

// mark is a piece of a row: text, or a filled rectangle when text is "".
type mark struct {
	text    string
	face    Face
	size, x float64
	// A rectangle, its top this far below the baseline.
	drop, w, h float64
}

// row is one printed line.
type row struct {
	gap   float64 // below the previous row's baseline on the same page
	first float64 // the baseline when the row starts a page, if not the top margin
	size  float64 // the largest type on the row
	keep  bool    // the page never ends after this row
	marks []mark
}

// seg is text in one face within a line.
type seg struct {
	face Face
	text string
}

// metrics are Tinos's ascent and descent, per point of type size: the
// font's own line metrics, which Word sets lines by, so a page's first
// line sits where the reference's would.
var metrics = sync.OnceValues(func() ([2]float64, error) {
	var p core.TTFParser
	if err := p.ParseFontData(regularTTF); err != nil {
		return [2]float64{}, err
	}
	em := float64(p.UnitsPerEm())
	return [2]float64{float64(p.Ascender()) / em, -float64(p.Descender()) / em}, nil
})

// resumeDoc builds the resume's pages.
type resumeDoc struct {
	gp      *gopdf.GoPdf
	face    Face
	size    float64
	fontSet bool
}

func newResumeDoc() (*resumeDoc, error) {
	gp := &gopdf.GoPdf{}
	gp.Start(gopdf.Config{PageSize: *gopdf.PageSizeLetter})
	gp.SetInfo(gopdf.PdfInfo{Creator: "LeGaJ", Producer: "LeGaJ"})
	for f, data := range [][]byte{regularTTF, boldTTF, italicTTF} {
		if err := gp.AddTTFFontData(faceFamily[f], data); err != nil {
			return nil, fmt.Errorf("pdf: load %s: %w", faceFamily[f], err)
		}
	}
	return &resumeDoc{gp: gp}, nil
}

func (d *resumeDoc) font(f Face, size float64) error {
	if d.fontSet && d.face == f && d.size == size {
		return nil
	}
	if err := d.gp.SetFont(faceFamily[f], "", size); err != nil {
		return err
	}
	d.face, d.size, d.fontSet = f, size, true
	return nil
}

func (d *resumeDoc) width(f Face, size float64, s string) (float64, error) {
	if err := d.font(f, size); err != nil {
		return 0, err
	}
	return d.gp.MeasureTextWidth(s)
}

// segsWidth is the width of a line's pieces set side by side.
func (d *resumeDoc) segsWidth(segs []seg, size float64) (float64, error) {
	total := 0.0
	for _, s := range segs {
		w, err := d.width(s.face, size, s.text)
		if err != nil {
			return 0, err
		}
		total += w
	}
	return total, nil
}

// words splits runs at whitespace. A word can change face partway, as
// "Science," with a regular comma after an italic degree.
func words(runs []Run) [][]seg {
	var out [][]seg
	var cur []seg
	for _, run := range runs {
		for _, r := range run.Text {
			if unicode.IsSpace(r) {
				if len(cur) > 0 {
					out = append(out, cur)
					cur = nil
				}
				continue
			}
			cur = appendText(cur, run.Face, string(r))
		}
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

// appendText adds text to segs, joining it to the last piece in the same face.
func appendText(segs []seg, f Face, text string) []seg {
	if n := len(segs); n > 0 && segs[n-1].face == f {
		segs[n-1].text += text
		return segs
	}
	return append(segs, seg{face: f, text: text})
}

// wrap breaks words into lines no wider than widths(i) for line i, greedily,
// at spaces. A word wider than a whole line (a long URL) is broken between
// characters. The space between two words takes the first one's last face.
func (d *resumeDoc) wrap(ws [][]seg, size float64, widths func(line int) float64) ([][]seg, error) {
	var lines [][]seg
	var line []seg
	for _, w := range ws {
		candidate := append([]seg(nil), line...)
		if len(candidate) > 0 {
			candidate = appendText(candidate, candidate[len(candidate)-1].face, " ")
		}
		for _, s := range w {
			candidate = appendText(candidate, s.face, s.text)
		}
		cw, err := d.segsWidth(candidate, size)
		if err != nil {
			return nil, err
		}
		if cw <= widths(len(lines)) {
			line = candidate
			continue
		}
		if len(line) > 0 {
			lines = append(lines, line)
			line = nil
		}
		ww, err := d.segsWidth(w, size)
		if err != nil {
			return nil, err
		}
		if ww <= widths(len(lines)) {
			line = append([]seg(nil), w...)
			continue
		}
		// Too long for any line: break it between characters.
		for _, s := range w {
			for _, r := range s.text {
				next := appendText(append([]seg(nil), line...), s.face, string(r))
				nw, err := d.segsWidth(next, size)
				if err != nil {
					return nil, err
				}
				if nw > widths(len(lines)) && len(line) > 0 {
					lines = append(lines, line)
					next = []seg{{face: s.face, text: string(r)}}
				}
				line = next
			}
		}
	}
	if len(line) > 0 {
		lines = append(lines, line)
	}
	return lines, nil
}

// place sets a line's pieces from x, returning the marks and where they end.
func (d *resumeDoc) place(segs []seg, size, x float64) ([]mark, float64, error) {
	var out []mark
	for _, s := range segs {
		out = append(out, mark{text: s.text, face: s.face, size: size, x: x})
		w, err := d.width(s.face, size, s.text)
		if err != nil {
			return nil, 0, err
		}
		x += w
	}
	return out, x, nil
}

// layout turns the resume into rows.
type layout struct {
	d    *resumeDoc
	rows []row
}

func (l *layout) add(r row) { l.rows = append(l.rows, r) }

// centred adds text centred on the page, wrapped, in one face.
func (l *layout) centred(runs []Run, size, firstGap, linePitch float64, keep bool) error {
	lines, err := l.d.wrap(words(runs), size, func(int) float64 { return textWidth })
	if err != nil {
		return err
	}
	for i, ln := range lines {
		w, err := l.d.segsWidth(ln, size)
		if err != nil {
			return err
		}
		marks, _, err := l.d.place(ln, size, (pageW-w)/2)
		if err != nil {
			return err
		}
		gap := linePitch
		if i == 0 {
			gap = firstGap
		}
		l.add(row{gap: gap, size: size, keep: keep, marks: marks})
	}
	return nil
}

// contact sets the contact items, joined by " | ", breaking only between items.
func (l *layout) contact(items []string, firstGap float64) error {
	var lines []string
	for _, item := range items {
		item = strings.Join(strings.Fields(item), " ")
		if item == "" {
			continue
		}
		if n := len(lines); n > 0 {
			w, err := l.d.width(FaceRegular, bodySize, lines[n-1]+contactSep+item)
			if err != nil {
				return err
			}
			if w <= textWidth {
				lines[n-1] += contactSep + item
				continue
			}
		}
		lines = append(lines, item)
	}
	for i, ln := range lines {
		gap := pitch
		if i == 0 {
			gap = firstGap
		}
		// An item wider than the page still wraps, centred.
		if err := l.centred([]Run{{Text: ln}}, bodySize, gap, pitch, false); err != nil {
			return err
		}
	}
	return nil
}

// heading adds a section heading and its rule.
func (l *layout) heading(title string) error {
	start := len(l.rows)
	if err := l.centred([]Run{{Text: strings.ToUpper(title), Face: FaceBold}}, headingSize, headingGap, headingSize*1.15, true); err != nil {
		return err
	}
	if start == len(l.rows) {
		return nil
	}
	last := &l.rows[len(l.rows)-1]
	last.marks = append(last.marks, mark{x: ruleX, drop: ruleDrop, w: ruleW, h: ruleH})
	return nil
}

// line adds one entry line, the first under its heading when underHeading.
func (l *layout) line(ln ResumeLine, underHeading bool) error {
	gap := pitch
	switch {
	case underHeading:
		gap = afterHeading
	case ln.Kind == LineSub:
		gap = subGap
	}
	switch ln.Kind {
	case LineSplit:
		return l.split(ln, gap)
	case LineHanging:
		return l.flow(ln.Runs, gap, false, func(i int) float64 {
			if i == 0 {
				return resumeMargin
			}
			return indentX
		})
	case LineBullet:
		start := len(l.rows)
		if err := l.flow(ln.Runs, gap+bulletDrop, false, func(int) float64 { return indentX }); err != nil {
			return err
		}
		if start < len(l.rows) {
			r := &l.rows[start]
			r.marks = append([]mark{{text: bulletSign, face: FaceRegular, size: bodySize, x: bulletX}}, r.marks...)
		}
		return nil
	case LineSub:
		return l.flow(ln.Runs, gap, true, func(int) float64 { return resumeMargin })
	default:
		return l.flow(ln.Runs, gap, false, func(int) float64 { return resumeMargin })
	}
}

// flow wraps runs from the left edge each line starts at. Its lines stay
// on one page together; an underlined sub-heading also stays with what
// follows it.
func (l *layout) flow(runs []Run, gap float64, underline bool, left func(line int) float64) error {
	lines, err := l.d.wrap(words(runs), bodySize, func(i int) float64 { return textRight - left(i) })
	if err != nil {
		return err
	}
	for i, ln := range lines {
		marks, end, err := l.d.place(ln, bodySize, left(i))
		if err != nil {
			return err
		}
		if underline {
			marks = append(marks, mark{x: left(i), drop: underDrop, w: end - left(i), h: underH})
		}
		g := pitch
		if i == 0 {
			g = gap
		}
		l.add(row{gap: g, size: bodySize, keep: underline || i < len(lines)-1, marks: marks})
	}
	return nil
}

// split sets the left runs with the right one aligned to the right margin
// on the first line. The left side wraps short of it; a right side too wide
// to share the line gets its own. An entry's header stays with what follows.
func (l *layout) split(ln ResumeLine, gap float64) error {
	right := strings.Join(strings.Fields(ln.Right.Text), " ")
	rw := 0.0
	if right != "" {
		w, err := l.d.width(ln.Right.Face, bodySize, right)
		if err != nil {
			return err
		}
		rw = w
	}
	shared := right != "" && textWidth-rw-splitGap >= textWidth/2
	lines, err := l.d.wrap(words(ln.Runs), bodySize, func(i int) float64 {
		if i == 0 && shared {
			return textWidth - rw - splitGap
		}
		return textWidth
	})
	if err != nil {
		return err
	}
	if len(lines) == 0 && right != "" {
		lines = [][]seg{nil}
		shared = true
	}
	for i, segs := range lines {
		marks, _, err := l.d.place(segs, bodySize, resumeMargin)
		if err != nil {
			return err
		}
		if i == 0 && shared {
			marks = append(marks, mark{text: right, face: ln.Right.Face, size: bodySize, x: textRight - rw})
		}
		g := pitch
		if i == 0 {
			g = gap
		}
		l.add(row{gap: g, size: bodySize, keep: true, marks: marks})
	}
	if right != "" && !shared {
		l.add(row{gap: pitch, size: bodySize, keep: true, marks: []mark{{text: right, face: ln.Right.Face, size: bodySize, x: textRight - rw}}})
	}
	return nil
}

// placed is a row on a page, at its baseline.
type placed struct {
	row *row
	y   float64
}

// paginate puts the rows on pages. A run of rows marked keep moves to a new
// page with the row after it rather than end a page; only a run longer
// than a whole page is broken.
func paginate(rows []row, ascent, descent float64) [][]placed {
	at := func(r *row, top bool, prev float64) float64 {
		switch {
		case top && r.first > 0:
			return r.first
		case top:
			return resumeMargin + ascent*r.size
		}
		return prev + r.gap
	}
	fits := func(r *row, y float64) bool { return y+descent*r.size <= pageH-resumeMargin }

	pages := [][]placed{nil}
	prev := 0.0
	for i := 0; i < len(rows); {
		end := i
		for end < len(rows)-1 && rows[end].keep {
			end++
		}
		cur := len(pages) - 1
		y, ok := prev, true
		for k := i; k <= end; k++ {
			y = at(&rows[k], k == i && len(pages[cur]) == 0, y)
			if !fits(&rows[k], y) {
				ok = false
				break
			}
		}
		if !ok && len(pages[cur]) > 0 {
			pages = append(pages, nil)
			continue
		}
		// It fits, or no page could hold it whole: set it row by row.
		for k := i; k <= end; k++ {
			cur = len(pages) - 1
			top := len(pages[cur]) == 0
			y := at(&rows[k], top, prev)
			if !top && !fits(&rows[k], y) {
				pages = append(pages, nil)
				cur++
				y = at(&rows[k], true, prev)
			}
			pages[cur] = append(pages[cur], placed{row: &rows[k], y: y})
			prev = y
		}
		i = end + 1
	}
	return pages
}

// RenderResume lays the resume out on as many Letter pages as it needs and
// returns the PDF. The same resume always gives the same bytes: no clock,
// no AI. A character the fonts can't print is refused, named.
func RenderResume(r Resume) ([]byte, error) {
	if err := checkResumePrintable(r); err != nil {
		return nil, err
	}
	m, err := metrics()
	if err != nil {
		return nil, apperr.Wrap(err, apperr.CodeInternal, apperr.GenericMessage)
	}
	d, err := newResumeDoc()
	if err != nil {
		return nil, apperr.Wrap(err, apperr.CodeInternal, apperr.GenericMessage)
	}
	l := &layout{d: d}
	if err := l.build(r); err != nil {
		return nil, apperr.Wrap(err, apperr.CodeInternal, "LeGaJ couldn't lay out the resume.")
	}
	for _, page := range paginate(l.rows, m[0], m[1]) {
		d.gp.AddPage()
		d.fontSet = false
		for _, p := range page {
			for _, mk := range p.row.marks {
				if mk.text == "" {
					d.gp.RectFromUpperLeftWithStyle(mk.x, p.y+mk.drop, mk.w, mk.h, "F")
					continue
				}
				if err := d.font(mk.face, mk.size); err != nil {
					return nil, apperr.Wrap(err, apperr.CodeInternal, "LeGaJ couldn't draw the resume.")
				}
				d.gp.SetXY(mk.x, p.y)
				if err := d.gp.Text(mk.text); err != nil {
					return nil, apperr.Wrap(err, apperr.CodeInternal, "LeGaJ couldn't draw the resume.")
				}
			}
		}
	}
	data, err := d.gp.GetBytesPdfReturnErr()
	if err != nil {
		return nil, apperr.Wrap(err, apperr.CodeInternal, "LeGaJ couldn't write the PDF.")
	}
	return data, nil
}

// build lays out the header, then each section in order.
func (l *layout) build(r Resume) error {
	contactGapNow := contactGap
	if name := strings.TrimSpace(r.Name); name != "" {
		start := len(l.rows)
		if err := l.centred([]Run{{Text: name, Face: FaceBold}}, nameSize, 0, namePitch, false); err != nil {
			return err
		}
		l.rows[start].first = nameBaseline
	} else {
		contactGapNow = 0
	}
	if err := l.contact(r.Contact, contactGapNow); err != nil {
		return err
	}
	for _, s := range r.Sections {
		if err := l.heading(s.Title); err != nil {
			return err
		}
		first := true
		for _, e := range s.Entries {
			for _, ln := range e.Lines {
				if err := l.line(ln, first); err != nil {
					return err
				}
				first = false
			}
		}
	}
	return nil
}

// checkResumePrintable refuses a resume with characters the fonts can't
// draw, naming them, as letters do (R24).
func checkResumePrintable(r Resume) error {
	cov, err := resumeCoverage()
	if err != nil {
		return apperr.Wrap(err, apperr.CodeInternal, apperr.GenericMessage)
	}
	texts := append([]string{r.Name, contactSep, bulletSign}, r.Contact...)
	for _, s := range r.Sections {
		texts = append(texts, strings.ToUpper(s.Title))
		for _, e := range s.Entries {
			for _, ln := range e.Lines {
				for _, run := range ln.Runs {
					texts = append(texts, run.Text)
				}
				texts = append(texts, ln.Right.Text)
			}
		}
	}
	bad := missing(cov, texts)
	if len(bad) == 0 {
		return nil
	}
	return apperr.New(apperr.CodeInvalid, fmt.Sprintf(
		"Your profile has characters LeGaJ's PDF font can't print: %s. Replace them and try again.", named(bad)))
}
