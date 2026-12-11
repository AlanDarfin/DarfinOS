#!/usr/bin/env bash
# Developer preview: persist an explicitly reviewed local checkout, no sudo.
set -euo pipefail
umask 022
command_name=darfinos
usage() {
  cat <<'EOF'
Uso: bash scripts/install-go-app.sh [--parallel]

Instala o app Go a partir deste checkout, sem sudo.
  (sem opção) instala/atualiza o comando darfinos, se ele já for gerenciado.
  --parallel  instala como darfinos-dev e preserva qualquer darfinos existente.
  -h, --help  mostra esta ajuda.
EOF
}
while (($#)); do
  case "$1" in
    --parallel) command_name=darfinos-dev ;;
    --help|-h) usage; exit 0 ;;
    *) usage >&2; exit 2 ;;
  esac
  shift
done
root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
if [[ $EUID == 0 ]]; then echo "Execute sem sudo." >&2; exit 1; fi
for tool in go python3 git tar flock; do command -v "$tool" >/dev/null || { echo "Falta: $tool" >&2; exit 1; }; done
data="${XDG_DATA_HOME:-$HOME/.local/share}/darfinos-app"
bin="${DARFINOS_BIN_DIR:-$HOME/.local/bin}"
if [[ ${PREFIX:-} == */com.termux/* && -z ${DARFINOS_BIN_DIR:-} ]]; then bin="$PREFIX/bin"; fi
mkdir -p -- "$data/versions" "$bin"
data=$(cd -- "$data" && pwd -P)
bin=$(cd -- "$bin" && pwd -P)
launcher="$bin/$command_name"
previous_link="$data/previous"
if [[ "$command_name" != darfinos ]]; then previous_link="$data/previous-$command_name"; fi
exec 9>"$data/update.lock"
flock -n 9 || { echo "Outra instalação/atualização em curso." >&2; exit 1; }
if [[ -e "$data/highest-sequence" ]]; then echo "Instalação assinada detectada; use darfinos update install." >&2; exit 1; fi
# Refuse unrelated commands before doing the expensive build.
if [[ -e "$launcher" || -L "$launcher" ]]; then
 old=$(readlink -f -- "$launcher" 2>/dev/null || true)
 case "$old" in
  "$data"/versions/*/darfinos)
   [[ -x "$old" ]] || { echo "Link gerenciado inválido: $launcher" >&2; exit 1; } ;;
  *)
   echo "Comando existente não gerenciado: $launcher" >&2
   if [[ "$command_name" == darfinos ]]; then
    echo "Use --parallel para instalar como darfinos-dev sem substituir esse comando." >&2
   fi
   exit 1 ;;
 esac
fi
sha=$(git -C "$root" rev-parse HEAD)
if [[ -n $(git -C "$root" status --porcelain --untracked-files=no) ]]; then echo "Faça commit das alterações antes de instalar." >&2; exit 1; fi
version="$data/versions/$sha"
stage=$(mktemp -d "$data/versions/.build.XXXXXXXX")
trap 'rm -rf -- "$stage"' EXIT
git -C "$root" archive "$sha" | tar -xf - -C "$stage"
(cd "$stage/go-app" && go mod verify && go build -mod=readonly -trimpath -o "$stage/darfinos" .)
"$stage/darfinos" --help >/dev/null
if [[ -e "$version" ]]; then echo "Versão já instalada: $sha"; else mv -T -- "$stage" "$version"; fi
tmp=$(mktemp -d "$bin/.darfinos.XXXXXXXX")
trap 'rm -rf -- "$stage" "$tmp"' EXIT
if [[ -L "$launcher" ]]; then
 old=$(readlink -f -- "$launcher")
 if [[ "$old" != "$version/darfinos" && -x "$old" ]]; then
  ln -s -- "$(dirname -- "$old")" "$tmp/previous"
  mv -Tf -- "$tmp/previous" "$previous_link"
 fi
fi
ln -s -- "$version/darfinos" "$tmp/$command_name"
mv -Tf -- "$tmp/$command_name" "$launcher"
echo "Instalado: $launcher"
echo "Comando: $command_name"
if [[ "$command_name" == darfinos-dev ]]; then
 echo "O comando darfinos existente foi preservado."
fi
echo "Se necessário, adicione $bin ao PATH."
