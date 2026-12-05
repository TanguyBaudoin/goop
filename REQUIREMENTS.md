# Requirements Specification — goop

> Version 1.0 — revised 2026-08-23 against the implementation as shipped.
> Goal: a **Scoop replacement**, not an internal tool.

Every requirement below carries a status:

| | Meaning |
|---|---|
| **Met** | Implemented and verified against real Scoop behaviour, real manifests, or real installs |
| **Partial** | Implemented in a narrower form than written; the gap is stated |
| **Diverged** | Deliberately implemented differently; the reason is stated |
| **Open** | Not implemented |

Status claims are made against the code, not against intent. Where this
document and the code disagree, the code is right and this document is
the bug.

---

## 1. Goal

Reimplement the Scoop runtime, preserving its manifest format, to fix the
limitations that its PowerShell implementation makes structurally
unfixable.

**Scoop's product is not its runtime — it is its manifest corpus.**
`main` and `extras` amount to thousands of maintained manifests with
autoupdate, contributed by third parties. That corpus cannot be
replicated or rebuilt. It is therefore consumed as-is, without
transformation or fork.

Reference trajectory: `fnm` against `nvm`, `mise` against `pyenv`. The
ecosystem is inherited; only the executor is rewritten.

## 2. Defining "better"

Five axes, each measurable. An axis that cannot be measured does not
justify the project.

| # | Axis | Scoop today | Target | Status |
|---|---|---|---|---|
| A1 | **Speed** | PowerShell parsing, sequential downloads | Order-of-magnitude gain on `update` and `status`; native parallel downloads | **Met** |
| A2 | **Authentication** | None per repository | Native, host-keyed, encrypted credentials | **Met** |
| A3 | **Reproducibility** | None | Versionable pins with manifest digests, `check`/`sync` in CI | **Met** |
| A4 | **Dependencies** | `depends` with no version constraints | Version constraints, explicit resolution, conflicts reported | **Partial** |
| A5 | **Provenance** | Hash only | Signature verification, traceable origin | **Partial** |

**A4 is partial by the corpus, not by the code.** Version constraints are
implemented and work in install specs (`goop install extras/mpv@>=0.40`),
and dependency resolution is recursive with cycle detection. But the
Scoop manifest schema has no place for a constraint inside `depends`, and
no real manifest carries one — so against the actual corpus, dependency
resolution is by name only, exactly as in Scoop. The added value is at
the command line and in the pinned files, not in dependency edges.

**A5 is partial in the same way.** `goop verify` checks minisign
signatures, and every installed package records where it came from, but
no Scoop manifest supplies a signature — so verification is a deliberate
act by the user, never an automatic step in `install`.

### 2.1 What must not regress

Enforceable in review. A replacement that regresses on any one of these
is not a replacement.

| Ref | Scoop capability to preserve | Status |
|---|---|---|
| NR-01 | Works without administrator rights, entirely in user space | **Met** |
| NR-02 | Clean uninstall: no registry writes, no residue outside the dedicated directory | **Met** |
| NR-03 | Portable installs, multiple versions side by side, version switching | **Met** |
| NR-04 | User data preserved across versions (`persist`) | **Met** |
| NR-05 | Third-party buckets usable without special configuration | **Met** |
| NR-06 | Shim behaviour strictly equivalent | **Met** |
| NR-07 | Reversibility: a user can return to Scoop without reinstalling their tools | **Partial** |

**NR-06 was Met on the dispatch and not on the directory, and the gap
cost a command.** Argument, exit-code and stdio fidelity were equivalent
and tested. What was not equivalent was what happens when two packages
declare the same command name. goop overwrote, silently; Scoop warns and
renames the displaced sidecar to `<name>.shim.<app>`, promoting the most
recently displaced one back when the winner is removed.

Reproduced against the real buckets before anything was written:

```
goop install btop        -> shim btop -> apps\btop\current\btop.exe
goop install btop-lhm    -> shim btop overwritten, no warning
goop uninstall btop-lhm  -> the btop shim is deleted
goop list                -> btop 1.0.5 still installed, command gone
```

Not a corner case: **415 shim names in the real main+extras corpus are
declared by two or more manifests** (`basename` by five). goop now uses
Scoop's on-disk layout for this, so a shims directory shared between the
two reads the same in both, and `goop shim alter` is how a contested
name is settled.

Found while implementing it, and fixed with it: goop wrote sidecar paths
with every separator escaped (`path = "C:\\Users\\..."`) where Scoop
writes them verbatim, and never undid the escaping on read. Windows
collapses repeated separators, so the shims worked and the doubling
surfaced only when the path was displayed. New sidecars are written in
Scoop's dialect; both are still read, distinguished by the fact that a
Windows path cannot contain a control character.

