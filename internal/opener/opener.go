// Package opener is the only way LeGaJ opens a link or a file (R33).
//
// V1 opened links through a shell, so a URL like file:///x&cd>pwned.txt
// ran a second command (A8, C7). Here:
//   - only http, https and mailto URLs are opened, re-serialized after
//     parsing, with no user-info and no control characters;
//   - only files inside the data folder or the save folder are opened,
//     once resolved through links and junctions (R57), and only document
//     types LeGaJ produces or reads (an .exe there is still refused);
//   - the target goes straight to ShellExecute, with no shell, so "&" and
//     ">" are just characters.
package opener

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/files"
)

// Launcher hands a validated target to the OS (ShellExecute on Windows).
type Launcher interface {
	Launch(target string) error
}

// MaxURL allows long compose links (a follow-up body, percent-encoded).
const MaxURL = 32 << 10

// openableExt are the file types LeGaJ writes, stores or reads.
var openableExt = map[string]bool{".pdf": true, ".docx": true, ".ics": true, ".txt": true, ".md": true, ".markdown": true}

// Opener validates and opens links, and files in LeGaJ's folders.
type Opener struct {
	roots  files.Roots
	launch Launcher
}

// New creates an opener confined to the folders roots returns: the data
// folder and, once chosen, the save folder.
func New(roots files.Roots, l Launcher) *Opener {
	return &Opener{roots: roots, launch: l}
}

func badLink() error {
	return apperr.New(apperr.CodeInvalid, "LeGaJ only opens web links (https://) and email links (mailto:).")
}

func badFile() error {
	return apperr.New(apperr.CodeInvalid, "LeGaJ only opens documents in your save folder or its own data folder.")
}

// under resolves path and returns it when it lies inside one of the roots,
// not a root itself.
func (o *Opener) under(path string) (string, bool) {
	roots, err := o.roots(context.Background())
	if err != nil {
		return "", false
	}
	return files.Under(path, roots)
}

// inside is under, but a root itself counts too: Show in Explorer opens
// the save folder, and the folder of a file at its top level (R80, R58).
func (o *Opener) inside(path string) (string, bool) {
	roots, err := o.roots(context.Background())
	if err != nil {
		return "", false
	}
	final, err := files.Resolve(path)
	if err != nil {
		return "", false
	}
	for _, root := range roots {
		if r, err := files.Resolve(root); err == nil && files.Contains(r, final) {
			return final, true
		}
	}
	return "", false
}

// OpenURL opens an http, https or mailto link in the user's default app.
func (o *Opener) OpenURL(raw string) error {
	if raw == "" || len(raw) > MaxURL || strings.IndexFunc(raw, unicode.IsControl) >= 0 {
		return badLink()
	}
	u, err := url.Parse(raw) // lower-cases the scheme
	if err != nil || u.User != nil {
		return badLink()
	}
	switch u.Scheme {
	case "http", "https":
		if u.Host == "" || u.Opaque != "" {
			return badLink()
		}
	case "mailto":
		if u.Opaque == "" {
			return badLink()
		}
	default:
		return badLink()
	}
	return o.run(u.String())
}

// OpenFile opens an existing document inside the data or save folder. The
// path opened is the resolved one that was checked.
func (o *Opener) OpenFile(path string) error {
	path, ok := o.under(path)
	if !ok || !openableExt[strings.ToLower(filepath.Ext(path))] {
		return badFile()
	}
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() {
		return apperr.New(apperr.CodeNotFound, "That file isn't there any more.")
	}
	return o.run(path)
}

// OpenFolder opens the data or save folder, or a folder inside one, in
// File Explorer, so the user can attach a letter on an employer's site
// (R22).
func (o *Opener) OpenFolder(path string) error {
	path, ok := o.inside(path)
	if !ok {
		return badFile()
	}
	fi, err := os.Stat(path)
	if err != nil || !fi.IsDir() {
		return apperr.New(apperr.CodeNotFound, "That folder isn't there any more.")
	}
	return o.run(path)
}

func (o *Opener) run(target string) error {
	if err := o.launch.Launch(target); err != nil {
		return apperr.Wrap(err, apperr.CodeInternal, "Windows couldn't open that. Check that a browser or PDF viewer is installed.")
	}
	return nil
}
