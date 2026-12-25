package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/ai"
	"github.com/bot-bbio/legaj/internal/ai/aitest"
	"github.com/bot-bbio/legaj/internal/core"
	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/secrets"
	"github.com/bot-bbio/legaj/internal/testenv"
)

// resumeReply is a resume read with one bad link among good fields.
func resumeReply(ai.Request) (string, error) {
	b, err := json.Marshal(map[string]any{
		"fullName": "Ada Lovelace", "email": "ada@example.com", "phone": "", "location": "London",
		"headline": "", "summary": "",
		"links": []any{
			map[string]any{"label": "Mail", "url": "mailto:ada@example.com"},
			map[string]any{"label": "Code", "url": "github.com/ada"},
		},
		"experiences": []any{}, "education": []any{}, "projects": []any{}, "research": []any{}, "skills": []any{}, "sections": []any{},
	})
	return string(b), err
}

// TestR62_ImportListsWhatWasLeftOut: the binding hands the review step the
// draft and its issues, here for a text resume (R61), and an empty list,
// never null, when there is nothing to report.
func TestR62_ImportListsWhatWasLeftOut(t *testing.T) {
	c, st, err := core.Boot(context.Background(), core.Options{
		Dir: testenv.Isolate(t), Now: time.Now, Emitter: &events.Recorder{},
		Secrets: secrets.NewMemory(), Autostart: noAutostart{}, AI: &aitest.Fake{Respond: resumeReply},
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
	app.setStartup(c, toStartupView(st))
	close(app.booted)

	txt := filepath.Join(t.TempDir(), "Ada Lovelace.txt")
	if err := os.WriteFile(txt, []byte("Ada Lovelace\nada@example.com\nmailto:ada@example.com\ngithub.com/ada\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	app.pickFile = func(context.Context, fileDialog) (string, error) { return txt, nil }
	onb := &OnboardingAPI{app: app}

	out, err := onb.UploadResume()
	if err != nil || out.ParseError != "" || out.Draft == nil {
		t.Fatalf("upload = %+v, %v", out, err)
	}
	if out.Draft.FullName != "Ada Lovelace" || out.Draft.GitHub != "https://github.com/ada" {
		t.Fatalf("draft = %+v", out.Draft)
	}
	if len(out.Issues) != 1 || out.Issues[0].Section != "Links" || !strings.Contains(out.Issues[0].What, "mailto:") {
		t.Fatalf("issues = %+v", out.Issues)
	}
	again, err := onb.ParseResume(out.File.ID)
	if err != nil || len(again.Issues) != 1 {
		t.Fatalf("re-read = %+v, %v", again, err)
	}

	replaced, err := (&ProfileAPI{app: app}).UploadNewResume()
	if err != nil || replaced.Cancelled || replaced.File.ID == 0 {
		t.Fatalf("replace = %+v, %v", replaced, err)
	}
	app.pickFile = func(context.Context, fileDialog) (string, error) { return "", nil } // the user cancels
	cancelled, err := onb.UploadResume()
	if err != nil || !cancelled.Cancelled {
		t.Fatalf("cancel = %+v, %v", cancelled, err)
	}
	notReplaced, err := (&ProfileAPI{app: app}).UploadNewResume()
	if err != nil || !notReplaced.Cancelled {
		t.Fatalf("cancelled replace = %+v, %v", notReplaced, err)
	}
	for name, v := range map[string]ResumeImport{"cancelled": cancelled, "replaced": replaced, "replace cancelled": notReplaced} {
		b, _ := json.Marshal(v)
		if !strings.Contains(string(b), `"issues":[]`) {
			t.Errorf("%s: %s, want an empty issues list", name, b)
		}
	}
}
