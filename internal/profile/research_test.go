package profile_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/profile"
)

// research is a Research entry with the given name and tags.
func research(name string, tags ...string) profile.Project {
	return profile.Project{Name: name, Description: "A study.", Technologies: []string{"R"}, Details: []string{"Ran it."}, Tags: tags}
}

// TestR93_ResearchEntriesKeptAndLimitedAsProjects: Research entries have
// the fields, cleaning, IDs and limits of projects (at most 20), with
// messages that say "research entry"; their hand-set tags count toward the
// profile's four, after the projects' and before the jobs'.
func TestR93_ResearchEntriesKeptAndLimitedAsProjects(t *testing.T) {
	if profile.MaxResearch != profile.MaxProjects {
		t.Fatalf("MaxResearch = %d, want MaxProjects (%d)", profile.MaxResearch, profile.MaxProjects)
	}
	s, _ := newService(t)
	p := sample()
	p.Research = []profile.Project{{
		Name: "  Bus  ridership study ", Description: " Weather and ridership. ", Technologies: []string{" R ", ""},
		Link: " https://example.org/study ", Details: []string{"Thesis.", " "}, Tags: []string{" research "},
	}}
	got := save(t, s, p)
	if len(got.Research) != 1 {
		t.Fatalf("research = %+v", got.Research)
	}
	r := got.Research[0]
	if r.ID == "" || r.Name != "Bus  ridership study" || r.Description != "Weather and ridership." || r.Link != "https://example.org/study" ||
		!reflect.DeepEqual(r.Technologies, []string{"R"}) || !reflect.DeepEqual(r.Details, []string{"Thesis."}) || !reflect.DeepEqual(r.Tags, []string{"research"}) {
		t.Fatalf("research entry = %+v", r)
	}
	if again := get(t, s); !reflect.DeepEqual(again.Research, got.Research) {
		t.Fatalf("read back %+v, want %+v", again.Research, got.Research)
	}
	// An ID stays across saves; nil reads back as an empty list.
	if next := save(t, s, got); next.Research[0].ID != r.ID {
		t.Fatalf("the ID changed: %q, then %q", r.ID, next.Research[0].ID)
	}
	p.Research = nil
	if got := save(t, s, p); got.Research == nil {
		t.Fatal("nil research kept")
	}
	if fresh, _ := newService(t); get(t, fresh).Research == nil {
		t.Fatal("an empty profile has nil research")
	}

	refused := func(name string, mutate func(*profile.Profile), want string) {
		t.Helper()
		q := sample()
		mutate(&q)
		_, err := s.Save(ctx, q)
		if apperr.CodeOf(err) != apperr.CodeInvalid || apperr.UserMessage(err) != want {
			t.Errorf("%s: err = %v, want %q", name, err, want)
		}
	}
	refused("21 entries", func(q *profile.Profile) {
		for i := 0; i <= profile.MaxResearch; i++ {
			q.Research = append(q.Research, research("Study "+strings.Repeat("x", i+1)))
		}
	}, "Keep it to 20 research entries.")
	refused("no name", func(q *profile.Profile) { q.Research = []profile.Project{{Description: "Unnamed."}} },
		"Research entry 1 needs a name.")
	long := research(strings.Repeat("n", profile.MaxShort+1))
	refused("a long name", func(q *profile.Profile) { q.Research = []profile.Project{long} },
		"Research entry 1 has a field that's too long.")
	refused("a bad link", func(q *profile.Profile) {
		q.Research = []profile.Project{research("Study")}
		q.Research[0].Link = "ftp://example.org"
	}, "Research entry 1: the link must be a web address starting with https://.")
	refused("too many methods", func(q *profile.Profile) {
		q.Research = []profile.Project{research("Study")}
		q.Research[0].Technologies = make([]string, profile.MaxTechs+1)
		for i := range q.Research[0].Technologies {
			q.Research[0].Technologies[i] = "m" + strings.Repeat("x", i)
		}
	}, "Research entry 1 lists more than 30 technologies.")
	refused("a long detail", func(q *profile.Profile) {
		q.Research = []profile.Project{research("Study")}
		q.Research[0].Details = []string{strings.Repeat("d", profile.MaxBullet+1)}
	}, "Research entry 1 has a detail over 1000 characters.")
	refused("a fifth tag", func(q *profile.Profile) {
		q.Projects = []profile.Project{{Name: "P", Tags: []string{"A", "B"}}}
		q.Research = []profile.Project{research("R", "C", "D")}
		q.Experiences[0].Tags = []string{"E"}
	}, "A profile keeps at most 4 tags, and this one has 5: A, B, C, D, E. Reuse one of them, or remove one first.")

	// Over the cap (a re-read), research tags are kept before the jobs'.
	q := sample()
	q.Projects = []profile.Project{{Name: "P", Tags: []string{"A"}}}
	q.Research = []profile.Project{research("R", "B", "C")}
	q.Experiences[0].Tags = []string{"D", "E"}
	issues := profile.CapTags(&q, nil)
	if !reflect.DeepEqual(profile.Tags(q), []string{"A", "B", "C", "D"}) || len(issues) != 1 || !strings.Contains(issues[0].What, "“E”") {
		t.Fatalf("tags %q, issues %+v", profile.Tags(q), issues)
	}
}

