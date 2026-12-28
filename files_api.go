package main

import (
	"net/http"
	"path/filepath"

	"github.com/bot-bbio/legaj/internal/files"
	"github.com/bot-bbio/legaj/internal/savefolder"
)

// FilesAPI is the Files tab (R58): the save folder's files, and what can
// be done with one. Every path is checked again in Go, after links and
// junctions: inside the save folder or LeGaJ's data folder (R57).
type FilesAPI struct{ app *App }

// copyDialog asks where Copy to… puts a file.
var copyDialog = fileDialog{Title: "Copy to", Folder: true}

// CopyResult is Copy to…'s outcome; Cancelled means the dialog was closed.
type CopyResult struct {
	Cancelled bool   `json:"cancelled"`
	Path      string `json:"path"`
}

// ListFiles lists the save folder and its subfolders, newest first, with
// the job each letter belongs to.
func (f *FilesAPI) ListFiles() (savefolder.Listing, error) {
	_, svc, err := f.app.services()
	if err != nil {
		return savefolder.Listing{}, err
	}
	l, err := svc.SaveFolder.Files(f.app.ctx)
	return l, f.app.public("FilesAPI.ListFiles", err)
}

// PreviewFile returns the URL path the preview pane loads a PDF, text or
// Markdown file in the save folder from.
func (f *FilesAPI) PreviewFile(path string) (string, error) {
	c, _, err := f.app.services()
	if err != nil {
		return "", err
	}
	url, err := c.Previews.Grant(f.app.ctx, path)
	return url, f.app.public("FilesAPI.PreviewFile", err)
}

// OpenFile opens a file in its default app.
func (f *FilesAPI) OpenFile(path string) error {
	c, _, err := f.app.services()
	if err != nil {
		return err
	}
	return f.app.public("FilesAPI.OpenFile", c.Opener.OpenFile(path))
}

// ShowInExplorer opens the folder holding a file.
func (f *FilesAPI) ShowInExplorer(path string) error {
	c, _, err := f.app.services()
	if err != nil {
		return err
	}
	return f.app.public("FilesAPI.ShowInExplorer", c.Opener.OpenFolder(filepath.Dir(path)))
}

// RenameFile gives a file a new name in its folder, never over another
// file, and returns its new path. A letter or resume copy LeGaJ keeps
// stays known under the new name; if that can't be recorded, the old name
// comes back, so the file and its record never disagree.
func (f *FilesAPI) RenameFile(path, name string) (string, error) {
	_, svc, err := f.app.services()
	if err != nil {
		return "", err
	}
	old, _ := files.Resolve(path) // a path Rename refuses, it explains
	renamed, err := svc.Files.Rename(f.app.ctx, path, name)
	if err != nil {
		return "", f.app.public("FilesAPI.RenameFile", err)
	}
	if err := svc.SaveFolder.Renamed(f.app.ctx, old, renamed); err != nil {
		_, _ = svc.Files.Rename(f.app.ctx, renamed, filepath.Base(old))
		return "", f.app.public("FilesAPI.RenameFile", err)
	}
	return renamed, nil
}

// DeleteFile sends a file to the Recycle Bin. On a drive without one it
// deletes nothing and returns files.no_recycle_bin, so the UI can ask
// before DeleteFilePermanently.
func (f *FilesAPI) DeleteFile(path string) error {
	_, svc, err := f.app.services()
	if err != nil {
		return err
	}
	return f.app.public("FilesAPI.DeleteFile", svc.Files.Delete(f.app.ctx, path))
}

// DeleteFilePermanently deletes a file for good, after the user said yes
// on a drive without a Recycle Bin.
func (f *FilesAPI) DeleteFilePermanently(path string) error {
	_, svc, err := f.app.services()
	if err != nil {
		return err
	}
	return f.app.public("FilesAPI.DeleteFilePermanently", svc.Files.DeletePermanently(f.app.ctx, path))
}

// CopyFileTo asks for a folder and copies a file there, beside any file
// with the same name.
func (f *FilesAPI) CopyFileTo(path string) (CopyResult, error) {
	_, svc, err := f.app.services()
	if err != nil {
		return CopyResult{}, err
	}
	dir, err := f.app.pickFile(f.app.ctx, copyDialog)
	if err != nil {
		return CopyResult{}, f.app.public("FilesAPI.CopyFileTo", err)
	}
	if dir == "" {
		return CopyResult{Cancelled: true}, nil
	}
	copied, err := svc.Files.CopyTo(f.app.ctx, path, dir)
	return CopyResult{Path: copied}, f.app.public("FilesAPI.CopyFileTo", err)
}

// previewHandler serves the Files tab's previews (files.PreviewPrefix,
// R58) once the app is ready; every other request the assets don't hold
// is 404.
type previewHandler struct{ app *App }

func (h previewHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c, _, err := h.app.services()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	c.Previews.ServeHTTP(w, r)
}
