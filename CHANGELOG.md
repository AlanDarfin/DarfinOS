## Unreleased

- Hardened the Python curses TUI: malformed profile validation, small-terminal guards with feedback, nonblocking PTY writes, bounded journal of protocol events, total fetch timeout and error classification, `--fetch` on every CLI flag, Termux preview from cached snapshots, cached fuzzy search, and a timeout on `bash -n`.\n
- Fixed Go installer prompt deadlock: structured `PROMPT_CONFIRM`/`PROMPT_CHOOSE` answers and sudo password keystrokes are now forwarded to the PTY, with choice validation and a visible sudo notice.
- Hardened PTY `Wait` (reap child before draining, force-close descriptors), opt-in sudo cancellation (SIGKILL escalation), usage audit script root resolution, restart binary trust check, and nil-map safety in the event reducer.

- Fixed Go control status: the shared read-only runner now allows the fixed `pacman -Qq`, `findmnt` and `xfconf-query` probes, so installed count and filesystem are reported instead of "indisponível".

- Indie catalog gained 16 generic terminal/control tools observed on the maintainer host (bat, eza, fd, fzf, zoxide, lazygit, yazi, jq, dive, lazydocker, btop, ncdu, starship, tmux, fastfetch, tldr). Entries are Arch-scoped, read-only and carry upstream links; no personal paths or user data were copied. Darsh diagnostics now report those tools as optional.

- Added `scripts/install-go-app.sh --parallel`: source checkouts can be installed as `darfinos-dev` without replacing an unrelated `darfinos` launcher. The installer preflights collisions before building and keeps parallel snapshot pointers separate.
- Indie, desktop/setup and repository catalogs/plans are Go-native from local JSON/tables/inventory; all read-only and Arch-scoped. Only the generic legacy catalog fallback still uses the Python bridge.

- Indie catalog is now read and validated in Go from `indie-catalog.json`; Arch-only, read-only plans with AUR/guide boundaries.

- `darfinos control status` and `control xfce-look` are now Go-native read-only reports/previews; no Python bridge for those dashboard routes.

- Workspace tool catalog and plan are Go-native read-only builders from the local tool registry; no Python bridge for that view.

- Native style previews now truncate at valid UTF-8 boundaries. Selective legacy restore catalogs expose only paths from the profile allowlist, and malformed/non-canonical file indices are rejected before planning.

- Readable report formatting now truncates long values at valid UTF-8 boundaries, preserving the byte budget and avoiding malformed terminal text.

- Native read-only `doctor`, `suite settings` and `performance list|plan` now dispatch before legacy backend discovery, so standalone Go installations no longer require the Python installer scripts for these commands.

- Hardened native system/settings reports: fixed read-only command allowlist, 5-second timeout, 6 KiB output cap, and regression tests for rejected commands and truncation.
- Report truncation now respects UTF-8 rune boundaries, preventing malformed text when the 6 KiB cap splits a multibyte character.

- Portable preview in the native installer panel and the legacy style-undo catalog are now built in Go from local manifests/profiles; no Python bridge for those read-only views.

- Dashboard routes for system overview and configuration now use the Go-native read-only builders, so `python3` is no longer required for those reports.

- SonicDE/Kvantum now has a pure-Go read-only preview wired into the native styles catalog (`preview` status); transactional apply remains unhomologated. Native appearance scope is Arch/systemd.

- Labs, auditoria de seleção, auditoria de uso, paleta por imagem e restauração seletiva de arquivos de tema são lidos/gerados em Go a partir do Bash local, sem bridge Python; todos os planos continuam somente leitura e exigem revisão.

### 1.0.0 release qualification

- Started the 1.0.0 release-candidate line (`1.0.0-rcN`). Candidates remain prereleases; the existing 0.1.0 stable installer and pinned artifacts are unchanged.
- DarfinOS 1.0 support is scoped to upstream Arch Linux only. Manual VM, graphical, physical-hardware and non-Arch platform homologation is kept in a separate beta track; it does not certify or promise support for CachyOS, Omarchy, Artix or Termux. The Arch automated test matrix remains the release gate.
- Native Go catalogs for packages, services, Labs, recommendations, performance and theme recovery now enforce the same upstream-Arch-only stable policy; derivative and Termux integrations remain isolated in beta tracks.
- Added `darfinos labs list` and `darfinos labs plan LAB...` as Go-native, Python-free, read-only CLI commands with shell completions.
- Ported the maintenance report, recommendations catalog/plan and recovery preview to pure Go with injected readers and offline tests; `darfinos maintenance`, `usage` and `snapshot` expose read-only native reports without a Python bridge.
- Added direct Go/Bubble Tea CLI commands for installation, status, maintenance, usage, snapshots, authenticated app updates and guarded Arch system upgrades. `update` and `upgrade` are intentionally separate.

