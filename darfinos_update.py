#!/usr/bin/env python3
"""User-owned updates: authenticated manifests, immutable snapshots and rollback."""
import argparse
import fcntl
import hashlib
import json
import os
from pathlib import Path, PurePosixPath
import platform
import re
import shutil
import subprocess
import sys
import tarfile
import tempfile
import urllib.request

ROOT = Path(__file__).resolve().parent
BASE = "https://github.com/AlanDarfin/DarfinOS/releases/latest/download/"
MAX_ARCHIVE = 64 * 1024 * 1024
MAX_EXPANDED = 160 * 1024 * 1024
REQUIRED = ("darfinos", "DarfinOSInstallScript.sh", "DarfinOSInstallScript-TUI.py",
            "darfinos_suite.py", "darfinos_control.py", "darfinos_indie.py",
            "darfinos_go_bridge.py", "darfinos_go_catalog.py", "darfinos_recommended.py", "darfinos_update.py")
RELEASE_REQUIRED = REQUIRED + ("darfinos_profiles.py", "darfinos_integration.py", "darfinos_mobile.py", "indie-catalog.json", "indie_extras.py", "indie_workflow.py", "indie_tweaks.py", "darfinos_workspace.py", "shell/darsh.bash", "shell/LICENSE.sloth-bash", "shell/darsh-starship.toml", "assets/darsh-banner.ppm", "darfinos_native_bridge.py")
SNAPSHOT = re.compile(r"(?:[a-f0-9]{40}|release-[1-9][0-9]{0,11}-[a-f0-9]{12})")


def locations():
    home = Path.home()
    data = Path(os.environ.get("XDG_DATA_HOME", home / ".local/share")) / "darfinos-app"
    config = Path(os.environ.get("XDG_CONFIG_HOME", home / ".config")) / "darfinos-app"
    prefix = os.environ.get("PREFIX", "")
    default_bin = Path(prefix) / "bin" if "/com.termux/" in prefix else home / ".local/bin"
    link = Path(os.environ.get("DARFINOS_BIN_DIR", default_bin)) / "darfinos"
    return data.resolve(), config.resolve(), link.absolute()


def target():
    arch = {"x86_64":"amd64", "aarch64":"arm64", "arm64":"arm64"}.get(platform.machine())
    if not arch:
        raise ValueError("Arquitetura ainda não suportada.")
    prefix = os.environ.get("PREFIX", "")
    os_name = "android" if "/com.termux/" in prefix and not Path("/etc/arch-release").exists() else "linux"
    return os_name + "-" + arch


def snapshot(path, data):
    path = path.resolve()
    if path.parent != (data / "versions").resolve() or not SNAPSHOT.fullmatch(path.name):
        raise ValueError("Snapshot não gerenciado.")
    if not all((path / x).is_file() and not (path / x).is_symlink() for x in REQUIRED):
        raise ValueError("Snapshot incompleto.")
    return path


def current(data, link):
    if not link.is_symlink():
        raise ValueError("Instalação não gerenciada; use o instalador ou o gerenciador de pacotes.")
    if link.resolve().name != "darfinos":
        raise ValueError("Link de instalação inválido.")
    return snapshot(link.resolve().parent, data)


def seq(path):
    return int(path.name.split("-")[1]) if path.name.startswith("release-") else 0


def atomic_link(link, value):
    with tempfile.TemporaryDirectory(dir=link.parent) as tmp:
        stage = Path(tmp) / "link"
        stage.symlink_to(value)
        os.replace(stage, link)


def fetch(name, limit, base=BASE):
    # Only fixed names from the official release endpoint.
    if not re.fullmatch(r"[A-Za-z0-9_.-]+", name):
        raise ValueError("Nome de asset inválido.")
    req = urllib.request.Request(base + name, headers={"User-Agent":"DarfinOS-Updater"})
    with urllib.request.urlopen(req, timeout=5) as response:
        if not response.geturl().startswith("https://"):
            raise ValueError("Redirecionamento inseguro.")
        body = response.read(limit+1)
    if len(body)>limit:
        raise ValueError("Asset acima do limite.")
    return body


