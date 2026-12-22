package apphome_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/bot-bbio/legaj/internal/apphome"
	"github.com/bot-bbio/legaj/internal/testenv"
)

func TestMain(m *testing.M) { testenv.Main(m) }

func TestR2_HomeFromEnv(t *testing.T) {
	want := t.TempDir()
	t.Setenv(apphome.EnvVar, want)
	got, err := apphome.Dir()
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("Dir() = %q, want %q", got, want)
	}
}

func TestR2_HomeFromEnvIsMadeAbsolute(t *testing.T) {
	t.Setenv(apphome.EnvVar, "relative-home")
	got, err := apphome.Dir()
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(got) {
		t.Fatalf("Dir() = %q, want an absolute path", got)
	}
}

func TestR2_DefaultHomeIsLocalAppData(t *testing.T) {
	local := t.TempDir()
	t.Setenv(apphome.EnvVar, "")
	t.Setenv("LOCALAPPDATA", local)
	got, err := apphome.Dir()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(local, "LeGaJ"); got != want {
		t.Fatalf("Dir() = %q, want %q", got, want)
	}
}

func TestR2_EnsureCreatesDir(t *testing.T) {
	dir := filepath.Join(testenv.Isolate(t), "nested", "home")
	if err := apphome.Ensure(dir); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		t.Fatalf("Ensure did not create %q: %v", dir, err)
	}
}

// TestR54_DocumentsDir: $LEGAJ_DOCUMENTS wins, made absolute; otherwise
// it's Windows' known Documents folder. Neither is created.
func TestR54_DocumentsDir(t *testing.T) {
	want := filepath.Join(t.TempDir(), "Docs")
	t.Setenv(apphome.DocumentsEnvVar, "  "+want+"  ")
	got, err := apphome.DocumentsDir()
	if err != nil || got != want {
		t.Fatalf("DocumentsDir = %q, %v; want %q", got, err, want)
	}
	if _, err := os.Stat(want); !os.IsNotExist(err) {
		t.Fatalf("the folder was created: %v", err)
	}
	t.Setenv(apphome.DocumentsEnvVar, "")
	known, err := apphome.DocumentsDir()
	if err != nil || !filepath.IsAbs(known) || known != filepath.Clean(known) {
		t.Fatalf("the known Documents folder: %q, %v", known, err)
	}
}
