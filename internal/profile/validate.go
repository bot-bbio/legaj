package profile

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/bot-bbio/legaj/internal/apperr"
)

// Limits keep the profile (and every prompt built from it) a sane size.
// The exported ones are also applied field by field by the resume reader
// (R62).
const (
	MaxShort       = 200  // names, titles, places, single skills
	MaxBullet      = 1000 // one bullet, one details paragraph, one URL
	MaxSummary     = 4000
	maxExperiences = 50 // R8 caps an import at 20; manual editing allows more
	MaxEducation   = 20
	MaxBullets     = 30 // per experience
	MaxSkillGroups = 30
	MaxSkillItems  = 100 // per group
	MaxLinks       = 10  // other links, besides the three named ones
	MaxProjects    = 20
	MaxResearch    = MaxProjects // research entries have a project's limits (R93)
	MaxTechs       = 30          // per project
	MaxGPA         = 20
	MaxSections    = 10
	MaxSectionRows = 30   // items per section
	minYear        = 1800 // early enough for A5's 1842 test dates
	maxYear        = 2100
	maxIDLen       = 32
)

// normalize trims every string, drops empty bullets, skill items, skill
// groups and sections (R9, R60), cleans tags and gives each one spelling
// (R92), and replaces nil lists with empty ones.
func normalize(p Profile) Profile {
	t := strings.TrimSpace
	p.FullName, p.Email, p.Phone, p.Location = t(p.FullName), t(p.Email), t(p.Phone), t(p.Location)
	p.Headline, p.TargetRole, p.Summary = t(p.Headline), t(p.TargetRole), t(p.Summary)
	p.LinkedIn, p.GitHub, p.Website = t(p.LinkedIn), t(p.GitHub), t(p.Website)

	links := []Link{}
	for _, l := range p.Links {
		l.Label, l.URL = t(l.Label), t(l.URL)
		if l.URL != "" {
			links = append(links, l)
		}
	}
	p.Links = links

	exps := make([]Experience, 0, len(p.Experiences))
	for _, e := range p.Experiences {
		e.ID, e.Company, e.Title, e.Location = t(e.ID), t(e.Company), t(e.Title), t(e.Location)
		e.Bullets = nonEmpty(e.Bullets)
		exps = append(exps, e)
	}
	p.Experiences = exps

	edu := make([]Education, 0, len(p.Education))
	for _, e := range p.Education {
		e.ID, e.School, e.Degree, e.Field, e.Location, e.Details = t(e.ID), t(e.School), t(e.Degree), t(e.Field), t(e.Location), t(e.Details)
		e.GPA = t(e.GPA)
		edu = append(edu, e)
	}
	p.Education = edu

	p.Projects, p.Research = normalizeProjects(p.Projects), normalizeProjects(p.Research)
	unifyTags(&p, nil) // cleans every entry's tags, nil lists included

	skills := []SkillGroup{}
	for _, g := range p.Skills {
		g.Category = t(g.Category)
		g.Items = nonEmpty(g.Items)
		if len(g.Items) > 0 {
			skills = append(skills, g)
		}
	}
	p.Skills = skills

	sections := []Section{}
	for _, s := range p.Sections {
		s.ID, s.Title = t(s.ID), t(s.Title)
		s.Items = nonEmpty(s.Items)
		if len(s.Items) > 0 {
			sections = append(sections, s)
		}
	}
	p.Sections = sections
	return p
}

// normalizeProjects trims a project list's text and drops its empty
// technologies and details; Research entries are cleaned the same way.
func normalizeProjects(in []Project) []Project {
	t := strings.TrimSpace
	out := make([]Project, 0, len(in))
	for _, pr := range in {
		pr.ID, pr.Name, pr.Description, pr.Link = t(pr.ID), t(pr.Name), t(pr.Description), t(pr.Link)
		pr.Technologies, pr.Details = nonEmpty(pr.Technologies), nonEmpty(pr.Details)
		out = append(out, pr)
	}
	return out
}

