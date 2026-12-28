package resume

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/files"
	"github.com/bot-bbio/legaj/internal/pdf"
	"github.com/bot-bbio/legaj/internal/profile"
	"github.com/bot-bbio/legaj/internal/savefolder"
)

// Exported is a resume built from the profile and saved (R104).
type Exported struct {
	Path    string `json:"path"`    // the PDF in the save folder's Resumes
	Current bool   `json:"current"` // it became the current resume (R10)
}

// Export builds a PDF resume from the profile, with no AI, and saves it in
// saveFolder's Resumes as "<name> - Resume.pdf", never over a file (R55).
// It becomes the current resume when useAsCurrent, or when there is none;
// otherwise it's a file in Resumes only. saveFolder is "" when none is
// chosen: then, as without a name, nothing is made.
func (s *Service) Export(ctx context.Context, p profile.Profile, saveFolder string, useAsCurrent bool) (Exported, error) {
	name := oneLine(p.FullName)
	if name == "" {
		return Exported{}, apperr.New(apperr.CodeInvalid, "Add your name first.")
	}
	if saveFolder == "" {
		return Exported{}, apperr.New(apperr.CodeInvalid, "Choose a save folder first.")
	}
	data, err := pdf.RenderResume(layoutOf(p))
	if err != nil {
		return Exported{}, err
	}
	fileName := files.SafeName(name + " - Resume.pdf")

	_, err = s.Current(ctx)
	none := apperr.CodeOf(err) == apperr.CodeNotFound
	if err != nil && !none {
		return Exported{}, err
	}
	if useAsCurrent || none {
		return s.exportAsCurrent(ctx, fileName, data, saveFolder)
	}
	if err := os.MkdirAll(filepath.Join(saveFolder, savefolder.Resumes), 0o700); err != nil {
		return Exported{}, apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't create its folders there.")
	}
	rel, err := files.FreeName(saveFolder, filepath.Join(savefolder.Resumes, fileName), func(dst string) error {
		return files.WriteNew(dst, data)
	})
	if err != nil {
		return Exported{}, apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't save the resume in your Resumes folder.")
	}
	return Exported{Path: filepath.Join(saveFolder, rel)}, nil
}

// exportAsCurrent stores the PDF as an upload is stored; the save folder's
// hook then files the old copy in Old Docs and copies this one into
// Resumes (R55), which is where the user finds it.
func (s *Service) exportAsCurrent(ctx context.Context, fileName string, data []byte, saveFolder string) (Exported, error) {
	info, err := s.Store(ctx, fileName, data)
	if err != nil {
		return Exported{}, err
	}
	var saved sql.NullString
	if err := s.cfg.DB.Reader().QueryRowContext(ctx, `SELECT saved_path FROM resume_files WHERE id = ?`, info.ID).Scan(&saved); err != nil {
		return Exported{}, apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't read your resume's record.")
	}
	dir, _, _ := strings.Cut(filepath.Clean(saved.String), string(filepath.Separator))
	if !saved.Valid || !filepath.IsLocal(saved.String) || !strings.EqualFold(dir, savefolder.Resumes) {
		return Exported{}, apperr.New(apperr.CodeStorage,
			"Your new resume is now the current one, but LeGaJ couldn't copy it into your Resumes folder. If a file there is open in another program, close it and choose the save folder again.")
	}
	return Exported{Path: filepath.Join(saveFolder, saved.String), Current: true}, nil
}

// layoutOf sets the profile out as the reference resume is (PLAN item 82):
// the header, a summary, experience, education and research, projects,
// skills, then the extra sections. Empty parts are left out. The headline
// and the target role are for LeGaJ, and tags (R92) are for sorting: none
// of them print.
func layoutOf(p profile.Profile) pdf.Resume {
	out := pdf.Resume{Name: oneLine(p.FullName), Contact: contactItems(p)}
	add := func(title string, entries []pdf.ResumeEntry) {
		if len(entries) > 0 {
			out.Sections = append(out.Sections, pdf.ResumeSection{Title: title, Entries: entries})
		}
	}
	if summary := oneLine(p.Summary); summary != "" {
		add("Summary", []pdf.ResumeEntry{{Lines: []pdf.ResumeLine{text(run(summary, pdf.FaceRegular))}}})
	}
	add("Professional Experience", experience(p.Experiences))

	schools, studies := education(p.Education), research(p.Research)
	switch {
	case len(schools) > 0 && len(studies) > 0:
		studies[0].Lines = append([]pdf.ResumeLine{{Kind: pdf.LineSub, Runs: []pdf.Run{run("Research", pdf.FaceBold)}}}, studies[0].Lines...)
		add("Education and Research", append(schools, studies...))
	case len(schools) > 0:
		add("Education", schools)
	default:
		add("Research", studies)
	}
	add("Projects", projects(p.Projects))
	add("Skills", skills(p.Skills))
	for _, sec := range p.Sections {
		var items []pdf.ResumeEntry
		for _, item := range sec.Items {
			if item = oneLine(item); item != "" {
				items = append(items, pdf.ResumeEntry{Lines: []pdf.ResumeLine{bullet(item)}})
			}
		}
		title := oneLine(sec.Title)
		if title == "" {
			title = "Additional"
		}
		add(title, items)
	}
	return out
}

