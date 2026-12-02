#!/usr/bin/env bash
# Native Termux backend. No root, pacman, Android permissions or system services.
set -euo pipefail

main() (
  [[ "$EUID" != 0 && -n "${PREFIX:-}" && "$PREFIX" == /data/*/files/usr &&
     -x "$PREFIX/bin/pkg" && "$(command -v pkg || true)" == "$PREFIX/bin/pkg" &&
     ! -f /etc/arch-release ]] || { echo 'Execute no Termux nativo, como usuário comum.' >&2; return 1; }
  local only='' skip='' step
  local -a allowed=(fonts cli_tools dev_tools shells terminal_extras termux_pyroclear termux_ollama termux_opencode)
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
    skip="${skip:+$skip,}dev_tools,termux_pyroclear,termux_ollama,termux_opencode"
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
  local p missing=0
  local -a available=()
  for p in "$@"; do
    if dpkg-query -W -f='${Status}' "$p" 2>/dev/null | grep -qx 'install ok installed'; then continue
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
  packages git curl wget jq ripgrep fd bat eza fzf zoxide tmux fastfetch btop nano less openssh
}
termux_dev_tools() {
  packages python nodejs clang make cmake pkg-config rust golang neovim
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
  packages curl python coreutils || return 1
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
  packages fish starship zoxide fzf || return 1
  # Use the exact desktop syntax palette, shipped in this same snapshot.
  local theme_source
  theme_source="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)/themes/fish/DarfinOS.theme"
  [[ -f "$theme_source" && ! -L "$theme_source" ]] || { echo 'Tema Fish original ausente no snapshot.' >&2; return 1; }
  put_config "$theme_source" .config/fish/themes/DarfinOS.theme || return 1
  cat > "$work/darfinos.fish" <<'FISH'
# DarfinOS terminal helpers; original config.fish remains intact.
if status is-interactive
    set -g fish_greeting ""
    # Reuse the original syntax palette on every interactive session.
    # Global colors take precedence over inherited universal defaults.
    if test -r "$HOME/.config/fish/themes/DarfinOS.theme"
        source "$HOME/.config/fish/themes/DarfinOS.theme"
    end
    for dir in "$HOME/.cargo/bin" "$HOME/.local/bin" "$HOME/go/bin"
        if test -d "$dir"
            fish_add_path "$dir"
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
    if type -q fzf
        fzf --fish | source
    end
    if type -q eza
        abbr -q ll; or abbr -a ll 'eza -lah --git'
        abbr -q lt; or abbr -a lt 'eza --tree --level=2'
    end
    abbr -q gs; or abbr -a gs 'git status'
    abbr -q up; or abbr -a up 'pkg update; and pkg upgrade'
    abbr -q pkgs; or abbr -a pkgs 'pkg list-installed'
    if type -q nvim
        abbr -q v; or abbr -a v nvim
    end
    # Keep user-defined clear functions; only use Pyroclear if already available.
    if type -q pyroclear; and not functions -q clear
        function clear
            command pyroclear $argv
        end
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
  command -v starship >/dev/null || packages starship || return 1
  starship preset gruvbox-rainbow -o "$work/starship.toml" || return 1
  # No modification to system login files: native Termux honors ~/.hushlogin.
  if [[ ! -e "$HOME/.hushlogin" && ! -L "$HOME/.hushlogin" ]]; then
    : > "$work/hushlogin"
    put_config "$work/hushlogin" .hushlogin || return 1
  fi
  # Small screen: no image logo, no readonly Android system partitions,
  # and short kernel release. Keep the user's normal Fastfetch config intact.
  cat > "$work/fastfetch.jsonc" <<'JSON'
{
  "logo": {"type": "none"},
  "display": {"separator": "  →  ", "color": {"keys": "yellow"}},
  "modules": [
    {"type": "custom", "format": "DarfinOS Mobile", "color": "yellow"},
    {"type": "os", "key": "󰀲 SYSTEM"},
    {"type": "command", "key": "󰌢 KERNEL", "text": "uname -r | cut -d- -f1"},
    {"type": "cpu", "key": "󰍛 CPU"},
    {"type": "memory", "key": "󰑭 RAM"},
    {"type": "command", "key": "󰋊 DISK", "text": "df -h \"$HOME\" | awk 'NR==2 {print $3 \" / \" $2 \" (\" $5 \")\"}'"},
    {"type": "uptime", "key": "󰔛 UPTIME"},
    {"type": "packages", "key": "󰏖 PACKS"}
  ]
}
JSON
  put_config "$work/fastfetch.jsonc" .config/darfinos/termux-fastfetch.jsonc || return 1
  # Upgrade the exact legacy hook suggested in earlier documentation/chat.
  # Do not overwrite any other custom startup code.
  local hook="$HOME/.config/fish/conf.d/99-fastfetch.fish"
  if [[ -f "$hook" && ! -L "$hook" ]] && [[ "$(cat "$hook")" == 'status is-interactive; and fastfetch' ]]; then
    printf '%s\n' '# Startup is now managed by 98-darfinos-mobile.fish.' > "$work/legacy-hook"
    put_config "$work/legacy-hook" .config/fish/conf.d/99-fastfetch.fish || return 1
  fi
  cat > "$work/mobile.fish" <<'FISH'
# DarfinOS Mobile: compact welcome once per terminal session.
if status is-interactive
    set -g fish_greeting ""
    if not set -q DARFINOS_MOBILE_WELCOME; and type -q fastfetch
        set -gx DARFINOS_MOBILE_WELCOME 1
        fastfetch --config "$HOME/.config/darfinos/termux-fastfetch.jsonc"
    end
end
FISH
  # Existing custom 99-fastfetch hooks remain untouched; avoid a second banner.
  if [[ ! -f "$hook" ]] || [[ "$(cat "$hook")" == '# Startup is now managed by 98-darfinos-mobile.fish.' ]]; then
    put_config "$work/mobile.fish" .config/fish/conf.d/98-darfinos-mobile.fish || return 1
  else
    echo 'Inicialização Fastfetch personalizada preservada. Use fastfetch --config ~/.config/darfinos/termux-fastfetch.jsonc para testar o perfil mobile.'
  fi
  put_config "$work/colors.properties" .termux/colors.properties || return 1
  put_config "$work/starship.toml" .config/darfinos/termux-starship.toml || return 1
  reload_termux
  echo 'Tema aplicado. Para Bash: export STARSHIP_CONFIG="$HOME/.config/darfinos/termux-starship.toml"; eval "$(starship init bash)"'
}
termux_termux_pyroclear() {
  if command -v pyroclear >/dev/null || [[ -x "$HOME/.cargo/bin/pyroclear" ]]; then
    echo 'Pyroclear já instalado; abra uma nova sessão Fish.'; return 0
  fi
  if apt-cache show pyroclear >/dev/null 2>&1; then
    packages pyroclear || return 1
  else
    packages rust clang || return 1
    cargo install --locked pyroclear || return 1
  fi
  echo 'Pyroclear instalado; abra uma nova sessão Fish. clear usa Pyroclear se não houver função própria.'
}

termux_termux_ollama() {
  if command -v ollama >/dev/null; then ollama --version; return $?; fi
  packages ollama || return 1
  ollama --version || return 1
  echo 'Para iniciar localmente: OLLAMA_HOST=127.0.0.1:11434 ollama serve'
  echo 'Nenhum modelo ou serviço automático foi configurado.'
}

termux_termux_opencode() {
  if command -v opencode >/dev/null; then
    echo 'OpenCode existente preservado.'; opencode --version; return $?
  fi
  if apt-cache show opencode >/dev/null 2>&1; then
    packages opencode || return 1
  else
    [[ "$(dpkg --print-architecture)" == aarch64 ]] || { echo 'Fallback Android disponível somente para aarch64.' >&2; return 1; }
    local answer archive="$work/opencode_1.17.9_aarch64.deb"
    echo 'OpenCode ausente no repositório local. Fallback comunitário guysoft/opencode-termux v0.2.1 (OpenCode 1.17.9, não é a versão mais recente).'
    echo 'Fonte: https://github.com/guysoft/opencode-termux/releases/tag/v0.2.1'
    printf 'Instalar pacote Android ARM64 verificado por SHA-256? [s/N] '
    read -r answer || return 1
    [[ "$answer" == s || "$answer" == S ]] || { echo 'Instalação externa não autorizada.'; return 1; }
    packages curl coreutils || return 1
    curl --proto '=https' --proto-redir '=https' -fsSL --retry 2 --connect-timeout 15 --max-time 300 \
      -o "$archive" https://github.com/guysoft/opencode-termux/releases/download/v0.2.1/opencode_1.17.9_aarch64.deb || return 1
    printf '%s  %s\n' 8d5dec3eca5e087df6fddc30d86dda58be4029b866d55e71bb10eb209d5eb6f5 "$archive" | sha256sum --check --status || { echo 'SHA256 inválido.' >&2; return 1; }
    [[ "$(dpkg-deb -f "$archive" Package)" == opencode && "$(dpkg-deb -f "$archive" Architecture)" == aarch64 ]] || { echo 'Metadados do pacote incompatíveis.' >&2; return 1; }
    apt install "$archive" || return 1
  fi
  opencode --version || return 1
  echo 'Execute opencode e configure um provedor. Nenhuma chave/API é criada automaticamente.'
}
main "$@"
