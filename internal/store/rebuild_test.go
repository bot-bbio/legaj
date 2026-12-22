package store_test

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/store"
	"github.com/bot-bbio/legaj/internal/testenv"
)

// Table rebuilds (R2, G2). SQLite can't change a CHECK or a column in
// place, so a migration rebuilds the table with SQLite's 12-step procedure:
// create the new table, copy the rows, drop the old table, rename the new
// one. With foreign keys on, dropping a parent table first deletes its rows,
// and ON DELETE CASCADE takes every child row with them. The runner turns
// foreign keys off around each migration and checks every reference before
// it commits.

// rebuildV1 is a parent table (apps) with an index, and a child table
// (notes) whose rows go with their app.
const rebuildV1 = `
CREATE TABLE apps (id INTEGER PRIMARY KEY, stage TEXT NOT NULL CHECK (stage IN ('new', 'applied'))) STRICT;
CREATE INDEX apps_stage ON apps (stage);
CREATE TABLE notes (
    id     INTEGER PRIMARY KEY,
    app_id INTEGER NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
    body   TEXT NOT NULL
) STRICT;
`

// rebuildApps widens apps' CHECK by rebuilding the table, as the Ghosted
// stage will. where filters the copy; after runs once the rebuild is done.
func rebuildApps(where, after string) string {
	return `
CREATE TABLE apps_new (id INTEGER PRIMARY KEY, stage TEXT NOT NULL CHECK (stage IN ('new', 'applied', 'ghosted'))) STRICT;
INSERT INTO apps_new (id, stage) SELECT id, stage FROM apps ` + where + `;
DROP TABLE apps;
ALTER TABLE apps_new RENAME TO apps;
CREATE INDEX apps_stage ON apps (stage);
` + after
}

