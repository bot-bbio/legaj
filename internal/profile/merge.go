package profile

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"

	"github.com/bot-bbio/legaj/internal/apperr"
)

// SectionID names a part of the profile that a re-read compares as one
// (R64).
type SectionID string

// The sections, in the order the review shows them.
const (
	SectionAbout      SectionID = "about" // name, contact details, headline, summary
	SectionLinks      SectionID = "links" // LinkedIn, GitHub, Website and other links
	SectionExperience SectionID = "experience"
	SectionEducation  SectionID = "education"
	SectionProjects   SectionID = "projects"
	SectionResearch   SectionID = "research" // R93
	SectionSkills     SectionID = "skills"
	SectionExtra      SectionID = "sections" // the extra titled sections
)

// SectionIDs lists every section in display order.
var SectionIDs = []SectionID{SectionAbout, SectionLinks, SectionExperience, SectionEducation, SectionProjects, SectionResearch, SectionSkills, SectionExtra}

// Choice is what a re-read does with one section.
type Choice string

const (
	ChoiceNow  Choice = "now"  // keep what is saved
	ChoiceNew  Choice = "new"  // take the new read
	ChoiceBoth Choice = "both" // keep what is saved and add the read's new entries (lists only)
)

// Baseline holds a hash of each section as the last resume read gave it.
// A section whose hash differs now was edited by hand since (✎).
type Baseline map[SectionID]string

// SectionCompare is one section of a re-read comparison.
type SectionCompare struct {
	ID      SectionID `json:"id"`
	List    bool      `json:"list"`    // "both" is offered
	Edited  bool      `json:"edited"`  // ✎ changed by hand since the last read
	Same    bool      `json:"same"`    // the read gives back what is saved
	Default Choice    `json:"default"` // the preselected choice
}

// sectionOf returns one section's content without IDs, which saving
// assigns and which are not part of what a resume says.
func sectionOf(p Profile, id SectionID) any {
	switch id {
	case SectionAbout:
		return []string{p.FullName, p.Email, p.Phone, p.Location, p.Headline, p.Summary}
	case SectionLinks:
		return struct {
			Named []string
			Links []Link
		}{[]string{p.LinkedIn, p.GitHub, p.Website}, p.Links}
	case SectionExperience:
		out := make([]hashedExperience, len(p.Experiences))
		for i, e := range p.Experiences {
			e.ID = ""
			out[i] = hashedExperience{e, e.Tags}
		}
		return out
	case SectionEducation:
		out := make([]Education, len(p.Education))
		for i, e := range p.Education {
			e.ID = ""
			out[i] = e
		}
		return out
	case SectionProjects:
		return hashedProjects(p.Projects)
	case SectionResearch:
		return hashedProjects(p.Research)
	case SectionSkills:
		return p.Skills
	default:
		out := make([]Section, len(p.Sections))
		for i, e := range p.Sections {
			e.ID = ""
			out[i] = e
		}
		return out
	}
}

// hashedExperience and hashedProject leave empty tags out of a section's
// hash (the outer field hides the embedded one), so a section saved before
// tags existed still matches its baseline and the upgrade marks nothing
// as edited by hand (R64, R92).
type hashedExperience struct {
	Experience
	Tags []string `json:"tags,omitempty"`
}

type hashedProject struct {
	Project
	Tags []string `json:"tags,omitempty"`
}

// hashedProjects is a project list as its section hashes it: no IDs, and
// no empty tags. Research entries hash the same way (R93).
func hashedProjects(in []Project) []hashedProject {
	out := make([]hashedProject, len(in))
	for i, e := range in {
		e.ID = ""
		out[i] = hashedProject{e, e.Tags}
	}
	return out
}

