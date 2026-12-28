package profile_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/profile"
)

// reread is a newer resume read of the profile in full(): every section
// differs from it, and some list entries repeat it with other spacing.
func reread() profile.Profile {
	p := profile.Profile{
		FullName: "Ada King", Email: "ada@king.example", Phone: "+44 20 7946 0001", Location: "Ockham",
		Headline: "Countess", Summary: "First programmer.",
		LinkedIn: "https://www.linkedin.com/in/ada-king", Website: "https://ada.example.org",
		Links: []profile.Link{{Label: "Talk", URL: "https://talks.example.com/ada"}},
		Experiences: []profile.Experience{
			{Company: "  babbage  &  co ", Title: "ANALYST", Start: ym(1842, 1), Bullets: []string{"Same job, read again"}},
			{Company: "Royal Society", Title: "Guest", Start: ym(1843, 0)},
		},
		Education: []profile.Education{
			{School: "Home tutoring", Degree: "mathematics"},
			{School: "University of London", Degree: "Correspondence course"},
		},
		Projects: []profile.Project{{Name: "difference engine notes"}, {Name: "Bernoulli table"}},
		Research: []profile.Project{{Name: "  bernoulli numbers  STUDY"}, {Name: "Engine loops"}},
		Skills:   []profile.SkillGroup{{Category: "math", Items: []string{"calculus", "Probability"}}, {Category: "Languages", Items: []string{"French"}}},
		Sections: []profile.Section{{Title: "awards", Items: []string{"Royal Society guest, 1843", "Medal"}}, {Title: "Talks", Items: []string{"Turin, 1840"}}},
	}
	out, err := profile.Clean(p)
	if err != nil {
		panic(err)
	}
	return out
}

func saved() profile.Profile {
	p, err := profile.Clean(full())
	if err != nil {
		panic(err)
	}
	return p
}

func section(cs []profile.SectionCompare, id profile.SectionID) profile.SectionCompare {
	for _, c := range cs {
		if c.ID == id {
			return c
		}
	}
	panic("no section " + string(id))
}

// TestR64_SectionsInOrder: the comparison covers the eight sections in
// the order the review shows them; only lists offer "both".
func TestR64_SectionsInOrder(t *testing.T) {
	cs := profile.Compare(saved(), reread(), profile.Hashes(saved()))
	var ids []profile.SectionID
	for _, c := range cs {
		ids = append(ids, c.ID)
		if c.List != (c.ID != profile.SectionAbout) {
			t.Errorf("%s: list = %v", c.ID, c.List)
		}
	}
	want := []profile.SectionID{profile.SectionAbout, profile.SectionLinks, profile.SectionExperience, profile.SectionEducation, profile.SectionProjects, profile.SectionResearch, profile.SectionSkills, profile.SectionExtra}
	if !reflect.DeepEqual(ids, want) || !reflect.DeepEqual(profile.SectionIDs, want) {
		t.Fatalf("sections = %v", ids)
	}
}

// TestR64_EditedSinceLastReadDefaultsToNow: a section changed by hand
// since the last read is ✎ and defaults to now; the others default to new.
func TestR64_EditedSinceLastReadDefaultsToNow(t *testing.T) {
	last := profile.Hashes(saved())
	now := saved()
	now.Experiences[0].Bullets = append(now.Experiences[0].Bullets, "Typed by hand")
	now.Summary = "Edited summary."
	cs := profile.Compare(now, reread(), last)
	for _, c := range cs {
		edited := c.ID == profile.SectionExperience || c.ID == profile.SectionAbout
		if c.Edited != edited {
			t.Errorf("%s: edited = %v, want %v", c.ID, c.Edited, edited)
		}
		want := profile.ChoiceNew
		if edited {
			want = profile.ChoiceNow
		}
		if c.Default != want || c.Same {
			t.Errorf("%s: default %s (same %v), want %s", c.ID, c.Default, c.Same, want)
		}
	}
}

// TestR64_IDsDoNotCountAsEdits: saving assigns IDs to new entries; that
// alone is not an edit by hand.
func TestR64_IDsDoNotCountAsEdits(t *testing.T) {
	s, _ := newService(t)
	read := saved()
	stored := save(t, s, read)
	if stored.Experiences[0].ID == "" {
		t.Fatal("no ID assigned")
	}
	for _, c := range profile.Compare(stored, reread(), profile.Hashes(read)) {
		if c.Edited {
			t.Errorf("%s counts as edited", c.ID)
		}
	}
}