**NR-07 is partial, and was overstated until now.** The on-disk layout is
genuinely Scoop's — `apps\<name>\<version>\` with a `current` junction —
so packages installed by goop are not locked into a private format and
remain runnable if goop is abandoned. But goop records its own
`goop-install.json` rather than Scoop's `install.json`, so Scoop taking
over such a tree would know how to run those packages and not which
bucket to update them from. The direction that *is* verified is the other
one: `goop adopt` takes over a real Scoop installation without reinstalling
anything (CPT-07). Handing a tree back has never been performed or
documented, which is what the status now says.

## 3. Manifest compatibility — the structuring requirement

This is where most of the effort goes, and the criterion that decides
whether the project is viable at all.

| Ref | Requirement | Priority | Status |
|---|---|---|---|
| CPT-01 | Decode the Scoop manifest format with no transformation and no added fields | Blocking | **Met** |
| CPT-02 | Polymorphic fields (`url`, `hash`, `bin`: string \| array \| array of arrays) and nesting under `architecture.*` | Blocking | **Met** |
| CPT-03 | `extract_dir`, `extract_to`, `env_add_path`, `env_set`, `shortcuts`, `persist` | Blocking | **Met** |
| CPT-04 | `installer`, `uninstaller`, `pre_install`, `post_install` — PowerShell scripts executed by delegation | Blocking | **Met** |
| CPT-05 | Archive and installer formats: zip, 7z, MSI, InnoSetup, NSIS | Blocking | **Met** |
| CPT-06 | `checkver` and `autoupdate` | Important | **Open** |
| CPT-07 | Import an existing Scoop installation without reinstalling packages | Important | **Met** |
| CPT-08 | PowerShell modules (`psmodule`) | Important | **Met** |

> **CPT-04 is not negotiable.** A significant share of `extras` relies on
> PowerShell scripts. Partial compatibility would shrink the usable
> corpus and defeat the point of the project. Scripts are delegated,
> never reinterpreted.

**CPT-06 is deliberately unimplemented.** `checkver` and `autoupdate` are
*bucket-maintainer* tooling: they generate new manifest versions upstream
and belong to whoever maintains the bucket. goop consumes the result. The
fields are preserved on decode so a manifest round-trips intact, but goop
never acts on them. This is the one place where goop is knowingly not a
drop-in replacement for the full `scoop` command set.

**Viability gate — the harness now exists, and it measures something
different from what was originally specified.**

The gate as written called for installing the 200 most-used manifests.
That was the wrong measurement, and building it made the reason obvious:
popularity says nothing about which code path a package exercises. Two
hundred plain zips would prove less than a handful spanning every
extraction and hook mechanism goop has.

`TestInstallHarness` (`internal/installer/harness_test.go`) therefore
covers *shapes*. Each package was chosen by grepping the real `main`
bucket for the field that puts it on a distinct path: a bare executable,
a plain zip, an MSI with `post_install`/`shortcuts`/`persist`, a
`psmodule`, a `.7z` that forces the implicit 7zip helper to install, a
`.tar.xz` that 7z must unpack in two passes, an InnoSetup installer
(CPT-05), and a declared `depends` that pulls its dependency in first.

Each is installed into an isolated root, checked — `current` resolves,
every declared `bin` produced a shim whose sidecar names a target that
exists and is not still inside `.partial` — then uninstalled and checked
again for residue (NR-02). Current result: **8/8, in about a minute.**

It runs weekly and on demand rather than on every push, because it
downloads from real upstream URLs and can fail for reasons unrelated to
goop. Set `GOOP_HARNESS_APPS` to point it at any other set.

The decode corpus test remains, and still runs on every push:
**1635/1635 manifests from ScoopInstaller/Main decode without error**.

## 4. Scope

### 4.1 In scope

Everything Scoop covers: CLI tools, portable applications,
installer-based applications, public and private buckets.

### 4.2 Out of scope

| Excluded | Rationale |
|---|---|
| Installs requiring administrator rights | Core identity of the tool (NR-01) |
| Drivers and signed kernel components | Outside the user-space model |
| Node/server-licensed vendor IDEs (Keil MDK, STM32CubeIDE) | Licensing constraint, not technical — official installers |
| Linux / macOS | No demand; do not pay the abstraction cost |
| Graphical interface | — |
| Manifest authoring tooling (`checkver`, `autoupdate`) | Bucket-maintainer concern, not package-manager concern (CPT-06) |
| Third-party malware scanning (e.g. VirusTotal) | Requires a user-supplied API key and sends data to a third party; hash verification (FR-40) already covers integrity |

## 5. Functional requirements

### 5.1 Core

| Ref | Requirement | Priority | Status |
|---|---|---|---|
| FR-01 | Install: download, verify, extract, expose binaries | Blocking | **Met** |
| FR-02 | Uninstall with no residue (NR-02) | Blocking | **Met** |
| FR-03 | Multiple versions and switching | Blocking | **Met** |
| FR-04 | List installed packages with version, source bucket, state | Blocking | **Met** |
| FR-05 | Update a single package or all | Blocking | **Met** |
| FR-06 | Resolve dependencies with version constraints (A4) | Blocking | **Partial** |
| FR-07 | Search across configured buckets | Important | **Met** |
| FR-08 | Clean up stale versions and cache | Important | **Met** |

