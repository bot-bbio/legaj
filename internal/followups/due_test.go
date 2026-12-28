package followups_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/followups"
	"github.com/bot-bbio/legaj/internal/store"
	"github.com/bot-bbio/legaj/internal/testenv"
)

var ctx = context.Background()

func zone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatalf("zone %s: %v", name, err)
	}
	return loc
}

type dueFixture struct {
	db   *store.DB
	svc  *followups.Service
	now  time.Time
	days int
}

func newDue(t *testing.T, loc *time.Location) *dueFixture {
	t.Helper()
	db, st, err := store.Open(ctx, store.Options{Dir: testenv.Isolate(t)})
	if err != nil || st.Kind != store.StartupReady {
		t.Fatalf("open: %v %+v", err, st)
	}
	t.Cleanup(func() { _ = db.Close() })
	f := &dueFixture{db: db, days: 7}
	f.svc = followups.NewService(followups.Config{
		DB:   db,
		Now:  func() time.Time { return f.now },
		Loc:  func() *time.Location { return loc },
		Days: func(context.Context) int { return f.days },
	})
	return f
}

func (f *dueFixture) exec(t *testing.T, q string, args ...any) int64 {
	t.Helper()
	var id int64
	if err := f.db.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, q, args...)
		if err != nil {
			return err
		}
		id, err = res.LastInsertId()
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return id
}

// applied creates an application that entered stage s at the given time.
func (f *dueFixture) applied(t *testing.T, company string, s store.Stage, at time.Time) int64 {
	t.Helper()
	ts := store.FormatTime(at)
	id := f.exec(t, `INSERT INTO applications (company, role, source, stage, applied_at, created_at, updated_at)
		VALUES (?, 'Engineer', 'clip', ?, ?, ?, ?)`, company, string(s), ts, ts, ts)
	f.exec(t, `INSERT INTO stage_events (application_id, from_stage, to_stage, cause, reason, at)
		VALUES (?, 'ready', ?, 'user', '', ?)`, id, string(s), ts)
	return id
}

