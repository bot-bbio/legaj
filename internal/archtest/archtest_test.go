// Package archtest holds repository-wide architecture tests: rules that apply
// to the whole source tree rather than to one package's behaviour.
package archtest

import (
	"bytes"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/bot-bbio/legaj/internal/testenv"
)

func TestMain(m *testing.M) { testenv.Main(m) }

// skipDirs are never scanned: VCS data, local-only harness docs, dependencies,
// and V1 runtime/build output that is gitignored and not part of the source tree.
var skipDirs = map[string]bool{
	".git":          true,
	".agent":        true,
	".claude":       true,
	".workflow":     true,
	".pytest_cache": true,
	"node_modules":  true,
	"scratch":       true,
	"outputs":       true,
	"references":    true,
	"dist":          true,
	"wailsjs":       true, // generated bindings, regenerated from Go on every build
}

// repoRoot walks up from the test's working directory to the go.mod.
func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found above test directory")
		}
		dir = parent
	}
}

// walkFiles calls visit for every regular file under root whose path is not
// inside a skipped directory. Paths passed to visit are slash-separated and
// relative to root.
func walkFiles(t *testing.T, root string, visit func(rel, abs string)) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		visit(filepath.ToSlash(rel), path)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// ---------------------------------------------------------------------------
// R6: no process spawning outside internal/proc
// ---------------------------------------------------------------------------

// spawnAPIs lists, per import path, the identifiers that create a process.
// exec.Cmd is included so a hand-built &exec.Cmd{} cannot dodge the rule.
var spawnAPIs = map[string]map[string]bool{
	"os/exec":                  {"Command": true, "CommandContext": true, "Cmd": true},
	"os":                       {"StartProcess": true},
	"syscall":                  {"StartProcess": true, "ForkExec": true, "CreateProcess": true, "CreateProcessAsUser": true},
	"golang.org/x/sys/windows": {"CreateProcess": true, "CreateProcessAsUser": true},
}

// findSpawnCalls returns "pkg.Name" for every process-spawning API referenced
// in the given Go source.
func findSpawnCalls(filename string, src []byte) ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	// Map each local import name to its path, honouring aliases.
	local := map[string]string{}
	for _, imp := range file.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			return nil, err
		}
		if _, watched := spawnAPIs[path]; !watched {
			continue
		}
		name := path[strings.LastIndex(path, "/")+1:]
		if imp.Name != nil {
			name = imp.Name.Name
		}
		if name == "." {
			return nil, errors.New("dot-import of " + path + " hides process-spawning calls; not allowed")
		}
		local[name] = path
	}
	var found []string
	ast.Inspect(file, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		ident, ok := sel.X.(*ast.Ident)
		if !ok {
			return true
		}
		path, ok := local[ident.Name]
		if ok && spawnAPIs[path][sel.Sel.Name] {
			found = append(found, fset.Position(sel.Pos()).String()+" "+ident.Name+"."+sel.Sel.Name)
		}
		return true
	})
	return found, nil
}

func TestR6_DetectorCatchesEachSpawnForm(t *testing.T) {
	cases := map[string]string{
		"exec.Command":        `package p; import "os/exec"; var _ = exec.Command("x")`,
		"exec.CommandContext": `package p; import "os/exec"; var _ = exec.CommandContext(nil, "x")`,
		"exec.Cmd literal":    `package p; import "os/exec"; var _ = &exec.Cmd{Path: "x"}`,
		"aliased exec":        `package p; import run "os/exec"; var _ = run.Command("x")`,
		"os.StartProcess":     `package p; import "os"; var _, _ = os.StartProcess("x", nil, nil)`,
		"syscall.StartProcess": `package p; import "syscall"
var _, _, _ = syscall.StartProcess("x", nil, nil)`,
		"windows.CreateProcess": `package p; import "golang.org/x/sys/windows"; var _ = windows.CreateProcess`,
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			found, err := findSpawnCalls("case.go", []byte(src))
			if err != nil {
				t.Fatal(err)
			}
			if len(found) == 0 {
				t.Fatalf("detector missed %s", name)
			}
		})
	}
	// A local variable that merely shares a name with a package is not flagged
	// unless that package is imported.
	clean := `package p; type T struct{}; func (T) Command() {}; var exec T; func f() { exec.Command() }`
	found, err := findSpawnCalls("clean.go", []byte(clean))
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 0 {
		t.Fatalf("false positive: %v", found)
	}
}

