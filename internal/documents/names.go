package documents

import (
	"fmt"
	"strings"

	"github.com/bot-bbio/legaj/internal/files"
)

// CoverLetters is the save folder's folder for approved letters (R54).
const CoverLetters = "Cover Letters"

// CleanRole drops a job board's extras from a role ("Data Analyst |
// Remote | $80k" is "Data Analyst"): its first non-empty part (R72).
func CleanRole(role string) string {
	for part := range strings.SplitSeq(role, "|") {
		if part = strings.TrimSpace(part); part != "" {
			return part
		}
	}
	return ""
}

// twin is another live application with the same company and role.
type twin struct {
	id       int64
	location string
}

// letterName names version v of an application's letter in Cover Letters
// (R55, D61): "<Company> - <Role>.pdf", " v2", " v3" for later versions.
// When an older live application has the same company and role, this
// one's files add its location, "Amazon - Software Engineer
// (Seattle).pdf", or a count, " (2)", when no location tells them apart.
// The name is made safe for Windows (files.SafeName).
func letterName(company, role, location string, older []twin, v int) string {
	name := strings.TrimSpace(company)
	if r := CleanRole(role); r != "" {
		if name != "" {
			name += " - "
		}
		name += r
	}
	if name == "" {
		name = "Cover letter"
	}
	if len(older) > 0 {
		name += " (" + twinTag(location, older) + ")"
	}
	// Made safe before the version goes on, so a long name loses its end,
	// never its version.
	safe := strings.TrimSuffix(files.SafeName(name+".pdf"), ".pdf")
	if v > 1 {
		safe += fmt.Sprintf(" v%d", v)
	}
	return safe + ".pdf"
}

// twinTag tells an application apart from its older twins: its location
// when none of them has it, else its place among them, counting from 2.
func twinTag(location string, older []twin) string {
	location = strings.TrimSpace(location)
	if location != "" {
		taken := false
		for _, t := range older {
			taken = taken || strings.EqualFold(strings.TrimSpace(t.location), location)
		}
		if !taken {
			return location
		}
	}
	return fmt.Sprint(len(older) + 1)
}
