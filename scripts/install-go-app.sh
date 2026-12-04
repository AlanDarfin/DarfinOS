#!/usr/bin/env bash
# Developer preview: persist an explicitly reviewed local checkout, no sudo.
set -euo pipefail
umask 022
root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
if [[ $EUID == 0 ]]; then echo "Execute sem sudo." >&2; exit 1; fi
for tool in go python3 git tar; do command -v "$tool" >/dev/null || { echo "Falta: $tool" >&2; exit 1; }; done
data="${XDG_DATA_HOME:-$HOME/.local/share}/darfinos-app"
bin="${DARFINOS_BIN_DIR:-$HOME/.local/bin}"
if [[ ${PREFIX:-} == */com.termux/* && -z ${DARFINOS_BIN_DIR:-} ]]; then bin="$PREFIX/bin"; fi
mkdir -p -- "$data/versions" "$bin"
sha=$(git -C "$root" rev-parse HEAD)
if [[ -n $(git -C "$root" status --porcelain --untracked-files=no) ]]; then echo "Faça commit das alterações antes de instalar." >&2; exit 1; fi
version="$data/versions/$sha"
stage=$(mktemp -d "$data/versions/.build.XXXXXXXX")
trap 'rm -rf -- "$stage"' EXIT
git -C "$root" archive "$sha" | tar -xf - -C "$stage"
(cd "$stage/go-app" && go mod tidy && go build -trimpath -o "$stage/darfinos" .)
"$stage/darfinos" --help >/dev/null
if [[ -e "$version" ]]; then echo "Versão já instalada: $sha"; else mv -T -- "$stage" "$version"; fi
if [[ -e "$bin/darfinos" || -L "$bin/darfinos" ]]; then
 old=$(readlink -- "$bin/darfinos" || true)
 [[ "$old" == "$data/versions/"*/darfinos ]] || { echo "Comando existente não gerenciado: $bin/darfinos" >&2; exit 1; }
fi
tmp=$(mktemp -d "$bin/.darfinos.XXXXXXXX")
trap 'rm -rf -- "$stage" "$tmp"' EXIT
ln -s -- "$version/darfinos" "$tmp/darfinos"
mv -Tf -- "$tmp/darfinos" "$bin/darfinos"
echo "Instalado: $bin/darfinos"
echo "Se necessário, adicione $bin ao PATH."
