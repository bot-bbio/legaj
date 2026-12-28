package onboarding_test

import (
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/onboarding"
	"github.com/bot-bbio/legaj/internal/store"
)

func stepsDone(t *testing.T, f *fixture) map[onboarding.StepID]bool {
	t.Helper()
	st, err := f.svc.State(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return done(st)
}

// TestR65_ResumeStepPendingAfterAFailedRead reproduces the 2026-11-08 bug:
// the resume was stored, its read failed, and the step showed as done.
// Finish is the wizard's only way out, and the clipper is its last step, so
// finishing counts that step done; the others still need their data (R102).
func TestR102_ClipperStepDoneWhenTheWizardFinishes(t *testing.T) {
	f := newFixture(t)
	if stepsDone(t, f)[onboarding.StepClipper] {
		t.Fatal("the clipper step is done before any clip or Finish")
	}
	if err := f.svc.Finish(ctx); err != nil {
		t.Fatal(err)
	}
	for id, ok := range stepsDone(t, f) {
		if want := id == onboarding.StepClipper; ok != want {
			t.Errorf("after Finish, step %s done = %v, want %v", id, ok, want)
		}
	}
}

func TestR65_ResumeStepPendingAfterAFailedRead(t *testing.T) {
	f := newFixture(t)
	now := store.FormatTime(time.Now())
	f.exec(t, `INSERT INTO resume_files (file_name, stored_path, mime_type, sha256, size_bytes, uploaded_at) VALUES ('cv.pdf', 'resumes/a.pdf', 'application/pdf', 'a', 1, ?)`, now)
	// A profile saved by hand, never from a read.
	f.exec(t, `INSERT INTO profile (id, data, updated_at) VALUES (1, '{"fullName":"Ada"}', ?)`, now)
	if stepsDone(t, f)[onboarding.StepResume] {
		t.Fatal("the resume step is done with a stored file and no read")
	}

	// A read saved to the profile records its baseline: now it's done.
	f.exec(t, `UPDATE profile SET last_read = '{"about":"x"}' WHERE id = 1`)
	if !stepsDone(t, f)[onboarding.StepResume] {
		t.Fatal("the resume step is not done after a read was saved")
	}
}

func TestR65_FillInByHandCompletesTheResumeStep(t *testing.T) {
	f := newFixture(t)
	if err := f.svc.FillInByHand(ctx); err != nil {
		t.Fatal(err)
	}
	got := stepsDone(t, f)
	if !got[onboarding.StepResume] {
		t.Fatal("choosing to fill in by hand didn't complete the resume step")
	}
	for id, ok := range got {
		if ok && id != onboarding.StepResume {
			t.Errorf("filling in by hand also completed %s", id)
		}
	}
	st, _ := f.svc.State(ctx)
	if st.Finished {
		t.Fatal("filling in by hand finished the wizard")
	}
}

func TestR65_FolderStepNeedsAChosenPath(t *testing.T) {
	f := newFixture(t)
	for _, v := range []string{`{}`, `{"path":"  "}`, `"C:\\Users"`} {
		f.exec(t, `INSERT INTO settings(key, value) VALUES ('save_folder', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, v)
		if stepsDone(t, f)[onboarding.StepFolder] {
			t.Errorf("save folder %q counts as chosen", v)
		}
	}
	f.exec(t, `UPDATE settings SET value = '{"path":"C:\\Users\\ada\\Documents\\LeGaJ"}' WHERE key = 'save_folder'`)
	if !stepsDone(t, f)[onboarding.StepFolder] {
		t.Fatal("a chosen save folder doesn't complete the step")
	}
}

func TestR65_LetterStepDoneOnceAStyleIsSaved(t *testing.T) {
	f := newFixture(t)
	if stepsDone(t, f)[onboarding.StepLetter] {
		t.Fatal("the letter step is done before any style was saved")
	}
	// The built-in template saved as the user's choice counts.
	f.exec(t, `INSERT INTO settings(key, value) VALUES ('letter_template', '{"source":"builtin"}')`)
	if !stepsDone(t, f)[onboarding.StepLetter] {
		t.Fatal("a saved letter style doesn't complete the step")
	}
}
