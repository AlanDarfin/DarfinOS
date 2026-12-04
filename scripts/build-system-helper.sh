#!/usr/bin/env bash
# Explicit lab packaging only. No sudo, pacman, or installation on the host.
set -euo pipefail
[[ $(id -u) != 0 ]] || { echo 'Build as an ordinary user' >&2; exit 2; }
[[ $# == 1 && -d $1 ]] || { echo 'Usage: build-system-helper.sh OUTPUT_DIR (empty existing directory)' >&2; exit 2; }
out=$(realpath -- "$1")
[[ -z $(find "$out" -mindepth 1 -maxdepth 1 -print -quit) ]] || { echo 'Output must be empty' >&2; exit 2; }
root=$(cd "$(dirname "$0")/.." && pwd)
(cd "$root/go-app" && CGO_ENABLED=0 go build -buildvcs=false -mod=readonly -trimpath -o "$out/transaction-worker" ./cmd/transaction-worker)
install -m644 "$root/packaging/experimental/system-helper/PKGBUILD" "$out/PKGBUILD"
install -m644 "$root/packaging/experimental/org.darfinos.worker-capabilities.policy" "$out/org.darfinos.worker-capabilities.policy"
install -m644 "$root/packaging/experimental/org.darfinos.transaction-review.policy" "$out/org.darfinos.transaction-review.policy"
(cd "$out" && makepkg --noconfirm --clean)
