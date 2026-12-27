package letters_test

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/letters"
)

// The R95 lines, as the prompt carries them.
const (
	growthLine = `Paragraphs 2-3: the earlier role first, then what it led to in the featured role.`
	bridgeLine = `Paragraphs 2-3: each takes one key skill and shows it in a different role.`
	v1Plan     = "Paragraph 2-3: Map 2 specific, quantified achievements from the provided profile to the target requirements.\nParagraph 4: Professional closing and call to action.\n"
)

// draftPrompt saves prefs, drafts a letter for a new Research Analyst job
// at Acme on the kinds() profile and returns the prompt sent.
func draftPrompt(t *testing.T, prefs letters.Prefs) string {
	t.Helper()
	f := newFixture(t)
	if _, err := f.prof.Save(ctx, kinds()); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.SavePrefs(ctx, prefs); err != nil {
		t.Fatal(err)
	}
	id := f.appWithRole(t, "Acme", "Research Analyst")
	f.ai.Push(reply(t, "Acme"))
	if _, err := f.svc.Draft(ctx, id); err != nil {
		t.Fatal(err)
	}
	return allText(f.ai.Requests()[0])
}

// TestR95_DepthAddsNoLine: Depth, the default, adds no line: its prompt is
// the one with no style saved.
func TestR95_DepthAddsNoLine(t *testing.T) {
	none := draftPrompt(t, letters.Prefs{Count: 2, KeySkills: []string{"SQL"}})
	depth := draftPrompt(t, letters.Prefs{Count: 2, KeySkills: []string{"SQL"}, Style: letters.StyleDepth})
	if none != depth {
		t.Fatalf("Depth changed the prompt:\n%s\nwant:\n%s", depth, none)
	}
	if strings.Contains(depth, growthLine) || strings.Contains(depth, bridgeLine) {
		t.Fatal("Depth carries a style line")
	}
	if d := letters.DefaultPrefs(); d.Style != letters.StyleDepth {
		t.Fatalf("the default style is %q, want depth", d.Style)
	}
}

// TestR95_GrowthAndBridgeAreMandateLines: each style is one Strict
// Mandate line, numbered after the focus lines (4–6 since run A dropped the
// data line, D132), once.
func TestR95_GrowthAndBridgeAreMandateLines(t *testing.T) {
	for style, line := range map[string]string{letters.StyleGrowth: growthLine, letters.StyleBridge: bridgeLine} {
		prompt := draftPrompt(t, letters.Prefs{Count: 2, KeySkills: []string{"SQL"}, Style: style})
		_, mandates, ok := strings.Cut(prompt, "\nStrict Mandates:\n")
		if !ok || strings.Count(prompt, line) != 1 || !strings.Contains(mandates, "\n7. "+line+"\n") {
			t.Errorf("%s: want Strict Mandate 7 to be %q:\n%s", style, line, mandates)
		}
	}
}

// TestR95_V1sPlanNeverEdited: whatever the style, V1's paragraph plan is
// in the prompt word for word, and no style line is in it.
func TestR95_V1sPlanNeverEdited(t *testing.T) {
	for _, style := range []string{letters.StyleDepth, letters.StyleGrowth, letters.StyleBridge} {
		prompt := draftPrompt(t, letters.Prefs{Count: 2, KeySkills: []string{"SQL"}, Style: style})
		plan, _, _ := strings.Cut(prompt, "Use the following profile details:")
		if !strings.Contains(plan, v1Plan) || strings.Contains(plan, growthLine) || strings.Contains(plan, bridgeLine) {
			t.Errorf("%s: V1's plan was edited:\n%s", style, plan)
		}
	}
}

// TestR95_GrowthFallsBackPerJob: Growth story applies only to a letter
// that features 2 or more entries; any other letter, decided per job,
// uses Depth.
func TestR95_GrowthFallsBackPerJob(t *testing.T) {
	p := kinds()
	prefs := letters.Prefs{Count: 2, Emphasis: []string{"s-now"}, KeySkills: []string{}, Style: letters.StyleGrowth}
	// The research job features two Research roles: Growth.
	if f := letters.ResolveFocus(job("Research Analyst", ""), p, prefs, letters.FocusPick{Auto: true}); f.Style != letters.StyleGrowth {
		t.Fatalf("two featured: style %q", f.Style)
	}
	// Default features the one emphasized role: Depth.
	if f := letters.ResolveFocus(job("Engineer", ""), p, prefs, letters.FocusPick{Auto: true}); f.Style != letters.StyleDepth || len(f.Featured) != 1 {
		t.Fatalf("one featured: %+v", f)
	}
	// One role to mention features one entry: Depth.
	prefs.Count = 1
	if f := letters.ResolveFocus(job("Research Analyst", ""), p, prefs, letters.FocusPick{Auto: true}); f.Style != letters.StyleDepth {
		t.Fatalf("count 1: style %q", f.Style)
	}
}

// TestR95_BridgeWithoutSkillsFallsBack: Skills bridge with no key skills
// uses Depth, and its line isn't sent.
func TestR95_BridgeWithoutSkillsFallsBack(t *testing.T) {
	p := kinds()
	prefs := letters.Prefs{Count: 2, KeySkills: []string{}, Style: letters.StyleBridge}
	if f := letters.ResolveFocus(job("Research Analyst", ""), p, prefs, letters.FocusPick{Auto: true}); f.Style != letters.StyleDepth {
		t.Fatalf("no skills: style %q", f.Style)
	}
	prefs.KeySkills = []string{"SQL"}
	if f := letters.ResolveFocus(job("Research Analyst", ""), p, prefs, letters.FocusPick{Auto: true}); f.Style != letters.StyleBridge {
		t.Fatalf("with skills: style %q", f.Style)
	}
	if prompt := draftPrompt(t, letters.Prefs{Count: 2, Style: letters.StyleBridge}); strings.Contains(prompt, bridgeLine) {
		t.Fatal("the bridge line went out with no key skills")
	}
}

// TestR95_UnofferedStyleFallsBackToDepth: a saved style LeGaJ no longer
// offers reads as Depth, keeping the other answers; one can't be saved.
func TestR95_UnofferedStyleFallsBackToDepth(t *testing.T) {
	f := newFixture(t)
	if err := f.db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO settings(key, value) VALUES ('letter_prefs', ?)`,
			`{"count":1,"emphasis":["e1"],"keySkills":["SQL"],"style":"mission"}`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	got, err := f.svc.Prefs(ctx)
	if err != nil || got.Style != letters.StyleDepth || got.Count != 1 || len(got.KeySkills) != 1 {
		t.Fatalf("read %+v, %v", got, err)
	}
	if _, err := f.svc.SavePrefs(ctx, letters.Prefs{Count: 2, Style: "mission"}); apperr.CodeOf(err) != apperr.CodeInvalid {
		t.Fatalf("saving an unoffered style: err = %v", err)
	}
	// No style saved (answers from before styles existed): Depth.
	if p, err := f.svc.SavePrefs(ctx, letters.Prefs{Count: 2}); err != nil || p.Style != letters.StyleDepth {
		t.Fatalf("no style: %+v, %v", p, err)
	}
}
