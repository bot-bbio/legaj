package savefolder_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// resolve is f.svc.Resolve, failing the test on an error.
func (f *fixture) resolve(t *testing.T, picked string) (string, bool) {
	t.Helper()
	got, current, err := f.svc.Resolve(ctx, picked)
	if err != nil {
		t.Fatalf("resolve %q: %v", picked, err)
	}
	return got, current
}

func mkdirs(t *testing.T, dirs ...string) {
	t.Helper()
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
}

// TestR101_PickedFolderGetsLeGaJ: a picked folder that is no LeGaJ folder
// and holds none saves to a LeGaJ folder inside it, made only when chosen.
func TestR101_PickedFolderGetsLeGaJ(t *testing.T) {
	f := newFixture(t)
	picked := filepath.Join(t.TempDir(), "Jobs")
	write(t, filepath.Join(picked, "notes.txt"), "the user's")
	mkdirs(t, filepath.Join(picked, "Resumes")) // one of the three isn't enough
	for _, p := range []string{picked, picked + `\`, picked + `\.\`} {
		if got, current := f.resolve(t, p); got != filepath.Join(picked, "LeGaJ") || current {
			t.Errorf("resolve %q = %q, %v; want %q", p, got, current, filepath.Join(picked, "LeGaJ"))
		}
	}
	if exists(filepath.Join(picked, "LeGaJ")) {
		t.Fatal("resolving made the folder")
	}
	if c := f.svc.Check(filepath.Join(picked, "LeGaJ")); !c.OK || c.Exists {
		t.Fatalf("check of the result = %+v", c)
	}
	// A file named LeGaJ isn't a folder to use: the check says so.
	file := t.TempDir()
	write(t, filepath.Join(file, "LeGaJ"), "a file")
	if got, _ := f.resolve(t, file); got != filepath.Join(file, "LeGaJ") {
		t.Fatalf("resolve beside a LeGaJ file = %q", got)
	}
	if c := f.svc.Check(filepath.Join(file, "LeGaJ")); c.OK || !strings.Contains(c.Reason, "a file, not a folder") {
		t.Fatalf("check of a LeGaJ file = %+v", c)
	}
}

// TestR101_FolderNamedLeGaJUsedAsIs: a picked folder named LeGaJ, in any
// case, is the save folder itself, whether or not it exists yet.
func TestR101_FolderNamedLeGaJUsedAsIs(t *testing.T) {
	f := newFixture(t)
	root := t.TempDir()
	for _, name := range []string{"LeGaJ", "legaj", "LEGAJ"} {
		p := filepath.Join(root, name+"-parent", name)
		mkdirs(t, p)
		if got, current := f.resolve(t, p); got != p || current {
			t.Errorf("resolve %q = %q, %v; want it as is", p, got, current)
		}
	}
	missing := filepath.Join(root, "new", "LeGaJ")
	if got, _ := f.resolve(t, missing); got != missing {
		t.Errorf("resolve of a LeGaJ folder still to make = %q", got)
	}
}

// TestR101_ExistingLeGaJInsideUsed: a picked folder holding a LeGaJ folder
// (any case) saves to that folder, under its own name; it wins over the
// three subfolders.
func TestR101_ExistingLeGaJInsideUsed(t *testing.T) {
	f := newFixture(t)
	picked := t.TempDir()
	mkdirs(t, filepath.Join(picked, "legaj"), filepath.Join(picked, "Cover Letters"), filepath.Join(picked, "Resumes"), filepath.Join(picked, "Old Docs"))
	if got, current := f.resolve(t, picked); got != filepath.Join(picked, "legaj") || current {
		t.Fatalf("resolve = %q, %v; want %q", got, current, filepath.Join(picked, "legaj"))
	}
	// Through a junction too: Windows opens it as a folder. (Its own name,
	// not the one LeGaJ would make, shows it was found.)
	other := t.TempDir()
	target := t.TempDir()
	junction(t, filepath.Join(other, "legaj"), target)
	if got, _ := f.resolve(t, other); got != filepath.Join(other, "legaj") {
		t.Fatalf("resolve with a LeGaJ junction = %q", got)
	}
}

// TestR101_ThreeSubfoldersUsedAsIs: a picked folder that already holds
// Cover Letters, Resumes and Old Docs (any case) is used as it is, so a job
// folder of the user's isn't buried a level down (D104, D48).
func TestR101_ThreeSubfoldersUsedAsIs(t *testing.T) {
	f := newFixture(t)
	picked := filepath.Join(t.TempDir(), "Job Hunt")
	mkdirs(t, filepath.Join(picked, "cover letters"), filepath.Join(picked, "RESUMES"), filepath.Join(picked, "Old Docs"))
	if got, current := f.resolve(t, picked); got != picked || current {
		t.Fatalf("resolve = %q, %v; want %q", got, current, picked)
	}
	// Two of the three aren't enough.
	two := t.TempDir()
	mkdirs(t, filepath.Join(two, "Cover Letters"), filepath.Join(two, "Resumes"))
	if got, _ := f.resolve(t, two); got != filepath.Join(two, "LeGaJ") {
		t.Fatalf("resolve with two of the three = %q", got)
	}
	// Files with those names aren't the folders.
	files := t.TempDir()
	for _, n := range []string{"Cover Letters", "Resumes", "Old Docs"} {
		write(t, filepath.Join(files, n), "x")
	}
	if got, _ := f.resolve(t, files); got != filepath.Join(files, "LeGaJ") {
		t.Fatalf("resolve beside three files = %q", got)
	}
}

// TestR101_CurrentFolderChangesNothing: picking the current save folder
// again, however it's written, changes nothing.
func TestR101_CurrentFolderChangesNothing(t *testing.T) {
	f := newFixture(t)
	cur := filepath.Join(t.TempDir(), "Jobs")
	if _, err := f.svc.Choose(ctx, cur); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "Shortcut")
	junction(t, link, cur)
	for _, p := range []string{cur, strings.ToUpper(cur), cur + `\`, link} {
		if got, current := f.resolve(t, p); got != cur || !current {
			t.Errorf("resolve %q = %q, %v; want the current folder, unchanged", p, got, current)
		}
	}
	// Not yet chosen, nothing is current: the default is named LeGaJ.
	g := newFixture(t)
	def, err := g.svc.Current(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got, current := g.resolve(t, def.Path); got != def.Path || current {
		t.Fatalf("resolve of the unchosen default = %q, %v", got, current)
	}
}

// TestR101_PickInsideCurrentFolderChangesNothing: Windows' folder dialog
// reopens the last folder used, so a pick inside the save folder means it,
// not a LeGaJ folder inside one of its subfolders (SR3-11).
func TestR101_PickInsideCurrentFolderChangesNothing(t *testing.T) {
	f := newFixture(t)
	cur := filepath.Join(t.TempDir(), "LeGaJ")
	if _, err := f.svc.Choose(ctx, cur); err != nil {
		t.Fatal(err)
	}
	deep := filepath.Join(cur, "Resumes", "2026")
	mkdirs(t, deep)
	for _, p := range []string{filepath.Join(cur, "Resumes"), filepath.Join(cur, "Cover Letters"), deep} {
		if got, current := f.resolve(t, p); got != cur || !current {
			t.Errorf("resolve %q = %q, %v; want the current folder, unchanged", p, got, current)
		}
	}
	// A shortcut (a junction) to a folder inside it counts as inside it.
	link := filepath.Join(t.TempDir(), "My Resumes")
	junction(t, link, filepath.Join(cur, "Resumes"))
	if got, current := f.resolve(t, link); got != cur || !current {
		t.Errorf("resolve of a junction into it = %q, %v; want the current folder, unchanged", got, current)
	}
	// A sibling whose name starts the same is outside it.
	sibling := cur + " old"
	mkdirs(t, sibling)
	if got, current := f.resolve(t, sibling); current || got != filepath.Join(sibling, "LeGaJ") {
		t.Fatalf("resolve of a sibling = %q, %v", got, current)
	}
	// The folder holding the save folder resolves to its LeGaJ folder, the
	// current one: nothing changes either.
	if got, current := f.resolve(t, filepath.Dir(cur)); got != cur || !current {
		t.Fatalf("resolve of the parent = %q, %v; want the current folder, unchanged", got, current)
	}
}

// TestR54_MoveStillBringsTrackedFiles: changing to a picked folder moves
// LeGaJ's files into its LeGaJ folder, and the user's files stay.
func TestR54_MoveStillBringsTrackedFiles(t *testing.T) {
	f := newFixture(t)
	f.upload(t, "Ada CV.pdf", cv)
	a := filepath.Join(t.TempDir(), "A")
	if _, err := f.svc.Choose(ctx, a); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(a, "Resumes", "mine.txt"), "the user's")
	picked := filepath.Join(t.TempDir(), "D-drive Jobs")
	write(t, filepath.Join(picked, "notes.txt"), "the user's notes")
	to, _ := f.resolve(t, picked)
	got, err := f.svc.Choose(ctx, to)
	if err != nil || got.Path != filepath.Join(picked, "LeGaJ") {
		t.Fatalf("choose %q = %+v, %v", to, got, err)
	}
	if read(t, filepath.Join(picked, "LeGaJ", "Resumes", "Ada CV.pdf")) != cv || exists(filepath.Join(a, "Resumes", "Ada CV.pdf")) {
		t.Fatal("the resume copy didn't move into the LeGaJ folder")
	}
	if !exists(filepath.Join(a, "Resumes", "mine.txt")) || read(t, filepath.Join(picked, "notes.txt")) != "the user's notes" {
		t.Fatal("a file of the user's moved or changed")
	}
	for _, sub := range []string{"Cover Letters", "Resumes", "Old Docs"} {
		if !exists(filepath.Join(picked, "LeGaJ", sub)) {
			t.Errorf("%s wasn't made in the LeGaJ folder", sub)
		}
		if exists(filepath.Join(picked, sub)) {
			t.Errorf("%s was made in the picked folder itself", sub)
		}
	}
}

// TestR55_NothingWrittenOver: a LeGaJ folder found in the picked folder may
// hold the user's files under LeGaJ's names; the move goes beside them.
func TestR55_NothingWrittenOver(t *testing.T) {
	f := newFixture(t)
	f.upload(t, "Ada CV.pdf", cv)
	a := filepath.Join(t.TempDir(), "A")
	if _, err := f.svc.Choose(ctx, a); err != nil {
		t.Fatal(err)
	}
	picked := t.TempDir()
	write(t, filepath.Join(picked, "LeGaJ", "Resumes", "Ada CV.pdf"), "the user's own file")
	to, _ := f.resolve(t, picked)
	if _, err := f.svc.Choose(ctx, to); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(picked, "LeGaJ", "Resumes", "Ada CV.pdf")) != "the user's own file" {
		t.Fatal("the user's file was written over")
	}
	if read(t, filepath.Join(picked, "LeGaJ", "Resumes", "Ada CV (2).pdf")) != cv {
		t.Fatal("LeGaJ's copy didn't arrive beside it")
	}
}
