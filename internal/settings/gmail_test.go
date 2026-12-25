package settings_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/settings"
)

const gmailRefusal = "Enter one email address, like name@gmail.com, or leave it empty."

// storedKeys lists the settings table's keys, sorted.
func (f *fixture) storedKeys(t *testing.T) []string {
	t.Helper()
	rows, err := f.db.Reader().QueryContext(ctx, `SELECT key FROM settings ORDER BY key`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var keys []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			t.Fatal(err)
		}
		keys = append(keys, k)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return keys
}

// TestR89_BadAddressRefused: the Gmail address is one address or nothing:
// exactly one "@" with something on both sides, at most 254 characters, no
// whitespace or control characters. Both ways of saving it refuse anything
// else with one message, store nothing and emit nothing. An "&" passes
// (the link escapes it: compose_test.go).
func TestR89_BadAddressRefused(t *testing.T) {
	f := newFixture(t)
	long := strings.Repeat("a", 255-len("@gmail.com")) + "@gmail.com"
	bad := map[string]string{
		"two @":            "ada@home@gmail.com",
		"no @":             "ada.gmail.com",
		"nothing before @": "@gmail.com",
		"nothing after @":  "ada@",
		"255 characters":   long,
		"a space":          "ada lovelace@gmail.com",
		"a newline":        "ada\n@gmail.com",
		"a tab":            "ada@gmail\t.com",
		"a control char":   "ada@gmail.com\x00",
		"a no-break space": "ada\u00a0l@gmail.com",
	}
	for name, a := range bad {
		t.Run(name, func(t *testing.T) {
			s := settings.Defaults()
			s.GmailAddress = a
			if err := settings.Validate(s); apperr.CodeOf(err) != apperr.CodeInvalid || err.Error() != gmailRefusal {
				t.Fatalf("Validate: %v, want %q", err, gmailRefusal)
			}
			if _, err := f.svc.Save(ctx, s); apperr.CodeOf(err) != apperr.CodeInvalid || err.Error() != gmailRefusal {
				t.Fatalf("Save: %v, want %q", err, gmailRefusal)
			}
			if got, err := f.svc.SaveGmailAddress(ctx, a); apperr.CodeOf(err) != apperr.CodeInvalid || err.Error() != gmailRefusal || got != "" {
				t.Fatalf("SaveGmailAddress: %q %v, want %q", got, err, gmailRefusal)
			}
		})
	}
	if keys := f.storedKeys(t); len(keys) != 0 {
		t.Fatalf("refused saves stored %v", keys)
	}
	if evs := f.rec.Events(); len(evs) != 0 {
		t.Fatalf("refused saves emitted %+v", evs)
	}

	// The longest address there can be, an "&" and one on any domain are fine.
	for _, ok := range []string{long[1:], "ada@gmail.com&authuser=1", "ada@acme.co.uk", "  ada@gmail.com  "} {
		s := settings.Defaults()
		s.GmailAddress = ok
		if err := settings.Validate(s); err != nil {
			t.Errorf("Validate(%q): %v", ok, err)
		}
		if _, err := f.svc.SaveGmailAddress(ctx, ok); err != nil {
			t.Errorf("SaveGmailAddress(%q): %v", ok, err)
		}
	}
}

