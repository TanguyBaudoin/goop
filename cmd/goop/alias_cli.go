package main

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/TanguyBaudoin/goop/internal/paths"
	"github.com/TanguyBaudoin/goop/internal/ui"
)

const aliasUsage = "usage: goop alias <add|rm|list> ..."

// An alias is a goop subcommand of your own, stored in goop's config:
//
//	goop alias add up update
//	goop alias add rm uninstall
//	goop up          ->  goop update
//	goop rm jq       ->  goop uninstall jq
//
// It expands to goop's own arguments, with whatever the caller typed
// appended. Scoop instead writes a PowerShell script per alias and runs
// it, which turns a config file into an arbitrary-code entry point for
// no gain: every documented Scoop alias is one scoop invocation, and
// appending the caller's arguments covers the `$args[0]` case those
// examples use.
//
// The cost of the difference is honest: an alias cannot pipe, chain, or
// call something other than goop. Anyone who wants that already has a
// shell function, which is the right place for it.

func cmdAlias(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, aliasUsage)
		return 2
	}
	switch args[0] {
	case "add", "set":
		return cmdAliasAdd(args[1:])
	case "rm", "remove":
		return cmdAliasRemove(args[1:])
	case "list", "ls":
		return cmdAliasList(args[1:])
	default:
		ui.Fail("alias: unknown subcommand %q", args[0])
		fmt.Fprintf(os.Stderr, "  %s\n", ui.Dim(aliasUsage))
		return 2
	}
}

func cmdAliasAdd(args []string) int {
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: goop alias add <name> <goop-args>...")
		fmt.Fprintf(os.Stderr, "  %s\n", ui.Dim("e.g. goop alias add up update"))
		return 2
	}
	name := args[0]

	// A real command must win over an alias, always. Allowing `goop
	// alias add install ...` would let one line of config quietly
	// redefine what installing means, and the person who hits it later
	// has no reason to suspect an alias.
	if isTopLevelCommand(name) {
		ui.Fail("alias add: %s is a goop command already", name)
		return 1
	}
	if strings.HasPrefix(name, "-") {
		ui.Fail("alias add: %q starts with a dash, which would read as a flag", name)
		return 1
	}

	expansion := args[1:]
	// The first word has to resolve to something eventually. An alias to
	// an alias is fine (resolveAlias follows the chain), but an alias to
	// nothing is a typo worth catching now rather than at use time.
	if !isTopLevelCommand(expansion[0]) {
		if _, ok := paths.Aliases()[expansion[0]]; !ok {
			ui.Fail("alias add: %q is neither a goop command nor an existing alias", expansion[0])
			return 1
		}
	}

	if err := paths.SetAlias(name, expansion); err != nil {
		ui.Fail("alias add: %v", err)
		return 1
	}
	ui.Ok("goop %s  ->  goop %s", name, strings.Join(expansion, " "))
	return 0
}

func cmdAliasRemove(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: goop alias rm <name>...")
		return 2
	}
	failed := 0
	for _, name := range args {
		existed, err := paths.UnsetAlias(name)
		if err != nil {
			ui.Fail("alias rm: %v", err)
			failed++
			continue
		}
		if !existed {
			ui.Fail("alias rm: no alias named %q", name)
			failed++
			continue
		}
		ui.Ok("removed alias %s", name)
	}
	if failed > 0 {
		return 1
	}
	return 0
}

func cmdAliasList(args []string) int {
	if len(args) != 0 {
		fmt.Fprintln(os.Stderr, "usage: goop alias list")
		return 2
	}
	aliases := paths.Aliases()
	if len(aliases) == 0 {
		fmt.Println(ui.Dim("no aliases (add one with `goop alias add <name> <goop-args>...`)"))
		return 0
	}
	names := make([]string, 0, len(aliases))
	for n := range aliases {
		names = append(names, n)
	}
	sort.Strings(names)

	rows := make([][]string, len(names))
	for i, n := range names {
		rows[i] = []string{n, "goop " + strings.Join(aliases[n], " ")}
	}
	fmt.Print(ui.Table([]string{"ALIAS", "EXPANDS TO"}, rows))
	return 0
}

// resolveAlias expands args[0] if it is an alias, following a chain of
// aliases and appending the caller's own arguments at each step.
//
// Bounded and cycle-checked. `goop alias add a b` then `goop alias add
// b a` is two valid-looking commands that between them describe an
// infinite loop, and the loop would be entered by typing `goop a` --
// long after whoever wrote them has forgotten.
func resolveAlias(args []string) ([]string, error) {
	aliases := paths.Aliases()
	if len(aliases) == 0 || len(args) == 0 {
		return args, nil
	}
	seen := map[string]bool{}
	for range len(aliases) + 1 {
		expansion, ok := aliases[args[0]]
		if !ok {
			return args, nil
		}
		if seen[args[0]] {
			return nil, fmt.Errorf("alias %q expands in a circle -- inspect them with `goop alias list`", args[0])
		}
		seen[args[0]] = true
		args = append(append([]string(nil), expansion...), args[1:]...)
	}
	return args, nil
}

func isTopLevelCommand(name string) bool {
	for _, c := range topLevelCommands {
		if c == name {
			return true
		}
	}
	// Not in the completion list but still real: the flag forms of
	// version and help, and the moved bare verbs that report where they
	// went. An alias shadowing any of those would be just as confusing.
	switch name {
	case "--version", "-h", "--help", "export", "import", "audit", "check", "sync":
		return true
	}
	return false
}
