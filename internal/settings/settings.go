// Package settings holds the user's preferences (R37). They're stored in the
// DB, one JSON value per key, over defaults that live here, so a setting
// added in a later version simply starts at its default.
package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/bot-bbio/legaj/internal/ai/gemini"
	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/store"
)

// Materials is what an application needs before it's Ready (R26). The
// type lives in store, next to the column it describes.
type Materials = store.Materials

// Materials choices.
const (
	MaterialsLetter  = store.MaterialsLetter
	MaterialsAnswers = store.MaterialsAnswers
	MaterialsBoth    = store.MaterialsBoth
)

// Appearance is Settings › Appearance (R76): the brand's light or dark
// mode, or System to follow Windows.
type Appearance string

// Appearance choices.
const (
	AppearanceSystem Appearance = "system"
	AppearanceLight  Appearance = "light"
	AppearanceDark   Appearance = "dark"
)

// Valid reports whether a is one of the choices.
func (a Appearance) Valid() bool {
	switch a {
	case AppearanceSystem, AppearanceLight, AppearanceDark:
		return true
	}
	return false
}

// Settings are the user's preferences. Models holds a list, so compare two
// values with Equal.
type Settings struct {
	// Models is Settings › Models (R67): the user's own order, each model on
	// or off. Empty is Automatic, the default (D65).
	Models []ModelChoice `json:"models"`
	// SkipReview makes Generate, single and bulk, produce PDFs without
	// review (R23); on until the user turns it off (R99, D100).
	SkipReview bool `json:"skipReview"`
	// DefaultMaterials pre-fills each new application's materials choice (R26).
	DefaultMaterials Materials `json:"defaultMaterials"`
	// FollowUpDays is how long after applying a follow-up becomes due (R28).
	FollowUpDays int `json:"followUpDays"`
	// UpdateCheck allows the GitHub release check (R40).
	UpdateCheck bool `json:"updateCheck"`
	// StartWithWindows adds LeGaJ to HKCU\...\Run, so the clipper works
	// right after login (R18, R37).
	StartWithWindows bool `json:"startWithWindows"`
	// Appearance picks the brand's light or dark mode, or follows Windows
	// (R76).
	Appearance Appearance `json:"appearance"`
	// GmailAddress is the Gmail account follow-up drafts open in (R89),
	// set under Send with; empty names none. Only SaveGmailAddress writes
	// it: Save keeps the stored one. omitempty keeps the field optional for
	// the frontend.
	GmailAddress string `json:"gmailAddress,omitempty"`
}

// ModelChoice is one model in Settings › Models' own order (R67).
type ModelChoice struct {
	ID string `json:"id"`
	On bool   `json:"on"`
}

// Equal reports whether two settings values are the same.
func (s Settings) Equal(o Settings) bool {
	return slices.Equal(s.Models, o.Models) && s.SkipReview == o.SkipReview &&
		s.DefaultMaterials == o.DefaultMaterials && s.FollowUpDays == o.FollowUpDays &&
		s.UpdateCheck == o.UpdateCheck && s.StartWithWindows == o.StartWithWindows && s.Appearance == o.Appearance &&
		s.GmailAddress == o.GmailAddress
}

// Defaults are the settings before the user changes anything.
func Defaults() Settings {
	return Settings{
		Models:           []ModelChoice{},
		SkipReview:       true,
		DefaultMaterials: MaterialsLetter,
		FollowUpDays:     7,
		UpdateCheck:      true,
		StartWithWindows: false,
		Appearance:       AppearanceSystem,
	}
}

// Follow-up delay bounds, in days.
const (
	minFollowUpDays = 1
	maxFollowUpDays = 60
)

// maxModels bounds Settings › Models, as the model list itself is bounded.
const maxModels = 50

// validModels: each an eligible model ID (R67), each once.
func validModels(ms []ModelChoice) bool {
	if len(ms) > maxModels {
		return false
	}
	seen := make(map[string]bool, len(ms))
	for _, m := range ms {
		if !gemini.Eligible(m.ID) || seen[m.ID] {
			return false
		}
		seen[m.ID] = true
	}
	return true
}

