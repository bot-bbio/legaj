package settings_test

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"testing"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/settings"
)

// TestR121_NoLayoutIsNoGroups: before Arrange sections is used, nothing is
// grouped, and the list is empty, not null, for the frontend.
func TestR121_NoLayoutIsNoGroups(t *testing.T) {
	f := newFixture(t)
	got, err := f.svc.ResumeLayout(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got.Groups == nil || len(got.Groups) != 0 {
		t.Fatalf("groups = %#v, want an empty list", got.Groups)
	}
}

// TestR121_DamagedLayoutReadsAsNone: a stored layout of the wrong shape (the
// table holds only valid JSON), or one that no longer passes the checks, groups nothing rather than stop an export.
func TestR121_DamagedLayoutReadsAsNone(t *testing.T) {
	f := newFixture(t)
	for _, raw := range []string{`{"groups":5}`, `"a layout"`, `{"groups":[{"heading":"","parts":["education","research"]}]}`} {
		if err := f.db.Tx(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(context.Background(), `INSERT INTO settings(key, value) VALUES ('resumeLayout', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, raw)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		got, err := f.svc.ResumeLayout(ctx)
		if err != nil || got.Groups == nil || len(got.Groups) != 0 {
			t.Errorf("%s: %+v, %v; want no groups", raw, got, err)
		}
	}
}

// TestR121_LayoutSavedAloneAndChecked: the groups are saved under their own
// key, tidied, and read back; saving the Settings page never touches them.
func TestR121_LayoutSavedAloneAndChecked(t *testing.T) {
	f := newFixture(t)
	in := settings.ResumeLayout{Groups: []settings.ResumeGroup{
		{Heading: "  Education  and\nResearch ", Parts: []string{"education", "section:a1", "research"}},
		{Heading: "Skills and More", Parts: []string{"skills", "section:b2"}},
	}}
	saved, err := f.svc.SaveResumeLayout(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Groups[0].Heading != "Education and Research" {
		t.Errorf("heading saved as %q, want it on one line, single-spaced", saved.Groups[0].Heading)
	}
	if !slices.Contains(f.storedKeys(t), "resumeLayout") {
		t.Errorf("stored keys %v, want resumeLayout", f.storedKeys(t))
	}

	// The Settings page saves every setting it shows; the layout isn't one.
	if _, err := f.svc.Save(ctx, settings.Defaults()); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Get(ctx); err != nil {
		t.Fatalf("settings with a layout stored: %v", err)
	}
	got, err := f.svc.ResumeLayout(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Groups) != 2 || got.Groups[0].Heading != "Education and Research" ||
		!slices.Equal(got.Groups[0].Parts, []string{"education", "section:a1", "research"}) ||
		!slices.Equal(got.Groups[1].Parts, []string{"skills", "section:b2"}) {
		t.Fatalf("read back %+v", got)
	}

	// None again.
	if _, err := f.svc.SaveResumeLayout(ctx, settings.ResumeLayout{}); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.svc.ResumeLayout(ctx); got.Groups == nil || len(got.Groups) != 0 {
		t.Fatalf("after clearing: %+v", got)
	}
}

// TestR121_BadLayoutRefused: each group has a heading of 1–80 characters
// and two sections or more, and a section sits in one group only. A refused
// layout leaves the saved one as it was.
func TestR121_BadLayoutRefused(t *testing.T) {
	f := newFixture(t)
	good := settings.ResumeLayout{Groups: []settings.ResumeGroup{{Heading: "Education and Research", Parts: []string{"education", "research"}}}}
	if _, err := f.svc.SaveResumeLayout(ctx, good); err != nil {
		t.Fatal(err)
	}
	many := make([]string, 17)
	for i := range many {
		many[i] = "section:" + strings.Repeat("x", i+1)
	}
	for name, c := range map[string]struct {
		groups []settings.ResumeGroup
		want   string
	}{
		"no heading":      {[]settings.ResumeGroup{{Heading: " \n ", Parts: []string{"education", "research"}}}, "Give each group of sections a heading."},
		"81 characters":   {[]settings.ResumeGroup{{Heading: strings.Repeat("é", 81), Parts: []string{"education", "research"}}}, "Keep a group's heading to 80 characters."},
		"one section":     {[]settings.ResumeGroup{{Heading: "Education", Parts: []string{"education"}}}, "Put two sections or more in a group."},
		"twice in one":    {[]settings.ResumeGroup{{Heading: "Education", Parts: []string{"education", "education"}}}, "A section can be in one group only."},
		"in two groups":   {[]settings.ResumeGroup{{Heading: "A", Parts: []string{"education", "research"}}, {Heading: "B", Parts: []string{"skills", "research"}}}, "A section can be in one group only."},
		"a blank section": {[]settings.ResumeGroup{{Heading: "A", Parts: []string{"education", ""}}}, "Choose sections from your profile."},
		"too many":        {[]settings.ResumeGroup{{Heading: "A", Parts: many}}, "Choose sections from your profile."},
		"a long name":     {[]settings.ResumeGroup{{Heading: "A", Parts: []string{"education", "section:" + strings.Repeat("x", 80)}}}, "Choose sections from your profile."},
	} {
		_, err := f.svc.SaveResumeLayout(ctx, settings.ResumeLayout{Groups: c.groups})
		if apperr.CodeOf(err) != apperr.CodeInvalid || apperr.UserMessage(err) != c.want {
			t.Errorf("%s: err = %v, want %q", name, err, c.want)
		}
	}
	got, err := f.svc.ResumeLayout(ctx)
	if err != nil || len(got.Groups) != 1 || got.Groups[0].Heading != "Education and Research" {
		t.Fatalf("after refusals: %+v, %v", got, err)
	}

	// 80 characters is fine, in any script.
	edge := settings.ResumeLayout{Groups: []settings.ResumeGroup{{Heading: strings.Repeat("é", 80), Parts: []string{"education", "research"}}}}
	if _, err := f.svc.SaveResumeLayout(ctx, edge); err != nil {
		t.Errorf("80 characters: %v", err)
	}
}
