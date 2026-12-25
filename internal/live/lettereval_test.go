//go:build live

package live_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/ai"
	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/apphome"
	"github.com/bot-bbio/legaj/internal/documents"
	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/letters"
	"github.com/bot-bbio/legaj/internal/live"
	"github.com/bot-bbio/legaj/internal/profile"
	"github.com/bot-bbio/legaj/internal/store"
	"github.com/bot-bbio/legaj/internal/testenv"
)

// v1Prompt is V1's bulk letter prompt, verbatim (v1-final gui.go:3786).
// Its arguments: name, role, company, template, role, company, job
// description, profile JSON. The baseline arm sends it as V1 did: one user
// message, no system instruction, no temperature, no schema, plain text.
const v1Prompt = `Write a professional 4-paragraph cover letter for %s for the role of "%s" at "%s".

Important: Base the tone, style, and structure on the following generic template:
---
%s
---

Structure the cover letter exactly as follows:
Paragraph 1: State the position applied for ("%s" at "%s") and a hook showing alignment with company mission based on the provided job description:
"%s"
Paragraph 2-3: Map 2 specific, quantified achievements from the provided profile to the target requirements.
Paragraph 4: Professional closing and call to action.

Use the following profile details: %s

Strict Mandates:
1. Do NOT mention where the job listing was found or reference referral sources (such as LinkedIn, Indeed, etc.).
2. At the end of the letter, output only the sign-off 'Sincerely,' followed by the applicant's name. Do NOT output any other details (such as address, phone number, email, date, etc.) below the name or signature.

Output ONLY the cover letter text, no conversational intro or outro.`

// evalPause spaces the drafts out under the free tier's requests per
// minute; a rate-limited draft also waits and tries again.
const evalPause = 4 * time.Second

// evalJob is one application of the evaluation data with a description.
type evalJob struct {
	app store.Application
}

func (j evalJob) label() string { return j.app.Company + " - " + letters.CleanRole(j.app.Role) }

// evalEnv is the production services on a scratch copy of the evaluation
// data folder.
type evalEnv struct {
	db      *store.DB
	profile *profile.Service
	letters *letters.Service
	cfg     letters.Config // letters' wiring, for an arm's own service
}

// drafter writes one letter for a job and returns its text and whether
// its first reply split into V1's shape ("ok" or "failed", R91).
type drafter func(ctx context.Context, job evalJob) (text, split string, err error)

// splitOf is "ok" when text splits into a greeting, four paragraphs and a
// sign-off (R91), else "failed".
func splitOf(text string) string {
	if _, reason := letters.SplitLetter(text); reason != "" {
		return "failed"
	}
	return "ok"
}

// firstReply is a provider that keeps the first reply since its last
// reset: the one a draft's split is judged on, before any retry.
type firstReply struct {
	ai.Provider
	mu    sync.Mutex
	text  string
	saved bool
}

func (f *firstReply) Generate(ctx context.Context, req ai.Request) (ai.Response, error) {
	resp, err := f.Provider.Generate(ctx, req)
	f.mu.Lock()
	defer f.mu.Unlock()
	if err == nil && !f.saved {
		f.text, f.saved = resp.Text, true
	}
	return resp, err
}

// take returns the first reply's split since the last call, "" if there
// was no reply.
func (f *firstReply) take() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	text, saved := f.text, f.saved
	f.text, f.saved = "", false
	if !saved {
		return ""
	}
	return splitOf(text)
}