func TestR6_NoProcessSpawnOutsideProc(t *testing.T) {
	root := repoRoot(t)
	var violations []string
	walkFiles(t, root, func(rel, abs string) {
		if !strings.HasSuffix(rel, ".go") || strings.HasPrefix(rel, "internal/proc/") {
			return
		}
		src, err := os.ReadFile(abs)
		if err != nil {
			t.Fatal(err)
		}
		found, err := findSpawnCalls(abs, src)
		if err != nil {
			violations = append(violations, rel+": "+err.Error())
			return
		}
		violations = append(violations, found...)
	})
	if len(violations) > 0 {
		t.Fatalf("process-spawning calls outside internal/proc (use proc.Command):\n%s", strings.Join(violations, "\n"))
	}
}

// ---------------------------------------------------------------------------
// R34/R69: Gemini's raw error message stays inside the live suite
// ---------------------------------------------------------------------------

// unsafeMessageAllowed says where gemini.APIError.UnsafeMessage may appear:
// its definition, the gemini package's own tests, the live suite (synthetic
// data only) and this check.
func unsafeMessageAllowed(rel string) bool {
	switch {
	case rel == "internal/ai/gemini/gemini.go",
		rel == "internal/archtest/archtest_test.go",
		strings.HasPrefix(rel, "internal/ai/gemini/") && strings.HasSuffix(rel, "_test.go"),
		strings.HasPrefix(rel, "internal/live/"):
		return true
	}
	return false
}

func TestR34_UnsafeMessageOnlyInLiveSuite(t *testing.T) {
	root := repoRoot(t)
	var violations []string
	walkFiles(t, root, func(rel, abs string) {
		if !strings.HasSuffix(rel, ".go") || unsafeMessageAllowed(rel) {
			return
		}
		src, err := os.ReadFile(abs)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(src), "UnsafeMessage") {
			violations = append(violations, rel)
		}
	})
	if len(violations) > 0 {
		t.Fatalf("Gemini's raw error message can echo request content; only the live suite may read it:\n%s", strings.Join(violations, "\n"))
	}
}

// ---------------------------------------------------------------------------
// R67: no model ID is built into the app outside the seed
// ---------------------------------------------------------------------------

// modelID matches a model ID such as gemini-3.1-flash-lite, an alias such as
// gemini-flash-latest (which can move to a preview), or another Google family
// (gemma-3-27b-it), however it's quoted or prefixed ("models/gemini-…", a
// comment). "gemini" alone, the package and API name, doesn't match, nor
// does a name like the key's Credential Manager entry "gemini-api-key".
var modelID = regexp.MustCompile(`\bgemini-([0-9]|(flash|pro|ultra|nano|exp|live|embedding)\b)|\bgemma-[0-9]`)

// seedDeclaration is the one line allowed to name a model: the seed.
var seedDeclaration = regexp.MustCompile(`^\s*DefaultModel\s*=\s*"gemini-[0-9][^"]*"\s*$`)

// appCode reports whether rel is app code the R67 rule covers: Go outside
// tests, and the frontend's sources outside tests and the e2e harness.
func appCode(rel string) bool {
	switch {
	case strings.HasSuffix(rel, "_test.go"), strings.HasSuffix(rel, ".test.ts"), strings.HasSuffix(rel, ".e2e.ts"),
		strings.HasPrefix(rel, "frontend/e2e/"):
		return false
	case strings.HasSuffix(rel, ".go"):
		return true
	case strings.HasPrefix(rel, "frontend/"):
		for _, ext := range []string{".ts", ".svelte", ".js", ".mjs", ".html"} {
			if strings.HasSuffix(rel, ext) {
				return true
			}
		}
	}
	return false
}

