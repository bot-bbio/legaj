// Package letters drafts cover letters grounded in the job description and
// the user's profile (R21, D8), and turns approved drafts into PDF letters.
package letters

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/bot-bbio/legaj/internal/ai"
	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/documents"
	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/pdf"
	"github.com/bot-bbio/legaj/internal/profile"
	"github.com/bot-bbio/legaj/internal/store"
)

// Draft is a letter awaiting review: the user edits it, rewrites a
// paragraph or approves it (R22). A new draft is V1's four paragraphs: the
// opening, two body paragraphs and the closing (R91).
type Draft struct {
	// Rev identifies the generation this draft came from: a random number
	// made when the draft is generated and kept through edits. A save must
	// name the current revision, so an edit can never bring back a draft
	// that was approved or replaced meanwhile. (Row IDs can't do this:
	// SQLite reuses a deleted draft's ID for the next one.)
	Rev        int64    `json:"rev"`
	Salutation string   `json:"salutation"`
	Opening    string   `json:"opening"`
	Body       []string `json:"body"`
	Closing    string   `json:"closing"`
	SignOff    string   `json:"signOff"`
	// TooLong means the letter doesn't fit on one page: even LeGaJ's
	// shorter redraft overflowed, or an edit made it longer (R72).
	// Approving it fails until it's shortened.
	TooLong bool `json:"tooLong"`
}

// Config wires the service.
type Config struct {
	DB      *store.DB
	Bus     *events.Bus
	AI      ai.Provider
	Profile *profile.Service
	Model   func(ctx context.Context) string
	Now     func() time.Time
	// Documents writes approved letters as versioned PDFs (R22).
	Documents *documents.Service
	// SkipReview reports the Skip-review setting: Generate then makes the
	// PDF without waiting for review (R23). nil means review is on.
	SkipReview func(ctx context.Context) bool
	// OmitDataLine drops Strict Mandate 4 from letter prompts. Only the
	// letter evaluation's no-mandate-4 arm sets it (R96, D94).
	OmitDataLine bool
}

// Service drafts and stores letters.
type Service struct{ cfg Config }

// NewService creates the service.
func NewService(cfg Config) *Service { return &Service{cfg: cfg} }

// errNotFound is a missing or deleted application.
var errNotFound = apperr.New(apperr.CodeNotFound, "That application no longer exists.")

func (s *Service) loadApp(ctx context.Context, appID int64) (store.Application, error) {
	var a store.Application
	err := s.cfg.DB.Reader().QueryRowContext(ctx, `SELECT id, company, role, location, description FROM applications
		WHERE id = ? AND deleted_at IS NULL`, appID).Scan(&a.ID, &a.Company, &a.Role, &a.Location, &a.Description)
	if errors.Is(err, sql.ErrNoRows) {
		return a, errNotFound
	}
	if err != nil {
		return a, apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't read that application.")
	}
	return a, nil
}

// Draft writes a new draft for an application and saves it as the
// application's current draft. A reply that doesn't split into V1's shape
// or fails a check is retried once with the reason (R21, R91, U7). When no
// draft can be had, the reason is stored on the application until the
// next draft succeeds (R91).
func (s *Service) Draft(ctx context.Context, appID int64) (Draft, error) {
	app, err := s.loadApp(ctx, appID)
	if err != nil {
		return Draft{}, err
	}
	d, err := s.draft(ctx, app)
	if err != nil {
		s.recordFailure(ctx, appID, err)
		return Draft{}, err
	}
	return d, nil
}

func (s *Service) draft(ctx context.Context, app store.Application) (Draft, error) {
	p, err := s.cfg.Profile.Get(ctx)
	if err != nil {
		return Draft{}, err
	}
	if err := profile.CheckReady(p); err != nil {
		return Draft{}, err
	}
	tpl, err := s.Template(ctx)
	if err != nil {
		return Draft{}, err
	}
	rule, err := LoadCompanyRule(ctx, s.cfg.DB, app, p)
	if err != nil {
		return Draft{}, err
	}
	// The focus is worked out once, so a retry and a shorter redraft
	// feature what the first try did (R94).
	focus, err := LoadFocus(ctx, s.cfg.DB, app, p)
	if err != nil {
		return Draft{}, err
	}
	opts := promptOptions{focus: focus, noDataLine: s.cfg.OmitDataLine}
	// The mode and the note steer the user's own template only; the
	// built-in template always gets R90's prompt (R98, D99).
	if tpl.Source == TemplateOwn {
		prefs, err := loadPrefs(ctx, s.cfg.DB)
		if err != nil {
			return Draft{}, err
		}
		opts.strict, opts.note = prefs.Mode == ModeStrict, prefs.Note
	}
	var d Draft
	var model string
	reason := ""
	for attempt := 1; attempt <= 2; attempt++ {
		d, model, reason, err = s.attempt(ctx, app, p, tpl, rule, opts, reason)
		if apperr.CodeOf(err) == apperr.CodeAIInvalidOutput && attempt == 1 {
			// Declined, cut off or empty: worth one more try, and if that
			// fails too, its own message says so.
			reason = "it came back empty or cut off."
			continue
		}
		if err != nil {
			return Draft{}, err
		}
		if reason == "" {
			break
		}
	}
	if reason != "" {
		return Draft{}, apperr.Wrap(errors.New("letter draft rejected twice: "+reason), apperr.CodeAIInvalidOutput,
			"Gemini's letter didn't pass LeGaJ's checks twice: "+reason+" Try generating it again.")
	}
	// A letter that overflows one page is redrafted shorter once; if that
	// one overflows too, fails a check or can't be had, the first is kept
	// and flagged (R72). A cancelled request fails the save just below.
	if d.TooLong = s.overflows(d, p, app); d.TooLong {
		shorter, shorterModel, reason, err := s.attempt(ctx, app, p, tpl, rule, opts, shorterNote(ToPDF(d, p, app, s.cfg.Now())))
		if err == nil && reason == "" {
			d, model = shorter, shorterModel
			d.TooLong = s.overflows(d, p, app)
		}
	}
	rev, err := s.saveDraft(ctx, app.ID, d, model)
	if err != nil {
		return Draft{}, err
	}
	d.Rev = rev
	return d, nil
}