func nonEmpty(in []string) []string {
	out := []string{}
	for _, s := range in {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

var emailRE = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

func invalid(format string, args ...any) error {
	return apperr.New(apperr.CodeInvalid, fmt.Sprintf(format, args...))
}

// TooLong reports whether s has more than limit characters.
func TooLong(s string, limit int) bool { return utf8.RuneCountInString(s) > limit }

// IsEmail reports whether s looks like an email address.
func IsEmail(s string) bool { return emailRE.MatchString(s) }

// IsWebURL accepts an absolute http(s) address of at most MaxBullet
// characters: the rule for every link in the profile.
func IsWebURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" && !TooLong(s, MaxBullet)
}

// Validate checks a normalized profile. Messages name the item to fix.
func Validate(p Profile) error {
	if err := validateFields(p); err != nil {
		return err
	}
	return validateTagCount(p)
}

// validateFields is Validate without the profile's tag count, which a
// re-read's merge caps instead of refusing (R92).
func validateFields(p Profile) error {
	if err := validateTagLengths(p); err != nil {
		return err
	}
	for name, v := range map[string]string{"Name": p.FullName, "Phone": p.Phone, "Location": p.Location, "Headline": p.Headline, "Target role": p.TargetRole, "Email": p.Email} {
		if TooLong(v, MaxShort) {
			return invalid("%s is too long (at most %d characters).", name, MaxShort)
		}
	}
	if TooLong(p.Summary, MaxSummary) {
		return invalid("Summary is too long (at most %d characters).", MaxSummary)
	}
	if p.Email != "" && !IsEmail(p.Email) {
		return invalid("That email address doesn't look right.")
	}
	if len(p.Links) > MaxLinks {
		return invalid("Keep it to %d links.", MaxLinks)
	}
	for _, named := range []struct{ name, url string }{{"LinkedIn", p.LinkedIn}, {"GitHub", p.GitHub}, {"Website", p.Website}} {
		if named.url != "" && !IsWebURL(named.url) {
			return invalid("%s must be a web address starting with https://.", named.name)
		}
	}
	for i, l := range p.Links {
		if !IsWebURL(l.URL) || TooLong(l.Label, MaxShort) {
			return invalid("Link %d must be a web address starting with https://.", i+1)
		}
	}
	if len(p.Experiences) > maxExperiences {
		return invalid("Keep it to %d experiences.", maxExperiences)
	}
	for i, e := range p.Experiences {
		n := i + 1
		if e.Company == "" && e.Title == "" {
			return invalid("Experience %d needs a company or a title.", n)
		}
		if TooLong(e.Company, MaxShort) || TooLong(e.Title, MaxShort) || TooLong(e.Location, MaxShort) || TooLong(e.ID, maxIDLen) {
			return invalid("Experience %d has a field that's too long.", n)
		}
		if err := checkRange(e.Start, e.End); err != nil {
			return invalid("Experience %d: %s", n, err.Error())
		}
		if e.Current && !e.End.IsZero() {
			return invalid("Experience %d is marked current, so it can't have an end date.", n)
		}
		if len(e.Bullets) > MaxBullets {
			return invalid("Experience %d has more than %d bullets.", n, MaxBullets)
		}
		for _, b := range e.Bullets {
			if TooLong(b, MaxBullet) {
				return invalid("Experience %d has a bullet over %d characters.", n, MaxBullet)
			}
		}
	}
	if len(p.Education) > MaxEducation {
		return invalid("Keep it to %d education entries.", MaxEducation)
	}
	for i, e := range p.Education {
		n := i + 1
		if e.School == "" && e.Degree == "" {
			return invalid("Education %d needs a school or a degree.", n)
		}
		if TooLong(e.School, MaxShort) || TooLong(e.Degree, MaxShort) || TooLong(e.Field, MaxShort) || TooLong(e.Location, MaxShort) || TooLong(e.Details, MaxBullet) || TooLong(e.ID, maxIDLen) {
			return invalid("Education %d has a field that's too long.", n)
		}
		if TooLong(e.GPA, MaxGPA) {
			return invalid("Education %d: the GPA is too long (at most %d characters).", n, MaxGPA)
		}
		if err := checkRange(e.Start, e.End); err != nil {
			return invalid("Education %d: %s", n, err.Error())
		}
	}
	if err := validateProjects(p.Projects, MaxProjects, "Project", "projects"); err != nil {
		return err
	}
	if err := validateProjects(p.Research, MaxResearch, "Research entry", "research entries"); err != nil {
		return err
	}
	if len(p.Skills) > MaxSkillGroups {
		return invalid("Keep it to %d skill groups.", MaxSkillGroups)
	}
	for i, g := range p.Skills {
		if TooLong(g.Category, MaxShort) || len(g.Items) > MaxSkillItems {
			return invalid("Skill group %d is too large.", i+1)
		}
		for _, s := range g.Items {
			if TooLong(s, MaxShort) {
				return invalid("Skill group %d has a skill over %d characters.", i+1, MaxShort)
			}
		}
	}
	return validateSections(p.Sections)
}

// validateProjects checks a list of projects, or of Research entries
// (R93), which have the same fields and limits. Messages name an entry as
// noun and the list as nouns ("Research entry 2", "research entries").
func validateProjects(projects []Project, max int, noun, nouns string) error {
	if len(projects) > max {
		return invalid("Keep it to %d %s.", max, nouns)
	}
	for i, pr := range projects {
		n := i + 1
		if pr.Name == "" {
			return invalid("%s %d needs a name.", noun, n)
		}
		if TooLong(pr.Name, MaxShort) || TooLong(pr.Description, MaxBullet) || TooLong(pr.ID, maxIDLen) {
			return invalid("%s %d has a field that's too long.", noun, n)
		}
		if pr.Link != "" && !IsWebURL(pr.Link) {
			return invalid("%s %d: the link must be a web address starting with https://.", noun, n)
		}
		if len(pr.Technologies) > MaxTechs {
			return invalid("%s %d lists more than %d technologies.", noun, n, MaxTechs)
		}
		for _, tech := range pr.Technologies {
			if TooLong(tech, MaxShort) {
				return invalid("%s %d has a technology over %d characters.", noun, n, MaxShort)
			}
		}
		if len(pr.Details) > MaxBullets {
			return invalid("%s %d has more than %d details.", noun, n, MaxBullets)
		}
		for _, d := range pr.Details {
			if TooLong(d, MaxBullet) {
				return invalid("%s %d has a detail over %d characters.", noun, n, MaxBullet)
			}
		}
	}
	return nil
}

func validateSections(sections []Section) error {
	if len(sections) > MaxSections {
		return invalid("Keep it to %d extra sections.", MaxSections)
	}
	for i, s := range sections {
		n := i + 1
		if s.Title == "" {
			return invalid("Section %d needs a title.", n)
		}
		if TooLong(s.Title, MaxShort) || TooLong(s.ID, maxIDLen) {
			return invalid("Section %d has a title that's too long.", n)
		}
		if len(s.Items) > MaxSectionRows {
			return invalid("Section %d has more than %d items.", n, MaxSectionRows)
		}
		for _, item := range s.Items {
			if TooLong(item, MaxBullet) {
				return invalid("Section %d has an item over %d characters.", n, MaxBullet)
			}
		}
	}
	return nil
}

func (d YearMonth) validate() error {
	if d.IsZero() {
		return nil
	}
	if d.Year < minYear || d.Year > maxYear {
		return fmt.Errorf("the year must be between %d and %d", minYear, maxYear)
	}
	if d.Month < 0 || d.Month > 12 {
		return fmt.Errorf("the month must be 1-12")
	}
	return nil
}

func checkRange(start, end YearMonth) error {
	if start.Year == 0 && start.Month != 0 || end.Year == 0 && end.Month != 0 {
		return fmt.Errorf("a month needs a year")
	}
	if err := start.validate(); err != nil {
		return fmt.Errorf("start date: %w", err)
	}
	if err := end.validate(); err != nil {
		return fmt.Errorf("end date: %w", err)
	}
	if !start.IsZero() && !end.IsZero() && end.Before(start) {
		return fmt.Errorf("the end date is before the start date")
	}
	return nil
}
