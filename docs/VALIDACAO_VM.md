# Arch Linux manual validation · BETA

**Status: BETA. This checklist is an optional manual validation exercise, not a release gate or proof of support for other distributions.**

The DarfinOS 1.0 core targets upstream Arch Linux x86_64 with pacman and systemd. Automated CI remains the required baseline for release candidates. This manual checklist is for maintainers who want to inspect installation and graphical behavior in an isolated VM.

Never run high-impact display-server, boot or package experiments on a primary machine. Use a disposable VM with a tested snapshot and a regular user account.

**Optional beta kit:** run `bash scripts/vm_homologation.sh` from the checkout as a regular user. It refuses root, asks for explicit disposable-VM confirmation, keeps Go tests offline, never invokes sudo or installs packages, records each check in `homologation-results/` (git-ignored), and exits nonzero if a check fails. It is an evidence helper, not proof that the manual checklist has passed.

## 1. Prepare a clean Arch VM

- [ ] Install current upstream Arch Linux in a disposable VM with snapshots enabled.
- [ ] Record Arch version, architecture, VM display mode, initial packages, enabled services and network configuration.
- [ ] Confirm a regular user with sudo and a stable network connection.
- [ ] Take a baseline snapshot and verify that it can be restored.
- [ ] Clone the exact DarfinOS commit under test.

## 2. Read-only checks

```bash
bash DarfinOSInstallScript.sh --preflight
python3 DarfinOSInstallScript-TUI.py --doctor
python3 DarfinOSInstallScript-TUI.py --check-modules
python3 DarfinOSInstallScript-TUI.py --plan --preset minimal
python3 DarfinOSInstallScript-TUI.py --local --dry-run
```

- [ ] Diagnostics complete without sudo or system changes.
- [ ] Minimal plan excludes high-impact optional components.
- [ ] Module states distinguish complete, partial, missing and unknown.

## 3. Minimal preset

- [ ] Review the exact pacman transaction before confirming.
- [ ] Apply the Minimal preset interactively inside the VM only.
- [ ] Inspect logs, installed packages, services and confirmation prompts.
- [ ] Repeat the same selection and verify completed stages use `STEP_ALREADY`.
- [ ] Test `--reinstall` and verify pacman still respects `--needed`.
- [ ] Exercise a controlled, non-destructive failure and inspect recovery messaging.

## 4. Optional graphical sessions

Restore the baseline snapshot before each high-impact experiment.

- [ ] Install XLibre/SonicDE from a TTY only after reviewing the package transaction.
- [ ] Boot, sign in, log out and reboot the VM.
- [ ] Check display geometry, network, audio, session startup and TTY switching.
- [ ] Install i3 as a separate session and verify SonicDE remains selectable.
- [ ] Test Retro/Xfce assets without overwriting existing user themes or settings.
- [ ] Restore the baseline snapshot and verify the original VM boots.

These checks do not certify every GPU, monitor, laptop or desktop configuration. Physical 720p, suspend, brightness, notification, tray and GTK/Qt/Flatpak checks remain in the separate [beta homologation track](BETA-HOMOLOGATION.md).

## 5. Evidence format

For any result worth retaining, record:

- Exact commit SHA and date.
- Upstream Arch image/version and VM software.
- VM resources and display geometry.
- Commands and selected preset.
- Full log with secrets and personal paths removed.
- Result: passed, failed, blocked or not tested.
- Snapshot restoration result.

Do not mark a test as passed from a plan, a container smoke test or a successful package build alone. Do not upload private signing keys, credentials or personal data.

[Beta homologation](BETA-HOMOLOGATION.md) · [Automated tests](TESTES.md) · [Release policy](LANCAMENTO.md)
