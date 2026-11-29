package installer

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/TanguyBaudoin/goop/internal/paths"
	"github.com/TanguyBaudoin/goop/internal/shim"
)

// Two packages wanting the same command name is the normal case, not an
// edge case: 415 shim names in the real main+extras corpus are declared
// by two or more manifests (`basename` by five). Until this file existed
// goop handled that by overwriting, silently, and the damage only showed
// up on removal:
//
//	goop install btop       -> shim btop -> apps\btop\current\btop.exe
//	goop install btop-lhm   -> shim btop overwritten, no warning
//	goop uninstall btop-lhm -> the btop shim is deleted
//	goop list               -> btop still installed, command gone
//
// Reproduced with real manifests before this was written.
//
// Scoop's answer is on-disk and goop now uses the same layout, so the
// two agree on a shared shims directory (NR-06): the live sidecar is
// `<name>.shim`, and a displaced one is renamed `<name>.shim.<app>`
// after the app that owned it. Removal promotes the most recently
// written alternative back. `<name>.exe` is the hard-linked shim master
// and is identical whoever owns it, so only sidecars ever move.
//
// filepath.Ext("btop.shim.btop") is ".btop", which is why every existing
// ".shim" scan (doctor, repair, relinkShims) ignores alternatives
// without being told to.

// ShimEntry describes one shim as it sits on disk.
type ShimEntry struct {
	Name   string // the command name, without extension
	Target string // full path to the real executable
	Args   string // default arguments prepended to the caller's own

	// Source is the app that provides this shim, derived from where the
	// target lives, or "" for one added by hand (`goop shim add`).
	// Derived rather than recorded, the way Scoop's get_app_name does
	// it, so a shims directory shared with Scoop reads the same in both.
	Source string

	// Alternatives are the other apps that declared this name and were
	// displaced, most recently written first. Switch with AlterShim.
	Alternatives []string
}

// External is what ShimEntry.Source reads as when a shim points
// somewhere outside the apps tree, so it has no owning package.
const External = "External"

// shimOwner reports which app a shim target belongs to, or "" when the
// target is not inside the apps tree.
//
// Case-insensitive and separator-normalized: a sidecar may have been
// written by Scoop, by an earlier goop, or by a manifest script, and
// those disagree about both.
func shimOwner(targetPath string) string {
	appsRoot := strings.ToLower(filepath.Clean(paths.Apps())) + string(filepath.Separator)
	p := strings.ToLower(filepath.Clean(targetPath))
	if !strings.HasPrefix(p, appsRoot) {
		return ""
	}
	rest := p[len(appsRoot):]
	app, _, _ := strings.Cut(rest, string(filepath.Separator))
	return app
}

func sidecarFor(name string) string { return filepath.Join(paths.Shims(), name+".shim") }
func shimExeFor(name string) string { return filepath.Join(paths.Shims(), name+".exe") }
func altFor(name, app string) string {
	return sidecarFor(name) + "." + strings.ToLower(app)
}

// alternativesOf lists the displaced sidecars for name, most recently
// written first -- which is the order promotion follows, so the app that
// most recently claimed the name is the one that gets it back.
func alternativesOf(name string) []string {
	matches, err := filepath.Glob(sidecarFor(name) + ".*")
	if err != nil || len(matches) == 0 {
		return nil
	}
	type alt struct {
		app  string
		mod  int64
		path string
	}
	var alts []alt
	for _, m := range matches {
		app := strings.TrimPrefix(filepath.Ext(m), ".")
		if app == "" {
			continue
		}
		var mod int64
		if fi, err := os.Stat(m); err == nil {
			mod = fi.ModTime().UnixNano()
		}
		alts = append(alts, alt{app: app, mod: mod, path: m})
	}
	sort.SliceStable(alts, func(i, j int) bool {
		if alts[i].mod != alts[j].mod {
			return alts[i].mod > alts[j].mod
		}
		return alts[i].app < alts[j].app
	})
	out := make([]string, len(alts))
	for i, a := range alts {
		out[i] = a.app
	}
	return out
}