// modelIDViolations lists the lines of src that name a model ID. In
// gemini.go only the seed's declaration may (R67, D42).
func modelIDViolations(rel string, src []byte) []string {
	var out []string
	for i, line := range strings.Split(string(src), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if !modelID.MatchString(line) {
			continue
		}
		if rel == "internal/ai/gemini/gemini.go" && seedDeclaration.MatchString(line) {
			continue
		}
		out = append(out, rel+":"+strconv.Itoa(i+1)+": "+strings.TrimSpace(line))
	}
	return out
}

// TestR67_DetectorCatchesModelIDs: the rule sees IDs in every form app code
// can hold them, and exempts only the seed (gate V3-1 F6).
func TestR67_DetectorCatchesModelIDs(t *testing.T) {
	for _, c := range []struct {
		rel, src string
		want     int
	}{
		{"frontend/src/views/Settings.svelte", `<option value='gemini-2.5-flash'>Flash</option>`, 1},
		{"frontend/src/lib/models.ts", "export const fallback = `gemini-3.1-flash`;", 1},
		{"internal/ai/chain.go", `const next = "models/gemini-3.1-flash"`, 1},
		{"internal/core/core.go", "// falls back to gemini-2.5-flash", 1},
		// Aliases and other families are model IDs too (gate V3-1 r2 C2-3).
		{"internal/ai/chain.go", `fallback := "gemini-flash-latest"`, 1},
		{"internal/ai/chain.go", `fallback := "gemini-flash-lite-latest"`, 1},
		{"frontend/src/lib/models.ts", "const local = 'gemma-3-27b-it';", 1},
		{"internal/ai/gemini/gemini.go", "package gemini // talks to the gemini API", 0},
		{"internal/secrets/secrets.go", `keyringUser = "gemini-api-key"`, 0},
		{"internal/ai/gemini/gemini.go", "const (\n\tDefaultModel = \"gemini-3.1-flash-lite\"\n)", 0},
		{"internal/ai/gemini/gemini.go", "\tDefaultModel = \"gemini-3.1-flash-lite\"\n\tsecond = \"gemini-2.5-flash\"", 1},
		{"internal/ai/gemini/gemini.go", "\tDefaultModel = \"gemini-3.1-flash-lite\" // or gemini-2.5-flash", 1},
	} {
		if got := len(modelIDViolations(c.rel, []byte(c.src))); got != c.want {
			t.Errorf("%s %q: %d violations, want %d", c.rel, c.src, got, c.want)
		}
	}
	for rel, want := range map[string]bool{
		"internal/ai/gemini/models.go":        true,
		"internal/ai/gemini/models_test.go":   false,
		"frontend/src/views/Settings.svelte":  true,
		"frontend/src/lib/api.ts":             true,
		"frontend/src/views/Settings.test.ts": false,
		"frontend/e2e/fixtures.ts":            false,
		"scripts/live.ps1":                    false,
		"README.md":                           false,
	} {
		if got := appCode(rel); got != want {
			t.Errorf("appCode(%s) = %v, want %v", rel, got, want)
		}
	}
}

func TestR67_NoModelIDOutsideTheSeed(t *testing.T) {
	root := repoRoot(t)
	var violations []string
	walkFiles(t, root, func(rel, abs string) {
		if !appCode(rel) {
			return
		}
		src, err := os.ReadFile(abs)
		if err != nil {
			t.Fatal(err)
		}
		violations = append(violations, modelIDViolations(rel, src)...)
	})
	if len(violations) > 0 {
		t.Fatalf("model IDs belong only in the seed (gemini.DefaultModel); everything else comes from the live listing (R67, D42):\n%s", strings.Join(violations, "\n"))
	}
}

// ---------------------------------------------------------------------------
// R50: the one allowed side-by-side split is the Files tab's details pane
// ---------------------------------------------------------------------------