func experience(jobs []profile.Experience) []pdf.ResumeEntry {
	var out []pdf.ResumeEntry
	for _, j := range jobs {
		var e pdf.ResumeEntry
		if company, place := oneLine(j.Company), oneLine(j.Location); company != "" || place != "" {
			e.Lines = append(e.Lines, split(run(company, pdf.FaceBold), run(place, pdf.FaceBold)))
		}
		if title, dates := oneLine(j.Title), dateRange(j.Start, j.End, j.Current); title != "" || dates != "" {
			e.Lines = append(e.Lines, split(run(title, pdf.FaceItalic), run(dates, pdf.FaceItalic)))
		}
		e.Lines = append(e.Lines, bullets(j.Bullets)...)
		if len(e.Lines) > 0 {
			out = append(out, e)
		}
	}
	return out
}

func education(schools []profile.Education) []pdf.ResumeEntry {
	var out []pdf.ResumeEntry
	for _, s := range schools {
		var e pdf.ResumeEntry
		school := oneLine(s.School)
		if place := oneLine(s.Location); place != "" {
			school = strings.TrimPrefix(school+", "+place, ", ")
		}
		// Education shows when it ended, or when it began if it hasn't.
		when := s.End
		if when.IsZero() {
			when = s.Start
		}
		if date := monthYear(when); school != "" || date != "" {
			e.Lines = append(e.Lines, split(run(school, pdf.FaceBold), run(date, pdf.FaceItalic)))
		}
		var degree []pdf.Run
		for _, part := range []string{oneLine(s.Degree), oneLine(s.Field)} {
			if part == "" {
				continue
			}
			if len(degree) > 0 {
				degree = append(degree, run(", ", pdf.FaceRegular))
			}
			degree = append(degree, run(part, pdf.FaceItalic))
		}
		if gpa := oneLine(s.GPA); gpa != "" {
			sep := ""
			if len(degree) > 0 {
				sep = ", "
			}
			degree = append(degree, run(sep+"GPA: "+gpa, pdf.FaceRegular))
		}
		if len(degree) > 0 {
			e.Lines = append(e.Lines, pdf.ResumeLine{Kind: pdf.LineText, Runs: degree})
		}
		if details := oneLine(s.Details); details != "" {
			e.Lines = append(e.Lines, text(run(details, pdf.FaceRegular)))
		}
		if len(e.Lines) > 0 {
			out = append(out, e)
		}
	}
	return out
}

// research is set as citations: a bold name, then what it was.
func research(studies []profile.Project) []pdf.ResumeEntry {
	var out []pdf.ResumeEntry
	for _, r := range studies {
		var e pdf.ResumeEntry
		var cite []pdf.Run
		if name := oneLine(r.Name); name != "" {
			cite = append(cite, run(name, pdf.FaceBold))
		}
		for _, part := range []string{oneLine(r.Description), bareLink(r.Link)} {
			if part == "" {
				continue
			}
			if len(cite) > 0 {
				part = " " + part
			}
			cite = append(cite, run(part, pdf.FaceRegular))
		}
		if len(cite) > 0 {
			e.Lines = append(e.Lines, pdf.ResumeLine{Kind: pdf.LineHanging, Runs: cite})
		}
		e.Lines = append(e.Lines, bullets(r.Details)...)
		e.Lines = append(e.Lines, technologies(r.Technologies)...)
		if len(e.Lines) > 0 {
			out = append(out, e)
		}
	}
	return out
}

