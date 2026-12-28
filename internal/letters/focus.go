package letters

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/profile"
	"github.com/bot-bbio/legaj/internal/store"
)

// A letter's focus (R83, R94): the kind of job it's for, the profile
// entries it features, how many roles it mentions and the key skills that
// connect them. Each tag (R92) is a kind; Default is the roles R83's
// answers emphasize. Go decides all of it, and the prompt carries the
// result in its FOCUS block.

// The sections a featured entry comes from.
const (
	FeaturedExperience = "experience"
	FeaturedProject    = "project"
	FeaturedResearch   = "research"
)

// Featured is one profile entry a letter features.
type Featured struct {
	Section string `json:"section"`
	ID      string `json:"id"`
	Label   string `json:"label"` // "Title, Company", or a project's name
}

// FocusPick is the job page's choice (R94). With Auto, LeGaJ matches the
// kind of job; otherwise Tag names the kind, and "" is Default.
type FocusPick struct {
	Auto bool   `json:"auto"`
	Tag  string `json:"tag"`
}

// Focus is what one letter features, and why.
type Focus struct {
	Kind         string     `json:"kind"`         // the tag that applies, "" for Default
	Matched      []string   `json:"matched"`      // the words that matched, when matching chose Kind
	Picked       bool       `json:"picked"`       // the job page's pick decided it
	PickGone     bool       `json:"pickGone"`     // the picked tag is gone: Default is used
	EmphasisGone bool       `json:"emphasisGone"` // an emphasized role is gone (Default only)
	Featured     []Featured `json:"featured"`     // in order, at most Count (with no experiences, DefaultCount)
	Count        int        `json:"count"`        // roles to mention, capped at the experiences
	KeySkills    []string   `json:"keySkills"`
	Style        string     `json:"style"` // the narrative style this letter uses (R95)
}

// FocusView is a job's focus with the kinds the job page offers: the
// profile's tags (Default is offered too).
type FocusView struct {
	Focus
	Tags []string `json:"tags"`
}

// match returns the tag whose words hit most often, whole words (company.go's
// words: "SALES-ops" is "sales" and "ops", and "researcher" is never
// "research") and case ignored: each hit in the role title counts 3, each in the description 1
// (R94). A tie for the most, or no hit at all, is Default ("").
func match(app store.Application, tags []string) (kind string, matched []string) {
	title, desc := words(CleanRole(app.Role)), words(app.Description)
	hits := func(in []string, w string) int {
		n := 0
		for _, x := range in {
			if x == w {
				n++
			}
		}
		return n
	}
	best, tie := 0, false
	for _, tag := range tags {
		score, found := 0, []string{}
		for _, w := range words(tag) {
			if n := 3*hits(title, w) + hits(desc, w); n > 0 {
				score += n
				found = append(found, w)
			}
		}
		switch {
		case score > best:
			best, tie, kind, matched = score, false, tag, found
		case score == best && score > 0:
			tie = true
		}
	}
	if best == 0 || tie {
		return "", []string{}
	}
	return kind, matched
}

// ResolveFocus works out a job's focus from the profile, R83's answers and
// the job page's pick (R94).
func ResolveFocus(app store.Application, p profile.Profile, prefs Prefs, pick FocusPick) Focus {
	tags := profile.Tags(p)
	f := Focus{Matched: []string{}, Featured: []Featured{}, KeySkills: append([]string{}, prefs.KeySkills...)}
	f.Count = min(prefs.Count, len(p.Experiences))
	switch {
	case pick.Auto:
		f.Kind, f.Matched = match(app, tags)
	case pick.Tag != "":
		f.Picked = true
		if i := tagIndex(tags, pick.Tag); i >= 0 {
			f.Kind = tags[i]
		} else {
			f.PickGone = true
		}
	default:
		f.Picked = true
	}
	var all []Featured
	if f.Kind == "" {
		all, f.EmphasisGone = defaultFeatured(p, prefs.Emphasis)
	} else {
		all = kindFeatured(p, f.Kind)
	}
	// R94 cuts the featured entries at R83's count. A profile with no
	// experiences has no roles to count, and Letter focus doesn't ask the
	// count without two roles (R83), so its tagged projects and Research
	// are cut at the default count (G-L6, round 2 R2-4).
	limit := f.Count
	if len(p.Experiences) == 0 {
		limit = DefaultCount
	}
	f.Featured = append(f.Featured, all[:min(len(all), limit)]...)
	f.Style = styleFor(prefs.Style, f)
	return f
}

// styleFor is the narrative style a letter uses: the saved one when it
// applies to this letter, else Depth. Growth story needs 2 or more
// featured entries, Skills bridge a key skill (R95, plan critic SR2-10).
func styleFor(style string, f Focus) string {
	switch {
	case style == StyleGrowth && len(f.Featured) >= 2, style == StyleBridge && len(f.KeySkills) > 0:
		return style
	}
	return StyleDepth
}

func tagIndex(tags []string, tag string) int {
	for i, t := range tags {
		if profile.TagKey(t) == profile.TagKey(tag) {
			return i
		}
	}
	return -1
}