// recordFailure stores why a draft couldn't be had, in the words the user
// is shown (R91). A draft its caller cancelled isn't a failure, and a
// deleted application has nowhere to show one. The draft's own error is
// what the caller reports, so a failure to record this is left alone.
func (s *Service) recordFailure(ctx context.Context, appID int64, err error) {
	if ctx.Err() != nil || apperr.CodeOf(err) == apperr.CodeNotFound {
		return
	}
	_ = events.Mutate(ctx, s.cfg.DB, s.cfg.Bus, events.Change(events.EntityApplication, appID), func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE applications SET letter_failure = ? WHERE id = ? AND deleted_at IS NULL`,
			apperr.UserMessage(err), appID)
		return err
	})
}

// shorterNote is the retry reason for a letter l that overflowed one page.
// The model doesn't see its first answer, so the note says how long the
// printed paragraphs were and sets a target a fifth shorter, which wins
// over the template's length (G3-S1B-2).
func shorterNote(l pdf.Letter) string {
	words := 0
	for _, para := range l.Paragraphs {
		words += len(strings.Fields(para))
	}
	return fmt.Sprintf("it doesn't fit on one page: its four paragraphs came to %d words. "+
		"Write it again so they come to at most %d words, keeping the same structure, even if that's shorter than the TEMPLATE.",
		words, words*4/5)
}

// overflows reports whether the letter needs more than one page (R72). Other rendering problems are left to
// approval, which names them.
func (s *Service) overflows(d Draft, p profile.Profile, app store.Application) bool {
	_, _, err := pdf.Fit(ToPDF(d, p, app, s.cfg.Now()))
	return errors.Is(err, pdf.ErrDoesntFit)
}

// attempt makes one AI call, V1's bare request (R90), and returns the
// split letter with the model that wrote it (R68). A reply that doesn't
// split or fails a check comes back as a reason to retry; an AI error is
// returned as is.
func (s *Service) attempt(ctx context.Context, app store.Application, p profile.Profile, tpl Template, rule CompanyRule, opts promptOptions, retryReason string) (d Draft, model, reason string, err error) {
	opts.retryReason = retryReason
	prompt, err := letterPrompt(app, p, tpl, opts)
	if err != nil {
		return Draft{}, "", "", apperr.Wrap(err, apperr.CodeInternal, apperr.GenericMessage)
	}
	resp, err := s.cfg.AI.Generate(ctx, ai.Request{Model: s.cfg.Model(ctx), Parts: []ai.Part{ai.Text(prompt)}})
	if err != nil {
		return Draft{}, "", "", err
	}
	d, reason = SplitLetter(resp.Text)
	if reason != "" {
		return Draft{}, "", reason, nil
	}
	return d, resp.Model, check(d, app, p, rule), nil
}

// saveDraft stores d, written by model, as the application's only current
// draft.
func (s *Service) saveDraft(ctx context.Context, appID int64, d Draft, model string) (int64, error) {
	rev, err := newRev()
	if err != nil {
		return 0, apperr.Wrap(err, apperr.CodeInternal, apperr.GenericMessage)
	}
	d.Rev = rev
	body, err := json.Marshal(d)
	if err != nil {
		return 0, apperr.Wrap(err, apperr.CodeInternal, apperr.GenericMessage)
	}
	now := store.FormatTime(s.cfg.Now())
	err = events.Mutate(ctx, s.cfg.DB, s.cfg.Bus, events.Change(events.EntityDocument, appID), func(tx *sql.Tx) error {
		var live int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM applications WHERE id = ? AND deleted_at IS NULL`, appID).Scan(&live); err != nil {
			return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't save the draft.")
		}
		if live == 0 {
			return errNotFound // deleted while the draft was being written (R13)
		}
		// A draft clears the reason the last one failed (R91).
		if _, err := tx.ExecContext(ctx, `UPDATE applications SET letter_failure = '' WHERE id = ?`, appID); err != nil {
			return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't save the draft.")
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM documents WHERE application_id = ? AND kind = 'letter' AND status = 'draft'`, appID); err != nil {
			return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't save the draft.")
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO documents (application_id, kind, status, body, created_at, updated_at, model)
			VALUES (?, 'letter', 'draft', ?, ?, ?, ?)`, appID, string(body), now, now, model)
		if err != nil {
			return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't save the draft.")
		}
		return nil
	})
	return rev, err
}

