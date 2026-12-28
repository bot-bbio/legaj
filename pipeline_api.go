package main

import (
	"strings"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/pipeline"
	"github.com/bot-bbio/legaj/internal/resume"
	"github.com/bot-bbio/legaj/internal/store"
)

// PipelineAPI is the Pipeline screen's binding (R12-R17).
type PipelineAPI struct {
	app *App
}

// ApplicationRow is one Pipeline table row. The job description is left
// out to keep the list small; the detail view loads it.
type ApplicationRow struct {
	ID        int64  `json:"id"`
	Company   string `json:"company"`
	Role      string `json:"role"`
	Location  string `json:"location"`
	URL       string `json:"url"`
	Stage     string `json:"stage"`
	Source    string `json:"source"`
	Materials string `json:"materials"` // letter | answers | both ("" = none chosen)
	// LetterVersion is the newest approved letter's version; 0 means none.
	LetterVersion int `json:"letterVersion"`
	// Notes is the notes as one line of at most notesPreview characters,
	// for the Notes column (R46); Details shows them whole.
	Notes string `json:"notes"`
	// DraftWaiting: a letter waits for review (R47's filter).
	DraftWaiting bool `json:"draftWaiting"`
	// LetterFailure is why the last letter draft failed, until it's drafted
	// or dismissed: such a row waits for review too (R91, R99).
	LetterFailure string `json:"letterFailure,omitempty"`
	CreatedAt     string `json:"createdAt"` // RFC 3339, UTC
	AppliedAt     string `json:"appliedAt"` // "" when not applied
}

// notesPreview caps a row's notes: 1,000 rows of 10,000 characters each
// would be 10 MB on every refresh of the table.
const notesPreview = 120

// previewNotes puts the notes on one line and shortens them to notesPreview
// characters, the last an ellipsis.
func previewNotes(notes string) string {
	line := strings.Join(strings.Fields(notes), " ")
	if r := []rune(line); len(r) > notesPreview {
		return string(r[:notesPreview-1]) + "…"
	}
	return line
}

func toRow(a store.Application) ApplicationRow {
	r := ApplicationRow{
		ID: a.ID, Company: a.Company, Role: a.Role, Location: a.Location, URL: a.URL,
		Stage: string(a.Stage), Source: string(a.Source), Materials: string(a.Materials),
		Notes: previewNotes(a.Notes), CreatedAt: apiTime(a.CreatedAt),
	}
	if a.AppliedAt != nil {
		r.AppliedAt = apiTime(*a.AppliedAt)
	}
	return r
}

// SetMaterials sets an application's materials choice (R26). If the new
// choice is already approved, a Lead moves to Ready.
func (p *PipelineAPI) SetMaterials(id int64, materials string) (ApplicationRow, error) {
	_, svc, err := p.app.services()
	if err != nil {
		return ApplicationRow{}, err
	}
	a, err := svc.Pipeline.SetMaterials(p.app.ctx, id, store.Materials(materials))
	if err != nil {
		return ApplicationRow{}, p.app.public("PipelineAPI.SetMaterials", err)
	}
	return toRow(a), nil
}

// PasteJob adds a Lead entered by hand, or names the row that already has
// the same posting (R15).
func (p *PipelineAPI) PasteJob(in pipeline.PasteInput) (pipeline.PasteResult, error) {
	_, svc, err := p.app.services()
	if err != nil {
		return pipeline.PasteResult{}, err
	}
	res, err := svc.Pipeline.PasteJob(p.app.ctx, in)
	return res, p.app.public("PipelineAPI.PasteJob", err)
}

// OpenPosting opens an application's job posting in the browser (R33).
func (p *PipelineAPI) OpenPosting(id int64) error {
	c, svc, err := p.app.services()
	if err != nil {
		return err
	}
	a, err := svc.Pipeline.Get(p.app.ctx, id)
	if err != nil {
		return p.app.public("PipelineAPI.OpenPosting", err)
	}
	if a.URL == "" {
		return apperr.New(apperr.CodeNotFound, "This application has no posting link.")
	}
	return p.app.public("PipelineAPI.OpenPosting", c.Opener.OpenURL(a.URL))
}

