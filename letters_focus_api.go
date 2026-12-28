package main

import "github.com/bot-bbio/legaj/internal/letters"

// LetterPrefs returns R83's letter-focus answers, with whether an
// emphasized role has since been deleted from the profile.
func (l *LettersAPI) LetterPrefs() (letters.PrefsView, error) {
	_, svc, err := l.app.services()
	if err != nil {
		return letters.PrefsView{}, err
	}
	v, err := svc.Letters.PrefsView(l.app.ctx)
	return v, l.app.public("LettersAPI.LetterPrefs", err)
}

// SaveLetterMode stores the template mode and the note (R98), keeping R83's
// answers; they apply to the next draft at once, bulk drafts included.
func (l *LettersAPI) SaveLetterMode(mode, note string) (letters.PrefsView, error) {
	_, svc, err := l.app.services()
	if err != nil {
		return letters.PrefsView{}, err
	}
	if _, err := svc.Letters.SaveMode(l.app.ctx, mode, note); err != nil {
		return letters.PrefsView{}, l.app.public("LettersAPI.SaveLetterMode", err)
	}
	v, err := svc.Letters.PrefsView(l.app.ctx)
	return v, l.app.public("LettersAPI.SaveLetterMode", err)
}

// SaveLetterPrefs stores R83's answers apart from the template; they apply
// to the next draft at once, bulk drafts included.
func (l *LettersAPI) SaveLetterPrefs(p letters.Prefs) (letters.PrefsView, error) {
	_, svc, err := l.app.services()
	if err != nil {
		return letters.PrefsView{}, err
	}
	if _, err := svc.Letters.SavePrefs(l.app.ctx, p); err != nil {
		return letters.PrefsView{}, l.app.public("LettersAPI.SaveLetterPrefs", err)
	}
	v, err := svc.Letters.PrefsView(l.app.ctx)
	return v, l.app.public("LettersAPI.SaveLetterPrefs", err)
}

// LetterFocus returns a job's letter focus, with the words that matched
// and the profile's tags for the job page's picker (R94).
func (l *LettersAPI) LetterFocus(appID int64) (letters.FocusView, error) {
	_, svc, err := l.app.services()
	if err != nil {
		return letters.FocusView{}, err
	}
	v, err := svc.Letters.Focus(l.app.ctx, appID)
	return v, l.app.public("LettersAPI.LetterFocus", err)
}

// SetLetterFocus saves the job page's pick on the application: a tag,
// Default, or back to matching. It wins over matching in every later
// draft of that job.
func (l *LettersAPI) SetLetterFocus(appID int64, pick letters.FocusPick) (letters.FocusView, error) {
	_, svc, err := l.app.services()
	if err != nil {
		return letters.FocusView{}, err
	}
	v, err := svc.Letters.SetFocus(l.app.ctx, appID, pick)
	return v, l.app.public("LettersAPI.SetLetterFocus", err)
}
