package followups

import (
	"context"
	"database/sql"
	"slices"
	"time"

	"github.com/bot-bbio/legaj/internal/ai"
	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/profile"
	"github.com/bot-bbio/legaj/internal/store"
)

// Config wires the service.
type Config struct {
	DB  *store.DB
	Bus *events.Bus
	Now func() time.Time
	// Loc is the user's time zone; "days" are its calendar days (R28).
	// Default time.Local, which is the Windows zone in the app.
	Loc func() *time.Location
	// Days is the Settings delay before an applied nudge, or a check-in
	// after a quiet spell, is due (R37, R86).
	Days func(ctx context.Context) int
	// Profile signs drafts with the user's name; nil leaves {name} flagged.
	Profile *profile.Service
	// AI and Model rewrite a draft on request ("Guide it", R87); Model is
	// the Automatic chain's choice (D76). Nil AI: Guide refuses.
	AI    ai.Provider
	Model func(ctx context.Context) string
}

// Service decides what's due and records what the user sent or skipped.
type Service struct{ cfg Config }

// NewService creates the service.
func NewService(cfg Config) *Service {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Loc == nil {
		cfg.Loc = func() *time.Location { return time.Local }
	}
	if cfg.Days == nil {
		cfg.Days = func(context.Context) int { return 7 }
	}
	return &Service{cfg: cfg}
}

// CalendarDays counts the local calendar days from a's date to b's date in
// loc: Monday 23:30 to Tuesday 00:10 is one day, and a week containing a
// daylight-saving change is still seven (R28). It's negative if b's date
// is earlier.
func CalendarDays(a, b time.Time, loc *time.Location) int {
	date := func(t time.Time) time.Time {
		y, m, d := t.In(loc).Date()
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) // UTC days are all 24 h
	}
	return int(date(b).Sub(date(a)) / (24 * time.Hour))
}

// DueItem is one follow-up waiting for the user.
type DueItem struct {
	Kind        Kind      `json:"kind"`
	AppID       int64     `json:"appId"`
	RoundID     int64     `json:"roundId"` // 0 for a nudge; a check-in's latest ended round, if any
	Company     string    `json:"company"`
	Role        string    `json:"role"`
	Interviewer string    `json:"interviewer"` // the round's first listed (thank-yous, check-ins)
	DueSince    time.Time `json:"dueSince"`
	DaysSince   int       `json:"daysSince"` // local days since applying (nudges) or since the spell began (check-ins)
}

func readErr(err error) error {
	return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't read your follow-ups.")
}

// Due lists every follow-up due now, oldest first (R28):
//   - an applied nudge, once the row has sat in Applied for the configured
//     number of local calendar days since its latest stage change, until a
//     follow-up answering it is logged as sent or skipped;
//   - an interview thank-you, from the round's end (its UTC start plus its
//     duration) until a follow-up answering it is logged, unless the
//     application was rejected, withdrawn or ghosted (R73);
//   - a check-in, once an application at Interviewing has been quiet for
//     the same number of local calendar days (R86; see checkIns).
//
// A follow-up answers the due item it was opened from, whatever its kind
// is by then (R84): a thank-you switched to a check-in and sent still
// clears the thank-you, and one written with no round clears nothing. Any
// check-in logged in a quiet spell also counts for that spell (R86), so
// that switched thank-you clears the spell's check-in too.
func (s *Service) Due(ctx context.Context) ([]DueItem, error) {
	now, loc := s.cfg.Now(), s.cfg.Loc()
	days := s.cfg.Days(ctx)
	out := []DueItem{}

	nudges, err := s.cfg.DB.Reader().QueryContext(ctx, `SELECT a.id, a.company, a.role,
			(SELECT max(e.at) FROM stage_events e WHERE e.application_id = a.id)
		FROM applications a
		WHERE a.deleted_at IS NULL AND a.stage = 'applied'
		  AND NOT EXISTS (SELECT 1 FROM followups f WHERE f.application_id = a.id
		                  AND f.due_kind = 'applied_nudge' AND f.status IN ('sent', 'skipped'))`)
	if err != nil {
		return nil, readErr(err)
	}
	defer nudges.Close()
	for nudges.Next() {
		var it DueItem
		var since sql.NullString
		if err := nudges.Scan(&it.AppID, &it.Company, &it.Role, &since); err != nil {
			return nil, readErr(err)
		}
		if !since.Valid {
			continue
		}
		changed, err := store.ParseTime(since.String)
		if err != nil {
			return nil, readErr(err)
		}
		it.DaysSince = CalendarDays(changed, now, loc)
		if it.DaysSince < days {
			continue
		}
		y, m, d := changed.In(loc).Date()
		it.Kind, it.DueSince = KindAppliedNudge, time.Date(y, m, d+days, 0, 0, 0, 0, loc)
		out = append(out, it)
	}
	if err := nudges.Err(); err != nil {
		return nil, readErr(err)
	}

	rounds, err := s.cfg.DB.Reader().QueryContext(ctx, `SELECT r.id, r.application_id, a.company, a.role,
			r.starts_at, r.duration_min, r.interviewers
		FROM rounds r JOIN applications a ON a.id = r.application_id
		WHERE a.deleted_at IS NULL AND a.stage NOT IN ('rejected', 'withdrawn', 'ghosted')
		  AND NOT EXISTS (SELECT 1 FROM followups f WHERE f.due_kind = 'thank_you'
		                  AND f.due_round_id = r.id AND f.status IN ('sent', 'skipped'))`)
	if err != nil {
		return nil, readErr(err)
	}
	defer rounds.Close()
	for rounds.Next() {
		var it DueItem
		var starts, interviewers string
		var minutes int
		if err := rounds.Scan(&it.RoundID, &it.AppID, &it.Company, &it.Role, &starts, &minutes, &interviewers); err != nil {
			return nil, readErr(err)
		}
		start, err := store.ParseTime(starts)
		if err != nil {
			return nil, readErr(err)
		}
		end := start.Add(time.Duration(minutes) * time.Minute)
		if now.Before(end) {
			continue
		}
		it.Interviewer = store.FirstInterviewer(interviewers).Name
		it.Kind, it.DueSince = KindThankYou, end
		out = append(out, it)
	}
	if err := rounds.Err(); err != nil {
		return nil, readErr(err)
	}

	quiet, err := s.checkIns(ctx, now, loc, days)
	if err != nil {
		return nil, err
	}
	out = append(out, quiet...)

	slices.SortStableFunc(out, func(a, b DueItem) int { return a.DueSince.Compare(b.DueSince) })
	return out, nil
}

