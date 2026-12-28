package profile_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/profile"
)

// tagsOf lists every entry's tags: projects first, then experiences, in
// list order.
func tagsOf(p profile.Profile) [][]string {
	var out [][]string
	for _, pr := range p.Projects {
		out = append(out, pr.Tags)
	}
	for _, e := range p.Experiences {
		out = append(out, e.Tags)
	}
	return out
}

// TestR92_TagsCleanedAndMergedOnSave: each tag is trimmed with its spacing
// collapsed, repeats on one entry go, and tags that differ only in case or
// spacing take one spelling across the profile: the first in the order
// tags count (projects, then the newest jobs).
func TestR92_TagsCleanedAndMergedOnSave(t *testing.T) {
	s, _ := newService(t)
	p := sample()
	p.Experiences = []profile.Experience{
		{Company: "Old Co", Title: "Clerk", Start: ym(2015, 0), End: ym(2017, 0), Tags: []string{"  customer   success ", "SALES"}},
		{Company: "New Co", Title: "Lead", Current: true, Start: ym(2020, 0), Tags: []string{"Sales", "sales", " ", "Research"}},
	}
	p.Projects = []profile.Project{{Name: "Survey", Tags: []string{"research "}}}
	got := save(t, s, p)
	want := [][]string{{"research"}, {"customer success", "Sales"}, {"Sales", "research"}}
	if !reflect.DeepEqual(tagsOf(got), want) {
		t.Fatalf("tags = %q, want %q", tagsOf(got), want)
	}
	again, err := s.Get(ctx)
	if err != nil || !reflect.DeepEqual(tagsOf(again), want) {
		t.Fatalf("read back %q (%v), want %q", tagsOf(again), err, want)
	}
	// An entry saved without tags reads back with an empty list, not nil.
	p.Experiences[0].Tags, p.Experiences[1].Tags, p.Projects[0].Tags = nil, nil, nil
	if got := save(t, s, p); got.Experiences[0].Tags == nil || got.Projects[0].Tags == nil {
		t.Fatalf("nil tags kept: %#v %#v", got.Experiences[0].Tags, got.Projects[0].Tags)
	}
}

// TestR92_FifthTagRefused: a profile keeps at most 4 distinct tags; a
// fifth is refused with a message naming the ones it has. Tags that
// differ only in case are one tag. A tag over 24 characters is refused.
func TestR92_FifthTagRefused(t *testing.T) {
	s, _ := newService(t)
	p := sample()
	p.Experiences[0].Tags = []string{"Sales", "research"}
	p.Projects = []profile.Project{{Name: "Survey", Tags: []string{"Design", "Research", "Support"}}}
	save(t, s, p) // four tags: research and Research are one

	p.Projects[0].Tags = append(p.Projects[0].Tags, "Teaching")
	_, err := s.Save(ctx, p)
	msg := apperr.UserMessage(err)
	if apperr.CodeOf(err) != apperr.CodeInvalid || !strings.Contains(msg, "at most 4 tags") {
		t.Fatalf("a fifth tag: err = %v", err)
	}
	for _, tag := range []string{"Design", "Research", "Support", "Sales"} {
		if !strings.Contains(msg, tag) {
			t.Errorf("the message doesn't name %s: %q", tag, msg)
		}
	}

	p.Projects[0].Tags = []string{strings.Repeat("x", profile.MaxTagLength)}
	save(t, s, p)
	p.Projects[0].Tags = []string{strings.Repeat("x", profile.MaxTagLength+1)}
	if _, err := s.Save(ctx, p); apperr.CodeOf(err) != apperr.CodeInvalid || !strings.Contains(apperr.UserMessage(err), "24 characters") {
		t.Fatalf("a 25-character tag: err = %v", err)
	}
	if profile.MaxTags != 4 || profile.MaxTagLength != 24 {
		t.Fatalf("limits %d, %d: R92 says 4 tags of at most 24 characters", profile.MaxTags, profile.MaxTagLength)
	}
}

