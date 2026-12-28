package resume

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/bot-bbio/legaj/internal/profile"
)

// maxImportExperiences caps the jobs taken from one resume (R8). Editing
// by hand allows more.
const maxImportExperiences = 20

// maxReadTags caps the tags the reader proposes for one job (R92).
const maxReadTags = 2

// Issue is one field a resume read left blank or one list entry it left
// out (R62), for the review step to list. A re-read's merge lists the
// tags it leaves out the same way (R92), so the type lives in profile.
type Issue = profile.Issue

// Draft is a resume read: a profile ready to review and save, and what the
// reader had to leave out of it.
type Draft struct {
	Profile profile.Profile `json:"profile"`
	Issues  []Issue         `json:"issues"`
}

// reader applies the profile's rules to a model reply one field at a time,
// noting each field it blanks and each entry it leaves out.
type reader struct{ issues []Issue }

func (r *reader) note(section, item, format string, args ...any) {
	r.issues = append(r.issues, Issue{Section: section, Item: item, What: fmt.Sprintf(format, args...)})
}

// quote shows a value from the reply in an issue, cut short if long.
func quote(s string) string {
	if rs := []rune(s); len(rs) > 80 {
		s = string(rs[:80]) + "…"
	}
	return "“" + s + "”"
}

// text trims s and blanks it when it is over limit.
func (r *reader) text(section, item, field, s string, limit int) string {
	s = strings.TrimSpace(s)
	if profile.TooLong(s, limit) {
		r.note(section, item, "%s was too long (over %d characters), so it was left blank.", field, limit)
		return ""
	}
	return s
}

// list trims the entries of in, drops blank ones, leaves out each entry
// over limit, and cuts the rest at most entries.
func (r *reader) list(section, item, noun, nouns string, in []string, most, limit int) []string {
	out := []string{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		switch {
		case s == "":
		case profile.TooLong(s, limit):
			r.note(section, item, "One %s was too long (over %d characters), so it was left out.", noun, limit)
		default:
			out = append(out, s)
		}
	}
	if len(out) > most {
		r.note(section, item, "%d %s were left out: LeGaJ reads at most %d.", len(out)-most, nouns, most)
		out = out[:most]
	}
	return out
}

// tags cleans a job's proposed tags (R92): each trimmed with its spacing
// collapsed, repeats dropped, any over profile.MaxTagLength left out, then
// at most maxReadTags. A bad tag costs only itself, never the read.
func (r *reader) tags(section, item string, in []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, raw := range in {
		t := profile.CleanTag(raw)
		k := profile.TagKey(t)
		switch {
		case t == "" || seen[k]:
		case profile.TooLong(t, profile.MaxTagLength):
			r.note(section, item, "The tag %s was over %d characters, so it was left out.", quote(t), profile.MaxTagLength)
		default:
			seen[k] = true
			out = append(out, t)
		}
	}
	if len(out) > maxReadTags {
		r.note(section, item, "%d tags were left out: LeGaJ takes at most %d per job.", len(out)-maxReadTags, maxReadTags)
		out = out[:maxReadTags]
	}
	return out
}

// link returns raw as a web address, or "" with an issue.
func (r *reader) link(section, item, raw string) string {
	u := withScheme(raw)
	if u == "" || profile.IsWebURL(u) {
		return u
	}
	if profile.TooLong(u, profile.MaxBullet) {
		r.note(section, item, "A link was too long (over %d characters), so it was left out.", profile.MaxBullet)
	} else {
		r.note(section, item, "The link %s isn't a web address, so it was left out.", quote(u))
	}
	return ""
}

func (r *reader) date(section, item, which, raw string) profile.YearMonth {
	raw = strings.TrimSpace(raw)
	d, err := profile.ParseYearMonth(raw)
	if err != nil {
		r.note(section, item, "The %s date %s isn't a year or a month and year, so it was left blank.", which, quote(raw))
		return profile.YearMonth{}
	}
	return d
}

// span reads a start and end date; an end before the start is blanked.
func (r *reader) span(section, item, start, end string) (profile.YearMonth, profile.YearMonth) {
	s, e := r.date(section, item, "start", start), r.date(section, item, "end", end)
	if !s.IsZero() && !e.IsZero() && e.Before(s) {
		r.note(section, item, "The end date (%s) is before the start date (%s), so it was left blank.", e, s)
		e = profile.YearMonth{}
	}
	return s, e
}

// cut keeps at most n entries of a list and names the ones left out.
func cut[T any](r *reader, section, nouns string, in []T, n int, name func(T) string) []T {
	if len(in) <= n {
		return in
	}
	var names []string
	for _, x := range in[n:] {
		names = append(names, name(x))
	}
	r.note(section, "", "%d %s were left out: LeGaJ reads at most %d. Left out: %s.", len(in)-n, nouns, n, strings.Join(names, "; "))
	return in[:n]
}

