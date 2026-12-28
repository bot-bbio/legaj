package followups_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/followups"
	"github.com/bot-bbio/legaj/internal/profile"
	"github.com/bot-bbio/legaj/internal/store"
)

var allKinds = []followups.Kind{followups.KindAppliedNudge, followups.KindThankYou, followups.KindCheckIn, followups.KindCustom}

var (
	noDue      = followups.DueRef{Kind: followups.DueNone}
	nudgeDue   = followups.DueRef{Kind: followups.KindAppliedNudge}
	checkInDue = followups.DueRef{Kind: followups.KindCheckIn}
)

func thanksDue(round int64) followups.DueRef {
	return followups.DueRef{Kind: followups.KindThankYou, RoundID: round}
}

// newKinds is a due fixture whose drafts are signed "Ada Lovelace", with a
// recorder for the change events, at 10 November 2026 09:00 in Warsaw.
func newKinds(t *testing.T) (*dueFixture, *events.Recorder) {
	t.Helper()
	loc := zone(t, "Europe/Warsaw")
	f := newDue(t, loc)
	rec := &events.Recorder{}
	bus := events.NewBus(rec)
	prof := profile.NewService(f.db, bus, time.Now)
	if _, err := prof.Save(ctx, profile.Profile{FullName: "Ada Lovelace"}); err != nil {
		t.Fatal(err)
	}
	f.svc = followups.NewService(followups.Config{
		DB: f.db, Bus: bus, Profile: prof,
		Now:  func() time.Time { return f.now },
		Loc:  func() *time.Location { return loc },
		Days: func(context.Context) int { return f.days },
	})
	f.now = time.Date(2026, 11, 10, 9, 0, 0, 0, loc)
	return f, rec
}

// round adds an hour-long round that started at start.
func (f *dueFixture) round(t *testing.T, app int64, start time.Time, interviewers string) int64 {
	t.Helper()
	return f.exec(t, `INSERT INTO rounds (application_id, starts_at, zone, duration_min, interviewers, created_at, updated_at)
		VALUES (?, ?, 'Europe/Warsaw', 60, ?, '', '')`, app, store.FormatTime(start), interviewers)
}

func (f *dueFixture) draft(t *testing.T, k followups.Kind, app, round int64) followups.DraftView {
	t.Helper()
	d, err := f.svc.Draft(ctx, k, app, round)
	if err != nil {
		t.Fatalf("Draft(%s, %d, %d): %v", k, app, round, err)
	}
	return d
}

