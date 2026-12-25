package followups_test

import (
	"strings"
	"testing"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/followups"
)

func TestR29_GmailOutlookMailtoGolden(t *testing.T) {
	m := followups.Message{
		To:      "grace@example.com",
		Subject: "R&D role — follow-up",
		Body:    "Hi Łukasz,\nThanks & regards",
	}
	golden := map[followups.Client]string{
		followups.Gmail: "https://mail.google.com/mail/?view=cm&fs=1&to=grace%40example.com" +
			"&su=R%26D%20role%20%E2%80%94%20follow-up&body=Hi%20%C5%81ukasz%2C%0AThanks%20%26%20regards",
		followups.OutlookCom: "https://outlook.live.com/mail/0/deeplink/compose?to=grace%40example.com" +
			"&subject=R%26D%20role%20%E2%80%94%20follow-up&body=Hi%20%C5%81ukasz%2C%0AThanks%20%26%20regards",
		followups.Outlook365: "https://outlook.office.com/mail/deeplink/compose?to=grace%40example.com" +
			"&subject=R%26D%20role%20%E2%80%94%20follow-up&body=Hi%20%C5%81ukasz%2C%0AThanks%20%26%20regards",
		// RFC 6068: line breaks are CRLF; the address keeps its "@".
		followups.MailApp: "mailto:grace@example.com" +
			"?subject=R%26D%20role%20%E2%80%94%20follow-up&body=Hi%20%C5%81ukasz%2C%0D%0AThanks%20%26%20regards",
	}
	for c, want := range golden {
		got, err := followups.ComposeURL(c, m, "")
		if err != nil {
			t.Fatalf("%s: %v", c, err)
		}
		if got != want {
			t.Errorf("%s:\n got %s\nwant %s", c, got, want)
		}
	}

	// Web clients can open without a recipient; the mail app needs one.
	if u, err := followups.ComposeURL(followups.Gmail, followups.Message{Subject: "Hi", Body: "x"}, ""); err != nil || strings.Contains(u, "to=") {
		t.Fatalf("Gmail without a recipient: %q %v", u, err)
	}
	if _, err := followups.ComposeURL(followups.MailApp, followups.Message{Subject: "Hi", Body: "x"}, ""); apperr.CodeOf(err) != apperr.CodeInvalid {
		t.Fatalf("mail app without a recipient: err = %v", err)
	}
	for _, bad := range []string{"not-an-email", "a@b.com?bcc=evil@x.com", "a@b.com, c@d.com", "a b@c.com", "<a@b.com>"} {
		if _, err := followups.ComposeURL(followups.Gmail, followups.Message{To: bad, Body: "x"}, ""); apperr.CodeOf(err) != apperr.CodeInvalid {
			t.Errorf("recipient %q accepted: %v", bad, err)
		}
	}
	if _, err := followups.ComposeURL("carrier-pigeon", m, ""); apperr.CodeOf(err) != apperr.CodeInvalid {
		t.Fatalf("unknown client: %v", err)
	}
}

func TestR29_LongBodyWarns(t *testing.T) {
	if w := (followups.Message{Body: strings.Repeat("a", followups.LongBody)}).Warnings(); len(w) != 0 {
		t.Fatalf("2,000 characters warned: %v", w)
	}
	w := (followups.Message{Body: strings.Repeat("ł", followups.LongBody+1)}).Warnings()
	if len(w) != 1 || !strings.Contains(w[0], "2,000") {
		t.Fatalf("2,001 characters: %v", w)
	}
}

func TestR29_TooLongForALinkIsSaidPlainly(t *testing.T) {
	// ~6,000 Polish letters percent-encode to well over the 32 KiB link limit.
	m := followups.Message{Subject: "Hi", Body: strings.Repeat("żółć ", 1500)}
	_, err := followups.ComposeURL(followups.Gmail, m, "")
	if apperr.CodeOf(err) != apperr.CodeInvalid || !strings.Contains(err.Error(), "too long") {
		t.Fatalf("err = %v, want a plain 'too long' message", err)
	}
}

// r89Message is TestR29's message; todayGmail is its Gmail link, which a
// draft with no account keeps byte for byte (R89).
var r89Message = followups.Message{
	To:      "grace@example.com",
	Subject: "R&D role — follow-up",
	Body:    "Hi Łukasz,\nThanks & regards",
}

const (
	gmailTail = "view=cm&fs=1&to=grace%40example.com" +
		"&su=R%26D%20role%20%E2%80%94%20follow-up&body=Hi%20%C5%81ukasz%2C%0AThanks%20%26%20regards"
	todayGmail = "https://mail.google.com/mail/?" + gmailTail
)

func gmailLink(t *testing.T, account string) string {
	t.Helper()
	u, err := followups.ComposeURL(followups.Gmail, r89Message, account)
	if err != nil {
		t.Fatalf("account %q: %v", account, err)
	}
	return u
}

// TestR89_AuthuserFromTheSetting: the Gmail address setting picks the
// account, first in the link, and wins over a Gmail profile email. It may
// be on any domain: Google Workspace mail is Gmail on a company's domain.
func TestR89_AuthuserFromTheSetting(t *testing.T) {
	acct := followups.GmailAccount("ada.lovelace@gmail.com", "ada.other@gmail.com")
	if acct != "ada.lovelace@gmail.com" {
		t.Fatalf("GmailAccount = %q, want the setting over the profile", acct)
	}
	if got, want := gmailLink(t, acct), "https://mail.google.com/mail/?authuser=ada.lovelace%40gmail.com&"+gmailTail; got != want {
		t.Fatalf("\n got %s\nwant %s", got, want)
	}
	if acct := followups.GmailAccount("  ada@acme.co.uk\t", "ada@gmail.com"); acct != "ada@acme.co.uk" {
		t.Fatalf("a Workspace setting: GmailAccount = %q, want it trimmed", acct)
	}
	if got, want := gmailLink(t, "ada@acme.co.uk"), "https://mail.google.com/mail/?authuser=ada%40acme.co.uk&"+gmailTail; got != want {
		t.Fatalf("\n got %s\nwant %s", got, want)
	}
}

