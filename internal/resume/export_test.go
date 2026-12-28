package resume_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode"

	readpdf "github.com/ledongthuc/pdf"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/profile"
	"github.com/bot-bbio/legaj/internal/resume"
	"github.com/bot-bbio/legaj/internal/savefolder"
	"github.com/bot-bbio/legaj/internal/settings"
	"github.com/bot-bbio/legaj/internal/store"
	"github.com/bot-bbio/legaj/internal/testenv"
)

// exporter is a resume service wired to a chosen save folder, as core wires
// it: storing a resume files the old copy in Old Docs and copies the new one
// into Resumes (R55).
type exporter struct {
	svc    *resume.Service
	folder string
	db     *store.DB
	// filingFails lets the save folder's filing fail without failing the
	// test: the core only logs it, and the export must say so itself.
	filingFails bool
}

func newExporter(t *testing.T) *exporter {
	t.Helper()
	dir := testenv.Isolate(t)
	db, st, err := store.Open(ctx, store.Options{Dir: dir})
	if err != nil || st.Kind != store.StartupReady {
		t.Fatalf("open: %v %+v", err, st)
	}
	t.Cleanup(func() { _ = db.Close() })
	bus := events.NewBus(&events.Recorder{})
	svc := resume.NewService(resume.Config{DB: db, Bus: bus, Dir: dir, Now: time.Now})
	sf := savefolder.New(savefolder.Config{DB: db, Bus: bus, DataDir: dir, Resume: svc.CurrentFile})
	got, err := sf.Choose(ctx, filepath.Join(t.TempDir(), "Job Hunt"))
	if err != nil {
		t.Fatal(err)
	}
	e := &exporter{svc: svc, folder: got.Path, db: db}
	svc.AfterStore(func(c context.Context) {
		if err := sf.NewResume(c); err != nil && !e.filingFails {
			t.Errorf("filing the resume: %v", err)
		}
	})
	return e
}

func ym(y, m int) profile.YearMonth { return profile.YearMonth{Year: y, Month: m} }

// fullProfile fills every section; nothing in it is anyone's real data. The
// tags carry words found nowhere else, so their absence shows (R92).
func fullProfile() profile.Profile {
	return profile.Profile{
		FullName: "Ada Quill", Email: "ada.quill@example.com", Phone: "(555) 010-0199", Location: "Springfield, IL",
		Headline: "Analyst", TargetRole: "Data Analyst",
		Summary:  "Four years turning depot data into forecasts planners trust.",
		LinkedIn: "https://www.linkedin.com/in/adaquill/", GitHub: "https://github.com/adaquill", Website: "https://adaquill.example",
		Links: []profile.Link{{Label: "Portfolio", URL: "https://portfolio.example/ada"}},
		Experiences: []profile.Experience{
			{Company: "Northwind Traders", Title: "Senior Analyst", Location: "Springfield, IL", Start: ym(2023, 9), Current: true,
				Bullets: []string{"Cut the monthly close by two days.", "Built the depot demand model."}, Tags: []string{"zebratagalpha"}},
			{Company: "Contoso Ltd", Title: "Analyst", Location: "Shelbyville, IL", Start: ym(2019, 6), End: ym(2023, 8),
				Bullets: []string{"Wrote the weekly stock report."}, Tags: []string{"zebratagbeta"}},
			{Company: "Fabrikam", Title: "Intern", Start: ym(2017, 0), End: ym(2018, 0)},
		},
		Education: []profile.Education{
			{School: "Springfield State University", Degree: "Bachelor of Science", Field: "Economics", Location: "Springfield, IL",
				Start: ym(2015, 9), End: ym(2019, 5), GPA: "3.8/4.0", Details: "Dean's list every term."},
			{School: "Night School", Degree: "Certificate", Start: ym(2021, 1)},
		},
		Projects: []profile.Project{
			{Name: "Depot Planner", Description: "A planning tool for depot managers.", Technologies: []string{"Go", "SQLite"},
				Link: "https://example.com/planner", Details: []string{"Used by six depots."}, Tags: []string{"zebratagdelta"}},
		},
		Research: []profile.Project{
			{Name: "Weather and orders", Description: "A two-year study of how weather moves orders.", Technologies: []string{"R"},
				Details: []string{"Presented to the regional board."}, Tags: []string{"zebrataggamma"}},
		},
		Skills:   []profile.SkillGroup{{Category: "Analysis", Items: []string{"Forecasting", "SQL"}}, {Category: "Tools", Items: []string{"Excel"}}},
		Sections: []profile.Section{{ID: "s-cert", Title: "Certifications", Items: []string{"Certified Supply Analyst"}}},
	}
}

