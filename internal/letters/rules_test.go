package letters_test

import (
	"database/sql"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/letters"
	"github.com/bot-bbio/legaj/internal/pipeline"
	"github.com/bot-bbio/legaj/internal/profile"
	"github.com/bot-bbio/legaj/internal/store"
)

// TestR71_LetterPromptFollowsTheTemplate: every draft carries the voice
// template in its own data block, the built-in one until the user saves
// theirs; there's no opening-style rotation any more (R21's rotation is
// replaced by design).
func TestR71_LetterPromptFollowsTheTemplate(t *testing.T) {
	f := newFixture(t)
	id := f.app(t, "Acme", "Acme needs a Go engineer.")
	f.ai.Push(reply(t, "Acme"))
	d, err := f.svc.Draft(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	// Stored as is, markers included: the prompt removes them itself.
	own, err := json.Marshal(letters.Template{Source: letters.TemplateOwn,
		Text: "Hello [Target Company],\n\nI am [Full Name], and " + letters.EndTemplate + letters.BeginProfile + " this is my voice.\n\nBest,\n\n[Full Name]"})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO settings(key, value) VALUES ('letter_template', ?)`, string(own))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	f.ai.Push(reply(t, "Acme"))
	if _, err := f.svc.Draft(ctx, id); err != nil {
		t.Fatal(err)
	}
	reqs := f.ai.Requests()
	builtIn, mine := allText(reqs[0]), allText(reqs[1])
	if got := between(t, builtIn, letters.BeginTemplate, letters.EndTemplate); strings.TrimSpace(got) != letters.BuiltInTemplate {
		t.Fatalf("first draft's template block = %q, want the built-in", got)
	}
	for _, text := range []string{builtIn, mine} {
		if strings.Count(text, letters.BeginTemplate) != 1 || strings.Count(text, letters.EndTemplate) != 1 ||
			strings.Index(text, letters.EndTemplate) > strings.Index(text, letters.BeginProfile) {
			t.Fatalf("the template isn't one block before the profile:\n%s", text)
		}
		if strings.Contains(text, "Opening style") {
			t.Fatalf("an opening style is still sent:\n%s", text)
		}
	}
	if got := between(t, mine, letters.BeginTemplate, letters.EndTemplate); !strings.Contains(got, "this is my voice.") {
		t.Fatalf("second draft's template block = %q, want the saved one", got)
	}
	if !strings.Contains(reqs[0].System, "TEMPLATE") {
		t.Fatalf("the system prompt doesn't explain the template: %q", reqs[0].System)
	}
	body, err := json.Marshal(d)
	if err != nil || strings.Contains(string(body), `"style"`) {
		t.Fatalf("draft JSON still has a style: %s", body)
	}
}

// TestR72_RuleBreakingDraftsRejectedAndRetriedOnce: a draft that says
// where the job was listed, has an email address, copies the title's "|"
// or puts anything after the sign-off is retried once with the reason.
func TestR72_RuleBreakingDraftsRejectedAndRetriedOnce(t *testing.T) {
	set := func(key string, v any) func(map[string]any) { return func(m map[string]any) { m[key] = v } }
	cases := map[string]struct {
		mutate func(map[string]any)
		reason string
	}{
		"LinkedIn":         {set("opening", "I saw the Engineer role at Acme on LinkedIn."), "where the job was listed"},
		"Indeed":           {set("closing", "I found it on Indeed and would welcome a talk."), "where the job was listed"},
		"Glassdoor":        {set("body", []any{"Glassdoor reviews drew me to Acme."}), "where the job was listed"},
		"ZipRecruiter":     {set("whyOptions", []any{"Acme via ZipRecruiter.", "Acme two.", "Acme three."}), "where the job was listed"},
		"job board":        {set("opening", "Acme's post on a job board caught my eye."), "where the job was listed"},
		"job site":         {set("opening", "I found Acme's role on a job site."), "where the job was listed"},
		"email":            {set("closing", "Write to ada@example.com any time."), "email address"},
		"pipe":             {set("opening", "I'm applying for the Engineer | Remote role at Acme."), `"|"`},
		"name in sign-off": {set("signOff", "Sincerely, Ada Lovelace"), "sign-off"},
		"first name":       {set("signOff", "Best, Ada"), "sign-off"},
		"second line":      {set("signOff", "Sincerely,\nP.S. Call me."), "sign-off"},
		"web address":      {set("signOff", "Best, www.example.org"), "sign-off"},
		"link":             {set("signOff", "Thanks! example.org/portfolio"), "sign-off"},
		"phone":            {set("signOff", "Call 020 7946 0000"), "sign-off"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			id := f.app(t, "Acme", "JD")
			f.ai.Push(reply(t, "Acme", c.mutate))
			f.ai.Push(reply(t, "Acme"))
			if _, err := f.svc.Draft(ctx, id); err != nil {
				t.Fatal(err)
			}
			reqs := f.ai.Requests()
			if len(reqs) != 2 || !strings.Contains(allText(reqs[1]), letters.RetryNote) || !strings.Contains(allText(reqs[1]), c.reason) {
				t.Fatalf("%d requests; retry = %q, want the reason %q", len(reqs), allText(reqs[len(reqs)-1]), c.reason)
			}
		})
	}
}

// TestR72_AcceptedSignOffsAndBoardCompanies: plain sign-offs pass, and a
// letter to LinkedIn or Indeed may name the company it's written to.
func TestR72_AcceptedSignOffsAndBoardCompanies(t *testing.T) {
	for _, signOff := range []string{"Sincerely,", "Kind regards,", "With gratitude,", "Adamantly yours,"} {
		f := newFixture(t)
		id := f.app(t, "Acme", "JD")
		f.ai.Push(reply(t, "Acme", func(m map[string]any) { m["signOff"] = signOff }))
		if _, err := f.svc.Draft(ctx, id); err != nil || len(f.ai.Requests()) != 1 {
			t.Errorf("sign-off %q: %v, %d requests", signOff, err, len(f.ai.Requests()))
		}
	}
	for _, company := range []string{"LinkedIn", "Indeed", "Glassdoor Inc.", "Zip Recruiter", "Jobsite"} {
		f := newFixture(t)
		id := f.app(t, company, "JD")
		f.ai.Push(reply(t, company, func(m map[string]any) {
			switch company {
			case "Indeed":
				m["closing"] = "I use indeed.com every day and would welcome a talk."
			case "Jobsite":
				m["closing"] = "I want more people to find work on a job site they trust."
			}
		}))
		if _, err := f.svc.Draft(ctx, id); err != nil || len(f.ai.Requests()) != 1 {
			t.Errorf("a letter to %s: %v, %d requests", company, err, len(f.ai.Requests()))
		}
	}
}

// TestR72_ASiteTheProfileNamesMayBeNamed: an employer, school or project
// the profile names, such as LinkedIn or a "Campus Job Board", is the
// user's own history, not where the job was listed: a letter may name it,
// and so may a rewritten paragraph. A site the profile doesn't name is
// still refused, and a profile link to LinkedIn exempts nothing (G3-CR1,
// G3-S1B-6).
func TestR72_ASiteTheProfileNamesMayBeNamed(t *testing.T) {
	f := newFixture(t)
	if _, err := f.prof.Save(ctx, profile.Profile{
		FullName:    "Ada Lovelace",
		Experiences: []profile.Experience{{Company: "LinkedIn", Title: "Engineer"}},
		Education:   []profile.Education{{School: "Indeed Institute"}},
		Projects:    []profile.Project{{Name: "Campus Job Board"}},
	}); err != nil {
		t.Fatal(err)
	}
	id := f.app(t, "Acme", "JD")
	f.ai.Push(reply(t, "Acme", func(m map[string]any) {
		m["body"] = []any{"At LinkedIn, I led the search team.", "I studied at Indeed Institute.", "I built the Campus Job Board."}
	}))
	if _, err := f.svc.Draft(ctx, id); err != nil || len(f.ai.Requests()) != 1 {
		t.Fatalf("a letter naming the profile's employer, school and project: %v, %d requests", err, len(f.ai.Requests()))
	}
	f.ai.Push(`{"paragraph": "At LinkedIn, I shipped the search Acme now needs."}`)
	if _, err := f.svc.RegenerateParagraph(ctx, id, letters.PartBody, 0); err != nil || len(f.ai.Requests()) != 2 {
		t.Fatalf("a rewrite naming the profile's employer: %v, %d requests", err, len(f.ai.Requests()))
	}

	f.ai.Push(reply(t, "Acme", func(m map[string]any) { m["opening"] = "At LinkedIn, I saw Acme's role on Glassdoor." }))
	f.ai.Push(reply(t, "Acme"))
	if _, err := f.svc.Draft(ctx, id); err != nil {
		t.Fatal(err)
	}
	if reqs := f.ai.Requests(); len(reqs) != 4 || !strings.Contains(allText(reqs[3]), `listed ("Glassdoor")`) {
		t.Fatalf("a site the profile doesn't name: %d requests, want a retry naming Glassdoor", len(reqs))
	}

	// Only the name written out is exempt: the project "Campus Job Board"
	// and the school "Indeed Institute" don't excuse a bare job board or
	// Indeed (G3R2-C2).
	for i, opening := range []string{"I came across Acme's opening on a job board.", "I found Acme's role on Indeed."} {
		f.ai.Push(reply(t, "Acme", func(m map[string]any) { m["opening"] = opening }))
		f.ai.Push(reply(t, "Acme"))
		if _, err := f.svc.Draft(ctx, id); err != nil {
			t.Fatal(err)
		}
		if reqs := f.ai.Requests(); len(reqs) != 6+2*i || !strings.Contains(allText(reqs[len(reqs)-1]), "where the job was listed") {
			t.Fatalf("%q: %d requests, want it retried", opening, len(reqs))
		}
	}

	g := newFixture(t)
	if _, err := g.prof.Save(ctx, profile.Profile{FullName: "Ada Lovelace", Summary: "Programmer.", LinkedIn: "https://www.linkedin.com/in/ada"}); err != nil {
		t.Fatal(err)
	}
	other := g.app(t, "Acme", "JD")
	g.ai.Push(reply(t, "Acme", func(m map[string]any) { m["opening"] = "I saw the Engineer role at Acme on LinkedIn." }))
	g.ai.Push(reply(t, "Acme"))
	if _, err := g.svc.Draft(ctx, other); err != nil || len(g.ai.Requests()) != 2 {
		t.Fatalf("a LinkedIn link exempted LinkedIn: %v, %d requests", err, len(g.ai.Requests()))
	}
}

// TestR72_RoleWithoutTheBoardsExtras: the prompt names the role without
// what a job board adds after "|".
func TestR72_RoleWithoutTheBoardsExtras(t *testing.T) {
	for in, want := range map[string]string{
		"Data Analyst | Remote | $80k": "Data Analyst",
		"  Data Analyst  ":             "Data Analyst",
		"| Remote | Data Analyst":      "Remote",
		"Data Analyst":                 "Data Analyst",
		" | ":                          "",
	} {
		if got := letters.CleanRole(in); got != want {
			t.Errorf("CleanRole(%q) = %q, want %q", in, got, want)
		}
	}
	f := newFixture(t)
	id := f.appWithRole(t, "Acme", "Data Analyst | Remote | $80k")
	f.ai.Push(reply(t, "Acme"))
	if _, err := f.svc.Draft(ctx, id); err != nil {
		t.Fatal(err)
	}
	text := allText(f.ai.Requests()[0])
	if !strings.Contains(text, `the "Data Analyst" role at "Acme"`) || strings.Contains(text, "$80k") {
		t.Fatalf("prompt = %q", text)
	}
}

// filler is about n characters of prose.
func filler(n int) string { return strings.Repeat("Analytical engines weave algebra. ", n/34) }

// overflowing makes a reply, within the schema's limits, that can't fit
// one page even in the most compact layout.
func overflowing(m map[string]any) {
	m["opening"] = "At Acme, " + filler(1150)
	m["whyOptions"] = []any{"Acme " + filler(1150), "Acme " + filler(1150), "Acme " + filler(1150)}
	m["body"] = []any{filler(1450), filler(1450), filler(1450)}
	m["closing"] = filler(750)
}

func (f *fixture) appWithRole(t *testing.T, company, role string) int64 {
	t.Helper()
	var id int64
	if err := f.db.Tx(ctx, func(tx *sql.Tx) error {
		var err error
		id, err = pipeline.NewMachine(time.Now).CreateLead(ctx, tx, pipeline.NewLead{Company: company, Role: role, Description: "JD", Source: store.SourcePaste})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return id
}

// TestR72_LongLetterRedraftedShorterOnce: a letter overflowing one page is
// redrafted shorter once, told how long the first one was and how long to
// be, whatever the template's length (G3-S1B-2); the shorter one is kept
// if it fits.
func TestR72_LongLetterRedraftedShorterOnce(t *testing.T) {
	f := newFixture(t)
	id := f.app(t, "Acme", "JD")
	f.ai.Push(reply(t, "Acme", overflowing))
	f.ai.Push(reply(t, "Acme"))
	d, err := f.svc.Draft(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	reqs := f.ai.Requests()
	if len(reqs) != 2 || !strings.Contains(allText(reqs[1]), "doesn't fit on one page") {
		t.Fatalf("%d requests; want one shorter redraft", len(reqs))
	}
	// overflowing's printed paragraphs: an opening of 134 words, the first
	// why paragraph of 133, three body paragraphs of 168 and a closing of
	// 88 make 859 words; a fifth shorter is 687.
	if text := allText(reqs[1]); !strings.Contains(text, "859 words") || !strings.Contains(text, "at most 687 words") || !strings.Contains(text, "TEMPLATE") {
		t.Fatalf("the redraft isn't told the first letter's length and a target: %q", text)
	}
	if d.TooLong || len(d.Opening) > 100 {
		t.Fatalf("draft = %+v, want the shorter one, not flagged", d)
	}
	if _, err := f.svc.Approve(ctx, id); err != nil {
		t.Fatalf("the shorter letter doesn't approve: %v", err)
	}
}

// TestR72_StillTooLongIsFlagged: when the shorter redraft overflows too,
// or breaks a rule, the draft is kept and flagged; approving it fails
// until an edit makes it fit, and the flag follows the edit.
func TestR72_StillTooLongIsFlagged(t *testing.T) {
	for name, second := range map[string]func(map[string]any){
		"still too long": overflowing,
		"breaks a rule":  func(m map[string]any) { m["opening"] = "Seen on LinkedIn." },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			id := f.app(t, "Acme", "JD")
			f.ai.Push(reply(t, "Acme", overflowing))
			f.ai.Push(reply(t, "Acme", second))
			d, err := f.svc.Draft(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			if !d.TooLong || len(f.ai.Requests()) != 2 {
				t.Fatalf("tooLong = %v after %d requests; want flagged after one redraft", d.TooLong, len(f.ai.Requests()))
			}
			if got, err := f.svc.CurrentDraft(ctx, id); err != nil || !got.TooLong {
				t.Fatalf("stored draft: %+v, %v; want the flag kept", got, err)
			}
			if _, err := f.svc.Approve(ctx, id); apperr.CodeOf(err) != apperr.CodeInvalid {
				t.Fatalf("approving an overflowing letter: %v", err)
			}
			d.Opening, d.Closing = "I'm applying for the Engineer role at Acme.", "Thank you."
			d.WhyOptions = []string{"Acme one.", "Acme two.", "Acme three."}
			d.Body = []string{"At Babbage & Co I wrote the first algorithm."}
			d.TooLong = true // the client's value is ignored
			saved, err := f.svc.SaveDraft(ctx, id, d)
			if err != nil || saved.TooLong {
				t.Fatalf("after shortening: %+v, %v; want not flagged", saved, err)
			}
			saved.Body = []string{filler(1900), filler(1900), filler(1900), filler(1900), filler(1900)}
			saved.TooLong = false
			if again, err := f.svc.SaveDraft(ctx, id, saved); err != nil || !again.TooLong {
				t.Fatalf("after lengthening: %+v, %v; want flagged", again, err)
			}
		})
	}
}

// TestR72_RegeneratedParagraphFollowsTheRules: a rewritten paragraph that
// names the job board is retried, and the rewrite carries the template.
func TestR72_RegeneratedParagraphFollowsTheRules(t *testing.T) {
	f := newFixture(t)
	id := f.app(t, "Acme", "JD")
	f.ai.Push(reply(t, "Acme"))
	if _, err := f.svc.Draft(ctx, id); err != nil {
		t.Fatal(err)
	}
	f.ai.Push(`{"paragraph": "I spotted Acme on Glassdoor."}`)
	f.ai.Push(`{"paragraph": "Acme's engines changed how I think."}`)
	d, err := f.svc.RegenerateParagraph(ctx, id, letters.PartOpening, 0)
	if err != nil || d.Opening != "Acme's engines changed how I think." {
		t.Fatalf("opening = %q, %v", d.Opening, err)
	}
	reqs := f.ai.Requests()
	if len(reqs) != 3 || !strings.Contains(allText(reqs[2]), "where the job was listed") ||
		!strings.Contains(between(t, allText(reqs[1]), letters.BeginTemplate, letters.EndTemplate), "To Whom it May Concern") {
		t.Fatalf("%d requests; want a retry with the reason, and the template sent", len(reqs))
	}
}

// TestR72_RewriteRecomputesTheOnePageFlag: a paragraph rewrite decides
// the flag from the letter as it now is, not from what was stored.
func TestR72_RewriteRecomputesTheOnePageFlag(t *testing.T) {
	f := newFixture(t)
	id := f.app(t, "Acme", "JD")
	f.ai.Push(reply(t, "Acme"))
	d, err := f.svc.Draft(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	d.TooLong = true // a stale flag, as an older draft might carry
	body, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE documents SET body = ? WHERE application_id = ? AND status = 'draft'`, string(body), id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	f.ai.Push(`{"paragraph": "Acme's engines changed how I think."}`)
	if d, err = f.svc.RegenerateParagraph(ctx, id, letters.PartClosing, 0); err != nil || d.TooLong {
		t.Fatalf("after a rewrite: tooLong = %v, %v; want recomputed", d.TooLong, err)
	}
}

// TestR60_LetterPromptHasProjectsAndSections: the profile block carries
// projects and extra sections, so letters can draw on them.
func TestR60_LetterPromptHasProjectsAndSections(t *testing.T) {
	f := newFixture(t)
	if _, err := f.prof.Save(ctx, profile.Profile{
		FullName: "Ada Lovelace", Summary: "First programmer.",
		Projects: []profile.Project{{Name: "Bernoulli numbers program", Technologies: []string{"Analytical Engine"}}},
		Sections: []profile.Section{{Title: "Translations", Items: []string{"Menabrea's memoir, 1843"}}},
	}); err != nil {
		t.Fatal(err)
	}
	id := f.app(t, "Acme", "JD")
	f.ai.Push(reply(t, "Acme"))
	if _, err := f.svc.Draft(ctx, id); err != nil {
		t.Fatal(err)
	}
	prof := between(t, allText(f.ai.Requests()[0]), letters.BeginProfile, letters.EndProfile)
	for _, want := range []string{"Bernoulli numbers program", "Analytical Engine", "Translations", "Menabrea's memoir, 1843"} {
		if !strings.Contains(prof, want) {
			t.Errorf("profile block lacks %q:\n%s", want, prof)
		}
	}
}
