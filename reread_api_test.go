package main

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/ai"
	"github.com/bot-bbio/legaj/internal/ai/aitest"
	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/core"
	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/profile"
	"github.com/bot-bbio/legaj/internal/resume"
	"github.com/bot-bbio/legaj/internal/secrets"
	"github.com/bot-bbio/legaj/internal/testenv"
)

// rereadReply reads every resume as the same newer profile.
func rereadReply(ai.Request) (string, error) {
	b, err := json.Marshal(map[string]any{
		"fullName": "Ada King", "email": "ada@king.example", "phone": "", "location": "Ockham",
		"headline": "Countess", "summary": "First programmer.",
		"links": []any{map[string]any{"label": "Code", "url": "https://github.com/ada"}},
		"experiences": []any{map[string]any{"company": "Royal Society", "title": "Guest", "location": "",
			"start": "1843", "end": "", "current": false, "bullets": []any{}, "tags": []any{}}},
		"education": []any{}, "projects": []any{}, "research": []any{}, "skills": []any{}, "sections": []any{},
	})
	return string(b), err
}

func newRereadApp(t *testing.T) (*App, *core.Core) {
	t.Helper()
	return newRereadAppWith(t, rereadReply)
}

// newRereadAppWith is newRereadApp with every read answered by respond.
func newRereadAppWith(t *testing.T, respond func(ai.Request) (string, error)) (*App, *core.Core) {
	t.Helper()
	c, st, err := core.Boot(context.Background(), core.Options{
		Dir: testenv.Isolate(t), Now: time.Now, Emitter: &events.Recorder{},
		Secrets: secrets.NewMemory(), Autostart: noAutostart{}, AI: &aitest.Fake{Respond: respond},
		KeyTester: func(context.Context, string) error { return nil },
		Exe:       func() (string, error) { return `C:\LeGaJ\legaj.exe`, nil },
		Launcher:  &launches{},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	app := NewApp()
	app.ctx = context.Background()
	app.updates = noUpdates{}
	app.pickFile = func(context.Context, fileDialog) (string, error) { return "", nil }
	app.setStartup(c, toStartupView(st))
	close(app.booted)
	return app, c
}

// TestR64_ReReadThroughTheBindings: a re-read compares, a merge goes to
// the review step without saving anything, and saving from the read
// records the baseline, so the next re-read sees no hand edits.
func TestR64_ReReadThroughTheBindings(t *testing.T) {
	app, _ := newRereadApp(t)
	api := &ProfileAPI{app: app}
	if _, err := api.ReReadResume(); apperr.UserMessage(err) != "Upload a resume first." {
		t.Fatalf("no resume: err = %v", err)
	}
	_, svc, err := app.services()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Resume.Store(app.ctx, "cv.txt", []byte("Ada King\nRoyal Society guest, 1843\n")); err != nil {
		t.Fatal(err)
	}

	// An empty profile: the review step opens directly.
	first, err := api.ReReadResume()
	if err != nil || !first.Empty || first.Draft == nil || first.Draft.FullName != "Ada King" {
		t.Fatalf("first read = %+v, %v", first, err)
	}

	// A profile saved by hand (as every V2 profile was): no baseline, so
	// the filled sections are ✎ and default to now.
	handmade := profile.Profile{FullName: "Ada Lovelace", Experiences: []profile.Experience{{Company: "Babbage & Co", Title: "Analyst"}}}
	before, err := api.SaveProfile(handmade)
	if err != nil {
		t.Fatal(err)
	}
	rr, err := api.ReReadResume()
	if err != nil || rr.Empty || len(rr.Sections) != len(profile.SectionIDs) {
		t.Fatalf("re-read = %+v, %v", rr, err)
	}
	for _, c := range rr.Sections {
		filled := c.ID == profile.SectionAbout || c.ID == profile.SectionExperience
		if c.Edited != filled || (c.Default == profile.ChoiceNow) != (filled || c.Same) {
			t.Errorf("%s: %+v", c.ID, c)
		}
	}

	// Applying returns the merge and saves nothing (Cancel changes nothing).
	applied, err := api.ApplyReRead(*rr.Draft, map[string]string{"about": "now", "links": "new", "experience": "both"})
	if err != nil {
		t.Fatal(err)
	}
	merged := applied.Profile
	if applied.Issues == nil || len(applied.Issues) != 0 {
		t.Fatalf("issues = %#v, want an empty list", applied.Issues)
	}
	if merged.FullName != "Ada Lovelace" || merged.GitHub != "https://github.com/ada" || len(merged.Experiences) != 2 {
		t.Fatalf("merged = %+v", merged)
	}
	if now, _ := api.GetProfile(); !reflect.DeepEqual(now, before) {
		t.Fatal("ApplyReRead saved something")
	}
	if last, _ := svc.Profile.LastRead(app.ctx); last != nil {
		t.Fatal("ApplyReRead recorded a baseline")
	}
	if _, err := api.ApplyReRead(*rr.Draft, map[string]string{"about": "both"}); apperr.CodeOf(err) != apperr.CodeInvalid {
		t.Fatalf("both on about: err = %v", err)
	}

	// Saving from the read records its baseline: nothing counts as edited.
	if _, err := api.SaveReadProfile(merged, *rr.Draft); err != nil {
		t.Fatal(err)
	}
	again, err := api.ReReadResume()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range again.Sections {
		if c.ID != profile.SectionAbout && c.ID != profile.SectionExperience && c.Edited {
			t.Errorf("%s counts as edited after saving from the read", c.ID)
		}
	}
	// About you and Experience were kept or merged, not taken as read: they
	// differ from the baseline, so they stay protected.
	for _, id := range []profile.SectionID{profile.SectionAbout, profile.SectionExperience} {
		for _, c := range again.Sections {
			if c.ID == id && (!c.Edited || c.Default != profile.ChoiceNow) {
				t.Errorf("%s: %+v", id, c)
			}
		}
	}
}

// TestR92_ApplyReReadListsDroppedTags: a re-read that would pass the
// profile's 4 tags keeps the saved ones and lists the read's extras for
// the review step; it never refuses.
func TestR92_ApplyReReadListsDroppedTags(t *testing.T) {
	app, _ := newRereadAppWith(t, func(ai.Request) (string, error) {
		b, err := json.Marshal(map[string]any{
			"fullName": "Ada King", "email": "", "phone": "", "location": "", "headline": "", "summary": "",
			"links": []any{},
			"experiences": []any{map[string]any{"company": "Royal Society", "title": "Guest", "location": "",
				"start": "1843", "end": "", "current": true, "bullets": []any{}, "tags": []any{"Research", "Teaching"}}},
			"education": []any{}, "projects": []any{}, "research": []any{}, "skills": []any{}, "sections": []any{},
		})
		return string(b), err
	})
	api := &ProfileAPI{app: app}
	_, svc, err := app.services()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Resume.Store(app.ctx, "cv.txt", []byte("Ada King\nRoyal Society guest, 1843\n")); err != nil {
		t.Fatal(err)
	}
	if _, err := api.SaveProfile(profile.Profile{
		FullName:    "Ada King",
		Experiences: []profile.Experience{{Company: "Babbage & Co", Title: "Analyst", Tags: []string{"Sales", "Ops"}}},
		Projects:    []profile.Project{{Name: "Notes", Tags: []string{"Design"}}},
	}); err != nil {
		t.Fatal(err)
	}
	rr, err := api.ReReadResume()
	if err != nil || rr.Draft == nil {
		t.Fatalf("re-read = %+v, %v", rr, err)
	}
	applied, err := api.ApplyReRead(*rr.Draft, map[string]string{"experience": "both"})
	if err != nil {
		t.Fatalf("the re-read refused over tags: %v", err)
	}
	if len(applied.Issues) != 1 || applied.Issues[0].Section != "Experience" || !strings.Contains(applied.Issues[0].What, "“Teaching”") {
		t.Fatalf("issues = %+v, want Teaching left out", applied.Issues)
	}
	if got := applied.Profile.Experiences[1].Tags; !reflect.DeepEqual(got, []string{"Research"}) {
		t.Fatalf("the read job's tags = %q", got)
	}
}

// TestR62_AReReadListsWhatWasLeftOut: the re-read the Profile tab shows
// lists what the read left out, by section, and the draft lacks it
// (G3-S1A-2).
func TestR62_AReReadListsWhatWasLeftOut(t *testing.T) {
	app, _ := newRereadAppWith(t, func(ai.Request) (string, error) {
		b, err := json.Marshal(map[string]any{
			"fullName": "Ada King", "email": "ada at king dot example", "phone": "", "location": "Ockham",
			"headline": "Countess", "summary": "First programmer.",
			"links":       []any{map[string]any{"label": "Code", "url": "javascript:alert(1)"}},
			"experiences": []any{}, "education": []any{}, "projects": []any{}, "research": []any{}, "skills": []any{}, "sections": []any{},
		})
		return string(b), err
	})
	api := &ProfileAPI{app: app}
	_, svc, err := app.services()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Resume.Store(app.ctx, "cv.txt", []byte("Ada King\nada at king dot example\n")); err != nil {
		t.Fatal(err)
	}
	rr, err := api.ReReadResume()
	if err != nil || rr.Draft == nil || rr.ParseError != "" {
		t.Fatalf("re-read = %+v, %v", rr, err)
	}
	if rr.Draft.Email != "" || rr.Draft.GitHub != "" || len(rr.Draft.Links) != 0 {
		t.Fatalf("the draft kept what was left out: %+v", rr.Draft)
	}
	var email, link bool
	for _, is := range rr.Issues {
		email = email || is.Section == "About you" && strings.Contains(is.What, "ada at king dot example")
		link = link || is.Section == "Links" && strings.Contains(is.What, "javascript:alert(1)")
	}
	if !email || !link {
		t.Fatalf("issues = %+v, want the email under About you and the link under Links", rr.Issues)
	}
}

// TestR64_ReReadFailureIsReported: a failed read reports why and compares
// nothing.
func TestR64_ReReadFailureIsReported(t *testing.T) {
	app, _ := newRereadApp(t)
	_, svc, err := app.services()
	if err != nil {
		t.Fatal(err)
	}
	info, err := svc.Resume.Store(app.ctx, "cv.pdf", []byte("%PDF-1.7\n%%EOF\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := writeOver(svc.Resume.Path, info, []byte("%PDF-1.7 cut short")); err != nil {
		t.Fatal(err)
	}
	rr, err := (&ProfileAPI{app: app}).ReReadResume()
	if err != nil || rr.ParseError == "" || rr.Draft != nil || rr.Sections == nil || len(rr.Sections) != 0 || rr.Issues == nil {
		t.Fatalf("re-read = %+v, %v", rr, err)
	}
}

// writeOver replaces a stored resume file on disk, as damage after upload.
func writeOver(path func(resume.FileInfo) (string, error), info resume.FileInfo, data []byte) error {
	p, err := path(info)
	if err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o600)
}

// TestR64_AReadKeepsTheTargetRole: a read never sets the target role, so
// reading a resume into a profile that holds only one keeps it, the empty
// path included, where the review shows the draft as is (gate 44,
// G44-R3).
func TestR64_AReadKeepsTheTargetRole(t *testing.T) {
	app, _ := newRereadApp(t)
	api := &ProfileAPI{app: app}
	_, svc, err := app.services()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Resume.Store(app.ctx, "cv.txt", []byte("Ada King\nRoyal Society guest, 1843\n")); err != nil {
		t.Fatal(err)
	}
	const role = "Junior Data Engineer (remote)"
	if _, err := api.SaveProfile(profile.Profile{TargetRole: role}); err != nil {
		t.Fatal(err)
	}
	rr, err := api.ReReadResume()
	if err != nil || !rr.Empty || rr.Draft == nil {
		t.Fatalf("re-read = %+v, %v", rr, err)
	}
	if rr.Draft.TargetRole != role {
		t.Fatalf("the draft's target role = %q, want %q", rr.Draft.TargetRole, role)
	}
	if _, err := api.SaveReadProfile(*rr.Draft, *rr.Draft); err != nil {
		t.Fatal(err)
	}
	if now, err := api.GetProfile(); err != nil || now.TargetRole != role || now.FullName != "Ada King" {
		t.Fatalf("saved = %+v, %v", now, err)
	}
}
