package letters_test

import (
	"strings"
	"testing"

	"github.com/bot-bbio/legaj/internal/letters"
	"github.com/bot-bbio/legaj/internal/profile"
)

// Track L's gate, round 1: the findings fixed in internal/letters.

// v1Parts is v1Letter's split.
var v1Parts = letters.Draft{Salutation: "Dear Hiring Team,", Opening: "Opening about Acme.",
	Body: []string{"First body.", "Second body."}, Closing: "Closing.", SignOff: "Sincerely,"}

// rename saves the fixture's profile under another full name.
func (f *fixture) rename(t *testing.T, name string) {
	t.Helper()
	p, err := f.prof.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	p.FullName = name
	if _, err := f.prof.Save(ctx, p); err != nil {
		t.Fatal(err)
	}
}

// TestR91_ProfileNameWithSuffixDropped: the name after "Sincerely," is the
// profile's own, whatever it holds: a suffix, a credential, pronouns
// (G-L1).
func TestR91_ProfileNameWithSuffixDropped(t *testing.T) {
	for _, name := range []string{"Jane Doe, PMP", "Sam Lee Jr.", "Ada Lovelace (she/her)", "Dr. Grace Hopper, PhD"} {
		for _, end := range []string{"Sincerely,\n\n" + name, "Sincerely,\n" + name, "Sincerely, " + name, "Sincerely,\n\n" + strings.ToUpper(name)} {
			text := strings.TrimSuffix(v1Letter, "Sincerely,\n\nAda Lovelace") + end
			if got, reason := letters.SplitLetter(text, name); reason != "" || fmtDraft(got) != fmtDraft(v1Parts) {
				t.Errorf("%q: split = %+v, %q", end, got, reason)
			}
		}
	}
	// A drafted letter for such a profile is had in one request.
	f := newFixture(t)
	f.rename(t, "Jane Doe, PMP")
	id := f.app(t, "Acme", "JD")
	f.ai.Push(reply(t, "Acme", func(m map[string]any) { m["name"] = "Jane Doe, PMP" }))
	d, err := f.svc.Draft(ctx, id)
	if err != nil || len(f.ai.Requests()) != 1 || d.SignOff != "Sincerely," {
		t.Fatalf("draft = %+v, %v after %d requests", d, err, len(f.ai.Requests()))
	}
	// Another person's name is still text after the sign-off.
	if _, reason := letters.SplitLetter(v1Letter+"\nJohn Smith, MBA", "Ada Lovelace"); reason == "" {
		t.Fatal("a second name below the sign-off split")
	}
}

// TestR91_MarkdownAndFenceStripped: a reply in a code fence or with
// Markdown emphasis splits as plain text, with the marks gone (G-LCR7).
func TestR91_MarkdownAndFenceStripped(t *testing.T) {
	for name, text := range map[string]string{
		"fenced":         "```\n" + v1Letter + "\n```",
		"fenced, tagged": "```text\n" + v1Letter + "\n```\n",
		"bold greeting":  strings.Replace(v1Letter, "Dear Hiring Team,", "**Dear Hiring Team,**", 1),
		"bold name":      strings.Replace(v1Letter, "Ada Lovelace", "**Ada Lovelace**", 1),
		"bold sign-off":  strings.Replace(v1Letter, "Sincerely,", "__Sincerely,__", 1),
		"bold in a body": strings.Replace(v1Letter, "First body.", "**First** body.", 1),
		"a heading":      "# Cover letter\n\n" + v1Letter,
		"heading marks":  strings.Replace(v1Letter, "Dear Hiring Team,", "## Dear Hiring Team,", 1),
	} {
		got, reason := letters.SplitLetter(text, "Ada Lovelace")
		if reason != "" || fmtDraft(got) != fmtDraft(v1Parts) {
			t.Errorf("%s: split = %+v, %q", name, got, reason)
		}
	}
}

