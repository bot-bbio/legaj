package main

import (
	"os"
	"strings"
	"testing"
)

// TestR41_PublicDocs keeps the public docs in place: the MIT license with
// the author's copyright, a product README with its four sections and the
// credit, the privacy notice and the install guide.
func TestR41_PublicDocs(t *testing.T) {
	read := func(name string) string {
		t.Helper()
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("%s is missing: %v", name, err)
		}
		return string(b)
	}
	want := map[string][]string{
		"LICENSE":    {"MIT License", "Copyright (c) 2026 Roberto Montero", "WITHOUT WARRANTY OF ANY KIND"},
		"README.md":  {"## Mission", "## Setup", "## Usage", "## Architecture", "Roberto Montero", "linkedin.com/in/alvvays", "PRIVACY.md", "INSTALL.md"},
		"PRIVACY.md": {"Gemini", "Free tier", "Paid tier", "Credential Manager", "GitHub", "update check", "Clipping a job can also reach Gemini", "your name, if the page shows it", "in its autofill store", "The letter itself is never saved", "the letter as it stands", "the letter's focus", "the note you set for your own template", "your instruction, which LeGaJ doesn't save", "Nothing is saved there before you choose", "Your save folder is never deleted", "Guide it, for a follow-up email", "No profile, job description, notes or contact details go with it", "The recipient's address is never sent", "The Gmail address is stored in LeGaJ's database on this computer and goes into the Gmail link you open"},
		"INSTALL.md": {"More info", "Run anyway", "SHA-256", "LOCALAPPDATA", "(docs/img/smartscreen-1.png)", "(docs/img/smartscreen-2.png)"},
	}
	// The install guide's SmartScreen screenshots exist (R41).
	for _, img := range []string{"docs/img/smartscreen-1.png", "docs/img/smartscreen-2.png"} {
		read(img)
	}
	for name, phrases := range want {
		text := read(name)
		for _, p := range phrases {
			if !strings.Contains(text, p) {
				t.Errorf("%s doesn't contain %q", name, p)
			}
		}
	}
	// The README describes LeGaJ as it is: no leftovers from the Python/Fyne app.
	readme := read("README.md")
	for _, stale := range []string{"Fyne", "Python", "reportlab", "install_mac.sh"} {
		if strings.Contains(readme, stale) {
			t.Errorf("README.md still mentions %q (V1)", stale)
		}
	}
}

// TestR75_DocsAgree keeps the facts the Help tab shares with the README and
// the privacy notice in step: where LeGaJ keeps its data and your
// documents, where the key is, how Google may use what Gemini gets, and the
// daily model listing. A fact changed in one place fails here until the
// others say it too.
func TestR75_DocsAgree(t *testing.T) {
	read := func(name string) string {
		t.Helper()
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("%s is missing: %v", name, err)
		}
		// Line breaks and indentation don't change what a page says.
		return strings.Join(strings.Fields(string(b)), " ")
	}
	help := "frontend/src/views/Help.svelte"
	// Help and the wizard's Welcome step show the disclaimer from here (R102).
	disclaimer := "frontend/src/lib/disclaimer.ts"
	docs := map[string]string{}
	for _, name := range []string{help, disclaimer, "README.md", "PRIVACY.md"} {
		docs[name] = read(name)
	}
	all := []string{help, "README.md", "PRIVACY.md"}
	helpAndPrivacy := []string{help, "PRIVACY.md"}
	shared := []struct {
		phrase string
		in     []string
	}{
		{`%LOCALAPPDATA%\LeGaJ`, all},
		{"Credential Manager", all},
		{"Cover Letters", all},
		{"Resumes", all},
		{"Old Docs", all},
		{"never writes over a file", helpAndPrivacy},
		{"email, phone", helpAndPrivacy},
		{"Free tier", helpAndPrivacy},
		{"Paid tier", helpAndPrivacy},
		{"human reviewers", helpAndPrivacy},
		{"which models your key can use", helpAndPrivacy},
		{"saves the job and closes itself", []string{help, "README.md"}}, // the clipper (R100)
		{"LeGaJ has to be running for the clipper to work.", []string{help, "README.md"}}, // R102
		// The AI disclaimer (R102), word for word.
		{"AI and the Internet are inherently dangerous. Any tool that inputs unverified information from the web is vulnerable to prompt injection. Use at your own risk.", []string{disclaimer, "README.md", "PRIVACY.md"}},
		{"Read every letter and answer before you send it. LeGaJ never sends or submits anything for you.", []string{disclaimer, "README.md", "PRIVACY.md"}},
		// What a clip missing its company or role sends Gemini (R102, D31).
		{"company or role", helpAndPrivacy},
		{"with your email and phone number removed", helpAndPrivacy},
	}
	for _, s := range shared {
		for _, name := range s.in {
			if !strings.Contains(docs[name], s.phrase) {
				t.Errorf("%s doesn't say %q, which the other docs do", name, s.phrase)
			}
		}
	}
}

// TestR102_NoStartWithWindows: Start with Windows is gone (D79), so no page
// or doc offers it. The uninstaller still deletes an old Run value.
func TestR102_NoStartWithWindows(t *testing.T) {
	for _, name := range []string{
		"README.md", "INSTALL.md", "PRIVACY.md", "docs/RELEASE_CHECKLIST.md",
		"frontend/src/views/Help.svelte", "frontend/src/views/Settings.svelte",
		"frontend/src/views/Onboarding/Bookmarklet.svelte",
	} {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("%s is missing: %v", name, err)
		}
		text := strings.ToLower(strings.Join(strings.Fields(string(b)), " "))
		for _, phrase := range []string{"start legaj with windows", "start with windows"} {
			if strings.Contains(text, phrase) {
				t.Errorf("%s still says %q", name, phrase)
			}
		}
	}
}
