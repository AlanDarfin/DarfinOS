# Versioning, downloads and development releases

**🇺🇸 English (default) · [🇧🇷 Português (Brasil)](pt-BR/LANCAMENTO.md)**

DarfinOS is not a standalone Linux distribution or ISO. GitHub's Releases page used to be empty because the manual candidate workflow only uploaded temporary **Actions artifacts**, not repository releases.

## Download options

1. **[Current main source ZIP](https://github.com/AlanDarfin/DarfinOS/archive/refs/heads/main.zip):** always available, automatically reflects the current code. This is **not** a versioned stable release.
2. **[GitHub development prereleases](https://github.com/AlanDarfin/DarfinOS/releases):** tagged `v1.0.0-rcN` packages with SHA-256 checksum files, produced after both the offline test matrix and Arch smoke pass on the same commit.
3. **[Bilingual downloads page](https://darfinos.vercel.app/downloads/):** surfaces the main ZIP immediately and shows the latest suitable prerelease asset if GitHub's public releases API has one. When the release API is empty or unavailable, the page says so rather than pretending a package exists.

## Automatic prerelease pipeline

The `.github/workflows/publish-development.yml` workflow is triggered when the Arch smoke workflow completes on a push to `main`. It checks that:

- The triggering Arch run succeeded on `main`.
- The independent Python/Bash test workflow also succeeded for the **exact same commit SHA** (with a bounded retry for races).
- The Bash/Python files still pass local syntax and Doctor checks.
- `scripts/package_release.sh` generated a versioned `.tar.gz` using `git archive`, with a matching `.sha256` that verifies successfully.

Only then does it create a GitHub **prerelease**, attaching the source package, checksum and the official Arch Linux x86_64 app package with provenance, with a clear development warning. ARM64 and Android binary experiments are not attached to the 1.0 release; they use the manually triggered beta workflow. The pipeline now targets `1.0.0-rcN`; it never marks a candidate as stable, promotes it to Latest stable, or claims to be an ISO. The pinned `install-suite.sh` remains on stable `v0.1.0` until a separately reviewed stable installer update is ready.

The versioned tag uses the workflow's `1.0.0-rcN` sequence. The existing `v0.1.0` release remains the current stable baseline while 1.0.0 is qualified. If publishing is blocked by GitHub repository permissions or network/API errors, inspect the workflow logs; the website source ZIP remains available.

## Manual candidate (no publication)

The existing `release-candidate.yml` workflow supports manual packaging for review without creating any GitHub release. Its artifacts expire; they are not permanent download links.

## Stability policy

The 1.0 stable support scope is upstream Arch Linux only. Its release gate is the automated Python/Bash suite, Go tests, package/checksum verification and the Arch CI smoke on the exact release commit. Manual VM, graphical, physical-hardware, recovery and non-Arch/Termux homologation is a separate **beta** track; it is optional for the Arch core release and must never be presented as completed unless evidence is recorded. High-impact modules remain experimental and opt-in regardless of the release status.

**The 1.0 stable release is not ready yet.** The independent Ed25519 stable update key and trusted public-key provisioning are not available. A stable manifest/package must be signed and verified, the versioned `install-suite.sh` must receive a separately reviewed update from its current v0.1.0 pin, and the rollback/update path must be checked before publishing a non-prerelease 1.0.0. Until that gate is satisfied, only `1.0.0-rcN` prereleases are valid.

[Downloads](https://darfinos.vercel.app/downloads/) · [Security](SEGURANCA.md) · [Documentation index](README.md)
