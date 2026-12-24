package store_test

import (
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/bot-bbio/legaj/internal/store"
	"github.com/bot-bbio/legaj/internal/testenv"
)

// migrationsUpTo is the shipped migrations folder up to and including
// version last, as a database from that release would have applied them.
func migrationsUpTo(t *testing.T, last int) fstest.MapFS {
	t.Helper()
	out := fstest.MapFS{}
	files, err := fs.Glob(os.DirFS("migrations"), "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		v, err := strconv.Atoi(strings.SplitN(name, "_", 2)[0])
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if v > last {
			continue
		}
		body, err := os.ReadFile("migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		out[name] = &fstest.MapFile{Data: body}
	}
	return out
}

// shape is a table's columns (name, type, not null, default, key) and its
// indexes (name and definition), in order.
func shape(t *testing.T, db *store.DB, table string) []string {
	t.Helper()
	var out []string
	rows, err := db.Reader().QueryContext(ctx, `SELECT name, type, "notnull", coalesce(dflt_value, ''), pk FROM pragma_table_info(?)`, table)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var name, typ, dflt string
		var notNull, pk int
		if err := rows.Scan(&name, &typ, &notNull, &dflt, &pk); err != nil {
			t.Fatal(err)
		}
		out = append(out, strings.Join([]string{"column", name, typ, strconv.Itoa(notNull), dflt, strconv.Itoa(pk)}, " "))
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	rows, err = db.Reader().QueryContext(ctx, `SELECT name, sql FROM sqlite_master WHERE type = 'index' AND tbl_name = ? AND sql IS NOT NULL ORDER BY name`, table)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var name, def string
		if err := rows.Scan(&name, &def); err != nil {
			t.Fatal(err)
		}
		out = append(out, "index "+name+" "+strings.Join(strings.Fields(def), " "))
	}
	return out
}

// TestR49_GhostedMigrationKeepsEveryRow: 0007 rebuilds applications to
// allow Ghosted. A database from before it keeps every application, every
// row in every child table, the same columns and the same indexes.
func TestR49_GhostedMigrationKeepsEveryRow(t *testing.T) {
	dir := testenv.Isolate(t)
	c := newClock()
	db := mustOpen(t, store.Options{Dir: dir, Now: c.now, Migrations: migrationsUpTo(t, 6)})
	first := newApp(t, db, "https://jobs.example/1")
	second := newApp(t, db, "https://jobs.example/2")
	addChildren(t, db, first)
	addChildren(t, db, second)
	mustExec(t, db, `UPDATE applications SET stage = 'interviewing', materials = 'both', notes = 'kept', delete_token = 'tok' WHERE id = ?`, second)
	before := shape(t, db, "applications")
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	c.advance(time.Minute)
	// Up to 0007 only: later migrations may add columns of their own (R85).
	db = mustOpen(t, store.Options{Dir: dir, Now: c.now, Migrations: migrationsUpTo(t, 7)})
	applied, err := db.AppliedVersions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(applied, 7) {
		t.Fatalf("applied = %v, want 0007 among them", applied)
	}
	if n := count(t, db, `SELECT count(*) FROM applications`); n != 2 {
		t.Fatalf("%d applications after the rebuild, want 2", n)
	}
	for _, table := range append(slices.Clone(childTables), "answers") {
		if n := count(t, db, `SELECT count(*) FROM `+table); n != 2 {
			t.Errorf("%s: %d rows after the rebuild, want 2 (one per application)", table, n)
		}
	}
	var stage, materials, notes, token string
	if err := db.Reader().QueryRowContext(ctx, `SELECT stage, materials, notes, delete_token FROM applications WHERE id = ?`, second).
		Scan(&stage, &materials, &notes, &token); err != nil {
		t.Fatal(err)
	}
	if stage != "interviewing" || materials != "both" || notes != "kept" || token != "tok" {
		t.Fatalf("row after the rebuild: %s %s %q %q", stage, materials, notes, token)
	}
	if after := shape(t, db, "applications"); !slices.Equal(after, before) {
		t.Fatalf("applications changed shape:\nbefore %q\nafter  %q", before, after)
	}

	mustExec(t, db, `UPDATE applications SET stage = 'ghosted' WHERE id = ?`, first)
	if _, err := exec(t, db, `UPDATE applications SET stage = 'hired' WHERE id = ?`, first); err == nil {
		t.Fatal("the rebuilt table accepts an unknown stage")
	}
	// The rebuilt table is still every child's parent.
	mustExec(t, db, `DELETE FROM applications WHERE id = ?`, first)
	for _, table := range append(slices.Clone(childTables), "answers") {
		if n := count(t, db, `SELECT count(*) FROM `+table+` WHERE application_id = ?`, first); n != 0 {
			t.Errorf("%s: %d rows left for a deleted application", table, n)
		}
	}
}
