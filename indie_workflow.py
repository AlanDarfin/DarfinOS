"""Indie V6 workflow and desktop integrations; standard library only."""
from __future__ import annotations
import argparse
import datetime
import fcntl
import json
import os
import re
from pathlib import Path
import shlex
import shutil
import signal
import subprocess
import sys

import darfinos_indie as core
import indie_extras as extras

SERVICES={"syncthing.service","ollama.service","docker.service","podman.service"}
LAUNCH={"lsfg-vk":["lsfg-vk-ui"],"goverlay":["goverlay"],"protonup-qt":["protonup-qt"],"lutris":["lutris"],"heroic":["heroic"],"atuin":["atuin","search","--interactive"],"television":["tv"],"zellij":["zellij"],
        "superfile":["spf"],"nushell":["nu"],"glow":["glow"],"wishlist":["wishlist"],
        "impala":["impala"],"bluetui":["bluetui"],"wiremix":["wiremix"],
        "systemctl-tui":["systemctl-tui"],"dua":["dua","interactive"],"lazyjournal":["lazyjournal"],
        "taskwarrior":["task","list"],"ghostty":["ghostty"],"zed":["zed"],"helix":["hx"],
        "localsend":["localsend"],"rmpc":["rmpc"],"cava":["cava"],"newsboat":["newsboat"],
        "posting":["posting"],"gh-dash":["gh","dash"],"musikcube":["musikcube"],"visidata":["vd"],
        "harlequin":["harlequin"]}
MARKER=extras.MARKER

def state(name, create=False):
    root=Path.home()/".local/state/darfinos-indie"
    if create:
        root=core.safe_dir(root)
        root.chmod(0o700)
    else:
        for parent in (root,root.parent,root.parent.parent):
            if parent.is_symlink():
                raise ValueError("Diretório de estado simbólico")
    return root/name

def read_state(path, default):
    if path.is_symlink() or (path.exists() and (not path.is_file() or path.stat().st_uid!=os.getuid())):
        raise ValueError("Estado inseguro")
    if not path.exists():
        return default
    raw=path.read_text(encoding="utf-8")
    if not raw.startswith(MARKER):
        raise ValueError("Estado não gerenciado")
    data=json.loads(raw[len(MARKER):])
    if not isinstance(data,dict):
        raise ValueError("Estado inválido")
    return data

def save_state(path,data):
    extras.write_managed(path,MARKER+json.dumps(data,ensure_ascii=False,indent=2)+"\n",marker=MARKER)

def game_lock():
    fd=os.open(state("game.lock",True),os.O_CREAT|os.O_RDWR|os.O_NOFOLLOW,0o600)
    try:
        if os.fstat(fd).st_uid!=os.getuid():
            raise ValueError("Lock externo")
        fcntl.flock(fd,fcntl.LOCK_EX|fcntl.LOCK_NB)
    except BaseException:
        os.close(fd)
        raise
    return fd

def service(unit,action):
    if unit not in SERVICES or action not in ("is-active","stop","start"):
        raise ValueError("Serviço/ação não autorizado")
    return core.query(["systemctl","--user",action,unit],30)

def game_plan(units,argv):
    if core.distro() not in ("arch","cachyos","omarchy") or os.geteuid()==0:
        raise ValueError("Requer sessão systemd de usuário, sem root")
    if not argv or not units or any(x not in SERVICES for x in units):
        raise ValueError("Informe serviços permitidos e comando de jogo")
    entries=[]
    for unit in dict.fromkeys(units):
        result=service(unit,"is-active")
        if not result or result.stdout.strip() not in ("active","inactive","failed","unknown"):
            raise ValueError("Estado indisponível: "+unit)
        entries.append({"unit":unit,"active":result.stdout.strip()=="active"})
    return {"services":entries,"command":list(argv),"note":"Só serviços de usuário selecionados. Containers e sincronização podem ser afetados."}

def restore_game(path,pending):
    remaining=[]
    for unit in reversed(pending):
        result=service(unit,"start")
        if not result or result.returncode:
            remaining.append(unit)
    save_state(path,{"pending":list(reversed(remaining))})
    return remaining

