package resume_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/bot-bbio/legaj/internal/resume"
)

// schemaRequired is the schema's list of required top-level fields.
func schemaRequired(t *testing.T) []byte {
	t.Helper()
	var s map[string]json.RawMessage
	if err := json.Unmarshal(resume.Schema(), &s); err != nil {
		t.Fatal(err)
	}
	return s["required"]
}

// study is a reply's research entry.
func study(name string) map[string]any {
	return map[string]any{"name": name, "description": "A study.", "technologies": []any{"R"}, "link": "", "details": []any{"Thesis."}}
}

// TestR93_ReaderPromptNamesResearch: the reader's schema has a required
// research list whose entries have the shape of projects (and no tags),
// and the prompt names it as a list of its own, so a resume's research
// section doesn't land in projects or the extra sections.
func TestR93_ReaderPromptNamesResearch(t *testing.T) {
	f := newFixture(t)
	info, err := f.svc.Store(ctx, "cv.pdf", samplePDF)
	if err != nil {
		t.Fatal(err)
	}
	f.ai.Push(encode(t, goodModelJSON()))
	if _, err := f.svc.Parse(ctx, info.ID); err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, l := range strings.Split(f.ai.Requests()[0].System, "\n") {
		if strings.Contains(l, `"research"`) {
			lines = append(lines, l)
		}
	}
	if len(lines) != 1 {
		t.Fatalf("want one line naming the research list, got %q in:\n%s", lines, f.ai.Requests()[0].System)
	}
	for _, w := range []string{`"projects"`, `"sections"`, "thesis"} {
		if !strings.Contains(lines[0], w) {
			t.Errorf("the research line lacks %s: %s", w, lines[0])
		}
	}

	if got, want := schemaItem(t, "research"), schemaItem(t, "projects"); !reflect.DeepEqual(got, want) {
		t.Fatalf("research entries are shaped\n%v\nnot as projects:\n%v", got, want)
	}
	if _, tagged := schemaItem(t, "research")["properties"].(map[string]any)["tags"]; tagged {
		t.Fatal("research entries have tags: they are tagged by hand only (R92)")
	}
	if !strings.Contains(string(schemaRequired(t)), `"research"`) {
		t.Fatalf("research is not required: %s", schemaRequired(t))
	}
}

// TestR93_ReaderFillsResearchNotSections: a reply's research entries fill
// Research, cleaned and limited as projects are (at most 20, a nameless
// one left out), each cut listed under Research; they never reach the
// extra sections, and the reader leaves them untagged.
func TestR93_ReaderFillsResearchNotSections(t *testing.T) {
	m := goodModelJSON()
	m["research"] = []any{study("  Ridership study "), map[string]any{"name": " ", "description": "Unnamed work.", "technologies": []any{}, "link": "", "details": []any{}}}
	d := read(t, m)
	if len(d.Profile.Research) != 1 || d.Profile.Research[0].Name != "Ridership study" || len(d.Profile.Research[0].Tags) != 0 ||
		!reflect.DeepEqual(d.Profile.Research[0].Details, []string{"Thesis."}) {
		t.Fatalf("research = %+v", d.Profile.Research)
	}
	if len(d.Profile.Sections) != 0 || len(d.Profile.Projects) != 0 {
		t.Fatalf("research landed elsewhere: sections %+v, projects %+v", d.Profile.Sections, d.Profile.Projects)
	}
	if !hasIssue(d, "Research", "", "research entry with no name", "Unnamed work.") {
		t.Fatalf("the nameless entry isn't listed: %+v", d.Issues)
	}

	var many []any
	for i := 1; i <= 21; i++ {
		many = append(many, study(fmt.Sprintf("Study %d", i)))
	}
	m["research"] = many
	d = read(t, m)
	if len(d.Profile.Research) != 20 || !hasIssue(d, "Research", "", "research entries were left out", "at most 20", "Study 21") {
		t.Fatalf("21 entries: kept %d, issues %+v", len(d.Profile.Research), d.Issues)
	}

	over := study("Long one")
	over["details"] = []any{strings.Repeat("d", 1001), "Kept."}
	m["research"] = []any{over}
	d = read(t, m)
	if !reflect.DeepEqual(d.Profile.Research[0].Details, []string{"Kept."}) || !hasIssue(d, "Research", "Long one", "detail") {
		t.Fatalf("an over-long detail: %+v, issues %+v", d.Profile.Research[0].Details, d.Issues)
	}
}
