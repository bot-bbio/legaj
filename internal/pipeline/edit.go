package pipeline

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/store"
)

const maxNotes = 10_000

// earliestAdded bounds "Date added": LeGaJ didn't exist before it, and a
// typo like 0026 shouldn't be saved.
var earliestAdded = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

// Edit is the job page's Details form (R51): the fields the user changed,
// saved together on Save. A field left nil keeps its stored value, so a
// form opened before clip enrichment filled the company can't empty it
// (D31), and one that doesn't show the description can't clear it (R16,
// A9). A field sent empty is cleared: the user emptied it.
type Edit struct {
	Company  *string `json:"company,omitempty"`
	Role     *string `json:"role,omitempty"`
	Location *string `json:"location,omitempty"`
	// URL is the posting's link: http(s), or "" for none.
	URL *string `json:"url,omitempty"`
	// CreatedAt is "Date added" as an RFC 3339 instant; "" keeps it. It
	// changes what the app shows, not the stage history's own times.
	CreatedAt   string  `json:"createdAt"`
	Description *string `json:"description,omitempty"`
	Notes       *string `json:"notes,omitempty"`
}

// trimmed trims a sent field in place; nil stays nil.
func trimmed(p *string) *string {
	if p == nil {
		return nil
	}
	v := strings.TrimSpace(*p)
	return &v
}

// sent is a field's value for checking: "" when it wasn't sent.
func sent(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// EditResult is the saved row, or, when the edited link is already
// another live row's, that row's ID and nothing saved (R15).
type EditResult struct {
	Application store.Application `json:"application"`
	DuplicateOf int64             `json:"duplicateOf"`
}

// Update saves the Details form. Text is trimmed, a user-set company
// clears "Needs company" (R19), and clip enrichment, which fills only
// empty fields, never overwrites what the user typed (D31).
func (s *Service) Update(ctx context.Context, id int64, e Edit) (EditResult, error) {
	e.Company, e.Role, e.Location = trimmed(e.Company), trimmed(e.Role), trimmed(e.Location)
	e.URL, e.Notes, e.CreatedAt = trimmed(e.URL), trimmed(e.Notes), strings.TrimSpace(e.CreatedAt)
	if err := checkDetails(sent(e.Company), sent(e.Role), sent(e.Location)); err != nil {
		return EditResult{}, err
	}
	if utf8.RuneCountInString(sent(e.Notes)) > maxNotes {
		return EditResult{}, apperr.New(apperr.CodeInvalid, "Notes can be up to 10,000 characters.")
	}
	if e.Description != nil {
		d := strings.TrimSpace(*e.Description)
		if len(d) > MaxDescription {
			return EditResult{}, apperr.New(apperr.CodeInvalid, "That job description is too long (over 100,000 characters).")
		}
		e.Description = &d
	}
	now := s.cfg.Now()
	var added string
	if e.CreatedAt != "" {
		t, err := time.Parse(time.RFC3339, e.CreatedAt)
		if err != nil || t.Before(earliestAdded) || t.After(now.Add(24*time.Hour)) {
			return EditResult{}, apperr.New(apperr.CodeInvalid, "Pick a date added between 2000 and today.")
		}
		added = store.FormatTime(t)
	}

	var res EditResult
	err := events.Mutate(ctx, s.cfg.DB, s.cfg.Bus, s.changed(id), func(tx *sql.Tx) error {
		var oldURL, oldCanonical string
		err := tx.QueryRowContext(ctx, `SELECT url, canonical_url FROM applications WHERE id = ? AND deleted_at IS NULL`, id).Scan(&oldURL, &oldCanonical)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return storageErr(err)
		}
		// An unchanged link keeps its canonical form: a clipped page's
		// address may be longer than a typed one may (maxClipURL).
		canonical := oldCanonical
		if e.URL != nil && *e.URL != oldURL {
			if canonical, err = CanonicalURL(*e.URL); err != nil {
				return err
			}
		}
		if canonical != "" {
			var other int64
			err := tx.QueryRowContext(ctx, `SELECT id FROM applications WHERE canonical_url = ? AND id <> ? AND deleted_at IS NULL`, canonical, id).Scan(&other)
			if err == nil {
				res.DuplicateOf = other
				return errDuplicate
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return storageErr(err)
			}
		}
		// A field not sent (NULL) keeps its value.
		_, err = tx.ExecContext(ctx, `UPDATE applications SET company = coalesce(?, company), role = coalesce(?, role),
				location = coalesce(?, location), url = coalesce(?, url), canonical_url = ?,
				description = coalesce(?, description), notes = coalesce(?, notes),
				created_at = coalesce(nullif(?, ''), created_at), updated_at = ?
			WHERE id = ?`,
			e.Company, e.Role, e.Location, e.URL, canonical, e.Description, e.Notes, added, store.FormatTime(now), id)
		if err != nil {
			return storageErr(err)
		}
		return nil
	})
	if errors.Is(err, errDuplicate) {
		return EditResult{DuplicateOf: res.DuplicateOf}, nil
	}
	if err != nil {
		return EditResult{}, apperr.Public(err)
	}
	a, err := s.Get(ctx, id)
	if err != nil {
		return EditResult{}, err
	}
	return EditResult{Application: a}, nil
}

// errDuplicate rolls back an edit whose link another row has; Update turns
// it into EditResult.DuplicateOf.
var errDuplicate = errors.New("pipeline: the link is another row's")
