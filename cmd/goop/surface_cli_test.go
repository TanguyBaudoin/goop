package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TanguyBaudoin/goop/internal/paths"
)

// newSurfaceCommands are the commands Scoop has and goop did not, added
// together because they answer the same kind of question. Each one has
// three places to be wired -- run()'s switch, the reference help, and
// topLevelCommands -- and missing any one of them makes it unreachable
// in a different way. `goop doctor` shipped with the third forgotten,
// which is why this is checked for every command at once rather than
// per command.
var newSurfaceCommands = []string{"cat", "which", "prefix", "home", "shim", "alias"}

func TestSurfaceCommands_AreWiredInAllThreePlaces(t *testing.T) {
	for _, name := range newSurfaceCommands {
		t.Run(name, func(t *testing.T) {
			func() {
				_, output := isolateCLI(t)
				run([]string{name})
				if out := stripANSI(output()); strings.Contains(out, "unknown command") {
					t.Errorf("run() does not handle %q:\n%s", name, out)
				}
			}()

			found := false
			for _, c := range topLevelCommands {
				if c == name {
					found = true
				}
			}
			if !found {
				t.Errorf("%s must be in topLevelCommands, or `goop <tab>` will never offer it", name)
			}

			if !commandExists(buildHelp(), name) {
				t.Errorf("goop %s must appear in the reference help", name)
			}
		})
	}
}

// A command with no arguments must say how to use it, not act on a
// guess. Exit 2 is the usage-error code the rest of the CLI uses.
func TestSurfaceCommands_UsageErrorsExitTwo(t *testing.T) {
	cases := []struct {
		name string
		fn   func([]string) int
	}{
		{"cat", cmdCat},
		{"which", cmdWhich},
		{"prefix", cmdPrefix},
		{"home", cmdHome},
		{"shim", cmdShim},
		{"alias", cmdAlias},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, output := isolateCLI(t)
			if code := c.fn(nil); code != 2 {
				t.Errorf("%s with no arguments exited %d, want 2", c.name, code)
			}
			if out := stripANSI(output()); !strings.Contains(out, "usage") {
				t.Errorf("%s should print usage, got:\n%s", c.name, out)
			}
		})
	}
}

func TestCmdPrefix_NotInstalled(t *testing.T) {
	_, output := isolateCLI(t)
	if code := cmdPrefix([]string{"jq"}); code != 1 {
		t.Errorf("exit code = %d, want 1 for a package that is not installed", code)
	}
	if out := stripANSI(output()); !strings.Contains(out, "not installed") {
		t.Errorf("output should say it is not installed, got:\n%s", out)
	}
}

