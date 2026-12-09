# Distribution compatibility · BETA

**DarfinOS 1.0 officially targets upstream Arch Linux only.** This page records experimental compatibility work outside the core support contract.

- **CachyOS:** beta integration. Preserve its native kernel, mirrors, repositories and update tools. No release guarantee.
- **Omarchy:** beta integration. Preserve Hyprland/Wayland, repositories and native updater. No release guarantee.
- **Other Arch derivatives:** best-effort detection and read-only diagnostics only.
- **Artix and non-systemd init systems:** research only; OpenRC, runit, s6 and dinit are not supported by the 1.0 core.
- **Termux/Android:** separate terminal-oriented beta backend, not an Arch distribution target.

Runtime detection or a preset being present in the source does not imply support. Incompatible operations must remain blocked or require explicit review; do not silently replace a platform's native package manager, kernel, repositories, init system or desktop.

See [Beta homologation](BETA-HOMOLOGATION.md) for the separate test track and [Arch validation](VALIDACAO_VM.md) for the core manual checklist.
