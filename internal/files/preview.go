package files

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/bot-bbio/legaj/internal/apperr"
)

// PreviewPrefix is the URL path the Files tab's preview pane loads from
// (R58): PreviewPrefix + a token Grant handed out.
const PreviewPrefix = "/preview/"

// Preview links last a while and are few: enough for the pane, never a
// growing list.
const (
	previewTTL = 10 * time.Minute
	maxGrants  = 64
)

// previewTypes are the files the pane shows, with the type each is served
// as. Markdown is served as plain text: the pane shows it, never runs it.
var previewTypes = map[string]string{
	".pdf":      "application/pdf",
	".txt":      "text/plain; charset=utf-8",
	".md":       "text/plain; charset=utf-8",
	".markdown": "text/plain; charset=utf-8",
}

// SaveFolder returns the save folder and whether the user has chosen it.
type SaveFolder func(ctx context.Context) (path string, chosen bool, err error)

// Previews hands out short-lived links for the preview pane and serves
// them: only a PDF, text or Markdown file inside the save folder, checked
// again on every request, after links and junctions (R58, R57).
type Previews struct {
	folder SaveFolder
	now    func() time.Time

	mu     sync.Mutex
	grants map[string]grant
}

type grant struct {
	path    string
	expires time.Time
}

// NewPreviews returns the previews of files in the save folder.
func NewPreviews(folder SaveFolder, now func() time.Time) *Previews {
	return &Previews{folder: folder, now: now, grants: map[string]grant{}}
}

// Grant returns the URL path that previews the file at path.
func (p *Previews) Grant(ctx context.Context, path string) (string, error) {
	final, err := p.check(ctx, path)
	if err != nil {
		return "", err
	}
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", apperr.Wrap(err, apperr.CodeInternal, apperr.GenericMessage)
	}
	token := hex.EncodeToString(b[:])
	now := p.now()
	p.mu.Lock()
	defer p.mu.Unlock()
	oldest := ""
	for t, g := range p.grants {
		if !now.Before(g.expires) {
			delete(p.grants, t)
		} else if oldest == "" || g.expires.Before(p.grants[oldest].expires) {
			oldest = t
		}
	}
	if len(p.grants) >= maxGrants {
		delete(p.grants, oldest)
	}
	p.grants[token] = grant{path: final, expires: now.Add(previewTTL)}
	return PreviewPrefix + token, nil
}

// check resolves path and refuses anything but a previewable file inside
// the chosen save folder.
func (p *Previews) check(ctx context.Context, path string) (string, error) {
	dir, chosen, err := p.folder(ctx)
	if err != nil {
		return "", err
	}
	if !chosen {
		return "", apperr.New(apperr.CodeInvalid, "Choose a save folder first.")
	}
	final, ok := Under(path, []string{dir})
	if !ok {
		return "", apperr.New(apperr.CodeInvalid, "LeGaJ only previews files in your save folder.")
	}
	if _, ok := previewTypes[strings.ToLower(filepath.Ext(final))]; !ok {
		return "", apperr.New(apperr.CodeInvalid, "LeGaJ previews PDFs and text files.")
	}
	if fi, err := os.Lstat(final); err != nil || !fi.Mode().IsRegular() {
		return "", apperr.New(apperr.CodeNotFound, "That file isn't there any more.")
	}
	return final, nil
}

func (p *Previews) lookup(token string) (string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	g, ok := p.grants[token]
	if !ok {
		return "", false
	}
	if !p.now().Before(g.expires) {
		delete(p.grants, token)
		return "", false
	}
	return g.path, true
}

// ServeHTTP serves a granted preview, checked again: still a file of its
// type, still inside the save folder, still the same path. Anything else
// is 404, and only GET and HEAD are answered.
func (p *Previews) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	token, ok := strings.CutPrefix(r.URL.Path, PreviewPrefix)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	granted, ok := p.lookup(token)
	if !ok {
		http.NotFound(w, r)
		return
	}
	final, err := p.check(r.Context(), granted)
	if err != nil || !strings.EqualFold(final, granted) {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(final)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	contentType := previewTypes[strings.ToLower(filepath.Ext(final))]
	h.Set("Content-Type", contentType)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	if strings.HasPrefix(contentType, "text/") {
		h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	}
	http.ServeContent(w, r, "", fi.ModTime(), f)
}
