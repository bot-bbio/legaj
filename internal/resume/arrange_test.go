package resume_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/bot-bbio/legaj/internal/profile"
	"github.com/bot-bbio/legaj/internal/resume"
	"github.com/bot-bbio/legaj/internal/settings"
)

// grouped is fullProfile with research written as an extra section, the way
// a resume read often leaves it.
func grouped() profile.Profile {
	p := fullProfile()
	p.Sections = append(p.Sections, profile.Section{ID: "s-pub", Title: "Published Research", Items: []string{"Quill, A. (2019). Weather and orders. Depot Review, 4(1)."}})
	return p
}

func layout(groups ...settings.ResumeGroup) settings.ResumeLayout {
	return settings.ResumeLayout{Groups: groups}
}

func group(heading string, parts ...string) settings.ResumeGroup {
	return settings.ResumeGroup{Heading: heading, Parts: parts}
}

// inOrder fails unless each of want appears in text after the one before.
func inOrder(t *testing.T, text string, want ...string) {
	t.Helper()
	at := 0
	for _, w := range want {
		i := strings.Index(text[at:], squash(w))
		if i < 0 {
			t.Errorf("%q isn't after %q's place", w, text[:at][max(0, at-30):])
			return
		}
		at += i + len(squash(w))
	}
}

// TestR121_ArrangeListsFilledParts: Arrange sections lists the sections the
// saved profile prints under a heading, in print order, the summary aside.
func TestR121_ArrangeListsFilledParts(t *testing.T) {
	p := grouped()
	p.Sections = append(p.Sections,
		profile.Section{ID: "s-empty", Title: "Awards", Items: []string{"  "}},
		profile.Section{ID: "s-untitled", Items: []string{"Volunteer driver"}},
		profile.Section{Title: "Languages", Items: []string{"Spanish"}}, // no ID: prints, can't be grouped
	)
	p.Projects = nil
	got := resume.Arrange(p, settings.ResumeLayout{})
	want := []resume.Part{
		{ID: "experience", Title: "Professional Experience"},
		{ID: "education", Title: "Education"},
		{ID: "research", Title: "Research"},
		{ID: "skills", Title: "Skills"},
		{ID: "section:s-cert", Title: "Certifications"},
		{ID: "section:s-pub", Title: "Published Research"},
		{ID: "section:s-untitled", Title: "Additional"},
	}
	if !slices.Equal(got.Parts, want) {
		t.Errorf("parts = %+v\nwant %+v", got.Parts, want)
	}
	if got.Groups == nil || len(got.Groups) != 0 {
		t.Errorf("groups = %#v, want an empty list", got.Groups)
	}
}

// TestR121_GroupPrintsUnderOneHeading: the user's own resume: education,
// then research under sub-headings, under one heading. The first section
// prints as usual; the others follow under their titles, in the profile's
// order, whatever order they were put in.
func TestR121_GroupPrintsUnderOneHeading(t *testing.T) {
	e := newExporter(t)
	l := layout(group("Education and Research", "education", "section:s-pub", "research"))
	text := textOf(t, e.exportWith(t, grouped(), l, false).Path)
	inOrder(t, text,
		"PROFESSIONAL EXPERIENCE",
		"EDUCATION AND RESEARCH", "Springfield State University", "Night School",
		"Research", "Weather and orders", "Presented to the regional board.",
		"Published Research", "Quill, A. (2019). Weather and orders.",
		"PROJECTS")
	if n := strings.Count(text, "RESEARCH"); n != 1 {
		t.Errorf("RESEARCH printed %d times, want once, in the group's heading", n)
	}
	if strings.Contains(text, "EDUCATIONAND") && strings.Contains(text, "EDUCATIONPROJ") {
		t.Errorf("EDUCATION printed on its own too: %s", text)
	}

	// Arrange shows the group as saved.
	got := resume.Arrange(grouped(), l)
	if len(got.Groups) != 1 || got.Groups[0].Heading != "Education and Research" ||
		!slices.Equal(got.Groups[0].Parts, []string{"education", "section:s-pub", "research"}) {
		t.Errorf("arranged: %+v", got.Groups)
	}
}

// TestR121_GroupSitsWhereItsFirstSectionWould: mix and match, any section
// under any other; the group takes its first section's place.
func TestR121_GroupSitsWhereItsFirstSectionWould(t *testing.T) {
	e := newExporter(t)
	l := layout(group("Skills and Work", "skills", "experience"), group("Projects and Certifications", "projects", "section:s-cert"))
	text := textOf(t, e.exportWith(t, fullProfile(), l, false).Path)
	inOrder(t, text,
		"SUMMARY", "EDUCATION", "RESEARCH",
		"PROJECTS AND CERTIFICATIONS", "Depot Planner", "Certifications", "Certified Supply Analyst",
		"SKILLS AND WORK", "Analysis:", "Professional Experience", "Northwind Traders", "Fabrikam")
	if strings.Contains(text, "PROFESSIONALEXPERIENCE") || strings.Count(text, "CERTIFICATIONS") != 1 {
		t.Errorf("a grouped section kept its own heading: %s", text)
	}
}

