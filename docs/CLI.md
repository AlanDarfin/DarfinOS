# DarfinOS command-line reference

The Go + Bubble Tea application exposes a command-oriented interface. Run `darfinos` without arguments to open the dashboard, or use a subcommand directly.

## Main commands

| Command | Purpose |
| --- | --- |
| `darfinos install` | Open the Go/Bubble Tea installer and preset interface. |
| `darfinos doctor` | Run the existing preflight diagnostic. |
| `darfinos status` | Show the Control Center status report. |
| `darfinos maintenance` | Native Go maintenance and snapshot report, read-only. |
| `darfinos usage` | Native usage/discovery report, read-only. |
| `darfinos snapshot` | Detect snapshot tools and root configuration, read-only. |
| `darfinos update` | Update the DarfinOS application through its authenticated updater. |
| `darfinos upgrade` | Preview a full Arch system package upgrade. |

Os comandos nativos e somente leitura `doctor`, `suite settings` e `performance list|plan` são despachados antes da descoberta do backend legado. Eles podem ser usados em uma instalação Go independente, sem exigir os scripts Python do instalador. As rotas que ainda dependem de Python/Bash continuam verificando seus arquivos explicitamente.

## App update vs. system upgrade

These commands intentionally do different jobs.

### Update DarfinOS itself

```bash
darfinos update check
darfinos update
darfinos update rollback
```

- `update check` checks for an authenticated app update without installing it.
- `update` installs the authenticated update and restarts the managed app when possible.
- `update rollback` switches to the previously retained app snapshot.
- `update pause` / `update resume` control automatic startup checks.
- First-time preview-channel enrollment is explicit: `darfinos update bootstrap --preview`.

The updater verifies its manifest/provenance and archive integrity. It does not call pacman and does not update system packages. The stable Ed25519 signing key is a separate release capability; do not treat an unsigned candidate as a stable update.

### Upgrade Arch Linux packages

```bash
# Read-only preview (default)
darfinos upgrade
darfinos upgrade --check

# Explicit experimental execution
DARFINOS_ALLOW_SUDO=1 darfinos upgrade --apply
```

The default is a read-only preview. Applying the transaction requires the existing experimental sudo opt-in, displays the exact operation and risk, and asks for the typed confirmation `EXECUTAR`. It does not use `--noconfirm`, does not suppress pacman prompts and has no automatic rollback. Use only on upstream Arch Linux x86_64, after reviewing the plan and ensuring a recovery path. This command is not a substitute for manual review of .pacnew files or other post-upgrade actions.

## Other command groups

```bash
# Native package catalog and read-only plans
darfinos packages readiness
darfinos packages search firefox
darfinos packages plan upgrade
darfinos packages plan install extra/firefox

# Native profiles and transactional file customization
darfinos native list
darfinos native platform
darfinos native portable-list
darfinos native portable-plan i3-compacto
darfinos native history

# Native inventories and review plans

```bash
# Read-only catalog of the 29 declared Labs
darfinos labs list
darfinos labs plan i3

# Read-only service inventory and a focused review plan
darfinos services list
darfinos services plan networkmanager
```

Both command groups are implemented in Go and do not start the Python backend. Labs are parsed from the local installer script as data; the script is never executed by the catalog command. Service inspection uses fixed read-only probes. The service plan may show fixed start/stop commands as reference only: it does not execute them, and there is no service mutation path in this CLI yet. The stable native scope is upstream Arch Linux only; derivatives and mobile environments remain isolated in beta tracks.

# Performance profiles
darfinos performance list
darfinos performance plan gaming

# Workspace and Darsh
darfinos workspace list
darfinos workspace search "project notes"
darfinos darsh status

# Shell completions
darfinos completion bash
darfinos completion fish
darfinos completion zsh
```

The Go interface and native Go subsystems are the preferred path. Some unfinished installer, integration and recovery actions still use the established Python/Bash backend. They are exposed through the same CLI but are not falsely described as fully ported.

## Safety model

- Run the app as a regular user, never with `sudo darfinos`.
- Package plans are read-only unless the separate experimental privileged executor is explicitly enabled.
- `darfinos upgrade` previews by default; only `--apply` attempts a system transaction.
- `darfinos update` affects the app only; `darfinos upgrade` affects Arch packages only.
- Other distributions and Termux remain beta integrations, outside the official Arch 1.0 target.
