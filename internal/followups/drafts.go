package followups

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/store"
)

// Follow-up statuses; the values match the followups table.
const (
	StatusDraft   = "draft"
	StatusSent    = "sent"
	StatusSkipped = "skipped"
)

const (
	maxSubject = 300
	maxBody    = 20_000
	maxModel   = 100 // a model's name, shown and stored, never sent (R87)
)

// DueRef names the due item a draft answers (R84): an application's
// applied nudge or check-in (RoundID 0), or a round's thank-you. Kind
// DueNone: it answers none. In a DraftInput an empty Kind means "the one
// its own kind and round answer" (dueFor), which is how a draft starts.
type DueRef struct {
	Kind    Kind  `json:"kind"`
	RoundID int64 `json:"roundId"`
}

// DueNone is the DueRef kind of a draft that answers no due item. A view
// always names one or the other, so a draft sent back as shown is found
// again even after a switch to a kind that falls due.
const DueNone Kind = "none"

// DraftInput names a follow-up (kind, application, and the round it's
// about, if any) and carries the user's text.
type DraftInput struct {
	Kind    Kind   `json:"kind"`
	AppID   int64  `json:"appId"`
	RoundID int64  `json:"roundId"` // 0: no round; never for an applied nudge
	To      string `json:"to"`
	Subject string `json:"subject"`
	Body    string `json:"body"`
	Due     DueRef `json:"due"`
	// Model is the model of the last guided rewrite (R87, R68), "" for
	// none. It's sent back as shown, so a save never wipes it and Undo can
	// restore the one before.
	Model string `json:"model"`
}

// DraftView is a draft with what must be fixed before sending (R27) and
// what the user should know (R29). Edited says a stored draft's subject or
// body is no longer what its kind's template renders (R84), so the composer
// asks before a kind switch replaces it.
type DraftView struct {
	Kind     Kind     `json:"kind"`
	AppID    int64    `json:"appId"`
	RoundID  int64    `json:"roundId"`
	To       string   `json:"to"`
	Subject  string   `json:"subject"`
	Body     string   `json:"body"`
	Due      DueRef   `json:"due"`
	Model    string   `json:"model"`
	Edited   bool     `json:"edited"`
	Problems []string `json:"problems"`
	Warnings []string `json:"warnings"`
}

var (
	errNoApp   = apperr.New(apperr.CodeNotFound, "That application no longer exists.")
	errNoRound = apperr.New(apperr.CodeNotFound, "That interview round no longer exists.")
	errBadDue  = apperr.New(apperr.CodeInvalid, "That follow-up doesn't answer anything due for this job.")
	errTaken   = apperr.New(apperr.CodeConflict, "This job already has a draft of that kind. Send, skip or edit that one instead.")
)

func writeErr(err error) error {
	return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't save the follow-up. Try again.")
}

// querier is a database handle or a transaction.
type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func known(k Kind) bool {
	switch k {
	case KindAppliedNudge, KindThankYou, KindCheckIn, KindCustom:
		return true
	}
	return false
}

// subject is what a follow-up is about.
type subject struct {
	company, role string
	interviewer   store.Interviewer
	daysSince     int
}

// target checks the kind and that the application (and round) exist, and
// returns what the template needs. Any kind goes on any live application,
// at any stage (R84); every kind but an applied nudge may be about one of
// its rounds. {days_since}, which only the applied nudge uses ("I applied
// … ago"), counts from the latest move into Applied, whatever the stage is
// now; a job that never moved there has none (-1), so the draft is flagged
// for the user to fill in (R27).
func (s *Service) target(ctx context.Context, k Kind, appID, roundID int64) (subject, error) {
	var sub subject
	switch {
	case !known(k):
		return sub, apperr.New(apperr.CodeInvalid, "Unknown follow-up type.")
	case k == KindAppliedNudge && roundID != 0:
		return sub, apperr.New(apperr.CodeInvalid, "An application follow-up doesn't belong to an interview round.")
	}
	var applied sql.NullString
	err := s.cfg.DB.Reader().QueryRowContext(ctx, `SELECT company, role,
			(SELECT max(e.at) FROM stage_events e WHERE e.application_id = a.id AND e.to_stage = 'applied')
		FROM applications a WHERE id = ? AND deleted_at IS NULL`, appID).Scan(&sub.company, &sub.role, &applied)
	if errors.Is(err, sql.ErrNoRows) {
		return sub, errNoApp
	}
	if err != nil {
		return sub, readErr(err)
	}
	sub.daysSince = -1
	if applied.Valid {
		if t, err := store.ParseTime(applied.String); err == nil {
			sub.daysSince = CalendarDays(t, s.cfg.Now(), s.cfg.Loc())
		}
	}
	if roundID != 0 {
		var interviewers string
		err := s.cfg.DB.Reader().QueryRowContext(ctx, `SELECT interviewers FROM rounds
			WHERE id = ? AND application_id = ?`, roundID, appID).Scan(&interviewers)
		if errors.Is(err, sql.ErrNoRows) {
			return sub, errNoRound
		}
		if err != nil {
			return sub, readErr(err)
		}
		sub.interviewer = store.FirstInterviewer(interviewers)
	}
	return sub, nil
}