func (f *dueFixture) count(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := f.db.Reader().QueryRowContext(ctx, q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// input is what the composer sends back for a draft it shows
// (lib/followups.svelte.ts input()).
func input(v followups.DraftView) followups.DraftInput {
	return followups.DraftInput{Kind: v.Kind, AppID: v.AppID, RoundID: v.RoundID, To: v.To, Subject: v.Subject, Body: v.Body, Due: v.Due, Model: v.Model}
}

// startSwitched starts a custom follow-up (about round, if any), switches
// it to kind k and saves it typed, as a started composer does on the job
// page: it answers no due item (DI-21).
func (f *dueFixture) startSwitched(t *testing.T, app, round int64, k followups.Kind) followups.DraftInput {
	t.Helper()
	sw, err := f.svc.Switch(ctx, input(f.draft(t, followups.KindCustom, app, round)), k)
	if err != nil {
		t.Fatalf("custom to %s: %v", k, err)
	}
	if sw.Kind != k || sw.Due != noDue {
		t.Fatalf("setup: custom switched to %s = %+v", k, sw)
	}
	typed := input(sw)
	typed.Body = "Hi,\n\nMy own " + string(k) + " words.\n\nAda Lovelace"
	if _, err := f.svc.SaveDraft(ctx, typed); err != nil {
		t.Fatal(err)
	}
	return typed
}

func isDue(items []followups.DueItem, k followups.Kind, app, round int64) bool {
	for _, it := range items {
		if it.Kind == k && it.AppID == app && it.RoundID == round {
			return true
		}
	}
	return false
}

func TestR88_NoTemplateSaysDear(t *testing.T) {
	opens := map[followups.Kind]string{
		followups.KindAppliedNudge: "Hi,\n\n",
		followups.KindThankYou:     "Hi {interviewer},\n\n",
		followups.KindCheckIn:      "Hi {interviewer},\n\n",
		followups.KindCustom:       "Hi,\n\n",
	}
	for _, k := range allKinds {
		tpl := followups.DefaultTemplate(k)
		if strings.TrimSpace(tpl.Subject) == "" || strings.TrimSpace(tpl.Body) == "" {
			t.Errorf("%s has no built-in template: %+v", k, tpl)
			continue
		}
		if strings.Contains(strings.ToLower(tpl.Subject+tpl.Body), "dear") {
			t.Errorf("%s says Dear: %q", k, tpl.Body)
		}
		if !strings.HasPrefix(tpl.Body, opens[k]) {
			t.Errorf("%s opens %q, want %q", k, strings.SplitN(tpl.Body, "\n", 2)[0], opens[k])
		}
	}
	// The rest of the nudge and the thank-you is as before.
	if b := followups.DefaultTemplate(followups.KindAppliedNudge).Body; !strings.HasPrefix(b, "Hi,\n\nI applied for the {role} position at {company} {days_since} ago") {
		t.Errorf("nudge body = %q", b)
	}
	if b := followups.DefaultTemplate(followups.KindThankYou).Body; !strings.HasPrefix(b, "Hi {interviewer},\n\nThank you for taking the time to speak with me") {
		t.Errorf("thank-you body = %q", b)
	}
	checkIn := followups.Template{
		Subject: "Checking in on the {role} role",
		Body: "Hi {interviewer},\n\nI wanted to check in on the {role} position at {company}. " +
			"Is there any update on the next steps? I'm still very interested in the role.\n\nBest regards,\n{name}",
	}
	if got := followups.DefaultTemplate(followups.KindCheckIn); got != checkIn {
		t.Errorf("check-in template = %+v", got)
	}
	// D90 (b): custom holds only the greeting and the sign-off.
	if got := followups.DefaultTemplate(followups.KindCustom); got != (followups.Template{Subject: "{role} at {company}", Body: "Hi,\n\nBest regards,\n{name}"}) {
		t.Errorf("custom template = %+v", got)
	}
}

func TestR88_NoInterviewerOpensHi(t *testing.T) {
	f, _ := newKinds(t)
	app := f.applied(t, "Acme", store.StageInterviewing, f.now.AddDate(0, 0, -8))
	nameless := f.round(t, app, f.now.Add(-2*time.Hour), `[]`)
	blank := f.round(t, app, f.now.Add(-3*time.Hour), `[{"name":"  ","email":""}]`)
	grace := f.round(t, app, f.now.Add(-4*time.Hour), `[{"name":"Grace"}]`)
	for _, k := range []followups.Kind{followups.KindThankYou, followups.KindCheckIn} {
		for _, r := range []int64{nameless, blank, 0} {
			d, err := f.svc.Draft(ctx, k, app, r)
			if err != nil {
				t.Errorf("%s, round %d: %v", k, r, err)
				continue
			}
			if !strings.HasPrefix(d.Body, "Hi,\n\n") || len(d.Problems) != 0 {
				t.Errorf("%s with no interviewer name (round %d) must open \"Hi,\" unflagged: %q %v", k, r, d.Body, d.Problems)
			}
		}
		d, err := f.svc.Draft(ctx, k, app, grace)
		if err != nil {
			t.Errorf("%s with Grace: %v", k, err)
			continue
		}
		if !strings.HasPrefix(d.Body, "Hi Grace,\n\n") || len(d.Problems) != 0 {
			t.Errorf("%s with Grace = %q %v", k, d.Body, d.Problems)
		}
	}
	// Only the built-in greeting: a {interviewer} the user writes is still
	// flagged (R27).
	v, err := f.svc.SaveDraft(ctx, followups.DraftInput{Kind: followups.KindThankYou, AppID: app, Subject: "Thanks", Body: "Hi,\n\nThanks, {interviewer}."})
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Problems) != 1 || !strings.Contains(v.Problems[0], "{interviewer}") {
		t.Fatalf("a {interviewer} the user wrote: problems = %v", v.Problems)
	}
	if r := followups.RenderDefault(followups.KindThankYou, followups.Values{Company: "Acme", Role: "Dev", Name: "Ada"}); !r.Ready() || !strings.HasPrefix(r.Body, "Hi,\n\n") {
		t.Fatalf("RenderDefault with no interviewer = %+v", r)
	}
}

func TestR84_AnyKindOnAnyApplication(t *testing.T) {
	f, _ := newKinds(t)
	saved := f.applied(t, "Acme", store.StageLead, f.now.AddDate(0, 0, -3))
	subjects := map[followups.Kind]string{
		followups.KindAppliedNudge: "Following up on my Engineer application",
		followups.KindThankYou:     "Thank you for the Engineer interview",
		followups.KindCheckIn:      "Checking in on the Engineer role",
		followups.KindCustom:       "Engineer at Acme",
	}
	// A new draft answers its own kind's due item, if its kind falls due.
	dues := map[followups.Kind]followups.DueRef{
		followups.KindAppliedNudge: nudgeDue,
		followups.KindThankYou:     noDue,      // no round, so no thank-you falls due
		followups.KindCheckIn:      checkInDue, // the application's, with or without a round (R86)
		followups.KindCustom:       noDue,
	}
	// A Lead never applied, so its nudge's {days_since} is the user's to
	// fill in (TestR84_NudgeOnANeverAppliedJobIsFlagged).
	flagged := map[followups.Kind][]string{followups.KindAppliedNudge: {"Fill in {days_since} before sending."}}
	for _, k := range allKinds {
		d, err := f.svc.Draft(ctx, k, saved, 0)
		if err != nil {
			t.Errorf("%s with no round at Lead: %v", k, err)
			continue
		}
		if d.Kind != k || d.AppID != saved || d.RoundID != 0 || d.Subject != subjects[k] || d.Due != dues[k] || !slices.Equal(d.Problems, flagged[k]) {
			t.Errorf("%s with no round = %+v", k, d)
		}
	}
	if d := f.draft(t, followups.KindCustom, saved, 0); d.Body != "Hi,\n\nBest regards,\nAda Lovelace" {
		t.Errorf("custom body = %q", d.Body)
	}

	// With a round: its first interviewer fills the greeting and the address.
	round := f.round(t, saved, f.now.Add(24*time.Hour), `[{"name":"Grace Hopper","email":"grace@example.com"},{"name":"Alan Turing"}]`)
	if _, err := f.svc.Draft(ctx, followups.KindAppliedNudge, saved, round); apperr.CodeOf(err) != apperr.CodeInvalid {
		t.Errorf("a nudge with a round: err = %v, want invalid", err)
	}
	dues[followups.KindThankYou] = thanksDue(round)
	for _, k := range []followups.Kind{followups.KindThankYou, followups.KindCheckIn, followups.KindCustom} {
		d, err := f.svc.Draft(ctx, k, saved, round)
		if err != nil {
			t.Errorf("%s with a round: %v", k, err)
			continue
		}
		if d.Kind != k || d.RoundID != round || d.To != "grace@example.com" || d.Due != dues[k] || len(d.Problems) != 0 {
			t.Errorf("%s with a round = %+v", k, d)
		}
		if k != followups.KindCustom && !strings.HasPrefix(d.Body, "Hi Grace Hopper,\n\n") {
			t.Errorf("%s with a round opens %q", k, d.Body)
		}
	}
	other := f.applied(t, "Globex", store.StageOffer, f.now)
	for _, k := range []followups.Kind{followups.KindThankYou, followups.KindCheckIn, followups.KindCustom} {
		if _, err := f.svc.Draft(ctx, k, other, round); apperr.CodeOf(err) != apperr.CodeNotFound {
			t.Errorf("%s with another application's round: err = %v, want not found", k, err)
		}
	}

	// Any live application, at any stage; never a deleted one.
	for _, s := range []store.Stage{store.StageReady, store.StageApplied, store.StageInterviewing, store.StageOffer,
		store.StageRejected, store.StageWithdrawn, store.StageGhosted} {
		id := f.applied(t, string(s), s, f.now.AddDate(0, 0, -1))
		for _, k := range allKinds {
			if _, err := f.svc.Draft(ctx, k, id, 0); err != nil {
				t.Errorf("%s at %s: %v", k, s, err)
			}
		}
	}
	f.exec(t, `UPDATE applications SET deleted_at = '2026-11-09T00:00:00.000Z' WHERE id = ?`, saved)
	for _, k := range allKinds {
		if _, err := f.svc.Draft(ctx, k, saved, 0); apperr.CodeOf(err) != apperr.CodeNotFound {
			t.Errorf("%s on a deleted application: err = %v, want not found", k, err)
		}
	}
}

func TestR84_SwitchingKindKeepsTheRecipientAndRound(t *testing.T) {
	f, rec := newKinds(t)
	app := f.applied(t, "Acme", store.StageInterviewing, f.now.AddDate(0, 0, -8))
	round := f.round(t, app, f.now.Add(-3*time.Hour), `[{"name":"Grace Hopper","email":"grace@example.com"}]`)
	ty := f.draft(t, followups.KindThankYou, app, round)
	if ty.To != "grace@example.com" || ty.Due != thanksDue(round) {
		t.Fatalf("setup: thank-you = %+v", ty)
	}
	in := input(ty)
	in.To, in.Body = "hiring@acme.example", "My own words."
	if _, err := f.svc.SaveDraft(ctx, in); err != nil {
		t.Fatal(err)
	}
	before := len(rec.Events())

	sw, err := f.svc.Switch(ctx, in, followups.KindCheckIn)
	if err != nil {
		t.Fatal(err)
	}
	if sw.Kind != followups.KindCheckIn || sw.AppID != app || sw.RoundID != round || sw.To != "hiring@acme.example" ||
		sw.Due != thanksDue(round) || sw.Subject != "Checking in on the Engineer role" ||
		!strings.HasPrefix(sw.Body, "Hi Grace Hopper,\n\nI wanted to check in") || len(sw.Problems) != 0 {
		t.Fatalf("switched to a check-in: %+v", sw)
	}
	evs := rec.Events()
	if len(evs) != before+1 {
		t.Fatalf("the switch emitted %d events, want 1", len(evs)-before)
	}
	if c, ok := evs[len(evs)-1].Payload.(events.Changed); !ok || c.Entity != events.EntityFollowup || len(c.IDs) != 1 || c.IDs[0] != app {
		t.Fatalf("the switch emitted %+v", evs[len(evs)-1])
	}
	// Saved over the draft it replaces.
	var kind, to, subject, body, dueKind string
	var roundID, dueRound int64
	if err := f.db.Reader().QueryRowContext(ctx, `SELECT kind, coalesce(round_id, 0), recipient, subject, body,
			coalesce(due_kind, ''), coalesce(due_round_id, 0) FROM followups WHERE application_id = ?`, app).
		Scan(&kind, &roundID, &to, &subject, &body, &dueKind, &dueRound); err != nil {
		t.Fatal(err)
	}
	if kind != "check_in" || roundID != round || to != "hiring@acme.example" || subject != sw.Subject || body != sw.Body ||
		dueKind != "thank_you" || dueRound != round {
		t.Fatalf("stored: %s %d %q %q %q %s %d", kind, roundID, to, subject, body, dueKind, dueRound)
	}
	if again := f.draft(t, followups.KindThankYou, app, round); again.Kind != followups.KindCheckIn || again.Body != sw.Body || again.To != sw.To {
		t.Fatalf("the thank-you's due item opens %+v, want the switched draft", again)
	}

	// An emptied recipient stays empty: a switch never fills it in again.
	in = input(sw)
	in.To = ""
	sw, err = f.svc.Switch(ctx, in, followups.KindCustom)
	if err != nil {
		t.Fatal(err)
	}
	if sw.Kind != followups.KindCustom || sw.To != "" || sw.RoundID != round || sw.Due != thanksDue(round) || sw.Subject != "Engineer at Acme" {
		t.Fatalf("switched to custom: %+v", sw)
	}

	// A composer still showing the thank-you (another screen) saves what it
	// shows, kind included: the last save wins, never a mix of the two.
	stale := input(ty)
	stale.Body = "Thank-you words from the other screen."
	if _, err := f.svc.SaveDraft(ctx, stale); err != nil {
		t.Fatal(err)
	}
	if got := f.draft(t, followups.KindThankYou, app, round); got.Kind != followups.KindThankYou || got.Body != stale.Body {
		t.Fatalf("after the other screen's save: %+v", got)
	}
	if n := f.count(t, `SELECT count(*) FROM followups WHERE application_id = ?`, app); n != 1 {
		t.Fatalf("%d follow-up rows, want the one draft", n)
	}
}

func TestR84_SwitchToNudgeDropsTheRound(t *testing.T) {
	f, _ := newKinds(t)
	app := f.applied(t, "Acme", store.StageInterviewing, f.now.AddDate(0, 0, -8))
	round := f.round(t, app, f.now.Add(-3*time.Hour), `[{"name":"Grace Hopper","email":"grace@example.com"}]`)
	ty := f.draft(t, followups.KindThankYou, app, round)

	sw, err := f.svc.Switch(ctx, input(ty), followups.KindAppliedNudge)
	if err != nil {
		t.Fatal(err)
	}
	if sw.Kind != followups.KindAppliedNudge || sw.RoundID != 0 || sw.Due != thanksDue(round) || sw.To != "grace@example.com" ||
		sw.Subject != "Following up on my Engineer application" || !strings.HasPrefix(sw.Body, "Hi,\n\nI applied") {
		t.Fatalf("switched to a nudge: %+v", sw)
	}
	if n := f.count(t, `SELECT count(*) FROM followups WHERE application_id = ? AND kind = 'applied_nudge' AND round_id IS NULL
		AND due_kind = 'thank_you' AND due_round_id = ?`, app, round); n != 1 {
		t.Fatal("the stored nudge must have no round and still answer the thank-you")
	}
	if again := f.draft(t, followups.KindThankYou, app, round); again.Kind != followups.KindAppliedNudge || again.Body != sw.Body {
		t.Fatalf("the thank-you's due item opens %+v, want the switched nudge", again)
	}
	// The application's own nudge is another due item, with its own draft.
	if own := f.draft(t, followups.KindAppliedNudge, app, 0); own.Due != nudgeDue || own.To != "" {
		t.Fatalf("the nudge's own draft = %+v", own)
	}

	// Skipped from the due list with no draft loaded (the composer sends
	// the due item's kind and no text): the switched draft is logged as it
	// is, and the thank-you stops being due.
	if err := f.svc.Log(ctx, followups.DraftInput{Kind: followups.KindThankYou, AppID: app, RoundID: round}, followups.StatusSkipped); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, `SELECT count(*) FROM followups WHERE application_id = ? AND status = 'skipped' AND kind = 'applied_nudge'
		AND round_id IS NULL AND body = ? AND due_kind = 'thank_you' AND due_round_id = ?`, app, sw.Body, round); n != 1 {
		t.Fatal("the skip must log the switched nudge as it was")
	}
	if isDue(f.due(t), followups.KindThankYou, app, round) {
		t.Fatal("the thank-you is still due after its switched draft was skipped")
	}
}

