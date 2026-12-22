package profile_test

import (
	"database/sql"
	"reflect"
	"testing"

	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/profile"
)

// TestR64_SaveReadRecordsTheBaseline: saving from a read records that
// read's baseline; a later hand edit keeps it, so the edited section is ✎.
func TestR64_SaveReadRecordsTheBaseline(t *testing.T) {
	s, rec := newService(t)
	if last, err := s.LastRead(ctx); err != nil || last != nil {
		t.Fatalf("no profile yet: %v, %v", last, err)
	}
	read := saved()
	reviewed := read
	reviewed.TargetRole = "Analyst"       // not a section a read fills
	reviewed.Summary = "Typed in review." // an edit by hand, made in the review step
	stored, err := s.SaveRead(ctx, reviewed, read)
	if err != nil {
		t.Fatal(err)
	}
	if got := get(t, s); !reflect.DeepEqual(got, stored) {
		t.Fatalf("SaveRead stored %+v, returned %+v", got, stored)
	}
	last, err := s.LastRead(ctx)
	if err != nil || !reflect.DeepEqual(last, profile.Hashes(read)) {
		t.Fatalf("baseline = %v, %v", last, err)
	}
	if n := len(rec.Events()); n != 1 {
		t.Fatalf("%d change events, want 1", n)
	}
	if ch, ok := rec.Events()[0].Payload.(events.Changed); !ok || ch.Entity != events.EntityProfile {
		t.Fatalf("event = %+v", rec.Events()[0])
	}

	edited := stored
	edited.Skills = append(edited.Skills, profile.SkillGroup{Category: "Music", Items: []string{"Harp"}})
	save(t, s, edited)
	if again, _ := s.LastRead(ctx); !reflect.DeepEqual(again, last) {
		t.Fatal("a plain save changed the baseline")
	}
	for _, c := range profile.Compare(get(t, s), reread(), last) {
		if c.Edited != (c.ID == profile.SectionSkills || c.ID == profile.SectionAbout) {
			t.Errorf("%s: edited = %v", c.ID, c.Edited)
		}
	}
}

// TestR64_SaveReadValidates: SaveRead refuses what Save refuses, and
// records nothing.
func TestR64_SaveReadValidates(t *testing.T) {
	s, _ := newService(t)
	bad := saved()
	bad.LinkedIn = "javascript:alert(1)"
	if _, err := s.SaveRead(ctx, bad, saved()); err == nil {
		t.Fatal("invalid profile saved")
	}
	if last, _ := s.LastRead(ctx); last != nil {
		t.Fatalf("baseline recorded for a refused save: %v", last)
	}
}

// TestR64_V2ProfileHasNoBaseline: a profile saved before V3 (or by a
// plain save) has no baseline; a damaged one counts as none.
func TestR64_V2ProfileHasNoBaseline(t *testing.T) {
	s, db := newServiceDB(t)
	storeRaw(t, db, v2)
	if last, err := s.LastRead(ctx); err != nil || last != nil {
		t.Fatalf("V2 baseline = %v, %v", last, err)
	}
	err := db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE profile SET last_read = '{"about": 7, "links": "x"}' WHERE id = 1`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if last, err := s.LastRead(ctx); err != nil || last != nil {
		t.Fatalf("damaged baseline = %v, %v", last, err)
	}
}

func TestR64_IsEmpty(t *testing.T) {
	if !profile.IsEmpty(profile.Profile{TargetRole: "Analyst"}) {
		t.Fatal("a target role alone is not something a read fills")
	}
	if profile.IsEmpty(profile.Profile{Sections: []profile.Section{{Title: "Awards", Items: []string{"Medal"}}}}) {
		t.Fatal("a profile with a section is not empty")
	}
}
