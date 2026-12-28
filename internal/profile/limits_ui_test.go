package profile

import (
	"os"
	"regexp"
	"strconv"
	"testing"
)

// TestR60_ProfileLimitsMatchTheUI keeps the limits the Profile form shows
// and stops at (frontend/src/lib/profileLimits.ts) equal to the ones Validate
// enforces, so a save is never refused for a count the user couldn't see.
func TestR60_ProfileLimitsMatchTheUI(t *testing.T) {
	src, err := os.ReadFile("../../frontend/src/lib/profileLimits.ts")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{
		"short":       MaxShort,
		"bullet":      MaxBullet,
		"links":       MaxLinks,
		"projects":    MaxProjects,
		"research":    MaxResearch,
		"techs":       MaxTechs,
		"details":     MaxBullets,
		"gpa":         MaxGPA,
		"sections":    MaxSections,
		"sectionRows": MaxSectionRows,
		"tags":        MaxTags,
		"tagLength":   MaxTagLength,
	}
	got := map[string]int{}
	for _, m := range regexp.MustCompile(`(?m)^\s+(\w+): (\d+),$`).FindAllStringSubmatch(string(src), -1) {
		n, err := strconv.Atoi(m[2])
		if err != nil {
			t.Fatal(err)
		}
		got[m[1]] = n
	}
	if len(got) != len(want) {
		t.Errorf("profileLimits.ts lists %d limits, want %d: %v", len(got), len(want), got)
	}
	for name, n := range want {
		if got[name] != n {
			t.Errorf("PROFILE_LIMITS.%s = %d, the backend's is %d", name, got[name], n)
		}
	}
}
