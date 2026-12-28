package resume_test

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/ai"
	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/profile"
	"github.com/bot-bbio/legaj/internal/resume"
	"github.com/bot-bbio/legaj/internal/store"
	"github.com/bot-bbio/legaj/internal/testenv"
)

// read stores a PDF, answers its read with reply and returns the draft.
func read(t *testing.T, reply map[string]any) resume.Draft {
	t.Helper()
	f := newFixture(t)
	info, err := f.svc.Store(ctx, "cv.pdf", samplePDF)
	if err != nil {
		t.Fatal(err)
	}
	f.ai.Push(encode(t, reply))
	d, err := f.svc.Parse(ctx, info.ID)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if _, err := profile.Clean(d.Profile); err != nil {
		t.Fatalf("the draft can't be saved as it is: %v", err)
	}
	return d
}

func firstExperience(m map[string]any) map[string]any {
	return m["experiences"].([]any)[0].(map[string]any)
}

func firstEducation(m map[string]any) map[string]any {
	return m["education"].([]any)[0].(map[string]any)
}

// hasIssue reports whether the draft lists an issue for section and item
// whose text contains every one of words.
func hasIssue(d resume.Draft, section, item string, words ...string) bool {
	for _, is := range d.Issues {
		if is.Section != section || is.Item != item {
			continue
		}
		all := true
		for _, w := range words {
			all = all && strings.Contains(is.What, w)
		}
		if all {
			return true
		}
	}
	return false
}

// TestR62_CleanReadHasNoIssues: a reply that passes every check lists no
// issues (an empty list, not nil).
func TestR62_CleanReadHasNoIssues(t *testing.T) {
	d := read(t, goodModelJSON())
	if d.Issues == nil || len(d.Issues) != 0 {
		t.Fatalf("issues = %#v, want an empty list", d.Issues)
	}
}

// TestR62_BadFieldsBlankedTheRestImported: each field that fails a check
// is left blank (a bad list entry is left out), the rest is imported, and
// each one is listed by section and item.
func TestR62_BadFieldsBlankedTheRestImported(t *testing.T) {
	m := goodModelJSON()
	m["fullName"] = strings.Repeat("x", 201)
	m["email"] = "lukasz at example dot com"
	m["links"] = []any{
		map[string]any{"label": "Mail", "url": "mailto:lukasz@example.com"},
		map[string]any{"label": "Blog", "url": "https://blog.example.com"},
	}
	e := firstExperience(m)
	e["start"] = "Summer 2023"
	e["bullets"] = []any{"Cut build time 40%", strings.Repeat("y", 1001)}
	ed := firstEducation(m)
	ed["start"], ed["end"] = "2025", "2021" // ends before it starts
	ed["gpa"] = strings.Repeat("4", 21)

	d := read(t, m)
	p := d.Profile
	if p.FullName != "" || p.Email != "" {
		t.Fatalf("bad contact fields kept: %q %q", p.FullName, p.Email)
	}
	if p.Phone != "+48 601 234 567" || p.Summary != "Builds things." {
		t.Fatal("good contact fields lost")
	}
	if p.Website != "https://blog.example.com" || len(p.Links) != 0 {
		t.Fatalf("links: website %q, others %+v", p.Website, p.Links)
	}
	x := p.Experiences[0]
	if !x.Start.IsZero() || x.End.String() != "2024-09" || x.Company != "AT&T" || !reflect.DeepEqual(x.Bullets, []string{"Cut build time 40%"}) {
		t.Fatalf("experience = %+v", x)
	}
	edu := p.Education[0]
	if edu.Start.String() != "2025" || !edu.End.IsZero() || edu.GPA != "" || edu.School != "AGH" {
		t.Fatalf("education = %+v", edu)
	}
	if len(p.Skills) != 1 {
		t.Fatal("skills lost")
	}
	want := []struct {
		section, item string
		words         []string
	}{
		{"About you", "", []string{"Name", "too long"}},
		{"About you", "", []string{"Email", "lukasz at example dot com"}},
		{"Links", "Mail", []string{"mailto:lukasz@example.com"}},
		{"Experience", "Intern, AT&T", []string{"start date", "Summer 2023"}},
		{"Experience", "Intern, AT&T", []string{"bullet", "too long"}},
		{"Education", "BSc, AGH", []string{"end date", "before"}},
		{"Education", "BSc, AGH", []string{"GPA", "too long"}},
	}
	for _, w := range want {
		if !hasIssue(d, w.section, w.item, w.words...) {
			t.Errorf("no issue for %s / %q with %q", w.section, w.item, w.words)
		}
	}
	if len(d.Issues) != len(want) {
		t.Errorf("%d issues, want %d: %+v", len(d.Issues), len(want), d.Issues)
	}
}

