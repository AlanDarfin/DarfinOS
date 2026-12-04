#!/usr/bin/env bash
# Install the published Suite alongside any existing DarfinOS. Never use sudo.
# Asset names, sizes and SHA-256 are pinned to the attested v0.1.0 release.
set -euo pipefail
umask 077
die(){ printf 'DarfinOS Suite: %s\n' "$*" >&2; exit 1; }
if [[ ${1:-} == --help ]]; then
  printf '%s\n' 'Instala DarfinOS Suite 0.1.0 em paralelo, sem sudo ou compilador.' 'Requer Bash, curl e Python 3; não modifica o DarfinOS existente.'
  exit 0
fi
[[ $# == 0 ]] || die 'Argumentos desconhecidos.'
[[ $EUID != 0 ]] || die 'Execute como usuário comum, sem sudo.'
for tool in curl python3 uname mktemp readlink mv ln; do
  command -v "$tool" >/dev/null || die "Dependência ausente: $tool"
done
[[ -n ${HOME:-} && $HOME == /* ]] || die 'HOME inválido.'
case "$(uname -m)" in
  x86_64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) die 'Arquitetura não suportada.' ;;
esac
os=linux
bin="$HOME/.local/bin"
if [[ ${PREFIX:-} == */com.termux/* && ! -e /etc/arch-release ]]; then
  os=android
  bin="$PREFIX/bin"
elif [[ $(uname -s) != Linux ]]; then
  die 'Sistema não suportado.'
fi
case "$os-$arch" in
  linux-amd64) size=2275495; sha=9f42cdd308e34bbff51b2c6a520fb860cb935d34a339bdaa279ea8c1c415f773 ;;
  linux-arm64) size=2144954; sha=38dd46c77c54343f1ac252280dd6e9a83e2fd39d94f366a74d4ef8354806ac39 ;;
  android-amd64) size=2317489; sha=630a7ff374ac1a28b66709c337c11298adafdf54a45fb21b784778a152e0cee2 ;;
  android-arm64) size=2210778; sha=ebfb58b845db1103fbda31ebce132ad864a303749f13f9277b5cc605c0101ca8 ;;
esac
parent="$HOME/.local/share"
dest="$parent/darfinos-suite"
launcher="$bin/darfinos-suite"
[[ ! -e "$dest" && ! -L "$dest" ]] || die "Diretório existente: $dest. Nada sobrescrito."
[[ ! -e "$launcher" && ! -L "$launcher" ]] || die "Comando existente: $launcher. Nada sobrescrito."
mkdir -p -- "$parent" "$bin"
work=$(mktemp -d "$parent/.darfinos-suite.XXXXXXXX")
trap 'rm -rf -- "$work"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
mkdir "$work/install" "$work/install/app"
asset="darfinos-app-47437938438-$os-$arch.tar.gz"
printf 'Baixando DarfinOS Suite 0.1.0 (%s-%s)...\n' "$os" "$arch"
curl --proto '=https' --proto-redir '=https' --fail --silent --show-error --location \
  --retry 2 --connect-timeout 15 --max-time 180 --max-filesize "$size" \
  --output "$work/archive.tar.gz" "https://github.com/AlanDarfin/DarfinOS/releases/download/v0.1.0/$asset"
python3 - "$work/archive.tar.gz" "$work/install/app" "$size" "$sha" <<'PY'
import hashlib, pathlib, shutil, sys, tarfile
archive, dest = map(pathlib.Path, sys.argv[1:3])
if archive.stat().st_size != int(sys.argv[3]) or hashlib.sha256(archive.read_bytes()).hexdigest() != sys.argv[4]:
    sys.exit("Pacote não corresponde ao tamanho/SHA-256 publicado.")
seen = set()
total = 0
with tarfile.open(archive, "r:gz") as tar:
    for m in tar:
        p = pathlib.PurePosixPath(m.name)
        if not p.parts or p.is_absolute() or ".." in p.parts or not m.isfile() or p in seen or len(seen) >= 10000:
            sys.exit("Entrada de arquivo inválida.")
        seen.add(p)
        total += m.size
        if total > 160 * 1024 * 1024:
            sys.exit("Pacote expandido acima do limite.")
        target = dest.joinpath(*p.parts)
        target.parent.mkdir(parents=True, exist_ok=True)
        with tar.extractfile(m) as source, target.open("xb") as out:
            shutil.copyfileobj(source, out)
        target.chmod(0o700 if m.mode & 0o111 else 0o600)
required = ("darfinos", "DarfinOSInstallScript.sh", "DarfinOSInstallScript-TUI.py",
            "darfinos_suite.py", "darfinos_control.py", "darfinos_indie.py",
            "darfinos_go_bridge.py", "darfinos_go_catalog.py", "darfinos_recommended.py",
            "darfinos_update.py", "darfinos_profiles.py", "darfinos_integration.py",
            "darfinos_workspace.py", "darfinos_native_bridge.py")
if not all((dest / name).is_file() for name in required):
    sys.exit("Pacote incompleto.")
PY
"$work/install/app/darfinos" --help >/dev/null || die 'Binário incompatível.'
mkdir -p "$work/install"/{config,data,state,cache,bin}
cat >"$work/install/run-suite" <<'LAUNCHER'
#!/usr/bin/env bash
set -euo pipefail
base=$(dirname -- "$(readlink -f -- "$0")")
export DARFINOS_ROOT="$base/app" DARFINOS_NO_UPDATE=1 DARFINOS_AUTO_UPDATE=0
export XDG_CONFIG_HOME="$base/config" XDG_DATA_HOME="$base/data"
export XDG_STATE_HOME="$base/state" XDG_CACHE_HOME="$base/cache"
export DARFINOS_BIN_DIR="$base/bin"
exec "$base/app/darfinos" "$@"
LAUNCHER
chmod 700 "$work/install/run-suite"
# No clobber even if another invocation created the destination while downloading.
mv -T -n -- "$work/install" "$dest"
[[ ! -e "$work/install" ]] || die "Diretório existente: $dest. Nada sobrescrito."
ln -sT -- "$dest/run-suite" "$launcher" || die "Não foi possível criar $launcher; instalação isolada preservada em $dest."
printf '\nInstalado: %s\nComando: darfinos-suite\n' "$dest"
printf 'Caminho direto (se não estiver no PATH): %s\n' "$launcher"
printf '%s\n' 'O DarfinOS original não foi substituído. Nenhuma configuração de shell ou pacote do sistema foi alterado.' 'A suíte não é uma sandbox: ações explícitas de configuração do sistema ainda afetam o host.'