// TestR92_CapCountsHandTagsFirst: over the cap, the tags on projects (set
// by hand) count first, then the newest jobs'; each tag left out is an
// issue naming its entry.
func TestR92_CapCountsHandTagsFirst(t *testing.T) {
	p := profile.Profile{
		Experiences: []profile.Experience{
			{Company: "Old Co", Title: "Clerk", Start: ym(2015, 0), End: ym(2017, 0), Tags: []string{"Support", "Ops"}},
			{Company: "Now Co", Title: "Lead", Current: true, Start: ym(2021, 0), Tags: []string{"Sales", "Ops"}},
			{Company: "Mid Co", Title: "Analyst", Start: ym(2018, 0), End: ym(2020, 6), Tags: []string{"Data"}},
		},
		Projects: []profile.Project{{Name: "Survey", Tags: []string{"Research"}}},
	}
	issues := profile.CapTags(&p, nil)
	want := [][]string{{"Research"}, {"Ops"}, {"Sales", "Ops"}, {"Data"}}
	if !reflect.DeepEqual(tagsOf(p), want) {
		t.Fatalf("tags = %q, want %q", tagsOf(p), want)
	}
	if len(issues) != 1 {
		t.Fatalf("issues = %+v, want one for Support", issues)
	}
	is := issues[0]
	if is.Section != "Experience" || is.Item != "Clerk, Old Co" || !strings.Contains(is.What, "“Support”") || !strings.Contains(is.What, "at most 4 tags") {
		t.Fatalf("issue = %+v", is)
	}
	// Ops stays on the old job: the tag is one of the four. Under the cap
	// nothing changes.
	under := profile.Profile{Experiences: []profile.Experience{{Title: "Lead", Tags: []string{"Sales"}}}}
	if issues := profile.CapTags(&under, nil); len(issues) != 0 || !reflect.DeepEqual(under.Experiences[0].Tags, []string{"Sales"}) {
		t.Fatalf("under the cap: %+v, %q", issues, under.Experiences[0].Tags)
	}
	// Tags named in keep count before all others, wherever they are, and
	// keep's spelling wins.
	p = profile.Profile{Experiences: []profile.Experience{
		{Title: "New", Current: true, Tags: []string{"A", "B"}},
		{Title: "Old", End: ym(2010, 0), Tags: []string{"C", "D", "E"}},
	}}
	profile.CapTags(&p, []string{"e"})
	if got := tagsOf(p); !reflect.DeepEqual(got, [][]string{{"A", "B"}, {"C", "e"}}) {
		t.Fatalf("with E kept: %q", got)
	}
}

// TestR92_NewestJobsCountFirst: which job is newest, for the cap. In each
// case the second job is the newer, so its two tags count before the
// first job's three and the first job loses its last.
func TestR92_NewestJobsCountFirst(t *testing.T) {
	for name, c := range map[string]struct{ older, newer profile.Experience }{
		"a current job before an ended one": {
			profile.Experience{Start: ym(2018, 0), End: ym(2020, 0)}, profile.Experience{Current: true, Start: ym(2010, 0)}},
		"the end date, not the start": {
			profile.Experience{Start: ym(2015, 0), End: ym(2016, 0)}, profile.Experience{Start: ym(2010, 0), End: ym(2022, 0)}},
		"a month after its year alone": {
			profile.Experience{End: ym(2020, 0)}, profile.Experience{End: ym(2020, 6)}},
		"no end date: the start counts": {
			profile.Experience{Start: ym(2010, 0), End: ym(2012, 0)}, profile.Experience{Start: ym(2015, 0)}},
		"a job without dates is the oldest": {
			profile.Experience{}, profile.Experience{Start: ym(1999, 0)}},
	} {
		older, newer := c.older, c.newer
		older.Title, older.Tags = "Older", []string{"A", "B", "C"}
		newer.Title, newer.Tags = "Newer", []string{"D", "E"}
		p := profile.Profile{Experiences: []profile.Experience{older, newer}}
		issues := profile.CapTags(&p, nil)
		if got := tagsOf(p); !reflect.DeepEqual(got, [][]string{{"A", "B"}, {"D", "E"}}) || len(issues) != 1 || issues[0].Item != "Older" {
			t.Errorf("%s: tags %q, issues %+v", name, got, issues)
		}
	}
}

