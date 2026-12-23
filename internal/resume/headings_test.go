package resume

import (
	"os"
	"regexp"
	"slices"
	"testing"
)

// TestR62_IssuesNameTheProfileHeadings: each section a read's issues name
// is a heading on the Profile screen, so the user finds what was left out
// where they edit it (G3-S1A-5).
func TestR62_IssuesNameTheProfileHeadings(t *testing.T) {
	src, err := os.ReadFile("../../frontend/src/views/Profile.svelte")
	if err != nil {
		t.Fatal(err)
	}
	var headings []string
	for _, m := range regexp.MustCompile(`<h[23]>([^<]+)</h[23]>`).FindAllStringSubmatch(string(src), -1) {
		headings = append(headings, m[1])
	}
	for _, s := range []string{sectionAbout, sectionLinks, sectionExperience, sectionEducation, sectionProjects, sectionSkills, sectionExtra} {
		if !slices.Contains(headings, s) {
			t.Errorf("issues name the section %q; the Profile screen's headings are %q", s, headings)
		}
	}
}
