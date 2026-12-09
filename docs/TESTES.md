# Tests, CI and reliability

**🇺🇸 English (default) · [🇧🇷 Português (Brasil)](pt-BR/TESTES.md)**

DarfinOS 1.0's supported platform is upstream Arch Linux x86_64 with systemd and pacman. Automated tests validate the installer structure, read-only commands, optional Labs metadata, conservative package detection, interactive confirmation protocol, module skip logic and terminal-run records. They deliberately do not change the host operating system. CachyOS, Omarchy, other derivatives, Artix and Termux remain separate beta work.

## Local validation

```bash
bash -n DarfinOSInstallScript.sh
python3 -m py_compile DarfinOSInstallScript-TUI.py darfinos_control.py
python3 -m unittest discover -s tests -v
python3 DarfinOSInstallScript-TUI.py --doctor
bash DarfinOSInstallScript.sh --list
```

## GitHub Actions

- **DarfinOS · Testes:** Python 3.10, 3.12, 3.13 and 3.14 offline test matrix; Bash syntax; ShellCheck report and checksum/packaging checks.
- **DarfinOS · Arch CI smoke (container):** safe checks inside an ephemeral `archlinux:latest` container. It is *not* a bootable VM or full desktop installation.
- **DarfinOS · Preparar pacote candidato:** manually prepare an artifact for review without publishing a release.
- **DarfinOS · Development preview:** after the Arch smoke succeeds on `main`, verify the offline test matrix also succeeded for the **same exact commit**, package with SHA-256 and publish a clearly marked **GitHub prerelease**. If any check fails, no candidate is published.

The development preview workflow does not create stable releases or ISO images. It uses a `1.0.0-rcN` version suffix so it is visibly a release candidate.

## What the tests cover

- Correct and unique list of all 65 stage names and eleven presets.
- Installer refuses accidental implicit full installations.
- Module checks show complete/partial/missing/unknown without sudo.
- Only verified complete modules generate `STEP_ALREADY`; `--reinstall` allows manual re-execution.
- TUI records `ALREADY` correctly and does not requeue it during recovery.
- 29 Labs entries with original upstream HTTPS links and safe handling of AUR confirmations.
- Chicago95/Xfce integration planning without running a graphical session, remote Python installer or real clone during offline CI.
- Profile diff, read-only maintenance status, limited ZIP backup validation and restore-preparation behavior.

The separate manual workflow **DarfinOS · Beta graphical homologation** runs the virtual X11/i3 Notebook checks and GTK/Qt theme previews. It is not a release gate and does not prove physical 720p support. Run it manually when reviewing beta desktop changes.

## Not yet certified

Real XLibre and SonicDE login, i3/Xfce sessions, Chicago95 appearance activation, reboot and full recovery remain manual beta checks in [Arch validation](VALIDACAO_VM.md). Other distributions and physical-device testing are tracked separately in [Beta homologation](BETA-HOMOLOGATION.md).

[Documentation index](README.md) · [Publishing policy](LANCAMENTO.md) · [CI runs](https://github.com/AlanDarfin/DarfinOS/actions)