// TestR64_NoLastReadEveryFilledSectionIsEdited: a profile with no record
// of a last read (every V2 profile) counts every non-empty section as ✎
// (P-F8); an empty one is not, and defaults to new.
func TestR64_NoLastReadEveryFilledSectionIsEdited(t *testing.T) {
	now := saved()
	now.Projects, now.Sections = []profile.Project{}, []profile.Section{}
	for _, c := range profile.Compare(now, reread(), nil) {
		empty := c.ID == profile.SectionProjects || c.ID == profile.SectionExtra
		if c.Edited == empty {
			t.Errorf("%s: edited = %v", c.ID, c.Edited)
		}
		if (c.Default == profile.ChoiceNew) != empty {
			t.Errorf("%s: default %s", c.ID, c.Default)
		}
	}
}

// TestR64_NothingReadKeepsNow: when the new read has nothing for a
// section, it defaults to now, so a re-read never empties a section by
// default (D67).
func TestR64_NothingReadKeepsNow(t *testing.T) {
	read := reread()
	read.Projects, read.Sections = []profile.Project{}, []profile.Section{}
	cs := profile.Compare(saved(), read, profile.Hashes(saved()))
	for _, id := range []profile.SectionID{profile.SectionProjects, profile.SectionExtra} {
		if c := section(cs, id); c.Default != profile.ChoiceNow || c.Edited {
			t.Errorf("%s: %+v", id, c)
		}
	}
}

// TestR64_SameSectionMarked: a section the read gives back unchanged is
// marked same (nothing to choose).
func TestR64_SameSectionMarked(t *testing.T) {
	read := reread()
	read.Projects = saved().Projects
	cs := profile.Compare(saved(), read, profile.Hashes(saved()))
	if c := section(cs, profile.SectionProjects); !c.Same || c.Default != profile.ChoiceNow {
		t.Errorf("projects: %+v", c)
	}
	if c := section(cs, profile.SectionSkills); c.Same {
		t.Errorf("skills: %+v", c)
	}
}

func choose(c profile.Choice) map[profile.SectionID]profile.Choice {
	out := map[profile.SectionID]profile.Choice{}
	for _, id := range profile.SectionIDs {
		out[id] = c
	}
	return out
}

// bothOnLists chooses both for every list section and now for About you.
func bothOnLists() map[profile.SectionID]profile.Choice {
	out := choose(profile.ChoiceBoth)
	out[profile.SectionAbout] = profile.ChoiceNow
	return out
}

func merge(t *testing.T, now, read profile.Profile, choices map[profile.SectionID]profile.Choice) profile.Profile {
	t.Helper()
	out, _, err := profile.Merge(now, read, choices)
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}
	return out
}

func TestR64_NowKeepsNewReplaces(t *testing.T) {
	if got := merge(t, saved(), reread(), choose(profile.ChoiceNow)); !reflect.DeepEqual(got, saved()) {
		t.Fatalf("now changed the profile:\n%+v", got)
	}
	got := merge(t, saved(), reread(), choose(profile.ChoiceNew))
	want := reread()
	want.TargetRole = saved().TargetRole // the user's own words, never read (U1)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("new:\n got  %+v\n want %+v", got, want)
	}
}

// TestR64_MissingChoiceKeepsNow: a section with no choice keeps what is
// saved.
func TestR64_MissingChoiceKeepsNow(t *testing.T) {
	got := merge(t, saved(), reread(), map[profile.SectionID]profile.Choice{profile.SectionProjects: profile.ChoiceNew})
	want := saved()
	want.Projects = reread().Projects
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}

