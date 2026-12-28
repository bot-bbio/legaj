package pipeline_test

import (
	"strings"
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/pipeline"
)

func ptr(s string) *string { return &s }

// edit is a Details form that sends every field it holds.
func edit(company, role, url string) pipeline.Edit {
	return pipeline.Edit{Company: ptr(company), Role: ptr(role), Location: ptr("Remote"), URL: ptr(url), Notes: ptr("met at a meetup")}
}

// TestR51_EveryFieldRoundTrips: company, role, location, link, date added,
// description and notes are all saved, and the stage history keeps its own
// times (R51).
func TestR51_EveryFieldRoundTrips(t *testing.T) {
	sf := newSvc(t)
	id := sf.add(t, "Acme", "Dev", "https://jobs.example/1")
	eventsBefore := sf.events(t, id)
	added := time.Date(2026, 10, 2, 11, 0, 0, 0, time.UTC)

	res, err := sf.svc.Update(ctx, id, pipeline.Edit{
		Company: ptr("  Globex  "), Role: ptr("Senior Dev"), Location: ptr("Lyon, France"),
		URL:         ptr("https://careers.globex.example/jobs/7?utm_source=x"),
		CreatedAt:   added.Format(time.RFC3339),
		Description: ptr("Build the engines.\nShip them."),
		Notes:       ptr("Line one.\nLine two, café."),
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.DuplicateOf != 0 {
		t.Fatalf("duplicate = %d, want none", res.DuplicateOf)
	}
	a, err := sf.svc.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if a.Company != "Globex" || a.Role != "Senior Dev" || a.Location != "Lyon, France" ||
		a.URL != "https://careers.globex.example/jobs/7?utm_source=x" || a.CanonicalURL != "https://careers.globex.example/jobs/7" ||
		!a.CreatedAt.Equal(added) || a.Description != "Build the engines.\nShip them." || a.Notes != "Line one.\nLine two, café." {
		t.Fatalf("saved %+v", a)
	}
	if res.Application.ID != id || res.Application.Company != "Globex" {
		t.Fatalf("result %+v, want the saved row", res.Application)
	}
	after := sf.events(t, id)
	if len(after) != len(eventsBefore) || !after[0].At.Equal(eventsBefore[0].At) {
		t.Fatalf("stage events changed: %+v -> %+v", eventsBefore, after)
	}
}

// TestR51_DescriptionKeptUnlessSent: a form that doesn't send the
// description leaves it alone (R16, A9).
func TestR51_DescriptionKeptUnlessSent(t *testing.T) {
	sf := newSvc(t)
	id := sf.add(t, "", "Dev", "")
	res, err := sf.svc.Update(ctx, id, edit("  Acme  ", "Dev", ""))
	if err != nil {
		t.Fatal(err)
	}
	// A user-set company clears "Needs company" (R19).
	if res.Application.Company != "Acme" || res.Application.Description != "JD for " {
		t.Fatalf("app = %+v; the description must survive an edit that doesn't send it", res.Application)
	}
}

// TestR51_AnEditKeepsWhatItDoesntSend: a field the form leaves out keeps
// its stored value. A job page opened before clip enrichment filled the
// company and role, then saved with only a note, must not empty them: the
// enrichment never runs again (D31, G3-S2-2).
func TestR51_AnEditKeepsWhatItDoesntSend(t *testing.T) {
	sf := newSvc(t)
	res, err := sf.svc.AddClip(ctx, pipeline.ClipInput{URL: "https://example.com/7"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sf.svc.FillMissing(ctx, res.ID, pipeline.Found{Company: "Contoso", Role: "Analyst", Location: "Remote"}); err != nil {
		t.Fatal(err)
	}
	saved, err := sf.svc.Update(ctx, res.ID, pipeline.Edit{Notes: ptr("Called Mia.")})
	if err != nil {
		t.Fatal(err)
	}
	a := saved.Application
	if a.Company != "Contoso" || a.Role != "Analyst" || a.Location != "Remote" || a.URL != "https://example.com/7" || a.Notes != "Called Mia." {
		t.Fatalf("saved %+v: only the note was sent, so only the note may change", a)
	}
	// An empty value that is sent does empty the field: the user cleared it.
	cleared, err := sf.svc.Update(ctx, res.ID, pipeline.Edit{Location: ptr("")})
	if err != nil {
		t.Fatal(err)
	}
	if cleared.Application.Location != "" || cleared.Application.Company != "Contoso" || cleared.Application.Notes != "Called Mia." {
		t.Fatalf("saved %+v: the sent empty location clears only the location", cleared.Application)
	}
}

func TestR51_NotesUpTo10000Characters(t *testing.T) {
	sf := newSvc(t)
	id := sf.add(t, "Acme", "Dev", "")
	e := edit("Acme", "Dev", "")
	e.Notes = ptr(strings.Repeat("é\n", 5000)) // 10,000 characters, 15,000 bytes
	if _, err := sf.svc.Update(ctx, id, e); err != nil {
		t.Fatalf("10,000 characters refused: %v", err)
	}
	e.Notes = ptr(*e.Notes + "x")
	if _, err := sf.svc.Update(ctx, id, e); apperr.CodeOf(err) != apperr.CodeInvalid {
		t.Fatalf("10,001 characters: err = %v, want invalid", err)
	}
	if a, _ := sf.svc.Get(ctx, id); len([]rune(a.Notes)) != 9999 { // the trailing newline is trimmed
		t.Fatalf("notes are %d characters after a refused edit, want the earlier 9,999", len([]rune(a.Notes)))
	}
}

func TestR51_LinkMustBeHTTP(t *testing.T) {
	sf := newSvc(t)
	id := sf.add(t, "Acme", "Dev", "https://jobs.example/1")
	for _, bad := range []string{"javascript:alert(1)", "ftp://jobs.example/1", "file:///C:/Windows/notepad.exe", "jobs.example/1", "https://user:pw@jobs.example/1"} {
		if _, err := sf.svc.Update(ctx, id, edit("Acme", "Dev", bad)); apperr.CodeOf(err) != apperr.CodeInvalid {
			t.Errorf("%q: err = %v, want invalid", bad, err)
		}
	}
	if a, _ := sf.svc.Get(ctx, id); a.URL != "https://jobs.example/1" {
		t.Fatalf("a refused link was saved: %q", a.URL)
	}
	// No link at all is allowed.
	res, err := sf.svc.Update(ctx, id, edit("Acme", "Dev", ""))
	if err != nil || res.Application.URL != "" || res.Application.CanonicalURL != "" {
		t.Fatalf("clearing the link: %+v, %v", res.Application, err)
	}
}

// TestR51_DuplicateLinkOffersThatRow: an edited link another live row
// already has (after canonicalizing) saves nothing and names that row
// (R15). A deleted row's link doesn't count, nor does the row's own.
func TestR51_DuplicateLinkOffersThatRow(t *testing.T) {
	sf := newSvc(t)
	other := sf.add(t, "Acme", "Dev", "https://jobs.example/1")
	id := sf.add(t, "Globex", "QA", "https://jobs.example/2")
	before, _ := sf.svc.Get(ctx, id)

	res, err := sf.svc.Update(ctx, id, edit("Globex", "QA lead", "https://www.jobs.example/1/?utm_campaign=x#top"))
	if err != nil {
		t.Fatal(err)
	}
	if res.DuplicateOf != other {
		t.Fatalf("duplicate = %d, want row %d", res.DuplicateOf, other)
	}
	if a, _ := sf.svc.Get(ctx, id); a.URL != before.URL || a.Role != before.Role {
		t.Fatalf("the row changed although its link is a duplicate: %+v", a)
	}

	// Its own link, sent back unchanged, is no duplicate.
	if res, err := sf.svc.Update(ctx, id, edit("Globex", "QA lead", "https://jobs.example/2")); err != nil || res.DuplicateOf != 0 {
		t.Fatalf("own link: %+v, %v", res, err)
	}
	// Once the other row is deleted, its link is free.
	if _, err := sf.svc.Delete(ctx, []int64{other}); err != nil {
		t.Fatal(err)
	}
	if res, err := sf.svc.Update(ctx, id, edit("Globex", "QA lead", "https://jobs.example/1")); err != nil || res.DuplicateOf != 0 {
		t.Fatalf("a deleted row's link: %+v, %v", res, err)
	}
}

// TestR51_LongClippedLinkSurvivesAnEdit: a clipped page's address may be
// longer than a typed one may (8,192 vs 2,048); saving the form without
// changing it keeps it.
func TestR51_LongClippedLinkSurvivesAnEdit(t *testing.T) {
	sf := newSvc(t)
	long := "https://careers.example.com/42?" + strings.Repeat("q=1&", 1000)
	res, err := sf.svc.AddClip(ctx, pipeline.ClipInput{URL: long, Company: "Acme", Role: "Dev"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sf.svc.Update(ctx, res.ID, edit("Acme", "Dev", long)); err != nil {
		t.Fatalf("unchanged clipped link refused: %v", err)
	}
	if _, err := sf.svc.Update(ctx, res.ID, edit("Acme", "Dev", long+"&new=1")); apperr.CodeOf(err) != apperr.CodeInvalid {
		t.Fatalf("a new link over 2,048 characters: err = %v, want invalid", err)
	}
}

// TestR51_DateAdded: "Date added" sets created_at; empty keeps it; a date
// in the future or before 2000, or not a date, is refused.
func TestR51_DateAdded(t *testing.T) {
	sf := newSvc(t)
	id := sf.add(t, "Acme", "Dev", "")
	orig, _ := sf.svc.Get(ctx, id)
	if _, err := sf.svc.Update(ctx, id, edit("Acme", "Dev", "")); err != nil {
		t.Fatal(err)
	}
	if a, _ := sf.svc.Get(ctx, id); !a.CreatedAt.Equal(orig.CreatedAt) {
		t.Fatalf("an empty date changed created_at to %v", a.CreatedAt)
	}
	for _, bad := range []string{"tomorrow", "2026-10-02", sf.t0.Add(48 * time.Hour).Format(time.RFC3339), "1999-12-31T23:00:00Z"} {
		e := edit("Acme", "Dev", "")
		e.CreatedAt = bad
		if _, err := sf.svc.Update(ctx, id, e); apperr.CodeOf(err) != apperr.CodeInvalid {
			t.Errorf("%q: err = %v, want invalid", bad, err)
		}
	}
}

func TestR51_EditEmitsAChange(t *testing.T) {
	sf := newSvc(t)
	id := sf.add(t, "Acme", "Dev", "")
	before := len(sf.rec.Events())
	if _, err := sf.svc.Update(ctx, id, edit("Acme", "Dev", "")); err != nil {
		t.Fatal(err)
	}
	evs := sf.rec.Events()[before:]
	if len(evs) != 1 {
		t.Fatalf("%d events, want 1", len(evs))
	}
	if ch, ok := evs[0].Payload.(events.Changed); !ok || ch.Entity != events.EntityApplication || !eq(ch.IDs, []int64{id}) {
		t.Fatalf("event %+v, want an application change for %d", evs[0], id)
	}
}

func TestR51_EditMissingRow(t *testing.T) {
	sf := newSvc(t)
	id := sf.add(t, "Acme", "Dev", "")
	if _, err := sf.svc.Delete(ctx, []int64{id}); err != nil {
		t.Fatal(err)
	}
	for _, target := range []int64{id, 9999} {
		if _, err := sf.svc.Update(ctx, target, edit("Acme", "Dev", "")); apperr.CodeOf(err) != apperr.CodeNotFound {
			t.Errorf("row %d: err = %v, want not found", target, err)
		}
	}
}
