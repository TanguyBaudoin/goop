# goop

**A fast, Scoop-compatible package manager for Windows.**

goop installs Windows applications from [Scoop](https://scoop.sh) buckets
— the same thousands of community-maintained manifests — but the engine
underneath is a single Go binary instead of PowerShell. Same packages,
same ecosystem, considerably quicker, plus a few things Scoop was never
built to do.

You don't need Scoop installed. You don't need Git. You don't need
administrator rights, ever.

## Install

```powershell
irm https://raw.githubusercontent.com/TanguyBaudoin/goop/main/scripts/install.ps1 | iex
```

That's it. The script downloads goop, checks its SHA256, sets up
`~\goop`, adds it to your `PATH`, and wires up the main bucket.

Then open a new terminal and try:

```powershell
goop install ripgrep
rg --version
```

Want it somewhere else? Set `GOOP_HOME` first:

```powershell
$env:GOOP_HOME = 'D:\goop'; irm https://raw.githubusercontent.com/TanguyBaudoin/goop/main/scripts/install.ps1 | iex
```

Already using Scoop? `goop adopt` takes over everything you have
installed without re-downloading a byte, and without touching Scoop's own
files — so you can go back whenever you like.

To remove goop entirely, `scripts/uninstall.ps1` undoes all of it.

### Updating goop itself

Run the same line again:

```powershell
irm https://raw.githubusercontent.com/TanguyBaudoin/goop/main/scripts/install.ps1 | iex
```

It replaces the binary with the current release and leaves everything
else alone — your packages, buckets, profiles and `PATH` are untouched,
and it won't duplicate anything. `goop version` tells you what you're on.

goop is a package of its own, like everything it manages: the binary
lives in `apps\goop\<version>\` and `<root>\bin` is a junction to it, so
an update moves a link rather than replacing a file that is running.
The installer sets that up by handing the job to goop itself
(`goop self-install`), so a fresh install and an update produce the same
shape. An install made before 0.11.2 had `goop.exe` sitting flat in
`bin`; re-running the installer, or any `goop self-update`, converts it.

Or let goop do it:

```powershell
goop self-update
```

It checks the published checksum first — a few dozen bytes — so being
already current costs nothing. Otherwise it downloads the new binary,
verifies its hash, **runs it once to confirm it works**, and only then
swaps it in. If anything fails at that point the old binary is put back.

It is never automatic, and won't be. goop exists to freeze toolchains; a
binary that replaced itself between two `goop profile sync` runs would change the
engine reading your pins without being asked. It also refuses to go
backwards — a locally built binary is not an older release — unless you
pass `--force`.

Note that `goop update` updates your *packages*, not goop.

## Why you might want it

**It's fast.** Scoop starts a PowerShell interpreter for every
invocation; goop is one native binary. On the same set of packages the
difference is roughly **sixty-fold**. Searching all ~5000 manifests in
`main` and `extras` takes about a second. Installs and updates run in
parallel.

**It keeps your toolchain reproducible.** One JSON file, committed with
your code, says which packages the project needs and at which versions.
`goop profile check` tells you whether this machine matches it —
instantly, offline — and `goop profile sync` makes it match. Checking out
an old commit gives you the toolchain that went with it, for as long as
your bucket still carries those versions — see [Which bucket you pin
against](#which-bucket-you-pin-against).

**It works on locked-down networks.** Per-host authentication with
credentials in the Windows Credential Manager, proxy support, buckets
served from an internal archive, and a content-addressed cache you can
carry to an air-gapped machine on a USB stick.

**It groups things sensibly.** Profiles let you name a set of packages —
`work`, `chipA`, `games` — and goop refuses to remove something another
profile still needs.

**It's honest about what it is.** Every requirement in
[REQUIREMENTS.md](REQUIREMENTS.md) carries a real status, including the
ones that aren't met. There's a "Known gaps" section, and it isn't empty.

## Everyday use

```powershell
goop search jq                 # find it
goop info jq                   # what it is -- works before you install it
goop install jq                # install it
goop list                      # what you have
goop update                    # bring everything up to date
goop uninstall jq              # remove it
```

Looking closer, without changing anything:

```powershell
goop cat jq                    # the manifest exactly as the bucket ships it
goop which jq                  # what `jq` actually runs, and what shadows it
goop prefix jq                 # where it lives -- stable across updates
goop home jq                   # open the project's own site
goop doctor                    # what's wrong with this installation
```

Installs are all-or-nothing. goop stages a package in a temporary
directory, runs the manifest's scripts against it there, and only then
swaps it into place with a single rename. A package that fails halfway
leaves nothing behind.

Old versions stick around so you can roll back, until you ask for the
space:

```powershell
goop cleanup                   # drop superseded versions
goop cache show                # what's in the download cache
goop cache rm firefox          # or clear part of it
```

Pin something you don't want moving:

```powershell
goop hold zulu17-jdk           # `goop update` will skip it now
goop unhold zulu17-jdk
```

### When two packages want the same command name

This is ordinary, not exotic: 415 command names in the real `main` and
`extras` buckets are declared by two or more packages. `basename` by
five. Install both `btop` and `btop-lhm` and they both want to be
`btop`.

The one installed last wins, goop says so, and the other is kept:

```powershell
goop shim info btop            # who provides it, and who else could
goop shim alter btop btop      # hand the name to the other one
goop shim list                 # every shim, its package, its real target
```

Uninstalling the winner gives the name back to whoever else provides it,
rather than taking the command away with it.

You can also shim something goop never installed:

```powershell
goop shim add mytool D:\tools\mytool.exe
goop shim rm mytool
```

### Your own subcommands

```powershell
goop alias add up update       # then `goop up`
goop alias add rm uninstall    # then `goop rm jq`
goop alias list
```

An alias stands for goop's own arguments, with yours appended. It cannot
call anything but goop, and a name that is already a goop command is
refused — so no alias can quietly redefine what `goop install` means.
For anything beyond that, a shell function is the right tool.

### Tab completion

```powershell
goop completion powershell --install    # appends a loader to your $PROFILE
goop completion bash --install          # or to ~/.bashrc
```

It completes subcommands, installed packages, every package available in
your buckets, bucket names and profile names. Safe to re-run — it never
duplicates itself, and never rewrites the rest of your profile.

## Buckets

A bucket is a collection of manifests. `main` is added for you; the
others are one command away:

```powershell
goop bucket add extras https://github.com/ScoopInstaller/Extras
goop bucket list
goop bucket priority extras 1     # extras now wins name collisions
```

Priority is yours to set, which Scoop doesn't offer at all. When a
package exists in several buckets, the first one in the list answers.

Git is used when it's available, because incremental updates are much
cheaper. When it isn't, goop downloads the bucket as an archive instead —
so a clean machine with no Git can still bootstrap. Install Git later and
updates go back to being incremental on their own.

Buckets can also come from a plain archive, including one on a network
share, which is the usual shape of an internal mirror:

```powershell
goop bucket add internal file://fileserver/goop/our-bucket.zip
```

## Profiles

A profile is a named group of packages. Not an isolated environment —
installs stay shared — but a way to say *what belongs to what*.

```powershell
goop install cmake ninja gcc --profile chipA
goop profile add chipA rustup     # or file something already installed
goop list --tree                  # grouped by profile, dependencies nested
goop why cmake                    # which profiles reference it
goop profile delete chipA         # drop the grouping; nothing is uninstalled
```

Which profile a package joins is said on the command that installs it.
There is no "active profile" to forget you set — packages land in
`default` unless you say otherwise, and filing one under a named profile
takes it out of `default`.

The useful part is the safety net. If `cmake` belongs to more than one
profile, `goop uninstall cmake` stops and tells you rather than pulling
it out from under someone else. `--force` overrides it.

Only packages you asked for by name become members — a dependency pulled
in automatically never does — so the tree shows what you chose versus
what came along for the ride.

Profiles live on your machine and are allowed to drift. When you want one
to be reproducible somewhere else, you export it — which is the next
section.

## What a repository needs

This is the part Scoop has no answer for: a file, committed next to your
code, that says which packages the project needs and at which versions —
and a command that tells you whether this machine matches it.

Whoever sets the project up writes the file from what they actually have
installed and working:

```powershell
goop profile export --out .\goop.profiles.json --profile chipA
git add goop.profiles.json
```

Everyone else, on any machine, ever:

```powershell
goop profile check .\goop.profiles.json   # what is missing, wrong, or broken
goop profile sync  .\goop.profiles.json   # make it right
```

`check` reads install receipts and nothing else — no bucket, no network —
so it answers in milliseconds and gives the same answer on a plane. It
exits **3** on deviation, a distinct code so CI can tell drift from
failure.

One file can hold several profiles, and you name the ones you care about:

```powershell
goop profile sync .\goop.profiles.json chipA
```

Anything not named is left alone, and **a package outside the profiles is
never a deviation**. The question is "does this machine have what the
project needs", not "is this machine clean" — so goop never has an
opinion about the rest of your tools. Naming a profile the file does not
declare is an error rather than silence, because silence would read as
"all good".

`sync` is idempotent and needs no prior state: an empty machine and a
half-drifted one take the same path, which is "make each deviation go
away".

### What a pin actually pins

Each package is pinned to a version **and a manifest digest**:

```json
{"profiles": {"chipA": {"packages": {
  "cmake": {"version": "3.31.2", "hash": "sha256:9f2a…"}
}}}}
```

A version number is a claim by whoever published it. The digest is a
fingerprint of the manifest itself: the download URL, the artifact hash,
every `pre_install` and `post_install` script, the shims, shortcuts and
environment entries it creates. If someone republishes `cmake 3.31.2`
with an edited `post_install`, the version still matches — and `check`
still catches it.

It is computed by re-encoding the manifest canonically rather than
hashing the file, so formatting cannot affect it. That matters
concretely: a bucket cloned by Git with `core.autocrlf=true` has CRLF on
every line where the same bucket fetched as a zip has LF, and goop uses
both. `checkver` and `autoupdate` are excluded — they tell a bucket
maintainer how to find new versions, and change nothing about installing
the one you pinned.

If a package was installed by a goop older than 0.3.0, or adopted from
Scoop, its receipt has no digest and `profile export` says so. `goop
digest --all` fills them in — but only where it can prove the bucket
still offers the same manifest, field by field against what the receipt
recorded. It cannot check `post_install`, which goop never stored, and
says so rather than implying otherwise.

A bare version string works too, when you don't want the digest:

```json
{"profiles": {"chipA": {"packages": {"cmake": "3.31.2"}}}}
```

### Which bucket you pin against

A pin is only as durable as the bucket behind it. goop installs from a
manifest, and a bucket carries **one manifest per package** — the current
one. There is no history to reach back into, so a pin resolves only while
the bucket still offers that exact version:

```
cmake requires cmake@3.31.2, but bucket "main" now offers 3.32.0.
```

Against the public `main` and `extras`, which roll forward, that will
happen. Those buckets exist to serve the latest version, not to archive
old ones, and it is not something you can pin your way out of.

Against **a bucket you control**, it does not: keeping the manifest for a
version your projects depend on is a retention decision you get to make,
and an internal bucket is usually a small repository or a zip on a share.
That is the setup this file format is for, and it needs neither Git nor
GitHub:

```powershell
goop bucket add internal file://fileserver/goop/our-bucket.zip
```

So: pin against `main` for convenience, and expect to move versions
forward as it does. Pin against your own bucket when the point is that
last year's commit still builds.

### Taking a profile as your own

`goop profile sync` already leaves you with a local, editable `chipA` —
filing a package under the profile the file declares is part of what it
means to match the file. Add or remove packages with
`goop profile add/remove`, then `goop profile export` to publish it back.

## Moving to a new machine

Profiles answer "does this project have what it needs". The other
question — "what is on this machine" — is a separate plane with its own
three commands and nothing to do with any repository:

```powershell
goop machine export --out .\machine.json   # buckets + every installed package
goop machine restore .\machine.json        # elsewhere: buckets first, then packages
goop machine audit  .\machine.json         # did it come out the same?
```

`audit` reports **both directions**: what the capture has and this
machine doesn't, *and* what this machine has that the capture never
mentioned. Exit 3 on any difference.

Buckets are captured alongside the packages, and not optionally — a list
of packages with no catalogue to resolve them against is not a setup.
This is the same shape as `scoop export`/`scoop import`, for the same
reason.

Keep the two apart. A capture describes a machine and will be stale
tomorrow; a profile file describes a project and belongs in its history.

## Private repositories and proxies

Credentials are stored per **host**, never per URL and never inside a
manifest, so a manifest can't leak one:

```powershell
goop auth add artifacts.corp bearer
Token for artifacts.corp: ...
```

The token is asked for, not typed on the command line — a secret in an
argument lands in your shell history and in the process list. Pipe it in
for CI (`echo $TOKEN | goop auth add artifacts.corp bearer`), or set
`GOOP_AUTH_ARTIFACTS_CORP` in the environment.

Secrets live in the Windows Credential Manager, encrypted per user.
`goop auth list` shows hosts and types, never the secret itself.

Behind a proxy:

```powershell
goop config set-proxy http://proxy.corp:8080
goop config set-no-proxy '*.corp,localhost'
```

`HTTP_PROXY`/`HTTPS_PROXY` are honoured too, and take precedence. Both
downloads and Git bucket operations go through the same settings.

## No internet at all

The download cache is keyed by **content hash**, not by URL, and it's
checked before anything is fetched. That makes it portable:

```powershell
# on a connected machine
goop download cmake ninja gcc
goop profile export --out .\goop.profiles.json --profile chipA
```

Copy `<GOOP_HOME>\cache` across — and the bucket, if the isolated machine
hasn't got one — then:

```powershell
goop profile sync .\goop.profiles.json
```

Every package resolves out of the cache. Nothing touches the network.

Manifests and buckets can also point straight at a share with a `file://`
URL. Use the UNC form (`file://server/share/x.zip`) if the file will
travel: a drive-letter path only exists on the machine that wrote it, and
both `goop profile export` and `goop machine export` warn you when they
see one.



### Installing with no network at all

Release pages carry a `goop-<version>-offline.zip` — goop, its checksum,
and the installer, about 15 MB. Unpack it on the target machine and run:

```powershell
.\install.ps1
```

It finds `goop.exe` beside itself, verifies its checksum, and sets
everything up. No network, no git.

**It does not add a bucket**, because on an internal network the public
one is not what you want. Add yours afterwards:

```powershell
goop bucket add internal file://fileserver/goop/our-bucket.zip
```

A bucket is just a zip of manifests, so a share is all you need — no git
server, no GitHub. Packages themselves still have to come from somewhere:
copy a populated cache across as above, or point the manifests at the
same share.

## Configuration

```powershell
goop config set-root D:\goop            # where packages live
goop config set-cache-limit 5GB         # evicts oldest-first past this
goop config set-bucket-ttl 3h           # how stale before a refresh
```

Defaults are opinions, so anything goop decides for you is changeable.
`goop config` with no arguments lists everything.

Exit codes: **0** success, **1** error, **2** usage, **3** drift.

## Java, and other Maven artifacts

Maven coordinates install like any other package:

```powershell
goop maven-repo add corp https://nexus.corp/repository/maven-releases
goop install maven:corp/com.example:my-tool:1.4.2::jar
```

Useful when your team's tooling is already published to a Maven
repository and you'd rather not write manifests for it.

## `goop update` is not `scoop update`

Worth knowing before you type it, because the two mean different things:

| you want | Scoop | goop |
|---|---|---|
| update the tool itself | `scoop update` | `goop self-update` |
| update one package | `scoop update jq` | `goop update jq` |
| update every package | `scoop update *` | `goop update` |

So `goop update` with no argument updates **every installed package**,
where the same words in Scoop update Scoop. goop says so in the plan it
shows you before asking, and nothing happens until you answer.

`goop update` also knows nothing about your profile files. It moves
packages to whatever the bucket currently offers, including ones a
committed profile file pins — the two planes are deliberately separate,
and `goop profile check` is what catches the drift:

```powershell
goop update                      # vscode 1.135.0 -> 1.136.0
goop profile check .\ide.goop    # exit 3: vscode is pinned to 1.135.0
goop profile sync  .\ide.goop    # put it back
```

If a version matters enough that an update must not move it,
`goop hold <name>` pins it on this machine and `goop update` skips it.

## Keeping everything updated together

goop plugs into [topgrade](https://github.com/topgrade-rs/topgrade) via
its `[commands]` table in `%APPDATA%\topgrade.toml`:

```toml
[commands]
"goop" = "goop update"
```

Check with `topgrade --dry-run` first, which prints what would run.

## How it works, briefly

Packages install into `<GOOP_HOME>\apps\<name>\<version>\`, with a
`current` junction pointing at the active one. That's what makes several
versions coexist and switching cheap.

Commands you type resolve through `<GOOP_HOME>\shims\` — hardlinks to one
small dispatcher binary, each paired with a text file naming its real
target. The dispatcher passes arguments through untouched, propagates the
exit code, forwards Ctrl-C, and handles `.exe`, `.bat`, `.cmd`, `.ps1`
and `.jar` targets. It's the piece that runs hundreds of times per build,
so it's deliberately tiny.

Manifests that ship PowerShell (`pre_install`, `post_install`,
`installer.script` — a good chunk of `extras` does) run unmodified: goop
provides the same helper functions Scoop does, and delegates to
PowerShell rather than reinterpreting anything. Zip and tar.gz are
unpacked natively in Go; `.7z`, MSI, InnoSetup and NSIS go to 7zip,
innounp or dark, which goop installs for you rather than assuming they're
already there.

[ARCHITECTURE.md](ARCHITECTURE.md) has the full story, including the
parts that were harder than expected.

## Building from source

```powershell
git clone https://github.com/TanguyBaudoin/goop.git
cd goop
.\scripts\build.ps1
go test ./...
```

`go build ./...` on its own won't work on a fresh clone: `cmd/goop`
embeds the compiled dispatcher, which is a build artifact and therefore
not in the repository. `scripts/build.ps1` builds it first. For the same
reason `go install github.com/TanguyBaudoin/goop/cmd/goop@latest` does
not work — install a release, or build from a checkout.

`.\scripts\install.ps1 -FromSource` installs what you just built.

[CONTRIBUTING.md](CONTRIBUTING.md) covers the rest, including one trap
worth knowing before you run the tests: `GOOP_HOME` alone does **not**
isolate them, because shortcuts always go to the real Start Menu, exactly
as Scoop does it.

## What's not there yet

**One maintainer.** The specification called this the project's critical
risk on day one and it is still true: one person, no second reviewer.
Everything else on this list is smaller.

Worth being plain about what that means for you, because it is the
question a package manager has to answer before anyone sensible adopts
it. **Nothing here traps you.** Packages are installed in Scoop's own
directory layout — `apps\<name>\<version>\` with a `current` junction —
not in some format only goop understands. Downloads sit in a plain cache
directory, and every file goop writes — profiles, captures, install
receipts — is plain JSON you can read. If goop goes quiet, your tools are
still on disk, still runnable, and Scoop can be pointed at the same tree. Requirement NR-07 exists so that trusting this project is
not a one-way door.

Being equally plain about the limit: goop records its own metadata
(`goop-install.json`) rather than Scoop's `install.json`, so Scoop would
know how to *run* those packages but not which bucket to update them
from. Handing a tree back is not a documented one-command procedure yet.

The release path holds no personal secret either — CI publishes with
GitHub's own token — so someone else could pick the project up without
needing anything only the current maintainer has.

If you want to help, widening the install harness below is the most
valuable thing anyone could contribute: it needs no knowledge of goop's
internals, just a manifest whose shape nothing in the set covers yet.

**The install harness is narrow.** Until today installation was verified
only by hand. There is now a harness that installs real packages into an
isolated root, checks the result and removes them again — covering every
extraction and hook mechanism goop has, and passing 8/8. But eight
packages is coverage by *shape*, not by breadth: a manifest combining
things nothing in the set touches could still break unnoticed. It runs
weekly rather than on every push, because it downloads from real upstream
URLs.

**No code signature.** The binary isn't Authenticode-signed. It doesn't
affect the install above — PowerShell downloads don't carry the Mark of
the Web that triggers SmartScreen — but a manual download from the
Releases page in a browser may warn, some antivirus heuristics are wary
of freshly built Go binaries, and locked-down environments using
AppLocker or WDAC will refuse it.

How releases are built, what you can verify without a signature, and
what one would and would not attest to: **[Code signing
policy](CODE_SIGNING.md)**. The binary now carries a Windows version
resource, so its product name and version show in the file properties
dialog and an AppLocker publisher rule can name them.

**No `checkver`/`autoupdate`.** Those generate new manifest versions and
are a bucket *maintainer's* tools; goop consumes buckets rather than
producing them, and `scoop create` is absent for the same reason. With
`virustotal` — which needs an API key and sends your data to a third
party, where goop verifies hashes instead — those are the only commands
of Scoop's 28 that goop does not have an answer for.

Full list with statuses in [REQUIREMENTS.md](REQUIREMENTS.md).

## Thanks

goop reads Scoop's manifests and would be pointless without them. The
real work is in the thousands of manifests the Scoop community maintains,
and in Scoop itself — this project reimplements the engine, not the
ecosystem.

## License

MIT. See [LICENSE](LICENSE).
