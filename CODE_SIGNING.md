# Code signing policy

This page states how goop releases are built and what a signature on
`goop.exe` does and does not tell you. It exists because a signature is
only worth what the process behind it is worth, and because free
code-signing programmes for open-source projects require the project to
publish exactly this.

**Current status: releases are not signed yet.** Everything below
describes the process a signature would attest to, and the integrity
checks you can make today without one. The section
[What a signature would add](#what-a-signature-would-add) is explicit
about which parts are in place and which are not.

## Who can release

One maintainer. That is the project's largest known weakness, it is
recorded as such in `REQUIREMENTS.md` (GOV-01 to GOV-03, and the bus
factor is listed there as the dominant remaining risk), and it is not
hidden here.

The release path holds no personal secret: CI publishes with GitHub's
own `GITHUB_TOKEN`. Nothing in the pipeline depends on a credential only
the current maintainer has.

## How a release is built

Every published binary is built by GitHub Actions from a tag in this
repository, never uploaded from a developer's machine.

The workflow is `.github/workflows/release.yml`, which runs on a `v*`
tag and, in this order:

1. builds with `scripts/build.ps1` — the same script contributors use,
   so a release binary is produced the one way that is tested
2. runs `go vet ./...` and `go test ./...`; a release that does not pass
   its own tests does not get published
3. verifies the built binary reports the version it was tagged with, and
   fails the release if it does not
4. computes the SHA-256 into `checksums.txt`
5. assembles the offline bundle
6. publishes

Both the workflow and the build script are in the repository and change
only through a commit, so the build is auditable from the tag alone.

## What you can verify today

Each release publishes `goop.exe`, `checksums.txt`, and an offline
bundle containing both.

```powershell
# the published checksum
Get-Content .\checksums.txt

# the file you actually downloaded
(Get-FileHash .\goop.exe -Algorithm SHA256).Hash.ToLower()
```

The binary also reports where it came from:

```powershell
goop version
# goop 0.11.0
# commit 73406d61a106
# built  2026-11-30T14:25:00Z
```

The commit is the one the tag points at, so you can read the exact
source a binary was built from. Since 0.12.0 the file also carries a
Windows version resource, so its product name and version appear in the
file properties dialog and can be named by an AppLocker or WDAC
publisher rule.

`goop self-update` verifies the published SHA-256 before replacing
anything, and refuses on a mismatch.

## What a signature would add

A signature would attest that a binary came from this project's release
pipeline and has not been altered since. It would not make the code
correct, reviewed by a second person, or safe to run — see
[Who can release](#who-can-release).

The practical gain is for locked-down environments: an AppLocker or WDAC
publisher rule can admit a signed publisher, where an unsigned binary
has to be allowed by hash and re-allowed on every release.

Against the usual requirements of a free signing programme:

| Requirement | State |
|---|---|
| OSI-approved licence, no commercial dual-licensing | MIT, see `LICENSE` |
| Actively maintained | yes |
| Already released in the form to be signed | yes, see Releases |
| Documented | `README.md`, `REQUIREMENTS.md`, `ARCHITECTURE.md` |
| Built from source by a verifiable automated build, CI config included | yes, see above |
| Artifact metadata (product name and version) enforced | yes, since 0.12.0 |
| A published code signing policy | this page |
| Multi-factor authentication on maintainer accounts | maintainer's responsibility, not verifiable from here |
| Every release approved manually before signing | would apply once signing is in place |

## Reporting a problem

Open an issue at <https://github.com/TanguyBaudoin/goop/issues>. If a
published binary does not match its checksum, say which release and
which hash you got — that is the one report worth sending before
anything else.
