package main

import (
	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/documents"
	"github.com/bot-bbio/legaj/internal/savefolder"
)

// SaveFolderPick is a folder picked in the dialog, turned into the folder
// it saves to (R101) and checked; Cancelled means the dialog was closed.
// Current means the pick is the save folder already, or inside it: nothing
// changes.
type SaveFolderPick struct {
	Cancelled bool             `json:"cancelled"`
	Current   bool             `json:"current"`
	Check     savefolder.Check `json:"check"`
}

// SaveFolder returns the save folder, or the default while none is chosen
// (R54).
func (s *SettingsAPI) SaveFolder() (savefolder.Folder, error) {
	_, svc, err := s.app.services()
	if err != nil {
		return savefolder.Folder{}, err
	}
	f, err := svc.SaveFolder.Current(s.app.ctx)
	return f, s.app.public("SettingsAPI.SaveFolder", err)
}

// ShowSaveFolder opens the save folder in File Explorer (R80).
func (s *SettingsAPI) ShowSaveFolder() error {
	c, svc, err := s.app.services()
	if err != nil {
		return err
	}
	f, err := svc.SaveFolder.Current(s.app.ctx)
	if err != nil {
		return s.app.public("SettingsAPI.ShowSaveFolder", err)
	}
	if !f.Chosen {
		return apperr.New(apperr.CodeNotFound, "Choose a save folder first.")
	}
	return s.app.public("SettingsAPI.ShowSaveFolder", c.Opener.OpenFolder(f.Path))
}

// CheckSaveFolder says whether LeGaJ can save to a folder and whether it
// syncs to the cloud, without creating anything.
func (s *SettingsAPI) CheckSaveFolder(path string) (savefolder.Check, error) {
	_, svc, err := s.app.services()
	if err != nil {
		return savefolder.Check{}, err
	}
	return svc.SaveFolder.Check(path), nil
}

// PickSaveFolder shows the folder dialog and checks the folder the pick
// saves to: a LeGaJ folder inside it, unless it is or holds one (R101).
func (s *SettingsAPI) PickSaveFolder() (SaveFolderPick, error) {
	_, svc, err := s.app.services()
	if err != nil {
		return SaveFolderPick{}, err
	}
	path, err := s.app.pickFile(s.app.ctx, folderDialog)
	if err != nil {
		return SaveFolderPick{}, s.app.public("SettingsAPI.PickSaveFolder", err)
	}
	if path == "" {
		return SaveFolderPick{Cancelled: true}, nil
	}
	resolved, current, err := svc.SaveFolder.Resolve(s.app.ctx, path)
	if err != nil {
		return SaveFolderPick{}, s.app.public("SettingsAPI.PickSaveFolder", err)
	}
	return SaveFolderPick{Current: current, Check: svc.SaveFolder.Check(resolved)}, nil
}

// ChooseSaveFolder makes path the save folder: LeGaJ's files move from the
// previous one, and the current resume is copied into Resumes.
func (s *SettingsAPI) ChooseSaveFolder(path string) (savefolder.Folder, error) {
	_, svc, err := s.app.services()
	if err != nil {
		return savefolder.Folder{}, err
	}
	f, err := svc.SaveFolder.Choose(s.app.ctx, path)
	return f, s.app.public("SettingsAPI.ChooseSaveFolder", err)
}

// LetterMove is the latest move of the data folder's letters into the
// save folder (R56): how many moved, and the ones that stayed, with why.
func (s *SettingsAPI) LetterMove() (documents.Migration, error) {
	_, svc, err := s.app.services()
	if err != nil {
		return documents.Migration{}, err
	}
	return svc.Documents.LastMove(), nil
}