// TestR64_ReReadComparesResearch: Research is a list section of its own,
// after Projects: it compares, merges (now, new, both by name) and is named
// in messages like the others. A baseline saved before Research existed
// has no entry for it, so nothing is marked ✎ and a read with research
// defaults to new.
func TestR64_ReReadComparesResearch(t *testing.T) {
	i := -1
	for k, id := range profile.SectionIDs {
		if id == profile.SectionResearch {
			i = k
		}
	}
	if i < 1 || profile.SectionIDs[i-1] != profile.SectionProjects || profile.SectionResearch != "research" {
		t.Fatalf("SectionIDs = %v: want research right after projects", profile.SectionIDs)
	}

	base := saved()
	base.Research = []profile.Project{}
	now, read := base, base
	read.Research = []profile.Project{research("Ridership study"), research("Weather model")}
	last := profile.Hashes(base)
	delete(last, profile.SectionResearch) // a baseline from before R93
	for _, c := range profile.Compare(now, read, last) {
		isResearch := c.ID == profile.SectionResearch
		if c.Edited || c.Same == isResearch || (isResearch && (!c.List || c.Default != profile.ChoiceNew)) {
			t.Errorf("%s: %+v", c.ID, c)
		}
	}

	// Edited by hand since the last read: ✎, defaults to now.
	now.Research = []profile.Project{research("ridership  study", "Research")}
	if c := section(profile.Compare(now, read, profile.Hashes(base)), profile.SectionResearch); !c.Edited || c.Default != profile.ChoiceNow {
		t.Errorf("edited research: %+v", c)
	}

	got := merge(t, now, read, map[profile.SectionID]profile.Choice{profile.SectionResearch: profile.ChoiceBoth})
	names := []string{}
	for _, r := range got.Research {
		names = append(names, r.Name)
	}
	if !reflect.DeepEqual(names, []string{"ridership  study", "Weather model"}) || !reflect.DeepEqual(got.Research[0].Tags, []string{"Research"}) {
		t.Fatalf("both: %q, tags %q", names, got.Research[0].Tags)
	}
	clean, err := profile.Clean(read)
	if err != nil {
		t.Fatal(err)
	}
	if got := merge(t, now, read, map[profile.SectionID]profile.Choice{profile.SectionResearch: profile.ChoiceNew}); !reflect.DeepEqual(got.Research, clean.Research) {
		t.Fatalf("new: %+v", got.Research)
	}
	if got := merge(t, now, read, map[profile.SectionID]profile.Choice{}); !reflect.DeepEqual(got.Research, now.Research) {
		t.Fatalf("no choice: %+v", got.Research)
	}
	if !profile.IsEmpty(profile.Profile{}) || profile.IsEmpty(profile.Profile{Research: []profile.Project{research("Study")}}) {
		t.Fatal("a profile with only research counts as empty")
	}

	over := base
	for k := 0; k < profile.MaxResearch; k++ {
		over.Research = append(over.Research, research("Old "+strings.Repeat("o", k+1)))
	}
	more := base
	more.Research = []profile.Project{research("New one")}
	_, _, err = profile.Merge(over, more, map[profile.SectionID]profile.Choice{profile.SectionResearch: profile.ChoiceBoth})
	if apperr.CodeOf(err) != apperr.CodeInvalid || !strings.Contains(apperr.UserMessage(err), "Choose now or new for Research.") {
		t.Fatalf("both over the limit: err = %v", err)
	}
}