func projects(list []profile.Project) []pdf.ResumeEntry {
	var out []pdf.ResumeEntry
	for _, p := range list {
		var e pdf.ResumeEntry
		if name, link := oneLine(p.Name), bareLink(p.Link); name != "" || link != "" {
			e.Lines = append(e.Lines, split(run(name, pdf.FaceBold), run(link, pdf.FaceRegular)))
		}
		if desc := oneLine(p.Description); desc != "" {
			e.Lines = append(e.Lines, text(run(desc, pdf.FaceItalic)))
		}
		e.Lines = append(e.Lines, bullets(p.Details)...)
		e.Lines = append(e.Lines, technologies(p.Technologies)...)
		if len(e.Lines) > 0 {
			out = append(out, e)
		}
	}
	return out
}

func skills(groups []profile.SkillGroup) []pdf.ResumeEntry {
	var out []pdf.ResumeEntry
	for _, g := range groups {
		items := joined(g.Items)
		if items == "" {
			continue
		}
		var runs []pdf.Run
		if cat := oneLine(g.Category); cat != "" {
			runs = append(runs, run(cat+": ", pdf.FaceBold))
		}
		runs = append(runs, run(items, pdf.FaceRegular))
		out = append(out, pdf.ResumeEntry{Lines: []pdf.ResumeLine{{Kind: pdf.LineText, Runs: runs}}})
	}
	return out
}

func technologies(list []string) []pdf.ResumeLine {
	items := joined(list)
	if items == "" {
		return nil
	}
	return []pdf.ResumeLine{{Kind: pdf.LineText, Runs: []pdf.Run{run("Technologies: ", pdf.FaceBold), run(items, pdf.FaceRegular)}}}
}

// contactItems are the header's second line: phone, email, place, then links.
func contactItems(p profile.Profile) []string {
	var out []string
	for _, item := range []string{oneLine(p.Phone), oneLine(p.Email), oneLine(p.Location), bareLink(p.LinkedIn), bareLink(p.GitHub), bareLink(p.Website)} {
		if item != "" {
			out = append(out, item)
		}
	}
	for _, l := range p.Links {
		if link := bareLink(l.URL); link != "" {
			out = append(out, link)
		}
	}
	return out
}

// bareLink prints a link as people write it on a resume: no scheme, no
// "www.", no trailing slash.
func bareLink(u string) string {
	u = oneLine(u)
	for _, prefix := range []string{"https://", "http://", "www."} {
		if len(u) >= len(prefix) && strings.EqualFold(u[:len(prefix)], prefix) {
			u = u[len(prefix):]
		}
	}
	return strings.TrimRight(u, "/")
}

// dateRange is "September 2023 – Present", "June 2019 – August 2023" or
// "2017 – 2018"; one date alone when the other is unset.
func dateRange(start, end profile.YearMonth, current bool) string {
	from, to := monthYear(start), monthYear(end)
	if current {
		to = "Present"
	}
	switch {
	case from != "" && to != "":
		return from + " – " + to
	case from != "":
		return from
	}
	return to
}

// monthYear is "May 2019", or "2019" for a year alone.
func monthYear(d profile.YearMonth) string {
	switch {
	case d.IsZero():
		return ""
	case d.Month < 1 || d.Month > 12:
		return d.String()
	}
	return fmt.Sprintf("%s %04d", time.Month(d.Month), d.Year)
}

func bullets(list []string) []pdf.ResumeLine {
	var out []pdf.ResumeLine
	for _, b := range list {
		if b = oneLine(b); b != "" {
			out = append(out, bullet(b))
		}
	}
	return out
}

func joined(list []string) string {
	var items []string
	for _, item := range list {
		if item = oneLine(item); item != "" {
			items = append(items, item)
		}
	}
	return strings.Join(items, ", ")
}

func run(s string, f pdf.Face) pdf.Run { return pdf.Run{Text: s, Face: f} }

func text(r pdf.Run) pdf.ResumeLine {
	return pdf.ResumeLine{Kind: pdf.LineText, Runs: []pdf.Run{r}}
}

func bullet(s string) pdf.ResumeLine {
	return pdf.ResumeLine{Kind: pdf.LineBullet, Runs: []pdf.Run{run(s, pdf.FaceRegular)}}
}

func split(left, right pdf.Run) pdf.ResumeLine {
	var runs []pdf.Run
	if left.Text != "" {
		runs = []pdf.Run{left}
	}
	return pdf.ResumeLine{Kind: pdf.LineSplit, Runs: runs, Right: right}
}

// oneLine collapses whitespace, line breaks included, to single spaces.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