func hashOf(p Profile, id SectionID) string {
	b, _ := json.Marshal(sectionOf(p, id)) // plain structs: never fails
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// emptyHashes is each section's hash in an empty profile.
var emptyHashes = Hashes(Profile{})

// Hashes returns the baseline of p: a hash of each section, after
// normalizing, so spacing and blank entries don't count.
func Hashes(p Profile) Baseline {
	p = normalize(p)
	out := Baseline{}
	for _, id := range SectionIDs {
		out[id] = hashOf(p, id)
	}
	return out
}

// Compare sets up a re-read of read against the saved profile now (R64).
// last is the baseline of the last read, or nil when there is none (every
// V2 profile), in which case every non-empty section counts as edited
// (P-F8). An edited section defaults to now, the others to new; a section
// the read has nothing for, or gives back unchanged, defaults to now
// (D67), so a re-read never empties a section by default.
func Compare(now, read Profile, last Baseline) []SectionCompare {
	nowH, readH := Hashes(now), Hashes(read)
	out := make([]SectionCompare, 0, len(SectionIDs))
	for _, id := range SectionIDs {
		c := SectionCompare{ID: id, List: id != SectionAbout, Same: nowH[id] == readH[id]}
		if base, ok := last[id]; ok {
			c.Edited = nowH[id] != base
		} else {
			c.Edited = nowH[id] != emptyHashes[id]
		}
		c.Default = ChoiceNew
		if c.Edited || c.Same || readH[id] == emptyHashes[id] {
			c.Default = ChoiceNow
		}
		out = append(out, c)
	}
	return out
}

// Merge applies a re-read's choices and returns the profile for the
// review step, with the read's tags it left out; nothing is saved. A
// section without a choice keeps what is saved. The target role is the
// user's own words and always stays (U1).
func Merge(now, read Profile, choices map[SectionID]Choice) (Profile, []Issue, error) {
	now, read = normalize(now), normalize(read)
	for id, c := range choices {
		if !knownSection(id) {
			return Profile{}, nil, invalid("LeGaJ doesn't know the section %q.", string(id))
		}
		switch c {
		case ChoiceNow, ChoiceNew:
		case ChoiceBoth:
			if id == SectionAbout {
				return Profile{}, nil, invalid("About you can't keep both: choose now or new.")
			}
		default:
			return Profile{}, nil, invalid("Choose now, new or both for %s.", sectionName(id))
		}
	}
	out := now
	for _, id := range SectionIDs {
		switch choices[id] {
		case ChoiceNew:
			take(&out, read, id)
		case ChoiceBoth:
			both(&out, read, id)
		}
		if err := validateFields(out); err != nil {
			return Profile{}, nil, invalid("Keeping %s that way doesn't fit: %s Choose now or new for %s.", sectionName(id), apperr.UserMessage(err), sectionName(id))
		}
	}
	// Over the tag cap the saved tags count first; the read's extras are
	// dropped and listed, never refused (R92).
	issues := CapTags(&out, Tags(now))
	return out, issues, nil
}

func knownSection(id SectionID) bool {
	for _, s := range SectionIDs {
		if s == id {
			return true
		}
	}
	return false
}

func sectionName(id SectionID) string {
	switch id {
	case SectionAbout:
		return "About you"
	case SectionLinks:
		return "Links"
	case SectionExperience:
		return "Experience"
	case SectionEducation:
		return "Education"
	case SectionProjects:
		return "Projects"
	case SectionResearch:
		return "Research"
	case SectionSkills:
		return "Skills"
	default:
		return "Extra sections"
	}
}

// take replaces one section of p with read's.
func take(p *Profile, read Profile, id SectionID) {
	switch id {
	case SectionAbout:
		p.FullName, p.Email, p.Phone, p.Location, p.Headline, p.Summary = read.FullName, read.Email, read.Phone, read.Location, read.Headline, read.Summary
	case SectionLinks:
		p.LinkedIn, p.GitHub, p.Website, p.Links = read.LinkedIn, read.GitHub, read.Website, read.Links
	case SectionExperience:
		p.Experiences = read.Experiences
	case SectionEducation:
		p.Education = read.Education
	case SectionProjects:
		p.Projects = read.Projects
	case SectionResearch:
		p.Research = read.Research
	case SectionSkills:
		p.Skills = read.Skills
	case SectionExtra:
		p.Sections = keepSectionIDs(p.Sections, read.Sections)
	}
}

// keepSectionIDs gives a read section the ID of a saved section with the
// same title (case and spacing aside): the saved ones' IDs in their order,
// each once. What names a section by its ID, the resume's groups (R121),
// still finds it after a re-read. Any other section gets a new ID when the
// profile is saved.
func keepSectionIDs(have, read []Section) []Section {
	ids := map[string][]string{}
	for _, s := range have {
		if s.ID != "" {
			k := key(s.Title)
			ids[k] = append(ids[k], s.ID)
		}
	}
	out := slices.Clone(read)
	for i := range out {
		k := key(out[i].Title)
		if q := ids[k]; out[i].ID == "" && len(q) > 0 {
			out[i].ID, ids[k] = q[0], q[1:]
		}
	}
	return out
}

// key normalizes text for matching entries: case and spacing don't count.
func key(parts ...string) string {
	for i, s := range parts {
		parts[i] = strings.Join(strings.Fields(strings.ToLower(s)), " ")
	}
	return strings.Join(parts, "\x1f")
}

// appendNew appends the entries of read whose key is not in have.
func appendNew[T any](have, read []T, keyOf func(T) string) []T {
	seen := map[string]bool{}
	for _, x := range have {
		seen[keyOf(x)] = true
	}
	out := append([]T{}, have...)
	for _, x := range read {
		if k := keyOf(x); !seen[k] {
			seen[k] = true
			out = append(out, x)
		}
	}
	return out
}

// mergeItems adds the items of read not already in have, by key.
func mergeItems(have, read []string) []string {
	return appendNew(have, read, func(s string) string { return key(s) })
}

// both keeps one section of p and adds read's entries that aren't there.
func both(p *Profile, read Profile, id SectionID) {
	switch id {
	case SectionLinks:
		if p.LinkedIn == "" {
			p.LinkedIn = read.LinkedIn
		}
		if p.GitHub == "" {
			p.GitHub = read.GitHub
		}
		if p.Website == "" {
			p.Website = read.Website
		}
		named := map[string]bool{key(p.LinkedIn): true, key(p.GitHub): true, key(p.Website): true}
		var others []Link
		for _, l := range read.Links {
			if !named[key(l.URL)] {
				others = append(others, l)
			}
		}
		p.Links = appendNew(p.Links, others, func(l Link) string { return key(l.URL) })
	case SectionExperience:
		p.Experiences = appendNew(p.Experiences, read.Experiences, func(e Experience) string { return key(e.Company, e.Title, e.Start.String()) })
	case SectionEducation:
		p.Education = appendNew(p.Education, read.Education, func(e Education) string { return key(e.School, e.Degree) })
	case SectionProjects:
		p.Projects = appendNew(p.Projects, read.Projects, func(e Project) string { return key(e.Name) })
	case SectionResearch:
		p.Research = appendNew(p.Research, read.Research, func(e Project) string { return key(e.Name) })
	case SectionSkills:
		groups := append([]SkillGroup{}, p.Skills...)
		for _, g := range read.Skills {
			if i := indexOf(groups, func(h SkillGroup) bool { return key(h.Category) == key(g.Category) }); i >= 0 {
				groups[i].Items = mergeItems(groups[i].Items, g.Items)
			} else {
				groups = append(groups, g)
			}
		}
		p.Skills = groups
	case SectionExtra:
		sections := append([]Section{}, p.Sections...)
		for _, s := range read.Sections {
			if i := indexOf(sections, func(h Section) bool { return key(h.Title) == key(s.Title) }); i >= 0 {
				sections[i].Items = mergeItems(sections[i].Items, s.Items)
			} else {
				sections = append(sections, s)
			}
		}
		p.Sections = sections
	}
}

func indexOf[T any](xs []T, match func(T) bool) int {
	for i, x := range xs {
		if match(x) {
			return i
		}
	}
	return -1
}