// builtArm drafts with LeGaJ's own service (R90), with or without Strict
// Mandate 4 (D94), and prints the letter as its PDF would.
func builtArm(omitDataLine bool) func(t *testing.T, e *evalEnv, provider ai.Provider) drafter {
	return func(t *testing.T, e *evalEnv, provider ai.Provider) drafter {
		first := &firstReply{Provider: provider}
		cfg := e.cfg
		cfg.AI, cfg.OmitDataLine = first, omitDataLine
		svc := letters.NewService(cfg)
		return func(ctx context.Context, job evalJob) (string, string, error) {
			first.take() // a retried draft starts afresh
			d, err := svc.Draft(ctx, job.app.ID)
			split := first.take()
			if err != nil {
				return "", split, err
			}
			p, err := e.profile.Get(ctx)
			if err != nil {
				return "", split, err
			}
			l := letters.ToPDF(d, p, job.app, time.Now())
			parts := append([]string{l.Salutation}, l.Paragraphs...)
			return strings.Join(append(parts, l.Closing, l.Signature), "\n\n"), split, nil
		}
	}
}

// evalArms sets up each arm in its own scratch copy (R96).
var evalArms = map[string]func(t *testing.T, e *evalEnv, provider ai.Provider) drafter{
	"baseline":     baselineArm,
	"built":        builtArm(false),
	"no-mandate-4": builtArm(true),
	"focus-1":      focusArm(1),
	"focus-2":      focusArm(2),
	"depth":        styleArm(letters.StyleDepth),
	"growth":       styleArm(letters.StyleGrowth),
	"bridge":       styleArm(letters.StyleBridge),
	"baseline-own": ownArm(baselineArm, letters.ModeLoose, ""),
	"loose-own":    ownArm(builtArm(false), letters.ModeLoose, ""),
	"strict":       ownArm(builtArm(false), letters.ModeStrict, ""),
	"note":         ownArm(builtArm(false), letters.ModeLoose, sampleNote),
}

// baselineArm sends V1's prompt as V1 did (F1.11d's replay).
func baselineArm(t *testing.T, e *evalEnv, provider ai.Provider) drafter {
	return func(ctx context.Context, job evalJob) (string, string, error) {
		p, err := e.profile.Get(ctx)
		if err != nil {
			return "", "", err
		}
		tpl, err := e.letters.Template(ctx)
		if err != nil {
			return "", "", err
		}
		// The profile as the built arm sends it (F1.11d replayed V1's
		// prompt with V3's minimized profile), and the cleaned role
		// (R72), so the arms differ only in the prompt.
		blocks, err := letters.DataBlocks(job.app, p)
		if err != nil {
			return "", "", err
		}
		_, profileJSON, _ := strings.Cut(blocks, letters.BeginProfile+"\n")
		profileJSON, _, _ = strings.Cut(profileJSON, "\n"+letters.EndProfile)
		role := letters.CleanRole(job.app.Role)
		prompt := fmt.Sprintf(v1Prompt, p.FullName, role, job.app.Company, tpl.Text, role, job.app.Company, job.app.Description, profileJSON)
		resp, err := provider.Generate(ctx, ai.Request{Model: liveModel(), Parts: []ai.Part{ai.Text(prompt)}})
		if err != nil {
			return "", "", err
		}
		return resp.Text, splitOf(resp.Text), nil
	}
}

// sampleOwnTemplate is the own template R98's arms draft from: a plain
// letter in another voice than the built-in one, four paragraphs, with
// [Target Company] and [Target Role] where they go (the guide's advice).
const sampleOwnTemplate = `Dear Hiring Team,

I'm applying for the [Target Role] position at [Target Company]. I have spent [Years] years in [Field], most recently as [Current Role] at [Current Company], and the work your team does on [Target Company Focus] is the kind of work I want to keep doing.

At [Current Company], I [Key Achievement]. The part I enjoyed most was [What I Enjoyed], and it taught me to [Lesson Learned]. That is close to what this role asks for: [Job Requirement].

Before that, at [Previous Company], I [Previous Achievement]. I got used to working with [Kind of People or Teams] and to keeping things simple when the problem wasn't.

I would be glad to talk about how I could help [Target Company] with [Target Goal]. Thank you for reading.

Best regards,

[Full Name]`

// sampleNote is the note arm's note: one of R98's chips.
const sampleNote = "Plainer words"

