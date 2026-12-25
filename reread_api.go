package main

import (
	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/profile"
	"github.com/bot-bbio/legaj/internal/resume"
)

// ReRead is a new read of the current resume, set against the saved
// profile section by section (R64).
type ReRead struct {
	File ResumeFileView `json:"file"`
	// ParseError is a user-safe reason the read failed; Draft is nil then.
	ParseError string           `json:"parseError"`
	Draft      *profile.Profile `json:"draft"`
	Issues     []resume.Issue   `json:"issues"`
	// Empty means the saved profile has nothing a read fills: the review
	// step opens directly with the draft.
	Empty    bool                     `json:"empty"`
	Sections []profile.SectionCompare `json:"sections"`
}

// ReReadResume reads the current resume again and compares it with the
// saved profile. Nothing is saved.
func (p *ProfileAPI) ReReadResume() (ReRead, error) {
	_, svc, err := p.app.services()
	if err != nil {
		return ReRead{}, err
	}
	ctx := p.app.ctx
	info, err := svc.Resume.Current(ctx)
	if apperr.CodeOf(err) == apperr.CodeNotFound {
		return ReRead{}, p.app.public("ProfileAPI.ReReadResume", apperr.New(apperr.CodeInvalid, "Upload a resume first."))
	}
	if err != nil {
		return ReRead{}, p.app.public("ProfileAPI.ReReadResume", err)
	}
	out := ReRead{File: toFileView(info), Issues: []resume.Issue{}, Sections: []profile.SectionCompare{}}
	draft, err := svc.Resume.Parse(ctx, info.ID)
	if err != nil {
		p.app.log().Warn("resume re-read failed", "err", err)
		out.ParseError = apperr.UserMessage(err)
		return out, nil
	}
	now, err := svc.Profile.Get(ctx)
	if err != nil {
		return ReRead{}, p.app.public("ProfileAPI.ReReadResume", err)
	}
	last, err := svc.Profile.LastRead(ctx)
	if err != nil {
		return ReRead{}, p.app.public("ProfileAPI.ReReadResume", err)
	}
	// A read never sets the target role: it's the user's own words, kept
	// as Merge keeps it, the empty path's draft included (U1).
	draft.Profile.TargetRole = now.TargetRole
	out.Draft, out.Issues = &draft.Profile, draft.Issues
	out.Empty = profile.IsEmpty(now)
	out.Sections = profile.Compare(now, draft.Profile, last)
	return out, nil
}

// Applied is a re-read merged by the user's choices, for the review step:
// the profile as it would be saved and the read's tags it left out (R92).
type Applied struct {
	Profile profile.Profile `json:"profile"`
	Issues  []resume.Issue  `json:"issues"`
}

// ApplyReRead merges a re-read into the saved profile by the user's
// choice per section ("now", "new" or "both"; a section left out keeps
// what is saved) and returns the result for the review step. Nothing is
// saved: Cancel changes nothing.
func (p *ProfileAPI) ApplyReRead(draft profile.Profile, choices map[string]string) (Applied, error) {
	_, svc, err := p.app.services()
	if err != nil {
		return Applied{}, err
	}
	now, err := svc.Profile.Get(p.app.ctx)
	if err != nil {
		return Applied{}, p.app.public("ProfileAPI.ApplyReRead", err)
	}
	picked := make(map[profile.SectionID]profile.Choice, len(choices))
	for id, c := range choices {
		picked[profile.SectionID(id)] = profile.Choice(c)
	}
	out, issues, err := profile.Merge(now, draft, picked)
	if err != nil {
		return Applied{}, p.app.public("ProfileAPI.ApplyReRead", err)
	}
	return Applied{Profile: out, Issues: issues}, nil
}

// SaveReadProfile saves the profile the review step shows after a resume
// read, and records read (the draft as the resume gave it) as the baseline
// that tells later hand edits apart (R64).
func (p *ProfileAPI) SaveReadProfile(in profile.Profile, read profile.Profile) (profile.Profile, error) {
	_, svc, err := p.app.services()
	if err != nil {
		return profile.Profile{}, err
	}
	out, err := svc.Profile.SaveRead(p.app.ctx, in, read)
	if err != nil {
		return profile.Profile{}, p.app.public("ProfileAPI.SaveReadProfile", err)
	}
	return out, nil
}