// TestR62_ListsCutToTheirLimits: a list over its limit is cut, and the
// review names what was left out (P-F7).
func TestR62_ListsCutToTheirLimits(t *testing.T) {
	m := goodModelJSON()
	var jobs []any
	for i := 1; i <= 22; i++ {
		e := map[string]any{"company": fmt.Sprintf("Co %d", i), "title": "Engineer", "location": "",
			"start": "2020", "end": "2021", "current": false, "bullets": []any{}, "tags": []any{}}
		if i == 3 {
			var bs []any
			for b := 1; b <= 35; b++ {
				bs = append(bs, fmt.Sprintf("Bullet %d", b))
			}
			e["bullets"] = bs
		}
		jobs = append(jobs, e)
	}
	m["experiences"] = jobs
	d := read(t, m)
	xs := d.Profile.Experiences
	if len(xs) != 20 || xs[0].Company != "Co 1" || xs[19].Company != "Co 20" {
		t.Fatalf("kept %d experiences, %q to %q", len(xs), xs[0].Company, xs[len(xs)-1].Company)
	}
	if b := xs[2].Bullets; len(b) != 30 || b[29] != "Bullet 30" {
		t.Fatalf("bullets kept: %d", len(b))
	}
	for _, w := range []struct{ item, word string }{{"", "Engineer, Co 21"}, {"", "Engineer, Co 22"}, {"Engineer, Co 3", "5 bullets"}} {
		if !hasIssue(d, "Experience", w.item, w.word) {
			t.Errorf("no issue naming %q (item %q): %+v", w.word, w.item, d.Issues)
		}
	}
}

// TestR62_EveryListHasALimit: each list in the reply is cut at the
// profile's limit, never rejected.
func TestR62_EveryListHasALimit(t *testing.T) {
	many := func(n int, item func(i int) any) []any {
		out := make([]any, n)
		for i := range out {
			out[i] = item(i + 1)
		}
		return out
	}
	words := func(n int) []any { return many(n, func(i int) any { return fmt.Sprintf("w%d", i) }) }
	cases := map[string]struct {
		mutate func(m map[string]any)
		count  func(p profile.Profile) int
		want   int
	}{
		"links": {func(m map[string]any) {
			m["links"] = many(14, func(i int) any { return map[string]any{"label": "L", "url": fmt.Sprintf("https://l%d.example", i)} })
		}, func(p profile.Profile) int { return len(p.Links) }, 10}, // the first is the website
		"education": {func(m map[string]any) {
			m["education"] = many(21, func(i int) any {
				return map[string]any{"school": fmt.Sprintf("S%d", i), "degree": "", "field": "", "location": "", "start": "", "end": "", "gpa": "", "details": ""}
			})
		}, func(p profile.Profile) int { return len(p.Education) }, 20},
		"skill groups": {func(m map[string]any) {
			m["skills"] = many(31, func(i int) any { return map[string]any{"category": "C", "items": []any{"x"}} })
		}, func(p profile.Profile) int { return len(p.Skills) }, 30},
		"skills": {func(m map[string]any) {
			m["skills"] = []any{map[string]any{"category": "C", "items": words(101)}}
		}, func(p profile.Profile) int { return len(p.Skills[0].Items) }, 100},
		"projects": {func(m map[string]any) {
			m["projects"] = many(21, func(i int) any {
				return map[string]any{"name": fmt.Sprintf("P%d", i), "description": "", "technologies": []any{}, "link": "", "details": []any{}}
			})
		}, func(p profile.Profile) int { return len(p.Projects) }, 20},
		"technologies": {func(m map[string]any) {
			m["projects"] = []any{map[string]any{"name": "P", "description": "", "technologies": words(31), "link": "", "details": []any{}}}
		}, func(p profile.Profile) int { return len(p.Projects[0].Technologies) }, 30},
		"project details": {func(m map[string]any) {
			m["projects"] = []any{map[string]any{"name": "P", "description": "", "technologies": []any{}, "link": "", "details": words(31)}}
		}, func(p profile.Profile) int { return len(p.Projects[0].Details) }, 30},
		"research": {func(m map[string]any) {
			m["research"] = many(21, func(i int) any {
				return map[string]any{"name": fmt.Sprintf("R%d", i), "description": "", "technologies": []any{}, "link": "", "details": []any{}}
			})
		}, func(p profile.Profile) int { return len(p.Research) }, 20},
		"research details": {func(m map[string]any) {
			m["research"] = []any{map[string]any{"name": "R", "description": "", "technologies": []any{}, "link": "", "details": words(31)}}
		}, func(p profile.Profile) int { return len(p.Research[0].Details) }, 30},
		"tags": {func(m map[string]any) {
			firstExperience(m)["tags"] = words(3)
		}, func(p profile.Profile) int { return len(p.Experiences[0].Tags) }, 2},
		"sections": {func(m map[string]any) {
			m["sections"] = many(11, func(i int) any { return map[string]any{"title": fmt.Sprintf("T%d", i), "items": []any{"x"}} })
		}, func(p profile.Profile) int { return len(p.Sections) }, 10},
		"section items": {func(m map[string]any) {
			m["sections"] = []any{map[string]any{"title": "Awards", "items": words(31)}}
		}, func(p profile.Profile) int { return len(p.Sections[0].Items) }, 30},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			m := goodModelJSON()
			c.mutate(m)
			d := read(t, m)
			if got := c.count(d.Profile); got != c.want {
				t.Fatalf("kept %d, want %d", got, c.want)
			}
			if len(d.Issues) == 0 {
				t.Fatal("the cut is not listed")
			}
		})
	}
}

