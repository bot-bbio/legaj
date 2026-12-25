package followups_test

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/ai"
	"github.com/bot-bbio/legaj/internal/ai/aitest"
	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/followups"
	"github.com/bot-bbio/legaj/internal/profile"
	"github.com/bot-bbio/legaj/internal/store"
)

// Sentinels: the user's data a guided rewrite must never send (R87, D86).
const (
	sentinelTo          = "recipient.sentinel@example.com"
	sentinelInterviewer = "grace.sentinel@navy.example"
	sentinelTitle       = "TITLE-SENTINEL"
	sentinelNotes       = "NOTES-SENTINEL"
	sentinelURL         = "https://jobs.example.com/URL-SENTINEL"
	sentinelEmail       = "ada.sentinel@example.com"
	sentinelPhone       = "+1 555 010 7788"
	sentinelJD          = "DESCRIPTION-SENTINEL"
	sentinelOther       = "OTHER-COMPANY-SENTINEL"
)

// guideName is the user, as the profile and the drafts' sign-off have it.
const guideName = "Ada Lovelace"

const refusedTwice = "Gemini's rewrite didn't pass LeGaJ's checks twice. Your draft is unchanged."

// guideFixture is a follow-ups service with a scripted model, a profile
// holding the user's name, email and phone, and a recorder for the change
// events, at 10 November 2026 09:00 in Warsaw.
type guideFixture struct {
	*dueFixture
	rec  *events.Recorder
	fake *aitest.Fake
}

func newGuide(t *testing.T) *guideFixture {
	t.Helper()
	return newGuideWith(t, func(f *aitest.Fake) ai.Provider { return f })
}

// newGuideWith wires the provider that provider returns for the fixture's
// fake; nil wires none.
func newGuideWith(t *testing.T, provider func(*aitest.Fake) ai.Provider) *guideFixture {
	t.Helper()
	loc := zone(t, "Europe/Warsaw")
	f := newDue(t, loc)
	rec := &events.Recorder{}
	bus := events.NewBus(rec)
	prof := profile.NewService(f.db, bus, time.Now)
	if _, err := prof.Save(ctx, profile.Profile{FullName: guideName, Email: sentinelEmail, Phone: sentinelPhone}); err != nil {
		t.Fatal(err)
	}
	fake := &aitest.Fake{}
	var p ai.Provider
	if provider != nil {
		p = provider(fake)
	}
	f.svc = followups.NewService(followups.Config{
		DB: f.db, Bus: bus, Profile: prof, AI: p,
		Model: func(context.Context) string { return "gemini-test" },
		Now:   func() time.Time { return f.now },
		Loc:   func() *time.Location { return loc },
		Days:  func(context.Context) int { return f.days },
	})
	f.now = time.Date(2026, 11, 10, 9, 0, 0, 0, loc)
	return &guideFixture{dueFixture: f, rec: rec, fake: fake}
}

// lax is a model whose answer skipped the schema check: Go's own decode
// must still refuse a field it doesn't know.
type lax struct{ fake *aitest.Fake }

func (l lax) Generate(ctx context.Context, req ai.Request) (ai.Response, error) {
	req.Schema = nil
	return l.fake.Generate(ctx, req)
}

// job adds an Interviewing application with notes, a link and a
// description, none of which a guided rewrite may send.
func (g *guideFixture) job(t *testing.T, company, role string) int64 {
	t.Helper()
	ts := store.FormatTime(g.now.AddDate(0, 0, -8))
	id := g.exec(t, `INSERT INTO applications (company, role, url, description, notes, source, stage, applied_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, 'clip', 'interviewing', ?, ?, ?)`, company, role, sentinelURL, sentinelJD, sentinelNotes, ts, ts, ts)
	g.exec(t, `INSERT INTO stage_events (application_id, from_stage, to_stage, cause, reason, at)
		VALUES (?, 'applied', 'interviewing', 'user', '', ?)`, id, ts)
	return id
}