// TestR64_BothAppendsOnlyNewEntries: "both" keeps every saved entry and
// adds the read's entries that aren't there, matched by normalized
// company + title + start, school + degree, project name, link URL, skill
// group and section title.
func TestR64_BothAppendsOnlyNewEntries(t *testing.T) {
	now, read := saved(), reread()
	now.Experiences[0].ID, now.Education[0].ID = "e1", "d1"
	got := merge(t, now, read, bothOnLists())

	if len(got.Experiences) != 2 || got.Experiences[0].ID != "e1" || got.Experiences[0].Bullets[0] != "Translated Menabrea's memoir" || got.Experiences[1].Company != "Royal Society" {
		t.Fatalf("experiences = %+v", got.Experiences)
	}
	if len(got.Education) != 2 || got.Education[0].ID != "d1" || got.Education[1].School != "University of London" {
		t.Fatalf("education = %+v", got.Education)
	}
	if len(got.Projects) != 2 || got.Projects[0].Name != "Difference Engine notes" || got.Projects[1].Name != "Bernoulli table" {
		t.Fatalf("projects = %+v", got.Projects)
	}
	if len(got.Research) != 2 || got.Research[0].Name != "Bernoulli numbers study" || got.Research[1].Name != "Engine loops" {
		t.Fatalf("research = %+v", got.Research)
	}
	// Named links: the saved ones, filled from the read where empty.
	if got.LinkedIn != now.LinkedIn || got.GitHub != now.GitHub || got.Website != now.Website {
		t.Fatalf("named links = %q %q %q", got.LinkedIn, got.GitHub, got.Website)
	}
	if !reflect.DeepEqual(got.Links, append(now.Links, read.Links...)) {
		t.Fatalf("links = %+v", got.Links)
	}
	wantSkills := []profile.SkillGroup{
		{Category: "Math", Items: []string{"Calculus", "Bernoulli numbers", "Probability"}},
		{Category: "Languages", Items: []string{"French"}},
	}
	if !reflect.DeepEqual(got.Skills, wantSkills) {
		t.Fatalf("skills = %+v", got.Skills)
	}
	if len(got.Sections) != 3 || !reflect.DeepEqual(got.Sections[0].Items, []string{"Royal Society guest, 1843", "Medal"}) || got.Sections[2].Title != "Talks" {
		t.Fatalf("sections = %+v", got.Sections)
	}
	// Same company and title, another start: another job. Same school,
	// another degree: another entry. A link already saved, or already a
	// named link, is not added again.
	read.Experiences[0].Start = ym(1850, 0)
	read.Education = append(read.Education, profile.Education{School: "Home tutoring", Degree: "Music"})
	read.Links = append(read.Links, profile.Link{Label: "Homepage", URL: "https://example.com"}, profile.Link{Label: "Me", URL: now.GitHub})
	got = merge(t, now, read, bothOnLists())
	if len(got.Experiences) != 3 || len(got.Education) != 3 {
		t.Fatalf("entries merged away: %d jobs, %d schools", len(got.Experiences), len(got.Education))
	}
	if len(got.Links) != 2 || got.Links[1].Label != "Talk" {
		t.Fatalf("links = %+v", got.Links)
	}
}

// TestR64_HashesIgnoreSpacing: the baseline is taken after normalizing,
// so spacing and blank entries are not edits.
func TestR64_HashesIgnoreSpacing(t *testing.T) {
	spaced := saved()
	spaced.FullName = "  " + spaced.FullName + " "
	spaced.Experiences[0].Bullets = append([]string{" "}, spaced.Experiences[0].Bullets...)
	if !reflect.DeepEqual(profile.Hashes(spaced), profile.Hashes(saved())) {
		t.Fatal("spacing changed the baseline")
	}
}

// TestR64_BothFillsEmptyNamedLinks: "both" on links keeps each saved named
// link and takes the read's where the saved one is empty.
func TestR64_BothFillsEmptyNamedLinks(t *testing.T) {
	now := saved()
	read := reread()
	read.GitHub = "https://github.com/ada-king"
	got := merge(t, now, read, map[profile.SectionID]profile.Choice{profile.SectionLinks: profile.ChoiceBoth})
	if got.LinkedIn != now.LinkedIn || got.GitHub != now.GitHub || got.Website != now.Website {
		t.Fatalf("saved named links replaced: %q %q %q", got.LinkedIn, got.GitHub, got.Website)
	}
	now.LinkedIn, now.GitHub, now.Website = "", "", ""
	got = merge(t, now, read, map[profile.SectionID]profile.Choice{profile.SectionLinks: profile.ChoiceBoth})
	if got.LinkedIn != read.LinkedIn || got.GitHub != read.GitHub || got.Website != read.Website {
		t.Fatalf("empty named links not filled: %q %q %q", got.LinkedIn, got.GitHub, got.Website)
	}
}