// writeShim creates <name>.exe and <name>.shim, displacing whatever
// other app held the name.
//
// The displacement happens before anything is written, so a failure
// mid-way cannot leave the name with no sidecar at all.
func writeShim(name, targetPath, args, owner string) error {
	if err := ensureShimMaster(); err != nil {
		return err
	}
	if err := displaceShim(name, owner); err != nil {
		return err
	}

	shimExe := shimExeFor(name)
	os.Remove(shimExe) // fine if absent; the reinstall and upgrade case
	if err := os.Link(paths.ShimMaster(), shimExe); err != nil {
		return fmt.Errorf("create shim %s: %w", name, err)
	}

	// Scoop's dialect: the path verbatim between quotes, not %q.
	//
	// %q escaped every separator, and nothing undid it on the way back
	// out -- Windows collapses repeated separators, so the shims worked
	// and the doubling only surfaced where the path was printed. A
	// shims directory can be shared with Scoop, so there is one correct
	// spelling and this is it. A Windows path cannot contain a quote,
	// which is why writing it verbatim is safe.
	content := fmt.Sprintf("path = %q\n", targetPath)
	if !strings.Contains(targetPath, `"`) {
		content = "path = \"" + targetPath + "\"\n"
	}
	if args != "" {
		content += fmt.Sprintf("args = %q\n", args)
	}
	if err := os.WriteFile(sidecarFor(name), []byte(content), 0o644); err != nil {
		return fmt.Errorf("write sidecar for %s: %w", name, err)
	}
	return nil
}

// displaceShim moves an existing sidecar aside when a different app is
// taking the name, and says so.
//
// Nothing happens when the name is free or already owned by newOwner --
// a reinstall or an upgrade must not accumulate an alternative pointing
// at the app's own older layout.
//
// A shim with no owning app -- one added by hand, or one a nonportable
// package's post_install pointed at C:\Program Files (16 of those on
// the development machine, all VirtualBox) -- is overwritten rather
// than kept. An alternative is only worth keeping if some uninstall
// will promote it back, and nothing ever would: there is no package to
// trigger it. Scoop renames such a shim to "<name>.shim." with an empty
// app name, which nothing can switch back to either. Recreating it is
// `goop shim add`, or `goop reset <app>` when a manifest declared it.
func displaceShim(name, newOwner string) error {
	live := sidecarFor(name)
	sc, err := shim.LoadSidecar(live)
	if err != nil {
		return nil // absent, or unreadable: nothing worth preserving
	}
	previous := shimOwner(sc.Path)
	if previous == "" || strings.EqualFold(previous, newOwner) {
		return nil
	}

	// An app can be displaced twice (A, then B, then C): the older
	// A-alternative is the stale one and goes, matching Scoop's
	// warn_on_overwrite.
	if newOwner != "" {
		os.Remove(altFor(name, newOwner))
	}
	aside := altFor(name, previous)
	if err := os.Rename(live, aside); err != nil {
		return fmt.Errorf("moving the %s shim aside for %s: %w", name, previous, err)
	}
	Logf("%s: shim %s was provided by %s, kept as an alternative (goop shim alter %s)", newOwner, name, previous, name)
	return nil
}

// removeShimFor removes one of appName's shims, promoting an
// alternative if another app still declares the same name.
//
// Mirrors Scoop's rm_shim: if appName only holds an alternative, that
// alternative is all that goes; if it owns the live shim, the most
// recently displaced alternative takes its place, and only when there
// is none is <name>.exe removed too.
func removeShimFor(appName, name string) {
	// A shim added by hand has no owning app, so "External: removing
	// shim x" would name something that is not a package.
	owner := appName + ": "
	if appName == "" || appName == External {
		appName, owner = "", ""
	}

	if alt := altFor(name, appName); appName != "" && fileExists(alt) {
		Logf("%sremoving alternative shim %s", owner, filepath.Base(alt))
		os.Remove(alt)
		return
	}

	Logf("%sremoving shim %s.shim", owner, name)
	os.Remove(sidecarFor(name))

	if alts := alternativesOf(name); len(alts) > 0 {
		winner := alts[0]
		if err := os.Rename(altFor(name, winner), sidecarFor(name)); err == nil {
			Logf("%sshim %s handed back to %s, which also provides it", owner, name, winner)
			return
		}
		// Promotion failed: leaving <name>.exe without a sidecar would
		// make the command fail with a parse error instead of "not
		// found", so fall through and remove it.
	}
	Logf("%sremoving shim %s.exe", owner, name)
	os.Remove(shimExeFor(name))
}

func fileExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir()
}