func TestR84_SwitchedDraftClearsItsDueItem(t *testing.T) {
	f, _ := newKinds(t)
	app := f.applied(t, "Acme", store.StageInterviewing, f.now.AddDate(0, 0, -8))
	r1 := f.round(t, app, f.now.Add(-72*time.Hour), `[{"name":"Grace Hopper"}]`)
	r2 := f.round(t, app, f.now.Add(-3*time.Hour), `[{"name":"Alan Turing"}]`)
	if items := f.due(t); !isDue(items, followups.KindThankYou, app, r1) || !isDue(items, followups.KindThankYou, app, r2) {
		t.Fatalf("setup: both thank-yous due: %+v", items)
	}
	one := input(f.draft(t, followups.KindThankYou, app, r1))
	one.Body = "Round one, thanks."
	if _, err := f.svc.SaveDraft(ctx, one); err != nil {
		t.Fatal(err)
	}

	sw, err := f.svc.Switch(ctx, input(f.draft(t, followups.KindThankYou, app, r2)), followups.KindCheckIn)
	if err != nil {
		t.Fatal(err)
	}
	edited := input(sw)
	edited.Body = sw.Body + "\nP.S. Thanks again."
	if _, err := f.svc.SaveDraft(ctx, edited); err != nil {
		t.Fatal(err)
	}
	got := f.draft(t, followups.KindThankYou, app, r2)
	if got.Kind != followups.KindCheckIn || got.RoundID != r2 || got.Body != edited.Body || got.Due != thanksDue(r2) {
		t.Fatalf("round 2's thank-you opens %+v, want the switched check-in", got)
	}
	if d := f.draft(t, followups.KindThankYou, app, r1); d.Body != one.Body {
		t.Fatalf("round 1's thank-you opens %q, want its own draft", d.Body)
	}
	// A check-in about round 2 answers the application's check-in (R86):
	// another draft.
	if d := f.draft(t, followups.KindCheckIn, app, r2); d.Body == edited.Body || d.Due != checkInDue {
		t.Fatalf("a new check-in about round 2 = %+v", d)
	}

	if err := f.svc.Log(ctx, input(got), followups.StatusSent); err != nil {
		t.Fatal(err)
	}
	items := f.due(t)
	if isDue(items, followups.KindThankYou, app, r2) {
		t.Fatalf("round 2's thank-you is still due after its switched draft was sent: %+v", items)
	}
	if !isDue(items, followups.KindThankYou, app, r1) {
		t.Fatalf("round 1's thank-you must stay due: %+v", items)
	}
	if n := f.count(t, `SELECT count(*) FROM followups WHERE application_id = ? AND status = 'sent' AND kind = 'check_in'
		AND due_kind = 'thank_you' AND due_round_id = ? AND body = ?`, app, r2, edited.Body); n != 1 {
		t.Fatal("the sent check-in must be the switched draft, answering round 2's thank-you")
	}
	if n := f.count(t, `SELECT count(*) FROM followups WHERE application_id = ?`, app); n != 2 {
		t.Fatalf("%d follow-up rows, want 2 (round 1's draft and the sent check-in)", n)
	}

	// A nudge switched to custom and skipped clears the nudge.
	nudged := f.applied(t, "Globex", store.StageApplied, f.now.AddDate(0, 0, -8))
	if !isDue(f.due(t), followups.KindAppliedNudge, nudged, 0) {
		t.Fatal("setup: the nudge should be due")
	}
	custom, err := f.svc.Switch(ctx, input(f.draft(t, followups.KindAppliedNudge, nudged, 0)), followups.KindCustom)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Log(ctx, input(custom), followups.StatusSkipped); err != nil {
		t.Fatal(err)
	}
	if isDue(f.due(t), followups.KindAppliedNudge, nudged, 0) {
		t.Fatal("the nudge is still due after its draft, switched to custom, was skipped")
	}
}

