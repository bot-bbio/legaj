package letters_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/ai"
	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/letters"
	"github.com/bot-bbio/legaj/internal/store"
)

// v1Letter is a reply in V1's shape: greeting, four paragraphs, the
// sign-off and the name, separated by blank lines.
const v1Letter = "Dear Hiring Team,\n\nOpening about Acme.\n\nFirst body.\n\nSecond body.\n\nClosing.\n\nSincerely,\n\nAda Lovelace"

func TestR91_SplitsGreetingFourParagraphsSignOff(t *testing.T) {
	want := letters.Draft{Salutation: "Dear Hiring Team,", Opening: "Opening about Acme.",
		Body: []string{"First body.", "Second body."}, Closing: "Closing.", SignOff: "Sincerely,"}
	for name, text := range map[string]string{
		"V1's shape":          v1Letter,
		"CRLF and spaces":     "\r\n  " + strings.ReplaceAll(v1Letter, "\n", "  \r\n") + "\r\n\r\n",
		"extra blank lines":   strings.ReplaceAll(v1Letter, "\n\n", "\n\n\n \n"),
		"hard-wrapped":        strings.Replace(v1Letter, "First body.", "First\nbody.", 1),
		"greeting attached":   strings.Replace(v1Letter, "Team,\n\n", "Team,\n", 1),
		"sign-off attached":   strings.Replace(v1Letter, "Closing.\n\nSincerely,\n\n", "Closing.\nSincerely,\n", 1),
		"no name":             strings.TrimSuffix(v1Letter, "\n\nAda Lovelace"),
		"greeting with colon": strings.Replace(v1Letter, "Dear Hiring Team,", "To the Acme team:", 1),
	} {
		t.Run(name, func(t *testing.T) {
			got, reason := letters.SplitLetter(text, "Ada Lovelace")
			w := want
			if name == "greeting with colon" {
				w.Salutation = "To the Acme team:"
			}
			if reason != "" || fmtDraft(got) != fmtDraft(w) {
				t.Fatalf("split = %+v, %q\nwant    %+v", got, reason, w)
			}
		})
	}
	for name, c := range map[string]struct{ text, reason string }{
		"three paragraphs":          {strings.Replace(v1Letter, "Second body.\n\n", "", 1), "3 paragraphs"},
		"five paragraphs":           {strings.Replace(v1Letter, "Second body.", "Second body.\n\nThird body.", 1), "5 paragraphs"},
		"no greeting":               {strings.Replace(v1Letter, "Dear Hiring Team,\n\n", "I am writing to apply.\n\n", 1), "greeting"},
		"no sign-off":               {strings.TrimSuffix(v1Letter, "\n\nSincerely,\n\nAda Lovelace"), "sign-off"},
		"a sentence for a sign-off": {strings.Replace(v1Letter, "Sincerely,\n\nAda Lovelace", "With thanks. Regards,", 1), "sign-off"},
		"below the name":            {v1Letter + "\nada@example.com", "sign-off"},
		"empty":                     {" \n\n ", "empty"},
	} {
		t.Run(name, func(t *testing.T) {
			if got, reason := letters.SplitLetter(c.text, "Ada Lovelace"); !strings.Contains(reason, c.reason) {
				t.Fatalf("split = %+v, reason %q; want a reason naming %q", got, reason, c.reason)
			}
		})
	}

	// A drafted letter is those parts, and nothing else is stored.
	f := newFixture(t)
	id := f.app(t, "Acme", "JD")
	f.ai.Push(reply(t, "Acme"))
	d, err := f.svc.Draft(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if d.Salutation != "Dear Hiring Team," || d.Opening != "I'm applying for the Engineer role at Acme." ||
		strings.Join(d.Body, "|") != "At Babbage & Co I wrote the first algorithm.|I would bring the same care to the work here." ||
		d.Closing != "I'd welcome the chance to talk." || d.SignOff != "Sincerely," {
		t.Fatalf("draft = %+v", d)
	}
	var body string
	if err := f.db.Reader().QueryRowContext(ctx, `SELECT body FROM documents WHERE application_id = ? AND status = 'draft'`, id).Scan(&body); err != nil {
		t.Fatal(err)
	}
	var stored map[string]any
	if err := json.Unmarshal([]byte(body), &stored); err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{"whyOptions", "chosenWhy"} {
		if _, ok := stored[gone]; ok {
			t.Errorf("the stored draft still has %s: %s", gone, body)
		}
	}
}

func TestR91_NameAfterSincerelyDropped(t *testing.T) {
	for tailText, signOff := range map[string]string{
		"Sincerely,\n\nAda Lovelace": "Sincerely,",
		"Sincerely,\nAda Lovelace":   "Sincerely,",
		"Sincerely, Ada Lovelace":    "Sincerely,",
		"Best, Ada":                  "Best,",
		"Kind regards,\nA. Lovelace": "Kind regards,",
	} {
		f := newFixture(t)
		id := f.app(t, "Acme", "JD")
		f.ai.Push(reply(t, "Acme", tail(tailText)))
		d, err := f.svc.Draft(ctx, id)
		if err != nil || len(f.ai.Requests()) != 1 {
			t.Fatalf("%q: %v after %d requests", tailText, err, len(f.ai.Requests()))
		}
		if d.SignOff != signOff || strings.Contains(fmtDraft(d), "Lovelace") || strings.Contains(fmtDraft(d), "Ada") {
			t.Fatalf("%q: draft = %+v; want the sign-off %q and no name", tailText, d, signOff)
		}
	}
}

// letterFailure is the application's stored failure reason (R91).
func (f *fixture) letterFailure(t *testing.T, id int64) string {
	t.Helper()
	var reason string
	if err := f.db.Reader().QueryRowContext(ctx, `SELECT letter_failure FROM applications WHERE id = ?`, id).Scan(&reason); err != nil {
		t.Fatal(err)
	}
	return reason
}

func (f *fixture) drafts(t *testing.T, id int64) int {
	t.Helper()
	var n int
	if err := f.db.Reader().QueryRowContext(ctx, `SELECT count(*) FROM documents WHERE application_id = ? AND status = 'draft'`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func fiveParagraphs(m map[string]any) {
	m["body"] = []any{"First body.", "Second body.", "Third body."}
}

func TestR91_UnsplittableRetriedThenReasonStored(t *testing.T) {
	f := newFixture(t)
	id := f.app(t, "Acme", "JD")
	f.ai.Push(reply(t, "Acme", fiveParagraphs))
	f.ai.Push(reply(t, "Acme"))
	if _, err := f.svc.Draft(ctx, id); err != nil {
		t.Fatalf("the retry should have succeeded: %v", err)
	}
	reqs := f.ai.Requests()
	if len(reqs) != 2 || !strings.Contains(allText(reqs[1]), letters.RetryNote+" it had 5 paragraphs") {
		t.Fatalf("%d requests; the retry must say why", len(reqs))
	}

	g := newFixture(t)
	gid := g.app(t, "Acme", "JD")
	g.ai.Push(reply(t, "Acme", fiveParagraphs))
	g.ai.Push(reply(t, "Acme", fiveParagraphs))
	_, err := g.svc.Draft(ctx, gid)
	if apperr.CodeOf(err) != apperr.CodeAIInvalidOutput || len(g.ai.Requests()) != 2 {
		t.Fatalf("err = %v after %d requests, want invalid output after one retry", err, len(g.ai.Requests()))
	}
	if !strings.Contains(apperr.UserMessage(err), "5 paragraphs") {
		t.Fatalf("message %q doesn't give the reason", apperr.UserMessage(err))
	}
	if got := g.letterFailure(t, gid); got != apperr.UserMessage(err) {
		t.Fatalf("stored reason = %q, want %q", got, apperr.UserMessage(err))
	}
	if n := g.drafts(t, gid); n != 0 {
		t.Fatalf("%d drafts saved after a failure", n)
	}
}

func TestR91_AIErrorReasonStored(t *testing.T) {
	busy := apperr.New(apperr.CodeAIRateLimited, "Gemini's free quota is used up for now.")
	f := newFixture(t)
	id := f.app(t, "Acme", "JD")
	f.ai.PushErr(busy)
	if _, err := f.svc.Draft(ctx, id); apperr.CodeOf(err) != apperr.CodeAIRateLimited || len(f.ai.Requests()) != 1 {
		t.Fatalf("err = %v after %d requests", err, len(f.ai.Requests()))
	}
	if got := f.letterFailure(t, id); got != "Gemini's free quota is used up for now." {
		t.Fatalf("stored reason = %q", got)
	}

	// An answer Gemini declined or cut off is tried once more; the second
	// one's message is stored.
	declined := apperr.New(apperr.CodeAIInvalidOutput, "Gemini declined to answer this request.")
	g := newFixture(t)
	gid := g.app(t, "Acme", "JD")
	g.ai.PushErr(declined)
	g.ai.PushErr(declined)
	if _, err := g.svc.Draft(ctx, gid); apperr.CodeOf(err) != apperr.CodeAIInvalidOutput || len(g.ai.Requests()) != 2 {
		t.Fatalf("err = %v after %d requests, want one retry", err, len(g.ai.Requests()))
	}
	if got := g.letterFailure(t, gid); got != "Gemini declined to answer this request." {
		t.Fatalf("stored reason = %q", got)
	}

	// A draft cancelled while Gemini works isn't a failure to show.
	h := newFixture(t)
	hid := h.app(t, "Acme", "JD")
	cancelled, cancel := context.WithCancel(ctx)
	h.ai.Respond = func(ai.Request) (string, error) {
		cancel()
		return "", context.Canceled
	}
	if _, err := h.svc.Draft(cancelled, hid); err == nil || len(h.ai.Requests()) != 1 {
		t.Fatalf("a cancelled draft: %v after %d requests", err, len(h.ai.Requests()))
	}
	if got := h.letterFailure(t, hid); got != "" {
		t.Fatalf("a cancelled draft stored %q", got)
	}
}

func TestR91_NextDraftClearsTheReason(t *testing.T) {
	f := newFixture(t)
	id := f.app(t, "Acme", "JD")
	f.ai.PushErr(apperr.New(apperr.CodeAIUnavailable, "Gemini is busy. Try again in a minute."))
	if _, err := f.svc.Draft(ctx, id); err == nil {
		t.Fatal("the failing draft succeeded")
	}
	if f.letterFailure(t, id) == "" {
		t.Fatal("no reason stored")
	}
	f.ai.Push(reply(t, "Acme"))
	if _, err := f.svc.Draft(ctx, id); err != nil {
		t.Fatal(err)
	}
	if got := f.letterFailure(t, id); got != "" {
		t.Fatalf("after a successful draft the reason is still %q", got)
	}
}

func TestR91_RulesRunOnTheParts(t *testing.T) {
	for name, c := range map[string]struct {
		mutate func(map[string]any)
		reason string
	}{
		"company only in the closing": {func(m map[string]any) {
			m["opening"] = "I'm applying for the Engineer role."
			m["closing"] = "I'd welcome the chance to talk with Acme."
		}, `never named the company "Acme"`},
		"placeholder in the second body paragraph": {func(m map[string]any) {
			m["body"] = []any{"At Babbage & Co I wrote the first algorithm.", "I'd bring that to [Company]."}
		}, "placeholder"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			id := f.app(t, "Acme", "JD")
			f.ai.Push(reply(t, "Acme", c.mutate))
			f.ai.Push(reply(t, "Acme"))
			if _, err := f.svc.Draft(ctx, id); err != nil {
				t.Fatal(err)
			}
			if reqs := f.ai.Requests(); len(reqs) != 2 || !strings.Contains(allText(reqs[1]), c.reason) {
				t.Fatalf("%d requests; want a retry naming %q", len(reqs), c.reason)
			}
		})
	}
	// The greeting may be what names the company.
	f := newFixture(t)
	id := f.app(t, "Acme", "JD")
	f.ai.Push(reply(t, "Acme", func(m map[string]any) {
		m["salutation"], m["opening"] = "Dear Acme team,", "I'm applying for the Engineer role."
	}))
	if _, err := f.svc.Draft(ctx, id); err != nil || len(f.ai.Requests()) != 1 {
		t.Fatalf("a greeting naming the company: %v, %d requests", err, len(f.ai.Requests()))
	}
}

func TestR91_PDFHasFourParagraphs(t *testing.T) {
	f := newFixture(t)
	id := f.app(t, "Acme", "JD")
	f.ai.Push(reply(t, "Acme"))
	d, err := f.svc.Draft(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	p, err := f.prof.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	l := letters.ToPDF(d, p, store.Application{Company: "Acme"}, time.Now())
	want := []string{d.Opening, d.Body[0], d.Body[1], d.Closing}
	if strings.Join(l.Paragraphs, "\n") != strings.Join(want, "\n") || l.Salutation != "Dear Hiring Team," ||
		l.Closing != "Sincerely," || l.Signature != "Ada Lovelace" {
		t.Fatalf("letter = %+v; want four paragraphs, the sign-off and the profile's name", l)
	}
}