### 5.2 Reproducibility (A3)

| Ref | Requirement | Priority | Status |
|---|---|---|---|
| FR-10 | Versionable file pinning, per package, the version and the manifest it was installed from | Blocking | **Met** |
| FR-11 | Replaying a pinned file installs exactly that state | Blocking | **Partial** |
| FR-12 | Drift detection with a dedicated exit code, usable in CI | Blocking | **Met** |
| FR-13 | Text format, stable ordering, diffable | Blocking | **Met** |
| FR-14 | The file lives inside a project repository, not only under the goop root | Blocking | **Met** |
| FR-15 | Detect a manifest republished under an unchanged version number | Important | **Met** |
| FR-16 | Capture and replay a whole machine, buckets included, independently of any project | Important | **Met** |

**FR-10/FR-14 were reshaped after the fact.** The original design had a
lockfile under the goop home, and profiles were *stored as* lockfiles —
so a soft grouping of names was indistinguishable from a pinned,
auditable artifact. There are now two planes that never touch:

- **What a project needs** — one JSON file, committed with the code,
  holding any number of profiles. `goop profile check <file> [profile...]`
  and `goop profile sync <file> [profile...]`. A package outside the named profiles
  is never a deviation, and naming a profile the file does not declare is
  an error rather than silence.
- **What is on this machine** — `goop machine export` / `restore` /
  `audit`, buckets and all, shaped after `scoop export`. Stale by
  tomorrow, and deliberately not something to commit.

**FR-11 is Partial, and the gap is deliberate.** A pin carries a version
and a manifest digest, not a frozen URL and hash, so replaying it
resolves the manifest through the bucket. The consequences, stated
plainly:

- A version withdrawn from every configured bucket can no longer be
  reinstalled from the file alone. The old lockfile could, because it
  carried the URL.

  This is an **operating condition, not an edge case**, and which side of
  it you are on is decided by the bucket. A bucket carries one manifest
  per package -- the current one -- so a pin resolves only while that
  bucket still offers the version. Against the public `main`, which rolls
  forward by design, pins go stale as a matter of course. Against a
  bucket the team controls, keeping a version is a retention decision,
  and that is the setup pinned profile files are for. The README says so
  where someone choosing a bucket will read it, and the error names the
  situation rather than reporting an unsupported operation.
- Nothing silently substitutes something else: FR-15 means a manifest
  that changed under the same version number is reported, not installed
  over.
- Offline still works, because the download cache is keyed by content
  hash and the bucket is a directory on disk — but the bucket has to be
  there, where before it did not.

This is what `scoop export`/`scoop import` do, for the same reason: a
pinned URL is a fourth thing to keep true, and a stale one fails later
and less clearly than a missing manifest.

**FR-15 is what makes a version pin mean anything.** A version number is
a claim by whoever published it; the digest fingerprints the manifest —
URLs, artifact hashes, every install and uninstall script, shims,
shortcuts, environment entries, and the per-architecture overrides of all
of them. It is computed by re-encoding canonically rather than hashing
the file, because the same bucket has CRLF when cloned by Git with
`core.autocrlf=true` and LF when fetched as a zip, and goop uses both.
`checkver` and `autoupdate` are excluded: they drive how a maintainer
produces new versions and change nothing about installing a pinned one.

### 5.3 Buckets

| Ref | Requirement | Priority | Status |
|---|---|---|---|
| FR-20 | Bucket from a Git repository — default mode, compatibility with the public ecosystem | Blocking | **Met** |
| FR-21 | Bucket from an archive served by an artifact repository, no Git required | Blocking | **Met** |
| FR-22 | Multiple buckets with explicit priority order and name-collision resolution | Blocking | **Met** |
| FR-23 | Incremental bucket updates | Important | **Met** |

FR-23 is met by refreshing buckets in parallel and by a staleness
threshold that skips a refresh that just happened, mirroring Scoop's own
3-hour rule.

### 5.4 Authentication (A2)

| Ref | Requirement | Priority | Status |
|---|---|---|---|
| FR-30 | Authentication keyed by **host**, never by URL and never written into a manifest | Blocking | **Met** |
| FR-31 | Bearer (access token) and Basic (user + token) | Blocking | **Met** |
| FR-32 | Storage in Windows Credential Manager (DPAPI, per-user isolation) | Blocking | **Met** |
| FR-33 | Resolution order: environment variable → Credential Manager → anonymous | Blocking | **Met** |
| FR-34 | Host management: add, remove, list — never displaying the secret | Blocking | **Met** |
| FR-35 | No credential in logs, error messages or URLs | Blocking | **Met** |

### 5.5 Provenance (A5)

| Ref | Requirement | Priority | Status |
|---|---|---|---|
| FR-40 | Hash verification before every extraction | Blocking | **Met** |
| FR-41 | Signature verification where the manifest or bucket supplies one | Important | **Partial** |
| FR-42 | Traceable origin for every installed package | Important | **Met** |