func TestR64_BadChoicesRefused(t *testing.T) {
	for name, choices := range map[string]map[profile.SectionID]profile.Choice{
		"both on about":   {profile.SectionAbout: profile.ChoiceBoth},
		"unknown choice":  {profile.SectionSkills: "maybe"},
		"unknown section": {"hobbies": profile.ChoiceNew},
	} {
		if _, _, err := profile.Merge(saved(), reread(), choices); apperr.CodeOf(err) != apperr.CodeInvalid {
			t.Errorf("%s: err = %v, want invalid", name, err)
		}
	}
}

// TestR64_BothOverALimitRefused: when keeping both would pass a limit,
// the merge says which section to choose for instead.
func TestR64_BothOverALimitRefused(t *testing.T) {
	now, read := saved(), reread()
	now.Projects, read.Projects = nil, nil
	for i := range 12 {
		now.Projects = append(now.Projects, profile.Project{Name: "Old " + strings.Repeat("o", i+1)})
		read.Projects = append(read.Projects, profile.Project{Name: "New " + strings.Repeat("n", i+1)})
	}
	_, _, err := profile.Merge(now, read, map[profile.SectionID]profile.Choice{profile.SectionProjects: profile.ChoiceBoth})
	if apperr.CodeOf(err) != apperr.CodeInvalid || !strings.Contains(apperr.UserMessage(err), "Projects") {
		t.Fatalf("err = %v, want invalid naming Projects", err)
	}
}

// TestR121_ReReadKeepsAnExtraSectionsID: taking the new read's extra
// sections keeps the ID of a saved section with the same title (case and
// spacing aside), so what names a section by its ID, the resume's groups,
// still finds it. A section the read adds gets a new ID on Save.
func TestR121_ReReadKeepsAnExtraSectionsID(t *testing.T) {
	now := profile.Profile{FullName: "Ada Quill", Sections: []profile.Section{
		{ID: "s-pub", Title: "Published Research", Items: []string{"Old paper"}},
		{ID: "s-talks", Title: "Talks", Items: []string{"A talk"}},
	}}
	read := profile.Profile{FullName: "Ada Quill", Sections: []profile.Section{
		{Title: "published  research", Items: []string{"Old paper", "New paper"}},
		{Title: "Awards", Items: []string{"A prize"}},
		{Title: "Talks", Items: []string{"A talk"}},
		{Title: "Talks", Items: []string{"Another talk"}},
	}}
	out, _, err := profile.Merge(now, read, map[profile.SectionID]profile.Choice{profile.SectionExtra: profile.ChoiceNew})
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, len(out.Sections))
	for i, s := range out.Sections {
		ids[i] = s.ID
	}
	// Each saved ID goes to one section only: the second "Talks" is new.
	if !reflect.DeepEqual(ids, []string{"s-pub", "", "s-talks", ""}) {
		t.Fatalf("section IDs: %q", ids)
	}
	if got := out.Sections[0].Items; len(got) != 2 || got[1] != "New paper" {
		t.Fatalf("the read's items didn't come: %+v", got)
	}
}

// TestR121_ReReadKeepsTwoSameTitledSectionsIDs: two saved sections with one
// title keep their IDs, in order, when the read brings both back.
func TestR121_ReReadKeepsTwoSameTitledSectionsIDs(t *testing.T) {
	now := profile.Profile{FullName: "Ada Quill", Sections: []profile.Section{
		{ID: "s1", Title: "Talks", Items: []string{"A talk"}},
		{ID: "s2", Title: "Talks", Items: []string{"Another talk"}},
	}}
	read := profile.Profile{FullName: "Ada Quill", Sections: []profile.Section{
		{Title: "Talks", Items: []string{"A talk"}},
		{Title: "TALKS", Items: []string{"Another talk"}},
	}}
	out, _, err := profile.Merge(now, read, map[profile.SectionID]profile.Choice{profile.SectionExtra: profile.ChoiceNew})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Sections) != 2 || out.Sections[0].ID != "s1" || out.Sections[1].ID != "s2" {
		t.Fatalf("sections: %+v", out.Sections)
	}
}
