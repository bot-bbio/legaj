package profile

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/bot-bbio/legaj/internal/apperr"
)

// IsEmpty reports whether p has nothing a resume read could fill. The
// target role doesn't count: a read never sets it (U1).
func IsEmpty(p Profile) bool {
	h := Hashes(p)
	for _, id := range SectionIDs {
		if h[id] != emptyHashes[id] {
			return false
		}
	}
	return true
}

// LastRead returns the baseline of the last resume read, or nil when the
// profile was never saved from one (every V2 profile). A baseline that
// can't be read counts as none: every non-empty section is then treated
// as edited, which only makes the re-read defaults keep more (P-F8).
func (s *Service) LastRead(ctx context.Context) (Baseline, error) {
	var raw sql.NullString
	err := s.db.Reader().QueryRowContext(ctx, `SELECT last_read FROM profile WHERE id = 1`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, apperr.Wrap(err, apperr.CodeStorage, "LeGaJ couldn't read your profile.")
	}
	if !raw.Valid {
		return nil, nil
	}
	var b Baseline
	if err := json.Unmarshal([]byte(raw.String), &b); err != nil || len(b) == 0 {
		return nil, nil
	}
	return b, nil
}

// SaveRead saves p as Save does and, in the same transaction, records the
// resume read it came from as the baseline of the last read (R64). The
// review step calls it after a first read or an applied re-read.
func (s *Service) SaveRead(ctx context.Context, p Profile, read Profile) (Profile, error) {
	base := Hashes(read)
	return s.save(ctx, p, &base)
}
