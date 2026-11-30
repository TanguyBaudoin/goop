package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/TanguyBaudoin/goop/internal/installer"
	"github.com/TanguyBaudoin/goop/internal/paths"
	"github.com/TanguyBaudoin/goop/internal/ui"
)

// cmdSelfInstall puts the running binary under goop's own management.
//
// This is what install.ps1 calls, and it exists because the layout it
// produces was reachable from exactly one place: `goop self-update`.
// A fresh install therefore landed flat -- goop.exe sitting in a real
// bin directory, with no apps\goop, no receipt, and goop absent from
// its own `list` -- and only converted whenever the user happened to
// update. The installer and the updater disagreed about the shape of an
// installation, which is not a difference anyone should have to know
// about.
//
// Written as a goop command rather than as PowerShell in install.ps1 on
// purpose. The layout is a versioned directory, an install receipt, the
// apps\goop\current junction and the bin junction, with restore-on-
// failure at each step; a second implementation in a shell script would
// be the copy that drifts, and it would drift in the one place where
// being wrong means the shell has no `goop` any more.
//
// Useful on its own to anyone who put goop.exe somewhere by hand: it
// takes that binary and files it where every other package lives.
func cmdSelfInstall(args []string) int {
	stamped := version
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--version":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "usage: goop self-install [--version <x.y.z>]")
				return 2
			}
			stamped = args[i+1]
			i++
		default:
			fmt.Fprintln(os.Stderr, "usage: goop self-install [--version <x.y.z>]")
			return 2
		}
	}
	if stamped == "" || stamped == "dev" {
		ui.Fail("self-install: this binary carries no version stamp, so there is no directory to install it into -- pass --version")
		return 1
	}

	exe, err := os.Executable()
	if err != nil {
		ui.Fail("self-install: %v", err)
		return 1
	}
	// Resolved, because os.Executable can hand back a path through a
	// symlink and the layout is built out of junctions: installing goop
	// from a path that points back into the tree being rebuilt is how a
	// directory ends up its own parent.
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}

	if err := paths.EnsureLayout(); err != nil {
		ui.Fail("self-install: %v", err)
		return 1
	}

	installer.Logf = func(format string, a ...any) {
		fmt.Println(ui.Cyan(ui.Arrow) + " " + fmt.Sprintf(format, a...))
	}

	// Both steps, in this order, the same way self-update does it.
	// Migrate converts a flat bin or creates the layout from nothing and
	// then returns early once bin is a link -- so on an install over an
	// existing managed tree it does nothing, and InstallSelf is what
	// actually puts this version in place and moves the link.
	if _, err := installer.MigrateSelfLayout(exe, stamped); err != nil {
		ui.Fail("self-install: %v", err)
		return 1
	}
	versionDir, err := installer.InstallSelf(exe, stamped)
	if err != nil {
		ui.Fail("self-install: %v", err)
		return 1
	}

	ui.Ok("goop %s installed in %s", stamped, versionDir)
	fmt.Printf("  %s\n", ui.Dim(paths.Bin()+" -> "+versionDir))
	return 0
}
