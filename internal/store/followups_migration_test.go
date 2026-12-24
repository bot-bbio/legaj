package store_test

import (
	"fmt"
	"io/fs"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/bot-bbio/legaj/internal/followups"
	"github.com/bot-bbio/legaj/internal/store"
	"github.com/bot-bbio/legaj/internal/testenv"
)

// followupKindsMigration names the shipped migration that rebuilds
// followups (R84) and gives applications their questions (R85). Tests find
// it by name, never by number: its number is the next free one when track
// I lands (D82).
const followupKindsMigration = "followup_kinds_and_questions"

// migrationsAround splits the shipped migrations at the one called name:
// before is every older migration, as a database from the previous version
// has applied them; through adds name itself. version is its number.
func migrationsAround(t *testing.T, name string) (before, through fstest.MapFS, version int) {
	t.Helper()
	files, err := fs.Glob(os.DirFS("migrations"), "*_"+name+".sql")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 {
		t.Fatalf("shipped migrations called %s: %v, want exactly one", name, files)
	}
	version, err = strconv.Atoi(strings.SplitN(files[0], "_", 2)[0])
	if err != nil {
		t.Fatalf("%s: %v", files[0], err)
	}
	return migrationsUpTo(t, version-1), migrationsUpTo(t, version), version
}

// legacy is a database folder at the version before R84's migration.
type legacy struct {
	dir     string
	clock   *clock
	through fstest.MapFS // the shipped migrations up to and including R84's
	version int          // R84's migration number, read from its file name

	appA, appB                int64
	roundA1, roundA2, roundB1 int64
	followups                 []int64
}