### 5.6 Grouping and workflow

Requirements with no Scoop equivalent, added during implementation.

| Ref | Requirement | Priority | Status |
|---|---|---|---|
| FR-50 | Named profiles grouping packages, with membership as a removal safety net | Important | **Met** |
| FR-51 | Explain why a package is installed (`why`) | Important | **Met** |
| FR-52 | Pin a package against routine updates (`hold`/`unhold`) | Important | **Met** |
| FR-53 | Uninstall cascades to packages declaring the removed one as a dependency | Important | **Met** |
| FR-54 | Rebuild shims, shortcuts and environment for an existing install (`reset`) | Important | **Met** |
| FR-55 | Download and verify without installing (`download`) | Important | **Met** |
| FR-56 | Maven coordinates installable as first-class packages | Important | **Met** |
| FR-57 | Shell completion for PowerShell and bash, self-registering | Important | **Met** |
| FR-58 | User-configurable behaviour: install root, cache limit, bucket staleness | Important | **Met** |
| FR-59 | Describe a package that is not installed, from its manifest (`info`) | Important | **Met** |
| FR-60 | Print a manifest as the bucket ships it (`cat`) | Important | **Met** |
| FR-61 | Report what a command actually runs, and what shadows it (`which`) | Important | **Met** |
| FR-62 | Print a package's install location (`prefix`), open its website (`home`) | Important | **Met** |
| FR-63 | Inspect and manage the shims directory, contested names included (`shim`) | Important | **Met** |
| FR-64 | User-defined subcommands (`alias`) | Important | **Met** |

**FR-59 to FR-64 close the command-surface gap against Scoop.** Measured
rather than assumed: Scoop's own `libexec\scoop-*.ps1` is 28 commands,
and of those, six had no goop equivalent (`cat`, `which`, `prefix`,
`home`, `shim`, `alias`) while `info` existed but refused any package
that was not installed — the one question it is reached for most. Three
others needed nothing: `checkup` is `goop doctor`, `status` is
`goop update --dry-run`, and `export`/`import` are `goop machine
export`/`restore`. Two stay deliberately absent and are listed in §4.2:
`create` (manifest authoring) and `virustotal` (third-party scanning).

**FR-64 diverges from Scoop on purpose.** Scoop stores an alias as a
PowerShell script and executes it, which makes every alias in a config
file an arbitrary-code entry point. A goop alias expands to goop's own
arguments with the caller's appended, which covers every documented
Scoop example (`scoop uninstall $args[0]`, `scoop update *`) with no
eval. The cost is stated rather than hidden: a goop alias cannot pipe,
chain, or call anything but goop. A shell function already does that,
and is the right place for it.

**FR-53 deliberately follows declared dependencies only**, never the
implicit extraction helpers of TR-06. Removing 7zip must not remove every
package that was once unpacked with it; `perl` disappearing must take
`ack` with it. The distinction is between a build-time tool and a runtime
dependency.

**FR-58 exists because defaults are opinions.** Anything the tool decides
for the user — where packages live, how much cache to keep, how long a
bucket stays fresh — is configurable rather than hard-coded.

## 6. Technical requirements

| Ref | Requirement | Rationale | Status |
|---|---|---|---|
| TR-01 | Single binary, no runtime or prerequisite to install | Bootstrap on a clean machine | **Met** |
| TR-02 | Natively compiled shim | Hundreds of invocations per build; interpreter startup is disqualifying | **Met** |
| TR-03 | Parallel downloads, native `Range` requests (A1) | Removes the aria2 dependency | **Met** |
| TR-04 | Atomic install: full success or no visible change | No half-installed state | **Met** |
| TR-05 | Never reattach `Authorization` across a cross-domain redirect | Presigned URLs carry their own auth; forcing the header leaks the token and yields a 400 | **Met** |
| TR-06 | Extraction delegated to external helpers | Do not reimplement; consistent with Scoop | **Diverged** |
| TR-07 | Distinct, documented exit codes | CI integration | **Met** |
| TR-08 | Actionable error messages stating cause and remedy | A differentiating quality axis | **Met** |

**TR-06 diverged in both directions, and both were forced by reality.**

Zip and tar.gz are extracted **natively in Go**, not delegated. They are
the overwhelming majority of the corpus, the Go standard library already
implements them, and going out to a subprocess for every install would
have surrendered the A1 speed gain for nothing. Only formats Go does not
cover — `.7z`, MSI, InnoSetup, NSIS, compressed tars — reach an external
helper.

In the other direction, the original text assumed those helpers were
simply present. They are not, on a clean machine, and telling a user to
install 7-Zip with *another package manager* to bootstrap this one is
absurd. goop resolves them as **implicit dependencies** and installs them
itself, mirroring Scoop's `Get-InstallationHelper`. One deliberate
narrowing: Scoop can use `lessmsi` for MSI files, goop always uses
`msiexec /a` and never installs lessmsi.