- Added an automated Arch/systemd compatibility matrix for the eight portable presets, including rejection of distro-specific profiles on incompatible targets. Readiness now fails closed when init detection is missing or declared executable dependencies are absent.
- Ported the performance-profile catalog and package-resolution previews to Go/Bubble Tea; `darfinos performance list|plan` uses the native Go path on Arch; CachyOS remains a beta integration. Installation, GameMode execution and energy-profile changes remain gated or on the legacy path.
- Migrated compact i3, Terminal Gruvbox · Starship, i3 Notebook and Workstation 1995 appearance profiles to native Go rendering and the existing transactional suite engine: reviewed plans, atomic writes, private backups, hash verification, history and drift-aware undo. The full Fish/Fastfetch terminal preset and four appearance profiles remain available through the legacy backend until their renderers and transaction flows are ported.
- Started the native Go renderer for SonicDE · Kvantum: updates only managed `kdeglobals` and Kvantum selector keys, preserves unrelated settings, and copies the upstream KvDark SVG unchanged. It is not yet connected to the catalog or transactional applier.
- Hardened portable JSON import against duplicate keys inside nested distribution targets.
- Hardened the embedded Darsh terminal output filter against raw/UTF-8 C1 controls while preserving split UTF-8 text.

- Hardened Darsh `dweb` to reject non-HTTP(S), credential-bearing and oversized URLs before launching any browser; added Lynx/w3m to `dtools` diagnostics.
- Added the optional Browsh workspace launcher with strict HTTP(S)-only URL validation and fixed arguments; documented its Firefox dependency and AUR/manual install boundary.
- Added `darfinos update` as the concise authenticated app-update command; `update check` remains read-only. System package upgrades stay separate.
- Improved Darsh navigation helpers (`up`, `ll`, `la`, `lt`, `dweb`) with Eza and browser fallbacks; expanded tool diagnostics and shell completions.
- Documented the existing Chafa banner pipeline and ASCII fallback, plus update trust requirements and rollback behavior.

## 1.1.0-rc1 · release qualification (December 2026)

- Started the 1.1.0 release-candidate series. Candidates remain prereleases; the current stable baseline and pinned installer remain at v0.1.0.
- Added the optional beta VM homologation kit: disposable-VM confirmation, regular-user guard, offline Go tests, read-only checks, per-check logs, nonzero failure status and git-ignored evidence output. It does not install packages or call sudo.
- Ported the compact Termux presentation from the mobile beta branch: desktop banner suppressed on mobile, compact banner and navigation-only footer, with narrow-screen regression tests. This remains a beta UI path, not a stable Termux support claim.
- The authenticated preview updater now discovers semantic-version RC tags including v1.1.0-rcN. GitHub/Sigstore attestation verification and package SHA-256 validation remain mandatory.
- 1.1 stable publication remains gated on the independent Ed25519 key, trusted public-key provisioning, signed stable manifests and a separately reviewed installer/update path. Non-Arch, graphical, hardware and recovery homologation remain separate beta work.

# DarfinOS development history

**🇺🇸 English (default) · [🇧🇷 Português (Brasil)](CHANGELOG.pt-BR.md)**

DarfinOS is under continuous development. These notes describe changes implemented in source and reviewed by automated CI; they do not imply complete compatibility with every Arch system, desktop or hardware configuration.

## 0.1.1 in preparation · portable profiles (December 2026)

- Merged portable profile schema v2 (per-distro targets, init/package manager, required packages, services, prerequisites) and the test adaptation.
- New `internal/suite` complete read-only plan builder `PlanPortable` and CLI `darfinos native portable-plan PERFIL`: effective target selection, prerequisite checks, legible diff, profile revision and fixed native action IDs. Round-trip and nested duplicate-key rejection are tested.
- Automated P4 Arch/systemd compatibility matrix covers eight presets and rejects distro-specific profiles on incompatible targets; manual VM acceptance remains pending.
- Embedded Darsh terminal now filters raw and UTF-8 C1 controls while preserving split UTF-8 text and SGR colors. P3 transactional apply/review/recovery is implemented for the four native profiles; no privileged package installation is enabled.