// ownArm saves the sample own template, then the template mode and the
// note, in the arm's own copy before the inner arm drafts (R98's live
// check, run B), so the own arms and baseline-own share one template.
func ownArm(inner func(t *testing.T, e *evalEnv, provider ai.Provider) drafter, mode, note string) func(t *testing.T, e *evalEnv, provider ai.Provider) drafter {
	return func(t *testing.T, e *evalEnv, provider ai.Provider) drafter {
		ctx := context.Background()
		if _, err := e.letters.SaveTemplate(ctx, letters.Template{Source: letters.TemplateOwn, Text: sampleOwnTemplate}); err != nil {
			t.Fatal(err)
		}
		if _, err := e.letters.SaveMode(ctx, mode, note); err != nil {
			t.Fatal(err)
		}
		return inner(t, e, provider)
	}
}

// focusArm is the built arm with R83's answers saved in its own copy:
// count roles, the current role (or else the most recent) emphasized,
// and every job picked as Default, so the answers alone choose what the
// letters feature (R83's live check, run B).
func focusArm(count int) func(t *testing.T, e *evalEnv, provider ai.Provider) drafter {
	return func(t *testing.T, e *evalEnv, provider ai.Provider) drafter {
		ctx := context.Background()
		p, err := e.profile.Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Experiences) == 0 {
			t.Fatal("R83's live check needs a profile with experiences")
		}
		current := p.Experiences[profile.NewestFirst(p.Experiences)[0]].ID
		if _, err := e.letters.SavePrefs(ctx, letters.Prefs{Count: count, Emphasis: []string{current}}); err != nil {
			t.Fatal(err)
		}
		allDefault(t, e)
		return builtArm(false)(t, e, provider)
	}
}

