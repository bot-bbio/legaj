package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/bot-bbio/legaj/internal/ai"
	"github.com/bot-bbio/legaj/internal/ai/aitest"
	"github.com/bot-bbio/legaj/internal/core"
	"github.com/bot-bbio/legaj/internal/events"
	"github.com/bot-bbio/legaj/internal/letters"
	"github.com/bot-bbio/legaj/internal/profile"
	"github.com/bot-bbio/legaj/internal/secrets"
	"github.com/bot-bbio/legaj/internal/testenv"
)

// sentinelLetter is a line only the user's original letter holds.
const sentinelLetter = "SENTINEL-LETTER-LINE I rebuilt the Jacquard loom controller"

// TestR71_LetterTemplateThroughTheBindings: a pasted or uploaded letter
// becomes a template draft; the saved template is what letters follow;
// and the original letter is in no file LeGaJ wrote (byte scan).
func TestR71_LetterTemplateThroughTheBindings(t *testing.T) {
	dir := testenv.Isolate(t)
	fake := &aitest.Fake{Respond: func(ai.Request) (string, error) {
		b, err := json.Marshal(map[string]string{"template": "Dear Hiring Team,\n\nI am Grace Hopper (grace.sentinel@example.org) and I write about the [Target Role] role.\n\nSincerely,\n\nGrace Hopper"})
		return string(b), err
	}}
	c, st, err := core.Boot(context.Background(), core.Options{
		Dir: dir, Now: time.Now, Emitter: &events.Recorder{},
		Secrets: secrets.NewMemory(), Autostart: noAutostart{}, AI: fake,
		KeyTester: func(context.Context, string) error { return nil },
		Exe:       func() (string, error) { return `C:\LeGaJ\legaj.exe`, nil },
		Launcher:  &launches{},
	})
	if err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	closeCore := func() { once.Do(func() { _ = c.Close() }) }
	t.Cleanup(closeCore)
	app := NewApp()
	app.ctx = context.Background()
	app.updates = noUpdates{}
	var asked []fileDialog
	picked := ""
	app.pickFile = func(_ context.Context, d fileDialog) (string, error) {
		asked = append(asked, d)
		return picked, nil
	}
	app.setStartup(c, toStartupView(st))
	close(app.booted)
	api := &LettersAPI{app: app}
	prof := &ProfileAPI{app: app}
	if _, err := prof.SaveProfile(profile.Profile{
		FullName: "Grace Hopper", Email: "grace.sentinel@example.org", Summary: "Compiler pioneer.",
		Experiences: []profile.Experience{{Company: "Glassdoor", Title: "Engineer"}},
	}); err != nil {
		t.Fatal(err)
	}

	if got, err := api.LetterTemplate(); err != nil || got != letters.BuiltIn() || api.BuiltInLetterTemplate() != letters.BuiltIn() {
		t.Fatalf("nothing saved: %+v, %v; want the built-in", got, err)
	}
	up, err := api.TemplateFromLetterFile() // the user closes the dialog
	if err != nil || !up.Cancelled || up.Draft.Flags == nil || len(fake.Requests()) != 0 {
		t.Fatalf("cancelled upload: %+v, %v, %d requests", up, err, len(fake.Requests()))
	}
	if len(asked) != 1 || asked[0] != letterDialog {
		t.Fatalf("dialogs shown: %+v, want the letter dialog", asked)
	}

	letterFile := filepath.Join(t.TempDir(), "my letter.txt")
	if err := os.WriteFile(letterFile, []byte("Dear team,\n\n"+sentinelLetter+".\n\nSincerely,\nGrace Hopper\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	picked = letterFile
	up, err = api.TemplateFromLetterFile()
	if err != nil || up.Cancelled || strings.Contains(up.Draft.Text, "Grace") || strings.Contains(up.Draft.Text, "sentinel") {
		t.Fatalf("uploaded letter: %+v, %v", up, err)
	}
	pasted, err := api.TemplateFromLetterText("Pasted: " + sentinelLetter)
	if err != nil || pasted.Text != up.Draft.Text {
		t.Fatalf("pasted letter: %+v, %v", pasted, err)
	}
	for _, req := range fake.Requests() {
		if !strings.Contains(req.Parts[0].Text, sentinelLetter) {
			t.Fatalf("the letter wasn't sent: %q", req.Parts[0].Text)
		}
	}
	if flags, err := api.CheckLetterTemplate(up.Draft.Text + "\nlinkedin.com/in/grace"); err != nil || len(flags) != 1 {
		t.Fatalf("flags = %+v, %v; want the line below the name", flags, err)
	}
	// The profile's employer may be named, a site it doesn't name may not
	// (G3-CR1).
	if flags, err := api.CheckLetterTemplate("At Glassdoor, I ran the data team.\nI saw it on Indeed."); err != nil || len(flags) != 1 || flags[0].Line != 2 {
		t.Fatalf("flags = %+v, %v; want only the Indeed line", flags, err)
	}
	saved, err := api.SaveLetterTemplate(letters.Template{Source: letters.TemplateOwn, Text: up.Draft.Text})
	if err != nil || saved.Source != letters.TemplateOwn {
		t.Fatalf("save: %+v, %v", saved, err)
	}
	if got, err := api.LetterTemplate(); err != nil || got != saved {
		t.Fatalf("read back %+v, %v; want %+v", got, err, saved)
	}

	closeCore()
	utf16le := func(s string) []byte {
		var b []byte
		for _, u := range utf16.Encode([]rune(s)) {
			b = append(b, byte(u), byte(u>>8))
		}
		return b
	}
	files, sawTemplate := 0, false
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		files++
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sawTemplate = sawTemplate || bytes.Contains(data, []byte("I write about the [Target Role] role."))
		if bytes.Contains(data, []byte(sentinelLetter)) || bytes.Contains(data, utf16le(sentinelLetter)) {
			t.Errorf("the original letter is in %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files < 2 || !sawTemplate {
		t.Fatalf("scanned %d files, saw the saved template: %v; the scan can't see the database", files, sawTemplate)
	}
}
