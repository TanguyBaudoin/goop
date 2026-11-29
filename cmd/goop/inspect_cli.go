package main

import (
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/TanguyBaudoin/goop/internal/bucket"
	"github.com/TanguyBaudoin/goop/internal/installer"
	"github.com/TanguyBaudoin/goop/internal/manifest"
	"github.com/TanguyBaudoin/goop/internal/paths"
	"github.com/TanguyBaudoin/goop/internal/ui"
)

// The four read-only commands Scoop has and goop did not: cat, which,
// prefix and home. Each one answers a question people ask daily and had
// no answer for -- what does this manifest say, what does this command
// actually run, where is this installed, where is this project.
//
// None of them changes anything, and none of them needs the package
// installed except `prefix`, which is about the install by definition.

// cmdCat prints a package's manifest as the bucket ships it.
func cmdCat(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: goop cat [<bucket>/]<name>")
		return 2
	}
	spec := manifest.ParseSpec(args[0])
	bucketName, path, raw, err := bucket.ManifestFile(spec)
	if err != nil {
		ui.Fail("cat: %v", err)
		return 1
	}
	// Where it came from goes to stderr, so `goop cat jq > jq.json`
	// produces a usable manifest and not one with a comment glued on
	// top -- the whole point of printing the file byte for byte.
	fmt.Fprintf(os.Stderr, "%s\n", ui.Dim(fmt.Sprintf("# %s (bucket %s)", path, bucketName)))
	os.Stdout.Write(raw)
	if len(raw) > 0 && raw[len(raw)-1] != '\n' {
		fmt.Println()
	}
	return 0
}

// cmdWhich reports what a command on PATH actually runs.
//
// A goop shim is reported as its target, because "it runs
// shims\git.exe" is never the answer anyone wants -- that file is the
// same hard-linked stub for every command. Anything else is reported at
// the path the shell would reach, so this also answers the more useful
// question: is this command even coming from goop?
func cmdWhich(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: goop which <command>")
		return 2
	}
	name := strings.TrimSuffix(args[0], ".exe")

	if entry, err := installer.ShimInfo(name); err == nil {
		fmt.Println(entry.Target)
		if entry.Args != "" {
			fmt.Fprintf(os.Stderr, "%s\n", ui.Dim("args: "+entry.Args))
		}
		// A shim that something else on PATH shadows is the failure mode
		// that makes `which` worth having at all: goop says one thing,
		// the shell runs another.
		if shadowedBy := shadowingPath(name); shadowedBy != "" {
			ui.Warn("your shell runs %s instead -- it comes earlier on PATH", shadowedBy)
			return 0
		}
		return 0
	}

	p, err := exec.LookPath(args[0])
	if err != nil {
		ui.Fail("which: %s is not a goop shim, and not on PATH either", args[0])
		return 1
	}
	abs, absErr := filepath.Abs(p)
	if absErr != nil {
		abs = p
	}
	fmt.Println(abs)
	fmt.Fprintf(os.Stderr, "%s\n", ui.Dim("not a goop shim"))
	return 0
}

// shadowingPath returns what the shell would run for name when that is
// something other than goop's own shim, or "" when goop's shim wins.
func shadowingPath(name string) string {
	p, err := exec.LookPath(name)
	if err != nil {
		return ""
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		abs = p
	}
	if strings.EqualFold(filepath.Clean(abs), filepath.Clean(filepath.Join(paths.Shims(), name+".exe"))) {
		return ""
	}
	return abs
}

// cmdPrefix prints where a package is installed.
//
// The `current` junction rather than the version directory it points
// at: that is the path that stays valid across an update, and the one
// worth pasting into a script or a build configuration. `goop use` then
// moves what it resolves to without the script changing.
func cmdPrefix(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: goop prefix <name>")
		return 2
	}
	name := args[0]
	if !installer.IsInstalled(name) {
		ui.Fail("prefix: %s is not installed", name)
		return 1
	}
	fmt.Println(paths.AppCurrent(name))
	return 0
}

// cmdHome opens a package's own website.
//
// Works on a package that is not installed, since "what is this thing"
// is mostly asked before installing it. With --print it only writes the
// URL, for a shell with no browser behind it.
func cmdHome(args []string) int {
	printOnly := false
	var rest []string
	for _, a := range args {
		switch a {
		case "--print", "-p":
			printOnly = true
		default:
			rest = append(rest, a)
		}
	}
	if len(rest) != 1 {
		fmt.Fprintln(os.Stderr, "usage: goop home [<bucket>/]<name> [--print]")
		return 2
	}

	spec := manifest.ParseSpec(rest[0])
	_, m, err := bucket.Resolve(spec)
	if err != nil {
		ui.Fail("home: %v", err)
		return 1
	}
	if m.Homepage == "" {
		ui.Fail("home: %s declares no homepage", spec.Name)
		return 1
	}

	// A manifest is third-party data, and this hands its contents to
	// Windows' protocol handler -- which would just as happily open a
	// file:// path or a registered application scheme. Only the two
	// schemes a homepage can legitimately be get through.
	u, err := url.Parse(m.Homepage)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		ui.Fail("home: %s declares a homepage that is not a web address (%q) -- refusing to open it", spec.Name, m.Homepage)
		return 1
	}

	fmt.Println(m.Homepage)
	if printOnly {
		return 0
	}
	// rundll32 rather than `cmd /c start`: no shell parses the URL on
	// the way, so a query string with an & in it cannot turn into a
	// second command.
	if err := exec.Command("rundll32", "url.dll,FileProtocolHandler", m.Homepage).Start(); err != nil {
		ui.Fail("home: opening a browser failed (%v) -- the address is above", err)
		return 1
	}
	return 0
}