**"Consistent with Scoop" extends past the helper to what happens to its
output, and that is where this requirement was actually broken.** Each
extractor unpacks into a temporary directory and then flattens it into
the app directory. Scoop does that with `movedir` — `robocopy /e /move`
— and the reason is not taste: a directory whose name already exists at
the destination has to be *merged* into it, and `Move-Item` cannot do
that. It raises a non-terminating error and leaves the subtree behind,
which the cleanup step then deletes. goop used `Move-Item` until 0.11.3
while carrying an unused port of `movedir`, and the result was packages
installing successfully with files missing: `python`, which expands
eight MSIs into one directory, lost 2058 of its 3853 files, including
every compiled extension module. Any manifest whose directory receives
more than one archive was exposed: of the 46 manifests that call
`Expand-MsiArchive`, 18 expand an entire wildcard set of MSIs into one
directory (`main/python` and its 15 `versions` siblings,
`extras/jellyfin-media-player`, `extras/openoffice`), and `libreoffice`,
`swift` and `aws-session-manager-plugin` expand two or three into the
same directory or one nested inside it. `Expand-MsiArchive`
now also refuses to delete anything left under its staging directory
after the move, so a future regression of this shape stops the install
instead of quietly shrinking the package.

**TR-04 is stronger than it reads, and the strength is where the bugs
were.** Hooks run against a `<version>.partial` staging directory, and a
single rename commits the install. Anything a hook *persists* past that
rename — a shim sidecar naming its target, a Start Menu shortcut — would
otherwise point into a directory that no longer exists. Paths are
rewritten at commit time, with a post-commit pass as a backstop.

### 6.1 Shim

The most exposed component: a defect here discredits the whole tool.

| Ref | Requirement | Status |
|---|---|---|
| TR-20 | Exact propagation of the target's exit code | **Met** |
| TR-21 | Faithful argument passing: spaces, quotes, escaping | **Met** |
| TR-22 | Transparent `stdin`, `stdout`, `stderr` redirection with no added buffering | **Met** |
| TR-23 | `Ctrl-C` propagated to the target process | **Met** |
| TR-24 | Single shim shared via NTFS hard links, target described in a sidecar file | **Met** |
| TR-25 | Per-invocation overhead negligible against the invoked process | **Met** |
| TR-26 | Support for `.exe`, `.bat`, `.cmd`, `.ps1`, `.jar` targets | **Met** |

TR-23 is implemented by *suppressing* Ctrl-C in the shim rather than
forwarding it: the child shares the console group, so Windows already
delivers `CTRL_C_EVENT` to it. A shim that also acted on the signal would
exit first and orphan its child mid-interrupt.

TR-24's sidecar is written **without a BOM**. `Set-Content -Encoding utf8`
in Windows PowerShell 5.1 emits one, and a BOM in the sidecar makes the
target path unparseable.

### 6.2 Windows constraints

| Ref | Constraint | Handling | Status |
|---|---|---|---|
| TR-30 | A running binary cannot be replaced | Versioned directory + `current` junction; handle the junction itself being held open | **Met** |
| TR-31 | Path length limit | Shallow layout; document enabling long paths | **Met** |
| TR-32 | Antivirus false positives on freshly built binaries | Sign the published binary; allowlisting procedure arranged in advance | **Partial** |
| TR-33 | The binary identifies itself to Windows: product name and version in the PE resource | Properties dialog, AppLocker/WDAC publisher rules, and a prerequisite of every free code-signing programme | **Met** |

TR-30 required more than the junction. A self-updating application —
Zen Browser is the case that surfaced it — replaces the `current`
junction with a **real directory**, after which every operation assuming
a junction fails. Uninstall and list both handle that shape.

TR-32 is partial: `scripts/sign.ps1` exists, but no release binary has
been published or signed yet.

## 7. Architecture

```
                    ┌──────────────┐
                    │     CLI      │
                    └──────┬───────┘
      ┌────────────────────┼────────────────────┐
      │                    │                    │
┌─────▼─────┐      ┌───────▼───────┐    ┌───────▼───────┐
│  Buckets  │      │   Resolver    │    │ Pinned files  │
│ git | zip │      │ manifests+dep │    │ profiles/setup│
└─────┬─────┘      └───────┬───────┘    └───────────────┘
      └──────┬─────────────┘
             │
     ┌───────▼────────┐      ┌──────────────────┐
     │   Downloader   │◄─────┤ Auth transport   │
     │   (parallel)   │      │   (per host)     │
     └───────┬────────┘      └────────┬─────────┘
             │                        │
     ┌───────▼────────┐      ┌────────▼─────────┐
     │   Installer    │      │ Credential store │
     │ extract + shim │      │  env | WinCred   │
     └───────┬────────┘      └──────────────────┘
             │
     ┌───────▼────────┐
     │  pwsh bridge   │  (installer.script, pre/post_install)
     └────────────────┘
```

**Architectural invariants:**

