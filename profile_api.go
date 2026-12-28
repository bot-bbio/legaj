package main

import (
	"os"
	"path/filepath"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/profile"
	"github.com/bot-bbio/legaj/internal/resume"
	"github.com/bot-bbio/legaj/internal/settings"
)

// ProfileAPI is the Profile screen's binding (R9, R10).
type ProfileAPI struct {
	app *App
}

// GetProfile returns the saved profile (empty lists, never null).
func (p *ProfileAPI) GetProfile() (profile.Profile, error) {
	_, svc, err := p.app.services()
	if err != nil {
		return profile.Profile{}, err
	}
	out, err := svc.Profile.Get(p.app.ctx)
	return out, p.app.public("ProfileAPI.GetProfile", err)
}

// SaveProfile validates and stores the whole profile, returning what was saved.
func (p *ProfileAPI) SaveProfile(in profile.Profile) (profile.Profile, error) {
	_, svc, err := p.app.services()
	if err != nil {
		return profile.Profile{}, err
	}
	out, err := svc.Profile.Save(p.app.ctx, in)
	if err != nil {
		return profile.Profile{}, p.app.public("ProfileAPI.SaveProfile", err)
	}
	return out, nil
}

// CurrentResume returns the resume new applications will use. ID 0 means
// none has been uploaded yet; that isn't an error.
func (p *ProfileAPI) CurrentResume() (ResumeFileView, error) {
	_, svc, err := p.app.services()
	if err != nil {
		return ResumeFileView{}, err
	}
	info, err := svc.Resume.Current(p.app.ctx)
	if apperr.CodeOf(err) == apperr.CodeNotFound {
		return ResumeFileView{}, nil
	}
	if err != nil {
		return ResumeFileView{}, p.app.public("ProfileAPI.CurrentResume", err)
	}
	return toFileView(info), nil
}

// UploadNewResume stores a new version of the resume (R10). Applications
// already marked Applied keep the version they were sent with. The profile
// is not changed: re-reading it is the wizard's job, with review.
func (p *ProfileAPI) UploadNewResume() (ResumeImport, error) {
	_, svc, err := p.app.services()
	if err != nil {
		return ResumeImport{}, err
	}
	info, cancelled, err := p.app.pickAndStoreResume(svc.Resume)
	if err != nil || cancelled {
		return ResumeImport{Cancelled: cancelled, Issues: []resume.Issue{}}, p.app.public("ProfileAPI.UploadNewResume", err)
	}
	return ResumeImport{File: toFileView(info), Issues: []resume.Issue{}}, nil
}

// OpenCurrentResume opens the current resume in the default viewer (R33).
func (p *ProfileAPI) OpenCurrentResume() error {
	c, svc, err := p.app.services()
	if err != nil {
		return err
	}
	info, err := svc.Resume.Current(p.app.ctx)
	if err != nil {
		return p.app.public("ProfileAPI.OpenCurrentResume", err)
	}
	path, err := svc.Resume.Path(info)
	if err != nil {
		return p.app.public("ProfileAPI.OpenCurrentResume", err)
	}
	return p.app.public("ProfileAPI.OpenCurrentResume", c.Opener.OpenFile(path))
}

// ExportResume builds a PDF resume from the saved profile, not from the
// screen's unsaved edits, into the save folder's Resumes (R104), laid out
// with the saved section groups (R121). It becomes the current resume when
// useAsCurrent or when there is none yet.
func (p *ProfileAPI) ExportResume(useAsCurrent bool) (resume.Exported, error) {
	c, svc, err := p.app.services()
	if err != nil {
		return resume.Exported{}, err
	}
	saved, err := svc.Profile.Get(p.app.ctx)
	if err != nil {
		return resume.Exported{}, p.app.public("ProfileAPI.ExportResume", err)
	}
	layout, err := svc.Settings.ResumeLayout(p.app.ctx)
	if err != nil {
		return resume.Exported{}, p.app.public("ProfileAPI.ExportResume", err)
	}
	folder, chosen, err := svc.SaveFolder.ChosenIn(p.app.ctx, c.DB().Reader())
	if err != nil {
		return resume.Exported{}, p.app.public("ProfileAPI.ExportResume", err)
	}
	if !chosen {
		folder = ""
	}
	out, err := svc.Resume.Export(p.app.ctx, saved, layout, folder, useAsCurrent)
	return out, p.app.public("ProfileAPI.ExportResume", err)
}