// newRev returns a random revision that survives a round trip through
// JavaScript numbers (at most 2^53 - 1).
func newRev() (int64, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1<<53-1))
	if err != nil {
		return 0, err
	}
	return n.Int64() + 1, nil
}

// effectiveRev is a stored draft's revision; drafts saved before
// revisions existed use their row ID.
func effectiveRev(rowID int64, d Draft) int64 {
	if d.Rev > 0 {
		return d.Rev
	}
	return rowID
}

var errDraftChanged = apperr.New(apperr.CodeConflict,
	"This draft was approved or replaced by a newer one. Reopen the review to see the latest.")

// updateDraft changes the stored draft rev in place: mutate sees the draft
// as stored now, so concurrent edits to other paragraphs survive. If that
// draft was approved or replaced, nothing is written (a conflict).
func (s *Service) updateDraft(ctx context.Context, appID, rev int64, mutate func(*Draft) error) (Draft, error) {
	var out Draft
	err := events.Mutate(ctx, s.cfg.DB, s.cfg.Bus, events.Change(events.EntityDocument, appID), func(tx *sql.Tx) error {
		var rowID int64
		var body string
		err := tx.QueryRowContext(ctx, `SELECT d.id, d.body FROM documents d JOIN applications a ON a.id = d.application_id
			WHERE d.application_id = ? AND d.kind = 'letter' AND d.status = 'draft' AND a.deleted_at IS NULL
			ORDER BY d.id DESC LIMIT 1`, appID).Scan(&rowID, &body)
		if errors.Is(err, sql.ErrNoRows) {
			return errDraftChanged
		}
		if err != nil {
			return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't save the draft.")
		}
		var cur Draft
		if err := json.Unmarshal([]byte(body), &cur); err != nil {
			return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't read the draft.")
		}
		if effectiveRev(rowID, cur) != rev {
			return errDraftChanged
		}
		if err := mutate(&cur); err != nil {
			return err
		}
		cur.Rev = rev // edits keep the generation's revision
		next, err := json.Marshal(cur)
		if err != nil {
			return apperr.Wrap(err, apperr.CodeInternal, apperr.GenericMessage)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE documents SET body = ?, updated_at = ? WHERE id = ?`,
			string(next), store.FormatTime(s.cfg.Now()), rowID); err != nil {
			return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't save the draft.")
		}
		out = cur
		return nil
	})
	if err != nil {
		return Draft{}, apperr.Public(err)
	}
	return out, nil
}

// CurrentDraft returns the application's draft awaiting review.
func (s *Service) CurrentDraft(ctx context.Context, appID int64) (Draft, error) {
	_, d, err := s.currentDraft(ctx, appID)
	return d, err
}

// currentDraft also returns the draft's row ID, so Approve can retire
// exactly the draft it rendered.
func (s *Service) currentDraft(ctx context.Context, appID int64) (int64, Draft, error) {
	var id int64
	var body string
	err := s.cfg.DB.Reader().QueryRowContext(ctx, `SELECT id, body FROM documents
		WHERE application_id = ? AND kind = 'letter' AND status = 'draft' ORDER BY id DESC LIMIT 1`, appID).Scan(&id, &body)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, Draft{}, apperr.New(apperr.CodeNotFound, "There's no draft for this application yet.")
	}
	if err != nil {
		return 0, Draft{}, apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't read the draft.")
	}
	var d Draft
	if err := json.Unmarshal([]byte(body), &d); err != nil {
		return 0, Draft{}, apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't read the draft.")
	}
	d.Rev = effectiveRev(id, d)
	return id, d, nil
}

// ToPDF assembles the letter: the opening, the body and the closing, under
// the greeting; the header and the name below the sign-off come from the
// profile (R72). Under the date go the company and the job's location, never
// "Hiring Team" (R117).
func ToPDF(d Draft, p profile.Profile, app store.Application, date time.Time) pdf.Letter {
	paras := append(append([]string{d.Opening}, d.Body...), d.Closing)
	return pdf.Letter{
		Name:       p.FullName,
		Contact:    joinNonEmpty(" · ", p.Email, p.Phone, p.Location),
		Date:       date.Format("2 January 2006"),
		Recipient:  nonEmpty(app.Company, app.Location),
		Salutation: d.Salutation,
		Paragraphs: paras,
		Closing:    d.SignOff,
		Signature:  p.FullName,
	}
}

func nonEmpty(xs ...string) []string {
	var out []string
	for _, x := range xs {
		if strings.TrimSpace(x) != "" {
			out = append(out, x)
		}
	}
	return out
}

func joinNonEmpty(sep string, xs ...string) string {
	return strings.Join(nonEmpty(xs...), sep)
}