// TestR60_ReaderFillsNewFields: projects, GPA and extra sections come
// through from the reply.
func TestR60_ReaderFillsNewFields(t *testing.T) {
	m := goodModelJSON()
	firstEducation(m)["gpa"] = "4.8/5.0"
	m["projects"] = []any{map[string]any{"name": "legaj", "description": "Job-hunt desktop app.",
		"technologies": []any{"Go", "Svelte"}, "link": "github.com/lukasz/legaj", "details": []any{"Ships as one exe"}}}
	m["sections"] = []any{map[string]any{"title": "Certifications", "items": []any{"CKA, 2025"}}}
	d := read(t, m)
	p := d.Profile
	if p.Education[0].GPA != "4.8/5.0" {
		t.Fatalf("GPA = %q", p.Education[0].GPA)
	}
	pr := p.Projects[0]
	if pr.Name != "legaj" || pr.Link != "https://github.com/lukasz/legaj" || !reflect.DeepEqual(pr.Technologies, []string{"Go", "Svelte"}) || !reflect.DeepEqual(pr.Details, []string{"Ships as one exe"}) {
		t.Fatalf("project = %+v", pr)
	}
	if len(p.Sections) != 1 || p.Sections[0].Title != "Certifications" || p.Sections[0].Items[0] != "CKA, 2025" {
		t.Fatalf("sections = %+v", p.Sections)
	}
	if len(d.Issues) != 0 {
		t.Fatalf("issues = %+v", d.Issues)
	}
}

// TestR60_BadProjectAndSectionFields: a project without a name, or a
// section without a title, is left out; a bad project link is blanked.
func TestR60_BadProjectAndSectionFields(t *testing.T) {
	m := goodModelJSON()
	m["projects"] = []any{
		map[string]any{"name": "", "description": "Mystery", "technologies": []any{}, "link": "", "details": []any{}},
		map[string]any{"name": "legaj", "description": "", "technologies": []any{strings.Repeat("t", 201), "Go"}, "link": "javascript:alert(1)", "details": []any{}},
	}
	m["sections"] = []any{
		map[string]any{"title": "", "items": []any{"Orphan item"}},
		map[string]any{"title": "Awards", "items": []any{strings.Repeat("a", 1001), "Best paper"}},
	}
	d := read(t, m)
	p := d.Profile
	if len(p.Projects) != 1 || p.Projects[0].Link != "" || !reflect.DeepEqual(p.Projects[0].Technologies, []string{"Go"}) {
		t.Fatalf("projects = %+v", p.Projects)
	}
	if len(p.Sections) != 1 || !reflect.DeepEqual(p.Sections[0].Items, []string{"Best paper"}) {
		t.Fatalf("sections = %+v", p.Sections)
	}
	for _, w := range []struct{ section, item, word string }{
		{"Projects", "", "no name"},
		{"Projects", "legaj", "javascript:alert(1)"},
		{"Projects", "legaj", "technology"},
		{"Extra sections", "", "no title"},
		{"Extra sections", "Awards", "too long"},
	} {
		if !hasIssue(d, w.section, w.item, w.word) {
			t.Errorf("no issue for %s / %q with %q: %+v", w.section, w.item, w.word, d.Issues)
		}
	}
}