func TestR84_RoundlessThankYouClearsNothing(t *testing.T) {
	f, _ := newKinds(t)
	app := f.applied(t, "Acme", store.StageInterviewing, f.now.AddDate(0, 0, -8))
	round := f.round(t, app, f.now.Add(-3*time.Hour), `[{"name":"Grace Hopper"}]`)

	if err := f.svc.Log(ctx, followups.DraftInput{Kind: followups.KindThankYou, AppID: app, Subject: "Thanks", Body: "Thank you for your time."},
		followups.StatusSent); err != nil {
		t.Fatal(err)
	}
	if !isDue(f.due(t), followups.KindThankYou, app, round) {
		t.Fatal("a thank-you with no round cleared the round's thank-you")
	}
	// The same through a draft the composer opened.
	if err := f.svc.Log(ctx, input(f.draft(t, followups.KindThankYou, app, 0)), followups.StatusSkipped); err != nil {
		t.Fatal(err)
	}
	if !isDue(f.due(t), followups.KindThankYou, app, round) {
		t.Fatal("a skipped thank-you with no round cleared the round's thank-you")
	}
	if n := f.count(t, `SELECT count(*) FROM followups WHERE application_id = ? AND due_kind IS NULL AND round_id IS NULL`, app); n != 2 {
		t.Fatalf("%d logged roundless thank-yous answering nothing, want 2", n)
	}
}

