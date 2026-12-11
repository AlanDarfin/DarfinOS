# Security, risk levels and recovery

**🇺🇸 English (default) · [🇧🇷 Português (Brasil)](pt-BR/SEGURANCA.md)**

DarfinOS is a post-install configuration tool. Selected stages can modify packages, repositories, services and the desktop stack, so **review the exact source and make a backup before using it**.

## Before installation

1. Keep a tested backup of important files and an independent way to recover your system.
2. Start with `python3 DarfinOSInstallScript-TUI.py --doctor`, `--check-modules` and `--plan --preset minimal`; those do not install packages.
3. Run the main installer as a **regular user with sudo**, not as root.
4. Use a TTY and a disposable VM when changing SonicDE, XLibre, a display manager or low-level boot components.
5. Do not run the broad `--all` or `full` selections without inspecting the high-risk Bedrock and cleanup stages.

## Installation controls

- The Bash installer refuses to install anything if no `--only`, `--skip` or `--all` selection is supplied.
- Pacman uses `--needed`; potentially destructive transactions still require review.
- `--check-modules` uses read-only package and HOME-file checks. It skips only verified complete stages. Partial and unknown stages are not falsely marked complete.
- `--reinstall` re-executes a stage but does not disable overwrite protection or confirmation.
- Advanced Labs stages require explicit selection and individual confirmation. They reject unattended `-y`.
- Chicago95 downloads selected files from [grassmunk/Chicago95](https://github.com/grassmunk/Chicago95) and copies themes, icons, cursors and fonts to HOME after confirmation. It does not execute the project's remote `installer.py`, overwrite existing folders or activate a new session.

## Experimental sudo opt-in (not the default)

The Go app has an **experimental** privileged route that is **disabled by default**. It only becomes available when the user sets `DARFINOS_ALLOW_SUDO=1`. It is separate from the libalpm/Polkit transaction labs; those remain preview-only and no password is ever captured by DarfinOS.

```bash
DARFINOS_ALLOW_SUDO=1 darfinos packages sudo-plan install git curl
DARFINOS_ALLOW_SUDO=1 darfinos packages sudo-apply install git curl
```

`sudo-plan` only prints the exact argv, the risk list and the recovery note. `sudo-apply` prints the same information and requires the user to type `EXECUTAR` before anything runs. Authentication happens in the **native sudo prompt** on the terminal; the app never reads, logs or forwards a password. Commands are fixed (`sudo pacman -S --needed …`, `sudo pacman -Syu`, `sudo pacman -R …`), validated against package-name patterns, and never include `-y`, `--noconfirm`, `--nodeps`, `--force` or recursive removal. A 15-minute deadline and Ctrl+C protection are applied.

**Risks you accept when using this route:**

- `sudo` runs as root. A wrong target, a broken mirror or an interrupted download can leave the package database inconsistent.
- Pacman may install, replace or remove more packages than expected while resolving dependencies. Removal here is deliberately non-cascading, but provider changes still happen.
- There is **no automatic rollback**. A failed or interrupted transaction may need manual recovery; only a filesystem snapshot gives a reliable undo.
- Third-party repositories and AUR packages execute code with root privileges during install scripts. Inspect them.
- This route is **not homologated on real VMs** and is not covered by the stable-channel guarantee. Do not use it on a primary machine without tested recovery.

If you do not explicitly opt in, every package command remains read-only preview, as before.

## Backups are limited

The Control Center's ZIP backup contains a specifically allowlisted subset of user configuration under HOME. It can contain sensitive personal data. The restore preview does **not** change files until explicit apply; overwrite requires an extra choice.

This feature cannot restore packages, `/etc`, arbitrary HOME files, service state, XLibre, Bedrock or the bootloader. A full-system rollback requires your own filesystem snapshot or backup strategy.

## External projects

AUR PKGBUILDs and upstream binaries can change independently of DarfinOS. Inspect sources and dependencies. Do not execute destructive declarative synchronization with Decman or Metapac without a reviewed plan.

yserver, Xomposite, Wayback, Trinity and Booster have opt-in installer stages. They do not switch the active desktop, default X server or boot entry. Trinity verifies the full upstream fingerprint before trusting its repository.

**Stable 1.0 support scope:** upstream Arch Linux x86_64 only. The release gate is the Python/Bash suite, Go tests, package/checksum verification, Arch smoke and native safety workflows passing on the exact release commit. Graphical VM, physical-hardware, recovery and non-Arch/Termux homologation remain a separate beta track; they are not claimed as complete and do not imply stable support for those platforms. DarfinOS is not an ISO. A stable 1.0 release is still blocked until the independent Ed25519 update-signing key and trusted public-key provisioning are ready, the stable manifest/package is signed and verified, and the pinned installer is separately reviewed and updated. Until then, 1.0 builds remain prereleases and `install-suite.sh` remains pinned to stable v0.1.0. High-impact operations remain experimental and opt-in.

[Module checks](MODULOS.md) · [Labs](LABS.md) · [VM checklist](VALIDACAO_VM.md)