// TestR59_ReaderFillsNamedLinks: the first linkedin.com link is LinkedIn,
// the first github.com link GitHub, the first other link the website; the
// rest stay other links.
func TestR59_ReaderFillsNamedLinks(t *testing.T) {
	m := goodModelJSON()
	m["links"] = []any{
		map[string]any{"label": "Portfolio", "url": "lukasz.dev"},
		map[string]any{"label": "LinkedIn", "url": "https://pl.linkedin.com/in/lukasz"},
		map[string]any{"label": "Code", "url": "github.com/lukasz"},
		map[string]any{"label": "Talk", "url": "https://talks.example.com/lukasz"},
		map[string]any{"label": "Old code", "url": "https://github.com/lukasz-old"},
	}
	p := read(t, m).Profile
	if p.LinkedIn != "https://pl.linkedin.com/in/lukasz" || p.GitHub != "https://github.com/lukasz" || p.Website != "https://lukasz.dev" {
		t.Fatalf("named = %q %q %q", p.LinkedIn, p.GitHub, p.Website)
	}
	want := []profile.Link{{Label: "Talk", URL: "https://talks.example.com/lukasz"}, {Label: "Old code", URL: "https://github.com/lukasz-old"}}
	if !reflect.DeepEqual(p.Links, want) {
		t.Fatalf("other links = %+v", p.Links)
	}
}

// TestR62_UndecodableOutputStillRejects: only a reply that isn't the
// shape LeGaJ asked for rejects the read.
func TestR62_UndecodableOutputStillRejects(t *testing.T) {
	cases := map[string]string{
		"not json":      "Here is the resume: Łukasz, AT&T intern",
		"wrong type":    encode(t, with(goodModelJSON(), func(m map[string]any) { m["experiences"] = "AT&T, 2024" })),
		"missing field": encode(t, with(goodModelJSON(), func(m map[string]any) { delete(m, "skills") })),
		"extra field":   encode(t, with(goodModelJSON(), func(m map[string]any) { m["ssn"] = "123-45-6789" })),
		"number date":   encode(t, with(goodModelJSON(), func(m map[string]any) { firstEducation(m)["start"] = 2021 })),
	}
	for name, reply := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			info, _ := f.svc.Store(ctx, "cv.pdf", samplePDF)
			f.ai.Push(reply)
			if _, err := f.svc.Parse(ctx, info.ID); apperr.CodeOf(err) != apperr.CodeAIInvalidOutput {
				t.Fatalf("err = %v, want invalid output", err)
			}
		})
	}
}

func with(m map[string]any, change func(map[string]any)) map[string]any {
	change(m)
	return m
}

// TestR62_LongValuesLeftOut: an over-long link, label, skill or group
// name is left out or blank, and listed.
func TestR62_LongValuesLeftOut(t *testing.T) {
	m := goodModelJSON()
	m["links"] = []any{
		map[string]any{"label": "Site", "url": "https://lukasz.dev"},
		map[string]any{"label": "Long", "url": "https://example.com/" + strings.Repeat("x", 1000)},
		map[string]any{"label": strings.Repeat("l", 201), "url": "https://talks.example.com"},
	}
	m["skills"] = []any{map[string]any{"category": strings.Repeat("c", 201), "items": []any{strings.Repeat("s", 201), "Go"}}}
	d := read(t, m)
	p := d.Profile
	if p.Website != "https://lukasz.dev" || len(p.Links) != 1 || p.Links[0].Label != "" || p.Links[0].URL != "https://talks.example.com" {
		t.Fatalf("links: %q %+v", p.Website, p.Links)
	}
	if g := p.Skills[0]; g.Category != "" || !reflect.DeepEqual(g.Items, []string{"Go"}) {
		t.Fatalf("skills = %+v", p.Skills)
	}
	for _, w := range []struct{ section, item, word string }{
		{"Links", "Long", "too long"},
		{"Links", strings.Repeat("l", 201), "label"},
		{"Skills", strings.Repeat("c", 201), "skill"},
		{"Skills", strings.Repeat("c", 201), "group name"},
	} {
		if !hasIssue(d, w.section, w.item, w.word) {
			t.Errorf("no issue for %s with %q: %+v", w.section, w.word, d.Issues)
		}
	}
}