func TestR84_SwitchOntoAnotherDraftIsRefused(t *testing.T) {
	f, _ := newKinds(t)
	app := f.applied(t, "Acme", store.StageLead, f.now.AddDate(0, 0, -3))
	round := f.round(t, app, f.now.Add(48*time.Hour), `[]`)
	save := func(k followups.Kind, r int64, body string) followups.DraftInput {
		t.Helper()
		in := input(f.draft(t, k, app, r))
		in.Body = body
		if _, err := f.svc.SaveDraft(ctx, in); err != nil {
			t.Fatal(err)
		}
		return in
	}
	// Only drafts that answer no due item can meet: custom, and a thank-you
	// with no round (a check-in answers the application's check-in, R86).
	custom := save(followups.KindCustom, 0, "My custom words.")
	aboutRound := save(followups.KindCustom, round, "My custom words about the round.")
	// A draft not saved yet can't land on a stored one.
	if _, err := f.svc.Switch(ctx, input(f.draft(t, followups.KindThankYou, app, 0)), followups.KindCustom); apperr.CodeOf(err) != apperr.CodeConflict {
		t.Fatalf("an unsaved draft onto a saved one: err = %v, want a conflict", err)
	}
	thanks := save(followups.KindThankYou, 0, "My thanks with no round.")

	_, err := f.svc.Switch(ctx, custom, followups.KindThankYou)
	if apperr.CodeOf(err) != apperr.CodeConflict || !strings.Contains(apperr.UserMessage(err), "already has a draft of that kind") {
		t.Fatalf("a switch onto another draft: err = %v, want a conflict", err)
	}
	// Nothing lost: every draft is as it was, each under its own key.
	for _, want := range []followups.DraftInput{custom, thanks, aboutRound} {
		if d := f.draft(t, want.Kind, app, want.RoundID); d.Body != want.Body || d.Kind != want.Kind {
			t.Errorf("%s (round %d) = %q, want %q", want.Kind, want.RoundID, d.Body, want.Body)
		}
	}
	if n := f.count(t, `SELECT count(*) FROM followups WHERE application_id = ? AND status = 'draft'`, app); n != 3 {
		t.Fatalf("%d drafts, want 3", n)
	}
	// Switching to the same kind starts over from the template.
	again, err := f.svc.Switch(ctx, custom, followups.KindCustom)
	if err != nil {
		t.Fatal(err)
	}
	if again.Body != "Hi,\n\nBest regards,\nAda Lovelace" {
		t.Fatalf("custom to custom = %q", again.Body)
	}
}

func TestR84_DueOfAnotherApplicationRefused(t *testing.T) {
	f, _ := newKinds(t)
	a := f.applied(t, "Acme", store.StageInterviewing, f.now.AddDate(0, 0, -8))
	ra := f.round(t, a, f.now.Add(-3*time.Hour), `[]`)
	b := f.applied(t, "Globex", store.StageInterviewing, f.now.AddDate(0, 0, -8))
	rb := f.round(t, b, f.now.Add(-3*time.Hour), `[]`)

	bad := []followups.DueRef{
		thanksDue(ra), // another application's round
		thanksDue(0),  // a thank-you is a round's
		{Kind: followups.KindAppliedNudge, RoundID: rb},
		{Kind: followups.KindCheckIn, RoundID: rb}, // an application's check-in has no round (R86)
		{Kind: followups.KindCustom},
		{Kind: "postcard"},
		{Kind: followups.DueNone, RoundID: rb},
	}
	for _, due := range bad {
		in := followups.DraftInput{Kind: followups.KindCheckIn, AppID: b, Subject: "Hi", Body: "Any news?", Due: due}
		if _, err := f.svc.SaveDraft(ctx, in); apperr.CodeOf(err) != apperr.CodeInvalid {
			t.Errorf("SaveDraft answering %+v: err = %v, want invalid", due, err)
		}
		if err := f.svc.Log(ctx, in, followups.StatusSent); apperr.CodeOf(err) != apperr.CodeInvalid {
			t.Errorf("Log answering %+v: err = %v, want invalid", due, err)
		}
		if _, err := f.svc.Switch(ctx, in, followups.KindCustom); apperr.CodeOf(err) != apperr.CodeInvalid {
			t.Errorf("Switch answering %+v: err = %v, want invalid", due, err)
		}
	}
	// A draft about another application's round can't switch to a kind
	// with no round and take that round's thank-you with it.
	foreign := followups.DraftInput{Kind: followups.KindThankYou, AppID: b, RoundID: ra, Subject: "Hi", Body: "Any news?"}
	if _, err := f.svc.Switch(ctx, foreign, followups.KindAppliedNudge); apperr.CodeOf(err) != apperr.CodeNotFound {
		t.Errorf("a switch from another application's round: err = %v, want not found", err)
	}
	if n := f.count(t, `SELECT count(*) FROM followups`); n != 0 {
		t.Fatalf("%d follow-ups stored from refused input", n)
	}
	if !isDue(f.due(t), followups.KindThankYou, a, ra) {
		t.Fatal("another application's thank-you was cleared")
	}
	// Its own round is fine.
	in := followups.DraftInput{Kind: followups.KindCheckIn, AppID: b, Subject: "Hi", Body: "Any news?", Due: thanksDue(rb)}
	if err := f.svc.Log(ctx, in, followups.StatusSent); err != nil {
		t.Fatal(err)
	}
	if isDue(f.due(t), followups.KindThankYou, b, rb) {
		t.Fatal("a check-in answering the round's thank-you didn't clear it")
	}
}