// TestR50_AllowedSplitOnlyInFiles: the layout suite's side-column check
// exempts anything under data-allowed-split, so the attribute may appear
// only in the Files view (R58), never on another screen (gate V3-1 F2).
func TestR50_AllowedSplitOnlyInFiles(t *testing.T) {
	root := repoRoot(t)
	var violations []string
	walkFiles(t, root, func(rel, abs string) {
		if !strings.HasPrefix(rel, "frontend/src/") || !appCode(rel) || rel == "frontend/src/views/Files.svelte" {
			return
		}
		src, err := os.ReadFile(abs)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(src, []byte("data-allowed-split")) {
			violations = append(violations, rel)
		}
	})
	if len(violations) > 0 {
		t.Fatalf("data-allowed-split exempts a screen from R50's no-side-column check; only views/Files.svelte may use it:\n%s", strings.Join(violations, "\n"))
	}
}

// ---------------------------------------------------------------------------
// R36: every test binary runs behind the real-data guard
// ---------------------------------------------------------------------------

const testenvPath = "github.com/bot-bbio/legaj/internal/testenv"

// hasGuardedTestMain reports whether the Go source declares
// func TestMain(m *testing.M) and calls testenv.Main inside it.
func hasGuardedTestMain(filename string, src []byte) (bool, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, parser.SkipObjectResolution)
	if err != nil {
		return false, err
	}
	local := ""
	for _, imp := range file.Imports {
		if path, _ := strconv.Unquote(imp.Path.Value); path == testenvPath {
			local = "testenv"
			if imp.Name != nil {
				local = imp.Name.Name
			}
		}
	}
	if local == "" {
		return false, nil
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Name.Name != "TestMain" || fn.Body == nil {
			continue
		}
		found := false
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
				if id, ok := sel.X.(*ast.Ident); ok && id.Name == local && sel.Sel.Name == "Main" {
					found = true
				}
			}
			return !found
		})
		return found, nil
	}
	return false, nil
}

func TestR36_GuardDetector(t *testing.T) {
	good := `package p
import ("testing"; "github.com/bot-bbio/legaj/internal/testenv")
func TestMain(m *testing.M) { testenv.Main(m) }`
	bad := `package p
import "testing"
func TestMain(m *testing.M) { m.Run() }`
	if ok, err := hasGuardedTestMain("good_test.go", []byte(good)); err != nil || !ok {
		t.Fatalf("guarded TestMain not recognised: %v %v", ok, err)
	}
	if ok, err := hasGuardedTestMain("bad_test.go", []byte(bad)); err != nil || ok {
		t.Fatalf("unguarded TestMain accepted: %v %v", ok, err)
	}
}

