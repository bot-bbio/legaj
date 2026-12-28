package resume

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestR62_IssuesNameTheProfileHeadings: each section a read's issues name
// is a heading on the Profile screen, so the user finds what was left out
// where they edit it (G3-S1A-5). The entry lists carry their own headings
// (R113), so each one the screen shows is read too.
func TestR62_IssuesNameTheProfileHeadings(t *testing.T) {
	read := func(path string) string {
		t.Helper()
		src, err := os.ReadFile("../../frontend/src/" + path)
		if err != nil {
			t.Fatal(err)
		}
		return string(src)
	}
	find := func(src, pattern string) (found []string) {
		for _, m := range regexp.MustCompile(pattern).FindAllStringSubmatch(src, -1) {
			found = append(found, m[1])
		}
		return found
	}
	screen := read("views/Profile.svelte")
	headings := find(screen, `<h[23]>([^<]+)</h[23]>`)
	for _, list := range []string{"ExperienceList", "EducationList", "ProjectList", "SkillsEditor", "ExtraSections"} {
		if !strings.Contains(screen, "<"+list+" ") {
			t.Errorf("the Profile screen no longer shows %s", list)
			continue
		}
		src := read("components/" + list + ".svelte")
		headings = append(headings, find(src, `<EntrySection title="([^"]+)"`)...)
		// ProjectList is Projects or Research, by its kind.
		headings = append(headings, find(src, `\{ title: '([^']+)', entry: `)...)
	}
	for _, s := range []string{sectionAbout, sectionLinks, sectionExperience, sectionEducation, sectionProjects, sectionSkills, sectionExtra} {
		if !slices.Contains(headings, s) {
			t.Errorf("issues name the section %q; the Profile screen's headings are %q", s, headings)
		}
	}
}
