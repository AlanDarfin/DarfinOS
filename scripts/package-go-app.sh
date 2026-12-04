#!/usr/bin/env bash
# Build unsigned release candidates from one reviewed commit. Never publish here.
set -euo pipefail
cd "$(dirname "$0")/.."
seq="${1:-}"
target="${2:-}"
[[ "$seq" =~ ^[1-9][0-9]{0,11}$ ]] || { echo "sequence positiva obrigatória" >&2; exit 2; }
case "$target" in linux-amd64|linux-arm64|android-amd64|android-arm64) ;; *) exit 2;; esac
[[ -z $(git status --porcelain --untracked-files=no) ]] || { echo "Checkout modificado" >&2; exit 2; }
root=$PWD
stage=$(mktemp -d)
trap 'rm -rf -- "$stage"' EXIT
git archive HEAD | tar -xf - -C "$stage"
rm -rf -- "$stage/.github" "$stage/tests"
export GOOS="${target%-*}" GOARCH="${target#*-}" CGO_ENABLED=0
if [[ "$GOOS" == android ]]; then
  ndk="${ANDROID_NDK_HOME:-${ANDROID_NDK_LATEST_HOME:-}}"
  [[ -n "$ndk" ]] || { echo "Android NDK requerido" >&2; exit 2; }
  triple=aarch64-linux-android
  [[ "$GOARCH" == amd64 ]] && triple=x86_64-linux-android
  export CGO_ENABLED=1 CC="$ndk/toolchains/llvm/prebuilt/linux-x86_64/bin/${triple}24-clang"
  [[ -x "$CC" ]] || exit 2
fi
(cd "$stage/go-app" && go mod tidy && go mod verify && go build -buildvcs=false -trimpath -ldflags "-s -w" -o "$stage/darfinos" .)
mkdir -p "$root/dist"
name="darfinos-app-$seq-$target.tar.gz"
manifest="darfinos-update-$target.json"
[[ ! -e "$root/dist/$name" && ! -e "$root/dist/$manifest" ]] || exit 2
# Use only regular files, no link entries, and normalize archive metadata.
python3 - "$stage" "$root/dist/$name" "$seq" "$target" "$root/dist/$manifest" <<'PY'
import gzip,hashlib,json,os,sys,tarfile
from pathlib import Path
stage,output=map(Path,sys.argv[1:3])
sequence=int(sys.argv[3]); target=sys.argv[4]; manifest=Path(sys.argv[5])
with output.open("xb") as raw,gzip.GzipFile(filename="",mode="wb",fileobj=raw,mtime=0) as gz,tarfile.open(fileobj=gz,mode="w") as tar:
    for path in sorted(stage.rglob("*")):
        if path.is_symlink() or not (path.is_file() or path.is_dir()):
            raise ValueError("Arquivo não permitido: "+str(path))
        if path.is_dir(): continue
        info=tar.gettarinfo(str(path),arcname=path.relative_to(stage).as_posix())
        info.uid=info.gid=0;info.uname=info.gname="";info.mtime=0
        with path.open("rb") as f:tar.addfile(info,f)
blob=output.read_bytes()
if len(blob)>64*1024*1024: raise ValueError("Pacote acima do limite")
manifest.write_text(json.dumps({"schema":1,"sequence":sequence,"target":target,"asset":output.name,"sha256":hashlib.sha256(blob).hexdigest(),"size":len(blob)},sort_keys=True)+"\n")
PY
cp "$stage/go-app/go.sum" "$root/dist/go-$target.sum"
echo "Candidato NÃO ASSINADO: dist/$name"
