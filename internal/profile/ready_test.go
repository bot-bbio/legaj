package profile_test

import (
	"strings"
	"testing"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/profile"
)

// TestR66_ReadyNeedsANameAndSomethingToWriteFrom: letters and answers are
// written only from a profile with a name and at least one job, project
// or summary.
func TestR66_ReadyNeedsANameAndSomethingToWriteFrom(t *testing.T) {
	job := []profile.Experience{{Company: "Babbage & Co", Title: "Analyst"}}
	project := []profile.Project{{Name: "Difference Engine notes"}}
	skills := []profile.SkillGroup{{Category: "Math", Items: []string{"Calculus"}}}
	cases := map[string]struct {
		p     profile.Profile
		ready bool
	}{
		"empty":              {profile.Profile{}, false},
		"name only":          {profile.Profile{FullName: "Ada Lovelace"}, false},
		"no name":            {profile.Profile{Summary: "First programmer.", Experiences: job}, false},
		"blank name":         {profile.Profile{FullName: "  ", Summary: "First programmer.", Experiences: job}, false},
		"blank summary":      {profile.Profile{FullName: "Ada Lovelace", Summary: " \n "}, false},
		"name and skills":    {profile.Profile{FullName: "Ada Lovelace", Skills: skills}, false},
		"blank job":          {profile.Profile{FullName: "Ada Lovelace", Experiences: []profile.Experience{{Company: " ", Location: "London"}}}, false},
		"blank project":      {profile.Profile{FullName: "Ada Lovelace", Projects: []profile.Project{{Name: " ", Description: "Notes"}}}, false},
		"a job title only":   {profile.Profile{FullName: "Ada Lovelace", Experiences: []profile.Experience{{Title: "Analyst"}}}, true},
		"name and a summary": {profile.Profile{FullName: "Ada Lovelace", Summary: "First programmer."}, true},
		"name and a job":     {profile.Profile{FullName: "Ada Lovelace", Experiences: job}, true},
		"name and a project": {profile.Profile{FullName: "Ada Lovelace", Projects: project}, true},
	}
	for name, c := range cases {
		err := profile.CheckReady(c.p)
		if (err == nil) != c.ready {
			t.Errorf("%s: err = %v, want ready = %v", name, err, c.ready)
			continue
		}
		if !c.ready && (apperr.CodeOf(err) != apperr.CodeProfileIncomplete || !strings.Contains(apperr.UserMessage(err), "Profile")) {
			t.Errorf("%s: err = %v, want the profile-incomplete reason naming Profile", name, err)
		}
	}
}