// seedRebuild opens a database at rebuildV1 holding three apps with two
// notes each, then closes it, so the next Open migrates an existing file.
func seedRebuild(t *testing.T) (string, *clock) {
	t.Helper()
	dir := testenv.Isolate(t)
	c := newClock()
	db := mustOpen(t, store.Options{Dir: dir, Now: c.now, Migrations: migrations(map[string]string{"1_apps.sql": rebuildV1})})
	err := db.Tx(ctx, func(tx *sql.Tx) error {
		for app := 1; app <= 3; app++ {
			if _, err := tx.ExecContext(ctx, `INSERT INTO apps (id, stage) VALUES (?, 'applied')`, app); err != nil {
				return err
			}
			for n := 0; n < 2; n++ {
				if _, err := tx.ExecContext(ctx, `INSERT INTO notes (app_id, body) VALUES (?, 'kept')`, app); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	c.advance(time.Minute)
	return dir, c
}

func rowCount(t *testing.T, q *sql.DB, table string) int {
	t.Helper()
	var n int
	if err := q.QueryRowContext(ctx, `SELECT count(*) FROM `+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func tableSQL(t *testing.T, db *store.DB, name string) string {
	t.Helper()
	var s string
	err := db.Reader().QueryRowContext(ctx, `SELECT coalesce(max(sql), '') FROM sqlite_master WHERE name = ?`, name).Scan(&s)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// failedOpen opens with migs and expects the migration_failed state.
func failedOpen(t *testing.T, dir string, c *clock, migs map[string]string) {
	t.Helper()
	got, st, err := store.Open(ctx, store.Options{Dir: dir, Now: c.now, Migrations: migrations(migs)})
	if err != nil {
		t.Fatalf("Open returned an error instead of a migration_failed state: %v", err)
	}
	if got != nil {
		_ = got.Close()
		t.Fatal("Open returned a usable DB after a failed rebuild")
	}
	if st.Kind != store.StartupMigrationFailed || len(st.Backups) == 0 {
		t.Fatalf("startup = %+v, want migration_failed with a backup to restore", st)
	}
}

// unchanged checks that the database is still exactly rebuildV1 with its
// seed: version 1, the old CHECK, every app and note.
func unchanged(t *testing.T, dir string, c *clock) {
	t.Helper()
	db := mustOpen(t, store.Options{Dir: dir, Now: c.now, Migrations: migrations(map[string]string{"1_apps.sql": rebuildV1})})
	applied, err := db.AppliedVersions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !equal(applied, []int{1}) {
		t.Fatalf("schema version moved to %v after a failed rebuild", applied)
	}
	if s := tableSQL(t, db, "apps"); strings.Contains(s, "ghosted") {
		t.Fatalf("apps has the new schema after a failed rebuild: %s", s)
	}
	if s := tableSQL(t, db, "apps_new"); s != "" {
		t.Fatalf("the half-built table persisted: %s", s)
	}
	if a, n := rowCount(t, db.Reader(), "apps"), rowCount(t, db.Reader(), "notes"); a != 3 || n != 6 {
		t.Fatalf("after a failed rebuild: %d apps and %d notes, want 3 and 6", a, n)
	}
}

func TestR2_RebuildKeepsEveryRowAndReference(t *testing.T) {
	dir, c := seedRebuild(t)
	db := mustOpen(t, store.Options{Dir: dir, Now: c.now, Migrations: migrations(map[string]string{
		"1_apps.sql":    rebuildV1,
		"2_ghosted.sql": rebuildApps("", ""),
	})})

	if a, n := rowCount(t, db.Reader(), "apps"), rowCount(t, db.Reader(), "notes"); a != 3 || n != 6 {
		t.Fatalf("after the rebuild: %d apps and %d notes, want 3 and 6 (dropping apps cascaded into notes)", a, n)
	}
	var orphans int
	if err := db.Reader().QueryRowContext(ctx, `SELECT count(*) FROM notes WHERE app_id NOT IN (SELECT id FROM apps)`).Scan(&orphans); err != nil {
		t.Fatal(err)
	}
	if orphans != 0 {
		t.Fatalf("%d notes point at no app after the rebuild", orphans)
	}
	if s := tableSQL(t, db, "apps_stage"); s == "" {
		t.Fatal("the rebuilt table lost its index")
	}

	// The new schema is in force, and so are foreign keys: an unknown app
	// is refused, and deleting an app still takes its notes.
	err := db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO apps (id, stage) VALUES (4, 'ghosted')`)
		return err
	})
	if err != nil {
		t.Fatalf("the rebuilt table refuses the new stage: %v", err)
	}
	var fk int
	if err := db.Tx(ctx, func(tx *sql.Tx) error { return tx.QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&fk) }); err != nil {
		t.Fatal(err)
	}
	if fk != 1 {
		t.Fatalf("foreign_keys = %d on the writer after the rebuild, want 1", fk)
	}
	err = db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO notes (app_id, body) VALUES (99, 'orphan')`)
		return err
	})
	if err == nil {
		t.Fatal("a note for a missing app was accepted after the rebuild")
	}
	if err := db.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM apps WHERE id = 1`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if n := rowCount(t, db.Reader(), "notes"); n != 4 {
		t.Fatalf("deleting an app left %d notes, want 4: the cascade no longer reaches the rebuilt table", n)
	}

	// The backup taken first holds the database as it was.
	backups, err := store.ListBackups(ctx, dir)
	if err != nil || len(backups) != 1 {
		t.Fatalf("backups = %+v (err %v), want 1 pre-migration backup", backups, err)
	}
	if versions, notes := inspectBackup(t, filepath.Join(dir, store.BackupDir, backups[0].Name)); !equal(versions, []int{1}) || notes != 6 {
		t.Fatalf("backup has versions %v and %d notes, want [1] and 6", versions, notes)
	}
}

func TestR2_RebuildThatOrphansRowsFails(t *testing.T) {
	dir, c := seedRebuild(t)
	// The copy loses app 1, so its two notes would point at nothing.
	failedOpen(t, dir, c, map[string]string{
		"1_apps.sql":    rebuildV1,
		"2_ghosted.sql": rebuildApps("WHERE id <> 1", ""),
	})
	unchanged(t, dir, c)
}

func TestR2_InterruptedRebuildRollsBack(t *testing.T) {
	dir, c := seedRebuild(t)
	// It fails after the old table is dropped and the new one renamed.
	failedOpen(t, dir, c, map[string]string{
		"1_apps.sql":    rebuildV1,
		"2_ghosted.sql": rebuildApps("", "INSERT INTO no_such_table VALUES (1);"),
	})
	unchanged(t, dir, c)
}

// TestR2_NoMigrationLeavesADanglingReference: every migration is checked,
// not only rebuilds, so one can't be forgotten. With foreign keys off, a
// migration that deletes an app doesn't take its notes, and is refused.
func TestR2_NoMigrationLeavesADanglingReference(t *testing.T) {
	dir, c := seedRebuild(t)
	failedOpen(t, dir, c, map[string]string{
		"1_apps.sql":  rebuildV1,
		"2_prune.sql": `DELETE FROM apps WHERE id = 1;`,
	})
	unchanged(t, dir, c)
}