def game_run(units,argv,apply=False):
    report=game_plan(units,argv)
    print(json.dumps(report,ensure_ascii=False,indent=2))
    if not apply:
        return 0
    extras.systemd_ready()
    if not core.confirm("JOGAR"):
        return 1
    fd=game_lock()
    handlers={}
    try:
        path=state("game.json",True)
        if read_state(path,{"pending":[]}).get("pending"):
            raise ValueError("Recuperação pendente: game recover --apply")
        # Refresh service state after consent; never stop an unreviewed service.
        refreshed=game_plan(units,argv)
        if refreshed!=report:
            raise ValueError("Estado mudou; revise novamente")
        pending=[]
        def interrupt(signum,frame):
            raise KeyboardInterrupt
        for sig in (signal.SIGTERM,signal.SIGHUP):
            handlers[sig]=signal.signal(sig,interrupt)
        try:
            for item in report["services"]:
                if item["active"]:
                    pending.append(item["unit"])
                    save_state(path,{"pending":pending})
                    result=service(item["unit"],"stop")
                    if not result or result.returncode:
                        raise ValueError("Falha ao pausar "+item["unit"])
            return subprocess.run(argv,check=False).returncode
        finally:
            for sig in handlers:
                signal.signal(sig,signal.SIG_IGN)
            if restore_game(path,pending):
                raise ValueError("Restauração incompleta; execute game recover --apply")
    finally:
        for sig,handler in handlers.items():
            signal.signal(sig,handler)
        os.close(fd)

def game_recover(apply=False):
    path=state("game.json")
    pending=read_state(path,{"pending":[]}).get("pending",[])
    if not isinstance(pending,list) or any(x not in SERVICES for x in pending):
        raise ValueError("Journal inválido")
    print(json.dumps({"pending":pending},ensure_ascii=False))
    if not apply or not pending:
        return 0
    extras.systemd_ready()
    if not core.confirm("RESTAURAR"):
        return 1
    fd=game_lock()
    try:
        if read_state(path,{"pending":[]}).get("pending")!=pending:
            raise ValueError("Journal mudou; revise novamente")
        return 1 if restore_game(path,pending) else 0
    finally:
        os.close(fd)

def dotfiles_review(folder):
    root=Path(folder).expanduser().resolve(strict=True)
    if not root.is_dir() or not root.is_relative_to(Path.home().resolve()):
        raise ValueError("Escolha repositório dentro de HOME")
    git=shutil.which("git")
    if not git:
        raise ValueError("Git indisponível")
    result=core.query([git,"-C",str(root),"rev-parse","--show-toplevel"])
    if not result or result.returncode or Path(result.stdout.strip()).resolve()!=root:
        raise ValueError("Informe a raiz exata do repositório")
    status=core.query([git,"--no-optional-locks","-C",str(root),"status","--porcelain=v1","-uno"])
    if not status or status.returncode:
        raise ValueError("Git status indisponível")
    return {"tracked_changes":len(status.stdout.splitlines()),"clean_tracked":not bool(status.stdout.strip()),
            "note":"Sem exibir conteúdo, remoto ou tokens; nenhum commit/push automático."}


def sync_plan(folder,direction):
    root=Path(folder).expanduser().resolve(strict=True)
    status=dotfiles_review(root)
    if not status["clean_tracked"]:
        raise ValueError("Revise e confirme suas alterações no Git antes de sincronizar")
    git=shutil.which("git")
    def read(*args):
        result=core.query([git,"-C",str(root),*args])
        if not result or result.returncode:
            raise ValueError("Repositório ou upstream indisponível")
        return result.stdout.strip()
    # Refuse detached HEAD, implicit destinations, and external transport helpers.
    branch=read("symbolic-ref","--quiet","--short","HEAD")
    remote=read("config","--get","branch."+branch+".remote")
    merge=read("config","--get","branch."+branch+".merge")
    if not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_.-]*",remote) or not merge.startswith("refs/heads/"):
        raise ValueError("Configure um remoto e upstream explícitos")
    if not read("check-ref-format","--normalize",merge)==merge:
        raise ValueError("Upstream inválido")
    urls=read("remote","get-url",*(["--push"] if direction=="push" else []), "--all",remote).splitlines()
    if len(urls)!=1 or not re.match(r"^(https://[^/\s]+/|ssh://[^/\s]+/|[A-Za-z0-9._-]+@[A-Za-z0-9.-]+:)",urls[0]):
        raise ValueError("Somente um remoto HTTPS/SSH explícito é suportado")
    if any(c in urls[0] for c in "\r\n\0"):
        raise ValueError("URL inválida")
    if direction not in ("pull","push"):
        raise ValueError("Direção inválida")
    common=[git,"-C",str(root),"-c","protocol.allow=never","-c","protocol.https.allow=always","-c","protocol.ssh.allow=always"]
    command=common+(["pull","--ff-only","--no-recurse-submodules",remote,merge] if direction=="pull" else ["push","--no-follow-tags","--recurse-submodules=no",remote,"HEAD:"+merge])
    # Keep remote URL private in output. The fingerprint detects changed destination.
    import hashlib
    return {"branch":branch,"remote":remote,"upstream":merge,"direction":direction,
            "remote_sha256":hashlib.sha256(urls[0].encode()).hexdigest(),"head":read("rev-parse","HEAD"),
            "command":command,"note":"Somente commits existentes; sem force, commit, stage ou envio automático. Revise histórico e remoto, inclusive segredos."}

