package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TanguyBaudoin/goop/internal/installer"
	"github.com/TanguyBaudoin/goop/internal/paths"
)

// self-install exists because the versioned layout was reachable from
// exactly one place -- `goop self-update`. install.ps1 laid goop.exe
// flat in a real bin directory, so a fresh install had no apps\goop, no
// install record, and goop missing from its own `list`, until the user
// happened to update. The installer and the updater disagreed about the
// shape of an installation.
//
// These tests drive the command rather than installer.MigrateSelfLayout
// directly: the mechanism has its own tests in internal/installer, and
// what is unproven here is the command around it -- that it finds the
// running binary, refuses an unstamped build, and reports where things
// landed.

func TestCmdSelfInstall_LaysTheVersionedLayout(t *testing.T) {
	root, output := isolateCLI(t)

	if code := cmdSelfInstall([]string{"--version", "9.9.9"}); code != 0 {
		t.Fatalf("exit code = %d, want 0\n%s", code, stripANSI(output()))
	}

	versionDir := filepath.Join(root, "apps", "goop", "9.9.9")
	if _, err := os.Stat(filepath.Join(versionDir, "goop.exe")); err != nil {
		t.Errorf("no goop.exe in %s: %v", versionDir, err)
	}

	// The install record, without which goop reports itself as broken in
	// its own `list` and `doctor`. A layout with no receipt is worse
	// than a flat one: it looks managed and reads as damaged.
	receipt := filepath.Join(versionDir, "goop-install.json")
	data, err := os.ReadFile(receipt)
	if err != nil {
		t.Fatalf("no install record at %s: %v", receipt, err)
	}
	var rec struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatalf("install record does not decode: %v", err)
	}
	if rec.Name != installer.SelfPackageName || rec.Version != "9.9.9" {
		t.Errorf("install record = %+v, want name %q version 9.9.9", rec, installer.SelfPackageName)
	}

	// bin is a link, not a directory holding a copy. That is the whole
	// point: an update repoints it instead of replacing a running file.
	if target, ok := reparseTarget(t, paths.Bin()); !ok {
		t.Error("bin is not a link, so an update would still have to replace the running binary")
	} else if !strings.EqualFold(filepath.Clean(target), filepath.Clean(versionDir)) {
		t.Errorf("bin -> %s, want %s", target, versionDir)
	}

	// goop has to appear in its own list, or the first thing the new
	// layout does is make the manager look missing.
	if recs, err := installer.List(); err != nil {
		t.Errorf("List: %v", err)
	} else {
		found := false
		for _, r := range recs {
			if r.Name == installer.SelfPackageName {
				found = true
			}
		}
		if !found {
			t.Error("goop does not appear in its own `list` after installing itself")
		}
	}
}

// Running it twice must not produce a second copy or a second version
// directory: install.ps1 can be re-run, and people do.
func TestCmdSelfInstall_Idempotent(t *testing.T) {
	root, output := isolateCLI(t)

	if code := cmdSelfInstall([]string{"--version", "9.9.9"}); code != 0 {
		t.Fatalf("first run exited %d\n%s", code, stripANSI(output()))
	}
	if code := cmdSelfInstall([]string{"--version", "9.9.9"}); code != 0 {
		t.Fatalf("second run exited %d\n%s", code, stripANSI(output()))
	}

	entries, err := os.ReadDir(filepath.Join(root, "apps", "goop"))
	if err != nil {
		t.Fatal(err)
	}
	// The version directory and `current`, nothing else.
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if len(names) != 2 {
		t.Errorf("apps\\goop holds %v, want just the version and current", names)
	}
}

// The case this change exists for: a machine installed before 0.10.0,
// where install.ps1 left goop.exe flat in a real bin directory.
//
// Needed as its own test because MigrateSelfLayout and InstallSelf
// cover for each other on an empty root -- a mutation removing the
// Migrate call failed nothing, since InstallSelf builds the layout from
// nothing by itself. Migrate only earns its place here, where bin is a
// real directory that has to be moved aside first.
func TestCmdSelfInstall_ConvertsAFlatInstall(t *testing.T) {
	root, output := isolateCLI(t)

	// Exactly what the old install.ps1 produced.
	flatBin := filepath.Join(root, "bin")
	if err := os.MkdirAll(flatBin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(flatBin, "goop.exe"), []byte("MZ old"), 0o644); err != nil {
		t.Fatal(err)
	}

	if code := cmdSelfInstall([]string{"--version", "9.9.9"}); code != 0 {
		t.Fatalf("exit code = %d, want 0\n%s", code, stripANSI(output()))
	}

	if _, ok := reparseTarget(t, flatBin); !ok {
		t.Error("bin is still a real directory: a flat install was not converted")
	}
	// The old directory is renamed aside, then removed once nothing is
	// running out of it. Leaving it behind is the 14 MB corpse the
	// versioned layout exists to stop.
	if _, err := os.Stat(flatBin + ".pre-migration"); err == nil {
		t.Error("bin.pre-migration was left behind")
	}
}

