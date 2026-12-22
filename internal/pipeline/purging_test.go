package pipeline_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

// TestR81_PurgingHooksRunInsideThePurge: a purging hook sees the rows
// before they go, and what it returns runs only once the purge commits.
// Its error stops the purge, so the rows stay for the next try; with
// nothing to purge it isn't called.
func TestR81_PurgingHooksRunInsideThePurge(t *testing.T) {
	sf := newSvc(t)
	id := sf.add(t, "Gone", "Dev", "")
	if _, err := sf.svc.Delete(ctx, []int64{id}); err != nil {
		t.Fatal(err)
	}
	rows := func() int { return count(t, sf.db, `SELECT count(*) FROM applications WHERE id = ?`, id) }
	fail := true
	calls, seen, after := 0, 0, -1
	sf.svc.OnPurging(func(ctx context.Context, tx *sql.Tx, ids []int64) (func(), error) {
		calls++
		if len(ids) != 1 || ids[0] != id {
			t.Errorf("hook got %v, want [%d]", ids, id)
		}
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM applications WHERE id = ?`, id).Scan(&seen); err != nil {
			return nil, err
		}
		if fail {
			return nil, errors.New("the hook failed")
		}
		return func() { after = rows() }, nil
	})
	if _, err := sf.svc.PurgeDeleted(ctx); err == nil {
		t.Fatal("a purging hook's error must stop the purge")
	}
	if calls != 1 || seen != 1 || rows() != 1 || after != -1 {
		t.Fatalf("calls %d, seen %d, rows %d, after %d: the failed purge must keep the row and run nothing after", calls, seen, rows(), after)
	}
	fail = false
	if n, err := sf.svc.PurgeDeleted(ctx); err != nil || n != 1 {
		t.Fatalf("purge: %d, %v", n, err)
	}
	if after != 0 {
		t.Fatalf("the after-work saw %d rows: it must run once the purge has committed", after)
	}
	if _, err := sf.svc.PurgeDeleted(ctx); err != nil || calls != 2 {
		t.Fatalf("with nothing to purge: %v, hook called %d times, want 2", err, calls)
	}
}