def dotfiles_sync(folder,direction,apply=False):
    report=sync_plan(folder,direction)
    print(json.dumps(report,ensure_ascii=False,indent=2))
    if not apply:
        return 0
    if not core.confirm("SINCRONIZAR"):
        return 1
    if sync_plan(folder,direction)!=report:
        raise ValueError("Branch, destino ou HEAD mudou; revise novamente")
    return subprocess.run(report["command"],check=False).returncode

def fish_quote(value):
    if any(c in value for c in "\n\r\0"):
        raise ValueError("Caminho inválido")
    return "'"+value.replace("\\","\\\\").replace("'","\\'")+"'"

def palette_files(name):
    data=extras.theme_preview(name)
    root=core.safe_dir(Path.home()/".config/darfinos/indie-themes"/name)
    for filename,content in data["files"].items():
        extras.write_managed(root/filename,MARKER+content,marker=MARKER)
    return root

def theme_fish():
    preview=current_theme()
    if not preview:
        return 0
    path=Path.home()/".config/darfinos/indie-themes"/preview["name"]/"starship.toml"
    if path.is_file() and not path.is_symlink():
        print("set -gx STARSHIP_CONFIG "+fish_quote(str(path)))
    print(preview["files"]["fish-colors.fish"],end="")
    return 0

def theme_hook(enable=True,apply=False):
    dest=Path.home()/".config/fish/conf.d/99-darfinos-indie-theme.fish"
    runtime,contents=extras.runtime_snapshot()
    data=MARKER+"if status is-interactive\n    "+fish_quote(sys.executable)+" "+fish_quote(str(runtime/"darfinos_indie.py"))+" theme-fish | source\nend\n"
    print(json.dumps({"path":str(dest),"enable":enable,"content":data if enable else None},ensure_ascii=False))
    if not apply:
        return 0
    if not core.confirm("GANCHO"):
        return 1
    root=core.safe_dir(dest.parent)
    if dest.exists() or dest.is_symlink():
        extras.inspect_managed(dest)
    if not enable:
        dest.unlink(missing_ok=True)
        return 0
    runtime=core.safe_dir(runtime)
    runtime.chmod(0o700)
    for name,content in contents.items():
        extras.write_managed(runtime/name,content,exact=True)
    extras.write_managed(root/dest.name,data,marker=MARKER)
    return 0

def theme_select(day,night=None,apply=False):
    if day not in extras.PALETTES or (night and night not in extras.PALETTES):
        raise ValueError("Paleta desconhecida")
    selection={"day":day,"night":night}
    print(json.dumps(selection,ensure_ascii=False))
    if apply:
        if not core.confirm("TEMA"):
            return 1
        palette_files(day)
        if night and night!=day: palette_files(night)
        path=state("theme.json",True)
        old=read_state(path,{"current":None})
        save_state(path,{"current":selection,"previous":old.get("current")})
    return 0

def theme_restore(apply=False):
    path=state("theme.json")
    old=read_state(path,{"current":None,"previous":None})
    print(json.dumps({"restore":old.get("previous")}))
    if apply:
        if not core.confirm("RESTAURAR"):
            return 1
        save_state(state("theme.json",True),{"current":old.get("previous"),"previous":old.get("current")})
    return 0

def current_theme(hour=None):
    data=read_state(state("theme.json"),{"current":None}).get("current")
    if not data:
        return None
    hour=datetime.datetime.now().hour if hour is None else hour
    name=(data.get("night") if hour>=19 or hour<7 else data.get("day")) or data.get("day")
    return extras.theme_preview(name)

def launch_plan(ident):
    if ident not in LAUNCH:
        raise ValueError("Ação não cadastrada")
    item=next(x for x in core.catalog()["tools"] if x["id"]==ident)
    if core.distro() not in item["distros"]:
        raise ValueError("Ferramenta incompatível")
    argv=LAUNCH[ident]
    executable=shutil.which(argv[0])
    if not executable or any(not shutil.which(x) for x in item["requires"]):
        raise ValueError("Ferramenta ou requisito indisponível")
    return [executable,*argv[1:]]