// OpenResume opens the resume this application uses: the version it was
// applied with, or the current one before applying (R10).
func (p *PipelineAPI) OpenResume(id int64) error {
	c, svc, err := p.app.services()
	if err != nil {
		return err
	}
	ref, err := svc.Pipeline.ResumeFor(p.app.ctx, id)
	if err != nil {
		return p.app.public("PipelineAPI.OpenResume", err)
	}
	path, err := svc.Resume.Path(resume.FileInfo{StoredPath: ref.StoredPath})
	if err != nil {
		return p.app.public("PipelineAPI.OpenResume", err)
	}
	return p.app.public("PipelineAPI.OpenResume", c.Opener.OpenFile(path))
}

// SetStage moves exactly the given applications to a stage (R12).
func (p *PipelineAPI) SetStage(ids []int64, stage string) (pipeline.StageResult, error) {
	_, svc, err := p.app.services()
	if err != nil {
		return pipeline.StageResult{}, err
	}
	res, err := svc.Pipeline.SetStage(p.app.ctx, ids, store.Stage(stage))
	return res, p.app.public("PipelineAPI.SetStage", err)
}

// DeleteApplications soft-deletes exactly the given applications; the
// result's UndoID undoes it for 10 seconds (R13).
func (p *PipelineAPI) DeleteApplications(ids []int64) (pipeline.DeleteResult, error) {
	_, svc, err := p.app.services()
	if err != nil {
		return pipeline.DeleteResult{}, err
	}
	res, err := svc.Pipeline.Delete(p.app.ctx, ids)
	return res, p.app.public("PipelineAPI.DeleteApplications", err)
}

// UndoDelete restores a delete within its undo window.
func (p *PipelineAPI) UndoDelete(undoID string) (pipeline.UndoResult, error) {
	_, svc, err := p.app.services()
	if err != nil {
		return pipeline.UndoResult{}, err
	}
	res, err := svc.Pipeline.Undo(p.app.ctx, undoID)
	return res, p.app.public("PipelineAPI.UndoDelete", err)
}

// StatsView is Home's numbers (R45), with times as RFC 3339 strings.
type StatsView struct {
	Counts map[string]int `json:"counts"`
	Total  int            `json:"total"`
	// DraftsWaiting counts the live applications' letters awaiting review.
	DraftsWaiting int             `json:"draftsWaiting"`
	Recent        []RecentView    `json:"recent"`
	NextInterview *InterviewBrief `json:"nextInterview"`
}

// RecentView is one recently added application.
type RecentView struct {
	ID        int64  `json:"id"`
	Company   string `json:"company"`
	Role      string `json:"role"`
	Stage     string `json:"stage"`
	CreatedAt string `json:"createdAt"`
}

// InterviewBrief is the next interview round.
type InterviewBrief struct {
	ApplicationID int64  `json:"applicationId"`
	Company       string `json:"company"`
	Role          string `json:"role"`
	StartsAt      string `json:"startsAt"`
	Zone          string `json:"zone"`
	Kind          string `json:"kind"`
}

// PipelineStats returns Home's numbers: a count for every stage, the letters
// waiting for review, the newest 5 and the next interview.
func (p *PipelineAPI) PipelineStats() (StatsView, error) {
	_, svc, err := p.app.services()
	if err != nil {
		return StatsView{}, err
	}
	st, err := svc.Pipeline.Stats(p.app.ctx)
	if err != nil {
		return StatsView{}, p.app.public("PipelineAPI.PipelineStats", err)
	}
	pending, err := svc.Letters.Pending(p.app.ctx)
	if err != nil {
		return StatsView{}, p.app.public("PipelineAPI.PipelineStats", err)
	}
	v := StatsView{Counts: map[string]int{}, Total: st.Total, DraftsWaiting: len(pending), Recent: []RecentView{}}
	for k, n := range st.Counts {
		v.Counts[string(k)] = n
	}
	for _, r := range st.Recent {
		v.Recent = append(v.Recent, RecentView{ID: r.ID, Company: r.Company, Role: r.Role, Stage: string(r.Stage), CreatedAt: apiTime(r.CreatedAt)})
	}
	if n := st.NextInterview; n != nil {
		v.NextInterview = &InterviewBrief{ApplicationID: n.ApplicationID, Company: n.Company, Role: n.Role, StartsAt: apiTime(n.StartsAt), Zone: n.Zone, Kind: n.Kind}
	}
	return v, nil
}