- Authentication is an **HTTP transport layer** keyed by host, never code
  inside the downloader. Manifests stay unchanged and cannot leak a
  credential.
- Pinned files are produced from install receipts, never from the
  bucket: they describe what a machine actually ran, not what the
  catalogue currently offers.
- The shim knows nothing of buckets or the network: it reads a target
  path and executes.
- The `pwsh` bridge is isolated; no business logic passes through it.
- Profiles and Maven coordinates sit **above** the installer and add no
  case to it: a Maven artifact resolves to the same download-verify-
  extract pipeline, and a profile is metadata over installed packages.

## 8. Technology choices

### 8.1 Language — Go

| Criterion | Assessment |
|---|---|
| Single binary, zero runtime | Native (TR-01) |
| Download parallelism | Goroutines — A1 at low cost |
| Win32 APIs: junctions, Credential Manager, hard links | Mature coverage |
| Iteration speed | Decisive outside full-time work |
| Readability for an embedded-C engineer | Decisive for outside contribution |

**Alternatives rejected:**

- **Rust** — better on one point only, polymorphic manifest decoding
  (declarative rather than manual), but contributes none of its
  structural advantages to a project dominated by network and filesystem
  I/O. Entry barrier unjustified.
- **Python** — bootstrap is impossible (the tool that installs the
  toolchain would itself require a preinstalled runtime); the shim cannot
  absorb interpreter startup across hundreds of invocations per build.
- **Forking Scoop** — permanent rebasing against an active project while
  inheriting a language not chosen. More expensive than a rewrite over
  the medium term.

**Retrospective:** the choice held. The dominant cost was not the
language but Windows and PowerShell 5.1 behaviour — BOM emission,
console encoding, case-insensitive paths against byte-exact comparison,
applications that rewrite their own install directory. None of these
would have been cheaper in Rust.

### 8.2 Known technical cost

Polymorphic manifest decoding requires custom decoders across roughly a
dozen types in Go, isolated in a dedicated package and covered by tests
against the real corpus. The estimate of a one-time, non-recurring cost
proved correct: the decoder has needed no structural change, and decodes
the entire `main` bucket without error.

## 9. Governance

The dominant risk is the **bus factor**: a Scoop replacement maintained
by one person is a trap for its users.

| Ref | Requirement | Status |
|---|---|---|
| GOV-01 | Project run collectively from the start, never presented as finished | **Open** |
| GOV-02 | At least two people able to modify every component | **Open** |
| GOV-03 | Systematic code review | **Open** |
| GOV-04 | Conventional Commits | **Diverged** |
| GOV-05 | Architecture documentation in the repository, current at every milestone | **Met** |
| GOV-06 | Code opened; outside contribution possible from J3 | **Met** |
| GOV-07 | Documented reversibility (NR-07): return to Scoop without reinstalling | **Partial** |

> GOV-07 is also the adoption argument: "it reads the same manifests, you
> can go back to Scoop whenever you like" is defensible. "I wrote my own
> package manager" is not.

**This section is the honest weak point of the project.** GOV-01 through
GOV-03 are unmet: goop has one maintainer, no second reviewer, and no
review process. The risk the specification named as *critical* is the one
still outstanding. Opening the code (GOV-06, done 2026-08-23) is a
precondition for fixing it, not the fix.

GOV-04 diverged: commit messages are plain imperative subjects with a
body explaining the reasoning, not `feat:`/`fix:` prefixes. Conventional
Commits buys automated changelog generation, which a hand-written
CHANGELOG does not need, and the prefix carries less information than the
sentence it replaces. Revisit if release automation is ever added.

## 10. Decisions — resolved

The specification originally left six decisions open; a seventh was
settled during implementation. All are recorded here.

| # | Question | Resolution |
|---|---|---|
| D1 | Project name | **goop** — the `spm` placeholder is retired |
| D2 | Pinned-file format | **JSON**, stably ordered, diffable (FR-13); profiles and machine captures are separate files with separate commands |
| D3 | Version constraint grammar | Comparison operators (`@>=0.40`, `@1.8.2`) over Scoop's version ordering, extended to handle bare numeric builds |
| D4 | Install directory | **Own root** (`~/goop`, overridable) plus an import path from an existing Scoop install (CPT-07) |
| D5 | Signature mechanism | **minisign** — no PKI to operate, no third-party service, verifiable offline |
| D6 | License and timing of opening | **MIT**, opened 2026-08-23 |
| D7 | Should goop update itself automatically? | **No.** Explicit `goop self-update` only (implemented), with at most a passive notice that a newer version exists |

**D7's reasoning, since it will look like an omission otherwise.** goop
exists to freeze toolchains. A binary that updates itself between two
`goop profile sync` runs changes the engine interpreting your pins without
being asked, possibly mid-build — which is precisely what `goop hold`
prevents for packages. Applying a weaker rule to goop itself would be
incoherent. Scoop behaves the same way and never updates unasked.
Verifying the new binary's minisign signature with the key embedded in
the already-trusted one is the point at which `scripts/sign.ps1` finally
earns its place; that check is not circular the way verifying an
installer with itself would be.