// spell is an application's latest quiet spell (R86).
type spell struct {
	item    DueItem   // its check-in, with the latest ended round, if any
	moved   time.Time // the latest move into Interviewing; zero: none
	ended   time.Time // the latest round's end; zero: no round
	ahead   bool      // a round ends after now
	unknown bool      // a time can't be read, so the spell can't be placed
}

// start is when the spell began: the later of the latest round's end and
// the latest move into Interviewing. Zero: neither, so no spell.
func (sp *spell) start() time.Time {
	if sp.ended.After(sp.moved) {
		return sp.ended
	}
	return sp.moved
}

// checkIns lists the check-ins due now (R86, D85): one per quiet spell of
// a live application at Interviewing. It is due once the spell is N local
// calendar days old, while no round ends after now, until a check-in (a
// follow-up of that kind, or one answering the application's check-in) is
// logged as sent or skipped at or after the spell's start (R86: "no
// check-in logged as sent or skipped since the spell started"; a
// thank-you switched to a check-in counts); a later round's end or another
// move into Interviewing starts a new spell. A time that can't be read
// leaves the application with nothing due. The item names the latest
// round, so its draft greets that round's first interviewer.
func (s *Service) checkIns(ctx context.Context, now time.Time, loc *time.Location, days int) ([]DueItem, error) {
	rows, err := s.cfg.DB.Reader().QueryContext(ctx, `SELECT a.id, a.company, a.role,
			(SELECT max(e.at) FROM stage_events e WHERE e.application_id = a.id AND e.to_stage = 'interviewing'),
			r.id, r.starts_at, r.duration_min, r.interviewers
		FROM applications a LEFT JOIN rounds r ON r.application_id = a.id
		WHERE a.deleted_at IS NULL AND a.stage = 'interviewing'
		ORDER BY a.id, r.id`)
	if err != nil {
		return nil, readErr(err)
	}
	defer rows.Close()
	var spells []*spell
	for rows.Next() {
		var it DueItem
		var moved, starts, interviewers sql.NullString
		var roundID, minutes sql.NullInt64
		if err := rows.Scan(&it.AppID, &it.Company, &it.Role, &moved, &roundID, &starts, &minutes, &interviewers); err != nil {
			return nil, readErr(err)
		}
		if len(spells) == 0 || spells[len(spells)-1].item.AppID != it.AppID {
			sp := &spell{item: it}
			if moved.Valid {
				t, err := store.ParseTime(moved.String)
				sp.moved, sp.unknown = t, err != nil
			}
			spells = append(spells, sp)
		}
		sp := spells[len(spells)-1]
		if !roundID.Valid {
			continue
		}
		start, err := store.ParseTime(starts.String)
		if err != nil {
			sp.unknown = true
			continue
		}
		end := start.Add(time.Duration(minutes.Int64) * time.Minute)
		switch {
		case end.After(now):
			sp.ahead = true
		case !end.Before(sp.ended):
			sp.ended, sp.item.RoundID = end, roundID.Int64
			sp.item.Interviewer = store.FirstInterviewer(interviewers.String).Name
		}
	}
	if err := rows.Err(); err != nil {
		return nil, readErr(err)
	}

	// The latest logged check-in of each application: one of that kind, or
	// one answering its check-in, whatever its kind is by then.
	logged := map[int64]sql.NullString{}
	lrows, err := s.cfg.DB.Reader().QueryContext(ctx, `SELECT application_id, max(resolved_at) FROM followups
		WHERE (kind = 'check_in' OR due_kind = 'check_in') AND status IN ('sent', 'skipped') GROUP BY application_id`)
	if err != nil {
		return nil, readErr(err)
	}
	defer lrows.Close()
	for lrows.Next() {
		var app int64
		var at sql.NullString
		if err := lrows.Scan(&app, &at); err != nil {
			return nil, readErr(err)
		}
		logged[app] = at
	}
	if err := lrows.Err(); err != nil {
		return nil, readErr(err)
	}

	out := []DueItem{}
	for _, sp := range spells {
		start := sp.start()
		if sp.ahead || sp.unknown || start.IsZero() {
			continue
		}
		n := CalendarDays(start, now, loc)
		if n < days {
			continue
		}
		if at, ok := logged[sp.item.AppID]; ok {
			t, err := store.ParseTime(at.String)
			if err != nil || !t.Before(start) {
				continue // logged in this spell, or when can't be read
			}
		}
		y, m, d := start.In(loc).Date()
		sp.item.Kind, sp.item.DueSince, sp.item.DaysSince = KindCheckIn, time.Date(y, m, d+days, 0, 0, 0, 0, loc), n
		out = append(out, sp.item)
	}
	return out, nil
}
