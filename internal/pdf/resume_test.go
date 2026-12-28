package pdf_test

import (
	"bytes"
	"fmt"
	"io"
	"math"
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

// TestR104_LayoutFollowsTheReference pins the measurements read from the
// author's own resume (PLAN item 82): Letter paper, half-inch margins, the
// name and headings centred, right-aligned places and dates, the rule under
// each heading, bullets at 0.75 in with their text at 1 in.
func TestR104_LayoutFollowsTheReference(t *testing.T) {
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

// TestR104_FlowsOntoAPageTwoNothingDropped: a long resume continues on a
// second page with the same margins, and every line is there.
func TestR104_FlowsOntoAPageTwoNothingDropped(t *testing.T) {
	r := sampleResume(60)
	data, err := pdf.RenderResume(r)
	if err != nil {
		t.Fatal(err)
	}
	ps := pages(t, data)
	if len(ps) < 2 {
		t.Fatalf("%d page(s), want at least 2", len(ps))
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
	for i, p := range ps {
		top, bottom := 0.0, 792.0
		for _, s := range strs(p) {
			if end := s.x + width(t, s.font, s.size, s.s); s.x < 35.5 || end > 576.5 {
				t.Errorf("page %d: %q at x=%.1f..%.1f, outside the margins", i+1, s.s, s.x, end)
			}
			top, bottom = math.Max(top, s.y), math.Min(bottom, s.y)
		}
		if bottom < 36 {
			t.Errorf("page %d: text at y=%.1f, inside the bottom margin", i+1, bottom)
		}
		if i > 0 && !near(top, 792-36-0.891*11, 0.5) && !near(top, 792-36-0.891*12, 0.5) {
			t.Errorf("page %d starts at y=%.1f, not at the top margin", i+1, top)
		}
	}
}

// lines groups a page's glyphs into lines, top to bottom, keeping each
// line's size.
func lines(p page) []struct {
	y, size float64
	s       string
} {
	var out []struct {
		y, size float64
		s       string
	}
	for _, g := range p.text {
		if n := len(out); n > 0 && out[n-1].y == g.Y {
			out[n-1].s += g.S
			continue
		}
		out = append(out, struct {
			y, size float64
			s       string
		}{g.Y, g.FontSize, g.S})
	}
	return out
}

// TestR104_HeadingsAndJobHeadersStayWithTheirText: however long the list, a
// page never ends on a section heading or on a job's two header lines.
func TestR104_HeadingsAndJobHeadersStayWithTheirText(t *testing.T) {
	for n := 30; n <= 52; n++ {
		data, err := pdf.RenderResume(sampleResume(n))
		if err != nil {
			t.Fatal(err)
		}
		for i, p := range pages(t, data) {
			ls := lines(p)
			if len(ls) == 0 {
				t.Fatalf("%d bullets: page %d is empty", n, i+1)
			}
			last := ls[len(ls)-1]
			if last.size > 11.5 {
				t.Errorf("%d bullets: page %d ends on the heading %q", n, i+1, last.s)
			}
			for _, header := range []string{"Contoso Ltd", "Analyst", "Springfield State University", "Research"} {
				if strings.HasPrefix(last.s, header) {
					t.Errorf("%d bullets: page %d ends on %q, apart from what follows it", n, i+1, last.s)
				}
			}
		}
	}
}

// TestR104_SameProfileSamePDF: no AI and no clock, so the same input gives
// the same bytes.
func TestR104_SameProfileSamePDF(t *testing.T) {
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
	r := sampleResume(1)
	r.Name = "Ada 名 Quill"
	_, err := pdf.RenderResume(r)
	if apperr.CodeOf(err) != apperr.CodeInvalid || !strings.Contains(apperr.UserMessage(err), "名") {
		t.Fatalf("err = %v, want an invalid-input error naming 名", err)
	}
}
