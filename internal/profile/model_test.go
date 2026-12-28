package profile_test

import (
	"database/sql"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/profile"
	"github.com/bot-bbio/legaj/internal/store"
	"github.com/bot-bbio/legaj/internal/testenv"
)

// newServiceDB is newService with the database, to write a stored profile
// as an older LeGaJ left it.
func newServiceDB(t *testing.T) (*profile.Service, *store.DB) {
	t.Helper()
	db, st, err := store.Open(ctx, store.Options{Dir: testenv.Isolate(t)})
	if err != nil || st.Kind != store.StartupReady {
		t.Fatalf("open: %v %+v", err, st)
	}
	t.Cleanup(func() { _ = db.Close() })
	return profile.NewService(db, events.NewBus(&events.Recorder{}), time.Now), db
}

func storeRaw(t *testing.T, db *store.DB, data string) {
	t.Helper()
	err := db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO profile (id, data, updated_at) VALUES (1, ?, '2026-11-01T00:00:00Z')
			ON CONFLICT(id) DO UPDATE SET data = excluded.data`, data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// full is sample() with every V3 field set (R59, R60).
func full() profile.Profile {
	p := sample()
	p.LinkedIn = "https://www.linkedin.com/in/ada"
	p.GitHub = "https://github.com/ada"
	p.Website = "https://ada.example.org"
	p.Education[0].GPA = "3.9/4.0"
	p.Projects = []profile.Project{{
		Name: "Difference Engine notes", Description: "Annotated translation of Menabrea's memoir.",
		Technologies: []string{"Punched cards", "Mathematics"}, Link: "https://example.org/notes",
		Details: []string{"Note G computes Bernoulli numbers", "Published in Taylor's Scientific Memoirs"},
	}}
	p.Research = []profile.Project{{
		Name: "Bernoulli numbers study", Description: "How the engine could compute them.",
		Technologies: []string{"Mathematics"}, Details: []string{"Became Note G"},
	}}
	p.Sections = []profile.Section{
		{Title: "Awards", Items: []string{"Royal Society guest, 1843"}},
		{Title: "Languages", Items: []string{"English", "French", "Italian"}},
	}
	return p
}

// withoutIDs clears the IDs Save assigns, to compare with the input. It
// copies the lists first, so p itself keeps its IDs.
func withoutIDs(p profile.Profile) profile.Profile {
	p.Experiences, p.Education = slices.Clone(p.Experiences), slices.Clone(p.Education)
	p.Projects, p.Research, p.Sections = slices.Clone(p.Projects), slices.Clone(p.Research), slices.Clone(p.Sections)
	for i := range p.Experiences {
		p.Experiences[i].ID = ""
	}
	for i := range p.Education {
		p.Education[i].ID = ""
	}
	for i := range p.Projects {
		p.Projects[i].ID = ""
	}
	for i := range p.Research {
		p.Research[i].ID = ""
	}
	for i := range p.Sections {
		p.Sections[i].ID = ""
	}
	return p
}

// TestR60_NewFieldsRoundTrip: every new field survives Save and Get
// unchanged, with the others set and with the others empty (R9 rules).
func TestR60_NewFieldsRoundTrip(t *testing.T) {
	cases := map[string]func(*profile.Profile){
		"all":        func(*profile.Profile) {},
		"linkedIn":   func(p *profile.Profile) { *p = profile.Profile{LinkedIn: p.LinkedIn} },
		"gitHub":     func(p *profile.Profile) { *p = profile.Profile{GitHub: p.GitHub} },
		"website":    func(p *profile.Profile) { *p = profile.Profile{Website: p.Website} },
		"projects":   func(p *profile.Profile) { *p = profile.Profile{Projects: p.Projects} },
		"research":   func(p *profile.Profile) { *p = profile.Profile{Research: p.Research} },
		"sections":   func(p *profile.Profile) { *p = profile.Profile{Sections: p.Sections} },
		"gpa":        func(p *profile.Profile) { *p = profile.Profile{Education: p.Education} },
		"none of it": func(p *profile.Profile) { *p = sample() },
	}
	for name, shape := range cases {
		t.Run(name, func(t *testing.T) {
			s, _ := newService(t)
			in := full()
			shape(&in)
			saved := save(t, s, in)
			got := get(t, s)
			if !reflect.DeepEqual(got, saved) {
				t.Fatalf("Get differs from what Save returned:\n got  %+v\n want %+v", got, saved)
			}
			want, _ := profile.Clean(in)
			if !reflect.DeepEqual(withoutIDs(got), want) {
				t.Fatalf("stored profile differs from the input:\n got  %+v\n want %+v", withoutIDs(got), want)
			}
			// A second save of what was read changes nothing (IDs kept).
			if again := save(t, s, got); !reflect.DeepEqual(again, got) {
				t.Fatalf("re-save changed the profile:\n got  %+v\n want %+v", again, got)
			}
		})
	}
}

func TestR60_ProjectsAndSectionsGetStableIDs(t *testing.T) {
	s, _ := newService(t)
	p := save(t, s, full())
	if p.Projects[0].ID == "" || p.Sections[0].ID == "" || p.Sections[0].ID == p.Sections[1].ID {
		t.Fatalf("IDs: project %q, sections %q %q", p.Projects[0].ID, p.Sections[0].ID, p.Sections[1].ID)
	}
	// Reordering keeps each item's ID.
	p.Sections[0], p.Sections[1] = p.Sections[1], p.Sections[0]
	again := save(t, s, p)
	if again.Sections[0].Title != "Languages" || again.Sections[0].ID != p.Sections[0].ID {
		t.Fatalf("reorder lost an ID: %+v", again.Sections)
	}
}

// TestR60_NewFieldsTrimmed: like every other field (R9), the new ones are
// saved without surrounding spaces.
func TestR60_NewFieldsTrimmed(t *testing.T) {
	s, _ := newService(t)
	p := full()
	p.LinkedIn, p.GitHub, p.Website = " "+p.LinkedIn+" ", " "+p.GitHub+" ", " "+p.Website+" "
	p.Education[0].GPA = " 3.9/4.0 "
	p.Projects[0].Name, p.Projects[0].Description, p.Projects[0].Link = " Engine ", " Notes. ", " https://example.org/notes "
	p.Sections[0].Title = " Awards "
	got := save(t, s, p)
	want := full()
	if got.LinkedIn != want.LinkedIn || got.GitHub != want.GitHub || got.Website != want.Website || got.Education[0].GPA != "3.9/4.0" {
		t.Fatalf("links or GPA not trimmed: %q %q %q %q", got.LinkedIn, got.GitHub, got.Website, got.Education[0].GPA)
	}
	if pr := got.Projects[0]; pr.Name != "Engine" || pr.Description != "Notes." || pr.Link != "https://example.org/notes" || got.Sections[0].Title != "Awards" {
		t.Fatalf("project or section not trimmed: %+v %q", pr, got.Sections[0].Title)
	}
}

// TestR60_EmptyItemsDropped: blank technologies, details and section items
// are dropped, and a section with nothing in it goes (R9).
func TestR60_EmptyItemsDropped(t *testing.T) {
	s, _ := newService(t)
	p := full()
	p.Projects[0].Technologies = []string{" Go ", "", "  "}
	p.Projects[0].Details = []string{"", "Shipped it"}
	p.Sections = append(p.Sections, profile.Section{Title: "  ", Items: []string{"", " "}})
	got := save(t, s, p)
	if !reflect.DeepEqual(got.Projects[0].Technologies, []string{"Go"}) || !reflect.DeepEqual(got.Projects[0].Details, []string{"Shipped it"}) || len(got.Sections) != 2 {
		t.Fatalf("saved %+v / %+v", got.Projects[0], got.Sections)
	}
}

func TestR60_Limits(t *testing.T) {
	s, _ := newService(t)
	ok := full()
	ok.Projects = make([]profile.Project, 20)
	for i := range ok.Projects {
		ok.Projects[i] = profile.Project{Name: "P"}
	}
	ok.Education[0].GPA = strings.Repeat("9", 20)
	ok.Sections = make([]profile.Section, 10)
	for i := range ok.Sections {
		ok.Sections[i] = profile.Section{Title: "S", Items: make([]string, 30)}
		for j := range ok.Sections[i].Items {
			ok.Sections[i].Items[j] = "item"
		}
	}
	ok.Projects[0] = profile.Project{Name: strings.Repeat("n", 200), Description: strings.Repeat("d", 1000),
		Technologies: slices.Repeat([]string{strings.Repeat("t", 200)}, 30), Details: slices.Repeat([]string{strings.Repeat("x", 1000)}, 30)}
	ok.Sections[0].Title = strings.Repeat("s", 200)
	ok.Sections[0].Items[0] = strings.Repeat("i", 1000)
	save(t, s, ok) // every limit reached, none passed

	bad := map[string]func(*profile.Profile){
		"21 projects":      func(p *profile.Profile) { p.Projects = append(p.Projects, profile.Project{Name: "P"}) },
		"21-character GPA": func(p *profile.Profile) { p.Education[0].GPA += "9" },
		"11 sections": func(p *profile.Profile) {
			p.Sections = append(p.Sections, profile.Section{Title: "S", Items: []string{"x"}})
		},
		"31 items":              func(p *profile.Profile) { p.Sections[0].Items = append(p.Sections[0].Items, "x") },
		"project without name":  func(p *profile.Profile) { p.Projects[0] = profile.Project{Description: "No name"} },
		"section without title": func(p *profile.Profile) { p.Sections[0].Title = "" },
		"project link not web":  func(p *profile.Profile) { p.Projects[0].Link = "javascript:alert(1)" },
		"long project detail":   func(p *profile.Profile) { p.Projects[0].Details = []string{strings.Repeat("x", 1001)} },
		"long section item":     func(p *profile.Profile) { p.Sections[0].Items[0] = strings.Repeat("x", 1001) },
		"long section title":    func(p *profile.Profile) { p.Sections[0].Title = strings.Repeat("x", 201) },
		"long project name":     func(p *profile.Profile) { p.Projects[0].Name = strings.Repeat("x", 201) },
		"long description":      func(p *profile.Profile) { p.Projects[0].Description = strings.Repeat("x", 1001) },
		"31 technologies":       func(p *profile.Profile) { p.Projects[0].Technologies = slices.Repeat([]string{"Go"}, 31) },
		"long technology":       func(p *profile.Profile) { p.Projects[0].Technologies = []string{strings.Repeat("x", 201)} },
		"31 project details":    func(p *profile.Profile) { p.Projects[0].Details = slices.Repeat([]string{"Did it"}, 31) },
	}
	for name, change := range bad {
		p := full()
		p.Projects = slices.Clone(ok.Projects)
		p.Sections = cloneSections(ok.Sections)
		p.Education[0].GPA = ok.Education[0].GPA
		change(&p)
		if _, err := s.Save(ctx, p); apperr.CodeOf(err) != apperr.CodeInvalid || apperr.UserMessage(err) == "" {
			t.Errorf("%s: err = %v, want invalid with a message", name, err)
		}
	}
}

func cloneSections(in []profile.Section) []profile.Section {
	out := make([]profile.Section, len(in))
	for i, s := range in {
		out[i] = profile.Section{Title: s.Title, Items: append([]string(nil), s.Items...)}
	}
	return out
}

// TestR59_NamedLinksAreWebAddresses: LinkedIn, GitHub and Website are
// http(s) or empty.
func TestR59_NamedLinksAreWebAddresses(t *testing.T) {
	s, _ := newService(t)
	for name, set := range map[string]func(*profile.Profile, string){
		"LinkedIn": func(p *profile.Profile, v string) { p.LinkedIn = v },
		"GitHub":   func(p *profile.Profile, v string) { p.GitHub = v },
		"Website":  func(p *profile.Profile, v string) { p.Website = v },
	} {
		for _, bad := range []string{"javascript:alert(1)", "ftp://ada.example.org", "linkedin.com/in/ada", "file:///C:/x", "https://" + strings.Repeat("a", 1000) + ".example"} {
			p := full()
			set(&p, bad)
			if _, err := s.Save(ctx, p); apperr.CodeOf(err) != apperr.CodeInvalid {
				t.Errorf("%s %q: err = %v, want invalid", name, bad, err)
			}
		}
		p := full()
		set(&p, "")
		save(t, s, p)
	}
}

// v2 is a profile as V2 stored it: links only, no named fields, no
// projects or sections.
const v2 = `{"fullName":"Ada Lovelace","email":"ada@example.com","links":[
	{"label":"LinkedIn","url":"https://www.linkedin.com/in/ada"},
	{"label":"Code","url":"https://github.com/ada"},
	{"label":"Portfolio","url":"https://ada.example.org"},
	{"label":"Second GitHub","url":"https://github.com/ada-two"},
	{"label":"Old LinkedIn","url":"https://linkedin.com/in/ada-old"},
	{"label":"Website","url":"https://old.ada.example.org"},
	{"label":"Talk","url":"https://talks.example.com/ada"}],
	"experiences":[],"education":[{"school":"Home tutoring","degree":"Mathematics","start":{"year":1830,"month":0},"end":{"year":0,"month":0}}],"skills":[]}`

// TestR59_V2LinksMoveIntoNamedFields: reading a V2 profile fills
// LinkedIn and GitHub by host and Website from a link labelled as one;
// everything else stays an other link. Reading again, or saving and
// reading, changes nothing (idempotent).
func TestR59_V2LinksMoveIntoNamedFields(t *testing.T) {
	s, db := newServiceDB(t)
	storeRaw(t, db, v2)
	p := get(t, s)
	if p.LinkedIn != "https://www.linkedin.com/in/ada" || p.GitHub != "https://github.com/ada" || p.Website != "https://ada.example.org" {
		t.Fatalf("named links = %q %q %q", p.LinkedIn, p.GitHub, p.Website)
	}
	wantOther := []profile.Link{
		{Label: "Second GitHub", URL: "https://github.com/ada-two"},
		{Label: "Old LinkedIn", URL: "https://linkedin.com/in/ada-old"},
		{Label: "Website", URL: "https://old.ada.example.org"},
		{Label: "Talk", URL: "https://talks.example.com/ada"},
	}
	if !reflect.DeepEqual(p.Links, wantOther) {
		t.Fatalf("other links = %+v, want %+v", p.Links, wantOther)
	}
	if p.Projects == nil || p.Sections == nil || p.Education[0].GPA != "" {
		t.Fatalf("new lists must be empty, not nil: %+v %+v", p.Projects, p.Sections)
	}
	if again := get(t, s); !reflect.DeepEqual(again, p) {
		t.Fatalf("a second read differs:\n%+v\n%+v", again, p)
	}
	saved := save(t, s, p)
	if got := get(t, s); !reflect.DeepEqual(got, saved) || !reflect.DeepEqual(got.Links, wantOther) {
		t.Fatalf("after save: %+v", got)
	}
}

// TestR59_UpgradeOnlyTouchesV2Profiles: a profile saved by V3 is read as
// stored, even with a LinkedIn address among its other links and the
// LinkedIn field left empty on purpose.
func TestR59_UpgradeOnlyTouchesV2Profiles(t *testing.T) {
	s, db := newServiceDB(t)
	p := full()
	p.LinkedIn = ""
	p.Links = []profile.Link{{Label: "Old profile", URL: "https://linkedin.com/in/ada-old"}}
	saved := save(t, s, p)
	if got := get(t, s); !reflect.DeepEqual(got, saved) {
		t.Fatalf("a V3 profile was rewritten on read:\n%+v\n%+v", got, saved)
	}
	// The stored JSON names every V3 field, which is how a V2 profile is told apart.
	var raw map[string]json.RawMessage
	var data string
	if err := db.Reader().QueryRowContext(ctx, `SELECT data FROM profile WHERE id = 1`).Scan(&data); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(data), &raw); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"linkedIn", "gitHub", "website", "projects", "sections"} {
		if _, ok := raw[key]; !ok {
			t.Errorf("stored profile lacks %q", key)
		}
	}
}

// TestR59_V2LinkMatching: which V2 links count as LinkedIn, GitHub or a
// website, one link at a time.
func TestR59_V2LinkMatching(t *testing.T) {
	cases := []struct {
		label, url string
		want       string // "linkedIn", "gitHub", "website" or "other"
	}{
		{"Profile", "https://uk.linkedin.com/in/ada", "linkedIn"},
		{"LinkedIn", "http://linkedin.com/in/ada", "linkedIn"},
		{"Code", "https://WWW.GitHub.com/ada", "gitHub"},
		{"Personal website", "https://ada.example.org", "website"},
		{"My Portfolio", "https://ada.example.org", "website"},
		{"Homepage", "https://ada.example.org", "website"},
		{" Site ", "https://ada.example.org", "website"},
		{"Gists", "https://gist.github.com/ada", "other"},
		{"Look-alike", "https://notlinkedin.com/ada", "other"},
		{"Blog", "https://blog.example.org", "other"},
		{"Portfolio site", "https://ada.example.org", "website"},
		{"Site", "https://ada.example.org", "website"},
		{"Company site", "https://babbage.example.com", "other"},
		{"Website", "http://a b.example", "other"}, // unparseable: kept as it was
	}
	for _, c := range cases {
		t.Run(c.label+" "+c.url, func(t *testing.T) {
			s, db := newServiceDB(t)
			link, _ := json.Marshal([]profile.Link{{Label: c.label, URL: c.url}})
			storeRaw(t, db, `{"fullName":"Ada","links":`+string(link)+`}`)
			p := get(t, s)
			got := map[string]string{"linkedIn": p.LinkedIn, "gitHub": p.GitHub, "website": p.Website}
			for field, v := range got {
				if (field == c.want) != (v != "") {
					t.Errorf("%s = %q", field, v)
				}
			}
			if (c.want == "other") != (len(p.Links) == 1) {
				t.Errorf("other links = %+v", p.Links)
			}
		})
	}
}