// TestR92_ReReadOverTheCapDropsExtrasAsIssues: a re-read never refuses
// over tags. The saved tags count first, then the read's, newest job
// first; the read's extras are dropped and listed.
func TestR92_ReReadOverTheCapDropsExtrasAsIssues(t *testing.T) {
	now := saved()
	now.Projects = []profile.Project{{Name: "Survey", Tags: []string{"Design", "Writing"}}}
	now.Experiences[0].Tags = []string{"Sales"}
	read := reread()
	read.Experiences = []profile.Experience{
		{Company: "Royal Society", Title: "Guest", Current: true, Start: ym(1843, 0), Tags: []string{"sales", "Research"}},
		{Company: "Babbage & Co", Title: "Clerk", Start: ym(1840, 0), End: ym(1841, 0), Tags: []string{"Support"}},
	}
	for _, c := range []profile.Choice{profile.ChoiceBoth, profile.ChoiceNew} {
		out, issues, err := profile.Merge(now, read, map[profile.SectionID]profile.Choice{profile.SectionExperience: c})
		if err != nil {
			t.Fatalf("%s: the re-read refused: %v", c, err)
		}
		kept := map[string]bool{}
		for _, list := range tagsOf(out) {
			for _, tag := range list {
				kept[tag] = true
			}
		}
		want := map[string]bool{"Design": true, "Writing": true, "Sales": true, "Research": true}
		if !reflect.DeepEqual(kept, want) {
			t.Errorf("%s: tags %v, want %v", c, kept, want)
		}
		if len(issues) != 1 || issues[0].Section != "Experience" || issues[0].Item != "Clerk, Babbage & Co" || !strings.Contains(issues[0].What, "“Support”") {
			t.Errorf("%s: issues = %+v", c, issues)
		}
		if _, err := profile.Clean(out); err != nil {
			t.Errorf("%s: the result can't be saved: %v", c, err)
		}
	}
	// Under the cap, a merge lists nothing.
	if _, issues, err := profile.Merge(saved(), reread(), choose(profile.ChoiceNew)); err != nil || len(issues) != 0 {
		t.Fatalf("plain merge: %+v, %v", issues, err)
	}
}

// TestR64_ReReadComparesTags: an experience's or a project's tags are part
// of it: a tag added by hand is an edit, and a read that differs only in
// tags is not the same. A section saved before tags existed still matches
// its baseline, so the upgrade marks nothing as edited.
func TestR64_ReReadComparesTags(t *testing.T) {
	last := profile.Hashes(saved())
	now := saved()
	now.Experiences[0].Tags = []string{"Research"}
	now.Projects[0].Tags = []string{"Design"}
	for _, c := range profile.Compare(now, saved(), last) {
		changed := c.ID == profile.SectionExperience || c.ID == profile.SectionProjects
		if c.Edited != changed || c.Same == changed {
			t.Errorf("%s: edited %v, same %v", c.ID, c.Edited, c.Same)
		}
	}

	// The hashes of untagged entries, as they were before R92.
	type oldExperience struct {
		ID       string            `json:"id"`
		Company  string            `json:"company"`
		Title    string            `json:"title"`
		Location string            `json:"location"`
		Start    profile.YearMonth `json:"start"`
		End      profile.YearMonth `json:"end"`
		Current  bool              `json:"current"`
		Bullets  []string          `json:"bullets"`
	}
	type oldProject struct {
		ID           string   `json:"id"`
		Name         string   `json:"name"`
		Description  string   `json:"description"`
		Technologies []string `json:"technologies"`
		Link         string   `json:"link"`
		Details      []string `json:"details"`
	}
	hash := func(v any) string {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(b)
		return hex.EncodeToString(sum[:])
	}
	p := saved()
	var exps []oldExperience
	for _, e := range p.Experiences {
		exps = append(exps, oldExperience{Company: e.Company, Title: e.Title, Location: e.Location, Start: e.Start, End: e.End, Current: e.Current, Bullets: e.Bullets})
	}
	var projects []oldProject
	for _, pr := range p.Projects {
		projects = append(projects, oldProject{Name: pr.Name, Description: pr.Description, Technologies: pr.Technologies, Link: pr.Link, Details: pr.Details})
	}
	h := profile.Hashes(p)
	if h[profile.SectionExperience] != hash(exps) || h[profile.SectionProjects] != hash(projects) {
		t.Fatal("untagged sections hash differently than before tags existed: every saved profile would show ✎")
	}
}