## 11. Milestones

| Milestone | Content | Exit criterion | Status |
|---|---|---|---|
| **J0 — Shim** | Native shim alone | TR-20 to TR-26 validated | **Met** |
| **J1 — Core** | Manifest decoding, download, hash, extraction, install/uninstall/list, Git buckets | 50 `main` manifests install | **Met** |
| **J2 — Compatibility** | `pwsh` bridge, MSI/Inno/NSIS, `persist`, `env_*`, `shortcuts`, Scoop import | Harness ≥ 95 % on a representative manifest set | **Met** |
| **J3 — Differentiation** | Pinned profiles, `check`/`sync`, parallelism, versioned dependencies, auth, Git-less buckets | A1–A4 measured and documented | **Met** |
| **J4 — Publication** | Signature, provenance, documentation, opening the code | Usable by a third party without assistance | **Partial** |

**Imposed order: the shim before the resolver.** The most exposed
component, and the one that decides trust. This order was respected and
was correct.

J2 is complete. Its functional content -- the `pwsh` bridge, every
installer format, `persist`, `env_*`, `shortcuts` and Scoop import --
works against real manifests, and its exit criterion is now measured
rather than asserted: the install harness exercises each of those paths
against real packages and passes 8/8 (§3).

J4 is partial: the code is open, documented and CI-verified, but no
signed release binary has been published (TR-32), so installation still
means building from a clone.

## 12. Acceptance criteria

| # | Criterion | Status | Evidence |
|---|---|---|---|
| 1 | ≥ 95 % pass rate on a representative manifest set | **Met** | Decode 1635/1635 on every push; install harness 8/8 by shape, weekly (§3) |
| 2 | `update` and `status` gain at least an order of magnitude over Scoop | **Met** | Measured head-to-head, ~60× |
| 3 | A `sync` on two separate machines yields matching trees | **Partial** | Two independent roots, one host: 135 files compared, 0 unexplained differences (§12.1). Two real hosts still untested |
| 4 | No plaintext secret on disk, in a log, or in a URL | **Met** | FR-32/FR-35 |
| 5 | No regression on NR-01 to NR-07, verified point by point | **Partial** | NR-07 partial, see §2.1 |
| 6 | A full CMake/Ninja build shows no duration regression | **Partial** | Per-invocation shim cost measured and reproduced: goop ~9.5 ms, Scoop ~12 ms (§12.2). Full-build comparison did not converge on the test machine |
| 7 | An existing Scoop install imports without reinstalling packages | **Met** | Real migration performed |
| 8 | CI fails with a dedicated exit code when state diverges from what is pinned | **Met** | Exit code 3 |

Criterion 2 is met with margin: the measured head-to-head gain is
roughly **60×**, not the single order of magnitude specified. The
difference comes from process startup — Scoop pays a PowerShell
interpreter per invocation, goop pays a process exec.

Criterion 6 has now been measured in part; §12.2 gives the figures and
says plainly which half of it did not resolve.

### 12.1 Criterion 3: what was measured, and what was not

`TestCriterion3_SyncOnTwoRootsYieldsMatchingTrees`
(`internal/installer/criterion3_test.go`, gated behind `GOOP_HARNESS=1`)
installs into root A, exports a profile file from A's receipts, syncs a
second root B from that file, and compares the two trees.

Measured, on the `main` bucket with `jq`, `ripgrep` and `7zip` — chosen
for shape, not popularity: a bare executable, a zip with `extract_dir`,
and an MSI that runs `post_install` and persists directories:

- **135 files compared: 129 byte-identical, 6 identical once the install
  path is normalised, 0 unexplained.** The 6 are the five shim sidecars
  and 7zip's `install-context.reg`, all of which name an absolute path
  because they must.
- **5 reparse points compared** — each app's `current` junction and
  7zip's persist links — equal in both existence and target.
- **Receipts compared field by field**, with only `installed_at` exempt.

The roots are independent in every way one host allows: separate
`GOOP_HOME`, `APPDATA` and `LOCALAPPDATA`, and a bucket cloned separately
into each. Nothing is shared but the network and the profile file.

**It found one real defect.** `profiles/<name>.json` was the single file
that differed: root A held its members in install order, root B in the
sync's. A profile file stores packages as a JSON object and so carries no
order at all, which made the ordering unreproducible by construction;
`profile.Save` now sorts. Nothing had ever read `Apps[0]`, so the
"ranking" its comment claimed was never a behaviour.

**Still not verified, and why this is Partial rather than Met:** the
criterion says *machines*, and this is one host. A second Windows build, a
different CPU architecture, a different system locale or code page, and
any manifest whose script branches on one of those, remain untested. The
test settles whether the same inputs produce the same tree twice; it is
blind to inputs that differ because the host does.

### 12.2 Criterion 6: what a shim costs, and what did not resolve

