package main

import (
	"context"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/onboarding"
	"github.com/bot-bbio/legaj/internal/profile"
	"github.com/bot-bbio/legaj/internal/resume"
)

// OnboardingAPI is the first-run wizard's binding (R7).
type OnboardingAPI struct {
	app *App
}

// ResumeFileView describes a stored resume for the UI.
type ResumeFileView struct {
	ID         int64  `json:"id"`
	FileName   string `json:"fileName"`
	SizeBytes  int64  `json:"sizeBytes"`
	UploadedAt string `json:"uploadedAt"` // RFC 3339, UTC
}

// ResumeImport is the result of choosing and reading a resume.
type ResumeImport struct {
	// Cancelled means the user closed the file dialog.
	Cancelled bool           `json:"cancelled"`
	File      ResumeFileView `json:"file"`
	// Draft is the parsed profile for review; nil when parsing failed.
	Draft *profile.Profile `json:"draft"`
	// Issues lists the fields the read left blank and the entries it left
	// out (R62); empty when the read failed or nothing was left out.
	Issues []resume.Issue `json:"issues"`
	// ParseError is a user-safe reason the parse failed (retry or fill in by hand).
	ParseError string `json:"parseError"`
}

func toFileView(f resume.FileInfo) ResumeFileView {
	return ResumeFileView{ID: f.ID, FileName: f.FileName, SizeBytes: f.SizeBytes, UploadedAt: apiTime(f.UploadedAt)}
}

// fileDialog is what an open-file dialog asks for; Folder asks for a
// folder instead of a file.
type fileDialog struct {
	Title, Filter, Pattern string
	Folder                 bool
}

// documentPattern is every document format LeGaJ reads (R8, R61, R71).
const documentPattern = "*.pdf;*.docx;*.txt;*.md;*.markdown"

var (
	resumeDialog = fileDialog{Title: "Choose your resume", Filter: "Resume (PDF, Word, text or Markdown)", Pattern: documentPattern}
	letterDialog = fileDialog{Title: "Choose a cover letter you wrote", Filter: "Cover letter (PDF, Word, text or Markdown)", Pattern: documentPattern}
	folderDialog = fileDialog{Title: "Choose where LeGaJ saves your documents", Folder: true}
)

// openFileDialog shows Windows' open-file dialog. The file is read in Go,
// so its bytes never cross the JavaScript bridge.
func openFileDialog(ctx context.Context, d fileDialog) (string, error) {
	if d.Folder {
		return runtime.OpenDirectoryDialog(ctx, runtime.OpenDialogOptions{Title: d.Title, CanCreateDirectories: true})
	}
	return runtime.OpenFileDialog(ctx, runtime.OpenDialogOptions{
		Title:   d.Title,
		Filters: []runtime.FileFilter{{DisplayName: d.Filter, Pattern: d.Pattern}},
	})
}

// OnboardingState returns the wizard and checklist state.
func (o *OnboardingAPI) OnboardingState() (onboarding.State, error) {
	_, svc, err := o.app.services()
	if err != nil {
		return onboarding.State{}, err
	}
	st, err := svc.Onboarding.State(o.app.ctx)
	return st, o.app.public("OnboardingAPI.OnboardingState", err)
}

// SaveKey tests and saves a pasted API key.
func (o *OnboardingAPI) SaveKey(key string) (onboarding.KeyResult, error) {
	c, svc, err := o.app.services()
	if err != nil {
		return onboarding.KeyResult{}, err
	}
	res, err := svc.Onboarding.SaveKey(o.app.ctx, key)
	if err == nil {
		c.KeyChanged(o.app.ctx) // the new key's own models (G3-S1A-4)
	}
	return res, o.app.public("OnboardingAPI.SaveKey", err)
}

// UploadResume lets the user pick a resume, stores it unchanged, and parses
// it into a draft for review.
func (o *OnboardingAPI) UploadResume() (ResumeImport, error) {
	_, svc, err := o.app.services()
	if err != nil {
		return ResumeImport{}, err
	}
	info, cancelled, err := o.app.pickAndStoreResume(svc.Resume)
	if err != nil || cancelled {
		return ResumeImport{Cancelled: cancelled, Issues: []resume.Issue{}}, o.app.public("OnboardingAPI.UploadResume", err)
	}
	return o.parse(svc.Resume, info)
}

// ParseResume retries parsing an already stored resume.
func (o *OnboardingAPI) ParseResume(fileID int64) (ResumeImport, error) {
	_, svc, err := o.app.services()
	if err != nil {
		return ResumeImport{}, err
	}
	info, err := svc.Resume.Get(o.app.ctx, fileID)
	if err != nil {
		return ResumeImport{}, o.app.public("OnboardingAPI.ParseResume", err)
	}
	return o.parse(svc.Resume, info)
}

func (o *OnboardingAPI) parse(r *resume.Service, info resume.FileInfo) (ResumeImport, error) {
	out := ResumeImport{File: toFileView(info), Issues: []resume.Issue{}}
	draft, err := r.Parse(o.app.ctx, info.ID)
	if err != nil {
		o.app.log().Warn("resume parse failed", "err", err)
		out.ParseError = apperr.UserMessage(err)
		return out, nil
	}
	out.Draft, out.Issues = &draft.Profile, draft.Issues
	return out, nil
}

// FinishOnboarding records that the wizard was completed or skipped through.
func (o *OnboardingAPI) FinishOnboarding() error {
	_, svc, err := o.app.services()
	if err != nil {
		return err
	}
	return o.app.public("OnboardingAPI.FinishOnboarding", svc.Onboarding.Finish(o.app.ctx))
}

// FillInByHand records that the user chose to fill in the profile by hand,
// which completes the setup's resume step without a read (R65).
func (o *OnboardingAPI) FillInByHand() error {
	_, svc, err := o.app.services()
	if err != nil {
		return err
	}
	return o.app.public("OnboardingAPI.FillInByHand", svc.Onboarding.FillInByHand(o.app.ctx))
}
