package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strconv"
	"time"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

func embeddedMigrations() fs.FS {
	sub, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		panic(err) // the embed pattern above guarantees the folder exists
	}
	return sub
}

// migration is one numbered schema change, e.g. 0002_domain.sql.
type migration struct {
	version int
	name    string
	sql     string
}

var migrationName = regexp.MustCompile(`^(\d+)_[a-z0-9_]+\.sql$`)

// loadMigrations reads every NNNN_name.sql file at the root of fsys,
// ordered by numeric version. Duplicate versions are an error.
func loadMigrations(fsys fs.FS) ([]migration, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("read migrations: %w", err)
	}
	seen := map[int]string{}
	var out []migration
	for _, e := range entries {
		m := migrationName.FindStringSubmatch(e.Name())
		if e.IsDir() || m == nil {
			continue
		}
		v, err := strconv.Atoi(m[1])
		if err != nil || v <= 0 {
			return nil, fmt.Errorf("migration %s: bad version", e.Name())
		}
		if prev, dup := seen[v]; dup {
			return nil, fmt.Errorf("migrations %s and %s share version %d", prev, e.Name(), v)
		}
		seen[v] = e.Name()
		body, err := fs.ReadFile(fsys, e.Name())
		if err != nil {
			return nil, err
		}
		out = append(out, migration{version: v, name: e.Name(), sql: string(body)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].version < out[j].version })
	return out, nil
}

// createVersionTable is the runner's own bookkeeping, outside numbered
// migrations so it exists before migration 1 runs.
const createVersionTable = `CREATE TABLE IF NOT EXISTS schema_migrations (
	version    INTEGER PRIMARY KEY,
	name       TEXT    NOT NULL,
	applied_at TEXT    NOT NULL
) STRICT`

// AppliedVersions returns the applied migration versions, ascending.
func (d *DB) AppliedVersions(ctx context.Context) ([]int, error) {
	rows, err := d.reader.QueryContext(ctx, `SELECT version FROM schema_migrations ORDER BY version`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// pending returns the migrations newer than the newest applied one. A
// database already past every known migration came from a newer LeGaJ and
// is refused rather than risk running old code against it.
func (d *DB) pending(ctx context.Context, all []migration) ([]migration, error) {
	if _, err := d.writer.ExecContext(ctx, createVersionTable); err != nil {
		return nil, fmt.Errorf("prepare migrations table: %w", err)
	}
	var current int
	if err := d.writer.QueryRowContext(ctx, `SELECT coalesce(max(version), 0) FROM schema_migrations`).Scan(&current); err != nil {
		return nil, err
	}
	latest := 0
	if len(all) > 0 {
		latest = all[len(all)-1].version
	}
	if current > latest {
		return nil, fmt.Errorf("the database is from a newer version of LeGaJ (schema %d, this version knows %d)", current, latest)
	}
	var out []migration
	for _, m := range all {
		if m.version > current {
			out = append(out, m)
		}
	}
	return out, nil
}

// apply runs one migration and records it, atomically: if any statement
// fails, neither the schema change nor the version record persists.
//
// Foreign keys are off while it runs (R2, G2). SQLite changes a CHECK or a
// column only by rebuilding the table, following its 12-step procedure:
// create the new table, copy the rows, drop the old table, rename the new
// one to the old name (never rename the old one away: that would repoint
// every reference to it). With foreign keys on, the drop first deletes the
// old table's rows, and ON DELETE CASCADE carries that into every child
// table: dropping applications would delete every letter, answer and round.
//
// The pragma does nothing inside a transaction, so it's set on the
// connection first. Every reference is checked before the commit, so no
// migration can leave a row pointing at nothing. The connection is then
// discarded rather than switched back, so the next one opens with
// foreign_keys(1) from the DSN whatever happened here. Every migration
// runs this way, so a rebuild can't forget to.
func (d *DB) apply(ctx context.Context, m migration) (err error) {
	conn, err := d.writer.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() {
		_ = conn.Raw(func(any) error { return driver.ErrBadConn }) // closes it, out of the pool
	}()
	if _, err := conn.ExecContext(ctx, `PRAGMA foreign_keys = OFF`); err != nil {
		return fmt.Errorf("migration %s: %w", m.name, err)
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			err = errors.Join(err, ignoreDone(tx.Rollback()))
		}
	}()
	if _, err := tx.ExecContext(ctx, m.sql); err != nil {
		return fmt.Errorf("migration %s: %w", m.name, err)
	}
	if err := checkReferences(ctx, tx); err != nil {
		return fmt.Errorf("migration %s: %w", m.name, err)
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO schema_migrations(version, name, applied_at) VALUES (?, ?, ?)`,
		m.version, m.name, d.now().UTC().Format(time.RFC3339)); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	committed = true
	return nil
}

// checkReferences fails if any row points at a row that doesn't exist.
func checkReferences(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		return err
	}
	defer rows.Close()
	if rows.Next() {
		// table, rowid, parent, fkid: only the table names are reported.
		var table, parent string
		var rowid, fkid sql.NullInt64
		if err := rows.Scan(&table, &rowid, &parent, &fkid); err != nil {
			return err
		}
		return fmt.Errorf("rows in %s would point at missing rows in %s", table, parent)
	}
	return rows.Err()
}

// ignoreDone drops the error a rollback gives when the transaction has
// already ended.
func ignoreDone(err error) error {
	if errors.Is(err, sql.ErrTxDone) {
		return nil
	}
	return err
}
