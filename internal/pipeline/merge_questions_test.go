package pipeline_test

import (
	"database/sql"
	"testing"
)

// TestR85_QuestionsMoveWithTheMerge (G-I5): questions to ask belong to the
// application (R85), so an Undo that merges a deleted application into its
// live duplicate carries them over, with their model, when the live row
// has none; a live row's own list (and model) wins otherwise. Either way
// the purge of the old row loses nothing the live row shows.
func TestR85_QuestionsMoveWithTheMerge(t *testing.T) {
	const (
		oldList  = `["What does a first week look like?","Who would I work with?"]`
		liveList = `["How is success measured?"]`
	)
	for _, c := range []struct {
		name                string
		live, liveModel     string
		wantList, wantModel string
	}{
		{"the live row has none", `[]`, "", oldList, "model-old"},
		{"the live row has its own", liveList, "model-live", liveList, "model-live"},
	} {
		t.Run(c.name, func(t *testing.T) {
			sf := newSvc(t)
			set := func(id int64, list, model string) {
				t.Helper()
				if err := sf.db.Tx(ctx, func(tx *sql.Tx) error {
					_, err := tx.ExecContext(ctx, `UPDATE applications SET questions = ?, questions_model = ? WHERE id = ?`, list, model, id)
					return err
				}); err != nil {
					t.Fatal(err)
				}
			}
			const u = "https://jobs.example/11"
			first := sf.add(t, "Acme", "Dev", u)
			set(first, oldList, "model-old")
			res, err := sf.svc.Delete(ctx, []int64{first})
			if err != nil {
				t.Fatal(err)
			}
			second := sf.add(t, "Acme", "Dev", u) // re-pasted within the window
			set(second, c.live, c.liveModel)

			undo, err := sf.svc.Undo(ctx, res.UndoID)
			if err != nil {
				t.Fatal(err)
			}
			if len(undo.MergedInto) != 1 || undo.MergedInto[0] != second {
				t.Fatalf("setup: undo = %+v, want a merge into %d", undo, second)
			}
			sf.timers.fireAll() // the old row is purged
			var list, model string
			if err := sf.db.Reader().QueryRowContext(ctx, `SELECT questions, questions_model FROM applications WHERE id = ?`, second).
				Scan(&list, &model); err != nil {
				t.Fatal(err)
			}
			if list != c.wantList || model != c.wantModel {
				t.Fatalf("live row's questions = %s (model %q), want %s (model %q)", list, model, c.wantList, c.wantModel)
			}
		})
	}
}