// seedLegacy opens a database at the version before R84's migration and
// fills it as that version could have: both old kinds in draft, sent and
// skipped, thank-yous linked to rounds, recipients set (one left empty),
// and every time distinct, so a copy that mixes rows up shows.
func seedLegacy(t *testing.T) (*store.DB, *legacy) {
	t.Helper()
	before, through, version := migrationsAround(t, followupKindsMigration)
	l := &legacy{dir: testenv.Isolate(t), clock: newClock(), through: through, version: version}
	db := mustOpen(t, store.Options{Dir: l.dir, Now: l.clock.now, Migrations: before})
	l.appA = newApp(t, db, "https://jobs.example/a")
	l.appB = newApp(t, db, "https://jobs.example/b")
	round := func(app int64, kind string, hour int) int64 {
		at := store.FormatTime(time.Date(2026, 11, 2, hour, 0, 0, 0, time.UTC))
		return mustExec(t, db, `INSERT INTO rounds (application_id, starts_at, zone, duration_min, kind, interviewers, created_at, updated_at)
			VALUES (?, ?, 'Europe/Warsaw', 45, ?, '[{"name":"Grace Hopper","title":"CTO","email":"grace@example.com"}]', ?, ?)`,
			app, at, kind, at, at)
	}
	l.roundA1 = round(l.appA, "phone", 9)
	l.roundA2 = round(l.appA, "onsite", 13)
	l.roundB1 = round(l.appB, "video", 15)
	rows := []struct {
		app, round   int64 // round 0: none
		kind, status string
	}{
		{l.appA, 0, "applied_nudge", "sent"},
		{l.appA, 0, "applied_nudge", "draft"},
		{l.appB, 0, "applied_nudge", "skipped"},
		{l.appA, l.roundA1, "thank_you", "sent"},
		{l.appA, l.roundA1, "thank_you", "draft"},
		{l.appA, l.roundA2, "thank_you", "skipped"},
		{l.appB, l.roundB1, "thank_you", "draft"},
		{l.appB, l.roundB1, "thank_you", "sent"},
	}
	for i, r := range rows {
		var roundID, resolved any
		if r.round != 0 {
			roundID = r.round
		}
		created := time.Date(2026, 11, 3, 8, i, 7, 0, time.UTC)
		if r.status != "draft" {
			resolved = store.FormatTime(created.Add(time.Duration(i+1) * time.Hour))
		}
		recipient := fmt.Sprintf("person%d@example.com", i)
		if i == 2 {
			recipient = ""
		}
		id := mustExec(t, db, `INSERT INTO followups (application_id, round_id, kind, status, recipient, subject, body, created_at, resolved_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			r.app, roundID, r.kind, r.status, recipient, fmt.Sprintf("Subject %d", i),
			fmt.Sprintf("Hi,\n\nBody %d.\n\nBest regards,\nAda", i), store.FormatTime(created), resolved)
		l.followups = append(l.followups, id)
	}
	return db, l
}

// upgrade closes db and opens the folder again with migs, or with every
// shipped migration when migs is nil.
func (l *legacy) upgrade(t *testing.T, db *store.DB, migs fs.FS) *store.DB {
	t.Helper()
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	l.clock.advance(time.Minute)
	return mustOpen(t, store.Options{Dir: l.dir, Now: l.clock.now, Migrations: migs})
}

// columnNames lists a table's columns in order.
func columnNames(t *testing.T, db *store.DB, table string) []string {
	t.Helper()
	rows, err := db.Reader().QueryContext(ctx, `SELECT name FROM pragma_table_info(?)`, table)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		out = append(out, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// rowMaps is every row of table, ordered by id, as column name to value,
// for the given columns.
func rowMaps(t *testing.T, db *store.DB, table string, cols []string) []map[string]any {
	t.Helper()
	rows, err := db.Reader().QueryContext(ctx, `SELECT `+strings.Join(cols, ", ")+` FROM `+table+` ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		row := map[string]any{}
		for i, c := range cols {
			row[c] = vals[i]
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestR84_MigrationKeepsEveryFollowUp: the migration rebuilds followups
// and adds the application's questions. A database from the version before
// keeps every column of every row, the same columns plus the new ones, and
// the same indexes; every reference still points at a row.
func TestR84_MigrationKeepsEveryFollowUp(t *testing.T) {
	db, l := seedLegacy(t)
	tables := []string{"followups", "applications", "rounds"}
	cols, rowsBefore, shapes := map[string][]string{}, map[string][]map[string]any{}, map[string][]string{}
	for _, table := range tables {
		cols[table] = columnNames(t, db, table)
		rowsBefore[table] = rowMaps(t, db, table, cols[table])
		shapes[table] = shape(t, db, table)
	}
	if n := len(rowsBefore["followups"]); n != len(l.followups) {
		t.Fatalf("seeded %d follow-ups, read back %d", len(l.followups), n)
	}

	db = l.upgrade(t, db, l.through)
	applied, err := db.AppliedVersions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(applied, l.version) {
		t.Fatalf("applied = %v, want R84's migration (%d) among them", applied, l.version)
	}

	// Recipient, subject, body, created and resolved times: all as they were.
	for _, table := range tables {
		if after := rowMaps(t, db, table, cols[table]); !reflect.DeepEqual(after, rowsBefore[table]) {
			t.Errorf("%s rows changed:\nbefore %v\nafter  %v", table, rowsBefore[table], after)
		}
	}

	// The same columns in the same order, then the new ones; the same
	// indexes. rounds is untouched: its questions stay, unused (D83).
	added := map[string][]string{
		"followups": {
			"column due_kind TEXT 0  0",
			"column due_round_id INTEGER 0  0",
			"column model TEXT 1 '' 0",
		},
		"applications": {
			"column questions TEXT 1 '[]' 0",
			"column questions_model TEXT 1 '' 0",
		},
	}
	for _, table := range tables {
		n := len(cols[table])
		want := slices.Concat(shapes[table][:n], added[table], shapes[table][n:])
		if got := shape(t, db, table); !slices.Equal(got, want) {
			t.Errorf("%s after the upgrade:\ngot  %q\nwant %q", table, got, want)
		}
	}

	// Each old follow-up was written for its own kind and round, which is
	// the due item it answers; none was guided yet.
	if n := count(t, db, `SELECT count(*) FROM followups
		WHERE due_kind IS kind AND due_round_id IS round_id AND model = ''`); n != len(l.followups) {
		t.Errorf("%d of %d old follow-ups answer their own kind and round with no model", n, len(l.followups))
	}

	rows, err := db.Reader().QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if rows.Next() {
		t.Fatal("foreign_key_check reports a row pointing at nothing after the upgrade")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}

// TestR84_DeletingARoundUnlinksItsFollowUps: after the upgrade, deleting a
// round keeps its follow-ups, sent history included, and only clears their
// links to it.
func TestR84_DeletingARoundUnlinksItsFollowUps(t *testing.T) {
	db, l := seedLegacy(t)
	db = l.upgrade(t, db, nil)
	cols := columnNames(t, db, "followups")
	want := rowMaps(t, db, "followups", cols)
	linked := 0
	for _, row := range want {
		if row["round_id"] == l.roundA1 {
			row["round_id"] = nil
			linked++
		}
		if row["due_round_id"] == l.roundA1 {
			row["due_round_id"] = nil
		}
	}
	if linked != 2 {
		t.Fatalf("%d follow-ups linked to the round before deleting it, want 2", linked)
	}

	mustExec(t, db, `DELETE FROM rounds WHERE id = ?`, l.roundA1)

	got := rowMaps(t, db, "followups", cols)
	if len(got) != len(want) {
		t.Fatalf("%d follow-ups after deleting a round, want all %d: its thank-yous went with it", len(got), len(want))
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("after deleting a round:\ngot  %v\nwant %v (only the links to it cleared)", got, want)
	}
}

// TestR84_DeletingAnApplicationStillDeletesItsFollowUps: the rebuilt table
// is still the application's child.
func TestR84_DeletingAnApplicationStillDeletesItsFollowUps(t *testing.T) {
	db, l := seedLegacy(t)
	db = l.upgrade(t, db, nil)
	others := count(t, db, `SELECT count(*) FROM followups WHERE application_id = ?`, l.appB)

	mustExec(t, db, `DELETE FROM applications WHERE id = ?`, l.appA)

	if n := count(t, db, `SELECT count(*) FROM followups WHERE application_id = ?`, l.appA); n != 0 {
		t.Fatalf("%d follow-ups left for a deleted application", n)
	}
	if n := count(t, db, `SELECT count(*) FROM followups WHERE application_id = ?`, l.appB); n != others || n == 0 {
		t.Fatalf("the other application has %d follow-ups, want its %d", n, others)
	}
}

// TestR84_NewKindsAcceptedUnknownRefused: the four kinds, as Go names
// them, and nothing else. A due item is one of the kinds that fall due:
// custom never does (R86).
func TestR84_NewKindsAcceptedUnknownRefused(t *testing.T) {
	db, l := seedLegacy(t)
	db = l.upgrade(t, db, nil)
	insert := func(kind string) error {
		_, err := exec(t, db, `INSERT INTO followups (application_id, kind, status, created_at) VALUES (?, ?, 'draft', ?)`,
			l.appA, kind, now())
		return err
	}
	insertDue := func(kind, dueKind string) error {
		_, err := exec(t, db, `INSERT INTO followups (application_id, kind, due_kind, status, created_at) VALUES (?, ?, ?, 'draft', ?)`,
			l.appA, kind, dueKind, now())
		return err
	}
	refusedByCheck := func(err error) bool { return err != nil && strings.Contains(err.Error(), "CHECK constraint failed") }
	for _, k := range []followups.Kind{followups.KindAppliedNudge, followups.KindThankYou, followups.KindCheckIn, followups.KindCustom} {
		if err := insert(string(k)); err != nil {
			t.Errorf("kind %q refused: %v", k, err)
		}
	}
	for _, k := range []string{"birthday", "", "Thank_You"} {
		if err := insert(k); !refusedByCheck(err) {
			t.Errorf("unknown kind %q: err %v, want the kind check to refuse it", k, err)
		}
	}
	for _, k := range []followups.Kind{followups.KindAppliedNudge, followups.KindThankYou, followups.KindCheckIn} {
		if err := insertDue(string(followups.KindCustom), string(k)); err != nil {
			t.Errorf("due kind %q refused: %v", k, err)
		}
	}
	for _, k := range []string{string(followups.KindCustom), "birthday", ""} {
		if err := insertDue(string(followups.KindCheckIn), k); !refusedByCheck(err) {
			t.Errorf("due kind %q: err %v, want the due kind check to refuse it", k, err)
		}
	}
	// A draft's kind can be switched (R84).
	if _, err := exec(t, db, `UPDATE followups SET kind = ? WHERE id = ?`, string(followups.KindCheckIn), l.followups[3]); err != nil {
		t.Errorf("switching an old thank-you to a check-in: %v", err)
	}
}

// TestR85_ApplicationsGetEmptyQuestions: every application, old or new,
// starts with no questions to ask and no model, stored as rounds.questions
// is: a JSON list, never NULL.
func TestR85_ApplicationsGetEmptyQuestions(t *testing.T) {
	db, l := seedLegacy(t)
	db = l.upgrade(t, db, nil)
	fresh := newApp(t, db, "https://jobs.example/c")
	for _, id := range []int64{l.appA, l.appB, fresh} {
		var qs, model string
		if err := db.Reader().QueryRowContext(ctx, `SELECT questions, questions_model FROM applications WHERE id = ?`, id).
			Scan(&qs, &model); err != nil {
			t.Fatal(err)
		}
		if qs != "[]" || model != "" {
			t.Errorf("application %d: questions %q, model %q; want [] and ''", id, qs, model)
		}
	}
	for _, bad := range []string{
		`UPDATE applications SET questions = 'not json' WHERE id = ?`,
		`UPDATE applications SET questions = NULL WHERE id = ?`,
		`UPDATE applications SET questions_model = NULL WHERE id = ?`,
	} {
		if _, err := exec(t, db, bad, fresh); err == nil {
			t.Errorf("accepted: %s", bad)
		}
	}
	mustExec(t, db, `UPDATE applications SET questions = ?, questions_model = 'a-model' WHERE id = ?`,
		`["What does success look like in the first year?"]`, fresh)
}