def launch(ident,apply=False):
    argv=launch_plan(ident)
    print(shlex.join(argv))
    if not apply:
        return 0
    if os.geteuid()==0:
        raise ValueError("Não execute como root")
    return subprocess.run(argv,check=False).returncode

def desktop_quote(value):
    if any(c in value for c in "\n\r\0"):
        raise ValueError("Caminho inválido")
    return '"'+value.replace("\\","\\\\\\\\").replace('"','\\\\"').replace(chr(96),"\\\\"+chr(96)).replace("$","\\\\$").replace("%","%%")+'"'

def desktop_entry(python,script):
    prefix=desktop_quote(str(python))+" "+desktop_quote(str(script))
    return (MARKER+"[Desktop Entry]\nType=Application\nName=DarfinOS Indie Workstation\nComment=Ferramentas e automações locais\nIcon=utilities-terminal\nTerminal=true\nCategories=System;Utility;\nExec="+prefix+" hub\nActions=GamingHealth;LosslessScaling;\n"
            +"\n[Desktop Action GamingHealth]\nName=Diagnóstico de jogos\nExec="+prefix+" gaming-console\n"
            +"\n[Desktop Action LosslessScaling]\nName=Configurar LSFG-VK\nExec="+prefix+" launch lsfg-vk --apply\n")

def desktop_install(apply=False):
    if core.distro() not in ("arch","cachyos","omarchy"):
        raise ValueError("Atalho gráfico indisponível neste ambiente")
    runtime,contents=extras.runtime_snapshot()
    data=desktop_entry(sys.executable,runtime/"darfinos_indie.py")
    dest=Path.home()/".local/share/applications/darfinos-indie.desktop"
    print(json.dumps({"path":str(dest),"entry":data},ensure_ascii=False))
    if not apply:
        return 0
    if not core.confirm("ATALHO"):
        return 1
    folder=core.safe_dir(dest.parent)
    if dest.exists() or dest.is_symlink():
        extras.inspect_managed(dest)
    runtime=core.safe_dir(runtime)
    runtime.chmod(0o700)
    for name,content in contents.items():
        extras.write_managed(runtime/name,content,exact=True)
    extras.write_managed(folder/dest.name,data,marker=MARKER)
    return 0

def hub():
    if not sys.stdin.isatty() or not sys.stdout.isatty():
        raise ValueError("Hub requer terminal")
    platform=core.distro()
    if platform not in core.SUPPORTED:
        raise ValueError("Distribuição não suportada")
    while True:
        items=[x for x in core.catalog()["tools"] if x["id"] in LAUNCH and platform in x["distros"] and shutil.which(LAUNCH[x["id"]][0])]
        print("\nDARFINOS / INDIE WORKSTATION")
        for i,item in enumerate(items,1):
            print(f"{i:2}. {item['title']:<20} {item['group']}")
        print("0. Sair\nD. Diagnóstico de serviços\nA. Automações\nC. Catálogo\nG. Diagnóstico de jogos")
        try:
            key=input("> ").strip().lower()
            if key in ("0","q",""): return 0
            if key=="d": print(json.dumps(extras.diagnose("services"),ensure_ascii=False,indent=2))
            elif key=="a": print(json.dumps(core.task_list(),ensure_ascii=False,indent=2))
            elif key=="g": print(json.dumps(gaming_health(),ensure_ascii=False,indent=2))
            elif key=="c":
                for item in core.catalog()["tools"]:
                    print(item["id"],"·",item["description"])
            elif key.isdigit() and 1<=int(key)<=len(items):
                launch(items[int(key)-1]["id"],True)
        except (ValueError,OSError) as exc:
            print(str(exc),file=sys.stderr)
        except (EOFError,KeyboardInterrupt):
            return 0

def compatibility(group=None):
    platform=core.distro()
    if platform not in core.SUPPORTED:
        return {"distribution":platform,"items":[],"note":"Ambiente não suportado"}
    local=core.installed(platform)
    result=core.query(["apt-cache","pkgnames"] if platform=="termux" else ["pacman","-Sl"],30)
    candidates=set()
    if result and not result.returncode:
        candidates=set(result.stdout.splitlines()) if platform=="termux" else {x.split()[1] for x in result.stdout.splitlines() if len(x.split())>=3}
    rows=[]
    for item in core.filtered(group):
        names=item["termux" if platform=="termux" else "arch"]
        status="blocked" if platform not in item["distros"] else item["mode"] if item["mode"]!="package" else "installed" if local.intersection(names) else "candidate" if candidates.intersection(names) else "not-indexed" if result and not result.returncode else "unknown"
        rows.append({"id":item["id"],"status":status,"packages":names,"requires":item["requires"],"aur_candidates":item["aur"] if platform in ("arch","cachyos") else []})
    return {"distribution":platform,"items":rows,"note":"Índice local em lote, sem atualizar repositórios. Candidato não garante instalação."}


