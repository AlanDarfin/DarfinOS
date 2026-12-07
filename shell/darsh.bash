# Darsh — DarfinOS Shell. Opt-in Bash profile.
# Adapted helper from psygreg/sloth-bash @ c8ff041033710298043e7c815a0292a1b6e79b99; see LICENSE.sloth-bash.
[[ $- == *i* ]] || return 0
[[ ${_DARSH_INITIALIZED:-} == 1 ]] && return 0
_DARSH_INITIALIZED=1
shopt -s autocd histappend
HISTCONTROL=ignoreboth:erasedups
HISTSIZE=10000
HISTFILESIZE=20000
# The Go launcher validates the state directory and history file.
# Direct sourcing or --no-history must never write ~/.bash_history.
if [[ -n ${DARSH_HISTORY:-} && -f $DARSH_HISTORY && ! -L $DARSH_HISTORY && -O $DARSH_HISTORY ]]; then
  HISTFILE=$DARSH_HISTORY
else
  unset HISTFILE
  set +o history
fi
DARSH_PROFILE=${DARSH_PROFILE:-gruvbox}
[[ ${NO_COLOR+x} || ${TERM:-dumb} == dumb ]] && DARSH_PROFILE=plain
if [[ $DARSH_PROFILE == plain ]]; then export NO_COLOR=1; fi
export DARSH_ACTIVE=1
alias ll='ls -alF'
alias la='ls -A'
if [[ $DARSH_PROFILE != plain ]]; then
  alias ls='ls --color=auto'
  alias grep='grep --color=auto'
fi
alias '..'='cd ..'
alias '...'='cd ../..'
alias dfn='darfinos'
mkcd() { [[ $# == 1 ]] || return 2; mkdir -p -- "$1" && builtin cd -- "$1"; }
take() { mkcd "$@"; }
c() { builtin cd "$@" && command ls -F; }
up() { local n="${1:-1}"; [[ "$n" =~ ^[0-9]{1,4}$ ]] || { printf 'up: use um número inteiro entre 0 e 9999.\n' >&2; return 2; }; n=$((10#$n)); while (( n > 0 )); do builtin cd .. || return; n=$((n - 1)); done; }
dweb() {
  [[ $# -le 1 ]] || { printf 'Uso: dweb [URL]\n' >&2; return 2; }
  local target="${1:-https://example.org}" authority
  case "$target" in http://*|https://*) ;; *) printf 'dweb: somente URLs HTTP ou HTTPS são aceitas.\n' >&2; return 2 ;; esac
  authority="${target#*://}"; authority="${authority%%[/?#]*}"
  [[ -n "$authority" && "$authority" != *@* && "$target" != *[[:space:]]* && ${#target} -le 2048 ]] || {
    printf 'dweb: URL inválida, com credenciais ou acima de 2048 caracteres.\n' >&2; return 2;
  }
  if command -v browsh >/dev/null 2>&1 && command -v firefox >/dev/null 2>&1; then command browsh --startup-url "$target"
  elif command -v lynx >/dev/null 2>&1; then command lynx "$target"
  elif command -v w3m >/dev/null 2>&1; then command w3m "$target"
  else printf 'Instale Browsh, Lynx ou w3m para navegar no terminal.\n' >&2; return 127
  fi
}
if command -v eza >/dev/null 2>&1; then
  alias ls='eza --icons=auto --group-directories-first'
  alias ll='eza --icons=auto --long --group-directories-first'
  alias la='eza --icons=auto --all --group-directories-first'
  alias lt='eza --icons=auto --tree --level=2'
else
  alias ll='ls -lh'
  alias la='ls -A'
  alias lt='find . -maxdepth 2 -type d -print'
fi
dhelp() { printf "%s\n" "Darsh · mkcd/take DIR · up [N] · c DIR · ll/la/lt · dopen APP [args] · dweb [URL] · dfn update · dtools · exit"; }
dtools() { local tool; for tool in starship fzf zoxide eza bat fd rg yazi nvim glow lazygit obsidian flatpak chafa browsh firefox lynx w3m; do if command -v "$tool" >/dev/null 2>&1; then printf "%-12s %s\n" "$tool" "ok"; else printf "%-12s %s\n" "$tool" "optional"; fi; done; }
if [[ $DARSH_PROFILE == gruvbox ]]; then
  command -v eza >/dev/null 2>&1 && alias treeview="eza --tree --level=2"
  command -v bat >/dev/null 2>&1 && alias preview="bat --paging=never"
  command -v rg >/dev/null 2>&1 && alias findtext="rg"
fi
_darsh_run_quick_lookup() {
  if command -v timeout >/dev/null 2>&1; then
    timeout 0.5s "$@" 2>/dev/null
  else
    return 127
  fi
}


dopen() {
  [[ $# -ge 1 ]] || return 2
  local cmd="$1"; shift
  [[ "$cmd" =~ ^[A-Za-z0-9_][A-Za-z0-9_.+-]*$ ]] || return 2
  if command -v "$cmd" >/dev/null 2>&1; then command "$cmd" "$@"; return; fi
  if command -v flatpak >/dev/null 2>&1 && [[ "$cmd" =~ ^[A-Za-z0-9_.-]+$ ]]; then
    local app found='' count=0
    while IFS= read -r app; do
      if [[ "${app,,}" == "${cmd,,}" || "${app##*.}" == "$cmd" ]]; then found="$app"; ((count+=1)); fi
    done < <(_darsh_run_quick_lookup flatpak list --app --columns=application)
    if ((count==1)); then command flatpak run "$found" "$@"; return; fi
  fi
  printf 'Darsh: aplicativo não encontrado ou ambíguo: %s\n' "$cmd" >&2; return 127
}
bind 'TAB:menu-complete' 2>/dev/null
# Built-in fallback is immediate and never needs a Nerd Font.
if [[ $DARSH_PROFILE == plain ]]; then
  PS1='Darsh \w > '
else
  PS1='\[\e[38;5;214m\]Darsh \[\e[38;5;220m\]\w \[\e[0m\]> '
fi
if [[ $DARSH_PROFILE == gruvbox ]] && command -v timeout >/dev/null 2>&1; then
  # Only trusted local tools on PATH; no downloads or third-party recipes.
  if command -v fzf >/dev/null 2>&1 && _darsh_init=$(timeout 1s fzf --bash 2>/dev/null); then eval "$_darsh_init"; fi
  if command -v zoxide >/dev/null 2>&1 && _darsh_init=$(timeout 1s zoxide init bash 2>/dev/null); then eval "$_darsh_init"; fi
  if command -v starship >/dev/null 2>&1 && _darsh_init=$(timeout 1s starship init bash 2>/dev/null); then
    export STARSHIP_CONFIG="${BASH_SOURCE[0]%/*}/darsh-starship.toml"
    eval "$_darsh_init"
  fi
  unset _darsh_init
fi
