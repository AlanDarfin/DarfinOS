package main

import (
	"fmt"
	"os"
)

const bashCompletion = `_darfinos_complete() {
  local cur="${COMP_WORDS[COMP_CWORD]}" words=""
  case "${COMP_WORDS[1]}" in
    darsh) words="start status install uninstall help --minimal --plain --no-history --confirm" ;;
    upgrade) words="--check --plan --apply --help" ;;
    install|status|usage|snapshot) words="" ;;
    maintenance) words="report list plan help" ;;
    workspace) words="list search git obsidian note tool suggest help" ;;
    labs) words="list plan help" ;;
    services) words="list plan help" ;;
    packages) words="readiness authorize-capabilities review-authorized config search installed plan sudo-plan sudo-apply help" ;;
    native) words="list platform plan apply history undo-plan undo portable-list portable-plan export review-profile apply-profile" ;;
    update) words="check install --check --install rollback pause resume bootstrap --preview --help" ;;
    ui) words="theme layout icons background art" ;;
    performance) words="list plan apply game energy" ;;
    integrate) words="desktop bash fish zsh" ;;
    completion) words="bash fish zsh" ;;
    *) words="install doctor status maintenance usage snapshot suite indie control recommended performance services ui update upgrade completion integrate darsh workspace obsidian native packages labs tui legacy" ;;
  esac
  if [[ "${COMP_WORDS[1]} ${COMP_WORDS[2]}" == "workspace tool" ]] && (( COMP_CWORD == 3 )); then words="gitui lnav jless browsh"; fi
  if (( COMP_CWORD == 3 )); then
    case "${COMP_WORDS[1]} ${COMP_WORDS[2]}" in
      "ui theme") words="gruvbox darfinos breeze gruvbox-light mono" ;;
      "ui layout") words="auto compact standard" ;;
      "ui icons") words="nerd ascii off" ;;
      "ui background") words="solid terminal" ;;
      "ui art") words="auto off" ;;
      "performance plan"|"performance apply") words="balanced gaming laptop workstation minimal" ;;
      "performance energy") words="performance power-saver" ;;
      "services plan") words="bluetoothd cupsd gdm lightdm networkmanager nginx sddm sshd" ;;
    esac
  fi
  COMPREPLY=( $(compgen -W "$words" -- "$cur") )
}
complete -F _darfinos_complete darfinos
`

const fishCompletion = `complete -c darfinos -f -n '__fish_use_subcommand' -a 'install doctor status maintenance usage snapshot suite indie control recommended performance services ui update upgrade completion integrate darsh workspace obsidian native packages labs tui legacy'
complete -c darfinos -f -n '__fish_seen_subcommand_from maintenance' -a 'report list plan help'
complete -c darfinos -f -n '__fish_seen_subcommand_from upgrade' -a '--check --plan --apply --help'
complete -c darfinos -f -n '__fish_seen_subcommand_from darsh' -a 'start status install uninstall help --minimal --plain --no-history --confirm'
complete -c darfinos -f -n '__fish_seen_subcommand_from workspace' -a 'list search git obsidian note tool suggest help'
complete -c darfinos -f -n '__fish_seen_subcommand_from workspace; and __fish_seen_subcommand_from tool' -a 'gitui lnav jless browsh'
complete -c darfinos -f -n '__fish_seen_subcommand_from ui; and __fish_seen_subcommand_from theme' -a 'gruvbox darfinos breeze gruvbox-light mono'
complete -c darfinos -f -n '__fish_seen_subcommand_from ui; and __fish_seen_subcommand_from layout' -a 'auto compact standard'
complete -c darfinos -f -n '__fish_seen_subcommand_from ui; and __fish_seen_subcommand_from icons' -a 'nerd ascii off'
complete -c darfinos -f -n '__fish_seen_subcommand_from ui; and __fish_seen_subcommand_from background' -a 'solid terminal'
complete -c darfinos -f -n '__fish_seen_subcommand_from ui; and __fish_seen_subcommand_from art' -a 'auto off'
complete -c darfinos -f -n '__fish_seen_subcommand_from labs' -a 'list plan help'
complete -c darfinos -f -n '__fish_seen_subcommand_from services' -a 'list plan help'
complete -c darfinos -f -n '__fish_seen_subcommand_from services; and __fish_seen_subcommand_from plan' -a 'bluetoothd cupsd gdm lightdm networkmanager nginx sddm sshd'
complete -c darfinos -f -n '__fish_seen_subcommand_from packages' -a 'readiness authorize-capabilities review-authorized config search installed plan sudo-plan sudo-apply help'
complete -c darfinos -f -n '__fish_seen_subcommand_from native' -a 'list platform plan apply history undo-plan undo portable-list portable-plan export review-profile apply-profile'
complete -c darfinos -f -n '__fish_seen_subcommand_from update' -a 'check install --check --install rollback pause resume bootstrap --preview --help'
complete -c darfinos -f -n '__fish_seen_subcommand_from performance' -a 'list plan apply game energy balanced gaming laptop workstation minimal performance power-saver'
complete -c darfinos -f -n '__fish_seen_subcommand_from completion integrate' -a 'bash fish zsh desktop'
`

const zshCompletion = `#compdef darfinos
_darfinos() {
  if (( CURRENT == 2 )); then
    _values 'command' install doctor status maintenance usage snapshot suite indie control recommended performance services ui update upgrade completion integrate darsh workspace obsidian native packages labs tui legacy
  else
    case "$words[2]" in
      maintenance) _values 'Maintenance' report list plan help ;;
      darsh) _values 'Darsh' start status install uninstall help --minimal --plain --no-history --confirm ;;
      workspace)
        if [[ "$words[3]" == "tool" ]]; then _values 'Workspace tool' gitui lnav jless browsh
        else _values 'Workspace' list search git obsidian note tool suggest help
        fi ;;
      labs) _values 'Labs' list plan help ;;
      services)
        if [[ "$words[3]" == "plan" ]]; then _values 'Service' bluetoothd cupsd gdm lightdm networkmanager nginx sddm sshd
        else _values 'Services' list plan help
        fi ;;
      packages) _values 'Packages' readiness authorize-capabilities review-authorized config search installed plan sudo-plan sudo-apply help ;;
      native) _values 'Native' list platform plan apply history undo-plan undo portable-list portable-plan export review-profile apply-profile ;;
      update) _values 'action' check install --check --install rollback pause resume bootstrap --preview ;;
      upgrade) _values 'options' --check --plan --apply --help ;;
      ui) _values 'preference' theme layout icons background art nerd ascii off gruvbox darfinos breeze gruvbox-light mono auto compact standard ;;
      performance) _values 'profile' list plan apply game energy balanced gaming laptop workstation minimal performance power-saver ;;
      completion|integrate) _values 'shell' bash fish zsh desktop ;;
      *) _files ;;
    esac
  fi
}
_darfinos "$@"
`

func completionCLI(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "darfinos completion bash|fish|zsh")
		return 2
	}
	switch args[0] {
	case "bash":
		fmt.Print(bashCompletion)
	case "fish":
		fmt.Print(fishCompletion)
	case "zsh":
		fmt.Print(zshCompletion)
	default:
		return 2
	}
	return 0
}
