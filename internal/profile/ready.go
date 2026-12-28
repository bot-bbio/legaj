package profile

import "github.com/bot-bbio/legaj/internal/apperr"

// NotReadyMessage tells the user why no letter or answers were written
// from their profile, and where to fix it (R66).
const NotReadyMessage = "Your profile needs your name and at least one job, project or summary before LeGaJ can write from it. Add them on the Profile tab."

// CheckReady refuses a profile too empty to write a letter or answers
// from: one without a name, or without any job, project or summary
// (R66). It's checked before anything is sent to the model.
func CheckReady(p Profile) error {
	p = normalize(p)
	if p.FullName == "" || (p.Summary == "" && !hasJob(p) && !hasProject(p)) {
		return apperr.New(apperr.CodeProfileIncomplete, NotReadyMessage)
	}
	return nil
}

func hasJob(p Profile) bool {
	for _, e := range p.Experiences {
		if e.Company != "" || e.Title != "" {
			return true
		}
	}
	return false
}

func hasProject(p Profile) bool {
	for _, pr := range p.Projects {
		if pr.Name != "" {
			return true
		}
	}
	return false
}
