package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/bot-bbio/legaj/internal/update"
)

// productVersion reads wails.json's product version, which the Windows file
// info and the release workflow take.
func productVersion(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("wails.json")
	if err != nil {
		t.Fatal(err)
	}
	var w struct {
		Info struct {
			ProductVersion string `json:"productVersion"`
		} `json:"info"`
	}
	if err := json.Unmarshal(b, &w); err != nil {
		t.Fatal(err)
	}
	return w.Info.ProductVersion
}

// TestR103_VersionsAgree: app.go's dev version and wails.json's product
// version have the same major version, so the About line and the Windows
// file info name the same release line. A patch release that raises
// wails.json alone (the release workflow checks the tag against it) still
// passes.
func TestR103_VersionsAgree(t *testing.T) {
	product := productVersion(t)
	if !strings.HasSuffix(version, "-dev") {
		t.Fatalf("app.go says %q; a source build is a -dev version (the release stamps its own, R39)", version)
	}
	if _, err := update.Compare(product, version); err != nil {
		t.Fatalf("wails.json's %q or app.go's %q isn't a version: %v", product, version, err)
	}
	major := func(v string) string { m, _, _ := strings.Cut(v, "."); return m }
	if major(version) != major(product) {
		t.Fatalf("app.go's major version (%s) isn't wails.json's (%s)", version, product)
	}
}

// TestR103_DevBuildIsNotOlderThanV2Release: the update check no longer offers
// v2.0.0 to a V3 build.
func TestR103_DevBuildIsNotOlderThanV2Release(t *testing.T) {
	if c, err := update.Compare(version, "2.0.0"); err != nil || c <= 0 {
		t.Fatalf("Compare(%q, 2.0.0) = %d, %v; want newer", version, c, err)
	}
}