// TestR84_NoDueItemSurvivesASwitch: a draft that answers no due item says
// so (DueNone), so the composer's next save finds it again even when its
// new kind is one that falls due. Within its own composer's session it
// never takes over that due item: sent from there, it clears nothing. The
// due item's composer reopens it naming the item (G2-1), and sent from
// there it clears the nudge.
func TestR84_NoDueItemSurvivesASwitch(t *testing.T) {
	f, _ := newKinds(t)
	// switched is a custom draft switched to a nudge and edited in its own
	// composer, which keeps showing the view Switch returned.
	switched := func(app int64) followups.DraftInput {
		t.Helper()
		c := f.draft(t, followups.KindCustom, app, 0)
		if c.Due != noDue {
			t.Fatalf("setup: custom answers %+v", c.Due)
		}
		sw, err := f.svc.Switch(ctx, input(c), followups.KindAppliedNudge)
		if err != nil {
			t.Fatal(err)
		}
		if sw.Kind != followups.KindAppliedNudge || sw.Due != noDue {
			t.Fatalf("custom switched to a nudge: %+v", sw)
		}
		edited := input(sw)
		edited.Body = "Hi,\n\nMy own nudge."
		if _, err := f.svc.SaveDraft(ctx, edited); err != nil {
			t.Fatal(err)
		}
		if n := f.count(t, `SELECT count(*) FROM followups WHERE application_id = ?`, app); n != 1 {
			t.Fatalf("%d drafts after saving the switched one, want 1", n)
		}
		if n := f.count(t, `SELECT count(*) FROM followups WHERE application_id = ? AND due_kind IS NULL`, app); n != 1 {
			t.Fatal("the switched draft, saved from its own composer, must answer nothing")
		}
		return edited
	}

	app := f.applied(t, "Acme", store.StageApplied, f.now.AddDate(0, 0, -8))
	edited := switched(app)
	// With no draft of its own, the nudge opens the switched draft, naming the
	// nudge (G-CR1, G2-1); opening it changes nothing stored.
	if own := f.draft(t, followups.KindAppliedNudge, app, 0); own.Due != nudgeDue || own.Body != edited.Body {
		t.Fatalf("the nudge opens %+v, want the switched draft, answering the nudge", own)
	}
	// Sent from its own composer, it still answers nothing.
	if err := f.svc.Log(ctx, edited, followups.StatusSent); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, `SELECT count(*) FROM followups WHERE application_id = ? AND status = 'sent' AND body = ? AND due_kind IS NULL`, app, edited.Body); n != 1 {
		t.Fatal("the sent nudge must be the switched draft, answering nothing")
	}
	if !isDue(f.due(t), followups.KindAppliedNudge, app, 0) {
		t.Fatal("a draft that answers no due item cleared the nudge")
	}
	// Sent, it's history: the due nudge opens its own fresh draft.
	if own := f.draft(t, followups.KindAppliedNudge, app, 0); own.Due != nudgeDue || own.Body == edited.Body {
		t.Fatalf("the due nudge opens %+v, want its own fresh draft", own)
	}

	// Sent from the due nudge's composer, the reopened draft clears the nudge.
	other := f.applied(t, "Globex", store.StageApplied, f.now.AddDate(0, 0, -8))
	edited = switched(other)
	own := f.draft(t, followups.KindAppliedNudge, other, 0)
	if own.Due != nudgeDue || own.Body != edited.Body {
		t.Fatalf("the nudge opens %+v, want the switched draft, answering the nudge", own)
	}
	if err := f.svc.Log(ctx, input(own), followups.StatusSent); err != nil {
		t.Fatal(err)
	}
	if isDue(f.due(t), followups.KindAppliedNudge, other, 0) {
		t.Fatal("the nudge is still due after its reopened draft was sent")
	}
	if n := f.count(t, `SELECT count(*) FROM followups WHERE application_id = ? AND status = 'sent' AND body = ?
		AND due_kind = 'applied_nudge'`, other, edited.Body); n != 1 || f.count(t, `SELECT count(*) FROM followups WHERE application_id = ?`, other) != 1 {
		t.Fatal("the sent nudge must be the switched draft, alone, now answering the nudge")
	}
}

