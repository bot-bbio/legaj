package resume_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/bot-bbio/legaj/internal/resume"
)

// schemaItem returns the schema of one entry of a top-level list.
func schemaItem(t *testing.T, list string) map[string]any {
	t.Helper()
	var s map[string]any
	if err := json.Unmarshal(resume.Schema(), &s); err != nil {
		t.Fatal(err)
	}
	return s["properties"].(map[string]any)[list].(map[string]any)["items"].(map[string]any)
}

// job is a reply's experience with the given dates and tags.
func job(title, start, end string, tags ...string) map[string]any {
	list := []any{}
	for _, tag := range tags {
		list = append(list, tag)
	}
	return map[string]any{"company": "Co", "title": title, "location": "", "start": start, "end": end, "current": false, "bullets": []any{}, "tags": list}
}

func tagLists(d resume.Draft) [][]string {
	var out [][]string
	for _, e := range d.Profile.Experiences {
		out = append(out, e.Tags)
	}
	return out
}

// TestR92_ReaderPromptAsksForTags: the reader proposes up to 2 tags per
// job, in a line of its own that makes them the exception to "never
// invent, infer or embellish"; the schema gives each job a tags list.
func TestR92_ReaderPromptAsksForTags(t *testing.T) {
	f := newFixture(t)
	info, err := f.svc.Store(ctx, "cv.pdf", samplePDF)
	if err != nil {
		t.Fatal(err)
	}
	f.ai.Push(encode(t, goodModelJSON()))
	if _, err := f.svc.Parse(ctx, info.ID); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(f.ai.Requests()[0].System, "\n")
	never, tagLine := -1, -1
	for i, l := range lines {
		if strings.Contains(l, "Never invent, infer or embellish anything.") {
			never = i
		}
		if strings.Contains(l, "tags") {
			if tagLine >= 0 {
				t.Fatalf("more than one line about tags:\n%s", strings.Join(lines, "\n"))
			}
			tagLine = i
		}
	}
	if never < 0 || tagLine <= never {
		t.Fatalf("want the never-invent rule, then a line about tags after it:\n%s", strings.Join(lines, "\n"))
	}
	for _, w := range []string{"exception", "up to 2", `"Sales"`, `"Research"`, "same words", "job"} {
		if !strings.Contains(lines[tagLine], w) {
			t.Errorf("the tag line lacks %q: %s", w, lines[tagLine])
		}
	}
	if strings.Contains(strings.ToLower(lines[tagLine]), "project") {
		t.Errorf("the tag line mentions projects, which are tagged by hand only: %s", lines[tagLine])
	}

	exp := schemaItem(t, "experiences")
	tags, ok := exp["properties"].(map[string]any)["tags"].(map[string]any)
	if !ok || tags["type"] != "array" || tags["items"].(map[string]any)["type"] != "string" {
		t.Fatalf("experiences have no tags list of strings: %v", exp["properties"])
	}
	required := false
	for _, r := range exp["required"].([]any) {
		required = required || r == "tags"
	}
	if !required {
		t.Fatalf("tags is not required on experiences: %v", exp["required"])
	}
}

// TestR92_ReaderTagsNormalisedAndMerged: tags are trimmed, spacing
// collapsed, repeats dropped; tags that differ only in case or spacing
// take one spelling across jobs, the newest job's. A job keeps at most 2,
// and the read at most 4 distinct, newest jobs first; each cut is listed.
func TestR92_ReaderTagsNormalisedAndMerged(t *testing.T) {
	m := goodModelJSON()
	m["experiences"] = []any{
		job("Older", "2019", "2020", "sales", "Sales", "  customer   SUCCESS "),
		job("Newest", "2024-06", "2024-09", " Customer Success", "SALES"),
	}
	d := read(t, m)
	want := [][]string{{"SALES", "Customer Success"}, {"Customer Success", "SALES"}}
	if got := tagLists(d); !reflect.DeepEqual(got, want) {
		t.Fatalf("tags = %q, want %q", got, want)
	}
	if len(d.Issues) != 0 {
		t.Fatalf("repeats are not cuts: %+v", d.Issues)
	}

	m["experiences"] = []any{job("Many", "2024", "", "A", "B", "C")}
	d = read(t, m)
	if got := tagLists(d); !reflect.DeepEqual(got, [][]string{{"A", "B"}}) || !hasIssue(d, "Experience", "Many, Co", "at most 2") {
		t.Fatalf("a third tag: %q, issues %+v", got, d.Issues)
	}

	m["experiences"] = []any{
		job("Oldest", "2010", "2012", "E", "F"),
		job("Newest", "2022", "2024", "A", "B"),
		job("Middle", "2015", "2018", "C", "D"),
	}
	d = read(t, m)
	if got := tagLists(d); !reflect.DeepEqual(got, [][]string{{}, {"A", "B"}, {"C", "D"}}) {
		t.Fatalf("over 4 tags: %q", got)
	}
	if !hasIssue(d, "Experience", "Oldest, Co", "“E”", "at most 4 tags") || !hasIssue(d, "Experience", "Oldest, Co", "“F”") {
		t.Fatalf("the cut tags are not listed: %+v", d.Issues)
	}
}

// TestR92_OverLongTagDroppedReadSucceeds: a tag over 24 characters is left
// out and listed; the read goes on.
func TestR92_OverLongTagDroppedReadSucceeds(t *testing.T) {
	m := goodModelJSON()
	firstExperience(m)["tags"] = []any{strings.Repeat("x", 25), strings.Repeat("y", 24)}
	d := read(t, m)
	if got := d.Profile.Experiences[0].Tags; !reflect.DeepEqual(got, []string{strings.Repeat("y", 24)}) {
		t.Fatalf("tags = %q", got)
	}
	if !hasIssue(d, "Experience", "Intern, AT&T", "24 characters") {
		t.Fatalf("issues = %+v", d.Issues)
	}
}

// TestR92_ProjectsNeverTaggedByTheReader: the schema gives projects no
// tags, so a read's projects come untagged (an empty list).
func TestR92_ProjectsNeverTaggedByTheReader(t *testing.T) {
	if _, ok := schemaItem(t, "projects")["properties"].(map[string]any)["tags"]; ok {
		t.Fatal("the schema lets the reader tag projects")
	}
	m := goodModelJSON()
	m["projects"] = []any{map[string]any{"name": "Survey", "description": "Research survey", "technologies": []any{}, "link": "", "details": []any{}}}
	d := read(t, m)
	if len(d.Profile.Projects) != 1 || d.Profile.Projects[0].Tags == nil || len(d.Profile.Projects[0].Tags) != 0 {
		t.Fatalf("projects = %#v", d.Profile.Projects)
	}
}
