#!/usr/bin/env bash
# DarfinOS bootstrap: fetch one source snapshot, then run its local frontend.
# Run as your regular user. No sudo, package installs or persistent changes here.
set -euo pipefail

bootstrap_help() {
  cat <<'HELP'
DarfinOS bootstrap (development source)
  curl -fsSL https://raw.githubusercontent.com/AlanDarfin/DarfinOS/main/install.sh | bash
  ... | bash -s -- --preset cachyos
  ... | bash -s -- --suite desktop list
  ... | bash -s -- --suite mobile list
  ... | bash -s -- --indie list --group Terminal
  ... | bash -s -- --indie plan atuin zellij
  ... | bash -s -- --bash --recommended
  ... | bash -s -- --bash --distribution
  ... | bash -s -- --bash --only fonts
  ... | bash -s -- --ref FULL_COMMIT_SHA --bash --preflight
Options: --bash (backend), --tui (default), --indie (V6 catalog CLI), --suite (Arch Suite),
         --ref SHA (optional pinned snapshot),
         --help (this message). Remaining options are forwarded to the selected tool.
Requires Bash, curl, tar and mktemp; Python 3 + curses for TUI.
HELP
}

bootstrap_main() (
  local mode=tui ref=main work archive
  while (( $# )); do
    case "$1" in
      --help|-h) bootstrap_help; return 0 ;;
      --bash) mode=bash; shift ;;
      --tui) mode=tui; shift ;;
      --indie) mode=indie; shift ;;
      --suite) mode=suite; shift ;;
      --ref)
        [[ $# -ge 2 && "$2" =~ ^[0-9a-fA-F]{40}$ ]] || { echo 'Use --ref with a full 40-character commit SHA.' >&2; return 2; }
        ref="$2"; shift 2 ;;
      --) shift; break ;;
      *) break ;;
    esac
  done
  local tool
  for tool in curl tar mktemp; do
    command -v "$tool" >/dev/null || { echo "Missing required tool: $tool" >&2; return 1; }
  done
  if [[ "$mode" == suite ]]; then
    command -v python3 >/dev/null || { echo "Python 3 requerido para Arch Suite." >&2; return 1; }
  fi
  if [[ "$mode" == indie ]]; then
    command -v python3 >/dev/null || { echo "Python 3 requerido para Indie." >&2; return 1; }
    if [[ "${1:-}" == mcp ]]; then
      echo "Para MCP use um checkout persistente e execute python3 darfinos_indie.py mcp diretamente." >&2; return 2
    fi
  fi
  if [[ "$mode" == tui ]]; then
    command -v python3 >/dev/null && python3 -c 'import curses' >/dev/null 2>&1 || {
      echo 'Python 3 with curses is required for the TUI. Use --bash for the CLI.' >&2; return 1;
    }
    # Read-only TUI commands may be used in CI without a controlling terminal.
    local readonly=no arg
    for arg in "$@"; do
      case "$arg" in --doctor|--doctor-json|--distribution|--plan|--list-presets|--manifest|--audit|--check-modules|--status-json|--labs|--lab-info|--compare-presets|--runs|--history) readonly=yes ;; esac
    done
    if [[ "$readonly" == no ]] && ! ( : </dev/tty ) 2>/dev/null; then
      echo 'Interactive TUI requires a terminal. Use --bash --distribution or --plan.' >&2
      return 2
    fi
  fi
  umask 077
  work=$(mktemp -d) || return 1
  trap 'rm -rf -- "$work"' EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM
  archive="$work/source.tar.gz"
  echo "DarfinOS: downloading development source ($ref)..." >&2
  curl --proto '=https' --proto-redir '=https' --fail --silent --show-error --location \
    --retry 2 --connect-timeout 15 --max-time 180 \
    --output "$archive" "https://codeload.github.com/AlanDarfin/DarfinOS/tar.gz/$ref" || return 1
  mkdir "$work/source"
  # GitHub's source archive contains one top-level directory; unpack into a private
  # disposable directory, without archive ownership/permissions.
  tar --extract --gzip --file "$archive" --directory "$work/source" --strip-components=1 \
    --no-same-owner --no-same-permissions || return 1
  cd "$work/source" || return 1
  for tool in DarfinOSInstallScript.sh DarfinOSInstallScript-TUI.py darfinos_control.py; do
    [[ -f "$tool" && ! -L "$tool" ]] || { echo "Incomplete DarfinOS snapshot: $tool" >&2; return 1; }
  done
  bash -n DarfinOSInstallScript.sh || return 1
  local -a command
  if [[ "$mode" == bash ]]; then
    command=(bash DarfinOSInstallScript.sh "$@")
  elif [[ "$mode" == suite ]]; then
    for tool in darfinos_suite.py darfinos_mobile.py; do
      [[ -f "$tool" && ! -L "$tool" ]] || { echo "Snapshot Suite incompleto: $tool" >&2; return 1; }
    done
    if (( $# == 0 )); then set -- menu; fi
    command=(python3 darfinos_suite.py "$@")
  elif [[ "$mode" == indie ]]; then
    for tool in darfinos_indie.py indie_extras.py indie_workflow.py indie_tweaks.py indie-catalog.json; do
      [[ -f "$tool" && ! -L "$tool" ]] || { echo "Snapshot Indie incompleto: $tool" >&2; return 1; }
    done
    command=(python3 darfinos_indie.py "$@")
  else
    command=(python3 DarfinOSInstallScript-TUI.py --local "$@")
  fi
  # curl | bash consumes stdin. Reopen the user's terminal for curses and prompts.
  # Never pipe confirmation input from the downloaded script into the installer.
  if ( : </dev/tty ) 2>/dev/null; then
    "${command[@]}" </dev/tty
  else
    "${command[@]}" </dev/null
  fi
)
# Keep the only invocation at EOF so a truncated bootstrap cannot start downloads.
bootstrap_main "$@"