PREVIEW_API="https://api.github.com/repos/AlanDarfin/DarfinOS/releases?per_page=30"
PREVIEW_WORKFLOW="AlanDarfin/DarfinOS/.github/workflows/go-package.yml"


def preview_base(architecture):
    request=urllib.request.Request(PREVIEW_API,headers={"User-Agent":"DarfinOS-Updater","Accept":"application/vnd.github+json"})
    with urllib.request.urlopen(request,timeout=8) as response:
        raw=response.read(4*1024*1024+1)
    if len(raw)>4*1024*1024: raise ValueError("Lista de releases muito grande.")
    for release in json.loads(raw):
        tag=release.get("tag_name","")
        eligible=(release.get("prerelease") and re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+-rc[0-9]+",tag)) or (not release.get("prerelease") and tag=="v0.1.0")
        if not release.get("draft") and eligible:
            names={a.get("name") for a in release.get("assets",[])}
            if "darfinos-preview-"+architecture+".json" in names:
                return "https://github.com/AlanDarfin/DarfinOS/releases/download/"+tag+"/"
    raise ValueError("Nenhuma prévia autenticável publicada para esta arquitetura.")


def verified_preview(raw, architecture):
    if not shutil.which("gh"): raise ValueError("Instale GitHub CLI (gh) para verificar a procedência.")
    with tempfile.TemporaryDirectory() as tmp:
        manifest=Path(tmp)/"manifest.json";manifest.write_bytes(raw)
        result=subprocess.run(["gh","attestation","verify",str(manifest),"--repo","AlanDarfin/DarfinOS",
                               "--signer-workflow",PREVIEW_WORKFLOW,"--source-ref","refs/heads/main",
                               "--deny-self-hosted-runners"],capture_output=True,timeout=35)
        if result.returncode: raise ValueError("Atestado Sigstore não verificável; nenhuma instalação foi feita. Verifique gh auth status.")
    return validate_manifest(raw,architecture)


def validate_manifest(raw, architecture):
    obj=json.loads(raw)
    n=obj.get("sequence")
    if obj.get("schema")!=1 or type(n) is not int or not 0<n<10**12 or obj.get("target")!=architecture:
        raise ValueError("Manifesto incompatível.")
    if obj.get("asset")!=f"darfinos-app-{n}-{architecture}.tar.gz":
        raise ValueError("Asset não corresponde ao manifesto.")
    if not re.fullmatch(r"[a-f0-9]{64}",obj.get("sha256","")):
        raise ValueError("SHA-256 inválido.")
    size=obj.get("size")
    if type(size) is not int or not 0<size<=MAX_ARCHIVE:
        raise ValueError("Tamanho inválido.")
    return obj


def verified_manifest(key, architecture):
    name="darfinos-update-"+architecture+".json"
    raw=fetch(name,32768)
    signature=fetch(name+".sig",1024)
    return verify_manifest(raw, signature, key, architecture)


def verify_manifest(raw, signature, key, architecture):
    if len(signature)!=64:
        raise ValueError("Assinatura Ed25519 inválida.")
    with tempfile.TemporaryDirectory() as tmp:
        msg=Path(tmp)/"manifest";sig=Path(tmp)/"sig"
        msg.write_bytes(raw);sig.write_bytes(signature)
        result=subprocess.run(["openssl","pkeyutl","-verify","-pubin","-inkey",str(key),
                               "-rawin","-in",str(msg),"-sigfile",str(sig)],
                              capture_output=True,timeout=8)
        if result.returncode:
            raise ValueError("Assinatura do manifesto não confiável.")
    return validate_manifest(raw,architecture)


def extract(blob, stage):
    import io
    total=0
    seen=set()
    with tarfile.open(fileobj=io.BytesIO(blob),mode="r:gz") as tar:
        for member in tar:
            name=PurePosixPath(member.name)
            if name.is_absolute() or ".." in name.parts or not name.parts or name in seen or len(seen)>=8000:
                raise ValueError("Caminho de arquivo inválido.")
            seen.add(name)
            dest=stage.joinpath(*name.parts)
            if member.isdir():
                dest.mkdir(parents=True,exist_ok=True)
                continue
            if not member.isfile() or member.size<0:
                raise ValueError("Links e arquivos especiais proibidos.")
            total+=member.size
            if total>MAX_EXPANDED:
                raise ValueError("Arquivo expandido acima do limite.")
            dest.parent.mkdir(parents=True,exist_ok=True)
            source=tar.extractfile(member)
            if source is None: raise ValueError("Arquivo inválido.")
            with source, dest.open("xb") as out:
                shutil.copyfileobj(source,out)
            dest.chmod(0o755 if member.mode & 0o111 else 0o644)
    if not all((stage/x).is_file() for x in RELEASE_REQUIRED):
        raise ValueError("Release incompleta.")


def same_tree(left,right):
    """Reuse a retained release only if it matches the verified archive exactly."""
    def inventory(root):
        result={}
        for p in root.rglob("*"):
            if p.is_symlink() or not (p.is_dir() or p.is_file()):
                raise ValueError("Snapshot contém arquivo não permitido.")
            relative=p.relative_to(root).as_posix()
            if p.is_file():
                h=hashlib.sha256()
                with p.open("rb") as stream:
                    for block in iter(lambda:stream.read(65536),b""): h.update(block)
                result[relative]=(h.hexdigest(),p.stat().st_mode & 0o777)
        return result
    return inventory(left)==inventory(right)


def update(data,config,link,mode):
    active=current(data,link)
    if active!=ROOT:
        if mode=="startup": return {"message":"Snapshot diferente do executável; atualização ignorada."}
        raise ValueError("Use o executável da instalação gerenciada.")
    key=config/"update-public.pem"
    preview=(config/"preview-channel").is_file() and not key.is_file()
    if not key.is_file() and not preview:
        if mode=="startup": return {"message":""}
        raise ValueError("Chave pública oficial ainda não configurada. Canal de prévia requer adesão explícita.")
    if mode=="startup" and (config/"pause-updates").exists():
        return {"message":"Atualizações automáticas pausadas."}
    architecture=target()
    base=preview_base(architecture) if preview else BASE
    manifest=verified_preview(fetch("darfinos-preview-"+architecture+".json",32768,base),architecture) if preview else verified_manifest(key,architecture)
    high=data/"highest-sequence"
    highest=int(high.read_text()) if high.exists() else seq(active)
    n=manifest["sequence"]
    if n<max(seq(active),highest):
        raise ValueError("Manifesto antigo; atualização recusada.")
    if n<=seq(active):
        return {"message":"DarfinOS está atualizado."}
    if mode=="check":
        return {"message":f"Atualização autenticada disponível: {n}."}
    if mode=="startup" and n<=highest:
        return {"message":"Versão já recebida; use update install para reaplicar."}
    blob=fetch(manifest["asset"],manifest["size"],base) if preview else fetch(manifest["asset"],manifest["size"])
    if len(blob)!=manifest["size"] or hashlib.sha256(blob).hexdigest()!=manifest["sha256"]:
        raise ValueError("Integridade do pacote inválida.")
    destination=data/"versions"/f"release-{n}-{manifest['sha256'][:12]}"
    with tempfile.TemporaryDirectory(dir=data/"versions",prefix=".update-") as tmp:
        stage=Path(tmp)/"content";stage.mkdir()
        extract(blob,stage)
        if destination.is_symlink() or (destination.exists() and not destination.is_dir()):
            raise ValueError("Destino inválido.")
        subprocess.run([str(stage/"darfinos"),"--help"],check=True,capture_output=True,timeout=10)
        if destination.exists():
            if not same_tree(stage,destination): raise ValueError("Snapshot retido diverge do pacote autenticado.")
        else:
            os.rename(stage,destination)
    snapshot(destination,data)
    atomic_link(data/"previous",active)
    # Record the accepted sequence before switching; no downgrade on a failed write.
    with tempfile.NamedTemporaryFile(dir=data,mode="w",delete=False) as tmp:
        tmp.write(str(n)); name=tmp.name
    os.replace(name,high)
    atomic_link(link,destination/"darfinos")
    return {"message":f"DarfinOS atualizado para a release {n}.","restart":str(destination/"darfinos")}


def rollback(data,config,link):
    active=current(data,link)
    if active!=ROOT: raise ValueError("Execute o DarfinOS da instalação gerenciada.")
    previous=data/"previous"
    if not previous.is_symlink():
        raise ValueError("Nenhum snapshot anterior registrado.")
    old=snapshot(previous.resolve(),data)
    if old==active:
        raise ValueError("Snapshot anterior coincide com o atual.")
    subprocess.run([str(old/"darfinos"),"--help"],check=True,capture_output=True,timeout=10)
    config.mkdir(parents=True,exist_ok=True)
    (config/"pause-updates").touch()
    atomic_link(link,old/"darfinos")
    atomic_link(previous,active)
    return {"message":"Rollback concluído. Atualizações automáticas pausadas."}


def bootstrap(data,config,link,key=None,directory=None,preview=False):
    """Explicit first install from a reviewed bootstrap and independently trusted key."""
    if shutil.which("python3") is None or shutil.which("gh" if preview else "openssl") is None:
        raise ValueError("Instale Python 3 e "+("GitHub CLI (gh)" if preview else "OpenSSL")+" pelo gerenciador nativo.")
    if preview and (key is not None or directory is not None): raise ValueError("Prévia online não usa chave Ed25519 nem diretório offline.")
    if not preview and key is None: raise ValueError("Informe --key ou --preview explicitamente.")
    keybytes=key.read_bytes() if key is not None else b""
    if not preview and (not keybytes or len(keybytes)>16384): raise ValueError("Chave pública inválida.")
    architecture=target()
    name=("darfinos-preview-" if preview else "darfinos-update-")+architecture+".json"
    # Trust is provided by the caller, never downloaded alongside the package.
    config.mkdir(parents=True,exist_ok=True,mode=0o700)
    data.mkdir(parents=True,exist_ok=True,mode=0o700)
    (data/"versions").mkdir(exist_ok=True,mode=0o700)
    link.parent.mkdir(parents=True,exist_ok=True)
    with (data/"update.lock").open("a") as lock:
        fcntl.flock(lock,fcntl.LOCK_EX|fcntl.LOCK_NB)
        trusted=config/"update-public.pem"
        if preview and trusted.exists(): raise ValueError("Instalação estável provisionada; prévia não permitida.")
        if not preview and (config/"preview-channel").exists(): raise ValueError("Canal de prévia provisionado; migração de confiança exige revisão manual.")
        if trusted.exists() and trusted.read_bytes()!=keybytes:
            raise ValueError("Chave diferente da chave já provisionada.")
        if link.exists() or link.is_symlink():
            raise ValueError("Comando existente: use update install na instalação gerenciada.")
        base=preview_base(architecture) if preview else BASE
        def obtain(asset,limit):
            if directory is None: return fetch(asset,limit,base) if preview else fetch(asset,limit)
            path=directory/asset
            if not path.is_file() or path.stat().st_size>limit: raise ValueError("Asset local inválido: "+asset)
            with path.open("rb") as f: result=f.read(limit+1)
            if len(result)>limit: raise ValueError("Asset acima do limite.")
            return result
        with tempfile.TemporaryDirectory(dir=data/"versions",prefix=".bootstrap-") as tmp:
            temp=Path(tmp)
            if preview: manifest=verified_preview(obtain(name,32768),architecture)
            else:
                copied=temp/"trusted.pem";copied.write_bytes(keybytes)
                manifest=verify_manifest(obtain(name,32768),obtain(name+".sig",1024),copied,architecture)
            n=manifest["sequence"]
            high=data/"highest-sequence"
            if high.exists() and n<int(high.read_text()): raise ValueError("Release anterior à já aceita.")
            blob=obtain(manifest["asset"],manifest["size"])
            if len(blob)!=manifest["size"] or hashlib.sha256(blob).hexdigest()!=manifest["sha256"]:
                raise ValueError("Integridade inválida.")
            stage=temp/"content";stage.mkdir()
            extract(blob,stage)
            destination=data/"versions"/f"release-{n}-{manifest['sha256'][:12]}"
            if destination.exists(): raise ValueError("Snapshot existente; não será sobrescrito.")
            subprocess.run([str(stage/"darfinos"),"--help"],check=True,capture_output=True,timeout=10)
            os.rename(stage,destination)
        if preview:
            (config/"preview-channel").touch(mode=0o600)
        elif not trusted.exists():
            with trusted.open("xb") as f: f.write(keybytes)
            trusted.chmod(0o600)
        with tempfile.NamedTemporaryFile(dir=data,mode="w",delete=False) as f:
            f.write(str(n)); high_tmp=f.name
        os.replace(high_tmp,high)
        # Do not overwrite a command installed by another program.
        link.symlink_to(destination/"darfinos")
    return {"message":"Instalado: "+str(link)+". Adicione o diretório ao PATH se necessário."}


def main(argv=None):
    p=argparse.ArgumentParser(description="DarfinOS updater")
    p.add_argument("action",nargs="?",default="check",choices=("startup","check","install","rollback","pause","resume","bootstrap"))
    p.add_argument("--key",type=Path,help="Chave Ed25519 pública obtida por canal confiável.")
    p.add_argument("--directory",type=Path,help="Diretório local de assets assinados (offline).")
    p.add_argument("--preview",action="store_true",help="Adesão explícita ao canal prévia autenticado por Sigstore/GitHub CLI.")
    args=p.parse_args(argv)
    try:
        data,config,link=locations()
        if os.geteuid()==0:
            raise ValueError("Não execute atualizador como root.")
        if args.action=="bootstrap":
            result=bootstrap(data,config,link,args.key,args.directory,args.preview)
        elif args.key or args.directory or args.preview: raise ValueError("--key e --directory são exclusivos de bootstrap.")
        elif args.action in ("pause","resume"):
            config.mkdir(parents=True,exist_ok=True)
            flag=config/"pause-updates"
            if args.action=="pause": flag.touch()
            else: flag.unlink(missing_ok=True)
            result={"message":"Preferência salva."}
        elif args.action=="startup" and (not link.is_symlink() or not ((config/"update-public.pem").is_file() or (config/"preview-channel").is_file())):
            result={"message":""}
        else:
            # No privileged changes; serialize checks and switches.
            current(data,link)
            with (data/"update.lock").open("a") as lock:
                fcntl.flock(lock,fcntl.LOCK_EX|fcntl.LOCK_NB)
                result=rollback(data,config,link) if args.action=="rollback" else update(data,config,link,args.action)
        print(json.dumps(result,ensure_ascii=False) if args.action=="startup" else result["message"])
        return 0
    except (OSError,ValueError,TypeError,KeyError,AttributeError,tarfile.TarError,subprocess.SubprocessError) as exc:
        result={"message":"Atualização não aplicada: "+str(exc)}
        if args.action=="startup":
            print(json.dumps(result,ensure_ascii=False));return 0
        print(result["message"],file=sys.stderr);return 1


if __name__=="__main__":
    sys.exit(main())