## 0.1.1 in preparation · experimental sudo opt-in (December 2026)

- Added an explicit, disabled-by-default privileged route: `DARFINOS_ALLOW_SUDO=1 darfinos packages sudo-plan|sudo-apply install|upgrade|remove ...`.
- Exact argv preview, typed `EXECUTAR` confirmation, fixed pacman commands without `-y`/`--noconfirm`, 15-minute deadline and Ctrl+C protection. Passwords stay in the native sudo prompt on a PTY; Go never reads them.
- Risk disclosure added to CLI help, `docs/SEGURANCA.md` (EN/PT), `docs/transactions.md` and the roadmap. The libalpm/Polkit labs remain experimental; no VM homologation is claimed.

## 0.1.1 in preparation · controlled workspace writes (December 2026)

- `internal/workspace` gained validated note previews and writes: allowlisted directories under HOME, no symlinks, no overwrite, 16 KiB limit and `0600` permissions. CLI requires `--apply`; Git remains read-only. Roadmap W5 complete.

## 0.1.1 in preparation · embedded Darsh (December 2026)

- Darsh now has a real embedded terminal in the Go UI (route `darsh-embedded` and key **S** on the Darsh status screen), reusing the Go PTY layer with private history and isolated environment.
- PTY sessions forward terminal size; launcher install/uninstall and optional FZF/Zoxide fallback already covered by the existing PTY laboratory. Roadmap W1/W2/W4 complete.

## 0.1.1 in preparation · Go executor (December 2026)

- The Go module preview can now execute the reviewed legacy plan on a Go-owned PTY: **X** arms execution after the full review, **Enter** confirms, Ctrl+C signals the whole process group. No curses handoff and no continuous `tea.ExecProcess`.
- The live monitor renders `STEP_*`, `PKG:*` and prompt events from the dedicated FD; roadmap G1/G3 are complete.

## 0.1.1 in preparation · Go PTY layer (December 2026)

- Added `internal/install/pty.go`: Linux PTY session with a dedicated event FD, process-group signals, terminal echo and a sudo-password detector that never reads passwords from the event stream.
- Go test helper process verifies event ordering, prompt detection, stdin echo and exit; roadmap G2 marked done.

## 0.1.1 in preparation · Go event contract (December 2026)

- New `go-app/internal/install` package: versioned parser and reducer for the Bash protocol (`STEP_*`, `PKG:*`, `PROMPT_*`), preserving `STEP_ALREADY` and ignoring malformed lines.
- The Go run monitor now renders live contract events alongside legacy journal replay; unknown lines cannot change state.
- Closed the latent `darfinos_go_bridge.py apply → stream_install_v4` route; no normal Go path can open the old curses installer.
- Roadmap G3/G4 marked done, G1 partial; PTY layer (G2) remains the next step.

## 0.1.1 in preparation · consolidation (December 2026)

- Added a single execution plan, [ROADMAP-0.1.1](docs/ROADMAP-0.1.1.md), with verifiable acceptance criteria, dependencies between stages and an explicit rule: no privileged package operations in 0.1.1.
- Fixed the last offline failure: the Flatpak/Rofi test now uses temporary local icon themes instead of copying the host's Papirus set.
- Corrected stage/preset counts across README, documentation index, testing and TUI guides (65 stages, 11 presets, 29 Labs) and completed the built-in preset tables.
- Added Portuguese guides for distributions, OpenMono, Termux and the 0.1.1 roadmap; linked all new guides from both documentation indexes.
- Reconciled stale documentation: native parity matrix marked as historical, Go app and December audit point to the current roadmap, and the X11 smoke note no longer claims a failure that CI has already fixed (real 720p hardware validation remains pending).

## DarfinOS Suite 0.1.0 (December 2026)

- Native Go/Bubble Tea suite with opt-in Darsh, workspace navigation/search, read-only Git and Obsidian discovery.
- Native compact i3 preset; X11 readiness and strict cursor/geometry diagnostics.
- Native pacman preview, signed-fixture DF4 laboratory and typed diagnostics; experimental system helper 0.2.0 with separate Polkit capability and review actions.
- No host package commit, stable update channel or automatic helper installation. Manual homologation reported successful by the maintainer; independent logs not supplied.

## DarfinOS App · Go preview (December 2026)