// Validate checks a settings value before it's saved.
func Validate(s Settings) error {
	switch {
	case !validModels(s.Models):
		return apperr.New(apperr.CodeInvalid, "Choose models from the list, each once.")
	case !s.DefaultMaterials.Valid():
		return apperr.New(apperr.CodeInvalid, "Choose letter, answers, or both as the default materials.")
	case !s.Appearance.Valid():
		return apperr.New(apperr.CodeInvalid, "Choose System, Light or Dark for the appearance.")
	case s.FollowUpDays < minFollowUpDays || s.FollowUpDays > maxFollowUpDays:
		return apperr.New(apperr.CodeInvalid, fmt.Sprintf("Follow-up delay must be between %d and %d days.", minFollowUpDays, maxFollowUpDays))
	}
	return CheckGmailAddress(strings.TrimSpace(s.GmailAddress))
}

// maxGmailAddress is the longest address there can be (RFC 5321).
const maxGmailAddress = 254

// CheckGmailAddress refuses anything but one address for Gmail's account
// selector (R89): exactly one "@" with something on both sides, at most
// 254 characters, no whitespace or control characters. Empty is fine: no
// account. Any domain is: Google Workspace mail is Gmail on a company's
// domain. The caller trims. The link escapes what's left ("&" included).
func CheckGmailAddress(a string) error {
	if a == "" {
		return nil
	}
	at := strings.IndexByte(a, '@')
	blank := func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }
	if strings.Count(a, "@") != 1 || at == 0 || at == len(a)-1 || len(a) > maxGmailAddress || strings.IndexFunc(a, blank) >= 0 {
		return apperr.New(apperr.CodeInvalid, "Enter one email address, like name@gmail.com, or leave it empty.")
	}
	return nil
}

// Autostart controls the HKCU Run entry. Implemented for Windows in
// autostart_windows.go; tests use a fake.
type Autostart interface {
	Enable(command string) error
	Disable() error
	// Current reports the entry's command and whether it exists.
	Current() (command string, enabled bool, err error)
}

// Service reads and writes settings.
type Service struct {
	saveMu    sync.Mutex // one Save at a time: a revert must not undo another save
	db        *store.DB
	bus       *events.Bus
	autostart Autostart
	exe       func() (string, error)
}

// New creates the service. exe returns this program's path (os.Executable).
func New(db *store.DB, bus *events.Bus, autostart Autostart, exe func() (string, error)) *Service {
	return &Service{db: db, bus: bus, autostart: autostart, exe: exe}
}

// Get returns the saved settings over the defaults.
func (s *Service) Get(ctx context.Context) (Settings, error) {
	rows, err := s.db.Reader().QueryContext(ctx, `SELECT key, value FROM settings`)
	if err != nil {
		return Settings{}, readErr(err)
	}
	defer rows.Close()
	stored := map[string]json.RawMessage{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return Settings{}, readErr(err)
		}
		stored[k] = json.RawMessage(v)
	}
	if err := rows.Err(); err != nil {
		return Settings{}, readErr(err)
	}
	// Overlay stored values on the defaults by round-tripping through JSON:
	// unknown keys are ignored, missing keys keep their default.
	out := Defaults()
	merged, err := json.Marshal(stored)
	if err != nil {
		return Settings{}, readErr(err)
	}
	if err := json.Unmarshal(merged, &out); err != nil {
		return Settings{}, readErr(err)
	}
	if out.Models == nil {
		out.Models = []ModelChoice{} // a stored null: Automatic
	}
	return out, nil
}