`scripts/bench-shim.ps1` builds one CMake/Ninja project three times,
changing only how the C compiler is reached: by its own path, through a
hardlink of goop's `shim-master.exe` with a goop-format sidecar, and
through a copy of Scoop's shim with a Scoop-format sidecar. The compiler
binary is identical in all three arms, so any difference is the shim.

**Established — the per-invocation cost.** Averaged over 150–300 calls
per arm and reproduced across four separate runs, including runs with the
arms interleaved in random order:

| Reached via | Cost per invocation |
|---|---|
| goop's shim | **+9.2 to +10.3 ms** |
| Scoop's shim | **+11.7 to +13.2 ms** |

goop's shim is consistently the cheaper of the two, by roughly 2.5 ms per
invocation, despite being a 3 MB Go binary against Scoop's 136 KB one. On
this measure there is no regression against Scoop — goop is ahead of it.

**Did not resolve — the full build.** Three runs of the 800-unit build
produced three different orderings of the same three arms, one of which
had *both* shims finishing faster than calling the compiler directly,
which no shim can do. The cause is the machine, not the arms: a control
run with two identical `direct` arms had them agree to 1.0 % and showed
no effect from position in the pass, confirming the method; but a later
run on the same machine had a run-to-run spread of 4.4 s on a build of
about 6 s, which swamps anything a shim could contribute. The script now
compares its worst intra-arm spread against the smallest difference it
would report and exits 2 with `INCONCLUSIVE` rather than printing a
percentage its own data does not support.

Two findings came out of building the harness rather than from running
it:

- **For a toolchain like gcc, goop puts no shim in the path at all.** The
  manifest uses `env_add_path`, and goop adds the *versioned* directory
  (`apps\gcc\15.2.0\bin`) to PATH, so the compiler is executed directly.
  The per-invocation figures above therefore bound what a shim *can*
  cost, not what a gcc build pays — which is nothing.
- Reaching the same compiler through the `current` junction instead of
  the versioned directory was measurably slower in the one run where the
  spread was small enough to see it (~10 %). Not established, and noted
  only because it points at where to look if this is revisited.

**Why this is Partial, not Met.** The criterion asks for a full build
showing no duration regression, and the full-build half is unresolved on
the only machine available. Settling it needs an idle machine, and
ideally a real third-party codebase with a link step rather than 800
generated units. What is settled is the mechanism and its magnitude: the
shim costs single-digit milliseconds per invocation, goop's costs less
than Scoop's, and the toolchain most likely to be built with does not go
through a shim.

## 13. Risks

| Risk | Impact | Mitigation | Status |
|---|---|---|---|
| Manifest compatibility underestimated (§3) | **Critical** | J2 dedicated entirely; harness as the exit gate | **Closed** — corpus decodes 1635/1635 |
| Bus factor on a single maintainer | Critical | GOV-01 to GOV-03 and GOV-06; abandon if not held | **Open** — the dominant remaining risk |
| Undetected shim defect | High | J0 isolated, validated on a real build before anything else | **Closed** |
| Progressive divergence of the upstream format | Medium | Stable format; harness in continuous integration | **Mitigated** — corpus decode runs on every CI build |
| Antivirus blocking | Medium | Sign the binary; IT procedure started at J0 | **Open** — no signed release yet |
| Permanent maintenance cost | High | Open the code (GOV-06); formal reassessment at the end of J2 | **Open** |

> **The decision point named at the end of J2 has passed, and passed
> well** — the fallback to "a complement to Scoop covering only A2 and
> A3" is not needed. The risk that remains is the one the specification
> called critical from the start and which no amount of code closes: a
> single maintainer.

## 14. Known gaps

Collected from the statuses above, in the order they should be addressed.

1. **Single maintainer** (GOV-01–GOV-03). Named critical at the outset,
   still open. Everything else on this list is smaller.
2. **The install harness covers shapes, not breadth** (§3). It exercises
   every extraction and hook mechanism against real packages, which is
   what catches regressions, but it installs eight packages rather than
   hundreds -- a manifest using some combination nothing in the set
   touches could still break unnoticed.
3. **No signed release** (TR-32, J4). Installation requires a clone and a
   Go toolchain; `scripts/install.ps1` documents this and bootstraps from
   source.
4. **Two acceptance criteria never measured** (3 and 6). Cross-machine
   `sync` reproducibility, and build-duration parity on a real CMake/Ninja
   build — the latter being one of the project's founding justifications.
5. **`checkver`/`autoupdate` unimplemented** (CPT-06). Deliberate — see
   §3 — but it does mean goop is not a complete replacement for the
   `scoop` command set for bucket maintainers.
6. **Dependency version constraints unexercised** (A4, FR-06). The
   machinery works; the corpus never uses it.
7. **Signature verification is manual** (A5, FR-41). No manifest supplies
   a signature, so nothing verifies automatically.
8. **Reversibility is one-way in practice** (NR-07). `goop adopt` takes over
   a Scoop tree; handing one back to Scoop has never been performed or
   documented, because goop writes its own install metadata.