// The sections a read's issues name are the Profile screen's headings, so
// the user finds what was left out where they edit it (R62, G3-S1A-5).
const (
	sectionAbout      = "About you"
	sectionLinks      = "Links"
	sectionExperience = "Experience"
	sectionEducation  = "Education"
	sectionProjects   = "Projects"
	sectionResearch   = "Research"
	sectionSkills     = "Skills"
	sectionExtra      = "Extra sections"
)

// entry names a list entry by its two main fields ("Intern, AT&T").
func entry(fallback string, parts ...string) string {
	var keep []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			keep = append(keep, p)
		}
	}
	if len(keep) == 0 {
		return fallback
	}
	return strings.Join(keep, ", ")
}

// read turns a model reply into a draft. Only a reply that doesn't decode
// into the schema's shape is an error; everything else is read field by
// field (R62).
func read(text string) (Draft, error) {
	dec := json.NewDecoder(bytes.NewReader([]byte(text)))
	dec.DisallowUnknownFields()
	var m modelProfile
	if err := dec.Decode(&m); err != nil {
		return Draft{}, errors.New("model output does not decode")
	}
	r := &reader{issues: []Issue{}}
	const contact = sectionAbout
	p := profile.Profile{
		FullName: r.text(contact, "", "Name", m.FullName, profile.MaxShort),
		Phone:    r.text(contact, "", "Phone", m.Phone, profile.MaxShort),
		Location: r.text(contact, "", "Location", m.Location, profile.MaxShort),
		Headline: r.text(contact, "", "Headline", m.Headline, profile.MaxShort),
		Summary:  r.text(contact, "", "Summary", m.Summary, profile.MaxSummary),
	}
	if email := r.text(contact, "", "Email", m.Email, profile.MaxShort); email != "" && !profile.IsEmail(email) {
		r.note(contact, "", "Email %s isn't an email address, so it was left blank.", quote(email))
	} else {
		p.Email = email
	}
	r.links(&p, m.Links)
	r.experiences(&p, m.Experiences)
	r.education(&p, m.Education)
	p.Projects = r.projects(sectionProjects, "project", "projects", m.Projects, profile.MaxProjects)
	p.Research = r.projects(sectionResearch, "research entry", "research entries", m.Research, profile.MaxResearch)
	r.skills(&p, m.Skills)
	r.sections(&p, m.Sections)
	// The read's tags across jobs: one spelling each, at most four, the
	// newest jobs' first (R92). Projects and Research entries come
	// untagged: only the user tags them.
	r.issues = append(r.issues, profile.CapTags(&p, nil)...)

	clean, err := profile.Clean(p)
	if err != nil {
		// Every rule was applied above, so this is a reader bug: refuse
		// rather than hand the user a draft that can't be saved.
		return Draft{}, fmt.Errorf("draft fails the profile rules: %w", err)
	}
	return Draft{Profile: clean, Issues: r.issues}, nil
}

// links fills LinkedIn, GitHub and Website by host (R59): the first
// linkedin.com link, the first github.com link, then the first other link
// (a personal site). The rest stay other links.
func (r *reader) links(p *profile.Profile, in []modelLink) {
	const section = sectionLinks
	var others []profile.Link
	for i, l := range in {
		item := entry(fmt.Sprintf("Link %d", i+1), l.Label)
		u := r.link(section, item, l.URL)
		if u == "" {
			continue
		}
		switch {
		case p.LinkedIn == "" && profile.IsLinkedIn(u):
			p.LinkedIn = u
		case p.GitHub == "" && profile.IsGitHub(u):
			p.GitHub = u
		case p.Website == "" && !profile.IsLinkedIn(u) && !profile.IsGitHub(u):
			p.Website = u
		default:
			others = append(others, profile.Link{Label: r.text(section, item, "The label", l.Label, profile.MaxShort), URL: u})
		}
	}
	p.Links = cut(r, section, "links", others, profile.MaxLinks, func(l profile.Link) string { return entry(l.URL, l.Label) })
}

func (r *reader) experiences(p *profile.Profile, in []modelExperience) {
	const section = sectionExperience
	for i, e := range in {
		item := entry(fmt.Sprintf("Job %d", i+1), e.Title, e.Company)
		x := profile.Experience{
			Company:  r.text(section, item, "The company", e.Company, profile.MaxShort),
			Title:    r.text(section, item, "The title", e.Title, profile.MaxShort),
			Location: r.text(section, item, "The location", e.Location, profile.MaxShort),
			Bullets:  r.list(section, item, "bullet", "bullets", e.Bullets, profile.MaxBullets, profile.MaxBullet),
			Tags:     r.tags(section, item, e.Tags),
		}
		x.Start, x.End = r.span(section, item, e.Start, e.End)
		x.Current = e.Current && x.End.IsZero()
		if x.Company == "" && x.Title == "" {
			if strings.TrimSpace(e.Company+e.Title) != "" {
				r.note(section, item, "No company or title was left, so the job was left out.")
			}
			continue // or the model emitted an empty row
		}
		p.Experiences = append(p.Experiences, x)
	}
	p.Experiences = cut(r, section, "jobs", p.Experiences, maxImportExperiences, func(x profile.Experience) string { return entry("", x.Title, x.Company) })
}