// TestR121_ExtraSectionUnderAHeadingHangs: an extra section's items are
// bullets on their own, and hanging lines with no bullet under another
// section's heading, as the reference's research is.
func TestR121_ExtraSectionUnderAHeadingHangs(t *testing.T) {
	e := newExporter(t)
	alone := textOf(t, e.exportWith(t, fullProfile(), settings.ResumeLayout{}, false).Path)
	if !strings.Contains(alone, "•CertifiedSupplyAnalyst") {
		t.Fatalf("on its own, the item isn't a bullet: %s", alone)
	}
	under := textOf(t, e.exportWith(t, fullProfile(), layout(group("Education", "education", "section:s-cert")), false).Path)
	if !strings.Contains(under, "CertificationsCertifiedSupplyAnalyst") {
		t.Errorf("under a heading, the item has a bullet or no sub-heading: %s", under)
	}
}

// TestR121_DeletedSectionDropsOut: a section the profile no longer prints
// leaves its group; the rest stay grouped.
func TestR121_DeletedSectionDropsOut(t *testing.T) {
	e := newExporter(t)
	l := layout(group("Education and Research", "education", "section:gone", "section:s-pub"))
	text := textOf(t, e.exportWith(t, grouped(), l, false).Path)
	inOrder(t, text, "EDUCATION AND RESEARCH", "Springfield State University", "Published Research", "Quill, A.")
	got := resume.Arrange(grouped(), l)
	if len(got.Groups) != 1 || !slices.Equal(got.Groups[0].Parts, []string{"education", "section:s-pub"}) {
		t.Errorf("arranged: %+v", got.Groups)
	}
}

// TestR121_LoneGroupPrintsAsUsual: a group left with one section isn't a
// group, whichever of its sections went: what's left prints under its own
// heading.
func TestR121_LoneGroupPrintsAsUsual(t *testing.T) {
	e := newExporter(t)
	p := grouped()
	p.Research = nil
	l := layout(group("Education and Research", "education", "research"), group("Old", "section:gone", "skills"))
	text := textOf(t, e.exportWith(t, p, l, false).Path)
	if strings.Contains(text, "EDUCATIONANDRESEARCH") || strings.Contains(text, "OLD") {
		t.Errorf("a group of one printed its heading: %s", text)
	}
	inOrder(t, text, "EDUCATION", "Springfield State University", "PROJECTS", "SKILLS", "Analysis:")
	if got := resume.Arrange(p, l); len(got.Groups) != 0 {
		t.Errorf("arranged: %+v, want no groups", got.Groups)
	}
}

// TestR121_GroupWithoutItsFirstKeepsTheRest: the first section deleted
// drops out like any other (R121); with two left, the group stays, led by
// the next one, and prints where that one would.
func TestR121_GroupWithoutItsFirstKeepsTheRest(t *testing.T) {
	e := newExporter(t)
	l := layout(group("Background", "section:gone", "skills", "projects"))
	text := textOf(t, e.exportWith(t, grouped(), l, false).Path)
	inOrder(t, text, "EDUCATION", "BACKGROUND", "Analysis:", "Projects", "CERTIFICATIONS")
	if strings.Contains(text, "PROJECTS") || strings.Contains(text, "SKILLS") {
		t.Errorf("a grouped section printed its own heading: %s", text)
	}
	got := resume.Arrange(grouped(), l)
	if len(got.Groups) != 1 || got.Groups[0].Heading != "Background" || !slices.Equal(got.Groups[0].Parts, []string{"skills", "projects"}) {
		t.Errorf("arranged: %+v", got.Groups)
	}
}

// TestR121_ResearchHasItsOwnHeadingUngrouped: nothing groups by itself.
func TestR121_ResearchHasItsOwnHeadingUngrouped(t *testing.T) {
	e := newExporter(t)
	text := textOf(t, e.exportWith(t, fullProfile(), settings.ResumeLayout{}, false).Path)
	if strings.Contains(text, "EDUCATIONANDRESEARCH") {
		t.Fatalf("research joined education unasked: %s", text)
	}
	inOrder(t, text, "EDUCATION", "Night School", "RESEARCH", "Weather and orders", "PROJECTS")
}