- Persistent Bubble Tea frontend, searchable module and Indie catalogs, native desktop and Termux profiles.
- Adaptive recommendations inspired by LinuxToys and CachyOS, five UI themes, compact navigation and reviewed performance profiles.
- Signed-update infrastructure, rollback, four cross-compiled binaries, local PKGBUILD and shell completion.
- Official signing key, signed publication and real Android testing remain pending. Classic frontend remains available.

## In development · Local customization and multidistro integration (December 2026)

- Merge the local TUI V5.3 organization, usage audit, discovery commands and Gruvbox Dark workshop with distribution policies for Arch, CachyOS, Omarchy and Termux.
- OpenMono/OpenMono Nerd installation, conservative module detection and verification of Fontconfig defaults.
- Preserve Pyroclear with a native clear fallback, Gruvbox Rainbow, interactive-only Fastfetch and optional OpenCode/Ollama installation without automatic model downloads or service activation.
- Update offline test expectations and provide a replacement Gruvbox Starship template. Full graphical validation and unsubmitted local files remain outstanding.

## In development · i3 Notebook desktop (November 2026)

- Refined graphite/gold Notebook theme inspired by iamabhas’s dotfiles, with focused workspace highlighting, consistent window borders, Rofi, Dunst and a branded wallpaper.
- Notebook Labs installs the official Bibata Modern Ice v2.0.7 cursor with a pinned checksum and preserves existing user themes; cursor reload updates the profile’s own XSETTINGS provider.
- Wallpaper selection includes restoring the DarfinOS default. Confirmed 720p uses a 1:1 pixel scale, restores the previous transform on rejection/timeout, and explains unsupported internal panels.

## In development · English website and development releases (November 2026)

- English is the default language for the website, README and core documentation, with full Portuguese routes, documents and a persistent manual language selector.
- The website detects Portuguese browser preferences and serves dedicated `/pt-br/` pages with localized navigation and metadata.
- The new Downloads page always provides a main-branch ZIP instead of an empty releases link, and lists actual available GitHub prerelease artifacts when published.
- GitHub Actions can publish SHA-256 checked prerelease candidates only after the offline Python/Bash suite and Arch smoke pass for the exact same commit. **No stable release or ISO is implied.**

## In development · Module checks and Chicago95 (November 2026)

- Read-only `--check-modules` reports complete, partial, missing and unknown modules before installation.
- Only verified complete stages are skipped; `STEP_ALREADY` and `ALREADY` are recognized by TUI history and resume logic.
- `--reinstall` on Bash and the X key in TUI re-execute selected stages without bypassing confirmation or pacman `--needed`.
- Optional Xfce session, Chicago95 GTK/icon assets copied with safeguards, and the `retro` preset.
- 41 stages, six presets and 13 independent Labs projects.

## In development · DarfinOS Labs and i3 (November 2026)

- An upstream-linked catalog of 13 independent projects with risk levels and optional installation modes, accessible via `--labs`, `--lab-info` and TUI key L.
- i3 X11 WM as a separate desktop option alongside SonicDE/XLibre.
- Individually confirmed AUR modules for NsCDE, JuNest, Decman and Metapac, without automatically running their system management commands.
- Documentation-only research into Conty, nix-portable, Trinity, yserver, xomposite, Wayback and Booster.

## In development · Control Center and safe installation (November 2026)

- Module dependencies, package audit previews, status/maintenance diagnostics, a persistent run journal and safe recovery selection.
- JSON profiles with import/export and diff.
- Allowlisted HOME configuration archives with SHA-256 integrity, preview-before-restore and confirmation on overwrite.
- Installer now requires explicit `--only`, `--skip` or `--all` instead of executing everything by default.
- Arch container smoke tests, Python/Bash offline tests and a manual candidate packaging workflow.
- Important limitations and a graphical VM validation checklist documented separately.

## Background

The project started as a personal Arch Linux post-install customization collection, evolving into a modular installer and terminal interface. The design includes optional SonicDE and XLibre, maintenance utilities, gaming tools and integrations with independent open-source projects.

[Documentation](docs/README.md) · [Testing](docs/TESTES.md) · [Download and release policy](docs/LANCAMENTO.md)

- Adicionado o CLI nativo Go `darfinos services list|plan`, conclusões de shell, inspeção focada em um único serviço e bloqueios explícitos de somente leitura/Arch upstream. Nenhuma ação sobre serviços é executada.

- Native Go maintenance inventory and non-executable review plan, fixed probes with timeouts/output caps, and explicit blocking outside upstream Arch Linux.