func (r *reader) education(p *profile.Profile, in []modelEducation) {
	const section = sectionEducation
	for i, e := range in {
		item := entry(fmt.Sprintf("Entry %d", i+1), e.Degree, e.School)
		x := profile.Education{
			School:   r.text(section, item, "The school", e.School, profile.MaxShort),
			Degree:   r.text(section, item, "The degree", e.Degree, profile.MaxShort),
			Field:    r.text(section, item, "The field", e.Field, profile.MaxShort),
			Location: r.text(section, item, "The location", e.Location, profile.MaxShort),
			GPA:      r.text(section, item, "The GPA", e.GPA, profile.MaxGPA),
			Details:  r.text(section, item, "The details", e.Details, profile.MaxBullet),
		}
		x.Start, x.End = r.span(section, item, e.Start, e.End)
		if x.School == "" && x.Degree == "" {
			if strings.TrimSpace(e.School+e.Degree) != "" {
				r.note(section, item, "No school or degree was left, so the entry was left out.")
			}
			continue
		}
		p.Education = append(p.Education, x)
	}
	p.Education = cut(r, section, "entries", p.Education, profile.MaxEducation, func(x profile.Education) string { return entry("", x.Degree, x.School) })
}

// projects reads a list of projects, or of Research entries (R93), which
// have the same fields and limits; noun and nouns name an entry and the
// list in issues.
func (r *reader) projects(section, noun, nouns string, in []modelProject, max int) []profile.Project {
	out := []profile.Project{}
	for i, pr := range in {
		item := entry(fmt.Sprintf("%s %d", capitalized(noun), i+1), pr.Name)
		x := profile.Project{
			Name:         r.text(section, item, "The name", pr.Name, profile.MaxShort),
			Description:  r.text(section, item, "The description", pr.Description, profile.MaxBullet),
			Technologies: r.list(section, item, "technology", "technologies", pr.Technologies, profile.MaxTechs, profile.MaxShort),
			Link:         r.link(section, item, pr.Link),
			Details:      r.list(section, item, "detail", "details", pr.Details, profile.MaxBullets, profile.MaxBullet),
		}
		if x.Name == "" {
			if x.Description != "" || len(x.Technologies) > 0 || len(x.Details) > 0 {
				r.note(section, "", "A %s with no name (%s) was left out.", noun, quote(entry("", x.Description, strings.Join(x.Technologies, ", "))))
			}
			continue
		}
		out = append(out, x)
	}
	return cut(r, section, nouns, out, max, func(x profile.Project) string { return x.Name })
}

// capitalized returns s with its first letter in upper case.
func capitalized(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func (r *reader) skills(p *profile.Profile, in []modelSkillGroup) {
	const section = sectionSkills
	for i, g := range in {
		item := entry(fmt.Sprintf("Group %d", i+1), g.Category)
		x := profile.SkillGroup{
			Category: r.text(section, item, "The group name", g.Category, profile.MaxShort),
			Items:    r.list(section, item, "skill", "skills", g.Items, profile.MaxSkillItems, profile.MaxShort),
		}
		if len(x.Items) > 0 {
			p.Skills = append(p.Skills, x)
		}
	}
	p.Skills = cut(r, section, "skill groups", p.Skills, profile.MaxSkillGroups, func(x profile.SkillGroup) string { return entry("unnamed", x.Category) })
}

func (r *reader) sections(p *profile.Profile, in []modelSection) {
	const section = sectionExtra
	for i, s := range in {
		item := entry(fmt.Sprintf("Section %d", i+1), s.Title)
		x := profile.Section{
			Title: r.text(section, item, "The title", s.Title, profile.MaxShort),
			Items: r.list(section, item, "item", "items", s.Items, profile.MaxSectionRows, profile.MaxBullet),
		}
		if len(x.Items) == 0 {
			continue
		}
		if x.Title == "" {
			r.note(section, "", "A section with no title (%s) was left out.", quote(strings.Join(x.Items, "; ")))
			continue
		}
		p.Sections = append(p.Sections, x)
	}
	p.Sections = cut(r, section, "sections", p.Sections, profile.MaxSections, func(x profile.Section) string { return x.Title })
}

// withScheme adds https:// to a bare domain ("github.com/x"). Anything with
// another scheme is left for validation to reject.
func withScheme(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.Contains(raw, "://") || strings.Contains(raw, ":") {
		return raw
	}
	if u, err := url.Parse("https://" + raw); err == nil && strings.Contains(u.Host, ".") {
		return u.String()
	}
	return raw
}
