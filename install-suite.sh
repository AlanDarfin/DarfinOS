#!/usr/bin/env bash
# Install or promote the published Suite with reversible user-local launchers. Never use sudo.
# Asset names, sizes and SHA-256 are pinned to the attested v0.1.0 release.
set -euo pipefail
umask 077
die(){ printf 'DarfinOS Suite: %s\n' "$*" >&2; exit 1; }
mode=replace
case "${1:-}" in
  "") ;;
  --replace) mode=replace ;;
  --parallel) mode=parallel ;;
  --rollback) mode=rollback ;;
  --help|-h)
    printf '%s\n' 'DarfinOS Suite 0.1.0 — instala como darfinos, com backup do comando anterior.' '  --parallel  mantém darfinos e instala darfinos-suite' '  --rollback  restaura o comando anterior sem remover dados' 'Sem sudo, sem alteração dos pacotes, temas ou shell.'
    exit 0 ;;
  *) die 'Argumento desconhecido.' ;;
esac
[[ $# -le 1 ]] || die 'Argumentos desconhecidos.'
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
# Only manage user-local launchers. Never delete a system package or follow
# an existing launcher to its target. Backups remain beside the original link,
# so even relative symlinks resolve to the same target.
activate() {
  python3 - "$mode" "$dest" "$bin" <<'PY'
import fcntl, os, pathlib, shutil, stat, sys, tempfile
mode, root, bindir = sys.argv[1], pathlib.Path(sys.argv[2]), pathlib.Path(sys.argv[3])
primary, parallel, backup = (bindir / n for n in ("darfinos", "darfinos-suite", "darfinos.before-suite"))
target = str(root / "run-suite")
def fail(message):
    sys.exit("DarfinOS Suite: " + message)
def exists(path):
    return os.path.lexists(path)
def managed(path):
    return path.is_symlink() and os.readlink(path) == target
def owned_launcher(path):
    st = path.lstat()
    if st.st_uid != os.getuid() or not (stat.S_ISREG(st.st_mode) or stat.S_ISLNK(st.st_mode)):
        fail("Comando não gerenciado pelo usuário: " + str(path))
    return st
def signature(st):
    return (st.st_dev, st.st_ino, st.st_mode, st.st_uid, st.st_mtime_ns, st.st_size)
if root.is_symlink() or not root.is_dir() or root.stat().st_uid != os.getuid():
    fail("Diretório da suíte inválido.")
if not (root / "run-suite").is_file() or (root / "run-suite").is_symlink():
    fail("Launcher da suíte inválido.")
lock = os.open(root / ".launcher.lock", os.O_CREAT | os.O_RDWR | os.O_NOFOLLOW, 0o600)
with os.fdopen(lock, "w") as handle:
    fcntl.flock(handle, fcntl.LOCK_EX)
    if mode == "rollback":
        if not managed(primary):
            fail("O comando darfinos atual não pertence a esta instalação; nada alterado.")
        if exists(backup):
            owned_launcher(backup)
            os.replace(backup, primary)
            print("Comando anterior restaurado:", primary)
        else:
            primary.unlink()
            print("Launcher da suíte removido; comandos anteriores no PATH foram preservados.")
        print("Dados e personalizações preservados:", root)
        sys.exit(0)
    if mode == "parallel":
        if not managed(parallel):
            if exists(parallel):
                fail("Comando existente: " + str(parallel))
            parallel.symlink_to(target)
        command = parallel
    else:
        if not managed(primary):
            if exists(backup):
                fail("Backup existente; não será sobrescrito: " + str(backup))
            if exists(primary):
                before = owned_launcher(primary)
                os.link(primary, backup, follow_symlinks=False)
                # The original stays in place until the new launcher is ready.
                if signature(primary.lstat()) != signature(before):
                    fail("Comando mudou durante a migração; backup preservado.")
                with tempfile.TemporaryDirectory(dir=bindir) as tmp:
                    link = pathlib.Path(tmp) / "darfinos"
                    link.symlink_to(target)
                    if signature(primary.lstat()) != signature(before):
                        fail("Comando mudou durante a migração; backup preservado.")
                    os.replace(link, primary)
                print("Backup do comando anterior:", backup)
            else:
                primary.symlink_to(target)
        if managed(parallel):
            parallel.unlink()
        command = primary
    print("Instalado:", root)
    print("Comando:", command.name)
    if shutil.which(command.name) != str(command):
        print("PATH não prioriza o novo comando. Use o caminho direto:", command)
    print("Nenhum pacote, tema ou configuração do shell foi alterado.")
    print("A suíte não é uma sandbox; ações explícitas podem alterar o host.")
PY
}
[[ ! -L "$dest" ]] || die "Diretório da suíte é um link; nada alterado."
if [[ "$mode" == rollback ]]; then
  activate
  exit 0
fi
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
# A previous parallel installation is reused only if its release files and
# launcher match the freshly checked official archive. Its data is untouched.
if [[ -e "$dest" ]]; then
  python3 - "$work/install" "$dest" <<'PY'
import filecmp, os, pathlib, sys
fresh, current = map(pathlib.Path, sys.argv[1:])
if current.is_symlink() or not current.is_dir() or current.stat().st_uid != os.getuid():
    sys.exit("Diretório existente não gerenciado.")
for src in [fresh / "run-suite", *(fresh / "app").rglob("*")]:
    rel = src.relative_to(fresh)
    dst = current / rel
    if any((current / pathlib.Path(*rel.parts[:i])).is_symlink() for i in range(1, len(rel.parts)+1)):
        sys.exit("Instalação existente contém link inesperado: " + str(rel))
    if src.is_dir():
        if not dst.is_dir():
            sys.exit("Instalação existente incompleta: " + str(rel))
    elif not dst.is_file() or not filecmp.cmp(src, dst, shallow=False):
        sys.exit("Arquivo da versão existente diverge; nada sobrescrito: " + str(rel))
print("Reutilizando a instalação oficial existente; dados preservados.")
PY
else
  mv -T -n -- "$work/install" "$dest"
  [[ ! -e "$work/install" ]] || die "Diretório existente: $dest. Nada sobrescrito."
fi
activate
