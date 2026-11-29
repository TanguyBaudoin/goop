package installer

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/TanguyBaudoin/goop/internal/manifest"
	"github.com/TanguyBaudoin/goop/internal/paths"
)

// These tests cover the case that used to lose a command silently: two
// installed packages declaring the same name. The defect was reproduced
// against the real buckets first -- `goop install btop`, then
// `goop install btop-lhm`, then `goop uninstall btop-lhm`, and the btop
// command was gone while `goop list` still showed btop installed. 415
// names in the real main+extras corpus are declared by two or more
// manifests, so this is the ordinary case, not a corner.

// fakeApp lays down an app directory with a real executable file at
// current\<exe>, which is what createShims insists on before writing a
// shim. The bytes are irrelevant; its existence is not.
func fakeApp(t *testing.T, app, exe string) string {
	t.Helper()
	dir := paths.AppCurrent(app)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, exe)
	if err := os.WriteFile(target, []byte("MZ"), 0o644); err != nil {
		t.Fatal(err)
	}
	return target
}

// shimFor installs one bin entry for app, through the production path.
func shimFor(t *testing.T, app, shimName, exe string) {
	t.Helper()
	fakeApp(t, app, exe)
	if err := createShims(app, []manifest.BinEntry{{Name: shimName, Exe: exe}}); err != nil {
		t.Fatalf("createShims(%s): %v", app, err)
	}
}

func shimsPresent(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(paths.Shims())
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if e.Name() == "shim-master.exe" {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)
	return names
}

func TestShimCollision_DisplacesRatherThanOverwrites(t *testing.T) {
	isolateRoot(t)
	shimFor(t, "btop", "btop", "btop.exe")
	shimFor(t, "btop-lhm", "btop", "btop.exe")

	entry, err := ShimInfo("btop")
	if err != nil {
		t.Fatalf("ShimInfo: %v", err)
	}
	if entry.Source != "btop-lhm" {
		t.Errorf("live shim source = %q, want btop-lhm (the app installed last)", entry.Source)
	}
	if got := entry.Alternatives; len(got) != 1 || got[0] != "btop" {
		t.Errorf("alternatives = %v, want [btop]: the displaced app must be recoverable", got)
	}
	if !fileExists(filepath.Join(paths.Shims(), "btop.shim.btop")) {
		t.Error("btop.shim.btop missing: the displaced sidecar was overwritten instead of kept")
	}
}

func TestShimCollision_SurvivingAppGetsItsCommandBack(t *testing.T) {
	isolateRoot(t)
	shimFor(t, "btop", "btop", "btop.exe")
	shimFor(t, "btop-lhm", "btop", "btop.exe")

	// What `goop uninstall btop-lhm` does to the shim.
	removeShimFor("btop-lhm", "btop")

	entry, err := ShimInfo("btop")
	if err != nil {
		t.Fatalf("after removing the other provider, btop has no shim at all: %v", err)
	}
	if entry.Source != "btop" {
		t.Errorf("source = %q, want btop: the surviving app must get the name back", entry.Source)
	}
	if !strings.Contains(entry.Target, filepath.Join("apps", "btop", "current")) {
		t.Errorf("target = %q, want it under apps\\btop\\current", entry.Target)
	}
	if len(entry.Alternatives) != 0 {
		t.Errorf("alternatives = %v, want none left", entry.Alternatives)
	}
	if !fileExists(shimExeFor("btop")) {
		t.Error("btop.exe was removed even though btop still provides the command")
	}
}

func TestShimRemoval_AlternativeOwnerLosesOnlyItsAlternative(t *testing.T) {
	isolateRoot(t)
	shimFor(t, "btop", "btop", "btop.exe")
	shimFor(t, "btop-lhm", "btop", "btop.exe")

	// btop is now the alternative, not the live owner. Uninstalling it
	// must not disturb the command btop-lhm provides.
	removeShimFor("btop", "btop")

	entry, err := ShimInfo("btop")
	if err != nil {
		t.Fatalf("live shim lost when an alternative's owner was removed: %v", err)
	}
	if entry.Source != "btop-lhm" {
		t.Errorf("source = %q, want btop-lhm: removing the alternative must leave the live shim alone", entry.Source)
	}
	if len(entry.Alternatives) != 0 {
		t.Errorf("alternatives = %v, want none: btop's alternative should be gone", entry.Alternatives)
	}
}

func TestShimRemoval_LastProviderTakesTheExeToo(t *testing.T) {
	isolateRoot(t)
	shimFor(t, "btop", "btop", "btop.exe")

	removeShimFor("btop", "btop")

	if names := shimsPresent(t); len(names) != 0 {
		t.Errorf("shims left behind: %v -- the last provider's removal must leave nothing", names)
	}
}

