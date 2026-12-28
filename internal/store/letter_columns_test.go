package store_test

import (
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/store"
	"github.com/bot-bbio/legaj/internal/testenv"
)

// letterColumnsVersion is the version of the migration that adds the
// letter focus and failure columns, found by its name: its number is set
// when track L lands (D82), so no test names it.
func letterColumnsVersion(t *testing.T) int {
	t.Helper()
	files, err := fs.Glob(os.DirFS("migrations"), "*_letter_focus_and_failure.sql")
	if err != nil || len(files) != 1 {
		t.Fatalf("the letter columns migration: %v %v", files, err)
	}
	v, err := strconv.Atoi(strings.SplitN(files[0], "_", 2)[0])
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// applicationRows is every applications row, every column, as text, in id
// order.
func applicationRows(t *testing.T, db *store.DB, columns []string) []string {
	t.Helper()
	rows, err := db.Reader().QueryContext(ctx, `SELECT `+strings.Join(columns, ", ")+` FROM applications ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		vals := make([]any, len(columns))
		ptrs := make([]any, len(columns))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		out = append(out, fmt.Sprintf("%q", vals))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestR91_LetterColumnsMigrationKeepsEveryApplication: track L's migration
// gives each application its letter focus pick (R94) and the reason its
// last letter failed (R91). A database from before it keeps every
// application, every value of every column, every index and every child
// row; the new columns are empty.
func TestR91_LetterColumnsMigrationKeepsEveryApplication(t *testing.T) {
	v := letterColumnsVersion(t)
	dir := testenv.Isolate(t)
	c := newClock()
	db := mustOpen(t, store.Options{Dir: dir, Now: c.now, Migrations: migrationsUpTo(t, v-1)})
	first := newApp(t, db, "https://jobs.example/1")
	second := newApp(t, db, "https://jobs.example/2")
	addChildren(t, db, first)
	addChildren(t, db, second)
	mustExec(t, db, `UPDATE applications SET stage = 'interviewing', materials = 'both', notes = 'kept', delete_token = 'tok' WHERE id = ?`, second)
	columns := columnNames(t, db, "applications")
	before, rowsBefore := shape(t, db, "applications"), applicationRows(t, db, columns)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	c.advance(time.Minute)
	db = mustOpen(t, store.Options{Dir: dir, Now: c.now})
	if applied, err := db.AppliedVersions(ctx); err != nil || !slices.Contains(applied, v) {
		t.Fatalf("applied = %v, %v; want %d among them", applied, err, v)
	}
	want := append(slices.Clone(before[:len(columns)]),
		"column letter_focus TEXT 1 '' 0", "column letter_failure TEXT 1 '' 0")
	want = append(want, before[len(columns):]...) // the indexes, unchanged
	if after := shape(t, db, "applications"); !slices.Equal(after, want) {
		t.Fatalf("applications after the migration:\n%s\nwant\n%s", strings.Join(after, "\n"), strings.Join(want, "\n"))
	}
	if after := applicationRows(t, db, columns); !slices.Equal(after, rowsBefore) {
		t.Fatalf("rows changed:\n%s\nwant\n%s", strings.Join(after, "\n"), strings.Join(rowsBefore, "\n"))
	}
	if n := count(t, db, `SELECT count(*) FROM applications WHERE letter_focus = '' AND letter_failure = ''`); n != 2 {
		t.Fatalf("%d applications with empty letter columns, want 2", n)
	}
	for _, table := range childTables {
		if n := count(t, db, `SELECT count(*) FROM `+table); n != 2 {
			t.Errorf("%s: %d rows after the migration, want 2", table, n)
		}
	}
}
