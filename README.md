<div align="center">

# ⚡ DarfinOS

### A Linux distribution with opinions that aren't yours.

**Your Arch, my rules.**

**🇺🇸 English (default) · [🇧🇷 Português (Brasil)](README.pt-BR.md)**

![Arch Linux](https://img.shields.io/badge/BASE-Arch_Linux-FFCB2E?style=for-the-badge&labelColor=171717&logo=archlinux&logoColor=white)
![SonicDE](https://img.shields.io/badge/DESKTOP-SonicDE-FFCB2E?style=for-the-badge&labelColor=171717)
![XLibre](https://img.shields.io/badge/DISPLAY-XLibre-FFCB2E?style=for-the-badge&labelColor=171717)
![Bash + Python](https://img.shields.io/badge/TOOLS-Bash_%2B_Python-FFCB2E?style=for-the-badge&labelColor=171717)

**[🌐 Website](https://darfinos.vercel.app/) · [⚡ Control Center](https://darfinos.vercel.app/controle/) · [📖 Documentation](docs/README.md) · [⬇️ Downloads](https://darfinos.vercel.app/downloads/) · [🧪 CI](https://github.com/AlanDarfin/DarfinOS/actions)**

</div>

---

## DarfinOS Suite (Go)

The new persistent terminal app uses Go + Bubble Tea and the existing Python/Bash backend. It offers searchable modules, the Indie catalog, desktop profiles, adaptive recommendations, themes and compact Termux navigation. The current stable baseline remains 0.1.0. The project is now preparing the 1.1.0-rcN line; no stable 1.1.0 is claimed. Native package execution on the host remains experimental and gated.

```bash
git clone https://github.com/AlanDarfin/DarfinOS.git
cd DarfinOS
# Review the checkout before running:
bash scripts/install-go-app.sh
darfinos

# To keep an existing "darfinos" command untouched:
# bash scripts/install-go-app.sh --parallel
# darfinos-dev
```

The source installer requires Go 1.24+, Git, Bash, tar and Python 3. The official packaged app targets Arch Linux x86_64 and carries GitHub/Sigstore provenance on main. Linux ARM64 and Android builds are isolated in a manually triggered beta workflow; they are not 1.1 support targets. The separate stable Ed25519 key is not provisioned. Do not treat unsigned CI builds as official updates. The classic Python frontend remains supported.

The Go interface uses optional Chafa with an internal ASCII fallback. Workspace includes Browsh as an optional Firefox-backed terminal browser (manual/AUR installation), and Darsh adds navigation helpers plus `dweb`. Update only the app with `darfinos update`, or inspect first with `darfinos update check`; the authenticated updater does not update system packages. System package upgrades are separate: `darfinos upgrade` previews the Arch transaction, while `DARFINOS_ALLOW_SUDO=1 darfinos upgrade --apply` remains experimental and requires typed confirmation. See the [Go CLI reference](docs/CLI.md).

See [app commands, recommendations, packaging and recovery](docs/go-app.md), [native parity](docs/native-parity.md) and [experimental system helper homologation](docs/system-helper-homologation.md). Darsh and workspace now run natively; package operations on the host remain preview-only. The optional helper is not installed by the normal installer. Portable profiles use schema v2 with per-distribution prerequisites: `darfinos native portable-list` and `darfinos native portable-plan PROFILE` show the catalog and a read-only plan. Three native profiles support reviewed apply/undo of managed files; the other eleven remain preview-only. Portable plans never install packages or enable services. The embedded Darsh terminal filters hostile terminal controls while preserving UTF-8 text and SGR colors.

### Install or replace the user-local DarfinOS app

```bash
curl -fsSL https://raw.githubusercontent.com/AlanDarfin/DarfinOS/main/install-suite.sh | bash
```

Launch with `darfinos` (or `~/.local/bin/darfinos`). The installer downloads the pinned 0.1.0 binary, verifies size and SHA-256, reuses an identical existing Suite, and backs up the previous user-local launcher as `darfinos.before-suite`. Pass `bash -s -- --parallel` instead of `bash` to keep a separate `darfinos-suite`, or `bash -s -- --rollback` to restore the previous launcher. No Go, sudo, package uninstall or shell changes; Bash, curl and Python 3 required. System-installed commands are not removed; PATH precedence may require the direct path. Explicit host-changing actions are not sandboxed.

## What is DarfinOS?

DarfinOS is my opinionated **Arch Linux post-installation and customization toolkit**. It is not a new Linux distribution, ISO or replacement for Arch. It combines modular installation scripts, a terminal interface and optional integrations into one reproducible, inspectable setup.

Think of it as a very personal collection of Linux preferences. My Arch, my ideas, my rules. The installer asks which modules to run instead of assuming you want everything installed. The original technologies are independent projects, and each deserves proper credit.

DarfinOS is still in development. Automated tests cover Python/Bash behavior and a safe Arch container, but full manual graphical installation, reboot and recovery have not been independently verified. These checks remain beta and are not a support claim. The Ed25519 update channel remains unprovisioned.

## Language / Idioma

**English is the default documentation language.** Read the complete original [Brazilian Portuguese README](README.pt-BR.md) or the [Portuguese documentation index](docs/pt-BR/README.md).

GitHub Markdown cannot detect a reader's browser locale or automatically render a different README. The [website](https://darfinos.vercel.app/) does detect Portuguese browser language and offers a manual EN/PT-BR switch.

## What you can customize

DarfinOS currently describes **65 modular stages**, **eleven presets**, and **29 Labs entries** (28 upstream projects and the i3 Notebook bundle).

| Area | Modules and examples |
| --- | --- |
| System and repositories | pacman configuration, mirrors, **CachyOS (beta)**, XLibre, SonicDE, Chaotic-AUR, system upgrades |
| Desktop and window managers | SonicDE, XLibre, alternative i3 and Xfce sessions, Bluetooth and extras |
| Core and developer tools | Base, yay/paru, fonts, hardware, shells, Git, compilers, language package managers |
| Network and services | ZeroTier, Hamachi, Syncthing, Docker/Podman |
| Applications and games | Flatpak, selected desktop apps, browser, Steam, Wine, GameMode and MangoHud |
| Maintenance | Topgrade, Arch-Update/tray, service timers, firewall, cleanup and optional advanced steps |
| DarfinOS Labs | 29 entries with optional installer stages and original project links |

Features are conditional. A module is not guaranteed to install every named program on all hardware or configurations.

> **Experimental sudo opt-in:** the Go app can execute real `sudo pacman` commands only when `DARFINOS_ALLOW_SUDO=1` is set and the user types `EXECUTAR`. There is no automatic rollback and no VM homologation. Read [security and recovery](docs/SEGURANCA.md#experimental-sudo-opt-in-not-the-default) before enabling it. Without the opt-in, package operations remain read-only previews.

### My desktop choices

- [SonicDE](https://sonicde.org/) is a KDE-derived desktop focused on X11, used as a primary design reference.
- [XLibre](https://xlibre.net/) continues the X11 server family and can require high-impact package replacements.
- [i3](https://i3wm.org/) is an optional keyboard-driven X11 tiling window manager.
- [Xfce](https://www.xfce.org/) and [Chicago95](https://github.com/grassmunk/Chicago95) power the optional Retro preset. The installer copies themes, icons, cursors and fonts to the user's HOME but does not apply the theme automatically.
- [Bedrock Linux](https://bedrocklinux.org/) is an advanced, high-risk beta experiment outside the Arch 1.1 core, not a normal prerequisite.

These projects are independent and are not owned, maintained or endorsed by DarfinOS.

## Getting started

**Requirements:** upstream Arch Linux x86_64 with pacman and systemd, a regular user account with `sudo`, and Python 3 (including `curses`) for the text UI. CachyOS, Omarchy, other derivatives and Termux are separate beta integrations; see [beta homologation](docs/BETA-HOMOLOGATION.md). Review the source before running it.

```bash
git clone https://github.com/AlanDarfin/DarfinOS.git
cd DarfinOS

# Read-only structure and system checks
python3 DarfinOSInstallScript-TUI.py --doctor
bash DarfinOSInstallScript.sh --preflight

# Launch the local terminal interface
python3 DarfinOSInstallScript-TUI.py --local
```

Opening the TUI **does not immediately install anything**. Choose a preset or select modules, inspect dependencies and review the plan. Use a TTY and a recovery route for display-server changes.

### Inspect, plan and skip installed modules

```bash
# List every stage
bash DarfinOSInstallScript.sh --list

# Show conservative module status, no sudo
bash DarfinOSInstallScript.sh --check-modules
python3 DarfinOSInstallScript-TUI.py --check-modules

# Explore a selection without installing it
python3 DarfinOSInstallScript-TUI.py --plan --preset minimal
python3 DarfinOSInstallScript-TUI.py --plan --preset i3
python3 DarfinOSInstallScript-TUI.py --plan --preset retro

# Audit some expected packages (not a full proof of installation)
python3 DarfinOSInstallScript-TUI.py --audit --preset gaming
```

The module checker reports **installed**, **partial**, **missing** or **unknown**. Only stages with sufficient proof of completion are skipped automatically. A single SonicDE or Docker package does not prove all its services are configured.

In the TUI, press **I** to inspect again and **X** to toggle explicit re-execution. On the CLI, use `--reinstall`:

```bash
# Install only i3, if not already complete
bash DarfinOSInstallScript.sh --only i3

# Rerun the stage even if its module check says installed
bash DarfinOSInstallScript.sh --only i3 --reinstall
```

The installer **requires** an explicit `--only`, `--skip` or `--all`. Running Bash with no selection shows help and exits instead of installing everything. `--all` includes risky conventional modules such as Bedrock, but intentionally excludes Labs stages. Reinstalling does not disable `pacman --needed` or overwrite safeguards.

See [module verification details](docs/MODULOS.md) and the [TUI guide](docs/TUI_V5.md).

### Eleven built-in presets

| Preset | Purpose |
| --- | --- |
| `termux` | **Beta, separate track:** Android/Termux terminal setup (no sudo, pacman or desktop) |
| `cachyos` | **Beta, not in 1.0 core:** CachyOS complements; preserves native mirrors, kernel and desktop |
| `omarchy` | **Beta, not in 1.0 core:** Omarchy/Hyprland complements without replacing its stack |
| `minimal` | Foundation and essential tooling |
| `desktop` | SonicDE and XLibre desktop |
| `i3` | Alternative i3 + XLibre session without SonicDE |
| `retro` | Xfce plus optional Chicago95 themes, icons, cursors and fonts |
| `workstation` | Window Maker X11 and chezmoi for the optional Workstation 1995 style |
| `gaming` | Desktop and gaming utilities |
| `safe` | Conservative selection without high-impact or warning stages |
| `full` | All conventional stages, including potentially destructive ones, excluding opt-in Labs stages |

Use `python3 DarfinOSInstallScript-TUI.py --list-presets` to list them or `--compare-presets minimal gaming` to inspect the difference.

The [i3 Notebook profile](docs/CUSTOMIZATION.md#i3-notebook-720p) adds a 720p Powerline bar with audio sliders, network and Bluetooth controls, a calendar, and themed Fastfetch without changing Compact i3.

**Papirus Yellow** is the default icon theme in the desktop, i3 and gaming presets. For an existing install, run `bash DarfinOSInstallScript.sh --only icons` as your regular user and sign in again. It uses Papirus's official yellow folders without modifying the Arch package or changing application palettes.

### DarfinOS Labs

Labs catalogs 28 upstream projects and the i3 Notebook bundle. Bash `--labs` and TUI `--labs` only list them. The **L** key opens the catalog in the terminal UI. All 29 entries can be installed. The advanced Labs stages require confirmation and reject `-y`. Trinity installs the signed repository and `tde-meta` without switching your login manager.

Full descriptions, integration limits and **original upstream links**: [DarfinOS Labs](docs/LABS.md) and the [Labs website](https://darfinos.vercel.app/labs/).

### Profiles, backups and maintenance

Press **W** in the TUI for the Theme Workshop, including the SonicDE + Kvantum style. [Preview, apply and undo profiles](docs/CUSTOMIZATION.md).

The Control Center can export/import/diff JSON profiles, inspect local maintenance infrastructure and back up an allowlisted set of configuration files inside HOME. This **is not a full-system snapshot**. It cannot restore pacman packages, `/etc`, display-manager settings or boot state.

```bash
python3 darfinos_control.py maintenance --json
python3 darfinos_control.py backup ~/darfinos-config.zip
python3 darfinos_control.py restore ~/darfinos-config.zip
```

The restore command above is a read-only preview until `--apply` is explicitly passed.

## Downloads and versioned releases

- **[Download current main source ZIP](https://github.com/AlanDarfin/DarfinOS/archive/refs/heads/main.zip)**: always points to the current development source, not a stable release.
- **[Development candidates (GitHub prereleases)](https://github.com/AlanDarfin/DarfinOS/releases)**: versioned `.tar.gz` archives with SHA-256 checksums. They are generated only after the offline tests and Arch container smoke pass on the same commit.
- **[Downloads and status on the website](https://darfinos.vercel.app/downloads/)**: distinguishes the source ZIP, prerelease packages and missing stable validation.

The release workflow never marks a candidate as stable or supplies an ISO. The 1.0 release qualifies the Arch core through automated Arch CI; manual VM, physical-hardware and non-Arch homologation remain beta and separate. See [beta homologation](docs/BETA-HOMOLOGATION.md).

## Documentation

- [English documentation index](docs/README.md)
- [Module verification and reinstallation](docs/MODULOS.md)
- [TUI / Control Center](docs/TUI_V5.md)
- [Profiles and presets](docs/MANIFESTO_PRESETS.md)
- [Labs and upstream credits](docs/LABS.md)
- [Security and recovery](docs/SEGURANCA.md)
- [Arch manual validation (beta)](docs/VALIDACAO_VM.md)
- [Beta homologation and platform compatibility](docs/BETA-HOMOLOGATION.md)
- [Testing and quality](docs/TESTES.md)
- [Português do Brasil](docs/pt-BR/README.md)

## Contributing and support

DarfinOS is community-visible, personal in design and openly documented. Issues and pull requests are welcome for improvements, documentation translations, safety checks, UI issues and upstream integration corrections.

See [CONTRIBUTING.md](CONTRIBUTING.md), [issues](https://github.com/AlanDarfin/DarfinOS/issues) and the [website](https://darfinos.vercel.app/).

---

*Your Arch, my rules. The decision to run each command is still yours.*

### Quick start with curl

```bash
curl -fsSL https://raw.githubusercontent.com/AlanDarfin/DarfinOS/main/install.sh | bash
curl -fsSL https://raw.githubusercontent.com/AlanDarfin/DarfinOS/main/install.sh | bash -s -- --bash --distribution
# Beta integrations only; not part of the Arch 1.0 support scope
# Beta integrations only; not part of the Arch 1.0 support scope
curl -fsSL https://raw.githubusercontent.com/AlanDarfin/DarfinOS/main/install.sh | bash -s -- --preset cachyos
curl -fsSL https://raw.githubusercontent.com/AlanDarfin/DarfinOS/main/install.sh | bash -s -- --preset omarchy
```

The bootstrap downloads the complete development snapshot to a temporary directory and opens the TUI (or forwards `--bash` options). No automatic package installation. Review the [bootstrap source](https://raw.githubusercontent.com/AlanDarfin/DarfinOS/main/install.sh) before piping it to Bash. For an inspectable alternative, download with `curl -fsSLo install.sh https://raw.githubusercontent.com/AlanDarfin/DarfinOS/main/install.sh`, read the file, then run `bash install.sh`. `--ref FULL_COMMIT_SHA` pins the source snapshot; the main branch remains development code, not a stable release. See [distribution compatibility](docs/DISTRIBUTIONS.md).

### Termux (Android) · beta · beta

Beta terminal-only integration, outside the Arch 1.0 support scope; see [Termux guide](docs/TERMUX.md). Run `pkg install curl tar python` and use the curl bootstrap with `--preset termux`. No sudo, pacman or desktop.