// ResumeLayout is Arrange sections (R121): the sections the saved profile
// prints under a heading, and the saved groups among them.
func (p *ProfileAPI) ResumeLayout() (resume.Arrangement, error) {
	_, svc, err := p.app.services()
	if err != nil {
		return resume.Arrangement{}, err
	}
	saved, err := svc.Profile.Get(p.app.ctx)
	if err != nil {
		return resume.Arrangement{}, p.app.public("ProfileAPI.ResumeLayout", err)
	}
	layout, err := svc.Settings.ResumeLayout(p.app.ctx)
	if err != nil {
		return resume.Arrangement{}, p.app.public("ProfileAPI.ResumeLayout", err)
	}
	return resume.Arrange(saved, layout), nil
}

// SaveResumeLayout saves Arrange sections' groups at once (R121), with no
// profile Save, and returns Arrange sections as it now stands.
func (p *ProfileAPI) SaveResumeLayout(l settings.ResumeLayout) (resume.Arrangement, error) {
	_, svc, err := p.app.services()
	if err != nil {
		return resume.Arrangement{}, err
	}
	if _, err := svc.Settings.SaveResumeLayout(p.app.ctx, l); err != nil {
		return resume.Arrangement{}, p.app.public("ProfileAPI.SaveResumeLayout", err)
	}
	return p.ResumeLayout()
}

// pickAndStoreResume shows the file dialog, reads the chosen file in Go
// (its bytes never cross the JavaScript bridge) and stores it unchanged.
func (a *App) pickAndStoreResume(r *resume.Service) (info resume.FileInfo, cancelled bool, err error) {
	path, err := a.pickFile(a.ctx, resumeDialog)
	if err != nil {
		return resume.FileInfo{}, false, err
	}
	if path == "" {
		return resume.FileInfo{}, true, nil
	}
	data, err := readUpload(path, "That file is too large. Resumes up to 10 MB are supported.")
	if err != nil {
		return resume.FileInfo{}, false, err
	}
	info, err = r.Store(a.ctx, filepath.Base(path), data)
	return info, false, err
}

// readUpload reads a file the user picked, refusing one over the upload
// limit before reading it.
func readUpload(path, tooLarge string) ([]byte, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, apperr.Wrap(err, apperr.CodeInvalid, "LeGaJ couldn't open that file.")
	}
	if fi.Size() > resume.MaxFileBytes {
		return nil, apperr.New(apperr.CodeInvalid, tooLarge)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, apperr.Wrap(err, apperr.CodeInvalid, "LeGaJ couldn't open that file.")
	}
	return data, nil
}

// WritingReadiness says whether the profile is enough to write a letter
// or answers from and, if not, why (R66).
type WritingReadiness struct {
	Ready  bool   `json:"ready"`
	Reason string `json:"reason"`
}

// WritingReady checks the saved profile the way letters and answers do
// before any request, so a screen can show the reason with a link to
// Profile first.
func (p *ProfileAPI) WritingReady() (WritingReadiness, error) {
	_, svc, err := p.app.services()
	if err != nil {
		return WritingReadiness{}, err
	}
	saved, err := svc.Profile.Get(p.app.ctx)
	if err != nil {
		return WritingReadiness{}, p.app.public("ProfileAPI.WritingReady", err)
	}
	if err := profile.CheckReady(saved); err != nil {
		return WritingReadiness{Reason: apperr.UserMessage(err)}, nil
	}
	return WritingReadiness{Ready: true}, nil
}