func TestR36_EveryTestPackageUsesGuard(t *testing.T) {
	root := repoRoot(t)
	guarded := map[string]bool{} // dir -> has guarded TestMain
	walkFiles(t, root, func(rel, abs string) {
		if !strings.HasSuffix(rel, "_test.go") {
			return
		}
		dir := filepath.ToSlash(filepath.Dir(rel))
		if _, seen := guarded[dir]; !seen {
			guarded[dir] = false
		}
		src, err := os.ReadFile(abs)
		if err != nil {
			t.Fatal(err)
		}
		ok, err := hasGuardedTestMain(abs, src)
		if err != nil {
			t.Fatal(err)
		}
		if ok {
			guarded[dir] = true
		}
	})
	var missing []string
	for dir, ok := range guarded {
		if !ok {
			missing = append(missing, dir)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("A1: these test packages lack `func TestMain(m *testing.M) { testenv.Main(m) }`:\n%s", strings.Join(missing, "\n"))
	}
}

// ---------------------------------------------------------------------------
// R10: no tailoring surfaces
// ---------------------------------------------------------------------------

// frontendSourceExt are the file types under frontend/src that ship to users.
var frontendSourceExt = map[string]bool{".ts": true, ".svelte": true, ".js": true, ".html": true, ".css": true, ".json": true}

// promptTemplateExt are the file types that hold AI prompt text in Go packages.
var promptTemplateExt = map[string]bool{".tmpl": true, ".txt": true, ".md": true, ".prompt": true}

// isTailorScanTarget reports whether rel is in the R10 search scope: Go
// sources, frontend sources, and prompt templates under internal/ —
// excluding tests, which must be able to name the forbidden word.
func isTailorScanTarget(rel string) bool {
	base := filepath.Base(rel)
	ext := filepath.Ext(rel)
	switch {
	case strings.HasSuffix(base, "_test.go"),
		strings.HasSuffix(base, ".test.ts"),
		strings.HasSuffix(base, ".spec.ts"):
		return false
	case ext == ".go":
		return true
	case strings.HasPrefix(rel, "frontend/src/"):
		return frontendSourceExt[ext]
	case strings.HasPrefix(rel, "internal/"):
		return promptTemplateExt[ext]
	}
	return false
}

func TestR10_ScopeIncludesSourcesExcludesTests(t *testing.T) {
	in := []string{"main.go", "internal/letters/prompt.go", "frontend/src/App.svelte", "frontend/src/lib/nav.ts", "internal/letters/prompts/letter.tmpl"}
	out := []string{"internal/letters/prompt_test.go", "frontend/src/lib/nav.test.ts", "README.md", ".agent/PRD.md", "frontend/package.json"}
	for _, p := range in {
		if !isTailorScanTarget(p) {
			t.Errorf("%s should be scanned", p)
		}
	}
	for _, p := range out {
		if isTailorScanTarget(p) {
			t.Errorf("%s should not be scanned", p)
		}
	}
}

func TestR10_NoTailorReferences(t *testing.T) {
	root := repoRoot(t)
	needle := []byte("tailor")
	var hits []string
	walkFiles(t, root, func(rel, abs string) {
		if !isTailorScanTarget(rel) {
			return
		}
		src, err := os.ReadFile(abs)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range bytes.Split(src, []byte("\n")) {
			if bytes.Contains(bytes.ToLower(line), needle) {
				hits = append(hits, rel+":"+strconv.Itoa(i+1))
			}
		}
	})
	if len(hits) > 0 {
		t.Fatalf("D12: tailoring is out of scope forever, but %d line(s) mention it:\n%s", len(hits), strings.Join(hits, "\n"))
	}
}

// ---------------------------------------------------------------------------
// R58: the timing check runs without the race detector (D73)
// ---------------------------------------------------------------------------

// TestR58_TimingCheckRunsWithoutRace: the race detector slows code several
// times over, so R58's "1,000 files in 200 ms" bar is checked in a build
// without it, like the app users run. The test lives in a `!race` file, which
// `go test -race` leaves out, so verify must run it in a step of its own and
// insist that it passed: otherwise it would silently run nowhere. The race
// run gets a 20-minute budget, since a busy PC takes the slowest packages
// past go test's default 10 minutes (D73).
func TestR58_TimingCheckRunsWithoutRace(t *testing.T) {
	root := repoRoot(t)
	timing, err := os.ReadFile(filepath.Join(root, "internal", "files", "list_timing_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(timing, []byte("//go:build !race")) {
		t.Error("internal/files/list_timing_test.go must start with //go:build !race")
	}
	if !bytes.Contains(timing, []byte("func TestR58_AThousandFilesListQuickly(")) {
		t.Error("internal/files/list_timing_test.go must hold TestR58_AThousandFilesListQuickly")
	}

	verify, err := os.ReadFile(filepath.Join(root, "scripts", "verify.ps1"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"& $go test -race -count=1 -timeout 20m ./...",
		"--- PASS: TestR58_AThousandFilesListQuickly",
	} {
		if !bytes.Contains(verify, []byte(want)) {
			t.Errorf("scripts/verify.ps1 lacks %q", want)
		}
	}
	runs := 0
	for _, line := range strings.Split(string(verify), "\n") {
		if strings.Contains(line, "-run '^TestR58_AThousandFilesListQuickly$' ./internal/files/") {
			runs++
			if strings.Contains(line, "-race") {
				t.Errorf("scripts/verify.ps1 runs the timing check under -race: %s", strings.TrimSpace(line))
			}
		}
	}
	if runs != 1 {
		t.Errorf("scripts/verify.ps1 runs TestR58_AThousandFilesListQuickly on its own %d times, want 1", runs)
	}
}
