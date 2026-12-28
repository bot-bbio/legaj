package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/bot-bbio/legaj/internal/apperr"
	"github.com/bot-bbio/legaj/internal/events"
)

// ResumeLayout is how the resume export groups the profile's sections
// (R121), set in Arrange sections on Profile › Resume. It's stored under
// its own key and written only by SaveResumeLayout, as the Gmail address
// is, so saving the Settings page never touches it, and it needs no
// profile Save.
type ResumeLayout struct {
	Groups []ResumeGroup `json:"groups"`
}

// ResumeGroup prints its parts under one heading: the first part's entries
// as usual, then each other part under a sub-heading of its own title. A
// part names a section of the profile; the resume package reads the names
// and passes over any the profile no longer prints.
type ResumeGroup struct {
	Heading string   `json:"heading"`
	Parts   []string `json:"parts"`
}

// resumeLayoutKey is the layout's stored key.
const resumeLayoutKey = "resumeLayout"

// Bounds on a layout: the profile has five sections of its own and up to
// ten extra ones.
const (
	MaxGroupHeading = 80 // characters
	maxGroups       = 16
	maxGroupParts   = 16
	maxPartName     = 80 // bytes: "section:" and an ID
)

// CheckResumeLayout tidies a layout's headings onto one line and refuses
// one that can't be printed as asked: a group with no heading or a heading
// past 80 characters, with fewer than two sections, or with a section that
// is in another group too.
func CheckResumeLayout(l ResumeLayout) (ResumeLayout, error) {
	if len(l.Groups) > maxGroups {
		return ResumeLayout{}, apperr.New(apperr.CodeInvalid, "Choose sections from your profile.")
	}
	out := ResumeLayout{Groups: make([]ResumeGroup, 0, len(l.Groups))}
	seen := map[string]bool{}
	for _, g := range l.Groups {
		heading := strings.Join(strings.Fields(g.Heading), " ")
		switch {
		case heading == "":
			return ResumeLayout{}, apperr.New(apperr.CodeInvalid, "Give each group of sections a heading.")
		case utf8.RuneCountInString(heading) > MaxGroupHeading:
			return ResumeLayout{}, apperr.New(apperr.CodeInvalid, "Keep a group's heading to 80 characters.")
		case len(g.Parts) > maxGroupParts:
			return ResumeLayout{}, apperr.New(apperr.CodeInvalid, "Choose sections from your profile.")
		case len(g.Parts) < 2:
			return ResumeLayout{}, apperr.New(apperr.CodeInvalid, "Put two sections or more in a group.")
		}
		for _, part := range g.Parts {
			switch {
			case part == "" || len(part) > maxPartName:
				return ResumeLayout{}, apperr.New(apperr.CodeInvalid, "Choose sections from your profile.")
			case seen[part]:
				return ResumeLayout{}, apperr.New(apperr.CodeInvalid, "A section can be in one group only.")
			}
			seen[part] = true
		}
		out.Groups = append(out.Groups, ResumeGroup{Heading: heading, Parts: append([]string(nil), g.Parts...)})
	}
	return out, nil
}

// ResumeLayout returns the saved layout; none groups nothing. A stored
// value that no longer passes the checks counts as none, so a damaged
// record can't stop an export.
func (s *Service) ResumeLayout(ctx context.Context) (ResumeLayout, error) {
	var raw string
	err := s.db.Reader().QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, resumeLayoutKey).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return ResumeLayout{Groups: []ResumeGroup{}}, nil
	}
	if err != nil {
		return ResumeLayout{}, readErr(err)
	}
	var stored ResumeLayout
	if json.Unmarshal([]byte(raw), &stored) != nil {
		return ResumeLayout{Groups: []ResumeGroup{}}, nil
	}
	l, err := CheckResumeLayout(stored)
	if err != nil {
		return ResumeLayout{Groups: []ResumeGroup{}}, nil
	}
	return l, nil
}

// SaveResumeLayout checks and stores the layout alone, with one settings
// change, and returns it as stored.
func (s *Service) SaveResumeLayout(ctx context.Context, in ResumeLayout) (ResumeLayout, error) {
	l, err := CheckResumeLayout(in)
	if err != nil {
		return ResumeLayout{}, err
	}
	value, err := json.Marshal(l)
	if err != nil {
		return ResumeLayout{}, apperr.Wrap(err, apperr.CodeInternal, apperr.GenericMessage)
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	if err := events.Mutate(ctx, s.db, s.bus, events.Change(events.EntitySettings), func(tx *sql.Tx) error {
		return put(ctx, tx, resumeLayoutKey, value)
	}); err != nil {
		return ResumeLayout{}, err
	}
	return l, nil
}
