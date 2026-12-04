#!/usr/bin/env bash
# Native Termux backend. No root, pacman, Android permissions or system services.
set -euo pipefail

declare -Ar TERMUX_PACKAGES=(
  [fonts]="curl python coreutils"
  [cli_tools]="git curl wget jq ripgrep fd bat eza fzf zoxide tmux fastfetch btop nano less openssh"
  [dev_tools]="python nodejs clang make cmake pkg-config rust golang neovim"
  [shells]="fish starship zoxide"
  [terminal_extras]=""
)

main() (
  [[ "$EUID" != 0 && -n "${PREFIX:-}" && "$PREFIX" == /data/*/files/usr &&
     -x "$PREFIX/bin/pkg" && "$(command -v pkg || true)" == "$PREFIX/bin/pkg" &&
     ! -f /etc/arch-release ]] || { echo 'Execute no Termux nativo, como usuário comum.' >&2; return 1; }
  local only='' skip='' step
  local -a allowed=(fonts cli_tools dev_tools shells terminal_extras)
  case "${1:-}" in
    --only) only="${2:?}" ;;
    --skip) skip="${2:?}" ;;
    --all) ;;
    *) echo 'Use --only, --skip ou --all.' >&2; return 2 ;;
  esac
  if [[ -n "$only" ]]; then
    local -a items
    IFS=, read -ra items <<<"$only"
    for step in "${items[@]}"; do
      [[ " ${allowed[*]} " == *" $step "* ]] || { echo "Bloqueado: $step" >&2; return 2; }
    done
  fi
  local logdir="$HOME/.local/state/postinstall" work failed=0
  if [[ -z "$only" ]]; then
    # Development tools are optional, even in broad selection modes.
    skip="${skip:+$skip,}dev_tools"
  fi
  mkdir -p "$logdir"
  exec > >(tee -a "$logdir/termux-$(date +%Y%m%d-%H%M%S).log") 2>&1
  umask 077
  work=$(mktemp -d) || return 1
  trap 'rm -rf -- "$work"' EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM
  printf '%s\n' 'DarfinOS · TERMUX / Android · nenhuma alteração fora do HOME/PREFIX.'
  for step in "${allowed[@]}"; do
    if [[ -n "$only" && ",$only," != *",$step,"* ]] || [[ ",$skip," == *",$step,"* ]]; then
      event "STEP_SKIP:$step:desmarcada"; continue
    fi
    event "STEP_START:$step"
    if "termux_$step"; then event "STEP_DONE:$step"; else event "STEP_FAIL:$step:1"; failed=1; fi
  done
  return "$failed"
)

event() {
  # Match the existing DarfinOS structured event protocol.
  if [[ "${DARFINOS_EVENT_FD:-}" =~ ^[0-9]+$ ]]; then printf '%s\n' "$1" >&"$DARFINOS_EVENT_FD" || true; fi
  printf '%s\n' "$1"
}

packages() {
  local p missing=0 snapshot name status
  local -a available=()
  local -A installed=()
  if snapshot=$(dpkg-query -W -f='${Package}\t${Status}\n' 2>/dev/null); then
    while IFS=$'\t' read -r name status; do
      if [[ -n "$name" && "$status" == 'install ok installed' ]]; then installed[$name]=1; fi
    done <<<"$snapshot"
  fi
  for p in "$@"; do
    if [[ -n "${installed[$p]:-}" ]]; then continue
    elif apt-cache show "$p" >/dev/null 2>&1; then available+=("$p")
    else printf 'AVISO: pacote indisponível no repositório local: %s\n' "$p" >&2; missing=1; fi
  done
  if (( ${#available[@]} )); then
    event "PKG:pkg:${available[*]}"
    pkg install "${available[@]}" || return 1
  fi
  if (( missing )); then echo 'Revise os pacotes ausentes; use pkg update/upgrade nativos se necessário.' >&2; return 1; fi
  return 0
}

termux_cli_tools() {
  packages ${TERMUX_PACKAGES[cli_tools]}
}
termux_dev_tools() {
  packages ${TERMUX_PACKAGES[dev_tools]}
}

# Only the selected path is replaced. A pre-existing file is backed up once.
# No symlink traversal, no overwrite of the first backup.
put_config() {
  local source="$1" relative="$2" target="$HOME/$2" parent="$HOME" part
  local -a parts
  IFS=/ read -ra parts <<<"$relative"
  for part in "${parts[@]}"; do
    [[ -n "$part" && "$part" != . && "$part" != .. ]] || return 1
    parent="$parent/$part"
    [[ ! -L "$parent" ]] || { echo "Link simbólico preservado: $parent" >&2; return 1; }
  done
  mkdir -p "$(dirname "$target")" || return 1
  if [[ -e "$target" ]]; then
    [[ -f "$target" ]] || return 1
    if cmp -s "$source" "$target"; then return 0; fi
    if [[ ! -e "$target.pre-darfinos" && ! -L "$target.pre-darfinos" ]]; then
      cp -p -- "$target" "$target.pre-darfinos" || return 1
    fi
  fi
  local staged
  staged=$(mktemp "$(dirname "$target")/.darfinos.XXXXXXXX") || return 1
  if ! cat "$source" > "$staged" || ! mv -fT -- "$staged" "$target"; then rm -f -- "$staged"; return 1; fi
}
reload_termux() {
  if command -v termux-reload-settings >/dev/null; then termux-reload-settings || echo 'Reabra o Termux para recarregar o tema.'; fi
}

termux_fonts() {
  packages ${TERMUX_PACKAGES[fonts]} || return 1
  local archive="$work/OpenMonoNerd.zip"
  curl --proto '=https' --proto-redir '=https' -fsSL --retry 2 --connect-timeout 15 --max-time 180 \
    -o "$archive" https://github.com/anomalyco/openmono/releases/download/v1.001/OpenMonoNerd-1.001.zip || return 1
  printf '%s  %s\n' 1ce41fc09ec180244ecc1c15d01da2b755fe49128c47964b8a23e7631dc0e667 "$archive" | sha256sum --check --status || { echo 'SHA256 inválido.' >&2; return 1; }
  python3 - "$archive" "$work" <<'PY' || return 1
import pathlib, sys, zipfile
archive, target = sys.argv[1:]
with zipfile.ZipFile(archive) as z:
    for name in ("OpenMonoNerd-Regular.ttf", "OFL.txt"):
        matches = [i for i in z.infolist() if not i.is_dir() and pathlib.PurePosixPath(i.filename).name == name]
        if len(matches) != 1 or matches[0].file_size > 16 * 1024 * 1024:
            raise SystemExit(f"Arquivo ausente/ambíguo: {name}")
        (pathlib.Path(target) / name).write_bytes(z.read(matches[0]))
PY
  put_config "$work/OFL.txt" .termux/OpenMono-OFL.txt || return 1
  put_config "$work/OpenMonoNerd-Regular.ttf" .termux/font.ttf || return 1
  reload_termux
}

termux_shells() {
  packages ${TERMUX_PACKAGES[shells]} || return 1
  cat > "$work/darfinos.fish" <<'FISH'
# DarfinOS terminal helpers; original config.fish remains intact.
if status is-interactive
    if type -q starship
        set -q STARSHIP_CONFIG; or set -gx STARSHIP_CONFIG "$HOME/.config/darfinos/termux-starship.toml"
        if test -r "$STARSHIP_CONFIG"
            starship init fish | source
        end
    end
    if type -q zoxide
        zoxide init fish | source
    end
end
FISH
  put_config "$work/darfinos.fish" .config/fish/conf.d/darfinos.fish || return 1
  echo 'Fish instalado. Execute fish; use chsh -s fish se desejar torná-lo padrão.'
}

termux_terminal_extras() {
  cat > "$work/colors.properties" <<'COLORS'
# DarfinOS: dark graphite / warm yellow
background=#16181c
foreground=#e9e4d8
cursor=#ffcb2e
color0=#16181c
color1=#e06c75
color2=#98c379
color3=#ffcb2e
color4=#83a8d8
color5=#c678dd
color6=#56b6c2
color7=#e9e4d8
color8=#696d75
color9=#f38b91
color10=#b6d68c
color11=#ffe079
color12=#a5c7ed
color13=#d6a4e8
color14=#83d1d9
color15=#ffffff
COLORS
  cat > "$work/starship.toml" <<'TOML'
add_newline = false
format = "$directory$git_branch$git_status$character"
[directory]
style = "bold #ffcb2e"
truncation_length = 3
[git_branch]
symbol = "git:"
style = "#98c379"
[character]
success_symbol = "[❯](bold #ffcb2e)"
error_symbol = "[❯](bold red)"
TOML
  put_config "$work/colors.properties" .termux/colors.properties || return 1
  put_config "$work/starship.toml" .config/darfinos/termux-starship.toml || return 1
  reload_termux
  echo 'Tema aplicado. Para Bash: export STARSHIP_CONFIG="$HOME/.config/darfinos/termux-starship.toml"; eval "$(starship init bash)"'
}
main "$@"
\t' read -r name status; do
      if [[ -n "$name" && "$status" == 'install ok installed' ]]; then installed[$name]=1; fi
    done <<<"$snapshot"
  fi
  for p in "$@"; do
    if [[ -n "${installed[$p]:-}" ]]; then continue
    elif apt-cache show "$p" >/dev/null 2>&1; then available+=("$p")
    else printf 'AVISO: pacote indisponível no repositório local: %s\n' "$p" >&2; missing=1; fi
  done
  if (( ${#available[@]} )); then
    event "PKG:pkg:${available[*]}"
    pkg install "${available[@]}" || return 1
  fi
  if (( missing )); then echo 'Revise os pacotes ausentes; use pkg update/upgrade nativos se necessário.' >&2; return 1; fi
}

termux_cli_tools() {
  packages ${TERMUX_PACKAGES[cli_tools]}
}
termux_dev_tools() {
  packages ${TERMUX_PACKAGES[dev_tools]}
}

# Only the selected path is replaced. A pre-existing file is backed up once.
# No symlink traversal, no overwrite of the first backup.
put_config() {
  local source="$1" relative="$2" target="$HOME/$2" parent="$HOME" part
  local -a parts
  IFS=/ read -ra parts <<<"$relative"
  for part in "${parts[@]}"; do
    [[ -n "$part" && "$part" != . && "$part" != .. ]] || return 1
    parent="$parent/$part"
    [[ ! -L "$parent" ]] || { echo "Link simbólico preservado: $parent" >&2; return 1; }
  done
  mkdir -p "$(dirname "$target")" || return 1
  if [[ -e "$target" ]]; then
    [[ -f "$target" ]] || return 1
    if cmp -s "$source" "$target"; then return 0; fi
    if [[ ! -e "$target.pre-darfinos" && ! -L "$target.pre-darfinos" ]]; then
      cp -p -- "$target" "$target.pre-darfinos" || return 1
    fi
  fi
  local staged
  staged=$(mktemp "$(dirname "$target")/.darfinos.XXXXXXXX") || return 1
  if ! cat "$source" > "$staged" || ! mv -fT -- "$staged" "$target"; then rm -f -- "$staged"; return 1; fi
}
reload_termux() {
  if command -v termux-reload-settings >/dev/null; then termux-reload-settings || echo 'Reabra o Termux para recarregar o tema.'; fi
}

termux_fonts() {
  packages ${TERMUX_PACKAGES[fonts]} || return 1
  local archive="$work/OpenMonoNerd.zip"
  curl --proto '=https' --proto-redir '=https' -fsSL --retry 2 --connect-timeout 15 --max-time 180 \
    -o "$archive" https://github.com/anomalyco/openmono/releases/download/v1.001/OpenMonoNerd-1.001.zip || return 1
  printf '%s  %s\n' 1ce41fc09ec180244ecc1c15d01da2b755fe49128c47964b8a23e7631dc0e667 "$archive" | sha256sum --check --status || { echo 'SHA256 inválido.' >&2; return 1; }
  python3 - "$archive" "$work" <<'PY' || return 1
import pathlib, sys, zipfile
archive, target = sys.argv[1:]
with zipfile.ZipFile(archive) as z:
    for name in ("OpenMonoNerd-Regular.ttf", "OFL.txt"):
        matches = [i for i in z.infolist() if not i.is_dir() and pathlib.PurePosixPath(i.filename).name == name]
        if len(matches) != 1 or matches[0].file_size > 16 * 1024 * 1024:
            raise SystemExit(f"Arquivo ausente/ambíguo: {name}")
        (pathlib.Path(target) / name).write_bytes(z.read(matches[0]))
PY
  put_config "$work/OFL.txt" .termux/OpenMono-OFL.txt || return 1
  put_config "$work/OpenMonoNerd-Regular.ttf" .termux/font.ttf || return 1
  reload_termux
}

termux_shells() {
  packages ${TERMUX_PACKAGES[shells]} || return 1
  cat > "$work/darfinos.fish" <<'FISH'
# DarfinOS terminal helpers; original config.fish remains intact.
if status is-interactive
    if type -q starship
        set -q STARSHIP_CONFIG; or set -gx STARSHIP_CONFIG "$HOME/.config/darfinos/termux-starship.toml"
        if test -r "$STARSHIP_CONFIG"
            starship init fish | source
        end
    end
    if type -q zoxide
        zoxide init fish | source
    end
end
FISH
  put_config "$work/darfinos.fish" .config/fish/conf.d/darfinos.fish || return 1
  echo 'Fish instalado. Execute fish; use chsh -s fish se desejar torná-lo padrão.'
}

termux_terminal_extras() {
  cat > "$work/colors.properties" <<'COLORS'
# DarfinOS: dark graphite / warm yellow
background=#16181c
foreground=#e9e4d8
cursor=#ffcb2e
color0=#16181c
color1=#e06c75
color2=#98c379
color3=#ffcb2e
color4=#83a8d8
color5=#c678dd
color6=#56b6c2
color7=#e9e4d8
color8=#696d75
color9=#f38b91
color10=#b6d68c
color11=#ffe079
color12=#a5c7ed
color13=#d6a4e8
color14=#83d1d9
color15=#ffffff
COLORS
  cat > "$work/starship.toml" <<'TOML'
add_newline = false
format = "$directory$git_branch$git_status$character"
[directory]
style = "bold #ffcb2e"
truncation_length = 3
[git_branch]
symbol = "git:"
style = "#98c379"
[character]
success_symbol = "[❯](bold #ffcb2e)"
error_symbol = "[❯](bold red)"
TOML
  put_config "$work/colors.properties" .termux/colors.properties || return 1
  put_config "$work/starship.toml" .config/darfinos/termux-starship.toml || return 1
  reload_termux
  echo 'Tema aplicado. Para Bash: export STARSHIP_CONFIG="$HOME/.config/darfinos/termux-starship.toml"; eval "$(starship init bash)"'
}
main "$@"