func (f *dueFixture) due(t *testing.T) []followups.DueItem {
	t.Helper()
	items, err := f.svc.Due(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return items
}

func TestR28_DueAfter7LocalDaysNoActivity(t *testing.T) {
	warsaw := zone(t, "Europe/Warsaw")
	f := newDue(t, warsaw)
	// Applied late on 2 November, local time.
	id := f.applied(t, "Acme", store.StageApplied, time.Date(2026, 11, 2, 23, 30, 0, 0, warsaw))

	f.now = time.Date(2026, 11, 8, 23, 59, 0, 0, warsaw) // 6 local days later
	if got := f.due(t); len(got) != 0 {
		t.Fatalf("due after 6 days: %+v", got)
	}
	f.now = time.Date(2026, 11, 9, 0, 10, 0, 0, warsaw) // the 7th local day, though < 7×24 h
	got := f.due(t)
	if len(got) != 1 || got[0].AppID != id || got[0].Kind != followups.KindAppliedNudge || got[0].DaysSince != 7 {
		t.Fatalf("due on day 7: %+v", got)
	}

	// A logged follow-up (sent or skipped) answering the nudge clears it; a
	// draft doesn't.
	f.exec(t, `INSERT INTO followups (application_id, kind, status, created_at, due_kind) VALUES (?, 'applied_nudge', 'draft', '', 'applied_nudge')`, id)
	if len(f.due(t)) != 1 {
		t.Fatal("a draft isn't a logged follow-up")
	}
	f.exec(t, `INSERT INTO followups (application_id, kind, status, created_at, resolved_at, due_kind) VALUES (?, 'applied_nudge', 'sent', '', '', 'applied_nudge')`, id)
	if got := f.due(t); len(got) != 0 {
		t.Fatalf("still due after a sent follow-up: %+v", got)
	}
}

func TestR28_LaterStageClearsDue(t *testing.T) {
	loc := zone(t, "Europe/Warsaw")
	f := newDue(t, loc)
	applied := time.Date(2026, 11, 2, 9, 0, 0, 0, loc)
	for _, s := range []store.Stage{store.StageInterviewing, store.StageOffer, store.StageRejected, store.StageWithdrawn, store.StageGhosted, store.StageLead, store.StageReady} {
		f.applied(t, string(s), s, applied)
	}
	f.now = applied.AddDate(0, 0, 30)
	// Nudges only: the Interviewing row has a check-in due by now (R86).
	if got := ofKind(f.due(t), followups.KindAppliedNudge); len(got) != 0 {
		t.Fatalf("rows past (or before) Applied got a nudge: %+v", got)
	}

	// Reopened back to Applied: the clock restarts at the reopen.
	id := f.applied(t, "Reopened", store.StageApplied, applied)
	f.exec(t, `INSERT INTO stage_events (application_id, from_stage, to_stage, cause, reason, at)
		VALUES (?, 'interviewing', 'applied', 'user', 'reopen', ?)`, id, store.FormatTime(applied.AddDate(0, 0, 25)))
	if got := ofKind(f.due(t), followups.KindAppliedNudge); len(got) != 0 {
		t.Fatalf("due 5 days after the latest stage change: %+v", got)
	}
}

func TestR28_DelayConfigurable(t *testing.T) {
	loc := zone(t, "Europe/Warsaw")
	f := newDue(t, loc)
	f.applied(t, "Acme", store.StageApplied, time.Date(2026, 11, 2, 9, 0, 0, 0, loc))
	f.days = 3
	f.now = time.Date(2026, 11, 4, 22, 0, 0, 0, loc)
	if len(f.due(t)) != 0 {
		t.Fatal("due after 2 days with a 3-day delay")
	}
	f.now = time.Date(2026, 11, 5, 8, 0, 0, 0, loc)
	if got := f.due(t); len(got) != 1 || got[0].DaysSince != 3 {
		t.Fatalf("3-day delay: %+v", got)
	}
}

func TestR28_DSTWeekCountsCalendarDays(t *testing.T) {
	warsaw := zone(t, "Europe/Warsaw")
	// Clocks go back on Sunday 25 October 2026: that week has a 25-hour day.
	from := time.Date(2026, 10, 20, 10, 0, 0, 0, warsaw)
	if got := followups.CalendarDays(from, time.Date(2026, 10, 27, 9, 30, 0, 0, warsaw), warsaw); got != 7 {
		t.Fatalf("CalendarDays across the DST change = %d, want 7", got)
	}
	f := newDue(t, warsaw)
	f.applied(t, "Acme", store.StageApplied, from)
	// Just after local midnight on the 27th: 7 calendar days, but only
	// 6 days 15.5 h elapsed (and the UTC date is still the 26th), so a
	// 24-hour-multiple or UTC-date rule would say "not yet".
	f.now = time.Date(2026, 10, 27, 0, 30, 0, 0, warsaw)
	if got := f.due(t); len(got) != 1 {
		t.Fatalf("not due on the 7th local day of a DST week: %+v", got)
	}

	// Days are the user's local dates, not UTC dates: 23:30 in Warsaw is
	// already the next day there.
	a := time.Date(2026, 11, 1, 12, 0, 0, 0, warsaw)
	b := time.Date(2026, 11, 1, 23, 30, 0, 0, warsaw) // 22:30 UTC, same UTC date
	if followups.CalendarDays(a, b, warsaw) != 0 || followups.CalendarDays(a, b.Add(time.Hour), warsaw) != 1 {
		t.Fatal("calendar days must follow the local date")
	}
}

func TestR28_ThankYouDueAtRoundEndAcrossZones(t *testing.T) {
	warsaw, ny := zone(t, "Europe/Warsaw"), zone(t, "America/New_York")
	f := newDue(t, warsaw)
	id := f.applied(t, "Acme", store.StageInterviewing, time.Date(2026, 10, 20, 9, 0, 0, 0, warsaw))
	start := time.Date(2026, 11, 3, 10, 0, 0, 0, ny) // entered in New York; stored as UTC
	round := f.exec(t, `INSERT INTO rounds (application_id, starts_at, zone, duration_min, interviewers, created_at, updated_at)
		VALUES (?, ?, 'America/New_York', 45, '[{"name":"Grace Hopper","title":"Admiral","email":"grace@example.com"},{"name":"Alan Turing"}]', '', '')`, id, store.FormatTime(start))

	f.now = start.Add(44 * time.Minute)
	if got := f.due(t); len(got) != 0 {
		t.Fatalf("thank-you due before the round ended: %+v", got)
	}
	f.now = start.Add(45 * time.Minute)
	got := f.due(t)
	if len(got) != 1 || got[0].Kind != followups.KindThankYou || got[0].RoundID != round || got[0].Interviewer != "Grace Hopper" {
		t.Fatalf("thank-you at the round's end: %+v", got)
	}
	if !got[0].DueSince.Equal(start.Add(45 * time.Minute)) {
		t.Fatalf("due since %v, want the round's end", got[0].DueSince)
	}

	f.exec(t, `UPDATE applications SET stage = 'rejected' WHERE id = ?`, id)
	if got := f.due(t); len(got) != 0 {
		t.Fatalf("thank-you due for a rejected application: %+v", got)
	}
	f.exec(t, `UPDATE applications SET stage = 'interviewing' WHERE id = ?`, id)
	f.exec(t, `INSERT INTO followups (application_id, round_id, kind, status, created_at, resolved_at, due_kind, due_round_id)
		VALUES (?, ?, 'thank_you', 'skipped', '', '', 'thank_you', ?)`, id, round, round)
	if got := f.due(t); len(got) != 0 {
		t.Fatalf("still due after it was skipped: %+v", got)
	}
}

// TestR73_GhostedHasNothingDue (P-F11): an Interviewing row with a
// thank-you due, moved to Ghosted, has nothing due; moved back, it's due
// again, since nothing was logged.
func TestR73_GhostedHasNothingDue(t *testing.T) {
	loc := zone(t, "Europe/Warsaw")
	f := newDue(t, loc)
	id := f.applied(t, "Acme", store.StageInterviewing, time.Date(2026, 10, 20, 9, 0, 0, 0, loc))
	start := time.Date(2026, 11, 3, 10, 0, 0, 0, loc)
	f.exec(t, `INSERT INTO rounds (application_id, starts_at, zone, duration_min, interviewers, created_at, updated_at)
		VALUES (?, ?, 'Europe/Warsaw', 45, '[{"name":"Grace Hopper"}]', '', '')`, id, store.FormatTime(start))
	f.now = start.Add(2 * time.Hour)
	if got := f.due(t); len(got) != 1 {
		t.Fatalf("before Ghosted: %+v, want the thank-you", got)
	}
	f.exec(t, `UPDATE applications SET stage = 'ghosted' WHERE id = ?`, id)
	if got := f.due(t); len(got) != 0 {
		t.Fatalf("thank-you due for a ghosted application: %+v", got)
	}
	f.exec(t, `UPDATE applications SET stage = 'interviewing' WHERE id = ?`, id)
	if got := f.due(t); len(got) != 1 {
		t.Fatalf("back to Interviewing: %+v, want the thank-you again", got)
	}
}

func TestR28_DeletedApplicationsAreNeverDue(t *testing.T) {
	loc := zone(t, "Europe/Warsaw")
	f := newDue(t, loc)
	id := f.applied(t, "Acme", store.StageApplied, time.Date(2026, 10, 1, 9, 0, 0, 0, loc))
	f.exec(t, `UPDATE applications SET deleted_at = '2026-10-02T00:00:00.000Z' WHERE id = ?`, id)
	f.now = time.Date(2026, 11, 1, 9, 0, 0, 0, loc)
	if got := f.due(t); len(got) != 0 {
		t.Fatalf("deleted row is due: %+v", got)
	}
}

// ofKind keeps the due items of kind k, in order.
func ofKind(items []followups.DueItem, k followups.Kind) []followups.DueItem {
	out := []followups.DueItem{}
	for _, it := range items {
		if it.Kind == k {
			out = append(out, it)
		}
	}
	return out
}

// checkInFor finds app's due check-in.
func checkInFor(items []followups.DueItem, app int64) (followups.DueItem, bool) {
	for _, it := range items {
		if it.Kind == followups.KindCheckIn && it.AppID == app {
			return it, true
		}
	}
	return followups.DueItem{}, false
}

// sameItem compares two due items, their times as instants.
func sameItem(a, b followups.DueItem) bool {
	ok := a.DueSince.Equal(b.DueSince)
	a.DueSince, b.DueSince = time.Time{}, time.Time{}
	return ok && a == b
}

// move records a stage change at the given time, as the pipeline does.
func (f *dueFixture) move(t *testing.T, app int64, from, to store.Stage, at time.Time) {
	t.Helper()
	f.exec(t, `UPDATE applications SET stage = ? WHERE id = ?`, string(to), app)
	f.exec(t, `INSERT INTO stage_events (application_id, from_stage, to_stage, cause, reason, at)
		VALUES (?, ?, ?, 'user', '', ?)`, app, string(from), string(to), store.FormatTime(at))
}

// logDue opens a due item's draft, as the Follow-ups list does, and logs
// it as sent or skipped.
func (f *dueFixture) logDue(t *testing.T, it followups.DueItem, status string) {
	t.Helper()
	if err := f.svc.Log(ctx, input(f.draft(t, it.Kind, it.AppID, it.RoundID)), status); err != nil {
		t.Fatalf("Log(%+v, %s): %v", it, status, err)
	}
}

// TestR86_DueAfterNQuietDays: a check-in falls due on the Nth local
// calendar day after the latest round's end, not on day N-1, for the
// configured N; the item names that round and its first interviewer.
func TestR86_DueAfterNQuietDays(t *testing.T) {
	loc := zone(t, "Europe/Warsaw")
	for _, n := range []int{7, 3} {
		f, _ := newKinds(t)
		f.days = n
		app := f.applied(t, "Acme", store.StageInterviewing, time.Date(2026, 11, 2, 9, 0, 0, 0, loc))
		// The round starts late on 5 November and ends on the 6th, after
		// midnight: the spell counts from its end.
		round := f.round(t, app, time.Date(2026, 11, 5, 23, 30, 0, 0, loc),
			`[{"name":"Grace Hopper","email":"grace@example.com"},{"name":"Alan Turing"}]`)
		f.now = time.Date(2026, 11, 5+n, 23, 59, 0, 0, loc) // day N-1
		if got := ofKind(f.due(t), followups.KindCheckIn); len(got) != 0 {
			t.Fatalf("N = %d: a check-in due on day N-1: %+v", n, got)
		}
		f.now = time.Date(2026, 11, 6+n, 0, 10, 0, 0, loc) // day N, though less than N x 24 h
		got := ofKind(f.due(t), followups.KindCheckIn)
		want := followups.DueItem{Kind: followups.KindCheckIn, AppID: app, RoundID: round, Company: "Acme", Role: "Engineer",
			Interviewer: "Grace Hopper", DueSince: time.Date(2026, 11, 6+n, 0, 0, 0, 0, loc), DaysSince: n}
		if len(got) != 1 || !sameItem(got[0], want) {
			t.Fatalf("N = %d: on day N got %+v, want %+v", n, got, want)
		}
	}
}

// TestR86_OnePerQuietSpell (D85): a check-in logged as sent or skipped
// clears the spell's check-in, and it stays cleared on the spell's later
// days. A saved draft doesn't clear it, nor does the round's thank-you.
func TestR86_OnePerQuietSpell(t *testing.T) {
	f, _ := newKinds(t)
	loc := zone(t, "Europe/Warsaw")
	start := time.Date(2026, 11, 2, 9, 0, 0, 0, loc) // an hour long
	apps := map[string]int64{}
	for _, status := range []string{followups.StatusSent, followups.StatusSkipped} {
		app := f.applied(t, status, store.StageInterviewing, start.AddDate(0, 0, -3))
		round := f.round(t, app, start, `[{"name":"Grace Hopper"}]`)
		// The thank-you, sent after the round and so inside the spell,
		// answers the thank-you, not the check-in.
		f.now = start.Add(2 * time.Hour)
		f.logDue(t, followups.DueItem{Kind: followups.KindThankYou, AppID: app, RoundID: round}, followups.StatusSent)
		apps[status] = app
	}
	// A check-in written by hand at the very moment the spell starts
	// counts for it.
	early := f.applied(t, "Early", store.StageInterviewing, start.AddDate(0, 0, -3))
	f.round(t, early, start, `[]`)
	f.now = start.Add(time.Hour)
	if err := f.svc.Log(ctx, input(f.draft(t, followups.KindCheckIn, early, 0)), followups.StatusSkipped); err != nil {
		t.Fatal(err)
	}

	f.now = time.Date(2026, 11, 9, 8, 0, 0, 0, loc)
	items := f.due(t)
	for status, app := range apps {
		if _, ok := checkInFor(items, app); !ok {
			t.Fatalf("%s: no check-in due after 7 quiet days (a thank-you was sent): %+v", status, items)
		}
	}
	if _, ok := checkInFor(items, early); ok {
		t.Fatalf("a check-in logged as the spell started didn't count for it: %+v", items)
	}
	d := input(f.draft(t, followups.KindCheckIn, apps[followups.StatusSent], 0))
	d.Body = "Hi,\n\nAny news?"
	if _, err := f.svc.SaveDraft(ctx, d); err != nil {
		t.Fatal(err)
	}
	if _, ok := checkInFor(f.due(t), apps[followups.StatusSent]); !ok {
		t.Fatal("a saved draft isn't a logged check-in")
	}

	for status, app := range apps {
		it, _ := checkInFor(items, app)
		f.logDue(t, it, status)
	}
	for _, day := range []time.Time{f.now, time.Date(2026, 11, 20, 9, 0, 0, 0, loc), time.Date(2027, 1, 30, 9, 0, 0, 0, loc)} {
		f.now = day
		if got := ofKind(f.due(t), followups.KindCheckIn); len(got) != 0 {
			t.Fatalf("%v, the same spell: a check-in is due again: %+v", day, got)
		}
	}
	if n := f.count(t, `SELECT count(*) FROM followups WHERE kind = 'check_in' AND due_kind = 'check_in'
		AND status IN ('sent', 'skipped') AND body = ?`, d.Body); n != 1 {
		t.Fatal("the saved draft must be the one sent")
	}
}

// TestR86_ANewRoundStartsANewSpell: a check-in logged in one spell doesn't
// count for the next, which starts when a later round ends.
func TestR86_ANewRoundStartsANewSpell(t *testing.T) {
	f, _ := newKinds(t)
	loc := zone(t, "Europe/Warsaw")
	app := f.applied(t, "Acme", store.StageInterviewing, time.Date(2026, 10, 26, 9, 0, 0, 0, loc))
	r1 := f.round(t, app, time.Date(2026, 11, 2, 9, 0, 0, 0, loc), `[{"name":"Grace Hopper"}]`)
	f.now = time.Date(2026, 11, 9, 8, 0, 0, 0, loc)
	it, ok := checkInFor(f.due(t), app)
	if !ok || it.RoundID != r1 {
		t.Fatalf("setup: round 1's spell: %+v %v", it, ok)
	}
	f.logDue(t, it, followups.StatusSent)

	r2 := f.round(t, app, time.Date(2026, 11, 20, 14, 0, 0, 0, loc), `[{"name":"Alan Turing","email":"alan@example.com"}]`)
	f.now = time.Date(2026, 11, 26, 23, 59, 0, 0, loc) // 6 days after round 2
	if got := ofKind(f.due(t), followups.KindCheckIn); len(got) != 0 {
		t.Fatalf("due 6 days after round 2: %+v", got)
	}
	f.now = time.Date(2026, 11, 27, 0, 5, 0, 0, loc)
	got := ofKind(f.due(t), followups.KindCheckIn)
	want := followups.DueItem{Kind: followups.KindCheckIn, AppID: app, RoundID: r2, Company: "Acme", Role: "Engineer",
		Interviewer: "Alan Turing", DueSince: time.Date(2026, 11, 27, 0, 0, 0, 0, loc), DaysSince: 7}
	if len(got) != 1 || !sameItem(got[0], want) {
		t.Fatalf("round 2's spell: got %+v, want %+v", got, want)
	}
}

// TestR86_ReenteringInterviewingStartsANewSpell: Interviewing, another
// stage, then Interviewing again starts a spell at the move back, later
// than the last round's end.
func TestR86_ReenteringInterviewingStartsANewSpell(t *testing.T) {
	f, _ := newKinds(t)
	loc := zone(t, "Europe/Warsaw")
	app := f.applied(t, "Acme", store.StageInterviewing, time.Date(2026, 11, 2, 9, 0, 0, 0, loc))
	round := f.round(t, app, time.Date(2026, 11, 3, 9, 0, 0, 0, loc), `[{"name":"Grace Hopper"}]`)
	f.now = time.Date(2026, 11, 10, 8, 0, 0, 0, loc)
	it, ok := checkInFor(f.due(t), app)
	if !ok || !it.DueSince.Equal(time.Date(2026, 11, 10, 0, 0, 0, 0, loc)) {
		t.Fatalf("setup: due 7 days after the round's end: %+v %v", it, ok)
	}
	f.logDue(t, it, followups.StatusSkipped)

	f.move(t, app, store.StageInterviewing, store.StageOffer, time.Date(2026, 11, 12, 9, 0, 0, 0, loc))
	f.move(t, app, store.StageOffer, store.StageInterviewing, time.Date(2026, 11, 21, 15, 0, 0, 0, loc))
	f.now = time.Date(2026, 11, 27, 23, 59, 0, 0, loc)
	if got := ofKind(f.due(t), followups.KindCheckIn); len(got) != 0 {
		t.Fatalf("due 6 days after moving back: %+v", got)
	}
	f.now = time.Date(2026, 11, 28, 0, 5, 0, 0, loc)
	got := ofKind(f.due(t), followups.KindCheckIn)
	want := followups.DueItem{Kind: followups.KindCheckIn, AppID: app, RoundID: round, Company: "Acme", Role: "Engineer",
		Interviewer: "Grace Hopper", DueSince: time.Date(2026, 11, 28, 0, 0, 0, 0, loc), DaysSince: 7}
	if len(got) != 1 || !sameItem(got[0], want) {
		t.Fatalf("the new spell: got %+v, want %+v", got, want)
	}
}

// TestR86_NotDueOutsideInterviewing: every other stage, and a deleted row,
// has no check-in due, however long it has been quiet. A row at
// Interviewing with no round counts from its move there.
func TestR86_NotDueOutsideInterviewing(t *testing.T) {
	f, _ := newKinds(t)
	loc := zone(t, "Europe/Warsaw")
	moved := time.Date(2026, 10, 1, 9, 0, 0, 0, loc)
	for _, s := range []store.Stage{store.StageLead, store.StageReady, store.StageApplied, store.StageOffer,
		store.StageRejected, store.StageWithdrawn, store.StageGhosted} {
		app := f.applied(t, string(s), store.StageInterviewing, moved)
		f.round(t, app, time.Date(2026, 10, 5, 9, 0, 0, 0, loc), `[{"name":"Grace Hopper"}]`)
		f.move(t, app, store.StageInterviewing, s, time.Date(2026, 10, 10, 9, 0, 0, 0, loc))
	}
	deleted := f.applied(t, "Deleted", store.StageInterviewing, moved)
	f.exec(t, `UPDATE applications SET deleted_at = '2026-10-02T00:00:00.000Z' WHERE id = ?`, deleted)
	interviewing := f.applied(t, "Interviewing", store.StageInterviewing, moved)

	got := ofKind(f.due(t), followups.KindCheckIn) // 10 November
	want := followups.DueItem{Kind: followups.KindCheckIn, AppID: interviewing, Company: "Interviewing", Role: "Engineer",
		DueSince: time.Date(2026, 10, 8, 0, 0, 0, 0, loc), DaysSince: 40}
	if len(got) != 1 || !sameItem(got[0], want) {
		t.Fatalf("check-ins due: %+v, want only %+v", got, want)
	}
}

// TestR86_NotDueWhileARoundIsAheadOrInProgress: a round that ends after
// now holds the check-in back, and so does a round whose time can't be
// read, which might be ahead.
func TestR86_NotDueWhileARoundIsAheadOrInProgress(t *testing.T) {
	f, _ := newKinds(t) // 10 November, 09:00
	loc := zone(t, "Europe/Warsaw")
	moved := time.Date(2026, 10, 1, 9, 0, 0, 0, loc)
	long := time.Date(2026, 10, 5, 9, 0, 0, 0, loc) // ended weeks ago
	quiet := f.applied(t, "Quiet", store.StageInterviewing, moved)
	f.round(t, quiet, long, `[]`)
	ahead := f.applied(t, "Ahead", store.StageInterviewing, moved)
	f.round(t, ahead, long, `[]`)
	f.round(t, ahead, time.Date(2026, 11, 12, 9, 0, 0, 0, loc), `[]`)
	during := f.applied(t, "During", store.StageInterviewing, moved)
	f.round(t, during, long, `[]`)
	f.round(t, during, time.Date(2026, 11, 10, 8, 30, 0, 0, loc), `[]`) // until 09:30
	unread := f.applied(t, "Unread", store.StageInterviewing, moved)
	f.round(t, unread, long, `[]`)
	bad := f.exec(t, `INSERT INTO rounds (application_id, starts_at, zone, duration_min, interviewers, created_at, updated_at)
		VALUES (?, 'next Tuesday', 'Europe/Warsaw', 60, '[]', '', '')`, unread)
	// Its thank-you was logged, so the thank-you rule never reads it.
	f.exec(t, `INSERT INTO followups (application_id, round_id, kind, status, created_at, resolved_at, due_kind, due_round_id)
		VALUES (?, ?, 'thank_you', 'sent', '', '', 'thank_you', ?)`, unread, bad, bad)

	got := ofKind(f.due(t), followups.KindCheckIn)
	if len(got) != 1 || got[0].AppID != quiet {
		t.Fatalf("check-ins due: %+v, want only Quiet's (%d)", got, quiet)
	}
}

// TestR86_CustomNeverDue: a custom follow-up answers no due item at any
// stage, with or without a round, so it never falls due and, sent,
// clears nothing.
func TestR86_CustomNeverDue(t *testing.T) {
	f, _ := newKinds(t)
	loc := zone(t, "Europe/Warsaw")
	byStage := map[store.Stage]int64{}
	rounds := map[store.Stage]int64{}
	for _, s := range []store.Stage{store.StageLead, store.StageReady, store.StageApplied, store.StageInterviewing,
		store.StageOffer, store.StageRejected, store.StageWithdrawn, store.StageGhosted} {
		app := f.applied(t, string(s), s, time.Date(2026, 10, 1, 9, 0, 0, 0, loc))
		r := f.round(t, app, time.Date(2026, 10, 5, 9, 0, 0, 0, loc), `[{"name":"Grace Hopper"}]`)
		for _, round := range []int64{0, r} {
			d := f.draft(t, followups.KindCustom, app, round)
			if d.Due != noDue {
				t.Errorf("custom at %s, round %d, answers %+v", s, round, d.Due)
			}
			if err := f.svc.Log(ctx, input(d), followups.StatusSent); err != nil {
				t.Fatal(err)
			}
		}
		byStage[s], rounds[s] = app, r
	}
	items := f.due(t)
	if got := ofKind(items, followups.KindCustom); len(got) != 0 {
		t.Fatalf("custom follow-ups due: %+v", got)
	}
	in, r := byStage[store.StageInterviewing], rounds[store.StageInterviewing]
	if !isDue(items, followups.KindCheckIn, in, r) || !isDue(items, followups.KindThankYou, in, r) ||
		!isDue(items, followups.KindAppliedNudge, byStage[store.StageApplied], 0) {
		t.Fatalf("a sent custom cleared a due item: %+v", items)
	}
}

// TestR86_RoundInAnotherZoneCountsLocalDays: a round entered in New York
// that ends after midnight in the user's zone counts from the user's date.
func TestR86_RoundInAnotherZoneCountsLocalDays(t *testing.T) {
	warsaw, ny := zone(t, "Europe/Warsaw"), zone(t, "America/New_York")
	f, _ := newKinds(t)
	app := f.applied(t, "Acme", store.StageInterviewing, time.Date(2026, 10, 20, 9, 0, 0, 0, warsaw))
	// 18:00 to 19:00 in New York on 3 November: it ends at 01:00 on the
	// 4th in Warsaw.
	start := time.Date(2026, 11, 3, 18, 0, 0, 0, ny)
	round := f.exec(t, `INSERT INTO rounds (application_id, starts_at, zone, duration_min, interviewers, created_at, updated_at)
		VALUES (?, ?, 'America/New_York', 60, '[{"name":"Grace Hopper"}]', '', '')`, app, store.FormatTime(start))
	f.now = time.Date(2026, 11, 10, 23, 59, 0, 0, warsaw) // 7 days after New York's date, 6 after Warsaw's
	if got := ofKind(f.due(t), followups.KindCheckIn); len(got) != 0 {
		t.Fatalf("due by the round's own zone: %+v", got)
	}
	f.now = time.Date(2026, 11, 11, 0, 5, 0, 0, warsaw) // still the 10th in UTC and New York
	got := ofKind(f.due(t), followups.KindCheckIn)
	want := followups.DueItem{Kind: followups.KindCheckIn, AppID: app, RoundID: round, Company: "Acme", Role: "Engineer",
		Interviewer: "Grace Hopper", DueSince: time.Date(2026, 11, 11, 0, 0, 0, 0, warsaw), DaysSince: 7}
	if len(got) != 1 || !sameItem(got[0], want) {
		t.Fatalf("on the 7th Warsaw day: got %+v, want %+v", got, want)
	}
}

// TestR86_DSTWeekCountsCalendarDays: a spell over the October clock change
// is still due on its 7th local calendar day, from local midnight.
func TestR86_DSTWeekCountsCalendarDays(t *testing.T) {
	warsaw := zone(t, "Europe/Warsaw")
	f, _ := newKinds(t)
	app := f.applied(t, "Acme", store.StageInterviewing, time.Date(2026, 10, 12, 9, 0, 0, 0, warsaw))
	// Clocks go back on Sunday 25 October 2026: that week has a 25-hour day.
	round := f.round(t, app, time.Date(2026, 10, 20, 9, 0, 0, 0, warsaw), `[{"name":"Grace Hopper"}]`) // ends 10:00
	f.now = time.Date(2026, 10, 26, 23, 59, 0, 0, warsaw)
	if got := ofKind(f.due(t), followups.KindCheckIn); len(got) != 0 {
		t.Fatalf("due on the 6th local day: %+v", got)
	}
	// Just after local midnight on the 27th: 7 calendar days, but only
	// 6 days 15.5 h elapsed, and the UTC date is still the 26th.
	f.now = time.Date(2026, 10, 27, 0, 30, 0, 0, warsaw)
	got := ofKind(f.due(t), followups.KindCheckIn)
	want := followups.DueItem{Kind: followups.KindCheckIn, AppID: app, RoundID: round, Company: "Acme", Role: "Engineer",
		Interviewer: "Grace Hopper", DueSince: time.Date(2026, 10, 27, 0, 0, 0, 0, warsaw), DaysSince: 7}
	if len(got) != 1 || !sameItem(got[0], want) {
		t.Fatalf("on the 7th local day of a DST week: got %+v, want %+v", got, want)
	}
}

// TestR86_HandWrittenCheckInClearsTheDueOne (D29): a check-in started from
// the job page with no round, and sent, answers the application's
// check-in.
func TestR86_HandWrittenCheckInClearsTheDueOne(t *testing.T) {
	f, _ := newKinds(t)
	loc := zone(t, "Europe/Warsaw")
	app := f.applied(t, "Acme", store.StageInterviewing, time.Date(2026, 10, 26, 9, 0, 0, 0, loc))
	f.round(t, app, time.Date(2026, 11, 2, 9, 0, 0, 0, loc), `[{"name":"Grace Hopper"}]`)
	f.now = time.Date(2026, 11, 9, 8, 0, 0, 0, loc)
	if _, ok := checkInFor(f.due(t), app); !ok {
		t.Fatal("setup: a check-in should be due")
	}
	d := f.draft(t, followups.KindCheckIn, app, 0)
	if d.Due != checkInDue || d.RoundID != 0 {
		t.Fatalf("a check-in with no round = %+v, want it to answer the check-in", d)
	}
	in := input(d)
	in.Body = "Hi,\n\nAny news on the role?\n\nAda Lovelace"
	if err := f.svc.Log(ctx, in, followups.StatusSent); err != nil {
		t.Fatal(err)
	}
	if got := ofKind(f.due(t), followups.KindCheckIn); len(got) != 0 {
		t.Fatalf("still due after a hand-written check-in was sent: %+v", got)
	}
	if n := f.count(t, `SELECT count(*) FROM followups WHERE application_id = ? AND status = 'sent' AND kind = 'check_in'
		AND round_id IS NULL AND due_kind = 'check_in' AND due_round_id IS NULL AND body = ?`, app, in.Body); n != 1 {
		t.Fatal("the sent check-in must answer the application's check-in")
	}
}

// TestR86_DueCheckInGreetsTheLatestInterviewer: the due item names the
// round that ended last, whatever order the rounds were added in; its
// draft greets that round's first interviewer and is addressed to them,
// and it is the application's one check-in draft, whatever its round.
func TestR86_DueCheckInGreetsTheLatestInterviewer(t *testing.T) {
	f, _ := newKinds(t)
	loc := zone(t, "Europe/Warsaw")
	app := f.applied(t, "Acme", store.StageInterviewing, time.Date(2026, 10, 20, 9, 0, 0, 0, loc))
	latest := f.round(t, app, time.Date(2026, 11, 2, 9, 0, 0, 0, loc),
		`[{"name":"Alan Turing","email":"alan@example.com"},{"name":"Grace Hopper","email":"grace@example.com"}]`)
	earlier := f.round(t, app, time.Date(2026, 10, 22, 9, 0, 0, 0, loc), `[{"name":"Grace Hopper","email":"grace@example.com"}]`)
	f.now = time.Date(2026, 11, 9, 8, 0, 0, 0, loc)
	it, ok := checkInFor(f.due(t), app)
	if !ok || it.RoundID != latest || it.Interviewer != "Alan Turing" {
		t.Fatalf("due check-in = %+v %v, want the latest round (%d) and its first interviewer", it, ok, latest)
	}
	d := f.draft(t, it.Kind, it.AppID, it.RoundID)
	if d.Kind != followups.KindCheckIn || d.RoundID != latest || d.To != "alan@example.com" || d.Due != checkInDue ||
		!strings.HasPrefix(d.Body, "Hi Alan Turing,\n\nI wanted to check in") || len(d.Problems) != 0 {
		t.Fatalf("the due check-in's draft = %+v", d)
	}
	in := input(d)
	in.Body += "\nP.S. Thanks again."
	if _, err := f.svc.SaveDraft(ctx, in); err != nil {
		t.Fatal(err)
	}
	for _, r := range []int64{0, earlier, latest} {
		if got := f.draft(t, followups.KindCheckIn, app, r); got.Body != in.Body || got.RoundID != latest {
			t.Errorf("a check-in opened with round %d = %+v, want the saved draft", r, got)
		}
	}
	f.logDue(t, it, followups.StatusSent)
	if _, ok := checkInFor(f.due(t), app); ok {
		t.Fatal("still due after its draft was sent")
	}
}

// TestR86_ASwitchedCheckInCountsForTheSpell (R86: "no check-in logged as
// sent or skipped since the spell started"; amends DI-34): a check-in
// logged in the spell counts for it whatever due item its draft answers. A
// thank-you's draft switched to a check-in and sent or skipped clears both
// the thank-you and the spell's check-in; so does a custom one switched to
// a check-in, which answers nothing. A check-in from an earlier spell
// doesn't count for the next.
func TestR86_ASwitchedCheckInCountsForTheSpell(t *testing.T) {
	f, _ := newKinds(t)
	loc := zone(t, "Europe/Warsaw")
	start := time.Date(2026, 11, 2, 9, 0, 0, 0, loc) // an hour long: the spell starts at 10:00
	apps := map[string]int64{}
	rounds := map[string]int64{}
	for _, name := range []string{"Sent", "Skipped", "Custom", "Control"} {
		apps[name] = f.applied(t, name, store.StageInterviewing, start.AddDate(0, 0, -3))
		rounds[name] = f.round(t, apps[name], start, `[{"name":"Grace Hopper"}]`)
	}
	f.now = start.Add(2 * time.Hour)
	for name, status := range map[string]string{"Sent": followups.StatusSent, "Skipped": followups.StatusSkipped} {
		sw, err := f.svc.Switch(ctx, input(f.draft(t, followups.KindThankYou, apps[name], rounds[name])), followups.KindCheckIn)
		if err != nil {
			t.Fatal(err)
		}
		if sw.Kind != followups.KindCheckIn || sw.Due != thanksDue(rounds[name]) {
			t.Fatalf("setup: %s: the thank-you switched to a check-in = %+v", name, sw)
		}
		if err := f.svc.Log(ctx, input(sw), status); err != nil {
			t.Fatal(err)
		}
	}
	custom, err := f.svc.Switch(ctx, input(f.draft(t, followups.KindCustom, apps["Custom"], 0)), followups.KindCheckIn)
	if err != nil {
		t.Fatal(err)
	}
	if custom.Kind != followups.KindCheckIn || custom.Due != noDue {
		t.Fatalf("setup: custom switched to a check-in = %+v", custom)
	}
	if err := f.svc.Log(ctx, input(custom), followups.StatusSent); err != nil {
		t.Fatal(err)
	}

	f.now = time.Date(2026, 11, 9, 8, 0, 0, 0, loc) // 7 quiet days
	items := f.due(t)
	for _, name := range []string{"Sent", "Skipped", "Custom"} {
		if it, ok := checkInFor(items, apps[name]); ok {
			t.Errorf("%s: a check-in is due although one was logged in the spell: %+v", name, it)
		}
	}
	for _, name := range []string{"Sent", "Skipped"} {
		if isDue(items, followups.KindThankYou, apps[name], rounds[name]) {
			t.Errorf("%s: the thank-you is still due after its draft was logged as a check-in", name)
		}
	}
	if _, ok := checkInFor(items, apps["Control"]); !ok {
		t.Fatalf("setup: Control, with nothing logged, has no check-in due: %+v", items)
	}

	// A later round starts a new spell, which the old check-in doesn't cover.
	f.round(t, apps["Sent"], time.Date(2026, 11, 10, 9, 0, 0, 0, loc), `[{"name":"Alan Turing"}]`)
	f.now = time.Date(2026, 11, 17, 8, 0, 0, 0, loc)
	if _, ok := checkInFor(f.due(t), apps["Sent"]); !ok {
		t.Fatal("a check-in logged in an earlier spell counted for the next")
	}
}

// TestR86_ASwitchedCheckInOpensFromTheDueCheckIn (G2-2, DI-28): a custom
// started with no round and switched to a check-in keeps round 0, while
// the due check-in names the round that ended last (DI-32). The due
// check-in's composer opens it all the same, as the application's one
// check-in draft, keeping its round and naming the check-in; logged from
// there, it resolves the spell, on the same row.
func TestR86_ASwitchedCheckInOpensFromTheDueCheckIn(t *testing.T) {
	f, _ := newKinds(t)
	loc := zone(t, "Europe/Warsaw")
	app := f.applied(t, "Acme", store.StageInterviewing, time.Date(2026, 10, 26, 9, 0, 0, 0, loc))
	round := f.round(t, app, time.Date(2026, 11, 2, 9, 0, 0, 0, loc), `[{"name":"Grace Hopper"}]`)
	f.now = time.Date(2026, 11, 3, 9, 0, 0, 0, loc) // the round has ended; one quiet day
	if _, ok := checkInFor(f.due(t), app); ok {
		t.Fatal("setup: a check-in is due a day after the round")
	}
	typed := f.startSwitched(t, app, 0, followups.KindCheckIn)
	if typed.RoundID != 0 {
		t.Fatalf("setup: the switched check-in has round %d, want none", typed.RoundID)
	}

	f.now = time.Date(2026, 11, 9, 8, 0, 0, 0, loc) // 7 quiet days
	it, ok := checkInFor(f.due(t), app)
	if !ok || it.RoundID != round {
		t.Fatalf("setup: the due check-in = %+v %v, want round %d's spell", it, ok, round)
	}
	got := f.draft(t, it.Kind, it.AppID, it.RoundID)
	if got.Kind != followups.KindCheckIn || got.RoundID != 0 || got.Body != typed.Body || got.Due != checkInDue {
		t.Fatalf("the due check-in opens %+v, want the switched check-in (no round), answering the check-in", got)
	}
	if err := f.svc.Log(ctx, input(got), followups.StatusSent); err != nil {
		t.Fatal(err)
	}
	if it, ok := checkInFor(f.due(t), app); ok {
		t.Fatalf("still due after the switched check-in was sent from the due one: %+v", it)
	}
	if n := f.count(t, `SELECT count(*) FROM followups WHERE application_id = ?`, app); n != 1 {
		t.Fatalf("%d follow-up rows, want the one sent", n)
	}
	if n := f.count(t, `SELECT count(*) FROM followups WHERE application_id = ? AND status = 'sent' AND kind = 'check_in'
		AND round_id IS NULL AND due_kind = 'check_in' AND due_round_id IS NULL AND body = ?`, app, typed.Body); n != 1 {
		t.Fatal("the sent row must be the typed check-in, now answering the check-in")
	}
}

// TestR86_SwitchedDraftsKeepTheirDueItem (R84, DI-21): a check-in's draft
// switched to custom still answers the check-in; a thank-you's switched to
// a check-in answers the thank-you; a custom switched to a check-in
// answers nothing. Sent, the two check-ins count for the spell all the
// same (R86; TestR86_ASwitchedCheckInCountsForTheSpell).
func TestR86_SwitchedDraftsKeepTheirDueItem(t *testing.T) {
	f, _ := newKinds(t)
	loc := zone(t, "Europe/Warsaw")
	apps := map[string]int64{}
	rounds := map[string]int64{}
	for _, name := range []string{"Acme", "Globex"} {
		apps[name] = f.applied(t, name, store.StageInterviewing, time.Date(2026, 10, 26, 9, 0, 0, 0, loc))
		rounds[name] = f.round(t, apps[name], time.Date(2026, 11, 2, 9, 0, 0, 0, loc), `[{"name":"Grace Hopper"}]`)
	}
	f.now = time.Date(2026, 11, 9, 8, 0, 0, 0, loc)

	acme := apps["Acme"]
	sw, err := f.svc.Switch(ctx, input(f.draft(t, followups.KindCheckIn, acme, rounds["Acme"])), followups.KindCustom)
	if err != nil {
		t.Fatal(err)
	}
	if sw.Kind != followups.KindCustom || sw.Due != checkInDue {
		t.Fatalf("a check-in switched to custom = %+v", sw)
	}
	if err := f.svc.Log(ctx, input(sw), followups.StatusSent); err != nil {
		t.Fatal(err)
	}
	if _, ok := checkInFor(f.due(t), acme); ok {
		t.Fatal("a check-in's draft, switched to custom and sent, didn't clear the check-in")
	}

	globex, gr := apps["Globex"], rounds["Globex"]
	ty, err := f.svc.Switch(ctx, input(f.draft(t, followups.KindThankYou, globex, gr)), followups.KindCheckIn)
	if err != nil {
		t.Fatal(err)
	}
	custom, err := f.svc.Switch(ctx, input(f.draft(t, followups.KindCustom, globex, 0)), followups.KindCheckIn)
	if err != nil {
		t.Fatal(err)
	}
	if ty.Due != thanksDue(gr) || custom.Due != noDue || custom.Kind != followups.KindCheckIn {
		t.Fatalf("switched to check-ins: from the thank-you %+v, from custom %+v", ty.Due, custom)
	}
	for _, d := range []followups.DraftView{ty, custom} {
		if err := f.svc.Log(ctx, input(d), followups.StatusSent); err != nil {
			t.Fatal(err)
		}
	}
	items := f.due(t)
	if isDue(items, followups.KindThankYou, globex, gr) {
		t.Fatalf("the thank-you's draft, switched to a check-in and sent, didn't clear the thank-you: %+v", items)
	}
	if it, ok := checkInFor(items, globex); ok {
		t.Fatalf("check-ins logged in the spell, answering other items, didn't count for it: %+v", it)
	}
}
