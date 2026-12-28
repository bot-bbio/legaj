package letters_test

import (
	"reflect"
	"testing"

	"github.com/bot-bbio/legaj/internal/profile"
)

// TestR83_PrefsViewOffersRolesAndSkills: Letter style asks which roles to
// emphasize from the profile's experiences, newest first (the first is
// pre-selected), and offers the profile's skills as key-skill picks, each
// once whatever its case.
func TestR83_PrefsViewOffersRolesAndSkills(t *testing.T) {
	f := newFixture(t)
	p := kinds()
	p.Skills = []profile.SkillGroup{
		{Category: "Methods", Items: []string{"Survey design", "SQL"}},
		{Category: "Tools", Items: []string{"sql", "Excel"}},
	}
	if _, err := f.prof.Save(ctx, p); err != nil {
		t.Fatal(err)
	}
	view, err := f.svc.PrefsView(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var roles []string
	for _, r := range view.Roles {
		roles = append(roles, r.ID+" "+r.Label)
	}
	want := []string{
		"s-now Account Manager, Contoso Retail",
		"r-new Research Analyst, Lumen Labs",
		"r-old Research Assistant, Tidewater Institute",
		"s-old Sales Associate, Northwind Traders",
	}
	if !reflect.DeepEqual(roles, want) {
		t.Fatalf("roles = %q, want %q", roles, want)
	}
	if !reflect.DeepEqual(view.Skills, []string{"Survey design", "SQL", "Excel"}) {
		t.Fatalf("skills = %q", view.Skills)
	}
}