// TestR91_HeaderAboveGreetingDropped: a letter header the model copied from
// the template (a date, an address, placeholders) goes, as LeGaJ prints
// its own (R72); a paragraph above the greeting is still refused (G-L7).
func TestR91_HeaderAboveGreetingDropped(t *testing.T) {
	for name, header := range map[string]string{
		"date and address": "27 December 2026\n\nAcme Corp\n123 Main St.\nSpringfield, IL 62701\n\n",
		"placeholders":     "[Date]\n[Company Name]\n[Company Address]\n\n",
		"attached":         "Acme Corp\n",
		"a comma":          "Acme Corp,\n123 Main St.\n\n",
		"commonwealth":     "The Hiring Manager,\nAcme Ltd,\n12 High Street,\nLondon\n\n",
		"to, then subject": "To,\nThe HR Manager,\nAcme Pvt Ltd,\nPune\n\nSubject: Application for Analyst\n\n",
		"a preamble":       "Here is your cover letter:\n\n",
	} {
		if got, reason := letters.SplitLetter(header+v1Letter, "Ada Lovelace"); reason != "" || fmtDraft(got) != fmtDraft(v1Parts) {
			t.Errorf("%s: split = %+v, %q", name, got, reason)
		}
	}
	for name, above := range map[string]string{
		"a sentence": "I am writing to apply for the role because I have long admired the company's mission, its people and its products.\n\n",
		"nine lines": strings.Repeat("Line\n", 9) + "\n",
	} {
		if _, reason := letters.SplitLetter(above+v1Letter, "Ada Lovelace"); !strings.Contains(reason, "greeting") {
			t.Errorf("%s: reason %q; want the greeting refused", name, reason)
		}
	}
}

// TestR91_MarkdownMarksOnlyWhenPaired: only paired emphasis marks go;
// text that merely holds asterisks or underscores is kept (round 2, R2-6).
func TestR91_MarkdownMarksOnlyWhenPaired(t *testing.T) {
	body := "I sized buffers at 2**20 and rewrote the `__init__` hooks."
	got, reason := letters.SplitLetter(strings.Replace(v1Letter, "First body.", body, 1), "Ada Lovelace")
	if reason != "" || got.Body[0] != body {
		t.Fatalf("split = %+v, %q", got, reason)
	}
	got, reason = letters.SplitLetter(strings.Replace(v1Letter, "Dear Hiring Team,", "Dear ____,", 1), "Ada Lovelace")
	if reason != "" || got.Salutation != "Dear ____," {
		t.Fatalf("blank greeting: %+v, %q", got, reason)
	}
}

// rewriteRequest drafts a letter for a new job at Acme, then regenerates
// body paragraph 1 and returns that request's system and message text.
func rewriteRequest(t *testing.T, f *fixture) (system, text string) {
	t.Helper()
	id := f.app(t, "Acme", "Acme builds engines.")
	f.ai.Push(reply(t, "Acme"))
	if _, err := f.svc.Draft(ctx, id); err != nil {
		t.Fatal(err)
	}
	f.ai.Push(`{"paragraph": "At Babbage & Co I kept the engine's tables."}`)
	if _, err := f.svc.RegenerateParagraph(ctx, id, letters.PartBody, 0); err != nil {
		t.Fatal(err)
	}
	reqs := f.ai.Requests()
	return reqs[len(reqs)-1].System, allText(reqs[len(reqs)-1])
}