// TestR62_EmptyRowsDropped: rows the model left empty are dropped without
// an issue; a row emptied by the checks is dropped and listed; a current
// job keeps its end date only by not being current.
func TestR62_EmptyRowsDropped(t *testing.T) {
	m := goodModelJSON()
	job := func(company, title, end string, current bool) map[string]any {
		return map[string]any{"company": company, "title": title, "location": "", "start": "2020", "end": end, "current": current, "bullets": []any{}, "tags": []any{}}
	}
	school := func(name, degree string) map[string]any {
		return map[string]any{"school": name, "degree": degree, "field": "", "location": "", "start": "", "end": "", "gpa": "", "details": ""}
	}
	m["experiences"] = []any{job("", " ", "", false), job(strings.Repeat("c", 201), "", "", false), job("AT&T", "Intern", "2024", true)}
	m["education"] = []any{school("", ""), school(strings.Repeat("s", 201), "")}
	m["projects"] = []any{map[string]any{"name": "", "description": "", "technologies": []any{}, "link": "", "details": []any{}}}
	m["sections"] = []any{map[string]any{"title": "", "items": []any{" "}}, map[string]any{"title": "Awards", "items": []any{}}}
	m["skills"] = []any{map[string]any{"category": "Empty", "items": []any{}}}
	d := read(t, m)
	p := d.Profile
	if len(p.Experiences) != 1 || p.Experiences[0].Current || p.Experiences[0].End.String() != "2024" {
		t.Fatalf("experiences = %+v", p.Experiences)
	}
	if len(p.Education) != 0 || len(p.Projects) != 0 || len(p.Sections) != 0 || len(p.Skills) != 0 {
		t.Fatalf("empty rows kept: %+v", p)
	}
	if !hasIssue(d, "Experience", strings.Repeat("c", 201), "No company or title") || !hasIssue(d, "Education", strings.Repeat("s", 201), "No school or degree") {
		t.Errorf("emptied rows not listed: %+v", d.Issues)
	}
	if len(d.Issues) != 4 { // the two emptied rows, and the two long values that emptied them
		t.Errorf("%d issues, want 4: %+v", len(d.Issues), d.Issues)
	}
}

// TestR59_ReaderSkipsRepeatsOfNamedLinks: a second LinkedIn or GitHub
// link is an other link, never the website.
func TestR59_ReaderSkipsRepeatsOfNamedLinks(t *testing.T) {
	m := goodModelJSON()
	m["links"] = []any{
		map[string]any{"label": "LinkedIn", "url": "https://linkedin.com/in/lukasz"},
		map[string]any{"label": "Old LinkedIn", "url": "https://linkedin.com/in/lukasz-old"},
		map[string]any{"label": "Code", "url": "https://github.com/lukasz"},
		map[string]any{"label": "Old code", "url": "https://github.com/lukasz-old"},
		map[string]any{"label": "Site", "url": "https://lukasz.dev"},
	}
	p := read(t, m).Profile
	if p.LinkedIn != "https://linkedin.com/in/lukasz" || p.GitHub != "https://github.com/lukasz" || p.Website != "https://lukasz.dev" {
		t.Fatalf("named = %q %q %q", p.LinkedIn, p.GitHub, p.Website)
	}
	if len(p.Links) != 2 || p.Links[0].Label != "Old LinkedIn" || p.Links[1].Label != "Old code" {
		t.Fatalf("other links = %+v", p.Links)
	}
}

// unchecked is a provider that returns its reply without checking it
// against the request schema, as every real adapter does.
type unchecked struct{ reply string }

func (u unchecked) Generate(context.Context, ai.Request) (ai.Response, error) {
	return ai.Response{Text: u.reply, Model: "unchecked"}, nil
}

// TestR62_ShapeCheckedEvenIfTheProviderDoesNot: Parse checks the reply's
// shape itself, so a provider that skips the check can't slip a reply
// with a missing list past the reader.
func TestR62_ShapeCheckedEvenIfTheProviderDoesNot(t *testing.T) {
	dir := testenv.Isolate(t)
	db, st, err := store.Open(ctx, store.Options{Dir: dir})
	if err != nil || st.Kind != store.StartupReady {
		t.Fatalf("open: %v %+v", err, st)
	}
	t.Cleanup(func() { _ = db.Close() })
	m := goodModelJSON()
	delete(m, "skills")
	svc := resume.NewService(resume.Config{
		DB: db, Bus: events.NewBus(&events.Recorder{}), Dir: dir, AI: unchecked{encode(t, m)}, Now: time.Now,
		Model: func(context.Context) string { return "gemini-test" },
	})
	info, err := svc.Store(ctx, "cv.pdf", samplePDF)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Parse(ctx, info.ID); apperr.CodeOf(err) != apperr.CodeAIInvalidOutput {
		t.Fatalf("err = %v, want invalid output", err)
	}
}
