package main

import (
	"maps"
	"path/filepath"
	"slices"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/documents"
	"github.com/bot-bbio/legaj/internal/jobs"
	"github.com/bot-bbio/legaj/internal/letters"
	"github.com/bot-bbio/legaj/internal/store"
)

// LettersAPI is the review editor's binding (R21-R23).
type LettersAPI struct {
	app *App
}

// GetDraft returns an application's draft awaiting review.
func (l *LettersAPI) GetDraft(appID int64) (letters.Draft, error) {
	_, svc, err := l.app.services()
	if err != nil {
		return letters.Draft{}, err
	}
	d, err := svc.Letters.CurrentDraft(l.app.ctx, appID)
	return d, l.app.public("LettersAPI.GetDraft", err)
}

// SaveDraft stores the user's edits (including the chosen why paragraph).
func (l *LettersAPI) SaveDraft(appID int64, d letters.Draft) (letters.Draft, error) {
	_, svc, err := l.app.services()
	if err != nil {
		return letters.Draft{}, err
	}
	out, err := svc.Letters.SaveDraft(l.app.ctx, appID, d)
	return out, l.app.public("LettersAPI.SaveDraft", err)
}

// RegenerateParagraph rewrites one paragraph: part is opening, why, body or
// closing; index picks among the why options or body paragraphs.
func (l *LettersAPI) RegenerateParagraph(appID int64, part string, index int) (letters.Draft, error) {
	_, svc, err := l.app.services()
	if err != nil {
		return letters.Draft{}, err
	}
	d, err := svc.Letters.RegenerateParagraph(l.app.ctx, appID, letters.Part(part), index)
	return d, l.app.public("LettersAPI.RegenerateParagraph", err)
}

// ApproveLetter turns the draft into the application's next PDF version.
func (l *LettersAPI) ApproveLetter(appID int64) (documents.Version, error) {
	_, svc, err := l.app.services()
	if err != nil {
		return documents.Version{}, err
	}
	v, err := svc.Letters.Approve(l.app.ctx, appID)
	return v, l.app.public("LettersAPI.ApproveLetter", err)
}

// ReviewItem is one application's letter in progress (R23, R52): a
// generation job that hasn't produced a draft yet, a draft awaiting review,
// or a failure. Its row and its job page's Letter section show it.
type ReviewItem struct {
	AppID   int64  `json:"appId"`
	Company string `json:"company"`
	Role    string `json:"role"`
	Status  string `json:"status"` // queued | running | draft | failed
	Reason  string `json:"reason"` // why the latest job failed; "" otherwise
	Model   string `json:"model"`  // the model that wrote the draft; "" unless a draft
}

// reviewItems merges the session's jobs with the drafts in the DB, one
// item per live application. A queued or running job wins; then a draft
// (carrying the reason if its job failed after drafting, e.g. a Skip-review
// PDF that didn't fit); then the session's failure; then the failure stored
// on the application, which outlives the session (R91, R99). Finished jobs
// with nothing left to review drop out. Items keep the order they first
// appeared in; stored failures come after, by application.
func reviewItems(js []jobs.Job, pending []letters.Pending, failures map[int64]string, live map[int64]store.Application) []ReviewItem {
	latest := map[int64]jobs.Job{}
	var order []int64
	for _, j := range js {
		if _, seen := latest[j.AppID]; !seen {
			order = append(order, j.AppID)
		}
		if prev, ok := latest[j.AppID]; !ok || j.ID > prev.ID {
			latest[j.AppID] = j
		}
	}
	hasDraft := map[int64]bool{}
	model := map[int64]string{}
	for _, p := range pending {
		if !hasDraft[p.AppID] {
			hasDraft[p.AppID] = true
			model[p.AppID] = p.Model
			if _, ok := latest[p.AppID]; !ok {
				order = append(order, p.AppID)
			}
		}
	}
	stored := slices.Sorted(maps.Keys(failures))
	for _, id := range stored {
		if _, ok := latest[id]; !ok && !hasDraft[id] && failures[id] != "" {
			order = append(order, id)
		}
	}
	items := []ReviewItem{}
	for _, id := range order {
		a, ok := live[id]
		if !ok {
			continue // deleted meanwhile
		}
		it := ReviewItem{AppID: id, Company: a.Company, Role: a.Role}
		j, hasJob := latest[id]
		switch {
		case hasJob && (j.Status == jobs.Queued || j.Status == jobs.Running):
			it.Status = string(j.Status)
		case hasDraft[id]:
			it.Status, it.Model = "draft", model[id]
			if hasJob && j.Status == jobs.Failed {
				it.Reason = j.Error
			}
		case hasJob && j.Status == jobs.Failed:
			it.Status, it.Reason = "failed", j.Error
		case failures[id] != "":
			it.Status, it.Reason = "failed", failures[id]
		default:
			continue
		}
		items = append(items, it)
	}
	return items
}