func TestCmdPrefix_Installed(t *testing.T) {
	root, output := isolateCLI(t)
	if err := os.MkdirAll(filepath.Join(root, "apps", "jq", "current"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "apps", "jq", "current", "goop-install.json"), []byte(`{"name":"jq","version":"1.7.1"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	if code := cmdPrefix([]string{"jq"}); code != 0 {
		t.Errorf("exit code = %d, want 0 for an installed package", code)
	}
	// The `current` path, not the version directory: it is the one that
	// stays valid across an update, which is what makes it worth
	// pasting into a script.
	want := paths.AppCurrent("jq")
	if out := strings.TrimSpace(stripANSI(output())); out != want {
		t.Errorf("prefix printed %q, want %q", out, want)
	}
}

// A shim is the same hard-linked stub under every command name, so
// reporting the shim's own path would answer nothing. `which` has to
// resolve the sidecar.
func TestCmdWhich_ResolvesTheShimTarget(t *testing.T) {
	root, output := isolateCLI(t)

	target := filepath.Join(root, "apps", "jq", "current", "jq.exe")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("MZ"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(paths.Shims(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paths.Shims(), "jq.shim"), []byte("path = \""+target+"\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if code := cmdWhich([]string{"jq"}); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	out := stripANSI(output())
	if !strings.Contains(out, target) {
		t.Errorf("which should print the real target %q, got:\n%s", target, out)
	}
	if strings.Contains(out, "jq.exe\n") && strings.Contains(out, "shims") {
		t.Errorf("which printed the shim's own path instead of its target:\n%s", out)
	}
}

func TestCmdWhich_UnknownCommandFails(t *testing.T) {
	_, output := isolateCLI(t)
	if code := cmdWhich([]string{"nosuchcommandanywhere"}); code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if out := stripANSI(output()); !strings.Contains(out, "not a goop shim") {
		t.Errorf("output should say it is not a goop shim, got:\n%s", out)
	}
}

func TestAlias_AddListRemove(t *testing.T) {
	_, output := isolateCLI(t)

	if code := cmdAlias([]string{"add", "up", "update"}); code != 0 {
		t.Fatalf("alias add exited %d", code)
	}
	if got := paths.Aliases()["up"]; len(got) != 1 || got[0] != "update" {
		t.Fatalf("stored alias = %v, want [update]", got)
	}
	if code := cmdAlias([]string{"list"}); code != 0 {
		t.Errorf("alias list exited %d", code)
	}

	if code := cmdAlias([]string{"rm", "up"}); code != 0 {
		t.Errorf("alias rm exited %d", code)
	}
	if len(paths.Aliases()) != 0 {
		t.Errorf("alias survived removal: %v", paths.Aliases())
	}
	// Removing something that is not there is an error, not a silent
	// success: a typo would otherwise look like it worked.
	if code := cmdAlias([]string{"rm", "up"}); code != 1 {
		t.Errorf("removing an absent alias exited %d, want 1", code)
	}

	out := stripANSI(output())
	if !strings.Contains(out, "up") || !strings.Contains(out, "update") {
		t.Errorf("alias list should show the alias and its expansion, got:\n%s", out)
	}
	if !strings.Contains(out, "no alias named") {
		t.Errorf("removing an absent alias should say so, got:\n%s", out)
	}
}

// A real command must always win. One line of config quietly redefining
// what `goop install` means is not something the person who hits it
// later would ever suspect.
func TestAlias_RefusesToShadowARealCommand(t *testing.T) {
	for _, name := range []string{"install", "uninstall", "help", "--version", "shim"} {
		t.Run(name, func(t *testing.T) {
			_, output := isolateCLI(t)
			if code := cmdAlias([]string{"add", name, "list"}); code == 0 {
				t.Errorf("alias add accepted %q, which is a real command", name)
			}
			if out := stripANSI(output()); !strings.Contains(out, "command already") {
				t.Errorf("the refusal should say why, got:\n%s", out)
			}
			if _, ok := paths.Aliases()[name]; ok {
				t.Errorf("%q was stored anyway", name)
			}
		})
	}
}

func TestAlias_RefusesAnExpansionThatGoesNowhere(t *testing.T) {
	_, output := isolateCLI(t)
	if code := cmdAlias([]string{"add", "zz", "notacommand"}); code == 0 {
		t.Error("alias add accepted an expansion that is neither a command nor an alias")
	}
	if out := stripANSI(output()); !strings.Contains(out, "neither a goop command") {
		t.Errorf("the refusal should say why, got:\n%s", out)
	}
}

func TestResolveAlias(t *testing.T) {
	isolateCLI(t)
	if err := paths.SetAlias("up", []string{"update"}); err != nil {
		t.Fatal(err)
	}
	if err := paths.SetAlias("ua", []string{"up", "--dry-run"}); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		in   []string
		want []string
	}{
		{[]string{"list"}, []string{"list"}},                          // not an alias: untouched
		{[]string{"up"}, []string{"update"}},                          // one hop
		{[]string{"up", "jq"}, []string{"update", "jq"}},              // the caller's arguments are appended
		{[]string{"ua"}, []string{"update", "--dry-run"}},             // a chain resolves
		{[]string{"ua", "jq"}, []string{"update", "--dry-run", "jq"}}, // and keeps the order
	}
	for _, c := range cases {
		got, err := resolveAlias(c.in)
		if err != nil {
			t.Fatalf("resolveAlias(%v): %v", c.in, err)
		}
		if strings.Join(got, " ") != strings.Join(c.want, " ") {
			t.Errorf("resolveAlias(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}

// `goop alias add a b` then `goop alias add b a` is two commands that
// each look fine and between them describe an infinite loop, entered by
// typing `goop a` long after whoever wrote them has forgotten.
func TestResolveAlias_RefusesACircle(t *testing.T) {
	_, output := isolateCLI(t)
	if err := paths.SetAlias("a", []string{"b"}); err != nil {
		t.Fatal(err)
	}
	if err := paths.SetAlias("b", []string{"a"}); err != nil {
		t.Fatal(err)
	}

	if _, err := resolveAlias([]string{"a"}); err == nil {
		t.Fatal("a circular alias resolved instead of being refused")
	} else if !strings.Contains(err.Error(), "circle") {
		t.Errorf("the refusal should name the problem, got: %v", err)
	}

	// And the circle must stop the command rather than reaching a
	// dispatch with whatever half-expansion came out.
	if code := run([]string{"a"}); code != 2 {
		t.Errorf("run() on a circular alias exited %d, want 2", code)
	}
	out := stripANSI(output())
	if !strings.Contains(out, "circle") {
		t.Errorf("run() should report the circle, got:\n%s", out)
	}
	if strings.Contains(out, "unknown command") {
		t.Errorf("a circular alias reached dispatch with a half-expansion:\n%s", out)
	}
}