// ListShims reports every shim in the shims directory.
func ListShims() ([]ShimEntry, error) {
	entries, err := os.ReadDir(paths.Shims())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []ShimEntry
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".shim") {
			continue
		}
		name := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
		entry, err := ShimInfo(name)
		if err != nil {
			continue
		}
		out = append(out, entry)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// ShimInfo describes one shim by name.
func ShimInfo(name string) (ShimEntry, error) {
	sc, err := shim.LoadSidecar(sidecarFor(name))
	if err != nil {
		return ShimEntry{}, fmt.Errorf("no shim named %q (%s does not read as one)", name, filepath.Base(sidecarFor(name)))
	}
	source := shimOwner(sc.Path)
	if source == "" {
		source = External
	}
	return ShimEntry{
		Name:         name,
		Target:       sc.Path,
		Args:         sc.Args,
		Source:       source,
		Alternatives: alternativesOf(name),
	}, nil
}

// AddShim creates a shim for an arbitrary executable, outside any
// package.
//
// The target is checked first: a shim pointing nowhere is worse than no
// shim, because it reports as installed and fails only when run -- the
// same reasoning as createShims.
func AddShim(name, target, args string) error {
	if name == "" {
		return fmt.Errorf("a shim needs a name")
	}
	abs, err := filepath.Abs(target)
	if err != nil {
		return fmt.Errorf("%s: %w", target, err)
	}
	fi, err := os.Stat(abs)
	if err != nil {
		return fmt.Errorf("%s: %w", abs, err)
	}
	if fi.IsDir() {
		return fmt.Errorf("%s is a directory, not a program", abs)
	}
	if err := paths.EnsureLayout(); err != nil {
		return err
	}
	// Owner "" means an external shim never displaces a package's shim
	// into an alternative it could not be given back from, since no
	// uninstall would ever promote it. Refuse the collision instead.
	if existing, err := ShimInfo(name); err == nil && existing.Source != External {
		return fmt.Errorf("%s is already provided by %s -- remove it with `goop uninstall %s` first, or pick another name", name, existing.Source, existing.Source)
	}
	if err := writeShim(name, abs, args, ""); err != nil {
		return err
	}
	Logf("added shim %s -> %s", name, abs)
	return nil
}

// RemoveShim deletes a shim by name, promoting an alternative if a
// package still provides it.
func RemoveShim(name string) error {
	entry, err := ShimInfo(name)
	if err != nil {
		return err
	}
	removeShimFor(entry.Source, name)
	return nil
}

// AlterShim makes app's version of a shim the live one, swapping the
// current owner into the alternative it came from.
//
// This is the only way back once two packages have claimed a name:
// reinstalling the loser would displace the winner rather than settle
// it, and uninstalling the winner would take its own command away.
func AlterShim(name, app string) error {
	entry, err := ShimInfo(name)
	if err != nil {
		return err
	}
	if len(entry.Alternatives) == 0 {
		return fmt.Errorf("%s has no alternatives: only %s provides it", name, entry.Source)
	}
	if strings.EqualFold(app, entry.Source) {
		return fmt.Errorf("%s already comes from %s", name, entry.Source)
	}
	chosen := ""
	for _, a := range entry.Alternatives {
		if strings.EqualFold(a, app) {
			chosen = a
			break
		}
	}
	if chosen == "" {
		return fmt.Errorf("%s has no alternative from %q; it has %s", name, app, strings.Join(entry.Alternatives, ", "))
	}

	// Park the live sidecar under a name nothing scans for before
	// bringing the chosen one in, so an interrupted swap leaves the
	// chosen alternative in place rather than two files claiming to be
	// the same shim.
	outgoing := altFor(name, entry.Source)
	if err := os.Rename(sidecarFor(name), outgoing); err != nil {
		return fmt.Errorf("setting %s aside as %s's alternative: %w", name, entry.Source, err)
	}
	if err := os.Rename(altFor(name, chosen), sidecarFor(name)); err != nil {
		if back := os.Rename(outgoing, sidecarFor(name)); back != nil {
			return fmt.Errorf("promoting %s's %s failed (%w), and putting %s's back also failed (%v) -- the sidecar is at %s",
				chosen, name, err, entry.Source, back, outgoing)
		}
		return fmt.Errorf("promoting %s's %s: %w -- %s still provides it", chosen, name, err, entry.Source)
	}
	Logf("%s now comes from %s (%s kept as an alternative)", name, chosen, entry.Source)
	return nil
}