// styleArm is the built arm with one narrative style saved (R95's live
// check): 2 roles, the two newest emphasized, the profile's first 3
// skills as key skills and every job on Default, so each style applies to
// every letter and the depth arm differs from the others in the style
// line alone.
func styleArm(style string) func(t *testing.T, e *evalEnv, provider ai.Provider) drafter {
	return func(t *testing.T, e *evalEnv, provider ai.Provider) drafter {
		ctx := context.Background()
		v, err := e.letters.PrefsView(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if len(v.Roles) < 2 || len(v.Skills) == 0 {
			t.Fatal("R95's live check needs a profile with 2 experiences and a skill")
		}
		prefs := letters.Prefs{
			Count:     2,
			Emphasis:  []string{v.Roles[0].ID, v.Roles[1].ID},
			KeySkills: v.Skills[:min(3, len(v.Skills))],
			Style:     style,
		}
		if _, err := e.letters.SavePrefs(ctx, prefs); err != nil {
			t.Fatal(err)
		}
		allDefault(t, e)
		return builtArm(false)(t, e, provider)
	}
}

// allDefault picks Default for every eval job, so the saved answers alone
// choose what the letters feature.
func allDefault(t *testing.T, e *evalEnv) {
	t.Helper()
	for _, job := range e.jobs(t, os.Getenv("LEGAJ_EVAL_JOBS")) {
		if _, err := e.letters.SetFocus(context.Background(), job.app.ID, letters.FocusPick{}); err != nil {
			t.Fatal(err)
		}
	}
}

// TestLetterEval (R96) drafts letters from a copy of a real data folder in
// each arm and writes them with report.md, for live runs A and B. It runs
// only when LEGAJ_EVAL_HOME is set; the rest of the live suite never needs
// it. Settings:
//
//	LEGAJ_EVAL_HOME  a LeGaJ data folder (never LeGaJ's own; only read)
//	LEGAJ_EVAL_OUT   where the letters and report.md go (not inside HOME)
//	LEGAJ_EVAL_ARMS  comma-separated arms (default baseline,built)
//	LEGAJ_EVAL_RUNS  drafts per job and arm (default 6)
//	LEGAJ_EVAL_JOBS  company names, comma-separated (default: every job
//	                 with a description)
//
// The letters carry the data folder's real profile, so they're written
// only to LEGAJ_EVAL_OUT, never to the test log.
func TestLetterEval(t *testing.T) {
	src := strings.TrimSpace(os.Getenv("LEGAJ_EVAL_HOME"))
	if src == "" {
		t.Skip("LEGAJ_EVAL_HOME is not set: the letter evaluation runs only when asked (R96)")
	}
	out := strings.TrimSpace(os.Getenv("LEGAJ_EVAL_OUT"))
	if out == "" {
		t.Fatal("LEGAJ_EVAL_OUT is not set: name the folder for the letters and report.md")
	}
	src, out = absPath(t, src), absPath(t, out)
	if real, err := apphome.DefaultDir(); err == nil && within(src, absPath(t, real)) {
		t.Fatal("LEGAJ_EVAL_HOME is LeGaJ's own data folder: point it at a copy (R36)")
	}
	if within(out, src) {
		t.Fatal("LEGAJ_EVAL_OUT is inside LEGAJ_EVAL_HOME: the data folder is never written to")
	}
	arms, err := live.ParseArms(os.Getenv("LEGAJ_EVAL_ARMS"))
	if err != nil {
		t.Fatal(err)
	}
	runs, err := live.ParseRuns(os.Getenv("LEGAJ_EVAL_RUNS"))
	if err != nil {
		t.Fatal(err)
	}
	provider := liveClient(t)

	var scored []live.Scored
	stopped := ""
	for _, arm := range arms {
		t.Run(arm, func(t *testing.T) {
			if stopped != "" {
				t.Skip(stopped)
			}
			e := openEval(t, src, provider)
			draft := evalArms[arm](t, e, provider)
			ctx := context.Background()
			p, err := e.profile.Get(ctx)
			if err != nil {
				t.Fatal(err)
			}
			var employers []string
			for _, x := range p.Experiences {
				employers = append(employers, x.Company)
			}
			tpl, err := e.letters.Template(ctx)
			if err != nil {
				t.Fatal(err)
			}
			tplBody := live.TemplateBody(tpl.Text)
			for _, job := range e.jobs(t, os.Getenv("LEGAJ_EVAL_JOBS")) {
				for run := 1; run <= runs && stopped == ""; run++ {
					s := live.Sample{Arm: arm, Job: job.label(), Run: run, Model: liveModel()}
					text, split, err := draftWithRetry(job, draft)
					s.Split = split
					if err != nil {
						s.Err = fmt.Sprintf("%s (%s)", apperr.UserMessage(err), apperr.CodeOf(err))
						if dailyQuota(err) {
							stopped = "the model's daily quota ran out: the report has what was drafted before"
						}
					} else {
						s.Text = text
						writeLetter(t, out, s)
					}
					scored = append(scored, live.Score(s, tplBody, job.app.Description, employers))
					time.Sleep(evalPause)
				}
			}
		})
	}
	report := filepath.Join(out, "report.md")
	if err := os.WriteFile(report, []byte(live.Report(scored, arms)), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d letters drafted; report: %s", len(scored), report)
	if stopped != "" {
		t.Error(stopped)
	}
}

// draftWithRetry drafts one letter, waiting out a per-minute rate limit up
// to three times.
func draftWithRetry(job evalJob, draft drafter) (string, string, error) {
	for try := 1; ; try++ {
		ctx, cancel := context.WithTimeout(context.Background(), liveTimeout)
		text, split, err := draft(ctx, job)
		cancel()
		if err == nil || apperr.CodeOf(err) != apperr.CodeAIRateLimited || dailyQuota(err) || try == 3 {
			return text, split, err
		}
		wait := time.Minute
		var q ai.QuotaReset
		if errors.As(err, &q) {
			if _, d := q.Quota(); d > 0 {
				wait = d + time.Second
			}
		}
		time.Sleep(wait)
	}
}

func dailyQuota(err error) bool {
	var q ai.QuotaReset
	if errors.As(err, &q) {
		daily, _ := q.Quota()
		return daily
	}
	return false
}

// openEval copies the data folder's database into a scratch home and
// opens the production services on the copy. The source is only read.
func openEval(t *testing.T, src string, provider ai.Provider) *evalEnv {
	t.Helper()
	dir := testenv.Isolate(t)
	for _, name := range []string{store.FileName, store.FileName + "-wal"} {
		if err := copyFile(filepath.Join(src, name), filepath.Join(dir, name)); err != nil {
			if name != store.FileName && errors.Is(err, os.ErrNotExist) {
				continue
			}
			t.Fatalf("copying the evaluation data: %v", err)
		}
	}
	db, st, err := store.Open(context.Background(), store.Options{Dir: dir})
	if err != nil || st.Kind != store.StartupReady {
		t.Fatalf("open the copy: %v %+v", err, st)
	}
	t.Cleanup(func() { _ = db.Close() })
	bus := events.NewBus(&events.Recorder{})
	prof := profile.NewService(db, bus, time.Now)
	cfg := letters.Config{
		DB: db, Bus: bus, AI: provider, Profile: prof, Now: time.Now,
		Documents: documents.NewService(db, bus, dir, time.Now),
		Model:     func(context.Context) string { return liveModel() },
		// Drafts only: nothing is approved or turned into a PDF file.
		SkipReview: func(context.Context) bool { return false },
	}
	return &evalEnv{db: db, profile: prof, letters: letters.NewService(cfg), cfg: cfg}
}

// jobs are the live applications with a description, in the order they
// were added, narrowed to the companies named in names (comma-separated,
// case ignored) when it isn't empty.
func (e *evalEnv) jobs(t *testing.T, names string) []evalJob {
	t.Helper()
	rows, err := e.db.Reader().QueryContext(context.Background(), `SELECT id, company, role, location, description FROM applications
		WHERE deleted_at IS NULL AND trim(description) != '' ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var all []evalJob
	for rows.Next() {
		var j evalJob
		if err := rows.Scan(&j.app.ID, &j.app.Company, &j.app.Role, &j.app.Location, &j.app.Description); err != nil {
			t.Fatal(err)
		}
		all = append(all, j)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(names) == "" {
		if len(all) == 0 {
			t.Fatal("the evaluation data has no job with a description")
		}
		return all
	}
	var picked []evalJob
	for _, name := range strings.Split(names, ",") {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		found := false
		for _, j := range all {
			if strings.EqualFold(j.app.Company, name) {
				picked, found = append(picked, j), true
			}
		}
		if !found {
			t.Fatalf("LEGAJ_EVAL_JOBS names %q, which has no job with a description in the evaluation data", name)
		}
	}
	return picked
}

var unsafeFileChars = regexp.MustCompile(`[\\/:*?"<>|\x00-\x1f]+`)

// writeLetter saves one letter as <out>/<arm>/<company - role> - <run>.txt.
func writeLetter(t *testing.T, out string, s live.Sample) {
	t.Helper()
	dir := filepath.Join(out, s.Arm)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("%s - %d.txt", strings.TrimSpace(unsafeFileChars.ReplaceAllString(s.Job, " ")), s.Run)
	if err := os.WriteFile(filepath.Join(dir, name), []byte(s.Text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	outFile, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(outFile, in); err != nil {
		outFile.Close()
		return err
	}
	return outFile.Close()
}

func absPath(t *testing.T, p string) string {
	t.Helper()
	a, err := filepath.Abs(p)
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Clean(a)
}

// within reports whether path is root or inside it (case ignored, as on
// Windows).
func within(path, root string) bool {
	rel, err := filepath.Rel(strings.ToLower(root), strings.ToLower(path))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
