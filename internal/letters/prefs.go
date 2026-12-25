package letters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/profile"
	"github.com/bot-bbio/legaj/internal/store"
)

// Prefs are the user's answers to R83's letter-focus questions. They live
// under their own settings key, apart from the template, so saving a
// template never touches them and the built-in template keeps them (plan
// critic SR2-7). Items 69 and 71 add the narrative style, the template
// mode and the note here.
type Prefs struct {
	// Count is how many roles a letter mentions: 1-3, capped at the
	// profile's experiences when it's used.
	Count int `json:"count"`
	// Emphasis names the experiences (by ID) the Default kind features,
	// in order: 1 or 2; none means the current role, or else the most
	// recent (R83, R94).
	Emphasis []string `json:"emphasis"`
	// KeySkills connect the roles: up to 5, each at most 60 characters.
	KeySkills []string `json:"keySkills"`
	// Style is the narrative style: one of Styles (R95).
	Style string `json:"style"`
	// Mode is how closely a letter keeps the user's own template: one of
	// Modes (R98). Note is the user's note for every letter, at most 200
	// characters. Both apply to the user's own template only (D99); they
	// are saved with SaveMode, R83's answers with SavePrefs.
	Mode string `json:"mode"`
	Note string `json:"note"`
}

// The template modes (R98). Loose, the default, is R90's prompt; Strict
// replaces V1's template line.
const (
	ModeLoose  = "loose"
	ModeStrict = "strict"
	MaxNote    = 200
)

// Modes are the modes LeGaJ offers; a saved one it no longer offers reads
// as Loose (R98: a mode that fails live run B is cut).
var Modes = []string{ModeLoose, ModeStrict}

// The narrative styles (R95, D97). Depth, the default, adds no line;
// Growth story and Skills bridge are a Strict Mandate line each, used only
// for a letter they apply to.
const (
	StyleDepth  = "depth"
	StyleGrowth = "growth"
	StyleBridge = "bridge"
)

// Styles are the styles LeGaJ offers, in Letter style's order. A style
// cut after live run B leaves this list, and a saved one then reads as
// Depth (R95).
var Styles = []string{StyleDepth, StyleGrowth, StyleBridge}

// PrefsView is Prefs as Letter style shows them: with whether an
// emphasized role has since been deleted from the profile, and what the
// questions offer (R83).
type PrefsView struct {
	Prefs
	EmphasisGone bool `json:"emphasisGone"`
	// Roles are the profile's experiences, newest first: the roles to
	// emphasize. The first is pre-selected when none is saved.
	Roles []Featured `json:"roles"`
	// Skills are the profile's skills, each once whatever its case, as
	// key-skill picks.
	Skills []string `json:"skills"`
}

// R83's limits.
const (
	DefaultCount = 2
	MaxCount     = 3
	MaxEmphasis  = 2
	MaxKeySkills = 5
	MaxKeySkill  = 60 // characters
	maxIDLength  = 32 // profile.maxIDLen
	// prefsKey is the answers' row in the settings table.
	prefsKey = "letter_prefs"
)

// DefaultPrefs are the answers before the user gives any: two roles, the
// current one featured, no key skills.
func DefaultPrefs() Prefs {
	return Prefs{Count: DefaultCount, Emphasis: []string{}, KeySkills: []string{}, Style: StyleDepth, Mode: ModeLoose}
}

// Prefs returns the saved answers, or the defaults when none are saved or
// the saved ones can't be read.
func (s *Service) Prefs(ctx context.Context) (Prefs, error) {
	return loadPrefs(ctx, s.cfg.DB)
}

func loadPrefs(ctx context.Context, db *store.DB) (Prefs, error) {
	return readPrefs(ctx, db.Reader())
}

// rowQuerier is a database or a transaction.
type rowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func readPrefs(ctx context.Context, q rowQuerier) (Prefs, error) {
	var raw string
	err := q.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, prefsKey).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return DefaultPrefs(), nil
	}
	if err != nil {
		return Prefs{}, apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't read your letter style.")
	}
	var p Prefs
	if json.Unmarshal([]byte(raw), &p) != nil {
		return DefaultPrefs(), nil
	}
	if !slices.Contains(Styles, p.Style) {
		p.Style = StyleDepth // no longer offered, or saved before styles
	}
	if !slices.Contains(Modes, p.Mode) {
		p.Mode = ModeLoose // no longer offered, or saved before modes
	}
	clean, err := cleanPrefs(p)
	if err != nil {
		return DefaultPrefs(), nil // damaged: the defaults
	}
	return clean, nil
}

// PrefsView returns the saved answers with whether an emphasized role is
// gone from the profile.
func (s *Service) PrefsView(ctx context.Context) (PrefsView, error) {
	p, err := s.Prefs(ctx)
	if err != nil {
		return PrefsView{}, err
	}
	prof, err := s.cfg.Profile.Get(ctx)
	if err != nil {
		return PrefsView{}, err
	}
	v := PrefsView{Prefs: p, EmphasisGone: emphasisGone(prof, p.Emphasis), Roles: []Featured{}, Skills: []string{}}
	for _, i := range profile.NewestFirst(prof.Experiences) {
		v.Roles = append(v.Roles, experienceFeatured(prof.Experiences[i]))
	}
	seen := map[string]bool{}
	for _, g := range prof.Skills {
		for _, s := range g.Items {
			s = profile.CleanTag(s)
			if k := strings.ToLower(s); s != "" && !seen[k] && utf8.RuneCountInString(s) <= MaxKeySkill {
				seen[k] = true
				v.Skills = append(v.Skills, s)
			}
		}
	}
	return v, nil
}

