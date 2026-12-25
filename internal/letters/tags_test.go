package letters_test

import (
	"strings"
	"testing"

	"github.com/bot-bbio/legaj/internal/letters"
	"github.com/bot-bbio/legaj/internal/profile"
	"github.com/bot-bbio/legaj/internal/store"
)

// TestR92_TagsStayOutOfPrompts: tags pick what a letter features, in Go
// (R94); they are never sent. The PROFILE block that letters, answers and
// questions all carry has the tagged job and project, without their tags.
func TestR92_TagsStayOutOfPrompts(t *testing.T) {
	p := profile.Profile{
		FullName:    "Ada King",
		Experiences: []profile.Experience{{Company: "Babbage & Co", Title: "Analyst", Bullets: []string{"Wrote Note G"}, Tags: []string{"Zeppelinwork"}}},
		Projects:    []profile.Project{{Name: "Engine tables", Tags: []string{"Quillcraft"}}},
	}
	blocks, err := letters.DataBlocks(store.Application{Company: "Acme", Role: "Analyst", Description: "Analyse."}, p)
	if err != nil {
		t.Fatal(err)
	}
	for _, leaked := range []string{"Zeppelinwork", "Quillcraft", `"tags"`} {
		if strings.Contains(blocks, leaked) {
			t.Errorf("the PROFILE block carries %s:\n%s", leaked, blocks)
		}
	}
	for _, kept := range []string{"Babbage & Co", "Wrote Note G", "Engine tables"} {
		if !strings.Contains(blocks, kept) {
			t.Errorf("the PROFILE block lost %q:\n%s", kept, blocks)
		}
	}
}