// ReviewQueue lists every live application's letter job or waiting draft:
// the rows and the job page's Letter section follow it (R48, R52).
func (l *LettersAPI) ReviewQueue() ([]ReviewItem, error) {
	_, svc, err := l.app.services()
	if err != nil {
		return nil, err
	}
	pending, err := svc.Letters.Pending(l.app.ctx)
	if err != nil {
		return nil, l.app.public("LettersAPI.ReviewQueue", err)
	}
	apps, err := svc.Pipeline.List(l.app.ctx)
	if err != nil {
		return nil, l.app.public("LettersAPI.ReviewQueue", err)
	}
	failures, err := svc.Letters.Failures(l.app.ctx)
	if err != nil {
		return nil, l.app.public("LettersAPI.ReviewQueue", err)
	}
	live := make(map[int64]store.Application, len(apps))
	for _, a := range apps {
		live[a.ID] = a
	}
	return reviewItems(svc.Jobs.List(), pending, failures, live), nil
}

// GenerateResult names the applications that got a new generation job;
// one that was already queued or running isn't queued twice (U6). Rows
// that don't need a letter are skipped, each with the reason.
type GenerateResult struct {
	Queued  []int64           `json:"queued"`
	Skipped []letters.Failure `json:"skipped"`
}

// maxBatch bounds one bulk request from the UI.
const maxBatch = 1000

// Generate queues letter generation for each application (R23). Drafts are
// made in the background; each row follows its own progress.
func (l *LettersAPI) Generate(appIDs []int64) (GenerateResult, error) {
	_, svc, err := l.app.services()
	if err != nil {
		return GenerateResult{}, err
	}
	if len(appIDs) > maxBatch {
		return GenerateResult{}, apperr.New(apperr.CodeInvalid, "Select at most 1,000 applications at a time.")
	}
	eligible, skipped, err := svc.Letters.Eligible(l.app.ctx, appIDs)
	if err != nil {
		return GenerateResult{}, l.app.public("LettersAPI.Generate", err)
	}
	res := GenerateResult{Queued: []int64{}, Skipped: skipped}
	for _, j := range svc.Jobs.Enqueue(eligible) {
		res.Queued = append(res.Queued, j.AppID)
	}
	return res, nil
}

// Redraft queues a redraft for review of one application (R99): an
// editable draft whatever Skip review says, for a letter already approved.
// The same rows as Generate are eligible.
func (l *LettersAPI) Redraft(appID int64) (GenerateResult, error) {
	_, svc, err := l.app.services()
	if err != nil {
		return GenerateResult{}, err
	}
	eligible, skipped, err := svc.Letters.Eligible(l.app.ctx, []int64{appID})
	if err != nil {
		return GenerateResult{}, l.app.public("LettersAPI.Redraft", err)
	}
	res := GenerateResult{Queued: []int64{}, Skipped: skipped}
	for _, j := range svc.Jobs.EnqueueReview(eligible) {
		res.Queued = append(res.Queued, j.AppID)
	}
	return res, nil
}