// SavePrefs checks, cleans and stores R83's answers (and R95's style),
// keeping the saved mode and note. They apply to the next draft at once,
// bulk drafts included (R83, R3).
func (s *Service) SavePrefs(ctx context.Context, in Prefs) (Prefs, error) {
	return s.updatePrefs(ctx, func(stored Prefs) Prefs {
		in.Mode, in.Note = stored.Mode, stored.Note
		return in
	})
}

// SaveMode checks and stores the template mode and the note (R98), keeping
// R83's answers. They apply to the next draft at once, bulk included.
func (s *Service) SaveMode(ctx context.Context, mode, note string) (Prefs, error) {
	return s.updatePrefs(ctx, func(stored Prefs) Prefs {
		stored.Mode, stored.Note = mode, note
		return stored
	})
}

// updatePrefs reads the saved answers, changes them, checks and stores the
// result, all in one transaction, so a save of R83's answers and one of
// the mode never undo each other.
func (s *Service) updatePrefs(ctx context.Context, change func(Prefs) Prefs) (Prefs, error) {
	var out Prefs
	err := events.Mutate(ctx, s.cfg.DB, s.cfg.Bus, events.Change(events.EntitySettings), func(tx *sql.Tx) error {
		stored, err := readPrefs(ctx, tx)
		if err != nil {
			return err
		}
		if out, err = cleanPrefs(change(stored)); err != nil {
			return err
		}
		value, err := json.Marshal(out)
		if err != nil {
			return apperr.Wrap(err, apperr.CodeInternal, apperr.GenericMessage)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO settings(key, value) VALUES (?, ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value`, prefsKey, string(value)); err != nil {
			return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't save your letter style. Try again.")
		}
		return nil
	})
	if err != nil {
		return Prefs{}, apperr.Public(err)
	}
	return out, nil
}

func invalidPrefs(format string, args ...any) error {
	return apperr.New(apperr.CodeInvalid, fmt.Sprintf(format, args...))
}

// cleanPrefs trims the answers, drops blanks and repeats, and refuses any
// out of R83's limits.
func cleanPrefs(in Prefs) (Prefs, error) {
	if in.Count < 1 || in.Count > MaxCount {
		return Prefs{}, invalidPrefs("Choose 1, 2 or 3 roles to mention.")
	}
	out := Prefs{Count: in.Count, Emphasis: []string{}, KeySkills: []string{}, Style: in.Style, Mode: in.Mode, Note: strings.TrimSpace(in.Note)}
	if out.Mode == "" {
		out.Mode = ModeLoose
	}
	if !slices.Contains(Modes, out.Mode) {
		return Prefs{}, invalidPrefs("Choose Loose or Strict.")
	}
	if utf8.RuneCountInString(out.Note) > MaxNote {
		return Prefs{}, invalidPrefs("A note has at most %d characters.", MaxNote)
	}
	if out.Style == "" {
		out.Style = StyleDepth
	}
	if !slices.Contains(Styles, out.Style) {
		return Prefs{}, invalidPrefs("Choose one of the narrative styles.")
	}
	seen := map[string]bool{}
	for _, id := range in.Emphasis {
		if id = strings.TrimSpace(id); id == "" || seen[id] {
			continue
		}
		if len(id) > maxIDLength {
			return Prefs{}, invalidPrefs("That role isn't in your profile.")
		}
		seen[id] = true
		out.Emphasis = append(out.Emphasis, id)
	}
	if len(out.Emphasis) > MaxEmphasis {
		return Prefs{}, invalidPrefs("Emphasize one or two roles.")
	}
	seen = map[string]bool{}
	for _, skill := range in.KeySkills {
		skill = profile.CleanTag(skill) // trimmed, spacing collapsed
		if k := strings.ToLower(skill); skill != "" && !seen[k] {
			if utf8.RuneCountInString(skill) > MaxKeySkill {
				return Prefs{}, invalidPrefs("A key skill has at most %d characters.", MaxKeySkill)
			}
			seen[k] = true
			out.KeySkills = append(out.KeySkills, skill)
		}
	}
	if len(out.KeySkills) > MaxKeySkills {
		return Prefs{}, invalidPrefs("Pick up to %d key skills.", MaxKeySkills)
	}
	return out, nil
}

// emphasisGone reports whether any emphasized role is no longer one of the
// profile's experiences.
func emphasisGone(p profile.Profile, emphasis []string) bool {
	for _, id := range emphasis {
		if experienceIndex(p, id) < 0 {
			return true
		}
	}
	return false
}

func experienceIndex(p profile.Profile, id string) int {
	for i, e := range p.Experiences {
		if e.ID == id {
			return i
		}
	}
	return -1
}
