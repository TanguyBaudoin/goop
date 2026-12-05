# Changelog

All notable changes to goop are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions
follow [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

goop is pre-1.0: the command surface and on-disk formats may still
change between minor versions. Anything that would break an existing
install or pinned file is called out explicitly under **Changed**.

`goop version` reports the running build, including the commit it was
built from — quote it in bug reports.

## [0.11.3] — 2026-12-06

One defect, reported from a real install and far larger than it looked.

### Fixed

- **Extraction merges directories again, instead of silently discarding
  them.** Every extractor flattened its temporary directory into the app
  directory with `Get-ChildItem … | Move-Item -Destination $dest -Force`.
  `Move-Item` cannot merge: handed a directory whose name already exists
  under the destination, it raises a *non-terminating* "Cannot create a
  file when that file already exists", leaves the whole subtree where it
  was, and the cleanup immediately afterwards deleted it. Only the
  entries whose top-level name happened to be new survived, and the
  extractor reported success.

  Scoop does this with `movedir` — `robocopy /e /move`, which merges —
  and goop had a faithful port of `movedir` in its prelude that was
  called from nowhere. The three extractors that flatten
  (`Expand-7zipArchive`, `Expand-MsiArchive`, `Expand-ZipArchive`) now
  use it, as Scoop's do.

  It mattered most where one directory receives more than one archive.
  `python` expands eight MSIs into a single `$dir`, so `lib.msi`'s and
  `tcltk.msi`'s `DLLs\` and `Lib\` arrived under directories `core.msi`
  had already created. The install that reported success was missing
  **2058 of 3853 files** — the whole extension-module set (`_ssl`,
  `_sqlite3`, `_ctypes`, `_bz2`, `_lzma`, `select`, `unicodedata`,
  `_tkinter`) and 2014 files from `Lib`, IDLE, `tkinter` and
  `turtledemo` among them. `import ssl` failed, which also means `pip`
  could not reach PyPI. `tcl\`, the one top-level name that was new,
  came through intact, which is what made it look like a problem with
  one `bin` entry rather than with half the package.

  Reported as a missing shim: `install python: shim idle would point at
  a missing target …\Lib\idlelib\idle.bat`. The shim pre-check was the
  only thing that noticed, and only for the one missing file a manifest
  happened to name.

- **The MSI itself no longer ships inside the package.** An
  administrative install writes a copy of the `.msi` into its target
  directory — that is what makes the result an image — and goop kept it,
  so a python install carried eight stray `.msi` files that Scoop
  deletes. Removed, as Scoop does.

- **A silent extraction is now a loud one.** `Expand-MsiArchive` aborts
  if anything is still under its staging directory after the move,
  naming the first file, rather than deleting it. Run against the real
  python manifest with the old `Move-Item` restored, it stops at
  `lib.msi` with "left 27 file(s) behind … Refusing to discard them" —
  the failure the previous behaviour turned into a quietly incomplete
  install.

### Verified

- The two previously-lost trees come back on a real install into a
  throwaway root, and `import tkinter; Tk()` opens and closes a real Tk
  window on it.
- Merge is pinned by tests driving the real prelude through real
  archives, with a destination that already holds a colliding directory;
  restoring `Move-Item` at either call site fails them.
- `python` joins the real-install harness as its multi-archive shape.

## [0.11.2] — 2026-11-30

Two defects, both found by running the thing rather than by reading the
document that claimed it worked.

### Fixed

- **`install.ps1` lays down the versioned layout, instead of leaving it
  to the first update.** It copied `goop.exe` flat into a real `bin`
  directory, so a fresh install had no `apps\goop`, no install record,
  and goop missing from its own `goop list` — and only converted
  whenever the user happened to run `goop self-update`. The installer
  and the updater disagreed about the shape of an installation, which is
  not a difference anyone should have to know about. Outstanding since
  0.10.0.

  Fixed by giving goop the command it was missing rather than by
  reimplementing the layout in PowerShell: **`goop self-install`** puts
  the running binary under goop's own management. The layout is a
  versioned directory, an install record, the `apps\goop\current`
  junction and the `bin` junction, each with its own restore-on-failure
  — a second copy in a shell script would be the one that drifts, in the
  one place where being wrong leaves the shell with no `goop` at all.

  Running the staged binary is now also a check: it has to start and
  report its own version before it is allowed to replace anything.

  Verified by running the real installer four ways against throwaway
  roots: a fresh install, an install over a pre-0.10.0 flat `bin` (which
  converts, leaving no `bin.pre-migration` behind), the same version
  twice (idempotent), and a different version over a managed root (new
  version directory, `bin` repointed, previous version kept).

- **A version constraint goop does not support said the wrong thing.**
  `goop install jq@~1.7` answered "but bucket main now offers 1.8.2",
  because the parser's fallthrough for a bare version accepted anything
  at all and compared `"~1.7"` as a literal version string. Someone
  arriving from npm or cargo was sent to look for a version problem that
  did not exist.

  Worse, `goop install "jq@>=1.7 <1.9"` matched `>=`, kept `1.7 <1.9` as
  the version, and was satisfied by accident — a compound constraint
  silently meant its first half, so it would have accepted 2.5 too.

  Both are refused now, by rules measured against the real corpus rather
  than assumed: of 5324 manifests a version starts with a digit (5270),
  a letter (53) or a dot (1 — `extras/conemu-color-themes`, at
  `.june.2020.2`), and not one contains whitespace. `>= 1.7` still
  works; the space there is around the operator and was always trimmed.
  The refusal names the operators that do work, which is what someone
  reaching for a tilde actually needs.

### Added

- **`goop self-install [--version <x.y.z>]`** — see above. Also for a
  `goop.exe` you put somewhere by hand: it files that binary where every
  other package lives.

## [0.11.1] — 2026-11-30

Nothing changes about what goop does. The binary now says what it is,
and the project now says how the binary is built — both of which are
prerequisites for signing it, and useful before that.

Numbered as a patch deliberately, although the entries below are
additions: no command, no output and no on-disk format changes, so
nothing anyone has scripted against moves.

### Added

- **`goop.exe` carries a Windows version resource.** A Go binary has
  none unless one is handed to the linker, so until now the file
  reported nothing at all — `ProductName`, `FileVersion`,
  `ProductVersion`, `CompanyName` were all empty, which is what the
  properties dialog showed anyone trying to work out what a stray
  `goop.exe` was.

  Three things wanted it. The properties dialog, where anyone looks
  first. An AppLocker or WDAC publisher rule, which can now name a
  product instead of a hash that changes every release. And any free
  code-signing programme for open source, which requires "artifact
  metadata (product name and version) enforced" before it will sign
  anything.

  Generated at build time by `scripts/build.ps1` from the version being
  built, not committed: a committed `.syso` would be a second place the
  release number lives and the last place anyone would look when it
  went stale — the properties dialog would then confidently report the
  previous release.

  Written in the repository (`internal/winres`) rather than taken from
  a dependency. The format is small and fully specified, the project
  has two dependencies and both are `golang.org/x`, and a build-time
  code generator for a tool whose point is verifiable provenance is the
  thing not to outsource.

  Correctness is not argued from the specification. The test links a
  real executable with the generated object and asks **Windows itself**
  what the resource says, through the same API the properties dialog
  uses. That test is load-bearing: of seven mutations, the three that
  corrupt the COFF relocation or the resource tree are caught by
  nothing else — they produce a directory pointing into unrelated
  memory, which fails as "no version information" rather than as a
  wrong string.

- **A published [code signing policy](CODE_SIGNING.md).** States who can
  release, how a release is built, what you can verify today without a
  signature, and what a signature would and would not attest to —
  including that one maintainer remains the project's largest known
  weakness. Required by the free signing programmes; useful on its own
  for anyone deciding whether to run this.

### Fixed

- `numericVersion` turned `1.2.3.4.5` into `1.2.3.0`. `SplitN` with a
  limit of four left `"4.5"` in the fourth field, where it failed to
  parse and fell to zero. Found by its own test before the code shipped.

## [0.11.0] — 2026-11-30

Closes the command-surface gap against Scoop. Measured rather than
assumed: Scoop's own `libexec\scoop-*.ps1` is 28 commands, six of which
had no goop equivalent, while `info` existed but refused the one
question it is reached for most.

Implementing one of the six — `shim` — turned up a defect that had been
losing commands silently, so this release fixes two bugs it did not set
out to look for.

### Fixed

- **Two packages declaring the same command name no longer costs one of
  them its command.** goop overwrote the shim, silently, and the damage
  showed up on removal. Reproduced against the real buckets before
  anything was written:

  ```
  goop install btop        -> shim btop -> apps\btop\current\btop.exe
  goop install btop-lhm    -> shim btop overwritten, no warning
  goop uninstall btop-lhm  -> the btop shim is deleted
  goop list                -> btop 1.0.5 still installed, command gone
  ```

  Not a corner case. **415 command names in the real `main`+`extras`
  corpus are declared by two or more manifests** — `basename` by five,
  `7z` by 7zip and nanazip, `arch` by three.

  goop now uses Scoop's own on-disk answer, so a shims directory shared
  between the two reads the same in both: the displaced sidecar is kept
  as `<name>.shim.<app>`, the collision is reported rather than silent,
  and removing the winner promotes the most recently displaced
  alternative back instead of deleting the name. `goop shim alter` is
  how a contested name is settled deliberately. (NR-06, which was Met on
  the dispatch and not on the directory.)

  A shim with no owning package — added by hand, or pointed at
  `C:\Program Files` by a nonportable package's `post_install`, 16 of
  those on the development machine — is still overwritten. An
  alternative is only worth keeping if some uninstall would promote it
  back, and for those nothing ever would.

- **Sidecar paths are written in Scoop's dialect.** goop escaped every
  separator (`path = "C:\\Users\\..."`) where Scoop writes the path
  verbatim, and never undid the escaping on read. Windows collapses
  repeated separators, so the shims worked and the doubling surfaced
  only where the path was displayed — which is how `goop which` found
  it on its first run. Both dialects are still read, told apart by the
  fact that a Windows path cannot contain a control character: a
  literal `C:\temp\new` unquotes "successfully" into a tab and a
  newline, which is precisely the signal it was never escaped.

### Added

- **`goop info` works on a package that is not installed.** It refused
  anything without a receipt, which made "what is this, before I install
  it" the one question it could not answer. For a package that is not
  installed the same fields are read from the bucket manifest, resolved
  for this machine's architecture so the URLs and hashes shown are the
  ones that would actually be downloaded, and the output says plainly
  that it is not installed. It also now prints where an installed
  package lives.

- **`goop cat [<bucket>/]<name>`** prints the manifest exactly as the
  bucket ships it, bytes unchanged — formatting, key order, and fields
  goop does not model included, since those are what someone reads a
  manifest to check. The origin goes to stderr so `goop cat jq >
  jq.json` produces a usable file.

- **`goop which <command>`** reports what a command actually runs,
  resolved through the sidecar rather than naming the shim stub, and
  warns when something earlier on PATH shadows goop's shim — the failure
  where goop says one thing and the shell runs another.

- **`goop prefix <name>`** prints a package's install location: the
  `current` path, which stays valid across updates and is therefore the
  one worth pasting into a build configuration.

- **`goop home [<bucket>/]<name>`** opens the project's own website,
  for an installed package or not. A manifest is third-party data, so
  only `http` and `https` are handed to the protocol handler, and the
  URL goes through no shell on the way.

- **`goop shim <list|info|add|rm|alter>`** makes the shims directory
  inspectable and managed. `list` takes OR-joined regex patterns and
  shows each shim's package and real target; `add` shims a program goop
  never installed; `alter` settles a contested name. `add` refuses a
  name a package provides, because an external shim has no uninstall to
  promote the package's sidecar back out of an alternative.

- **`goop alias <add|rm|list>`** gives you goop subcommands of your own:
  `goop alias add up update`, then `goop up`. An alias expands to goop's
  own arguments with the caller's appended, which covers every
  documented Scoop alias (`scoop uninstall $args[0]`, `scoop update *`)
  without storing and executing a PowerShell script — Scoop's approach
  makes every alias in a config file an arbitrary-code entry point. A
  name that is already a command is refused, chains resolve, and a
  circular pair is reported rather than entered. The limit is stated
  rather than hidden: a goop alias cannot pipe, chain, or call anything
  but goop, which is what a shell function is for.

Nothing was needed for three more of Scoop's commands: `checkup` is
`goop doctor`, `status` is `goop update --dry-run`, and
`export`/`import` are `goop machine export`/`restore`. Two stay
deliberately absent: `create` (manifest authoring, a bucket
maintainer's job) and `virustotal` (needs an API key and sends your data
to a third party; goop verifies hashes instead).

### Verified

8/8 on the real-download install harness, which exercises the rewritten
shim creation path against real archives and real hooks; the full suite
green; 14 mutations each caught by the test that should catch it, one of
which was useless first time and exposed a test passing for the wrong
reason.

## [0.10.0] — 2026-11-27

goop's own binary becomes a package, which removes the only part of the
tree that goop did not manage the way it manages everything else — and
that turned out to be the missing half of version switching. The
mechanism that lets an update move a link instead of replacing a file is
the same one that lets you go back to a version the bucket no longer
offers.

### Added

- **`goop use <name> [<version>]` points an app at a version already on
  disk.** Nothing is downloaded, and no manifest is consulted: it moves
  the `current` junction and rebuilds shims, shortcuts, the module link
  and the environment from that version's own receipt. With no version it
  lists what is installed and marks the current one, because whoever
  reaches for this rarely remembers the exact version string.

  NR-03 claimed "multiple versions side by side, version switching" as
  met, and the first half was true — every install keeps its version in
  its own directory with its own receipt. The second half had no command
  behind it: the only way to move `current` was to install the version
  again, which needs a resolvable manifest. **A bucket carries one
  manifest per package, the current one**, so with 1.7.1 and 1.8.2 both
  sitting on disk, going back to 1.7.1 could still fail because upstream
  had moved on. Verified exactly that way: two versions installed, the
  bucket that provided the older one removed, `goop install jq@1.7.1`
  refused — and `goop use jq 1.7.1` switched anyway, offline.

  It reverts the outgoing version's environment before relinking.
  `goop reset` reverts and re-applies whatever `current` points at, so
  relink-then-reset would take back the *incoming* version's entries and
  leave the outgoing version's behind; `env_add_path` records an
  already-expanded versioned path, so that stale entry would sit on PATH
  next to the new one. Switching goop's own version is refused and points
  at `goop self-update`.

### Changed

- **goop's own binary is now a package, and updating it moves a link.**
  It sat flat at `<root>\bin\goop.exe`, and self-update replaced it by
  renaming the running image to `goop.exe.old` and writing the new one in
  its place — what rustup and deno do. Deleting the renamed file fails
  while the process that renamed it is still running from it, so the
  removal is best-effort and the next update is meant to clear it, which
  never happens when the next update arrives through the installer. Found
  on the development machine: a 14 MB `bin\goop.exe.old` dated 81 days
  earlier.

  `bin` is now a junction to `apps\goop\<version>`, the shape Chrome,
  Edge and nvm-windows use. **PATH never changes** and an update only
  repoints the link — nothing is renamed, nothing is deleted, no corpse.
  Which operations Windows allows on a running executable was established
  by experiment: repointing the junction containing it, renaming the
  directory containing it, and renaming the file itself all succeed; only
  deleting it fails.

  Two things follow. The version being replaced stays installed, so it is
  a rollback target — and `goop use` can now reach it. And goop appears in
  `goop list` as a well-formed package, with a receipt and an
  `apps\goop\current` junction, because without those its own `list` and
  `doctor` would have reported the manager as broken.

  `goop uninstall goop` is refused: Windows will not delete a running
  image, so it would fail after the shims and environment entries were
  already gone. `goop cleanup` skips the version `bin` points at.

  Existing installs convert on the first self-update performed by a goop
  that contains this code; the installer still lays down the flat shape.
  The converted-away directory is renamed rather than deleted, because it
  holds the running image, and every later run clears it — attempting
  that only during the migration meant attempting it at the one moment it
  could not work, leaving the same 14 MB corpse under a different name.

## [0.9.1] — 2026-11-21

Two compatibility defects, both found the same way: by reading Scoop's
own source instead of trusting a reading of its behaviour. Each made
goop report an install as successful when the installer had not run, or
had run wrongly.

### Fixed

- **`Invoke-ExternalCommand` ignored `-RunAs`, `-Quiet` and `-LogPath`.**
  goop's compat function declared all three switches and read none of
  them, so a manifest asking for any of them got something else. 47 call
  sites across the buckets are affected. Ported from real Scoop's
  `lib/core.ps1` rather than approximated again:

  - **`-RunAs` (33 scripts)** now elevates, as Scoop does, by switching
    to ShellExecute with the `RunAs` verb. It previously ran the
    installer unelevated and the manifest discarded the result with
    `| Out-Null`, so an installer that could not possibly have worked was
    recorded as a successful install. **Visible change: a UAC prompt now
    appears where goop used to silently skip the elevation.** That is
    what Scoop does, and what the manifest asks for.
  - **`-LogPath` (11 scripts)** writes the child's output to the named
    file instead of the console, with `msiexec` getting `/lwe` rather
    than redirection — Scoop's own special case, since msiexec logs
    itself. The file was simply never created before.
  - **`-Quiet` (3 scripts)** runs with a hidden window.

  Two consequences of matching Scoop are worth knowing. A non-zero exit
  is now reported as `Exit code was N!` instead of being returned as a
  bare `$false` that most manifests discard — a failed installer used to
  say nothing at all. And `-RunAs`/`-Quiet` are mutually exclusive with
  `-LogPath`, as in Scoop, because ShellExecute cannot redirect the
  child's streams; combining them now fails loudly instead of letting one
  switch silently win.

  Argument escaping is deliberately left alone. Scoop's regex-based
  splitting is a separate, riskier change that would touch every call
  site rather than only the elevating ones.

- **A manifest `installer` carrying only `args` was ignored, and the
  package reported as installed.** Scoop runs the installer when either
  `file` or `args` is present, defaulting the filename to the first
  URL's; goop checked `file` alone, so it downloaded, ran nothing, and
  said the install had succeeded. Twenty hooks across `main`, `extras`,
  `versions` and `nonportable` are affected — `vulkan`, `latex` and
  `miktex` among them — counted with goop's own decoder rather than a
  hand scan.

  Two further divergences from Scoop's `Invoke-Installer` came out of
  checking goop against its source line by line:

  - **`$dir`, `$version` and `$global` were not substituted into the
    arguments.** Five manifests were being run with the literal string
    `$dir` as an argument, which is worse than being skipped: the
    installer did run, against a path that does not exist.
  - **A `.ps1` target was spawned as a process** rather than invoked as
    PowerShell, which hands it to whatever is registered for the
    extension. Four manifests need it, including `main`'s `pshazz`.

  Scoop's two safety checks are now kept as well: the resolved target
  must lie inside the app directory — `file` is a relative path, so
  without that check a manifest could name a path climbing out to
  `Windows\System32` and have goop run a real program with the
  manifest's own arguments — and it must exist. Both refuse rather than
  continue.

## [0.9.0] — 2026-11-21

One command that was missing, one question the installer should always
have asked, and the two acceptance criteria that had never been measured
— one of which turned out to be unmeasurable on this machine, and says
so rather than quoting a number it cannot support.

### Added

- **`goop doctor` checks an installation and reports what is wrong.** It
  changes nothing: every finding names the command that fixes it, because
  `doctor` is what you reach for when you do not yet know what is wrong,
  and that is the worst moment to start changing things.

  Findings are split into **problems** (something is already broken) and
  **untidy** (it works, but disk or PATH is carrying things nobody needs),
  because the two call for different reactions. Exit 3 when anything was
  found, matching `goop profile check` and `goop machine audit`, so a
  scheduled run or a CI step can act on it; `-q` gives the verdict without
  the report.

  What it looks for, each because it happened on a real machine and went
  unnoticed until something else failed:

  - an install interrupted before its shims were created -- the files look
    complete and the package has no working commands
  - `current` that is no longer a link, which is how a self-updating app
    (Zen Browser) made itself permanently unupdatable
  - shims pointing at files that are not there, or still into a staging
    directory -- the failure that survives a green build and a clean
    `goop profile check`, and shows up only when someone runs the command
  - the live version having no install record, so goop cannot remove it
    cleanly; old version directories without one are reported separately
    as leftovers, since the record still exists and only moved
  - persisted data for packages no longer installed, with its size -- five
    such directories were sitting on the development machine, the largest
    3.7 GB
  - PATH entries under the goop root left by superseded versions, or
    pointing nowhere at all

  Run against the machine it was written on, it found three real faults
  first time, one of which had not been noticed by hand.

- **Acceptance criterion 3 is now tested rather than assumed.** The
  specification asks that a `sync` on two separate machines yield
  matching trees; that had never been run. A new opt-in test installs
  into one isolated root, exports a profile file from its receipts, syncs
  a second independent root from that file, and compares the two trees
  file by file — 135 files, every reparse point, and every receipt field
  but `installed_at`. Differences are classified rather than merely
  counted: 129 identical, 6 identical once the install path is
  normalised (the shim sidecars and 7zip's `.reg`, which must name an
  absolute path), 0 unexplained. It is what found the ordering bug above.
  REQUIREMENTS §12.1 records what this measures and what it does not —
  it is two roots on one host, so a second Windows build, architecture
  or locale remains untested, and the criterion is marked Partial rather
  than Met.

- **Acceptance criterion 6 is now measured in part.** It asked that a
  full CMake/Ninja build show no duration regression, and had never been
  quantified. `scripts/bench-shim.ps1` builds the same project three
  times, changing only how the compiler is reached: directly, through
  goop's shim, and through Scoop's. The per-invocation cost reproduced
  across four runs — **goop's shim costs ~9.5 ms per invocation against
  Scoop's ~12 ms**, so goop is the cheaper of the two despite a 3 MB Go
  binary against Scoop's 136 KB. The full-build comparison did *not*
  resolve: three runs gave three orderings, one of them impossible, and
  the machine's run-to-run spread reached 4.4 s on a 6 s build. The
  script now detects that itself — it compares its worst intra-arm spread
  against the smallest difference it would claim and exits 2 with
  `INCONCLUSIVE` rather than printing an unsupported percentage. Also
  worth knowing: for a toolchain like gcc, goop puts the versioned `bin`
  directory on PATH via `env_add_path`, so the compiler runs with no shim
  in front of it at all. REQUIREMENTS §12.2 has the detail.

### Changed

- **The installer now asks where goop should live.** It used to pick
  `<home>\goop` silently, which is a reasonable default and a poor way to
  learn that a package manager has chosen your disk for you. An
  interactive run now offers a default and takes Enter as agreement.

  The default is the right one rather than always `<home>\goop`: if an
  install already exists, its root is read from
  `%LOCALAPPDATA%\goop\config.json` and offered instead, so re-running
  the installer cannot orphan the packages you already have.

  Nothing is asked when stdin is not a console, so unattended installs
  are unchanged — and an explicit choice is never second-guessed, whether
  it came from `-GoopDir` or from `GOOP_HOME`. The latter remains the way
  to choose a location through `iex`, where parameters cannot bind:

      $env:GOOP_HOME = 'D:\goop'; irm <url> | iex

  An answer is expanded (`~`, `%VAR%`), made absolute, and stripped of a
  trailing separator — without that last part, `<home>\goop\` compared
  unequal to `<home>\goop` and the installer persisted a `GOOP_HOME` it
  did not need. Pointing it at a directory that already holds unrelated
  files asks for confirmation first, since goop would create `apps\`,
  `bin\`, `shims\`, `buckets\` and `cache\` inside it.

### Fixed

- **Running goop's own install tests no longer pollutes your real PATH.**
  A test could point `GOOP_HOME`, `APPDATA` and `LOCALAPPDATA` at a temp
  directory and still have `env_add_path` write to `HKCU\Environment`,
  because the registry sits under none of them. The install harness
  installs `ack`, which depends on perl, whose manifest uses
  `env_add_path` — so every harness run appended two entries naming a
  temp directory that was deleted moments later, and nothing ever removed
  them. Found while benchmarking: **80 of 98 per-user PATH entries on the
  development machine were dead, about thirty of them from previous
  `TestInstallHarness` runs.** `envvars` now honours
  `GOOP_ENV_REGISTRY_SUBKEY`, which the real-install tests set to a
  scratch subkey they delete afterwards. The override refuses the value
  `Environment`, so it can never be the reason a real install writes to
  the wrong place. This only affects people running goop's test suite;
  installing packages normally was never affected.

- **Two machines built from the same profile file now hold byte-identical
  profile bookkeeping.** `profiles/<name>.json` recorded its members in
  whatever order they happened to arrive: install order on the machine
  where you ran `goop install`, the sync's order on a machine that ran
  `goop profile sync`. The order was never reproducible — a profile file
  stores its packages as a JSON object, which carries no order — and
  nothing in goop ever read the first member as meaning anything, despite
  a comment claiming it was the default of a ranked set. Membership is
  now stored sorted. Visible effect: `goop profile show` lists members in
  the same order everywhere, and an exported file no longer produces
  spurious diffs between two machines.

## [0.8.0] — 2026-11-19

Six changes, every one from a day of real use: two new commands, two
pieces of Scoop compatibility, one data-corruption bug, and an ambiguity
that had been quietly waiting for someone to type the wrong thing.

### Changed

- **`goop help` is one screen instead of four.** It was 137 lines
  covering 65 commands, each with up to four lines of rationale
  underneath. A terminal shows 30 to 50 lines, so opening it scrolled its
  own beginning off the screen and left you reading the middle of a
  reference manual — which is why people said they could not understand
  it.

  Same words, three views:

  | | |
  |---|---|
  | `goop help` | **31 lines**: what to type, grouped, no rationale |
  | `goop help <command>` | that command, with the detail that used to crowd the front page |
  | `goop help all` | the old page, unchanged — it is what people grep |

  The reference page is preserved word for word; verified by diffing its
  output against the previous build, with the only difference being a
  correction noted below. Nothing was rewritten, only rendered three
  ways.

  `goop help <command>` also handles subcommands: `goop help profile`
  lists all nine, `goop help machine` all three. And looking up a name
  that moved points at where it went, which is the common case after the
  0.4.0 renames:

  ```
  ✗ no command "check"
    did you mean:
      goop profile check
  ```

- The exit-code line still named `goop check` and `goop audit`, removed
  in 0.4.0. It says `goop profile check` and `goop machine audit` now.

### Added

- **`goop reinstall <name>...`** lays the installed version down again
  from scratch, files included.

  `goop reset` rebuilds shims, shortcuts and environment entries from the
  record without touching a file, which repairs the wiring and nothing
  else. When the files themselves are the problem — a half-extracted
  archive, something edited by hand, an app that broke its own
  installation — the only route was uninstall then install, and that
  **drops the package out of every profile that named it** and back into
  `default`, turning a committed profile file red.

  What survives, and why it survives rather than being put back: a
  reinstall never uninstalls. The install path does not touch profile
  membership at all (`Install` and `InstallInto` do, and this calls
  neither), so membership and persisted data are preserved by
  construction. The plan says so before asking, since that is the whole
  reason to reach for this command instead of the two-step:

  ```
  1 package(s) to reinstall
  PACKAGE  VERSION  STAYS IN PROFILE  DATA KEPT
  jq       1.8.2    chipA             6B
  ```

  It reinstalls the version you have — this is a repair, not an update,
  and `goop update` is what moves a version. That means the bucket must
  still offer that version, since a bucket carries one manifest per
  package; when it has moved on, the refusal names both versions and
  points at `goop update` rather than quietly installing something else.

  Still atomic: the work happens in a staging directory and commits with
  the same rename as any install, so a failed reinstall leaves the
  current installation exactly where it was.

### Fixed

- **Editing a credential's password in the Windows Credential Manager
  made goop unable to read it.** Two separate faults, both reproduced
  against the real credential store before fixing:

  goop wrote the secret as **UTF-8** and read it back as UTF-8 — self
  consistent, and wrong the moment anything else writes it. The
  Credential Manager UI writes **UTF-16LE**, so after an edit goop read
  every character followed by a NUL:

  ```
  secret = "c\x00h\x00a\x00n\x00g\x00e\x00d\x00-\x00p\x00a\x00s\x00s\x00..."
  ```

  And goop records whether a credential is `bearer` or `basic` in the
  credential's **Comment** field, which the UI neither shows nor carries
  across an edit. So the type came back empty — the "bug on the type".

  Reading now accepts either encoding. The test is "is this already
  valid UTF-8 text", not a guess at who wrote it: a secret goop stored
  passes unchanged, while a UTF-16LE blob fails it either on the
  interleaved NULs or, for a secret made entirely of characters above
  U+00FF, because the byte pairs are not valid UTF-8 — a NUL-only check
  would have missed that second case. And an empty type is inferred from
  the username, which the UI does keep: goop only ever sets one for
  `basic`. `goop auth list` applies the same inference, so an edited
  credential no longer shows a blank type.

### Changed

- **`goop update` now says which "update" it is.** `scoop update` with no
  argument updates *Scoop itself* — `scoop update *` updates the apps —
  so someone arriving from Scoop types `goop update` meaning "update
  goop" and is looking at a plan to move every package on the machine.

  The behaviour is unchanged, because scripts rely on it. The sentence
  that removes the ambiguity now appears at the only moment it matters,
  immediately above the confirmation:

  ```
  41 package(s) to update  —  every installed package
    (goop self-update updates goop itself)
  ```

  Only when no package was named: having named one, you know what you
  asked for.

- **`--no-update` is now `--no-bucket-refresh`.** On `goop update` the
  old name read as "update without updating"; it means "skip refreshing
  the buckets". The old spelling is still accepted, silently, because
  scripts use it.

- Documented that `goop update` knows nothing about profile files. It
  moves packages to whatever the bucket offers, pinned ones included —
  the two planes are separate by design, `goop profile check` catches the
  drift, and `goop hold` is what pins a version on one machine. Stated in
  the README rather than papered over with a warning that would need goop
  to remember which profile files matter.

### Added

- **The Scoop helper names Scoop itself removed now work.** A manifest
  calling `extract_7zip`, `extract_msi` or `unpack_inno` failed on goop —
  and fails on current Scoop too: those were dropped in Scoop #4638 and
  are not defined anywhere in v0.5.3. goop keeps them working anyway,
  because goop consumes buckets it does not control and cannot fix.

  Measured across ScoopMaster's 23,088 manifests: 1,332 call a current
  `Expand-*` helper (all already supported), and 16 still call
  `extract_7zip`. Those 16 install on goop and not on Scoop.

  Signatures are the ones Scoop had at removal — positional
  `$path, $to, $removal`, recovered from its git history rather than
  guessed — so existing call sites work unchanged. `Expand-ZstdArchive`
  is added too: current Scoop still has it, itself deprecated and
  forwarding to `Expand-7zipArchive`, and goop now forwards identically.

  The half that is easy to miss: `implicitHelpers` detects the old names
  as well, so 7zip and innounp are actually installed. Defining an alias
  that then fails for want of the tool it forwards to is worse than not
  defining it. Verified end to end — a manifest calling `extract_7zip`
  pulls in 7zip, extracts, and installs.

- **`goop bucket apps [name]`** lists every package a bucket offers.
  `goop search .` could already approximate it and did it badly: a regex
  across every bucket at once with no way to scope to one, decoding every
  manifest whether or not you wanted versions — 7.4s and 5088 lines when
  the question was "what is in `main`".

  Names only by default, one per line, which is both what pipes into
  `grep` and the only form that stays usable at this size. It reads
  directory entries and nothing else, because a manifest's filename *is*
  the package name: **1642 packages in 0.03s**, and it stays instant
  whatever the bucket's size.

  `--versions` decodes every manifest, concurrently, to add versions and
  the commands each package puts on PATH. A manifest that will not decode
  is reported against its own package rather than failing the listing or
  being passed off as healthy — a package you cannot install is better
  known now than at install time. `--json` for the full data, including
  the complete command list (the table caps it: `unxutils` declares 124
  binaries, 818 characters, which padded that column for all 1642 rows).

  With no name, every configured bucket in priority order — the order
  that decides which one wins a name collision.

## [0.7.0] — 2026-09-01

### Fixed

- **`goop uninstall` told you it was deleting your persisted data. It
  never was.** The confirmation added in 0.6.0 said "data persisted by
  these packages goes with them", and `uninstall --all` had said the same
  since 0.1.0. goop keeps that data — an app's settings survive an
  uninstall, matching Scoop.

  Confirmed on a real machine after removing VLC: `apps/vlc` gone,
  `persist/vlc` still there with 6.9 MB in it, alongside four other
  persist directories for apps uninstalled months earlier.

  A confirmation that misdescribes the consequence is worse than none:
  it makes people cancel removals they wanted, or assume data is gone and
  never look for it. Both messages now say what actually happens, and the
  uninstall prompt names the packages whose data is kept and how much of
  it there is.

- **`goop uninstall --purge`** deletes the persisted data too, for the
  packages being removed — including ones pulled in by the cascade, whose
  data is as persisted as the one you named. It is opt-in because it
  destroys what an uninstall deliberately preserves.

### Changed

- **A batch now fetches in parallel and installs one at a time.** Both
  halves of the concurrency were parallel; only one of them was earning
  anything.

  Measured on six real packages into an empty root: 4.3s fully concurrent
  against 7.3s fully sequential — but with the download cache already
  warm, 0.9s against 1.2s. The whole win is the network. Extraction,
  hooks and shims account for about 0.3s of the three-second gap, and
  that 0.3s was buying two problems.

  **An install hook can call any goop-installed binary** — the shims
  directory is on its PATH. So when one package's `post_install` needs a
  binary another package in the same batch provides, and the manifest
  does not declare it as a dependency (Scoop manifests routinely do not
  declare runtime tools like `bash`), which one won was a race.
  Reproduced against a local bucket: **3 successes out of 6** on the same
  command. It is now decided by the order you list them in — 8/8 one way,
  0/4 the other, and predictable either way.

  **And the output is readable.** Concurrent installs interleaved their
  progress, so a failure in the middle of a batch was buried in traffic
  from three other packages. Each package is now one contiguous block.
  The fetch phase reports itself once (`fetching 4 package(s)`) instead
  of emitting four interleaved URL lines, and an install whose asset is
  already cached says `using cached` rather than announcing a download
  that does not happen — which made every package in a batch look like it
  downloaded twice.

  `goop install`, `goop update` and `goop profile sync` all work this
  way. Measured cost on a four-package batch: 4.0s against 3.9s.

### Fixed

- **An update added a PATH entry and never removed the one it replaced.**
  `env_add_path` names a *versioned* directory, so each update's entry is
  a different string from the last. Uninstall reverses environment
  entries; an update supersedes a version rather than uninstalling it, so
  nothing ever did.

  Found on a real machine after a few months: **17 goop entries under
  `apps/`, 8 pointing at versions no longer current and 5 at directories
  that no longer exist.** Nothing had broken, because goop prepends and
  the newest entry happened to win — but that is luck, not design, and
  PATH does not grow forever for free.

  An install now takes back the entries of the version it replaces,
  keeping any the new version also wants: a manifest whose
  `env_add_path` carries no version produces the same string on both
  sides, and removing it would undo the install's own work.

  **This does not clean up what earlier versions already left.** Those
  entries have no receipt behind them any more, so goop cannot tell them
  from something you added yourself. `goop reset <name>` rebuilds an
  app's entries from its record; the rest is a manual edit for now.

### Changed (continued)

- **`goop uninstall` names the profiles that lose a member.** goop cannot
  know that a tool shells out to `bash` — manifests declare install-time
  dependencies, not runtime ones — but it does know which groupings
  claimed a package, and saying nothing was withholding the one hint it
  has.

### Added

- **Tests for `internal/bucket` and `cmd/goop`**, the two largest
  untested areas left after 0.6.0.

  `internal/bucket` (8% → 42%) now covers what the config actually
  decides: priority order and which bucket wins a name collision, that a
  bucket-qualified spec consults only that bucket, that an out-of-range
  priority clamps instead of dropping an entry, that removing one bucket
  leaves the others alone, and that a manifest which exists but will not
  decode is not reported as missing — an error that sends you looking in
  entirely the wrong place.

  `cmd/goop` (0% → 59%) covers the contract CI depends on: exit codes
  (2 for usage, 1 for a missing file, 0 for a clean dry run), that every
  removed 0.3.x name says where it went, that `-y` is accepted by all six
  commands that change the machine, and that `--dry-run` installs
  nothing. One test walks the completion list and asserts `run()` handles
  every name in it — a name offered by `goop <tab>` that dispatches to
  "unknown command" is a broken promise, and it fails as intended when a
  case is removed from the switch.

## [0.6.0] — 2026-08-31

Every command that changes the machine now shows what it will do and
asks. Plus a checkup that found three things nothing was watching.

### Added

- **`goop machine export` captures how packages were grouped**, and
  `goop machine restore` puts them back. Without it a restored machine
  had everything in `default` and the organisation to rebuild by hand —
  which defeats the point of capturing a machine. `goop machine audit`
  compares the grouping too: a machine that files packages differently is
  not the machine that was captured.

- **`internal/paths` has tests** — 0% to 73%. It decides where every file
  goop writes ends up, resolves `GOOP_HOME` against the persisted root,
  and matches hosts against `NO_PROXY`, and nothing was watching any of
  it.

### Fixed

- **`goop config set-bucket-ttl 500ms` silently meant "never refresh".**
  The TTL is stored in whole seconds, so anything under one second
  truncated to `0` — which is the documented value for disabling the
  automatic refresh. Asking for the shortest possible window got the
  opposite, with no indication. Refused now, saying why. Found by the
  first test ever written for that package.

- `goop machine restore` rejected `-y`, so the flag every other command
  had did not work on the one that installs an entire machine.

### Changed

- **Commands that change the machine show what they will do and ask.**
  Same shape everywhere: a table of what is about to happen, then a
  question.

  | | asks when |
  |---|---|
  | `goop install` | dependencies or extraction helpers bring in something you did not name |
  | `goop uninstall` | always — with the cascade included |
  | `goop update` | there is something to update |
  | `goop self-update` | a different build is available |
  | `goop profile sync` | there are deviations to fix |
  | `goop profile reset` | there are named profiles to delete |
  | `goop machine restore` | always |

  Two rules behind that. **A prompt only appears where someone can
  answer it** — a pipe, CI or a scheduled task proceeds, because these
  are commands someone ran on purpose and refusing would make them
  unusable unattended. `goop uninstall --all` keeps its stricter rule: it
  refuses outright without a terminal, because "remove everything" by
  accident has no undo. **`-y` skips the question**, and `--dry-run`
  stops after the plan on `update` and `self-update`.

  `goop install jq` still just installs jq. Prompting when nothing
  unexpected happens is friction, so the question appears only when one
  name turns into four — which is what apt does, for the same reason.

- **`goop profile sync` runs its installs concurrently.** `install` and
  `update` always did; sync was a plain sequential loop, and there was no
  reason for it -- installSpec is already safe to run in parallel, a
  per-app lock serializes two profiles wanting the same package, and
  `profile.Add` takes a mutex. A first sync on a fresh machine is a batch
  of downloads, which is precisely the case bounded concurrency exists
  for.

  One package failing still does not stop the others: a dead download URL
  in a twenty-package profile leaves nineteen installed and one reported,
  not nineteen unattempted. Verified against a manifest with a 404 URL --
  the other packages install, the failure is reported, `sync` exits 1, a
  following `check` exits 3, and nothing is left behind: no partial app
  directory and no partial file in the cache.

  The report is sorted, since concurrency decides what finishes first and
  a summary that shuffles between runs cannot be diffed.

- **`goop uninstall` shows the cascade before removing anything.**
  Uninstall follows the packages that declare the target as a dependency,
  so asking to remove one can remove three. That was invisible until it
  had happened. Extraction helpers are still excluded: removing 7zip does
  not offer to remove everything ever unpacked with it.

- **`goop self-update` shows the versions before downloading.** It reads
  the version from the release redirect — a request with no body, and
  unlike the releases API not rate limited — so 14 MB is only spent after
  the answer, not before the question.

## [0.5.0] — 2026-08-31

Two gaps in the profile commands, both reported from use: there was no
way to delete a profile, and the "active profile" was a hidden mode that
decided where installs landed.

### Added

- `goop profile delete <name>` — there was no way to remove a profile.
  `profile remove` takes apps out of one, `profile reset` destroys every
  named profile at once, and nothing sat between them.

  Nothing is uninstalled: a profile is a grouping, not an installation.
  A member left in no profile at all falls back to `default` — that is
  what `default` is for, and an orphan would otherwise be invisible to
  the uninstall safety net. A member another profile still claims stays
  there. `default` itself cannot be deleted.

- `goop install --profile <name>` files packages under a named profile.

### Changed

- **Breaking: removed `goop profile use` and the active profile.** It
  was a hidden mode that decided where an install landed, from a setting
  possibly made days earlier, and it borrowed the `conda activate` model
  for something that is not an isolated environment. Which profile a
  package joins is now said on the command that installs it.

  Packages land in `default` unless `--profile` says otherwise, and
  filing one under a named profile takes it out of `default`.

- The uninstall safety net now stops when a package belongs to **more
  than one** profile. It used to mean "any profile other than the active
  one", which made the warning depend on that hidden setting — and warned
  about a package with a single owner whenever you happened to be
  somewhere else. The new rule is the one the README always described:
  *"if cmake belongs to another profile too"*.

## [0.4.0] — 2026-08-31

Four changes, all from a day of real use. The command surface says which
subject it acts on, `goop update` shows its plan before running it, and
profile membership is part of conformance rather than something a sync
silently left wrong.

### Changed

- **Breaking: the two planes now say which subject they act on.** Five
  bare top-level verbs — `export`, `import`, `audit`, `check`, `sync` —
  read as unrelated commands whose subject you had to remember. They were
  never unrelated: the same three verbs applied to two subjects that have
  nothing to do with each other.

  | | writes a file | reads and installs | reads and compares |
  |---|---|---|---|
  | this machine | `goop machine export` | `goop machine restore` | `goop machine audit` |
  | a repository | `goop profile export` | `goop profile sync` | `goop profile check` |

  The old names are not kept as aliases — aliases are the clutter this
  removes — but typing one tells you where it went rather than
  "unknown command".

  `goop adopt` (take over a real Scoop install) and `goop digest` are
  unchanged and stay top-level: neither belongs to a plane.

- **`goop update` shows what it would do, and asks.** It used to run
  every install first and report afterwards. On a maintained machine the
  answer is "nothing" — reported from a real one: 41 packages, none with
  a newer version — and finding that out cost a full pass plus 41 lines
  of roll-call.

  It resolves first now (a bucket manifest read per app, no downloads;
  well under a second for those 41), prints a table of what would change,
  and asks. The prompt appears only where there is someone to answer it:
  a pipe, CI or a scheduled task proceeds, because update is routine
  rather than destructive. `-y` skips it, `--dry-run` stops after the
  plan, `-v` lists the packages already current — which are otherwise a
  single count, since that list was the noise.

  Held packages and ones goop could not resolve are always named. A held
  app that quietly did not update looks exactly like one with nothing to
  update, and an unresolvable one looks healthy; the latter now sets the
  exit code whether or not anything else changed.

  Refreshing buckets names each one and how long it took, instead of a
  single line followed by a silent multi-second pause — indistinguishable
  from a hang on a slow link.

- **Profile membership is part of conformance.** Install a package by
  hand and it lands in `default`. Sync a file whose `ide` profile
  declares it, and goop printed "nothing to do" — the version was right,
  so there was no deviation — and left it under `default`. The machine
  did not match the file and goop said it did.

  Being filed somewhere else is now a deviation naming where the package
  actually is, and `goop profile sync` fixes it **by filing it, not by
  reinstalling**: the package is already there at the right version, and
  only a line in a text file is wrong. Correcting bookkeeping must not
  re-download a 4 GB IDE.

  Only *absence* from the declared profile counts. Extra local
  memberships are the machine's own business, the same way a package
  outside every profile is never a deviation.

- **`default` is a fallback and behaves like one.** Adding a package to a
  named profile drops it from `default`. Before this, `goop why` reported
  two owners for a package with one, and a package stayed in `default`
  after being deliberately filed elsewhere. Two *named* profiles sharing
  a package still both list it.

- **"nothing to do" is gone.** An empty file and a fully conformant
  machine printed the same line, and neither said whether anything had
  been checked. `goop profile sync` now reports what it verified.

- **Removed `goop profile clone`.** It created a local profile from a
  file without installing anything, and since profile membership became
  part of conformance, `goop profile sync` does exactly that *and* the
  installs. Its own workflow never worked either: clone, edit,
  re-export — but `profile export` refuses a member that is not
  installed, so a sync was required anyway.

### Added

- `goop digest <name>... | --all [--recheck]` records a manifest digest
  for installs that have none — installed by a goop older than 0.3.0, or
  adopted from a real Scoop, which never had them. Without one,
  `goop profile export` can only write a version-only pin.

  It does **not** recompute the digest, because that is not possible. The
  digest fingerprints the manifest a package was *installed from*, and
  the only manifest available now is whatever the bucket offers today.
  Stamping that onto an old install would assert something nobody
  checked, and `goop check` would then be green about it — the confident
  wrong answer the digest exists to prevent.

  So it is recorded only when it can be corroborated: the bucket must
  still offer that exact version (goop cannot fetch a historical
  manifest), and every field the receipt captured at install time — urls,
  hashes, bin, extract dirs, shortcuts, uninstaller, uninstall scripts,
  psmodule, depends — must match it. Otherwise the package is reported
  with the field that differs, or with the version the bucket has moved
  on to, and nothing is written.

  **What it cannot corroborate**, stated in the command's own output
  rather than buried here: `pre_install`, `post_install` and
  `installer.script`. The receipt never recorded them, so a manifest
  republished with an edited install script and everything else unchanged
  would pass. A digest recorded this way is an adoption of the current
  manifest, corroborated by everything the receipt remembers — not a
  recovery of what actually ran. Reinstalling is still the only way to
  get a digest of the real thing.

  `--recheck` also examines packages that already have a digest, and
  reports where a bucket has republished a version you have installed.
  Nothing is rewritten in that case: the recorded digest is the evidence.

  Verified against real installs: the digest written by a backfill is
  byte-identical to the one a fresh install of the same package records.

## [0.3.1] — 2026-08-30

Four defects, all reported from real use within hours of 0.3.0. One of
them left `goop update` permanently stuck.

### Fixed

- **`goop update` could get permanently stuck on a self-updating app.**
  Reported from a real machine, on Zen Browser:

      zen-browser 1.21.16b: previous install did not finish, redoing it
      ✗ zen-browser: remove existing junction ...\current: exit status 145
        The directory is not empty.

  goop keeps `<app>\current` as a junction to a versioned directory, and
  `relinkCurrent` removed it with `rmdir` — which on a junction drops the
  link and leaves the target alone. Zen Browser's own updater replaces
  that junction with a **real directory** and moves itself into it, and
  `rmdir` refuses a real directory that is not empty. The install had
  already committed its receipt by then, so it stayed `pending`, and
  every later `goop update` redid the same work and hit the same wall.

  `current` is now detached rather than deleted: it holds a real
  installation, possibly with user data, and goop did not put it there.
  It goes back to the version directory its own receipt names when that
  is free — restoring the layout and losing nothing — and to a numbered
  `current.detached-N` otherwise. Both paths say where it went.

  Verified by reproducing the exact failure against the published 0.3.0
  binary, then the repair: update succeeds, `current` is a reparse point
  again, the command runs, and the old payload is still there.

- **`goop sync <file> <profile>` registered packages into the active
  profile instead of the one it was repairing.** On a new machine the
  active profile is `default`, so syncing `chipA` filed chipA's packages
  under `default` — emptying the very profile the sync was fixing.
  `SyncProfiles` knows which profile each deviation belongs to and now
  says so.

- **`goop profile export` silently dropped the manifest digest** for any
  package installed before goop recorded them, or adopted from Scoop. It
  reported `✓ exported` and "should be green here" over a file that had
  lost its only defence against a manifest republished under an unchanged
  version number, and nothing said so. Version-only pins are still
  written — weaker is not useless — but they are now counted and named,
  with what to do about them.

- `goop audit` and `goop import` no longer accept a profile file. One is
  valid JSON with no `apps`, so it decoded into an empty capture and
  `audit` reported every installed package as "not in the capture" —
  a confident, wrong answer to a question nobody asked. `check` and
  `sync` already refused a capture for the mirror reason; this is the
  other half of that guard, and it names which file you handed over.

  Found by exercising the published 0.3.0 binary rather than the local
  build, which is the only reason it was found at all.

### Changed

- **`default` is a fallback and now behaves like one.** Adding a package
  to a named profile drops it from `default`: `default` is where things
  land when nobody has said otherwise, so once someone does say
  otherwise it has no claim left. Before this, `goop why` reported two
  owners for a package with one, and a package stayed in `default` after
  being deliberately filed elsewhere.

  Two *named* profiles sharing a package still both list it — that is
  what makes the uninstall safety net mean anything.

## [0.3.0] — 2026-08-30

The release that separates what a *project* needs from what is on a
*machine*. If you use `goop lock`, `goop status` or `goop sync --file`,
read the Changed section before upgrading — all three are gone.

### Changed

- **Breaking: `lock`, `status` and the lockfile are gone**, replaced by
  two planes that never touch. They had been one thing pretending to be
  two: the `default` profile literally *was* `goop.lock.json`, so a soft
  grouping of names was stored as, and indistinguishable from, a pinned
  auditable artifact.

  **What a project needs.** One JSON file, committed with the code,
  holding any number of profiles:

  ```json
  {"profiles": {"chipA": {"packages": {
    "cmake": {"version": "3.31.2", "hash": "sha256:9f2a…"}
  }}}}
  ```

  - `goop check <file> [profile...]` — exit **3** on deviation. Reads
    install receipts and nothing else: no bucket, no network, same answer
    offline.
  - `goop sync <file> [profile...]` — install what is missing or wrong.
    Idempotent and needs no prior state; an empty machine and a drifted
    one take the same path.
  - `goop profile export --out <file> --profile <name>...` — the
    maintainer's side, pinning from receipts rather than from the bucket:
    the file describes what someone actually ran.
  - `goop profile clone <file> <name>` — take a published profile as a
    local, editable one.

  Three rules decide the semantics. A package outside the named profiles
  is **never** a deviation — the question is "does this machine have what
  the project needs", not "is this machine clean". Naming a profile the
  file does not declare is an **error**, because silence would read as
  conformance. And syncing one profile never touches another.

  A pin may also be a bare version string when the digest is not wanted.

  **What is on this machine.** Nothing to do with any repository:

  - `goop export [--out <file>]` — buckets *and* every installed package.
  - `goop import <file>` — buckets first, then the packages; a list with
    no catalogue to resolve it against is not a setup.
  - `goop audit <file>` — exit **3** on any difference, reported in
    **both** directions: what the capture has and this machine doesn't,
    and what this machine has that the capture never mentioned.

  Shaped after `scoop export`/`scoop import`, deliberately.

- **Breaking: `goop import` changed meaning.** It replays a machine
  capture. Adopting the packages of an existing Scoop install — what
  `import` used to do — is now **`goop adopt`**.

- **Breaking: `goop sync` changed meaning.** It takes a profile file and
  makes this machine satisfy it. There is no `--file` flag any more: the
  file is the argument.

- Replaying a pin now resolves the manifest through the bucket instead of
  installing from a frozen URL and hash. Stated plainly because it is a
  real reduction: a version withdrawn from every bucket can no longer be
  reinstalled from the file alone, and offline replay needs the bucket
  directory present where before it did not. In exchange there is no
  fourth field to keep true, and a manifest that changed under an
  unchanged version number is *reported* rather than installed over. This
  is what Scoop's own export/import do. Tracked as FR-11 **Partial** in
  REQUIREMENTS.md rather than quietly marked met.

- A profile is no longer a lockfile. It is a plain list of package names
  with no versions, hashes or payload, kept in the order declared. Old
  profile files are still read, and the default profile's membership is
  recovered from the root lockfile, which is left untouched.

### Added

- Installs record a **manifest digest** in the receipt: a fingerprint of
  what the manifest will actually do — URLs, artifact hashes, bin
  entries, every install and uninstall script, shortcuts, environment
  changes, persisted paths, and the per-architecture overrides of all of
  them.

  A manifest is executable content. An artifact hash says the payload is
  unchanged and nothing about a `post_install` edited since; the manifest
  digest covers both, because the artifact hash is itself part of the
  manifest. It is what lets `check` catch a version republished under the
  same number.

  Computed by decoding and re-encoding canonically rather than hashing
  the file, so formatting cannot affect it — which matters concretely: a
  bucket cloned with `core.autocrlf=true` has CRLF on every line while
  the same bucket fetched as a zip has LF, and goop uses both.
  `checkver` and `autoupdate` are excluded: they drive how a maintainer
  produces new versions and change nothing about installing a pinned one.

- `goop profile show <name>` — what a profile contains, and which of its
  members are installed. A name that does not exist is an error, not an
  empty list.

- An offline bundle, published with each release as
  `goop-<version>-offline.zip`: goop, its checksum and the installer,
  about 15 MB. `install.ps1` detects a `goop.exe` sitting next to it and
  installs from the bundle instead of downloading — no network, no git.
  It adds no bucket, since a machine on an internal network wants its own
  rather than the public one, and says so with the command to run.

### Fixed

- An install could report success while leaving a command that does not
  work, and goop would then call the machine conformant.

  Three things combined. `createShims` never checked that a `bin` entry's
  target existed, so a manifest that did not match its own archive
  produced a shim pointing at nothing. The install record is committed by
  the rename that makes a version visible, but shims are created after
  that — so a failure in between left a record claiming an install with no
  working commands. And conformance was decided from the record's version
  alone, without opening a single file.

  Reproduced end to end before fixing: install green, `goop list` showing
  the package, the status command reporting **in sync**, and the command
  failing with "the system cannot find the file specified". A retry then
  reported `already installed` and did nothing, so one failure left a
  machine permanently mislabelled.

  Now: a missing target fails the install before anything is written; the
  record carries `state: "pending"` until shims, shortcuts and
  environment entries exist, so a retry redoes the work instead of
  trusting it; and `check`/`audit` inspect the record state and every
  shim target on disk, reporting *why*.

- Exporting a pin whose source is a drive-letter `file://` URL warns
  again. The check existed for `goop lock` and lost its only caller when
  `lock` was removed — on files that are now *more* likely to travel, not
  less. A UNC share resolves from any host that can reach it and stays
  quiet.

- `goop self-update`'s upgrade path is tested for the first time. It
  matters for this release in particular: everyone on 0.2.0 reaches 0.3.0
  through it, and until now only the already-current case could be
  exercised — a freshly released binary and the latest release are by
  definition the same version, so the forward path was always deferred to
  the release after next. `updateAt` now takes its target and release
  base explicitly, so an upgrade, a no-op and a refused downgrade all run
  against a release served over `file://` in about four seconds.

### Removed

- `internal/lockfile`, which no longer had a single caller in the
  product. Reading the legacy on-disk shape lives in `internal/profile`,
  where the compatibility actually matters.

## [0.2.0] — 2026-08-29

### Added

- `goop self-update` replaces goop itself with the current release. It
  compares the published checksum against the running binary first, so
  being already current costs a few dozen bytes rather than a download;
  otherwise it verifies the hash, **runs the new binary once to confirm
  it works**, and only then swaps it in, restoring the old one if the
  swap fails. Windows will not let a running image be overwritten but
  will let it be renamed, so the outgoing binary is moved aside and
  deleted on a later run.

  Never automatic, per D7 — and it refuses to go backwards unless
  `--force` is given, since a locally built binary differs from the
  published build of the same version and would otherwise be silently
  replaced by an older release.
- An install harness. `TestInstallHarness` installs real packages into an
  isolated root, checks that `current` resolves and that every declared
  `bin` produced a shim whose sidecar names a target that exists, then
  uninstalls and checks for residue. Opt-in (`GOOP_HARNESS=1`), and run
  weekly in CI rather than on every push since it downloads from real
  upstream URLs.

  This closes what REQUIREMENTS.md called the largest verification gap:
  until now the corpus was verified to *decode*, and installing was
  checked only by hand. The set is chosen for **shape** coverage — one
  package per extraction and hook mechanism — rather than the
  specification's "200 most-used manifests", because popularity says
  nothing about which code path a package exercises. Current result: 8/8.

### Fixed

- `scripts/install.ps1` no longer asks the GitHub API which release is
  latest. That endpoint allows 60 unauthenticated requests per hour *per
  IP*, which everyone behind a corporate NAT shares, so the install could
  fail with an opaque 403 for someone who had made no API calls at all.
  It now uses the `/releases/latest/download/` redirect, which is not rate
  limited. This one reached users without a release, since the installer
  is fetched from `main`.

## [0.1.0] — 2026-08-28

First release. goop installs and manages Windows applications from Scoop
buckets, reading the same manifests without requiring Scoop itself.

### Install

```powershell
irm https://raw.githubusercontent.com/TanguyBaudoin/goop/main/scripts/install.ps1 | iex
```

No Go toolchain and no git needed. The script downloads the release
binary, verifies its SHA256, lays out the tree, and puts goop on `PATH`.
`scripts/uninstall.ps1` reverses it, and `-FromSource` builds from a
checkout instead for contributors.

### Added

**Packages** — `install`, `uninstall`, `update`, `list`, `info`,
`search`, `download`, `depends`, `hold`/`unhold`, `cleanup`, `reset`,
`cache`, `version`.

Installs are atomic: content is staged in a `<version>.partial`
directory and manifest hooks run against it before a single rename
commits the result, so a failed install leaves no trace. `hold` pins a
package against `update`; `cleanup` removes superseded versions;
`reset` rebuilds shims, shortcuts and environment entries for an
existing install.

`uninstall --all` removes everything in one command, and asks for the
word `uninstall-all` to be typed first. Non-interactively — piped or
scripted stdin — it refuses outright rather than assuming consent, with
no override flag: a `--yes` that scripts may pass is a `--yes` an
automated caller may pass.

**Scoop manifest compatibility** — a PowerShell prelude reimplements
the Scoop helper surface manifests call into (the `Expand-*` archive
helpers, `persist_data`, `Add-Path`, shim and shortcut creation), so
`pre_install`/`post_install` scripts written for Scoop run unmodified.
Zip and tar.gz are extracted natively in Go; other formats shell out to
7zip, innounp or dark, which are resolved as implicit dependencies and
installed automatically rather than assumed present on PATH.

**Buckets** — `bucket add/list/remove/priority`, with per-bucket
priority so a name found in a preferred bucket wins over the same name
in `main`. Git is used when present and is not required: a GitHub bucket
is downloaded as a codeload archive when git is absent, which removes a
bootstrap circularity — goop can install git, but only from a bucket. The
fallback is a property of the machine, not of the bucket: the canonical
URL is kept, so installing git later restores incremental updates by
itself.

**Shims** — commands are dispatched through hardlinks to a shim binary
paired with a text sidecar naming the real target.

**Profiles** — `profile`, `why`. Profiles group applications, and
membership acts as a safety net: removing something another profile
still needs requires `--force`. `profile reset` merges everything back
into `default`.

**Reproducibility** — `lock`, `sync`, `status`, `import`. Lockfiles pin
version, URL and hash; `goop lock --file <path>` keeps one inside a
project repository rather than under the goop home. `sync` installs a
pinned entry straight from the frozen fields without consulting the
bucket, and `status` exits 3 on drift, for use in CI. `lock` warns when
an entry pins a machine-local `file://` source, which cannot resolve
elsewhere.

**Offline use** — the download cache is keyed by content hash and
consulted before any fetch, so a cache directory copied from a connected
machine lets `sync` resolve everything with no network. Buckets and
manifests may also point at a local path or network share with a
`file://` URL.

**Dependencies** — declared `depends` entries are resolved recursively
at install time, and uninstalling a package cascades to the packages
that declare it. The cascade deliberately follows only declared
dependencies, not the implicit extraction helpers: removing 7zip should
not remove everything that was once unpacked with it.

**Maven** — `maven-repo`, plus Maven coordinates installable as
first-class packages.

**Integrity and auth** — downloads are verified against the manifest
hash and retry transient failures with exponential backoff, leaving a
definitive answer such as a 404 to be reported at once. `verify` checks
minisign signatures; `auth` stores credentials for private buckets in
the Windows credential store, keyed by host and never written into a
manifest. Tokens and passwords are prompted for without echo rather than
passed as arguments, which would land them in shell history and in the
process list; piping still works for CI.

**Other** — `config` (install root, proxy, `NO_PROXY`, cache limit,
bucket staleness), `migrate`, and `completion` for PowerShell and bash
with `--install` to register itself.

### Known gaps

See [REQUIREMENTS.md](REQUIREMENTS.md) for every requirement with its
status. The largest: installation is verified by hand rather than by an
automated harness, the released binary is not Authenticode-signed so
SmartScreen may warn on first run, and goop has a single maintainer.

[Unreleased]: https://github.com/TanguyBaudoin/goop/compare/v0.11.2...HEAD
[0.11.3]: https://github.com/TanguyBaudoin/goop/releases/tag/v0.11.3
[0.11.2]: https://github.com/TanguyBaudoin/goop/releases/tag/v0.11.2
[0.11.1]: https://github.com/TanguyBaudoin/goop/releases/tag/v0.11.1
[0.11.0]: https://github.com/TanguyBaudoin/goop/releases/tag/v0.11.0
[0.10.0]: https://github.com/TanguyBaudoin/goop/releases/tag/v0.10.0
[0.9.1]: https://github.com/TanguyBaudoin/goop/releases/tag/v0.9.1
[0.9.0]: https://github.com/TanguyBaudoin/goop/releases/tag/v0.9.0
[0.8.0]: https://github.com/TanguyBaudoin/goop/releases/tag/v0.8.0
[0.7.0]: https://github.com/TanguyBaudoin/goop/releases/tag/v0.7.0
[0.6.0]: https://github.com/TanguyBaudoin/goop/releases/tag/v0.6.0
[0.5.0]: https://github.com/TanguyBaudoin/goop/releases/tag/v0.5.0
[0.4.0]: https://github.com/TanguyBaudoin/goop/releases/tag/v0.4.0
[0.3.1]: https://github.com/TanguyBaudoin/goop/releases/tag/v0.3.1
[0.3.0]: https://github.com/TanguyBaudoin/goop/releases/tag/v0.3.0
[0.2.0]: https://github.com/TanguyBaudoin/goop/releases/tag/v0.2.0
[0.1.0]: https://github.com/TanguyBaudoin/goop/releases/tag/v0.1.0