// TestR89_AddressIsPercentEncoded: the account is escaped as every other
// field is: "+" is %2B, "." stays, "@" is %40. An "&" passes the setting's
// check, so it must be escaped too, or it would add a parameter.
func TestR89_AddressIsPercentEncoded(t *testing.T) {
	if got, want := gmailLink(t, "ada.l+jobs@gmail.com"), "https://mail.google.com/mail/?authuser=ada.l%2Bjobs%40gmail.com&"+gmailTail; got != want {
		t.Fatalf("\n got %s\nwant %s", got, want)
	}
	got := gmailLink(t, "ada@gmail.com&view=cm&fs=0")
	if want := "https://mail.google.com/mail/?authuser=ada%40gmail.com%26view%3Dcm%26fs%3D0&" + gmailTail; got != want {
		t.Fatalf("an & attempt:\n got %s\nwant %s", got, want)
	}
	if strings.Count(got, "&view=") != 1 || strings.Contains(got, "fs=0") {
		t.Fatalf("an & in the account added a parameter: %s", got)
	}
}

// TestR89_NoAddressNoAuthuser: no setting and no Gmail profile email is
// today's link, byte for byte.
func TestR89_NoAddressNoAuthuser(t *testing.T) {
	for _, setting := range []string{"", "   "} {
		if acct := followups.GmailAccount(setting, ""); acct != "" {
			t.Fatalf("GmailAccount(%q, \"\") = %q", setting, acct)
		}
	}
	if got := gmailLink(t, ""); got != todayGmail {
		t.Fatalf("\n got %s\nwant %s", got, todayGmail)
	}
}

// TestR89_OtherClientsIgnoreTheAccount: only Gmail takes an account; the
// others get the same link with one or without, and never refuse it.
func TestR89_OtherClientsIgnoreTheAccount(t *testing.T) {
	for _, c := range []followups.Client{followups.OutlookCom, followups.Outlook365, followups.MailApp} {
		want, err := followups.ComposeURL(c, r89Message, "")
		if err != nil {
			t.Fatal(err)
		}
		for _, acct := range []string{"ada@gmail.com", "a b@x@y"} {
			got, err := followups.ComposeURL(c, r89Message, acct)
			if err != nil || got != want {
				t.Errorf("%s with account %q: %q %v, want %q", c, acct, got, err, want)
			}
		}
	}
}

// TestR89_FallsBackToAGmailProfileEmail: with no setting, a profile email
// at gmail.com or googlemail.com, in any case, picks the account.
func TestR89_FallsBackToAGmailProfileEmail(t *testing.T) {
	for _, email := range []string{"ada@gmail.com", "Ada.L@GMAIL.COM", "ada@googlemail.com", "ADA@GoogleMail.Com"} {
		if acct := followups.GmailAccount("", email); acct != email {
			t.Errorf("profile %q: GmailAccount = %q", email, acct)
		}
	}
	if acct := followups.GmailAccount(" ", "  ada@gmail.com\n"); acct != "ada@gmail.com" {
		t.Fatalf("GmailAccount = %q, want the profile email trimmed", acct)
	}
	if got, want := gmailLink(t, followups.GmailAccount("", "Ada.L@GMAIL.COM")), "https://mail.google.com/mail/?authuser=Ada.L%40GMAIL.COM&"+gmailTail; got != want {
		t.Fatalf("\n got %s\nwant %s", got, want)
	}
	// A Gmail profile email the setting would refuse is never used.
	for _, email := range []string{"ada lovelace@gmail.com", "ada@x@gmail.com", "@gmail.com"} {
		if acct := followups.GmailAccount("", email); acct != "" {
			t.Errorf("profile %q: GmailAccount = %q, want none", email, acct)
		}
	}
}

// TestR89_NonGmailProfileEmailAddsNoAuthuser: any other profile email
// would send Gmail to its sign-in page (D88), so the link is today's.
func TestR89_NonGmailProfileEmailAddsNoAuthuser(t *testing.T) {
	for _, email := range []string{"ada@acme.com", "ada@notgmail.com", "ada@gmail.com.evil.example", "ada@mail.google.com", "gmail.com"} {
		acct := followups.GmailAccount("", email)
		if acct != "" {
			t.Errorf("profile %q: GmailAccount = %q, want none", email, acct)
		}
		if got := gmailLink(t, acct); got != todayGmail {
			t.Errorf("profile %q:\n got %s\nwant %s", email, got, todayGmail)
		}
	}
}

// TestR89_ComposeURLReChecksTheAccount: an account the setting would
// refuse never reaches a link, however it got to the database.
func TestR89_ComposeURLReChecksTheAccount(t *testing.T) {
	for _, bad := range []string{"ada@x@gmail.com", "ada.gmail.com", "ada @gmail.com", "ada@gmail.com\n&su=x", " ada@gmail.com"} {
		u, err := followups.ComposeURL(followups.Gmail, r89Message, bad)
		if apperr.CodeOf(err) != apperr.CodeInvalid || !strings.Contains(err.Error(), "Enter one email address, like name@gmail.com") {
			t.Errorf("account %q: %q %v, want the setting's refusal", bad, u, err)
		}
	}
}