// dueFor is the due item a new draft of kind k answers (R84, D29): an
// applied nudge answers its application's nudge, a thank-you its round's,
// and a check-in, about a round or not, its application's check-in (R86),
// so one written by hand still stops that item falling due. A thank-you
// with no round and a custom answer none.
func dueFor(k Kind, roundID int64) DueRef {
	switch {
	case k == KindAppliedNudge:
		return DueRef{Kind: KindAppliedNudge}
	case k == KindThankYou && roundID != 0:
		return DueRef{Kind: KindThankYou, RoundID: roundID}
	case k == KindCheckIn:
		return DueRef{Kind: KindCheckIn}
	}
	return DueRef{Kind: DueNone}
}

// answers is the due item an input's draft answers: the one it names,
// once checked, or else the one its own kind and round answer.
func (s *Service) answers(ctx context.Context, in DraftInput) (DueRef, error) {
	d := in.Due
	switch d.Kind {
	case "":
		return dueFor(in.Kind, in.RoundID), nil
	case DueNone, KindAppliedNudge, KindCheckIn:
		if d.RoundID != 0 {
			return DueRef{}, errBadDue
		}
		return d, nil
	case KindThankYou:
		var one int
		err := s.cfg.DB.Reader().QueryRowContext(ctx, `SELECT 1 FROM rounds WHERE id = ? AND application_id = ?`,
			d.RoundID, in.AppID).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return DueRef{}, errBadDue
		}
		if err != nil {
			return DueRef{}, readErr(err)
		}
		return d, nil
	}
	return DueRef{}, errBadDue
}

// findDraft returns the stored draft row for a follow-up, if any (R84). A
// draft that answers a due item is that item's draft, whatever its kind
// and round are now; one that answers none is found by its kind and round.
func findDraft(ctx context.Context, q querier, appID int64, k Kind, roundID int64, due DueRef) (int64, DraftInput, error) {
	var row *sql.Row
	if due.Kind == DueNone {
		row = q.QueryRowContext(ctx, `SELECT id, kind, coalesce(round_id, 0), recipient, subject, body, model FROM followups
			WHERE application_id = ? AND kind = ? AND coalesce(round_id, 0) = ? AND due_kind IS NULL AND status = 'draft'
			ORDER BY id DESC LIMIT 1`, appID, string(k), roundID)
	} else {
		row = q.QueryRowContext(ctx, `SELECT id, kind, coalesce(round_id, 0), recipient, subject, body, model FROM followups
			WHERE application_id = ? AND due_kind = ? AND coalesce(due_round_id, 0) = ? AND status = 'draft'
			ORDER BY id DESC LIMIT 1`, appID, string(due.Kind), due.RoundID)
	}
	return scanDraft(row, DraftInput{Kind: k, AppID: appID, RoundID: roundID, Due: due})
}

// scanDraft reads one stored draft (id, kind, round, recipient, subject,
// body, model) over the follow-up as named; with no row it returns id 0
// and the follow-up as named, with no text.
func scanDraft(row *sql.Row, named DraftInput) (int64, DraftInput, error) {
	in := named
	var id int64
	var kind string
	err := row.Scan(&id, &kind, &in.RoundID, &in.To, &in.Subject, &in.Body, &in.Model)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, named, nil
	}
	in.Kind = Kind(kind)
	return id, in, err
}

// orphan finds the stored draft answering no due item that the composer
// for kind k and round roundID opens when no draft answers its due item
// (G-CR1): one the user started and switched to that kind. A check-in's is
// the application's latest check-in draft answering none, whatever its
// round: an application has one check-in draft (DI-28), and its due
// check-in names the round that ended last (DI-32). Any other kind's is
// the one of that kind and round.
func orphan(ctx context.Context, q querier, appID int64, k Kind, roundID int64) (int64, DraftInput, error) {
	none := DueRef{Kind: DueNone}
	if k != KindCheckIn {
		return findDraft(ctx, q, appID, k, roundID, none)
	}
	row := q.QueryRowContext(ctx, `SELECT id, kind, coalesce(round_id, 0), recipient, subject, body, model FROM followups
		WHERE application_id = ? AND kind = 'check_in' AND due_kind IS NULL AND status = 'draft'
		ORDER BY id DESC LIMIT 1`, appID)
	return scanDraft(row, DraftInput{Kind: k, AppID: appID, RoundID: roundID, Due: none})
}

