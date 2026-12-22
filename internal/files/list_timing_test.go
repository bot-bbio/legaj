//go:build !race

package files_test

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/bot-bbio/legaj/internal/files"
)

// TestR58_AThousandFilesListQuickly: 1,000 files list in under 200 ms.
//
// Built only without the race detector (D73), which slows code several
// times over and would measure itself rather than the listing; the app
// users run is never built with it. `go test -race` leaves this file out,
// so scripts/verify.ps1 runs it in a step of its own and checks that it
// passed (TestR58_TimingCheckRunsWithoutRace guards that step).
func TestR58_AThousandFilesListQuickly(t *testing.T) {
	dir := t.TempDir()
	for i := range 1000 {
		write(t, filepath.Join(dir, []string{"Cover Letters", "Resumes", "Old Docs", "Misc"}[i%4], fmt.Sprintf("file %04d.pdf", i)), "%PDF")
	}
	best := time.Hour
	for range 3 { // the best of three: a busy PC slows one run, not the code
		start := time.Now()
		got, _, err := files.List(dir)
		if err != nil || len(got) != 1000 {
			t.Fatalf("listed %d, %v", len(got), err)
		}
		best = min(best, time.Since(start))
	}
	if best > 200*time.Millisecond {
		t.Fatalf("1,000 files took %v, want < 200 ms", best)
	}
}