// ListApplications returns every live application, newest first.
func (p *PipelineAPI) ListApplications() ([]ApplicationRow, error) {
	_, svc, err := p.app.services()
	if err != nil {
		return nil, err
	}
	apps, err := svc.Pipeline.List(p.app.ctx)
	if err != nil {
		return nil, p.app.public("PipelineAPI.ListApplications", err)
	}
	letters, err := svc.Documents.Latest(p.app.ctx)
	if err != nil {
		return nil, p.app.public("PipelineAPI.ListApplications", err)
	}
	pending, err := svc.Letters.Pending(p.app.ctx)
	if err != nil {
		return nil, p.app.public("PipelineAPI.ListApplications", err)
	}
	failures, err := svc.Letters.Failures(p.app.ctx)
	if err != nil {
		return nil, p.app.public("PipelineAPI.ListApplications", err)
	}
	waiting := make(map[int64]bool, len(pending))
	for _, d := range pending {
		waiting[d.AppID] = true
	}
	rows := make([]ApplicationRow, len(apps))
	for i, a := range apps {
		rows[i] = toRow(a)
		rows[i].LetterVersion = letters[a.ID].Version
		rows[i].DraftWaiting = waiting[a.ID]
		rows[i].LetterFailure = failures[a.ID]
	}
	return rows, nil
}

// ApplicationDetail is one job for its page: the table row plus the
// description and notes the list leaves out (R51).
type ApplicationDetail struct {
	Row         ApplicationRow `json:"row"`
	Description string         `json:"description"`
	Notes       string         `json:"notes"`
}

func (p *PipelineAPI) detail(id int64, a store.Application) (ApplicationDetail, error) {
	_, svc, err := p.app.services()
	if err != nil {
		return ApplicationDetail{}, err
	}
	letters, err := svc.Documents.Latest(p.app.ctx)
	if err != nil {
		return ApplicationDetail{}, err
	}
	row := toRow(a)
	row.LetterVersion = letters[id].Version
	return ApplicationDetail{Row: row, Description: a.Description, Notes: a.Notes}, nil
}

// GetApplication returns one live application in full.
func (p *PipelineAPI) GetApplication(id int64) (ApplicationDetail, error) {
	_, svc, err := p.app.services()
	if err != nil {
		return ApplicationDetail{}, err
	}
	a, err := svc.Pipeline.Get(p.app.ctx, id)
	if err != nil {
		return ApplicationDetail{}, p.app.public("PipelineAPI.GetApplication", err)
	}
	d, err := p.detail(id, a)
	return d, p.app.public("PipelineAPI.GetApplication", err)
}

// EditView is a saved Details form, or the live row that already has the
// edited link (DuplicateOf, with nothing saved; R15).
type EditView struct {
	Detail      ApplicationDetail `json:"detail"`
	DuplicateOf int64             `json:"duplicateOf"`
}

// UpdateApplication saves the job page's Details form (R51).
func (p *PipelineAPI) UpdateApplication(id int64, edit pipeline.Edit) (EditView, error) {
	_, svc, err := p.app.services()
	if err != nil {
		return EditView{}, err
	}
	res, err := svc.Pipeline.Update(p.app.ctx, id, edit)
	if err != nil {
		return EditView{}, p.app.public("PipelineAPI.UpdateApplication", err)
	}
	if res.DuplicateOf != 0 {
		return EditView{DuplicateOf: res.DuplicateOf}, nil
	}
	d, err := p.detail(id, res.Application)
	return EditView{Detail: d}, p.app.public("PipelineAPI.UpdateApplication", err)
}