def gaming_health():
    platform=core.distro()
    if platform not in ("arch","cachyos","omarchy"):
        raise ValueError("Gaming Vulkan não suportado neste ambiente")
    checks=[]
    for argv in (["vulkaninfo","--summary"],["lsfg-vk-cli","healthcheck"],["lsfg-vk-cli","validate"]):
        if not shutil.which(argv[0]):
            checks.append({"command":shlex.join(argv),"status":"missing"})
            continue
        result=core.query(argv,30)
        checks.append({"command":shlex.join(argv),"status":"ok" if result and not result.returncode else "review",
                       "output":result.stdout[:6000] if result else "",
                       "stderr":result.stderr[:2000] if result else ""})
    return {"distribution":platform,"gui":bool(shutil.which("lsfg-vk-ui")),"checks":checks,
            "note":"Instale Lossless Scaling pelo Steam, selecione branch lsfg-vk, configure perfis na GUI. Não muda drivers nem configura a camada. Steam Flatpak requer instalação separada da camada no runtime."}

COMMANDS={"gaming-console","gaming-health","hub","launch","compatibility","desktop","dotfiles-review","dotfiles-sync","game","theme-select","theme-restore","theme-current","theme-fish","theme-hook"}

def attach(sub):
    sub.add_parser("hub")
    sub.add_parser("gaming-health")
    sub.add_parser("gaming-console")
    p=sub.add_parser("launch")
    p.add_argument("id",choices=sorted(LAUNCH))
    p.add_argument("--apply",action="store_true")
    p=sub.add_parser("compatibility")
    p.add_argument("--group",choices=core.catalog()["groups"])
    p=sub.add_parser("desktop")
    p.add_argument("--apply",action="store_true")
    p=sub.add_parser("dotfiles-review")
    p.add_argument("folder",type=Path)
    p=sub.add_parser("dotfiles-sync")
    p.add_argument("folder",type=Path)
    p.add_argument("direction",choices=("pull","push"))
    p.add_argument("--apply",action="store_true")
    p=sub.add_parser("theme-hook")
    p.add_argument("mode",choices=("enable","disable"))
    p.add_argument("--apply",action="store_true")
    game=sub.add_parser("game").add_subparsers(dest="game_action",required=True)
    p=game.add_parser("run")
    p.add_argument("--service",action="append",choices=sorted(SERVICES),required=True)
    p.add_argument("--apply",action="store_true")
    p.add_argument("argv",nargs=argparse.REMAINDER)
    p=game.add_parser("recover")
    p.add_argument("--apply",action="store_true")
    p=sub.add_parser("theme-select")
    p.add_argument("name",choices=extras.PALETTES)
    p.add_argument("--night",choices=extras.PALETTES)
    p.add_argument("--apply",action="store_true")
    p=sub.add_parser("theme-restore")
    p.add_argument("--apply",action="store_true")
    sub.add_parser("theme-current")
    sub.add_parser("theme-fish")

def dispatch(args):
    cmd=args.cmd
    if cmd=="hub": return hub()
    if cmd in ("gaming-health","gaming-console"):
        print(json.dumps(gaming_health(),ensure_ascii=False,indent=2))
        if cmd=="gaming-console" and sys.stdin.isatty():
            try: input("Enter para fechar...")
            except (EOFError,KeyboardInterrupt): pass
        return 0
    if cmd=="launch": return launch(args.id,args.apply)
    if cmd=="desktop": return desktop_install(args.apply)
    if cmd=="game":
        if args.game_action=="recover": return game_recover(args.apply)
        return game_run(args.service,args.argv[1:] if args.argv and args.argv[0]=="--" else args.argv,args.apply)
    if cmd=="theme-select": return theme_select(args.name,args.night,args.apply)
    if cmd=="theme-restore": return theme_restore(args.apply)
    if cmd=="theme-fish": return theme_fish()
    if cmd=="theme-hook": return theme_hook(args.mode=="enable",args.apply)
    if cmd=="dotfiles-sync": return dotfiles_sync(args.folder,args.direction,args.apply)
    value=compatibility(args.group) if cmd=="compatibility" else dotfiles_review(args.folder) if cmd=="dotfiles-review" else current_theme()
    print(json.dumps(value,ensure_ascii=False,indent=2))
    return 0