func TestShimReinstall_DoesNotDisplaceItself(t *testing.T) {
	isolateRoot(t)
	shimFor(t, "btop", "btop", "btop.exe")
	shimFor(t, "btop", "btop", "btop.exe") // reinstall, or an upgrade

	entry, err := ShimInfo("btop")
	if err != nil {
		t.Fatalf("ShimInfo: %v", err)
	}
	if len(entry.Alternatives) != 0 {
		t.Errorf("alternatives = %v, want none: an app must not become its own alternative", entry.Alternatives)
	}
}

func TestShimDisplacement_DropsTheStaleAlternative(t *testing.T) {
	isolateRoot(t)
	// A, then B, then A again: B's alternative is A's old sidecar, and
	// when A takes the name back the B-alternative written now must
	// replace it rather than sit beside an obsolete one.
	shimFor(t, "appa", "x", "x.exe")
	shimFor(t, "appb", "x", "x.exe")
	shimFor(t, "appa", "x", "x.exe")

	entry, err := ShimInfo("x")
	if err != nil {
		t.Fatalf("ShimInfo: %v", err)
	}
	if entry.Source != "appa" {
		t.Errorf("source = %q, want appa", entry.Source)
	}
	if got := entry.Alternatives; len(got) != 1 || got[0] != "appb" {
		t.Errorf("alternatives = %v, want exactly [appb]", got)
	}
}

func TestShimPromotion_PicksTheMostRecentlyDisplaced(t *testing.T) {
	isolateRoot(t)
	shimFor(t, "first", "x", "x.exe")
	shimFor(t, "second", "x", "x.exe")
	shimFor(t, "third", "x", "x.exe")

	// Make the displacement order unambiguous on a filesystem whose
	// timestamp resolution is coarser than this test runs.
	older := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(altFor("x", "first"), older, older); err != nil {
		t.Fatal(err)
	}

	removeShimFor("third", "x")

	entry, err := ShimInfo("x")
	if err != nil {
		t.Fatalf("ShimInfo: %v", err)
	}
	if entry.Source != "second" {
		t.Errorf("source = %q, want second: the most recently displaced provider should be promoted", entry.Source)
	}
}

func TestShimOwner(t *testing.T) {
	isolateRoot(t)
	cases := []struct {
		name   string
		target string
		want   string
	}{
		{"inside the apps tree", filepath.Join(paths.Apps(), "jq", "current", "jq.exe"), "jq"},
		{"versioned rather than current", filepath.Join(paths.Apps(), "jq", "1.7.1", "jq.exe"), "jq"},
		{"case and slashes as a script might write them", strings.ToUpper(paths.Apps()) + "/JQ/current/jq.exe", "jq"},
		{"outside the apps tree", `C:\Windows\System32\hostname.exe`, ""},
		{"a path that merely starts like it", paths.Apps() + "-backup\\jq\\current\\jq.exe", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := shimOwner(c.target); got != c.want {
				t.Errorf("shimOwner(%q) = %q, want %q", c.target, got, c.want)
			}
		})
	}
}