// Save validates and stores the settings, then applies Start with Windows
// to the registry. If the registry refuses, the previous settings are put
// back and an error returned, so the setting and Windows agree. Saves are
// serialized, so that revert can never undo another save. Emits a settings
// change (R3). The Gmail address is Send with's (SaveGmailAddress): the
// caller's copy may be stale, so Save never writes it, and what it returns
// carries the stored one.
func (s *Service) Save(ctx context.Context, in Settings) (Settings, error) {
	if err := Validate(in); err != nil {
		return Settings{}, err
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	current, err := s.Get(ctx)
	if err != nil {
		return Settings{}, err
	}
	// The DB commits first, then Windows is told. If the registry refuses,
	// the stored settings are put back, so the two never disagree; should
	// even that fail, Reconcile at the next start heals it.
	if err := s.store(ctx, in); err != nil {
		return Settings{}, err
	}
	if in.StartWithWindows != current.StartWithWindows {
		if err := s.applyAutostart(in.StartWithWindows); err != nil {
			if revertErr := s.store(ctx, current); revertErr != nil {
				// Reconcile at the next start re-applies the stored value.
				return Settings{}, errors.Join(err, revertErr)
			}
			return Settings{}, err
		}
	}
	in.GmailAddress = current.GmailAddress // as stored: store never writes it
	return in, nil
}

// store writes every setting but the Gmail address in one transaction and
// emits a change.
func (s *Service) store(ctx context.Context, in Settings) error {
	values, err := toKeyValues(in)
	if err != nil {
		return apperr.Wrap(err, apperr.CodeInternal, apperr.GenericMessage)
	}
	return events.Mutate(ctx, s.db, s.bus, events.Change(events.EntitySettings), func(tx *sql.Tx) error {
		for k, v := range values {
			if err := put(ctx, tx, k, v); err != nil {
				return err
			}
		}
		return nil
	})
}

// put writes one setting.
func put(ctx context.Context, tx *sql.Tx, key string, value json.RawMessage) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO settings(key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, string(value)); err != nil {
		return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't save your settings. Try again.")
	}
	return nil
}

// gmailAddressKey is GmailAddress's stored key, its JSON name.
const gmailAddressKey = "gmailAddress"

// SaveGmailAddress stores the Gmail address alone (R89), for Send with,
// which shows no other setting: one key, written with one settings change,
// so it can't undo a change made elsewhere. "" clears it. It returns the
// address as stored, trimmed.
func (s *Service) SaveGmailAddress(ctx context.Context, address string) (string, error) {
	a := strings.TrimSpace(address)
	if err := CheckGmailAddress(a); err != nil {
		return "", err
	}
	value, err := json.Marshal(a)
	if err != nil {
		return "", apperr.Wrap(err, apperr.CodeInternal, apperr.GenericMessage)
	}
	s.saveMu.Lock() // a Save's revert must not undo this either
	defer s.saveMu.Unlock()
	if err := events.Mutate(ctx, s.db, s.bus, events.Change(events.EntitySettings), func(tx *sql.Tx) error {
		return put(ctx, tx, gmailAddressKey, value)
	}); err != nil {
		return "", err
	}
	return a, nil
}

// Reconcile repairs a mismatch between the saved setting and the HKCU Run
// entry, at startup: it adds a missing entry or removes an unwanted one.
// An existing entry is never rewritten, so starting a second copy of
// LeGaJ (say, a dev build) can't take autostart over.
func (s *Service) Reconcile(ctx context.Context) error {
	cur, err := s.Get(ctx)
	if err != nil {
		return err
	}
	_, enabled, err := s.autostart.Current()
	if err != nil {
		return err
	}
	if enabled == cur.StartWithWindows {
		return nil
	}
	return s.applyAutostart(cur.StartWithWindows)
}

func (s *Service) applyAutostart(on bool) error {
	fail := func(err error) error {
		return apperr.Wrap(err, apperr.CodeStorage, "Windows didn't accept the Start with Windows change.")
	}
	if !on {
		if err := s.autostart.Disable(); err != nil {
			return fail(err)
		}
		return nil
	}
	exe, err := s.exe()
	if err != nil {
		return fail(err)
	}
	if err := s.autostart.Enable(`"` + exe + `"`); err != nil {
		return fail(err)
	}
	return nil
}

// toKeyValues splits a Settings value into its stored JSON keys, less the
// Gmail address, which only SaveGmailAddress stores.
func toKeyValues(in Settings) (map[string]json.RawMessage, error) {
	data, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	var out map[string]json.RawMessage
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	delete(out, gmailAddressKey)
	if len(out) == 0 {
		return nil, errors.New("settings: nothing to store")
	}
	return out, nil
}

func readErr(err error) error {
	return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't read your settings.")
}
