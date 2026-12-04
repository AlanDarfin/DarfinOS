#!/usr/bin/env bash
# Native Termux backend. No root, pacman, Android permissions or system services.
set -euo pipefail

declare -Ar TERMUX_PACKAGES=(
  [fonts]="curl python coreutils"
  [cli_tools]="git curl wget jq ripgrep fd bat eza fzf zoxide tmux fastfetch btop nano less openssh file tree unzip zip tar xz"
  [dev_tools]="python nodejs clang make cmake pkg-config rust golang neovim"
  [shells]="fish starship zoxide fzf"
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
  local palette
  palette="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)/themes/fish/DarfinOS.theme"
  [[ -f "$palette" && ! -L "$palette" ]] || return 1
  put_config "$palette" .config/fish/themes/DarfinOS.theme || return 1
  cat > "$work/darfinos.fish" <<'FISH'
# DarfinOS terminal helpers; original config.fish remains intact.
if status is-interactive
    # config.fish runs after conf.d and can restore old colors. Apply once at
    # the first prompt, after startup, without overriding changes made later.
    function __darfinos_termux_palette --on-event fish_prompt
        if test -r "$HOME/.config/fish/themes/DarfinOS.theme"
            source "$HOME/.config/fish/themes/DarfinOS.theme"
        end
        functions --erase __darfinos_termux_palette
    end
    for dir in "$HOME/.cargo/bin" "$HOME/.local/bin" "$HOME/go/bin"
        if test -d "$dir"
            fish_add_path "$dir"
        end
    end
    if type -q fzf
        fzf --fish | source
    end
    if type -q pyroclear; and not functions -q clear
        function clear
            command pyroclear $argv
        end
    end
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
background=#282828
foreground=#ebdbb2
cursor=#ffc000
color0=#282828
color1=#cc241d
color2=#98971a
color3=#d79921
color4=#458588
color5=#b16286
color6=#689d6a
color7=#a89984
color8=#928374
color9=#fb4934
color10=#b8bb26
color11=#fabd2f
color12=#83a598
color13=#d3869b
color14=#8ec07c
color15=#ebdbb2
COLORS
  local bundled
  bundled="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)/themes/gruvbox-dark/gruvbox-starship.toml"
  if command -v starship >/dev/null && starship preset gruvbox-rainbow -o "$work/starship.toml"; then
    :
  else
    [[ -f "$bundled" && ! -L "$bundled" ]] || return 1
    sed 's/{{ \.accent }}/#689d6a/g' "$bundled" > "$work/starship.toml" || return 1
  fi

  # Termux checks this marker before it launches the selected shell.
  if [[ -L "$HOME/.hushlogin" || ( -e "$HOME/.hushlogin" && ! -f "$HOME/.hushlogin" ) ]]; then
    echo 'Arquivo .hushlogin não regular, preservado.' >&2
  elif [[ ! -e "$HOME/.hushlogin" ]]; then
    ( set -o noclobber; : > "$HOME/.hushlogin" ) || return 1
  fi
  # Keep the custom greeting short: no long Android kernel string or read-only
  # partitions. Do not overwrite the global Fastfetch configuration.
  cat > "$work/termux-fastfetch.jsonc" <<'JSON'
{
  "logo": {"type": "none"},
  "display": {"separator": "  →  ", "color": {"keys": "yellow"}},
  "modules": [
    {"type":"os","key":"SYSTEM"},
    {"type":"cpu","key":"CPU"},
    {"type":"memory","key":"RAM"},
    {"type":"disk","key":"DISK","hideFS":"erofs:overlay:squashfs","showReadOnly":false},
    {"type":"shell","key":"SHELL"}
  ]
}
JSON
  cat > "$work/98-darfinos-mobile.fish" <<'FISH'
# Managed DarfinOS mobile greeting. Only once per shell process.
if status is-interactive
    function fish_greeting
        if set -q DARFINOS_MOBILE_GREETING
            return
        end
        set -gx DARFINOS_MOBILE_GREETING 1
        printf '\033[33mDarfinOS Mobile\033[0m · %s\n' (whoami)
        if type -q fastfetch
            fastfetch -c "$HOME/.config/darfinos/termux-fastfetch.jsonc"
        end
    end
end
function arch-enter --description 'Abrir o ambiente Arch PRoot'
    if type -q proot-distro
        proot-distro login archlinux $argv
    else
        echo 'Instale proot-distro pelo DarfinOS Arch Suite.'
    end
end
function arch-list --description 'Listar ambientes PRoot'
    proot-distro list
end
FISH
  put_config "$work/termux-fastfetch.jsonc" .config/darfinos/termux-fastfetch.jsonc || return 1
  local hook="$HOME/.config/fish/conf.d/99-fastfetch.fish"
  if [[ -f "$hook" && ! -L "$hook" ]] && [[ "$(cat "$hook")" == "status is-interactive; and fastfetch" ]]; then
    printf "%s\n" "# Startup is now managed by 98-darfinos-mobile.fish." > "$work/legacy-hook"
    put_config "$work/legacy-hook" .config/fish/conf.d/99-fastfetch.fish || return 1
  fi
  if [[ ! -e "$hook" && ! -L "$hook" ]] || [[ -f "$hook" && ! -L "$hook" && "$(cat "$hook")" == "# Startup is now managed by 98-darfinos-mobile.fish." ]]; then
    put_config "$work/98-darfinos-mobile.fish" .config/fish/conf.d/98-darfinos-mobile.fish || return 1
  else
    echo "Hook Fastfetch personalizado preservado; revise eventual saudação duplicada."
  fi
  put_config "$work/colors.properties" .termux/colors.properties || return 1
  put_config "$work/starship.toml" .config/darfinos/termux-starship.toml || return 1
  reload_termux
  echo 'Tema aplicado. Para Bash: export STARSHIP_CONFIG="$HOME/.config/darfinos/termux-starship.toml"; eval "$(starship init bash)"'
}
main "$@"