// TestR84_StartedDraftSwitchedToADueKindReopens (G-CR1, G2-1): a started
// draft answers no due item (DueNone). Switched to a kind that has one (a
// check-in, an applied nudge, a thank-you with a round) and edited, it is
// stored with no due item; opened again by its new kind and round, as the
// composer does after the screen is left, it comes back with the typed
// text, not a fresh template, naming the due item it was opened for.
func TestR84_StartedDraftSwitchedToADueKindReopens(t *testing.T) {
	f, _ := newKinds(t)
	app := f.applied(t, "Acme", store.StageInterviewing, f.now.AddDate(0, 0, -8))
	round := f.round(t, app, f.now.Add(48*time.Hour), `[{"name":"Grace Hopper","email":"grace@example.com"}]`)
	for _, c := range []struct {
		to    followups.Kind
		round int64
		due   followups.DueRef
	}{
		{followups.KindCheckIn, 0, checkInDue},
		{followups.KindAppliedNudge, 0, nudgeDue},
		{followups.KindThankYou, round, thanksDue(round)},
	} {
		started := f.draft(t, followups.KindCustom, app, c.round)
		if started.Due != noDue {
			t.Fatalf("setup: custom answers %+v", started.Due)
		}
		sw, err := f.svc.Switch(ctx, input(started), c.to)
		if err != nil {
			t.Fatalf("custom to %s: %v", c.to, err)
		}
		if sw.Kind != c.to || sw.RoundID != c.round || sw.Due != noDue {
			t.Fatalf("custom switched to %s = %+v", c.to, sw)
		}
		typed := input(sw)
		typed.Body = "Hi,\n\nMy own " + string(c.to) + " words.\n\nAda Lovelace"
		if _, err := f.svc.SaveDraft(ctx, typed); err != nil {
			t.Fatal(err)
		}
		again := f.draft(t, c.to, app, c.round)
		if again.Kind != c.to || again.RoundID != c.round || again.Body != typed.Body || again.Due != c.due || !again.Edited {
			t.Errorf("%s (round %d) reopened = %+v, want the typed draft, answering %+v", c.to, c.round, again, c.due)
		}
		// Sent as reopened: the same row, nothing left over.
		if err := f.svc.Log(ctx, input(again), followups.StatusSent); err != nil {
			t.Fatal(err)
		}
		if n := f.count(t, `SELECT count(*) FROM followups WHERE application_id = ? AND status = 'draft'`, app); n != 0 {
			t.Fatalf("%s: %d drafts left after sending the reopened one", c.to, n)
		}
	}
}

// TestR84_AReopenedSwitchedDraftAnswersTheDueItem (G2-1; R84: "given a
// draft opened from a due item, when it's logged as sent or skipped, then
// that due item is resolved"): a started custom switched to an applied
// nudge, or to a thank-you about a round, typed and saved, answers no due
// item. Once that item falls due, its composer reopens the typed draft
// naming the item; sent from there, it resolves the item, on the same row,
// which now answers it.
func TestR84_AReopenedSwitchedDraftAnswersTheDueItem(t *testing.T) {
	for _, k := range []followups.Kind{followups.KindAppliedNudge, followups.KindThankYou} {
		t.Run(string(k), func(t *testing.T) {
			f, _ := newKinds(t) // 10 November, 09:00
			var app, round int64
			if k == followups.KindAppliedNudge {
				app = f.applied(t, "Acme", store.StageApplied, f.now.AddDate(0, 0, -3)) // due in 4 days
			} else {
				app = f.applied(t, "Acme", store.StageInterviewing, f.now.AddDate(0, 0, -8))
				round = f.round(t, app, f.now.Add(2*time.Hour), `[{"name":"Grace Hopper"}]`) // due once it ends
			}
			typed := f.startSwitched(t, app, round, k)
			if isDue(f.due(t), k, app, round) {
				t.Fatalf("setup: the %s is due already", k)
			}
			f.now = f.now.AddDate(0, 0, 5)
			if !isDue(f.due(t), k, app, round) {
				t.Fatalf("setup: the %s should have fallen due", k)
			}
			item := followups.DueRef{Kind: k, RoundID: round}

			got := f.draft(t, k, app, round)
			if got.Kind != k || got.RoundID != round || got.Body != typed.Body || got.Due != item {
				t.Fatalf("the due %s opens %+v, want the typed draft, answering %+v", k, got, item)
			}
			if err := f.svc.Log(ctx, input(got), followups.StatusSent); err != nil {
				t.Fatal(err)
			}
			if isDue(f.due(t), k, app, round) {
				t.Fatalf("the %s is still due after its reopened draft was sent", k)
			}
			if n := f.count(t, `SELECT count(*) FROM followups WHERE application_id = ?`, app); n != 1 {
				t.Fatalf("%d follow-up rows, want the one sent", n)
			}
			if n := f.count(t, `SELECT count(*) FROM followups WHERE application_id = ? AND status = 'sent' AND kind = ?
				AND coalesce(round_id, 0) = ? AND body = ? AND due_kind = ? AND coalesce(due_round_id, 0) = ?`,
				app, string(k), round, typed.Body, string(k), round); n != 1 {
				t.Fatalf("the sent row must be the typed draft, now answering the %s", k)
			}
		})
	}
}

// TestR84_SavingOrSwitchingAReopenedDraftAdoptsIt (G2-1): saved or switched
// from the due item's composer, a reopened started draft is the same row,
// which from then on answers the item; no second row is made, and the due
// item opens it again, by that item.
func TestR84_SavingOrSwitchingAReopenedDraftAdoptsIt(t *testing.T) {
	for _, op := range []string{"save", "switch"} {
		t.Run(op, func(t *testing.T) {
			f, _ := newKinds(t)
			app := f.applied(t, "Acme", store.StageApplied, f.now.AddDate(0, 0, -8)) // the nudge is due
			typed := f.startSwitched(t, app, 0, followups.KindAppliedNudge)
			reopened := f.draft(t, followups.KindAppliedNudge, app, 0)
			if reopened.Body != typed.Body || reopened.Due != nudgeDue {
				t.Fatalf("setup: the due nudge opens %+v", reopened)
			}
			in := input(reopened)
			switch op {
			case "save":
				in.Body += "\nP.S. Thanks again."
				if _, err := f.svc.SaveDraft(ctx, in); err != nil {
					t.Fatal(err)
				}
			case "switch":
				sw, err := f.svc.Switch(ctx, in, followups.KindCustom)
				if err != nil {
					t.Fatal(err)
				}
				if sw.Kind != followups.KindCustom || sw.Due != nudgeDue {
					t.Fatalf("the reopened nudge switched to custom = %+v", sw)
				}
				in = input(sw)
			}
			if n := f.count(t, `SELECT count(*) FROM followups WHERE application_id = ?`, app); n != 1 {
				t.Fatalf("%d follow-up rows after the %s, want the one draft", n, op)
			}
			if n := f.count(t, `SELECT count(*) FROM followups WHERE application_id = ? AND status = 'draft' AND kind = ?
				AND body = ? AND due_kind = 'applied_nudge' AND due_round_id IS NULL`, app, string(in.Kind), in.Body); n != 1 {
				t.Fatalf("after the %s the draft must be the started row, now answering the nudge", op)
			}
			if again := f.draft(t, followups.KindAppliedNudge, app, 0); again.Kind != in.Kind || again.Body != in.Body || again.Due != nudgeDue {
				t.Fatalf("the due nudge opens %+v after the %s, want the adopted draft", again, op)
			}
		})
	}
}