// TestR83_RewriteCarriesTheFocus: a one-paragraph rewrite carries the
// letter's FOCUS block and its lines, and, for the user's own template,
// the note with its line (G-L4).
func TestR83_RewriteCarriesTheFocus(t *testing.T) {
	f := newFixture(t)
	if _, err := f.svc.SavePrefs(ctx, letters.Prefs{Count: 1, KeySkills: []string{"Mathematics"}, Style: letters.StyleDepth}); err != nil {
		t.Fatal(err)
	}
	system, text := rewriteRequest(t, f)
	for _, want := range []string{letters.BeginFocus, "- Analyst, Babbage & Co", "Key skills: Mathematics",
		`Paragraphs 2-3 are mainly about the entries under "Featured" in the FOCUS block`, "Connect the roles through the \"Key skills\""} {
		if !strings.Contains(text, want) {
			t.Errorf("the rewrite lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, letters.BeginNote) || strings.Contains(system, "except the NOTE block") {
		t.Fatalf("a note with no own template:\n%s\n%s", system, text)
	}
	// The built-in template: a saved note isn't sent (D99).
	if _, err := f.svc.SaveMode(ctx, letters.ModeLoose, "Shorter"); err != nil {
		t.Fatal(err)
	}
	if _, text = rewriteRequest(t, f); strings.Contains(text, letters.BeginNote) {
		t.Fatalf("the built-in template's rewrite has a note:\n%s", text)
	}
	// The user's own: the note, its line, and the data line's exception.
	if _, err := f.svc.SaveTemplate(ctx, ownTemplate); err != nil {
		t.Fatal(err)
	}
	system, text = rewriteRequest(t, f)
	if strings.Count(text, letters.BeginNote) != 1 || !strings.Contains(text, letters.BeginNote+"\nShorter\n"+letters.EndNote) ||
		!strings.Contains(text, noteMandate) || !strings.Contains(system, "except the NOTE block") {
		t.Fatalf("the own template's rewrite lacks its note:\n%s\n%s", system, text)
	}
}

// TestR22_OpeningRewriteNamesTheCompany: a rewritten opening must name the
// company when the greeting doesn't (G-LCR2).
func TestR22_OpeningRewriteNamesTheCompany(t *testing.T) {
	f := newFixture(t)
	id := f.app(t, "Acme", "JD")
	f.ai.Push(reply(t, "Acme"))
	if _, err := f.svc.Draft(ctx, id); err != nil {
		t.Fatal(err)
	}
	f.ai.Push(`{"paragraph": "I build compilers with care."}`)
	f.ai.Push(`{"paragraph": "I'm applying to build compilers at Acme."}`)
	d, err := f.svc.RegenerateParagraph(ctx, id, letters.PartOpening, 0)
	if err != nil || d.Opening != "I'm applying to build compilers at Acme." {
		t.Fatalf("opening = %q, %v", d.Opening, err)
	}
	reqs := f.ai.Requests()
	if len(reqs) != 3 || !strings.Contains(allText(reqs[2]), `never named the company "Acme"`) {
		t.Fatalf("%d requests; the retry: %s", len(reqs), allText(reqs[len(reqs)-1]))
	}
	// A greeting that names it is enough.
	id = f.app(t, "Acme", "JD")
	f.ai.Push(reply(t, "Acme", func(m map[string]any) { m["salutation"] = "Dear Acme team," }))
	if _, err := f.svc.Draft(ctx, id); err != nil {
		t.Fatal(err)
	}
	f.ai.Push(`{"paragraph": "I build compilers with care."}`)
	if d, err := f.svc.RegenerateParagraph(ctx, id, letters.PartOpening, 0); err != nil || d.Opening != "I build compilers with care." {
		t.Fatalf("with the greeting naming Acme: %q, %v", d.Opening, err)
	}
}

// TestR94_NoJobsStillFeaturesTaggedEntries: a profile with no experiences
// features its tagged projects and Research up to the count answer, and
// names no roles to mention (G-L6).
func TestR94_NoJobsStillFeaturesTaggedEntries(t *testing.T) {
	p := kinds()
	p.Experiences = nil
	f := letters.ResolveFocus(job("Research Assistant", ""), p, letters.DefaultPrefs(), letters.FocusPick{Auto: true})
	if f.Kind != "Research" || strings.Join(labels(f), "|") != "Survey toolkit|Ridership study" || f.Count != 0 {
		t.Fatalf("focus = %+v", f)
	}
	// Letter focus doesn't ask the count without two roles and saves 1 (R83),
	// so with no jobs the cut is the default count, whatever is saved (R2-4).
	one := letters.DefaultPrefs()
	one.Count = 1
	if f = letters.ResolveFocus(job("Research Assistant", ""), p, one, letters.FocusPick{Auto: true}); len(f.Featured) != 2 {
		t.Fatalf("count 1 saved: %+v", f)
	}
	// With jobs, R94's "up to R83's count" stands: one job, one entry.
	p = kinds()
	p.Experiences = p.Experiences[1:2]
	f = letters.ResolveFocus(job("Research Assistant", ""), p, letters.DefaultPrefs(), letters.FocusPick{Auto: true})
	if strings.Join(labels(f), "|") != "Research Assistant, Tidewater Institute" || f.Count != 1 {
		t.Fatalf("one job: %+v", f)
	}
}

// TestR21_ProfileLinksLeftOut: project and Research links never reach the
// prompt, as PRIVACY.md says (G-L8).
func TestR21_ProfileLinksLeftOut(t *testing.T) {
	f := newFixture(t)
	p, err := f.prof.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	p.Projects = []profile.Project{{Name: "Survey toolkit", Link: "https://lab.example/toolkit"}}
	p.Research = []profile.Project{{Name: "Ridership study", Link: "https://lab.example/~ada/thesis"}}
	if _, err := f.prof.Save(ctx, p); err != nil {
		t.Fatal(err)
	}
	id := f.app(t, "Acme", "JD")
	f.ai.Push(reply(t, "Acme"))
	if _, err := f.svc.Draft(ctx, id); err != nil {
		t.Fatal(err)
	}
	text := allText(f.ai.Requests()[0])
	if strings.Contains(text, "lab.example") || !strings.Contains(text, "Survey toolkit") || !strings.Contains(text, "Ridership study") {
		t.Fatalf("the prompt:\n%s", text)
	}
}
