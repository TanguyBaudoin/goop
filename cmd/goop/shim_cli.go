package main

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/TanguyBaudoin/goop/internal/installer"
	"github.com/TanguyBaudoin/goop/internal/ui"
)

const shimUsage = "usage: goop shim <list|info|add|rm|alter> ..."

// cmdShim manages the shims directory.
//
// `list` and `info` exist because the shims directory is where an
// install becomes a command, and until now nothing could show it. `add`
// and `rm` exist because a shim is useful for a program goop did not
// install. `alter` exists because two packages declaring the same
// command name is routine -- 415 names in the real main+extras corpus
// -- and without it the loser's command is unreachable until the winner
// is uninstalled.
func cmdShim(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, shimUsage)
		return 2
	}
	switch args[0] {
	case "list", "ls":
		return cmdShimList(args[1:])
	case "info", "show":
		return cmdShimInfo(args[1:])
	case "add":
		return cmdShimAdd(args[1:])
	case "rm", "remove":
		return cmdShimRemove(args[1:])
	case "alter":
		return cmdShimAlter(args[1:])
	default:
		ui.Fail("shim: unknown subcommand %q", args[0])
		fmt.Fprintf(os.Stderr, "  %s\n", ui.Dim(shimUsage))
		return 2
	}
}

// cmdShimList prints every shim, optionally filtered by regular
// expression.
//
// Patterns are OR-joined and matched against the name, which is what
// Scoop's `shim list` does. A pattern that will not compile is reported
// rather than silently matching nothing -- a typo in a regex otherwise
// reads as "there are no shims".
func cmdShimList(args []string) int {
	var re *regexp.Regexp
	if len(args) > 0 {
		pattern := strings.Join(args, "|")
		var err error
		re, err = regexp.Compile(pattern)
		if err != nil {
			ui.Fail("shim list: %q is not a valid pattern: %v", pattern, err)
			return 2
		}
	}

	entries, err := installer.ListShims()
	if err != nil {
		ui.Fail("shim list: %v", err)
		return 1
	}

	rows := make([][]string, 0, len(entries))
	for _, e := range entries {
		if re != nil && !re.MatchString(e.Name) {
			continue
		}
		source := e.Source
		if source == installer.External {
			source = ui.Gray(source)
		}
		alts := ""
		if len(e.Alternatives) > 0 {
			alts = strings.Join(e.Alternatives, " ")
		}
		rows = append(rows, []string{e.Name, source, alts, ui.Dim(e.Target)})
	}
	if len(rows) == 0 {
		if re != nil {
			fmt.Println(ui.Dim("no shim matches"))
		} else {
			fmt.Println(ui.Dim("no shims"))
		}
		return 0
	}
	fmt.Print(ui.Table([]string{"NAME", "SOURCE", "ALTERNATIVES", "TARGET"}, rows))
	return 0
}

func cmdShimInfo(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: goop shim info <name>")
		return 2
	}
	entry, err := installer.ShimInfo(strings.TrimSuffix(args[0], ".exe"))
	if err != nil {
		ui.Fail("shim info: %v", err)
		return 1
	}

	field := func(label, value string) {
		fmt.Printf("%s  %s\n", ui.Bold(padLabel(label, 14)), value)
	}
	field("name", entry.Name)
	field("source", entry.Source)
	field("target", entry.Target)
	if entry.Args != "" {
		field("args", entry.Args)
	}
	if len(entry.Alternatives) > 0 {
		field("alternatives", strings.Join(entry.Alternatives, ", "))
		fmt.Println(ui.Dim(fmt.Sprintf("  switch with: goop shim alter %s <app>", entry.Name)))
	}
	if shadowedBy := shadowingPath(entry.Name); shadowedBy != "" {
		fmt.Println()
		ui.Warn("your shell runs %s instead -- it comes earlier on PATH", shadowedBy)
	}
	return 0
}

// cmdShimAdd shims a program goop did not install.
//
// Everything after the target is taken as default arguments, joined as
// written, so `goop shim add ll C:\bin\ls.exe -la` behaves the way the
// shell shows it.
func cmdShimAdd(args []string) int {
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: goop shim add <name> <path-to-exe> [args...]")
		return 2
	}
	name := strings.TrimSuffix(args[0], ".exe")
	if err := installer.AddShim(name, args[1], strings.Join(args[2:], " ")); err != nil {
		ui.Fail("shim add: %v", err)
		return 1
	}
	return 0
}

// cmdShimRemove deletes shims by name.
//
// Every name is attempted even when an earlier one fails, so one typo
// in a list does not silently leave the rest in place; the exit code
// still reports the failure.
func cmdShimRemove(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: goop shim rm <name>...")
		return 2
	}
	failed := 0
	for _, a := range args {
		name := strings.TrimSuffix(a, ".exe")
		if err := installer.RemoveShim(name); err != nil {
			ui.Fail("shim rm: %v", err)
			failed++
			continue
		}
		ui.Ok("removed shim %s", name)
	}
	if failed > 0 {
		return 1
	}
	return 0
}

// cmdShimAlter picks which package provides a contested command name.
//
// Naming the app directly is the documented form, because that is what
// a setup script or a profile bootstrap needs. With no app it lists the
// alternatives and asks, since whoever hits this usually does not know
// yet what the other provider is called.
func cmdShimAlter(args []string) int {
	if len(args) < 1 || len(args) > 2 {
		fmt.Fprintln(os.Stderr, "usage: goop shim alter <name> [<app>]")
		return 2
	}
	name := strings.TrimSuffix(args[0], ".exe")
	entry, err := installer.ShimInfo(name)
	if err != nil {
		ui.Fail("shim alter: %v", err)
		return 1
	}
	if len(entry.Alternatives) == 0 {
		ui.Fail("shim alter: %s has no alternatives -- only %s provides it", name, entry.Source)
		return 1
	}

	app := ""
	if len(args) == 2 {
		app = args[1]
	} else {
		fmt.Printf("%s is provided by %s\n", ui.Bold(name), ui.Bold(entry.Source))
		fmt.Printf("%s %s\n", ui.Dim("also provided by:"), strings.Join(entry.Alternatives, ", "))
		// One alternative is the overwhelmingly common case, so the
		// question has an answer to accept rather than a list to retype.
		if len(entry.Alternatives) == 1 {
			if !confirm(fmt.Sprintf("Use %s from %s instead?", name, entry.Alternatives[0])) {
				return cancelled()
			}
			app = entry.Alternatives[0]
		} else {
			answer, err := ui.Ask(fmt.Sprintf("Which should provide %s?", name))
			if err != nil || strings.TrimSpace(answer) == "" {
				return cancelled()
			}
			app = strings.TrimSpace(answer)
		}
	}

	if err := installer.AlterShim(name, app); err != nil {
		ui.Fail("shim alter: %v", err)
		return 1
	}
	return 0
}