// draftFor finds, in tx, the stored draft a save, switch or log of a
// follow-up writes to (R84): the one answering due; else, when due names an
// item no draft answers yet, the draft answering none that the item's
// composer opens (orphan, as Draft finds it). That draft is adopted: it is
// made to answer the item in the same transaction, so the follow-up never
// gets a second row and, logged, resolves the item it was opened from
// (G2-1). A follow-up answering none is found by its kind and round.
func draftFor(ctx context.Context, tx *sql.Tx, appID int64, k Kind, roundID int64, due DueRef) (int64, DraftInput, error) {
	id, saved, err := findDraft(ctx, tx, appID, k, roundID, due)
	if err != nil || id != 0 || due.Kind == DueNone {
		return id, saved, err
	}
	// The due item's own composer: its kind and round (none for a nudge or
	// a check-in).
	oid, adopted, err := orphan(ctx, tx, appID, due.Kind, due.RoundID)
	if err != nil || oid == 0 {
		return id, saved, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE followups SET due_kind = ?, due_round_id = ? WHERE id = ?`,
		nullDue(due), nullRound(due.RoundID), oid); err != nil {
		return 0, DraftInput{}, err
	}
	adopted.Due = due
	return oid, adopted, nil
}

func view(in DraftInput) DraftView {
	m := Message{To: in.To, Subject: in.Subject, Body: in.Body}
	problems := check(in.Subject, in.Body)
	if strings.TrimSpace(in.Subject) == "" {
		problems = append(problems, "Add a subject.")
	}
	return DraftView{
		Kind: in.Kind, AppID: in.AppID, RoundID: in.RoundID, To: in.To, Subject: in.Subject, Body: in.Body, Due: in.Due,
		Model: in.Model, Problems: problems, Warnings: m.Warnings(),
	}
}

// fresh renders kind k's built-in template for a follow-up (R27, R88). A
// round's first interviewer is greeted and, when their address is known,
// is the recipient.
func (s *Service) fresh(ctx context.Context, k Kind, appID, roundID int64, sub subject) DraftInput {
	name := ""
	if s.cfg.Profile != nil {
		if p, err := s.cfg.Profile.Get(ctx); err == nil {
			name = p.FullName
		}
	}
	r := RenderDefault(k, Values{
		Company: sub.company, Role: sub.role, Interviewer: sub.interviewer.Name, DaysSince: sub.daysSince, Name: name,
	})
	to := ""
	if e := strings.TrimSpace(sub.interviewer.Email); recipientRE.MatchString(e) {
		to = e
	}
	return DraftInput{Kind: k, AppID: appID, RoundID: roundID, To: to, Subject: r.Subject, Body: r.Body}
}

// Draft returns the user's saved draft for a follow-up, or a fresh one
// rendered from the default template (R27). Opening a due item finds its
// draft even after the draft was switched to another kind (R84). With no
// draft answering the due item, the stored draft answering none that this
// composer opens is found instead (orphan): one the user started and
// switched to this kind, which can then be reopened after the screen is
// left. It keeps its kind, round and text, and the view names the due item
// it was opened for, so a save, switch or log from here adopts it (G2-1).
// Draft itself stores nothing.
func (s *Service) Draft(ctx context.Context, k Kind, appID, roundID int64) (DraftView, error) {
	sub, err := s.target(ctx, k, appID, roundID)
	if err != nil {
		return DraftView{}, err
	}
	due := dueFor(k, roundID)
	id, saved, err := findDraft(ctx, s.cfg.DB.Reader(), appID, k, roundID, due)
	if err == nil && id == 0 && due.Kind != DueNone {
		id, saved, err = orphan(ctx, s.cfg.DB.Reader(), appID, k, roundID)
		saved.Due = due
	}
	if err != nil {
		return DraftView{}, readErr(err)
	}
	if id != 0 {
		v := view(saved)
		v.Edited = s.edited(ctx, saved)
		return v, nil
	}
	in := s.fresh(ctx, k, appID, roundID, sub)
	in.Due = due
	return view(in), nil
}

// edited reports whether a stored draft's subject or body differs from what
// its own kind's template renders for it now (R84). It errs toward asking:
// a template or a value changed since the draft was stored also counts, and
// so does a draft whose job or round can't be read, so no text is ever
// replaced without asking.
func (s *Service) edited(ctx context.Context, saved DraftInput) bool {
	sub, err := s.target(ctx, saved.Kind, saved.AppID, saved.RoundID)
	if err != nil {
		return true
	}
	r := s.fresh(ctx, saved.Kind, saved.AppID, saved.RoundID, sub)
	return r.Subject != saved.Subject || r.Body != saved.Body
}

func validate(in DraftInput) error {
	switch {
	case utf8.RuneCountInString(in.Subject) > maxSubject:
		return apperr.New(apperr.CodeInvalid, "The subject is too long.")
	case utf8.RuneCountInString(in.Body) > maxBody:
		return apperr.New(apperr.CodeInvalid, "The message is too long.")
	case utf8.RuneCountInString(in.Model) > maxModel:
		return apperr.New(apperr.CodeInvalid, "The model name is too long.")
	}
	if to := strings.TrimSpace(in.To); to != "" && (len(to) > 254 || !recipientRE.MatchString(to)) {
		return apperr.New(apperr.CodeInvalid, "Enter one email address, like name@example.com, or leave it empty.")
	}
	return nil
}

// nullRound stores round 0 as NULL.
func nullRound(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

// nullDue stores "answers none" as a NULL due_kind.
func nullDue(d DueRef) any {
	if d.Kind == DueNone {
		return nil
	}
	return string(d.Kind)
}

// prepare checks an input and works out the due item its draft answers.
func (s *Service) prepare(ctx context.Context, in DraftInput) (DraftInput, error) {
	in.To = strings.TrimSpace(in.To)
	if err := validate(in); err != nil {
		return in, err
	}
	if _, err := s.target(ctx, in.Kind, in.AppID, in.RoundID); err != nil {
		return in, err
	}
	due, err := s.answers(ctx, in)
	if err != nil {
		return in, err
	}
	in.Due = due
	return in, nil
}

// SaveDraft stores the user's edits; one draft per follow-up. The draft
// is stored as the composer shows it: its kind, round, text and the model
// of its last guided rewrite (R87), so Undo restores that model too.
func (s *Service) SaveDraft(ctx context.Context, in DraftInput) (DraftView, error) {
	in, err := s.prepare(ctx, in)
	if err != nil {
		return DraftView{}, err
	}
	now := store.FormatTime(s.cfg.Now())
	err = events.Mutate(ctx, s.cfg.DB, s.cfg.Bus, events.Change(events.EntityFollowup, in.AppID), func(tx *sql.Tx) error {
		id, _, err := draftFor(ctx, tx, in.AppID, in.Kind, in.RoundID, in.Due)
		if err != nil {
			return writeErr(err)
		}
		if id != 0 {
			_, err = tx.ExecContext(ctx, `UPDATE followups SET kind = ?, round_id = ?, recipient = ?, subject = ?, body = ?, model = ?
				WHERE id = ?`, string(in.Kind), nullRound(in.RoundID), in.To, in.Subject, in.Body, in.Model, id)
		} else {
			_, err = tx.ExecContext(ctx, `INSERT INTO followups
				(application_id, round_id, kind, status, recipient, subject, body, created_at, due_kind, due_round_id, model)
				VALUES (?, ?, ?, 'draft', ?, ?, ?, ?, ?, ?, ?)`,
				in.AppID, nullRound(in.RoundID), string(in.Kind), in.To, in.Subject, in.Body, now,
				nullDue(in.Due), nullRound(in.Due.RoundID), in.Model)
		}
		if err != nil {
			return writeErr(err)
		}
		return nil
	})
	if err != nil {
		return DraftView{}, apperr.Public(err)
	}
	return view(in), nil
}

// Switch changes a draft's kind (R84, D90 e): it renders kind k's built-in
// template for the same application, keeping the recipient exactly as the
// user left it, the round (an applied nudge never has one) and the due
// item the draft answers, and saves it over the stored draft. The subject
// and body are always replaced, and the model with them: no model wrote a
// template (R87). Asking first is the composer's job. A
// switch onto another stored draft (only drafts that answer no due item
// can meet) is refused, so no text is lost. The switched draft is found,
// or adopted (draftFor), before that check, so it is never refused as
// taken by itself.
func (s *Service) Switch(ctx context.Context, in DraftInput, k Kind) (DraftView, error) {
	if _, err := s.target(ctx, in.Kind, in.AppID, in.RoundID); err != nil {
		return DraftView{}, err
	}
	due, err := s.answers(ctx, in)
	if err != nil {
		return DraftView{}, err
	}
	round := in.RoundID
	if k == KindAppliedNudge {
		round = 0
	}
	sub, err := s.target(ctx, k, in.AppID, round)
	if err != nil {
		return DraftView{}, err
	}
	out := s.fresh(ctx, k, in.AppID, round, sub)
	out.To, out.Due = strings.TrimSpace(in.To), due
	if err := validate(out); err != nil {
		return DraftView{}, err
	}
	now := store.FormatTime(s.cfg.Now())
	err = events.Mutate(ctx, s.cfg.DB, s.cfg.Bus, events.Change(events.EntityFollowup, in.AppID), func(tx *sql.Tx) error {
		id, _, err := draftFor(ctx, tx, in.AppID, in.Kind, in.RoundID, due)
		if err != nil {
			return writeErr(err)
		}
		taken, _, err := findDraft(ctx, tx, out.AppID, out.Kind, out.RoundID, due)
		if err != nil {
			return writeErr(err)
		}
		if taken != 0 && taken != id {
			return errTaken
		}
		if id != 0 {
			_, err = tx.ExecContext(ctx, `UPDATE followups SET kind = ?, round_id = ?, recipient = ?, subject = ?, body = ?, model = ?
				WHERE id = ?`, string(out.Kind), nullRound(out.RoundID), out.To, out.Subject, out.Body, out.Model, id)
		} else {
			_, err = tx.ExecContext(ctx, `INSERT INTO followups
				(application_id, round_id, kind, status, recipient, subject, body, created_at, due_kind, due_round_id, model)
				VALUES (?, ?, ?, 'draft', ?, ?, ?, ?, ?, ?, ?)`,
				out.AppID, nullRound(out.RoundID), string(out.Kind), out.To, out.Subject, out.Body, now,
				nullDue(due), nullRound(due.RoundID), out.Model)
		}
		if err != nil {
			return writeErr(err)
		}
		return nil
	})
	if err != nil {
		return DraftView{}, apperr.Public(err)
	}
	return view(out), nil
}

// Compose saves the draft and returns its compose link (R29). A draft with
// problems (unfilled placeholders, no subject) is refused, so nothing is
// sent with blanks (R27).
func (s *Service) Compose(ctx context.Context, in DraftInput, c Client, account string) (string, error) {
	v, err := s.SaveDraft(ctx, in)
	if err != nil {
		return "", err
	}
	if len(v.Problems) > 0 {
		return "", apperr.New(apperr.CodeInvalid, v.Problems[0])
	}
	return ComposeURL(c, Message{To: v.To, Subject: v.Subject, Body: v.Body}, account)
}

// Log records the user's answer to "Sent?" (R29): sent or skipped. It
// resolves the stored draft, or records one if there was none, and the
// due item it answers stops being due (R84).
func (s *Service) Log(ctx context.Context, in DraftInput, status string) error {
	if status != StatusSent && status != StatusSkipped {
		return apperr.New(apperr.CodeInvalid, "A follow-up can only be logged as sent or skipped.")
	}
	in, err := s.prepare(ctx, in)
	if err != nil {
		return err
	}
	now := store.FormatTime(s.cfg.Now())
	err = events.Mutate(ctx, s.cfg.DB, s.cfg.Bus, events.Change(events.EntityFollowup, in.AppID), func(tx *sql.Tx) error {
		id, saved, err := draftFor(ctx, tx, in.AppID, in.Kind, in.RoundID, in.Due)
		if err != nil {
			return writeErr(err)
		}
		// Keep what was sent; a skip without text keeps the saved draft as
		// it is, kind, round and model included.
		if in.Subject == "" && in.Body == "" {
			in.Kind, in.RoundID, in.To, in.Subject, in.Body = saved.Kind, saved.RoundID, saved.To, saved.Subject, saved.Body
			in.Model = saved.Model
		}
		if id != 0 {
			_, err = tx.ExecContext(ctx, `UPDATE followups SET status = ?, kind = ?, round_id = ?, recipient = ?, subject = ?, body = ?,
				model = ?, resolved_at = ? WHERE id = ?`, status, string(in.Kind), nullRound(in.RoundID), in.To, in.Subject, in.Body,
				in.Model, now, id)
		} else {
			_, err = tx.ExecContext(ctx, `INSERT INTO followups
				(application_id, round_id, kind, status, recipient, subject, body, created_at, resolved_at, due_kind, due_round_id, model)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				in.AppID, nullRound(in.RoundID), string(in.Kind), status, in.To, in.Subject, in.Body, now, now,
				nullDue(in.Due), nullRound(in.Due.RoundID), in.Model)
		}
		if err != nil {
			return writeErr(err)
		}
		return nil
	})
	return apperr.Public(err)
}
