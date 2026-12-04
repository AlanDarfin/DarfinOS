# Darsh — DarfinOS Shell. Opt-in Bash profile.
# Adapted helper from psygreg/sloth-bash @ c8ff041033710298043e7c815a0292a1b6e79b99; see LICENSE.sloth-bash.
[[ $- == *i* ]] || return 0
shopt -s autocd histappend
HISTCONTROL=ignoreboth:erasedups
HISTSIZE=10000
HISTFILESIZE=20000
HISTFILE="${XDG_STATE_HOME:-$HOME/.local/state}/darfinos-darsh/history"
mkdir -p -- "${HISTFILE%/*}" 2>/dev/null || HISTFILE="$HOME/.bash_history"
alias ll='ls -alF'
alias la='ls -A'
alias ls='ls --color=auto'
alias grep='grep --color=auto'
alias '..'='cd ..'
alias '...'='cd ../..'
alias dfn='darfinos'
mkcd() { [[ $# == 1 ]] || return 2; mkdir -p -- "$1" && builtin cd -- "$1"; }
take() { mkcd "$@"; }
c() { builtin cd "$@" && command ls -F --color=auto; }
_darsh_run_quick_lookup() {
  if command -v timeout >/dev/null 2>&1; then
    timeout 0.5s "$@" 2>/dev/null
  else
    "$@" 2>/dev/null
  fi
}


dopen() {
  [[ $# -ge 1 ]] || return 2
  local cmd="$1"; shift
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
if command -v fzf >/dev/null 2>&1; then source <(fzf --bash 2>/dev/null); fi
if command -v zoxide >/dev/null 2>&1; then eval "$(zoxide init bash)"; fi
if command -v starship >/dev/null 2>&1; then
  if [[ -z ${STARSHIP_CONFIG:-} ]]; then export STARSHIP_CONFIG="${BASH_SOURCE[0]%/*}/darsh-starship.toml"; fi
  eval "$(starship init bash)"
else
  PS1='\[\e[38;5;214m\]Darsh \[\e[38;5;220m\]\w \[\e[0m\]❯ '
fi
