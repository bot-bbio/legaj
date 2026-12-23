package main

import (
	"path/filepath"

	"github.com/bot-bbio/legaj/internal/letters"
)

// TemplateUpload is a template made from an uploaded letter (R71).
// Cancelled means the file dialog was closed; Draft is empty then.
type TemplateUpload struct {
	Cancelled bool                  `json:"cancelled"`
	Draft     letters.TemplateDraft `json:"draft"`
}

// LetterTemplate returns the template letters follow: the saved one, or
// the built-in one.
func (l *LettersAPI) LetterTemplate() (letters.Template, error) {
	_, svc, err := l.app.services()
	if err != nil {
		return letters.Template{}, err
	}
	t, err := svc.Letters.Template(l.app.ctx)
	return t, l.app.public("LettersAPI.LetterTemplate", err)
}

// BuiltInLetterTemplate returns LeGaJ's built-in template, without any AI
// call.
func (l *LettersAPI) BuiltInLetterTemplate() letters.Template { return letters.BuiltIn() }

// CheckLetterTemplate lists the lines of a template that break the letter
// rules, so the editor can mark them as the user types. The profile's
// employers, schools and projects may be named, as Save allows.
func (l *LettersAPI) CheckLetterTemplate(text string) ([]letters.TemplateFlag, error) {
	_, svc, err := l.app.services()
	if err != nil {
		return nil, err
	}
	p, err := svc.Profile.Get(l.app.ctx)
	if err != nil {
		return nil, l.app.public("LettersAPI.CheckLetterTemplate", err)
	}
	return letters.CheckTemplate(text, p), nil
}

// TemplateFromLetterText turns a pasted letter into a template for review.
// Nothing is saved, the letter least of all.
func (l *LettersAPI) TemplateFromLetterText(text string) (letters.TemplateDraft, error) {
	_, svc, err := l.app.services()
	if err != nil {
		return letters.TemplateDraft{}, err
	}
	d, err := svc.Letters.TemplateFromText(l.app.ctx, text)
	return d, l.app.public("LettersAPI.TemplateFromLetterText", err)
}

// TemplateFromLetterFile shows the file dialog and turns the chosen letter
// into a template for review. The file is read in Go and never stored.
func (l *LettersAPI) TemplateFromLetterFile() (TemplateUpload, error) {
	cancelled := TemplateUpload{Cancelled: true, Draft: letters.TemplateDraft{Flags: []letters.TemplateFlag{}}}
	_, svc, err := l.app.services()
	if err != nil {
		return TemplateUpload{}, err
	}
	path, err := l.app.pickFile(l.app.ctx, letterDialog)
	if err != nil {
		return TemplateUpload{}, l.app.public("LettersAPI.TemplateFromLetterFile", err)
	}
	if path == "" {
		return cancelled, nil
	}
	data, err := readUpload(path, "That file is too large. Letters up to 10 MB are supported.")
	if err != nil {
		return TemplateUpload{}, l.app.public("LettersAPI.TemplateFromLetterFile", err)
	}
	d, err := svc.Letters.TemplateFromFile(l.app.ctx, filepath.Base(path), data)
	return TemplateUpload{Draft: d}, l.app.public("LettersAPI.TemplateFromLetterFile", err)
}

// SaveLetterTemplate stores the template letters follow, cleaned of the
// profile's contact details; one with flagged lines is refused.
func (l *LettersAPI) SaveLetterTemplate(t letters.Template) (letters.Template, error) {
	_, svc, err := l.app.services()
	if err != nil {
		return letters.Template{}, err
	}
	out, err := svc.Letters.SaveTemplate(l.app.ctx, t)
	return out, l.app.public("LettersAPI.SaveLetterTemplate", err)
}
