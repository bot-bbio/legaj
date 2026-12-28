package profile

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// Tags name kinds of job ("Sales", "Research") on experiences, projects
// and Research entries (R92, R93, D95). The resume reader proposes up to
// two per job; projects and Research entries are tagged by hand only. A
// profile keeps a handful, so a letter's focus (R94) picks among kinds the
// user recognises.
const (
	MaxTags      = 4  // distinct tags in one profile
	MaxTagLength = 24 // characters in one tag
)

// Issue is one field a resume read left blank or one list entry it left
// out (R62), for the review step to list. A re-read's merge lists the tags
// it leaves out the same way (R92).
type Issue struct {
	Section string `json:"section"` // a Profile heading: About you, Links, Experience and so on
	Item    string `json:"item"`    // the entry ("Intern, AT&T"), or "" for the section itself
	What    string `json:"what"`    // what was blanked or left out, and why
}

// CleanTag trims a tag and collapses the spacing inside it.
func CleanTag(tag string) string { return strings.Join(strings.Fields(tag), " ") }

// TagKey is what makes two tags the same: case and spacing don't count.
func TagKey(tag string) string { return strings.ToLower(CleanTag(tag)) }

// cleanTags cleans each tag of one entry and drops blank ones and repeats.
func cleanTags(in []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, t := range in {
		t = CleanTag(t)
		if k := TagKey(t); t != "" && !seen[k] {
			seen[k] = true
			out = append(out, t)
		}
	}
	return out
}

// tagged is one entry's tags, with the entry named as issues name it.
type tagged struct {
	section, item string
	tags          *[]string
}

// taggedEntries lists the entries of p in the order their tags count
// (R92): projects and then Research entries, tagged by hand, first; then
// the jobs, newest first.
func taggedEntries(p *Profile) []tagged {
	out := make([]tagged, 0, len(p.Projects)+len(p.Research)+len(p.Experiences))
	for i := range p.Projects {
		out = append(out, tagged{sectionName(SectionProjects), p.Projects[i].Name, &p.Projects[i].Tags})
	}
	for i := range p.Research {
		out = append(out, tagged{sectionName(SectionResearch), p.Research[i].Name, &p.Research[i].Tags})
	}
	for _, i := range NewestFirst(p.Experiences) {
		e := &p.Experiences[i]
		out = append(out, tagged{sectionName(SectionExperience), entryName(e.Title, e.Company), &e.Tags})
	}
	return out
}

// entryName names an entry by its main fields ("Intern, AT&T").
func entryName(parts ...string) string {
	var keep []string
	for _, s := range parts {
		if s = strings.TrimSpace(s); s != "" {
			keep = append(keep, s)
		}
	}
	return strings.Join(keep, ", ")
}

// NewestFirst returns the indexes of exps, newest job first: current jobs,
// then by end date, or start date when there is none, latest first. A
// year-only date sorts before the months of its year; a job without dates
// sorts last. Ties keep the list order.
func NewestFirst(exps []Experience) []int {
	recency := func(e Experience) [3]int {
		d := e.End
		if d.IsZero() {
			d = e.Start
		}
		current := 0
		if e.Current {
			current = 1
		}
		return [3]int{current, d.Year, d.Month}
	}
	idx := make([]int, len(exps))
	for i := range idx {
		idx[i] = i
	}
	slices.SortStableFunc(idx, func(a, b int) int {
		ra, rb := recency(exps[a]), recency(exps[b])
		return cmp.Or(cmp.Compare(rb[0], ra[0]), cmp.Compare(rb[1], ra[1]), cmp.Compare(rb[2], ra[2]))
	})
	return idx
}

// unifyTags cleans every entry's tags and gives tags that differ only in
// case or spacing one spelling across the profile: prefer's, else the
// first in the order tags count.
func unifyTags(p *Profile, prefer []string) {
	spelling := map[string]string{}
	for _, t := range prefer {
		if k := TagKey(t); k != "" && spelling[k] == "" {
			spelling[k] = CleanTag(t)
		}
	}
	for _, e := range taggedEntries(p) {
		list := cleanTags(*e.tags)
		for i, t := range list {
			if s, ok := spelling[TagKey(t)]; ok {
				list[i] = s
			} else {
				spelling[TagKey(t)] = t
			}
		}
		*e.tags = list
	}
}

// Tags returns the distinct tags of a normalized profile, in the order
// they count (R92).
func Tags(p Profile) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, e := range taggedEntries(&p) {
		for _, t := range *e.tags {
			if k := TagKey(t); !seen[k] {
				seen[k] = true
				out = append(out, t)
			}
		}
	}
	return out
}

// CapTags keeps at most MaxTags distinct tags in p and returns an issue
// for each tag it takes off an entry. The tags in keep count first and
// keep their spelling; then the others, in the order tags count. It never
// fails: a resume read and a re-read drop tags rather than refuse (R92,
// R62).
func CapTags(p *Profile, keep []string) []Issue {
	unifyTags(p, keep)
	present := map[string]string{}
	for _, t := range Tags(*p) {
		present[TagKey(t)] = t
	}
	kept := map[string]bool{}
	var names []string
	admit := func(t string) {
		if k := TagKey(t); !kept[k] && len(kept) < MaxTags {
			kept[k] = true
			names = append(names, t)
		}
	}
	for _, t := range keep {
		if s, ok := present[TagKey(t)]; ok {
			admit(s)
		}
	}
	for _, t := range Tags(*p) {
		admit(t)
	}
	issues := []Issue{}
	for _, e := range taggedEntries(p) {
		list := []string{}
		for _, t := range *e.tags {
			if kept[TagKey(t)] {
				list = append(list, t)
				continue
			}
			issues = append(issues, Issue{Section: e.section, Item: e.item, What: fmt.Sprintf(
				"The tag %s was left out: a profile keeps at most %d tags (%s).", quoteTag(t), MaxTags, strings.Join(names, ", "))})
		}
		*e.tags = list
	}
	return issues
}

func quoteTag(t string) string { return "“" + t + "”" }

// validateTagLengths refuses a tag over MaxTagLength.
func validateTagLengths(p Profile) error {
	for _, e := range taggedEntries(&p) {
		for _, t := range *e.tags {
			if TooLong(t, MaxTagLength) {
				return invalid("The tag %s is too long: a tag has at most %d characters.", quoteTag(t), MaxTagLength)
			}
		}
	}
	return nil
}

// validateTagCount refuses a profile with more than MaxTags distinct tags,
// naming the ones it has (R92).
func validateTagCount(p Profile) error {
	if tags := Tags(p); len(tags) > MaxTags {
		return invalid("A profile keeps at most %d tags, and this one has %d: %s. Reuse one of them, or remove one first.", MaxTags, len(tags), strings.Join(tags, ", "))
	}
	return nil
}