// ApproveAll approves every listed application's draft; each succeeds or
// fails on its own (R23).
func (l *LettersAPI) ApproveAll(appIDs []int64) (letters.ApproveAllResult, error) {
	_, svc, err := l.app.services()
	if err != nil {
		return letters.ApproveAllResult{}, err
	}
	if len(appIDs) > maxBatch {
		return letters.ApproveAllResult{}, apperr.New(apperr.CodeInvalid, "Select at most 1,000 applications at a time.")
	}
	res := svc.Letters.ApproveAll(l.app.ctx, appIDs)
	for _, f := range res.Failed {
		l.app.log().Info("approve failed", "op", "LettersAPI.ApproveAll", "app", f.AppID, "reason", f.Reason)
	}
	return res, nil
}

// Dismiss clears an application's failed generation, so its row offers
// Generate letter again.
func (l *LettersAPI) Dismiss(appID int64) error {
	_, svc, err := l.app.services()
	if err != nil {
		return err
	}
	svc.Jobs.Dismiss([]int64{appID})
	return l.app.public("LettersAPI.Dismiss", svc.Letters.ClearFailure(l.app.ctx, appID))
}

// OpenLetter opens an application's newest approved letter in the PDF
// viewer (R22).
func (l *LettersAPI) OpenLetter(appID int64) error {
	c, svc, err := l.app.services()
	if err != nil {
		return err
	}
	path, err := svc.Documents.LatestFor(l.app.ctx, appID)
	if err != nil {
		return l.app.public("LettersAPI.OpenLetter", err)
	}
	return l.app.public("LettersAPI.OpenLetter", c.Opener.OpenFile(path))
}

// ShowLetterFolder opens the folder holding an application's letters in
// File Explorer, ready to attach on an employer's site.
func (l *LettersAPI) ShowLetterFolder(appID int64) error {
	c, svc, err := l.app.services()
	if err != nil {
		return err
	}
	path, err := svc.Documents.LatestFor(l.app.ctx, appID)
	if err != nil {
		return l.app.public("LettersAPI.ShowLetterFolder", err)
	}
	return l.app.public("LettersAPI.ShowLetterFolder", c.Opener.OpenFolder(filepath.Dir(path)))
}

// pdfDialog asks for a letter the user moved or renamed (R55: Locate…).
var pdfDialog = fileDialog{Title: "Find the letter", Filter: "Cover letter (PDF)", Pattern: "*.pdf"}

// LocateResult is Locate…'s outcome; Cancelled means the dialog was
// closed.
type LocateResult struct {
	Cancelled bool                 `json:"cancelled"`
	File      documents.LetterFile `json:"file"`
}

// LetterFile returns an application's newest letter and whether its file
// is still where LeGaJ saved it (R55).
func (l *LettersAPI) LetterFile(appID int64) (documents.LetterFile, error) {
	_, svc, err := l.app.services()
	if err != nil {
		return documents.LetterFile{}, err
	}
	f, err := svc.Documents.LatestFile(l.app.ctx, appID)
	return f, l.app.public("LettersAPI.LetterFile", err)
}

// LocateLetter shows the open-file dialog and points the letter at the PDF
// picked, which must be in the save folder (R55).
func (l *LettersAPI) LocateLetter(appID int64) (LocateResult, error) {
	_, svc, err := l.app.services()
	if err != nil {
		return LocateResult{}, err
	}
	path, err := l.app.pickFile(l.app.ctx, pdfDialog)
	if err != nil {
		return LocateResult{}, l.app.public("LettersAPI.LocateLetter", err)
	}
	if path == "" {
		return LocateResult{Cancelled: true}, nil
	}
	f, err := svc.Documents.Locate(l.app.ctx, appID, path)
	return LocateResult{File: f}, l.app.public("LettersAPI.LocateLetter", err)
}

// RemakeLetter writes the approved letter again, under its name (R55:
// Make it again).
func (l *LettersAPI) RemakeLetter(appID int64) (documents.LetterFile, error) {
	_, svc, err := l.app.services()
	if err != nil {
		return documents.LetterFile{}, err
	}
	f, err := svc.Documents.Remake(l.app.ctx, appID)
	return f, l.app.public("LettersAPI.RemakeLetter", err)
}
