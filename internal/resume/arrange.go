package resume

import (
	"github.com/bot-bbio/legaj/internal/pdf"
	"github.com/bot-bbio/legaj/internal/profile"
	"github.com/bot-bbio/legaj/internal/settings"
)

// The parts of a profile that print under a heading, as a layout names them
// (R121). An extra section is "section:" and its ID.
const (
	PartExperience = "experience"
	PartEducation  = "education"
	PartResearch   = "research"
	PartProjects   = "projects"
	PartSkills     = "skills"
	partSection    = "section:"
)

// Part is a section the resume prints under a heading, as Arrange sections
// lists it.
type Part struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// Arrangement is what Arrange sections shows: the parts the profile prints,
// in print order, and the saved groups as they print, less any part the
// profile no longer prints.
type Arrangement struct {
	Parts  []Part                 `json:"parts"`
	Groups []settings.ResumeGroup `json:"groups"`
}

// part is a part and what it prints.
type part struct {
	Part
	entries []pdf.ResumeEntry
	items   bool // an extra section's: one bullet per item
}

// Arrange lists p's parts and the groups of l that apply to them.
func Arrange(p profile.Profile, l settings.ResumeLayout) Arrangement {
	parts := partsOf(p)
	out := Arrangement{Parts: make([]Part, 0, len(parts)), Groups: activeGroups(parts, l)}
	for _, pt := range parts {
		if pt.ID != "" {
			out.Parts = append(out.Parts, pt.Part)
		}
	}
	return out
}

// partsOf lists the parts p prints, in the reference's order: experience,
// education, research, projects, skills, then the extra sections. An extra
// section with no ID prints but can't be named, so it has no key.
func partsOf(p profile.Profile) []part {
	var out []part
	add := func(key, title string, entries []pdf.ResumeEntry, items bool) {
		if len(entries) > 0 {
			out = append(out, part{Part: Part{ID: key, Title: title}, entries: entries, items: items})
		}
	}
	add(PartExperience, "Professional Experience", experience(p.Experiences), false)
	add(PartEducation, "Education", education(p.Education), false)
	add(PartResearch, "Research", research(p.Research), false)
	add(PartProjects, "Projects", projects(p.Projects), false)
	add(PartSkills, "Skills", skills(p.Skills), false)
	for _, sec := range p.Sections {
		var items []pdf.ResumeEntry
		for _, item := range sec.Items {
			if item = oneLine(item); item != "" {
				items = append(items, pdf.ResumeEntry{Lines: []pdf.ResumeLine{bullet(item)}})
			}
		}
		title := oneLine(sec.Title)
		if title == "" {
			title = "Additional"
		}
		key := ""
		if sec.ID != "" {
			key = partSection + sec.ID
		}
		add(key, title, items, true)
	}
	return out
}

// activeGroups keeps of each group the parts that print, in the group's
// order. A group without its first part, or left with fewer than two, is
// no group: its parts print under their own headings.
func activeGroups(parts []part, l settings.ResumeLayout) []settings.ResumeGroup {
	printed := map[string]bool{}
	for _, pt := range parts {
		if pt.ID != "" {
			printed[pt.ID] = true
		}
	}
	out := []settings.ResumeGroup{}
	for _, g := range l.Groups {
		if len(g.Parts) == 0 || !printed[g.Parts[0]] {
			continue
		}
		var kept []string
		for _, key := range g.Parts {
			if printed[key] {
				kept = append(kept, key)
			}
		}
		if len(kept) >= 2 {
			out = append(out, settings.ResumeGroup{Heading: g.Heading, Parts: kept})
		}
	}
	return out
}

// under sets a part beneath another's heading: a sub-heading of its title,
// then its entries. An extra section's items hang, with no bullet, as the
// reference's research does.
func under(pt part) []pdf.ResumeEntry {
	out := make([]pdf.ResumeEntry, 0, len(pt.entries))
	for i, e := range pt.entries {
		var lines []pdf.ResumeLine
		if i == 0 {
			lines = append(lines, pdf.ResumeLine{Kind: pdf.LineSub, Runs: []pdf.Run{run(pt.Title, pdf.FaceBold)}})
		}
		for _, ln := range e.Lines {
			if pt.items && ln.Kind == pdf.LineBullet {
				ln.Kind = pdf.LineHanging
			}
			lines = append(lines, ln)
		}
		out = append(out, pdf.ResumeEntry{Lines: lines})
	}
	return out
}