// squash drops whitespace, so wrapping doesn't matter but order does.
func squash(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
}

// textOf reads a saved PDF's text, every page.
func textOf(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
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
	return squash(string(b))
}

func (e *exporter) export(t *testing.T, p profile.Profile, useAsCurrent bool) resume.Exported {
	t.Helper()
	return e.exportWith(t, p, settings.ResumeLayout{}, useAsCurrent)
}

// exportWith exports with section groups (R121).
func (e *exporter) exportWith(t *testing.T, p profile.Profile, l settings.ResumeLayout, useAsCurrent bool) resume.Exported {
	t.Helper()
	got, err := e.svc.Export(ctx, p, l, e.folder, useAsCurrent)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// TestR104_ExportedAgainAfterResumesWasDeleted: the same, after the user
// deleted the whole Resumes folder: it's made again (gate S, round 2).
func TestR104_ExportedAgainAfterResumesWasDeleted(t *testing.T) {
	e := newExporter(t)
	first := e.export(t, fullProfile(), true)
	if err := os.RemoveAll(filepath.Dir(first.Path)); err != nil {
		t.Fatal(err)
	}
	again := e.export(t, fullProfile(), true)
	if _, err := os.Stat(again.Path); err != nil {
		t.Fatalf("the export names %s, which isn't there: %v", again.Path, err)
	}
}

// TestR104_ExportedAgainWhenNoCopyCanBeMadeSaysSo: when the copy can't come
// back (here a file sits where the Resumes folder was), the export says so
// rather than naming a file that isn't there.
func TestR104_ExportedAgainWhenNoCopyCanBeMadeSaysSo(t *testing.T) {
	e := newExporter(t)
	first := e.export(t, fullProfile(), true)
	resumes := filepath.Dir(first.Path)
	if err := os.RemoveAll(resumes); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(resumes, []byte("not a folder"), 0o600); err != nil {
		t.Fatal(err)
	}
	e.filingFails = true
	got, err := e.svc.Export(ctx, fullProfile(), settings.ResumeLayout{}, e.folder, true)
	if apperr.CodeOf(err) != apperr.CodeStorage || !strings.Contains(apperr.UserMessage(err), "couldn't copy it into your Resumes folder") {
		t.Fatalf("Export = %+v, %v; want the Resumes refusal", got, err)
	}
}

// TestR104_ExportedAgainAfterItsCopyWasDeleted: the same resume exported
// again as the current one, after the user deleted its copy, is copied back:
// the path the export names is there (gate S, CR1).
func TestR104_ExportedAgainAfterItsCopyWasDeleted(t *testing.T) {
	e := newExporter(t)
	first := e.export(t, fullProfile(), true)
	if err := os.Remove(first.Path); err != nil {
		t.Fatal(err)
	}
	again := e.export(t, fullProfile(), true)
	if again.Path != first.Path || !again.Current {
		t.Fatalf("exported again: %+v, first %+v", again, first)
	}
	if _, err := os.Stat(again.Path); err != nil {
		t.Fatalf("the export names %s, which isn't there: %v", again.Path, err)
	}
}

func TestR104_EverySectionPrintsWhenFilled(t *testing.T) {
	e := newExporter(t)
	got := e.export(t, fullProfile(), false)
	text := textOf(t, got.Path)
	for _, want := range []string{
		"Ada Quill", "(555) 010-0199", "ada.quill@example.com", "Springfield, IL",
		"SUMMARY", "Four years turning depot data into forecasts planners trust.",
		"PROFESSIONAL EXPERIENCE", "Northwind Traders", "Senior Analyst", "September 2023 – Present",
		"Cut the monthly close by two days.", "Built the depot demand model.",
		"Contoso Ltd", "Shelbyville, IL", "June 2019 – August 2023", "Wrote the weekly stock report.",
		"Fabrikam", "Intern", "2017 – 2018",
		"EDUCATION", "Springfield State University", "May 2019", "Bachelor of Science", "Economics",
		"GPA: 3.8/4.0", "Dean's list every term.", "Night School", "Certificate", "January 2021",
		"RESEARCH", "Weather and orders", "A two-year study of how weather moves orders.", "Presented to the regional board.",
		"PROJECTS", "Depot Planner", "A planning tool for depot managers.", "Go, SQLite", "Used by six depots.",
		"SKILLS", "Analysis:", "Forecasting, SQL", "Tools:", "Excel",
		"CERTIFICATIONS", "Certified Supply Analyst",
	} {
		if !strings.Contains(text, squash(want)) {
			t.Errorf("the resume lacks %q", want)
		}
	}
	// The order follows the reference: experience, then education and
	// research (each under its own heading, ungrouped: R121).
	order := []string{"SUMMARY", "PROFESSIONALEXPERIENCE", "EDUCATION", "RESEARCH", "PROJECTS", "SKILLS", "CERTIFICATIONS"}
	last := -1
	for _, h := range order {
		i := strings.Index(text, h)
		if i < last {
			t.Errorf("%s is out of order", h)
		}
		last = i
	}
}

// TestD137_NoLinksPrint: the contact line is phone, email and place; no
// profile link prints, a project's and a study's included. A web address
// the user wrote into a text is theirs, and stays.
func TestD137_NoLinksPrint(t *testing.T) {
	e := newExporter(t)
	p := fullProfile()
	p.Research[0].Link = "https://journal.example/weather"
	p.Sections = append(p.Sections, profile.Section{Title: "Published", Items: []string{"Quill, A. (2019). Weather and orders. Retrieved from https://papers.example/quill"}})
	text := textOf(t, e.export(t, p, false).Path)
	for _, gone := range []string{"linkedin", "github", "adaquill.example", "portfolio.example", "example.com/planner", "journal.example"} {
		if strings.Contains(strings.ToLower(text), gone) {
			t.Errorf("a link printed: %q", gone)
		}
	}
	if want := squash("(555) 010-0199 | ada.quill@example.com | Springfield, IL"); !strings.Contains(text, want+"SUMMARY") {
		t.Errorf("the contact line isn't phone, email and place alone: %s", text)
	}
	if !strings.Contains(text, "papers.example/quill") {
		t.Error("an address the user wrote into an item was dropped")
	}
}

// TestD137_TooLongIsRefusedAndSavesNothing: past one page, nothing is made.
func TestD137_TooLongIsRefusedAndSavesNothing(t *testing.T) {
	e := newExporter(t)
	p := fullProfile()
	for i := 0; i < 40; i++ {
		p.Experiences[0].Bullets = append(p.Experiences[0].Bullets, "Reconciled the depot ledgers each month and kept the close on time.")
	}
	_, err := e.svc.Export(ctx, p, settings.ResumeLayout{}, e.folder, true)
	if apperr.CodeOf(err) != apperr.CodeInvalid || !strings.Contains(apperr.UserMessage(err), "past one page") {
		t.Fatalf("err = %v", err)
	}
	e.nothingCreated(t)
}

func TestR104_EmptySectionsLeftOut(t *testing.T) {
	e := newExporter(t)
	p := profile.Profile{FullName: "Ada Quill", Email: "ada.quill@example.com", Experiences: []profile.Experience{
		{Company: "Northwind Traders", Title: "Analyst", Start: ym(2020, 1), Current: true},
	}}
	text := textOf(t, e.export(t, p, false).Path)
	for _, gone := range []string{"SUMMARY", "EDUCATION", "RESEARCH", "PROJECTS", "SKILLS", "|", "GPA"} {
		if strings.Contains(text, gone) {
			t.Errorf("an empty section or field printed: %q", gone)
		}
	}
	if !strings.Contains(text, "PROFESSIONALEXPERIENCE") || !strings.Contains(text, "NorthwindTraders") {
		t.Errorf("the filled section is missing: %s", text)
	}

	// Education alone is headed EDUCATION; research alone, RESEARCH.
	p.Education = []profile.Education{{School: "Springfield State University"}}
	if text := textOf(t, e.export(t, p, false).Path); !strings.Contains(text, "EDUCATION") || strings.Contains(text, "RESEARCH") {
		t.Errorf("education alone: %s", text)
	}
	p.Education = nil
	p.Research = []profile.Project{{Name: "Weather and orders"}}
	if text := textOf(t, e.export(t, p, false).Path); !strings.Contains(text, "RESEARCH") || strings.Contains(text, "EDUCATION") {
		t.Errorf("research alone: %s", text)
	}
}

func TestR104_TagsNeverPrint(t *testing.T) {
	e := newExporter(t)
	text := textOf(t, e.export(t, fullProfile(), false).Path)
	if strings.Contains(strings.ToLower(text), "zebratag") {
		t.Fatal("a tag printed on the resume")
	}
}

func TestR104_NeverWritesOverAFile(t *testing.T) {
	e := newExporter(t)
	// A current resume exists, so exports are plain files in Resumes.
	if _, err := e.svc.Store(ctx, "cv.pdf", []byte("%PDF-1.7\nAda's own\n%%EOF\n")); err != nil {
		t.Fatal(err)
	}
	mine := filepath.Join(e.folder, "Resumes", "Ada Quill - Resume.pdf")
	if err := os.WriteFile(mine, []byte("the user's own file"), 0o600); err != nil {
		t.Fatal(err)
	}
	first := e.export(t, fullProfile(), false)
	second := e.export(t, fullProfile(), false)
	if filepath.Base(first.Path) != "Ada Quill - Resume (2).pdf" || filepath.Base(second.Path) != "Ada Quill - Resume (3).pdf" {
		t.Fatalf("saved as %q and %q", first.Path, second.Path)
	}
	if b, _ := os.ReadFile(mine); string(b) != "the user's own file" {
		t.Fatal("an export wrote over a file")
	}
	if first.Current || second.Current {
		t.Fatal("an export became the current resume unasked")
	}
}

func TestR104_BecomesCurrentOnlyWhenNoneOrAsked(t *testing.T) {
	e := newExporter(t)
	current := func() string {
		t.Helper()
		info, err := e.svc.Current(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return info.FileName
	}

	// No resume yet: the export becomes the current one (R10), copied into Resumes.
	got := e.export(t, fullProfile(), false)
	if !got.Current || current() != "Ada Quill - Resume.pdf" || got.Path != filepath.Join(e.folder, "Resumes", "Ada Quill - Resume.pdf") {
		t.Fatalf("first export: %+v, current %q", got, current())
	}
	if _, err := os.Stat(got.Path); err != nil {
		t.Fatal(err)
	}

	// The user uploads their own; an export unasked leaves it current.
	if _, err := e.svc.Store(ctx, "cv.pdf", []byte("%PDF-1.7\nAda's own\n%%EOF\n")); err != nil {
		t.Fatal(err)
	}
	p := fullProfile()
	p.Summary = "Changed, so this PDF differs from the first."
	if got := e.export(t, p, false); got.Current || current() != "cv.pdf" {
		t.Fatalf("unasked: %+v, current %q", got, current())
	}

	// Asked: it becomes current, and cv.pdf's copy goes to Old Docs (R55).
	p.Summary = "Changed again."
	got = e.export(t, p, true)
	if !got.Current || current() != "Ada Quill - Resume.pdf" || filepath.Dir(got.Path) != filepath.Join(e.folder, "Resumes") {
		t.Fatalf("asked: %+v, current %q", got, current())
	}
	old, _ := filepath.Glob(filepath.Join(e.folder, "Old Docs", "cv (*).pdf"))
	if len(old) != 1 {
		t.Fatalf("Old Docs holds %v, want cv.pdf's copy", old)
	}
}

// nothingCreated checks that a refused export left no file and no record.
func (e *exporter) nothingCreated(t *testing.T) {
	t.Helper()
	var n int
	if err := e.db.Reader().QueryRowContext(ctx, `SELECT COUNT(*) FROM resume_files`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d resume records, %v", n, err)
	}
	if left, _ := os.ReadDir(filepath.Join(e.folder, "Resumes")); len(left) != 0 {
		t.Fatalf("Resumes holds %d files", len(left))
	}
}

func TestR104_NoSaveFolderAsksFirst(t *testing.T) {
	e := newExporter(t)
	_, err := e.svc.Export(ctx, fullProfile(), settings.ResumeLayout{}, "", false)
	if apperr.CodeOf(err) != apperr.CodeInvalid || apperr.UserMessage(err) != "Choose a save folder first." {
		t.Fatalf("err = %v", err)
	}
	e.nothingCreated(t)
}

func TestR104_NameRequired(t *testing.T) {
	e := newExporter(t)
	p := fullProfile()
	p.FullName = "  "
	_, err := e.svc.Export(ctx, p, settings.ResumeLayout{}, e.folder, true)
	if apperr.CodeOf(err) != apperr.CodeInvalid || apperr.UserMessage(err) != "Add your name first." {
		t.Fatalf("err = %v", err)
	}
	e.nothingCreated(t)
}