// TestR89_SaveGmailAddressStoresOnlyThatKey: Send with saves the address
// alone, trimmed, with one settings change (R3); nothing else is written,
// so it can't undo a change made elsewhere.
func TestR89_SaveGmailAddressStoresOnlyThatKey(t *testing.T) {
	f := newFixture(t)
	got, err := f.svc.SaveGmailAddress(ctx, "  ada.l+jobs@gmail.com \n")
	if err != nil || got != "ada.l+jobs@gmail.com" {
		t.Fatalf("SaveGmailAddress = %q %v, want the trimmed address", got, err)
	}
	if keys := f.storedKeys(t); !slices.Equal(keys, []string{"gmailAddress"}) {
		t.Fatalf("stored keys %v, want only gmailAddress", keys)
	}
	evs := f.rec.Events()
	if len(evs) != 1 || evs[0].Payload.(events.Changed).Entity != events.EntitySettings {
		t.Fatalf("events = %+v, want one settings change", evs)
	}

	// Saved over other settings, it leaves them as they are.
	other := settings.Defaults()
	other.FollowUpDays = 12
	other.Appearance = settings.AppearanceDark
	other.GmailAddress = "ada.l+jobs@gmail.com"
	if _, err := f.svc.Save(ctx, other); err != nil {
		t.Fatal(err)
	}
	if got, err := f.svc.SaveGmailAddress(ctx, "work@acme.com"); err != nil || got != "work@acme.com" {
		t.Fatalf("SaveGmailAddress = %q %v", got, err)
	}
	want := other
	want.GmailAddress = "work@acme.com"
	if s, err := f.svc.Get(ctx); err != nil || !s.Equal(want) {
		t.Fatalf("Get = %+v %v, want %+v", s, err, want)
	}

	// Empty clears it.
	if got, err := f.svc.SaveGmailAddress(ctx, "  "); err != nil || got != "" {
		t.Fatalf("clearing: %q %v", got, err)
	}
	want.GmailAddress = ""
	if s, err := f.svc.Get(ctx); err != nil || !s.Equal(want) {
		t.Fatalf("Get after clearing = %+v %v, want %+v", s, err, want)
	}
}

// TestR89_SaveSettingsRoundTripsTheAddress: the Settings page and
// Pipeline's switch save {...loaded, change}, which carries the address,
// so it's kept; Save trims it; and an explicit "" clears it, as for any
// other field (the field's omitempty doesn't skip it). A registry refusal
// puts it back with the rest.
func TestR89_SaveSettingsRoundTripsTheAddress(t *testing.T) {
	// The whole-struct checks here and in settings_test.go see the address.
	named := settings.Defaults()
	named.GmailAddress = "ada@gmail.com"
	if named.Equal(settings.Defaults()) {
		t.Fatal("settings with and without a Gmail address compare equal")
	}

	f := newFixture(t)
	if _, err := f.svc.SaveGmailAddress(ctx, "ada@gmail.com"); err != nil {
		t.Fatal(err)
	}
	loaded, err := f.svc.Get(ctx)
	if err != nil || loaded.GmailAddress != "ada@gmail.com" {
		t.Fatalf("Get = %+v %v", loaded, err)
	}
	loaded.SkipReview = true
	if _, err := f.svc.Save(ctx, loaded); err != nil {
		t.Fatal(err)
	}
	if s, _ := f.svc.Get(ctx); s.GmailAddress != "ada@gmail.com" || !s.SkipReview {
		t.Fatalf("after Save(loaded): %+v", s)
	}

	in := settings.Defaults()
	in.GmailAddress = "  work@acme.com\t"
	saved, err := f.svc.Save(ctx, in)
	if err != nil || saved.GmailAddress != "work@acme.com" {
		t.Fatalf("Save = %+v %v, want the address trimmed", saved, err)
	}
	if s, _ := f.svc.Get(ctx); s.GmailAddress != "work@acme.com" {
		t.Fatalf("stored %q, want it trimmed", s.GmailAddress)
	}

	if _, err := f.svc.Save(ctx, settings.Defaults()); err != nil {
		t.Fatal(err)
	}
	if s, _ := f.svc.Get(ctx); !s.Equal(settings.Defaults()) {
		t.Fatalf("Save with no address: %+v, want it cleared", s)
	}

	f.auto.failNext = errors.New("access denied")
	in = settings.Defaults()
	in.StartWithWindows = true
	in.GmailAddress = "ada@gmail.com"
	if _, err := f.svc.Save(ctx, in); err == nil {
		t.Fatal("Save succeeded although the registry write failed")
	}
	if s, _ := f.svc.Get(ctx); !s.Equal(settings.Defaults()) {
		t.Fatalf("after the registry refused: %+v, want the address put back to none", s)
	}
}