func experienceFeatured(e profile.Experience) Featured {
	var parts []string
	for _, s := range []string{e.Title, e.Company} {
		if s = strings.TrimSpace(s); s != "" {
			parts = append(parts, s)
		}
	}
	return Featured{Section: FeaturedExperience, ID: e.ID, Label: strings.Join(parts, ", ")}
}

// defaultFeatured is the Default kind's entries: the emphasized roles in
// the user's order, skipping any since deleted; with none left, the
// current role, or else the most recent (R83).
func defaultFeatured(p profile.Profile, emphasis []string) ([]Featured, bool) {
	var out []Featured
	gone := false
	for _, id := range emphasis {
		if i := experienceIndex(p, id); i >= 0 {
			out = append(out, experienceFeatured(p.Experiences[i]))
		} else {
			gone = true
		}
	}
	if len(out) == 0 && len(p.Experiences) > 0 {
		out = append(out, experienceFeatured(p.Experiences[profile.NewestFirst(p.Experiences)[0]]))
	}
	return out, gone
}

// kindFeatured is a kind's entries: its tagged experiences newest first,
// then its tagged projects, then its tagged Research entries (R94, R93).
func kindFeatured(p profile.Profile, kind string) []Featured {
	has := func(tags []string) bool { return tagIndex(tags, kind) >= 0 }
	var out []Featured
	for _, i := range profile.NewestFirst(p.Experiences) {
		if e := p.Experiences[i]; has(e.Tags) {
			out = append(out, experienceFeatured(e))
		}
	}
	for _, pr := range p.Projects {
		if has(pr.Tags) {
			out = append(out, Featured{Section: FeaturedProject, ID: pr.ID, Label: pr.Name})
		}
	}
	for _, r := range p.Research {
		if has(r.Tags) {
			out = append(out, Featured{Section: FeaturedResearch, ID: r.ID, Label: r.Name})
		}
	}
	return out
}

// The job page's pick, as applications.letter_focus stores it: "" lets
// LeGaJ match, "default" is Default, "tag:<tag>" a kind.
const (
	pickDefault = "default"
	pickTag     = "tag:"
)

func encodePick(p FocusPick) string {
	switch {
	case p.Auto:
		return ""
	case p.Tag == "":
		return pickDefault
	default:
		return pickTag + p.Tag
	}
}

func decodePick(s string) FocusPick {
	switch {
	case s == pickDefault:
		return FocusPick{}
	case strings.HasPrefix(s, pickTag):
		return FocusPick{Tag: strings.TrimPrefix(s, pickTag)}
	default:
		return FocusPick{Auto: true}
	}
}

// loadPick reads the job page's pick for an application.
func loadPick(ctx context.Context, db *store.DB, appID int64) (FocusPick, error) {
	var raw string
	err := db.Reader().QueryRowContext(ctx, `SELECT letter_focus FROM applications WHERE id = ? AND deleted_at IS NULL`, appID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return FocusPick{}, errNotFound
	}
	if err != nil {
		return FocusPick{}, apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't read that application.")
	}
	return decodePick(raw), nil
}

// LoadFocus is the focus a draft for app uses: Letter focus's answers and
// the job page's pick, resolved for this job (R94). Answers use it too
// (R97).
func LoadFocus(ctx context.Context, db *store.DB, app store.Application, p profile.Profile) (Focus, error) {
	prefs, err := loadPrefs(ctx, db)
	if err != nil {
		return Focus{}, err
	}
	pick, err := loadPick(ctx, db, app.ID)
	if err != nil {
		return Focus{}, err
	}
	return ResolveFocus(app, p, prefs, pick), nil
}

// Focus returns a job's focus for the job page (R94).
func (s *Service) Focus(ctx context.Context, appID int64) (FocusView, error) {
	app, err := s.loadApp(ctx, appID)
	if err != nil {
		return FocusView{}, err
	}
	p, err := s.cfg.Profile.Get(ctx)
	if err != nil {
		return FocusView{}, err
	}
	f, err := LoadFocus(ctx, s.cfg.DB, app, p)
	if err != nil {
		return FocusView{}, err
	}
	return FocusView{Focus: f, Tags: profile.Tags(p)}, nil
}

// SetFocus saves the job page's pick on the application; it wins over
// matching in every later draft, bulk ones included. A tag must be one of
// the profile's.
func (s *Service) SetFocus(ctx context.Context, appID int64, pick FocusPick) (FocusView, error) {
	if !pick.Auto && pick.Tag != "" {
		p, err := s.cfg.Profile.Get(ctx)
		if err != nil {
			return FocusView{}, err
		}
		if tagIndex(profile.Tags(p), pick.Tag) < 0 {
			return FocusView{}, apperr.New(apperr.CodeInvalid, "That tag isn't in your profile. Pick one of its tags, or Default.")
		}
	}
	if _, err := s.loadApp(ctx, appID); err != nil {
		return FocusView{}, err
	}
	err := events.Mutate(ctx, s.cfg.DB, s.cfg.Bus, events.Change(events.EntityApplication, appID), func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE applications SET letter_focus = ? WHERE id = ? AND deleted_at IS NULL`, encodePick(pick), appID)
		if err != nil {
			return apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't save the letter's focus. Try again.")
		}
		return nil
	})
	if err != nil {
		return FocusView{}, err
	}
	return s.Focus(ctx, appID)
}