// The other half of the same coin: installing a different version over
// a root that is already managed.
//
// Migrate returns early once bin is a link, so InstallSelf is what
// actually puts the new version in place and moves the link. A mutation
// removing InstallSelf failed nothing until this test existed.
func TestCmdSelfInstall_InstallsANewVersionOverAManagedRoot(t *testing.T) {
	root, output := isolateCLI(t)

	if code := cmdSelfInstall([]string{"--version", "9.9.9"}); code != 0 {
		t.Fatalf("first install exited %d\n%s", code, stripANSI(output()))
	}
	if code := cmdSelfInstall([]string{"--version", "9.9.10"}); code != 0 {
		t.Fatalf("second install exited %d\n%s", code, stripANSI(output()))
	}

	newDir := filepath.Join(root, "apps", "goop", "9.9.10")
	if _, err := os.Stat(filepath.Join(newDir, "goop.exe")); err != nil {
		t.Errorf("the new version was not laid down in %s: %v", newDir, err)
	}
	// The previous version stays on disk -- that is what makes a
	// rollback possible at all.
	if _, err := os.Stat(filepath.Join(root, "apps", "goop", "9.9.9", "goop.exe")); err != nil {
		t.Errorf("the previous version was removed: %v", err)
	}
	target, ok := reparseTarget(t, paths.Bin())
	if !ok {
		t.Fatal("bin is not a link")
	}
	if !strings.EqualFold(filepath.Clean(target), filepath.Clean(newDir)) {
		t.Errorf("bin -> %s, want %s: the link was not moved to the new version", target, newDir)
	}
}

// A development binary has no version, and a directory called "dev" or
// "" is not a layout -- it would collide with the next such build and
// make `goop use` meaningless. Better to refuse and say why.
func TestCmdSelfInstall_RefusesAnUnstampedBinary(t *testing.T) {
	_, output := isolateCLI(t)

	saved := version
	version = ""
	t.Cleanup(func() { version = saved })

	if code := cmdSelfInstall(nil); code == 0 {
		t.Error("self-install accepted a binary with no version stamp")
	}
	if out := stripANSI(output()); !strings.Contains(out, "--version") {
		t.Errorf("the refusal should point at --version, got:\n%s", out)
	}
}

func TestCmdSelfInstall_RejectsUnknownArguments(t *testing.T) {
	_, output := isolateCLI(t)
	if code := cmdSelfInstall([]string{"--wat"}); code != 2 {
		t.Errorf("exit code = %d, want 2 for a usage error", code)
	}
	if code := cmdSelfInstall([]string{"--version"}); code != 2 {
		t.Errorf("--version with no value exited %d, want 2", code)
	}
	if out := stripANSI(output()); !strings.Contains(out, "usage") {
		t.Errorf("output should print usage, got:\n%s", out)
	}
}

// The three places a command has to be wired. doctor shipped with the
// third forgotten, which is why this is checked rather than assumed.
func TestSelfInstall_IsWiredAndDocumented(t *testing.T) {
	func() {
		_, output := isolateCLI(t)
		run([]string{"self-install", "--wat"})
		if out := stripANSI(output()); strings.Contains(out, "unknown command") {
			t.Errorf("run() does not handle \"self-install\":\n%s", out)
		}
	}()

	found := false
	for _, c := range topLevelCommands {
		if c == "self-install" {
			found = true
		}
	}
	if !found {
		t.Error("self-install must be in topLevelCommands, or `goop <tab>` will never offer it")
	}
	if !commandExists(buildHelp(), "self-install") {
		t.Error("goop self-install must appear in the reference help")
	}
}

func reparseTarget(t *testing.T, path string) (string, bool) {
	t.Helper()
	fi, err := os.Lstat(path)
	if err != nil {
		return "", false
	}
	if fi.Mode()&os.ModeSymlink == 0 && fi.Mode()&os.ModeIrregular == 0 {
		// A junction surfaces as one of those two depending on the Go
		// version; a plain directory is neither.
		if fi.IsDir() {
			return "", false
		}
	}
	target, err := os.Readlink(path)
	if err != nil {
		return "", false
	}
	return target, true
}
