# Beta homologation and platform compatibility

**Status: BETA / EXPERIMENTAL. This document is not a support promise.**

DarfinOS 1.1 is scoped to **Arch Linux (the upstream distribution)**. The core installer, presets, CI and release qualification target Arch Linux with systemd and pacman. Other distributions and Android/Termux integrations are kept outside the 1.1 support contract.

## What is supported by the 1.0 core

- Upstream Arch Linux, x86_64, using pacman and systemd.
- Read-only diagnostics, module inspection and plan generation.
- The eight Arch-oriented presets: `minimal`, `desktop`, `i3`, `retro`, `workstation`, `gaming`, `safe` and `full`.
- Automated Python/Bash tests, Go tests, package verification and disposable Arch container smoke tests.

A CI container is not a physical-machine or full graphical-installation certification. High-impact display-server, desktop replacement and privileged package operations remain explicitly opt-in and require a recovery plan.

## Separate beta compatibility track

These integrations may remain visible in the codebase, but they are **not supported platforms for DarfinOS 1.1**:

| Platform | Beta scope | Current policy |
| --- | --- | --- |
| CachyOS | Preserve native kernel, mirrors, repositories and update tools | Experimental; no compatibility guarantee |
| Omarchy | Preserve Hyprland, Wayland, repositories and native updater | Experimental; no compatibility guarantee |
| Other Arch derivatives | Detection and read-only diagnostics where possible | Best effort only |
| Artix / non-systemd init systems | OpenRC, runit, s6 and dinit detection | Not supported; research only |
| Android / Termux | Separate terminal-oriented backend and app builds | Separate beta project, not the Arch core |

Do not describe these platforms as officially supported, stable, certified or homologated. A successful build or unit test does not change that status.

## Beta homologation checklist

**Optional local kit:** run `bash scripts/vm_homologation.sh` from the checkout as a regular user. It requires explicit disposable-VM confirmation, refuses root, runs Go tests offline, performs only read-only diagnostics, stores logs under `homologation-results/` (git-ignored), and exits nonzero if any check fails. It does not install packages or call sudo.

Manual, virtual-desktop and hardware validation remains a separate beta activity:

- CachyOS and Omarchy disposable VMs, with native desktop/update components preserved.
- Artix disposable VMs for each init system, only if this research continues.
- Android ARM64 device and Termux:X11, independently of cross-compilation.
- Manual virtual X11/i3 Notebook CI via `beta-graphical-homologation.yml`; it is not a release gate.\n- Physical 720p i3 Notebook checks: scaling, brightness, suspend, notifications, tray and GTK/Qt/Flatpak consistency.
- Manual graphical login, reboot, snapshot restoration and recovery for experimental desktop presets.

Record the exact commit, image/VM, hardware, commands, logs and result before claiming a test passed. Keep credentials, private signing keys and personal data out of artifacts.

## Release policy

The 1.1 release pipeline qualifies the Arch core only. Beta platform tests do not block the Arch release, and their results must not be used to imply support for those platforms. Failures in the Arch core test matrix remain release blockers.

See [Arch validation checklist](VALIDACAO_VM.md), [distribution beta notes](DISTRIBUTIONS.md), [automated tests](TESTES.md) and [release policy](LANCAMENTO.md).
