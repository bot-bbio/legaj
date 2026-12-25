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

// TestR89_SaveSettingsLeavesTheAddressAlone (G-CR6, amends DI-66): only
// Send with writes the Gmail address (SaveGmailAddress). The Settings page
// and Pipeline's switch save {...loaded, change}, a copy that may be stale
// by then, so Save never writes the address, "" or another one alike, and
// returns the one stored; a registry refusal's revert leaves it too. Get
// still returns it.
func TestR89_SaveSettingsLeavesTheAddressAlone(t *testing.T) {
	// The whole-struct checks here and in settings_test.go see the address.
	named := settings.Defaults()
	named.GmailAddress = "ada@gmail.com"
	if named.Equal(settings.Defaults()) {
		t.Fatal("settings with and without a Gmail address compare equal")
	}

	f := newFixture(t)
	// With none stored, Save writes none, whatever it's given.
	for _, a := range []string{"", "stale@gmail.com"} {
		in := settings.Defaults()
		in.GmailAddress = a
		saved, err := f.svc.Save(ctx, in)
		if err != nil || saved.GmailAddress != "" {
			t.Fatalf("Save(%q) = %+v %v, want no address", a, saved, err)
		}
		if keys := f.storedKeys(t); slices.Contains(keys, "gmailAddress") {
			t.Fatalf("Save(%q) stored the address: keys %v", a, keys)
		}
	}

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

	// A stale copy: emptied, or another address. The other fields are saved.
	for i, stale := range []string{"", "work@acme.com", "  other@gmail.com\t"} {
		in, err := f.svc.Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		in.GmailAddress, in.FollowUpDays = stale, 10+i
		saved, err := f.svc.Save(ctx, in)
		if err != nil || saved.GmailAddress != "ada@gmail.com" || saved.FollowUpDays != 10+i {
			t.Fatalf("Save with %q = %+v %v, want the stored address kept", stale, saved, err)
		}
		if s, _ := f.svc.Get(ctx); s.GmailAddress != "ada@gmail.com" || s.FollowUpDays != 10+i {
			t.Fatalf("after Save with %q: %+v, want the stored address kept", stale, s)
		}
	}

	before, err := f.svc.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	f.auto.failNext = errors.New("access denied")
	in := settings.Defaults()
	in.StartWithWindows = true
	in.GmailAddress = "work@acme.com"
	if _, err := f.svc.Save(ctx, in); err == nil {
		t.Fatal("Save succeeded although the registry write failed")
	}
	if s, _ := f.svc.Get(ctx); !s.Equal(before) {
		t.Fatalf("after the registry refused: %+v, want %+v", s, before)
	}
}
