package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/followups"
	"github.com/bot-bbio/legaj/internal/pipeline"
	"github.com/bot-bbio/legaj/internal/profile"
)

// TestR84_FollowupListsAreEmptyNotNull: a draft with nothing to fix and
// nothing to warn about reaches the UI with empty lists, never null, which
// the composer would fail on (G44R2-R1); so does a switched one, and the
// draft says which due item it answers.
func TestR84_FollowupListsAreEmptyNotNull(t *testing.T) {
	app, _, _ := newTestAppWithLaunches(t)
	_, svc, err := app.services()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := svc.Profile.Save(ctx, profile.Profile{FullName: "Ada Lovelace"}); err != nil {
		t.Fatal(err)
	}
	res, err := svc.Pipeline.PasteJob(ctx, pipeline.PasteInput{Company: "Acme", Role: "Dev"})
	if err != nil {
		t.Fatal(err)
	}
	api := &FollowupsAPI{app: app}
	asJSON := func(v followups.DraftView) string {
		t.Helper()
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	empty := func(when, got string) {
		t.Helper()
		if !strings.Contains(got, `"problems":[]`) || !strings.Contains(got, `"warnings":[]`) {
			t.Fatalf("%s: %s, want empty lists", when, got)
		}
	}

	d, err := api.Draft("custom", res.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := asJSON(d)
	empty("a new custom draft", got)
	if !strings.Contains(got, `"due":{"kind":"none","roundId":0}`) {
		t.Fatalf("a custom draft answers no due item: %s", got)
	}
	in := followups.DraftInput{Kind: d.Kind, AppID: d.AppID, RoundID: d.RoundID, To: d.To, Subject: d.Subject, Body: d.Body, Due: d.Due}
	saved, err := api.SaveDraft(in)
	if err != nil {
		t.Fatal(err)
	}
	empty("a saved draft", asJSON(saved))

	sw, err := api.Switch(in, "check_in")
	if err != nil {
		t.Fatal(err)
	}
	got = asJSON(sw)
	empty("a switched draft", got)
	if !strings.Contains(got, `"kind":"check_in"`) {
		t.Fatalf("switched: %s", got)
	}
	if _, err := api.Switch(in, "postcard"); apperr.CodeOf(err) != apperr.CodeInvalid {
		t.Fatalf("a switch to an unknown kind: err = %v, want invalid", err)
	}
}

// TestR89_OpenComposeOpensTheNamedGmailAccount: Open in Gmail names the
// account (R89): the Gmail address setting, else a Gmail profile email.
// Other clients get none. A setting or profile that can't be read counts as
// no account: the draft still opens, as it did before the selector.
func TestR89_OpenComposeOpensTheNamedGmailAccount(t *testing.T) {
	app, _, opened := newTestAppWithLaunches(t)
	_, svc, err := app.services()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := svc.Profile.Save(ctx, profile.Profile{FullName: "Ada Lovelace", Email: "Ada.Lovelace@gmail.com"}); err != nil {
		t.Fatal(err)
	}
	res, err := svc.Pipeline.PasteJob(ctx, pipeline.PasteInput{Company: "Acme", Role: "Dev"})
	if err != nil {
		t.Fatal(err)
	}
	api := &FollowupsAPI{app: app}
	d, err := api.Draft("custom", res.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	in := followups.DraftInput{Kind: d.Kind, AppID: d.AppID, RoundID: d.RoundID, Subject: "Checking in", Body: "Hello,\nThanks.", Due: d.Due}
	const today = "https://mail.google.com/mail/?view=cm&fs=1&su=Checking%20in&body=Hello%2C%0AThanks."
	open := func(when, client, want string) {
		t.Helper()
		before := len(opened.targets)
		if err := api.OpenCompose(in, client); err != nil {
			t.Fatalf("%s: OpenCompose: %v", when, err)
		}
		if len(opened.targets) != before+1 {
			t.Fatalf("%s: %d links opened, want 1", when, len(opened.targets)-before)
		}
		if got := opened.targets[before]; got != want {
			t.Fatalf("%s:\n got %s\nwant %s", when, got, want)
		}
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if err := svc.DB.Tx(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, q, args...)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}

	open("a Gmail profile email", "gmail", "https://mail.google.com/mail/?authuser=Ada.Lovelace%40gmail.com&view=cm&fs=1&su=Checking%20in&body=Hello%2C%0AThanks.")
	settingsAPI := &SettingsAPI{app: app}
	if got, err := settingsAPI.SaveGmailAddress(" ada@acme.com "); err != nil || got != "ada@acme.com" {
		t.Fatalf("SaveGmailAddress = %q %v", got, err)
	}
	open("the setting", "gmail", "https://mail.google.com/mail/?authuser=ada%40acme.com&view=cm&fs=1&su=Checking%20in&body=Hello%2C%0AThanks.")
	open("Outlook", "outlook", "https://outlook.live.com/mail/0/deeplink/compose?subject=Checking%20in&body=Hello%2C%0AThanks.")

	// Settings that can't be read: not the profile's account either, which
	// may not be the one the setting names.
	exec(`UPDATE settings SET value = '42' WHERE key = 'gmailAddress'`)
	if _, err := svc.Settings.Get(ctx); err == nil {
		t.Fatal("the corrupted setting still reads")
	}
	open("unreadable settings", "gmail", today)

	// No setting, and a profile that can't be read.
	if _, err := settingsAPI.SaveGmailAddress(""); err != nil {
		t.Fatal(err)
	}
	exec(`UPDATE profile SET data = '[]' WHERE id = 1`)
	if _, err := svc.Profile.Get(ctx); err == nil {
		t.Fatal("the corrupted profile still reads")
	}
	open("an unreadable profile", "gmail", today)

	// A bad address that reached the database some other way never makes a link.
	exec(`UPDATE settings SET value = '"ada@x@gmail.com"' WHERE key = 'gmailAddress'`)
	before := len(opened.targets)
	if err := api.OpenCompose(in, "gmail"); apperr.CodeOf(err) != apperr.CodeInvalid {
		t.Fatalf("a bad stored address: err = %v, want invalid", err)
	}
	if len(opened.targets) != before {
		t.Fatalf("a bad stored address opened %v", opened.targets[before:])
	}
}

// TestR107_GmailAccountIsTheLinksAccount: the account the open button names
// (R107) is exactly the one Open in Gmail puts in the link (R89), in every
// state the link has: the setting, a Gmail profile email, a profile email
// that isn't Gmail, settings that can't be read and a profile that can't be
// read. A failed read is no account, never an error, as for the link.
func TestR107_GmailAccountIsTheLinksAccount(t *testing.T) {
	app, _, opened := newTestAppWithLaunches(t)
	_, svc, err := app.services()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	saveProfile := func(email string) {
		t.Helper()
		if _, err := svc.Profile.Save(ctx, profile.Profile{FullName: "Ada Lovelace", Email: email}); err != nil {
			t.Fatal(err)
		}
	}
	saveProfile("Ada.Lovelace@gmail.com")
	res, err := svc.Pipeline.PasteJob(ctx, pipeline.PasteInput{Company: "Acme", Role: "Dev"})
	if err != nil {
		t.Fatal(err)
	}
	api := &FollowupsAPI{app: app}
	d, err := api.Draft("custom", res.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	in := followups.DraftInput{Kind: d.Kind, AppID: d.AppID, RoundID: d.RoundID, Subject: "Checking in", Body: "Hello,\nThanks.", Due: d.Due}
	exec := func(q string, args ...any) {
		t.Helper()
		if err := svc.DB.Tx(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, q, args...)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	agree := func(when, want string) {
		t.Helper()
		got, err := api.GmailAccount()
		if err != nil {
			t.Fatalf("%s: GmailAccount: %v", when, err)
		}
		if got != want {
			t.Fatalf("%s: GmailAccount = %q, want %q", when, got, want)
		}
		before := len(opened.targets)
		if err := api.OpenCompose(in, "gmail"); err != nil {
			t.Fatalf("%s: OpenCompose: %v", when, err)
		}
		if len(opened.targets) != before+1 {
			t.Fatalf("%s: %d links opened, want 1", when, len(opened.targets)-before)
		}
		link, err := url.Parse(opened.targets[before])
		if err != nil {
			t.Fatalf("%s: %v", when, err)
		}
		if inLink := link.Query().Get("authuser"); inLink != got {
			t.Fatalf("%s: the button names %q but the link opens %q", when, got, inLink)
		}
	}

	agree("a Gmail profile email", "Ada.Lovelace@gmail.com")
	settingsAPI := &SettingsAPI{app: app}
	if _, err := settingsAPI.SaveGmailAddress("ada.work@gmail.com"); err != nil {
		t.Fatal(err)
	}
	agree("the setting", "ada.work@gmail.com")
	if _, err := settingsAPI.SaveGmailAddress(""); err != nil {
		t.Fatal(err)
	}
	saveProfile("ada@acme.com")
	agree("a profile email that isn't Gmail", "")
	saveProfile("Ada.Lovelace@gmail.com")
	agree("the profile again", "Ada.Lovelace@gmail.com")

	exec(`UPDATE settings SET value = '42' WHERE key = 'gmailAddress'`)
	if _, err := svc.Settings.Get(ctx); err == nil {
		t.Fatal("the corrupted setting still reads")
	}
	agree("unreadable settings", "")

	if _, err := settingsAPI.SaveGmailAddress(""); err != nil {
		t.Fatal(err)
	}
	exec(`UPDATE profile SET data = '[]' WHERE id = 1`)
	if _, err := svc.Profile.Get(ctx); err == nil {
		t.Fatal("the corrupted profile still reads")
	}
	agree("an unreadable profile", "")
}
