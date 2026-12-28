//go:build !live

package live_test

import (
	"testing"

	"github.com/bot-bbio/legaj/internal/testenv"
)

// TestMain for the untagged build, which runs only the letter evaluation's
// scoring tests (R96). With the live tag, live_test.go has the TestMain.
func TestMain(m *testing.M) { testenv.Main(m) }