// TestR84_StoredEditedDraftSaysSo: Draft says when a stored draft's text is
// no longer what its kind's template renders, so the composer asks
// "Replace your draft?" before a switch replaces it, even in a new session.
// A fresh draft, and one a switch just rendered, are never edited.
func TestR84_StoredEditedDraftSaysSo(t *testing.T) {
	f, _ := newKinds(t)
	app := f.applied(t, "Acme", store.StageInterviewing, f.now.AddDate(0, 0, -8))
	round := f.round(t, app, f.now.Add(-3*time.Hour), `[{"name":"Grace Hopper","email":"grace@example.com"}]`)

	fresh := f.draft(t, followups.KindThankYou, app, round)
	if fresh.Edited {
		t.Fatalf("a fresh draft says it was edited: %+v", fresh)
	}
	// Stored as rendered, with only the recipient changed: not edited.
	in := input(fresh)
	in.To = "hiring@acme.example"
	if _, err := f.svc.SaveDraft(ctx, in); err != nil {
		t.Fatal(err)
	}
	if got := f.draft(t, followups.KindThankYou, app, round); got.Edited || got.To != in.To {
		t.Fatalf("a draft stored as rendered: %+v, want not edited", got)
	}

	// The body or the subject changed: edited.
	body := in
	body.Body = "My own words."
	if _, err := f.svc.SaveDraft(ctx, body); err != nil {
		t.Fatal(err)
	}
	if got := f.draft(t, followups.KindThankYou, app, round); !got.Edited || got.Body != body.Body {
		t.Fatalf("a stored draft with its own body: %+v, want edited", got)
	}
	subject := in
	subject.Subject = "My own subject"
	if _, err := f.svc.SaveDraft(ctx, subject); err != nil {
		t.Fatal(err)
	}
	if got := f.draft(t, followups.KindThankYou, app, round); !got.Edited || got.Subject != subject.Subject {
		t.Fatalf("a stored draft with its own subject: %+v, want edited", got)
	}

	// A switch renders the new kind's template: not edited, and the due
	// item opens the switched draft as stored, still not edited.
	sw, err := f.svc.Switch(ctx, subject, followups.KindCheckIn)
	if err != nil {
		t.Fatal(err)
	}
	if sw.Edited {
		t.Fatalf("a switched draft says it was edited: %+v", sw)
	}
	if got := f.draft(t, followups.KindThankYou, app, round); got.Kind != followups.KindCheckIn || got.Edited || got.Body != sw.Body {
		t.Fatalf("the thank-you's due item opens %+v, want the switched check-in, not edited", got)
	}
}

// TestR84_NudgeDaysCountFromApplying (G-I3): an applied nudge's
// {days_since} is the local calendar days since the latest move into
// Applied, not since the latest stage change: "I applied … 30 days ago"
// stays true once the job has moved on to Interviewing.
func TestR84_NudgeDaysCountFromApplying(t *testing.T) {
	f, _ := newKinds(t) // 10 November, 09:00
	moved := f.applied(t, "Acme", store.StageApplied, f.now.AddDate(0, 0, -30))
	f.move(t, moved, store.StageApplied, store.StageInterviewing, f.now.AddDate(0, 0, -1))
	// Applied twice: the latest move into Applied counts.
	again := f.applied(t, "Globex", store.StageApplied, f.now.AddDate(0, 0, -30))
	f.move(t, again, store.StageApplied, store.StageReady, f.now.AddDate(0, 0, -20))
	f.move(t, again, store.StageReady, store.StageApplied, f.now.AddDate(0, 0, -10))
	f.move(t, again, store.StageApplied, store.StageOffer, f.now.AddDate(0, 0, -2))
	for app, want := range map[int64]string{
		moved: "I applied for the Engineer position at Acme 30 days ago",
		again: "I applied for the Engineer position at Globex 10 days ago",
	} {
		d := f.draft(t, followups.KindAppliedNudge, app, 0)
		if !strings.Contains(d.Body, want) || len(d.Problems) != 0 {
			t.Errorf("nudge = %q %v, want %q", d.Body, d.Problems, want)
		}
	}
}

// TestR84_NudgeOnANeverAppliedJobIsFlagged (G-I3, R27): a job that never
// moved into Applied (a Lead, or one a round took straight to
// Interviewing) has no applying date, so the nudge's {days_since} stays
// visible and the draft is flagged for the user to fill in, as for an
// empty placeholder.
func TestR84_NudgeOnANeverAppliedJobIsFlagged(t *testing.T) {
	f, _ := newKinds(t)
	lead := f.applied(t, "Acme", store.StageLead, f.now.AddDate(0, 0, -5))
	skipped := f.applied(t, "Globex", store.StageLead, f.now.AddDate(0, 0, -9))
	f.move(t, skipped, store.StageLead, store.StageInterviewing, f.now.AddDate(0, 0, -4))
	for _, app := range []int64{lead, skipped} {
		d := f.draft(t, followups.KindAppliedNudge, app, 0)
		if !strings.Contains(d.Body, " {days_since} ago") || !slices.Equal(d.Problems, []string{"Fill in {days_since} before sending."}) {
			t.Errorf("a never-applied job's nudge = %q %v, want {days_since} flagged", d.Body, d.Problems)
		}
		if _, err := f.svc.Compose(ctx, input(d), followups.Gmail, ""); apperr.CodeOf(err) != apperr.CodeInvalid {
			t.Errorf("a flagged nudge was composed: err = %v", err)
		}
	}
}