// rows is every stored follow-up, every column, as one string.
func (g *guideFixture) rows(t *testing.T) string {
	t.Helper()
	var s string
	if err := g.db.Reader().QueryRowContext(ctx, `SELECT json_group_array(json_array(id, application_id, round_id, kind, status,
		subject, body, created_at, resolved_at, recipient, due_kind, due_round_id, model)) FROM (SELECT * FROM followups ORDER BY id)`).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// changes counts the follow-up change events so far.
func (g *guideFixture) changes() int {
	n := 0
	for _, ev := range g.rec.Events() {
		if c, ok := ev.Payload.(events.Changed); ok && c.Entity == events.EntityFollowup {
			n++
		}
	}
	return n
}

func (g *guideFixture) storedModel(t *testing.T, app int64, k followups.Kind, status string) string {
	t.Helper()
	var m string
	if err := g.db.Reader().QueryRowContext(ctx, `SELECT model FROM followups WHERE application_id = ? AND kind = ? AND status = ?`,
		app, string(k), status).Scan(&m); err != nil {
		t.Fatal(err)
	}
	return m
}

func reply(t *testing.T, subject, body string) string {
	t.Helper()
	b, err := json.Marshal(map[string]string{"subject": subject, "body": body})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// asked is the text of a request the model received.
func asked(r ai.Request) string {
	var b strings.Builder
	for _, p := range r.Parts {
		b.WriteString(p.Text)
	}
	return b.String()
}

var markerRE = regexp.MustCompile(`<<<([A-Z_]+)>>>`)

// guideBlocks are the request's data blocks, in order (R87).
var guideBlocks = []string{"KIND", "COMPANY", "ROLE", "SUBJECT", "BODY", "DIRECTION"}

// splitBlocks returns each data block's value (the text between its
// markers, less the line breaks around it) and the text outside them.
func splitBlocks(t *testing.T, text string) (map[string]string, string) {
	t.Helper()
	values := map[string]string{}
	var outside strings.Builder
	rest := text
	for {
		m := markerRE.FindStringSubmatchIndex(rest)
		if m == nil {
			outside.WriteString(rest)
			return values, outside.String()
		}
		name := rest[m[2]:m[3]]
		if strings.HasPrefix(name, "END_") {
			t.Fatalf("%s closes a block that isn't open:\n%s", name, text)
		}
		outside.WriteString(rest[:m[0]])
		end := "<<<END_" + name + ">>>"
		body, after, ok := strings.Cut(rest[m[1]:], end)
		if !ok {
			t.Fatalf("block %s is never closed:\n%s", name, text)
		}
		values[name] = strings.TrimPrefix(strings.TrimSuffix(body, "\n"), "\n")
		rest = after
	}
}

// good is an answer that passes every check.
func good(t *testing.T) string {
	return reply(t, "Following up on the Analyst role", "Hi,\n\nI'm still keen on the Analyst role at Acme.\n\nBest regards,\n"+guideName)
}

func TestR87_ModelOver100Refused(t *testing.T) {
	g := newGuide(t)
	app := g.job(t, "Acme", "Analyst")
	in := followups.DraftInput{Kind: followups.KindAppliedNudge, AppID: app, Subject: "Hello", Body: "Hi,\n\nAny news?", Model: strings.Repeat("m", 101)}
	if _, err := g.svc.SaveDraft(ctx, in); apperr.CodeOf(err) != apperr.CodeInvalid {
		t.Fatalf("SaveDraft with a 101-character model: err = %v, want invalid", err)
	}
	if err := g.svc.Log(ctx, in, followups.StatusSent); apperr.CodeOf(err) != apperr.CodeInvalid {
		t.Fatalf("Log with a 101-character model: err = %v, want invalid", err)
	}
	if rows := g.rows(t); rows != "[]" {
		t.Fatalf("something was stored: %s", rows)
	}
	in.Model = strings.Repeat("é", 100)
	if _, err := g.svc.SaveDraft(ctx, in); err != nil {
		t.Fatalf("a 100-character model: %v", err)
	}
	if d := g.draft(t, followups.KindAppliedNudge, app, 0); d.Model != in.Model {
		t.Fatalf("stored model %q, want the 100 characters", d.Model)
	}
}
