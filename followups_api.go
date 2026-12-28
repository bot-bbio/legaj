package main

import (
	"github.com/bot-bbio/legaj/internal/core"
	"github.com/bot-bbio/legaj/internal/followups"
)

// FollowupsAPI is the Follow-ups screen's binding (R27-R29).
type FollowupsAPI struct {
	app *App
}

// DueView is a due follow-up, with times as RFC 3339 strings.
type DueView struct {
	Kind        string `json:"kind"`
	AppID       int64  `json:"appId"`
	RoundID     int64  `json:"roundId"`
	Company     string `json:"company"`
	Role        string `json:"role"`
	Interviewer string `json:"interviewer"`
	DueSince    string `json:"dueSince"`
	DaysSince   int    `json:"daysSince"`
}

func toDueView(d followups.DueItem) DueView {
	return DueView{
		Kind: string(d.Kind), AppID: d.AppID, RoundID: d.RoundID, Company: d.Company, Role: d.Role,
		Interviewer: d.Interviewer, DueSince: apiTime(d.DueSince), DaysSince: d.DaysSince,
	}
}

// Due lists the follow-ups due now (R28); the nav badge shows their count.
func (f *FollowupsAPI) Due() ([]DueView, error) {
	_, svc, err := f.app.services()
	if err != nil {
		return nil, err
	}
	items, err := svc.Followups.Due(f.app.ctx)
	if err != nil {
		return nil, f.app.public("FollowupsAPI.Due", err)
	}
	out := make([]DueView, 0, len(items))
	for _, d := range items {
		out = append(out, toDueView(d))
	}
	return out, nil
}

// Draft returns the saved or freshly rendered draft for a follow-up (R27).
func (f *FollowupsAPI) Draft(kind string, appID, roundID int64) (followups.DraftView, error) {
	_, svc, err := f.app.services()
	if err != nil {
		return followups.DraftView{}, err
	}
	d, err := svc.Followups.Draft(f.app.ctx, followups.Kind(kind), appID, roundID)
	return d, f.app.public("FollowupsAPI.Draft", err)
}

// SaveDraft stores the user's edits and re-checks the draft.
func (f *FollowupsAPI) SaveDraft(in followups.DraftInput) (followups.DraftView, error) {
	_, svc, err := f.app.services()
	if err != nil {
		return followups.DraftView{}, err
	}
	d, err := svc.Followups.SaveDraft(f.app.ctx, in)
	return d, f.app.public("FollowupsAPI.SaveDraft", err)
}

// Switch changes a draft's kind (R84): the kind's template for the same
// job, keeping the recipient, the round (a nudge has none) and the due item
// the draft answers. It replaces the subject and body; the composer asks
// "Replace your draft?" first.
func (f *FollowupsAPI) Switch(in followups.DraftInput, kind string) (followups.DraftView, error) {
	_, svc, err := f.app.services()
	if err != nil {
		return followups.DraftView{}, err
	}
	d, err := svc.Followups.Switch(f.app.ctx, in, followups.Kind(kind))
	return d, f.app.public("FollowupsAPI.Switch", err)
}

// Guide rewrites the draft with Gemini the way direction asks ("Guide it",
// R87): in is the draft as the composer shows it, unsaved edits included.
// The rewrite is stored with its model; on any failure the stored draft is
// unchanged and the error says why.
func (f *FollowupsAPI) Guide(in followups.DraftInput, direction string) (followups.DraftView, error) {
	_, svc, err := f.app.services()
	if err != nil {
		return followups.DraftView{}, err
	}
	d, err := svc.Followups.Guide(f.app.ctx, in, direction)
	return d, f.app.public("FollowupsAPI.Guide", err)
}

// OpenCompose saves the draft and opens a compose window in the chosen
// mail client (R29), in Gmail's case in the account the user names (R89).
// Nothing is sent: the user presses Send there.
func (f *FollowupsAPI) OpenCompose(in followups.DraftInput, client string) error {
	c, svc, err := f.app.services()
	if err != nil {
		return err
	}
	link, err := svc.Followups.Compose(f.app.ctx, in, followups.Client(client), f.gmailAccount(c, svc))
	if err != nil {
		return f.app.public("FollowupsAPI.OpenCompose", err)
	}
	return f.app.public("FollowupsAPI.OpenCompose", c.Opener.OpenURL(link))
}

// GmailAccount is the account the open button names (R107): exactly the
// one OpenCompose puts in a Gmail link (R89), "" for none, so the button
// and the link never disagree. A read that fails is no account, as there.
func (f *FollowupsAPI) GmailAccount() (string, error) {
	c, svc, err := f.app.services()
	if err != nil {
		return "", err
	}
	return f.gmailAccount(c, svc), nil
}

// gmailAccount is the account a Gmail draft opens in (R89): the Gmail
// address setting, else a Gmail profile email. A read it needs that fails
// counts as no account, so the draft opens as it did before the selector:
// a follow-up must never fail to open over it.
func (f *FollowupsAPI) gmailAccount(c *core.Core, svc *core.Services) string {
	st, err := svc.Settings.Get(f.app.ctx)
	if err != nil {
		c.Log.Info("settings unreadable; opening Gmail without an account", "err", err)
		return ""
	}
	if st.GmailAddress != "" {
		return followups.GmailAccount(st.GmailAddress, "")
	}
	p, err := svc.Profile.Get(f.app.ctx)
	if err != nil {
		c.Log.Info("profile unreadable; opening Gmail without an account", "err", err)
		return ""
	}
	return followups.GmailAccount("", p.Email)
}

// Log records the answer to "Sent?": sent or skipped (R29).
func (f *FollowupsAPI) Log(in followups.DraftInput, status string) error {
	_, svc, err := f.app.services()
	if err != nil {
		return err
	}
	return f.app.public("FollowupsAPI.Log", svc.Followups.Log(f.app.ctx, in, status))
}