func TestAddShim_External(t *testing.T) {
	isolateRoot(t)
	root := paths.Root()
	target := filepath.Join(root, "tool.exe")
	if err := os.WriteFile(target, []byte("MZ"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := AddShim("tool", target, "--flag"); err != nil {
		t.Fatalf("AddShim: %v", err)
	}
	entry, err := ShimInfo("tool")
	if err != nil {
		t.Fatalf("ShimInfo: %v", err)
	}
	if entry.Source != External {
		t.Errorf("source = %q, want %q", entry.Source, External)
	}
	if entry.Args != "--flag" {
		t.Errorf("args = %q, want --flag", entry.Args)
	}
	if !fileExists(shimExeFor("tool")) {
		t.Error("no tool.exe: an external shim still needs the hard-linked stub")
	}
}

func TestAddShim_RefusesMissingTargetAndPackageNames(t *testing.T) {
	isolateRoot(t)

	if err := AddShim("ghost", filepath.Join(paths.Root(), "not-there.exe"), ""); err == nil {
		t.Error("AddShim accepted a target that does not exist -- a shim pointing nowhere reports as working and fails only when run")
	}

	shimFor(t, "jq", "jq", "jq.exe")
	tool := filepath.Join(paths.Root(), "tool.exe")
	if err := os.WriteFile(tool, []byte("MZ"), 0o644); err != nil {
		t.Fatal(err)
	}
	// An external shim has no owning app, so no uninstall would ever
	// promote the package's sidecar back out of an alternative: taking
	// the name would strand it.
	if err := AddShim("jq", tool, ""); err == nil {
		t.Error("AddShim took a name a package provides; the package's shim would be unrecoverable")
	}
	if entry, err := ShimInfo("jq"); err != nil || entry.Source != "jq" {
		t.Errorf("the package's shim was disturbed anyway: %+v (err %v)", entry, err)
	}
}

func TestAlterShim(t *testing.T) {
	isolateRoot(t)
	shimFor(t, "btop", "btop", "btop.exe")
	shimFor(t, "btop-lhm", "btop", "btop.exe")

	if err := AlterShim("btop", "btop"); err != nil {
		t.Fatalf("AlterShim: %v", err)
	}
	entry, err := ShimInfo("btop")
	if err != nil {
		t.Fatalf("ShimInfo: %v", err)
	}
	if entry.Source != "btop" {
		t.Fatalf("source = %q, want btop", entry.Source)
	}
	if got := entry.Alternatives; len(got) != 1 || got[0] != "btop-lhm" {
		t.Errorf("alternatives = %v, want [btop-lhm]: the outgoing owner must stay switchable", got)
	}

	// And back, because a one-way switch would be a trap.
	if err := AlterShim("btop", "btop-lhm"); err != nil {
		t.Fatalf("AlterShim back: %v", err)
	}
	if entry, _ := ShimInfo("btop"); entry.Source != "btop-lhm" {
		t.Errorf("source = %q, want btop-lhm after switching back", entry.Source)
	}
}

func TestAlterShim_Refusals(t *testing.T) {
	isolateRoot(t)
	shimFor(t, "jq", "jq", "jq.exe")

	if err := AlterShim("jq", "something"); err == nil {
		t.Error("AlterShim accepted a switch on a shim with no alternatives")
	}
	if err := AlterShim("nosuchshim", "jq"); err == nil {
		t.Error("AlterShim accepted a shim that does not exist")
	}

	shimFor(t, "jaq", "jq", "jq.exe")
	if err := AlterShim("jq", "nothere"); err == nil {
		t.Error("AlterShim accepted an app that is not among the alternatives")
	}
	// Switching to the app that already provides it has to say so.
	//
	// The refusal is not what needs proving here -- the alternatives
	// never contain the live owner, so the lookup below would fail on
	// its own. A mutation removing this guard still errored, which is
	// exactly why the message is what the test asserts: without it the
	// answer is "jq has no alternative from \"jaq\"; it has jq", about
	// the app that is already providing jq.
	err := AlterShim("jq", "jaq")
	if err == nil {
		t.Error("AlterShim accepted a switch to the app that already provides it")
	} else if !strings.Contains(err.Error(), "already comes from") {
		t.Errorf("error = %q, want it to say the app already provides it", err)
	}
	// None of the refusals may have moved anything.
	if entry, err := ShimInfo("jq"); err != nil || entry.Source != "jaq" {
		t.Errorf("a refused switch changed the live shim: %+v (err %v)", entry, err)
	}
}

func TestListShims_IgnoresAlternatives(t *testing.T) {
	isolateRoot(t)
	shimFor(t, "btop", "btop", "btop.exe")
	shimFor(t, "btop-lhm", "btop", "btop.exe")
	shimFor(t, "jq", "jq", "jq.exe")

	entries, err := ListShims()
	if err != nil {
		t.Fatalf("ListShims: %v", err)
	}
	if len(entries) != 2 {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name)
		}
		t.Fatalf("ListShims returned %d entries (%v), want 2: an alternative is not a shim of its own", len(entries), names)
	}
	if entries[0].Name != "btop" || entries[1].Name != "jq" {
		t.Errorf("entries = %q, %q; want btop, jq in name order", entries[0].Name, entries[1].Name)
	}
}

// TestWriteShim_ScoopDialect pins the sidecar spelling.
//
// goop used to write the path through %q, which escaped every
// separator, and read it back without undoing that. Windows collapses
// repeated separators so the shims worked, and `goop which` printed
// C:\\Users\\... A shims directory can be shared with Scoop, which
// writes the path verbatim, so there is one correct spelling.
func TestWriteShim_ScoopDialect(t *testing.T) {
	isolateRoot(t)
	target := fakeApp(t, "jq", "jq.exe")
	if err := writeShim("jq", target, "", "jq"); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(sidecarFor("jq"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), `\\`) {
		t.Errorf("sidecar escapes separators:\n%s", body)
	}
	if want := "path = \"" + target + "\"\n"; string(body) != want {
		t.Errorf("sidecar =\n%q\nwant\n%q", body, want)
	}
	entry, err := ShimInfo("jq")
	if err != nil {
		t.Fatal(err)
	}
	if entry.Target != target {
		t.Errorf("target read back as %q, want %q", entry.Target, target)
	}
}
