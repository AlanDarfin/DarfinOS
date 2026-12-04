"""Opt-in extras for V6. Never modifies global services or existing user themes."""
from __future__ import annotations
import hashlib
import json
import os
from pathlib import Path
import shlex
import shutil
import subprocess
import sys
import tempfile

import darfinos_indie as core

MARKER = "# Managed by DarfinOS Indie V6\n"
PALETTES = {
    "retro-hacker": ["#282828","#ebdbb2","#fb4934","#b8bb26","#fabd2f","#83a598","#d3869b","#8ec07c"],
    "monochrome": ["#151515","#e6e6e6","#c8c8c8","#a4a4a4","#ffffff","#969696","#bdbdbd","#b0b0b0"],
    "darfin-industrial": ["#16181c","#e9e4d8","#e06c75","#98c379","#ffcb2e","#83a8d8","#c678dd","#56b6c2"],
    "midnight": ["#1a1b26","#c0caf5","#f7768e","#9ece6a","#e0af68","#7aa2f7","#bb9af7","#7dcfff"],
}


def write_managed(path, content, marker=None, exact=False):
    if path.is_symlink() or (path.exists() and (not path.is_file() or path.stat().st_uid != os.getuid())):
        raise ValueError("Arquivo inseguro: "+path.name)
    if path.exists():
        old=path.read_text(encoding="utf-8")
        if exact:
            if old!=content:
                raise ValueError("Snapshot existente difere")
            return
        if not marker or not old.startswith(marker):
            raise ValueError("Arquivo existente não gerenciado: "+path.name)
    fd,name=tempfile.mkstemp(prefix=".darfinos-",dir=path.parent)
    tmp=Path(name)
    try:
        with os.fdopen(fd,"w",encoding="utf-8") as f:
            f.write(content)
        tmp.replace(path)
    finally:
        tmp.unlink(missing_ok=True)


def runtime_snapshot():
    names=("DarfinOSInstallScript.sh","darfinos_indie.py","indie_extras.py","indie_workflow.py","indie_tweaks.py","indie-catalog.json")
    contents={}
    digest=hashlib.sha256()
    for name in names:
        path=core.ROOT/name
        if not path.is_file() or path.is_symlink():
            raise ValueError("Snapshot incompleto")
        data=path.read_bytes()
        digest.update(name.encode()+b"\0"+data+b"\0")
        contents[name]=data.decode("utf-8")
    return Path.home()/".local/share/darfinos-indie"/digest.hexdigest()[:20],contents


def systemd_ready():
    if core.distro() not in ("arch","cachyos","omarchy") or not shutil.which("systemctl"):
        raise ValueError("systemd --user indisponível; Termux usa execução manual.")
    result=core.query(["systemctl","--user","show","--property=Version"])
    if not result or result.returncode:
        raise ValueError("Sessão systemd de usuário indisponível")


def unit_root():
    config=Path(os.environ.get("XDG_CONFIG_HOME") or Path.home()/".config")
    return config/"systemd/user"


def inspect_managed(path, allow_missing=False):
    if not path.exists() and not path.is_symlink() and allow_missing:
        return
    if path.is_symlink() or not path.is_file() or path.stat().st_uid!=os.getuid() or not path.read_text(encoding="utf-8").startswith(MARKER):
        raise ValueError("Unidade existente não gerenciada: "+path.name)


def schedule(task, frequency=None, apply=False):
    runtime,contents=runtime_snapshot()
    units=core.timer_plan(task,frequency,runtime)
    print(json.dumps(units,ensure_ascii=False,indent=2))
    if not apply:
        return 0
    systemd_ready()
    if not core.confirm("ATIVAR"):
        return 1
    root=core.safe_dir(unit_root())
    basename="darfinos-indie-"+task
    paths=[root/(basename+".service"),root/(basename+".timer")]
    for path in paths:
        inspect_managed(path,True)
    runtime=core.safe_dir(runtime)
    runtime.chmod(0o700)
    for name,content in contents.items():
        write_managed(runtime/name,content,exact=True)
    for path,content in zip(paths,(units["service"],units["timer"])):
        write_managed(path,MARKER+content,marker=MARKER)
    for argv in (["systemctl","--user","daemon-reload"],
                 ["systemctl","--user","enable","--now",basename+".timer"]):
        result=subprocess.run(argv,check=False)
        if result.returncode:
            print("Falha ao ativar; revise unidades locais. Nenhum serviço global foi alterado.",file=sys.stderr)
            return result.returncode
    return 0


def disable_timer(task,apply=False):
    if task not in core.TASKS:
        raise ValueError("Automação desconhecida")
    if core.distro() not in ("arch","cachyos","omarchy"):
        raise ValueError("systemd indisponível")
    basename="darfinos-indie-"+task
    root=unit_root()
    try:
        relative=root.relative_to(Path.home())
    except ValueError:
        raise ValueError("Configuração systemd fora de HOME")
    if any(Path.home().joinpath(*relative.parts[:n]).is_symlink() for n in range(1,len(relative.parts)+1)):
        raise ValueError("Diretório de unidades simbólico")
    inspect_managed(root/(basename+".timer"))
    argv=["systemctl","--user","disable","--now",basename+".timer"]
    print(shlex.join(argv))
    if not apply:
        return 0
    systemd_ready()
    if not core.confirm("DESATIVAR"):
        return 1
    return subprocess.run(argv,check=False).returncode


def theme_preview(name):
    if name not in PALETTES:
        raise ValueError("Tema desconhecido")
    bg,fg,red,green,yellow,blue,magenta,cyan=PALETTES[name]
    colors={"background":bg,"foreground":fg,"red":red,"green":green,"yellow":yellow,"blue":blue,"magenta":magenta,"cyan":cyan}
    starship='add_newline = false\nformat = "$directory$git_branch$git_status$character"\n[directory]\nstyle = "bold '+yellow+'"\n[git_branch]\nstyle = "'+green+'"\n[character]\nsuccess_symbol = "[❯](bold '+yellow+')"\nerror_symbol = "[❯](bold '+red+')"\n'
    fish="set -g fish_color_command "+yellow[1:]+"\nset -g fish_color_param "+fg[1:]+"\nset -g fish_color_quote "+green[1:]+"\nset -g fish_color_error "+red[1:]+"\nset -g fish_color_comment "+blue[1:]+"\n"
    termux="background="+bg+"\nforeground="+fg+"\ncursor="+yellow+"\n"
    base=[bg,red,green,yellow,blue,magenta,cyan,fg]
    termux+="".join("color"+str(i)+"="+c+"\n" for i,c in enumerate(base+base))
    return {"name":name,"palette":colors,"files":{"starship.toml":starship,"fish-colors.fish":fish,"colors.properties":termux}}


def theme_export(name,apply=False):
    data=theme_preview(name)
    root=Path.home()/".config/darfinos/indie-themes"/name
    print(json.dumps({"directory":str(root),**data},ensure_ascii=False,indent=2))
    if not apply:
        return 0
    if not core.confirm("EXPORTAR"):
        return 1
    root=core.safe_dir(root)
    for filename,content in data["files"].items():
        write_managed(root/filename,MARKER+content,marker=MARKER)
    print("Arquivos exportados. Use STARSHIP_CONFIG ou source manualmente; configurações atuais preservadas.")
    return 0


def diagnose(name):
    platform=core.distro()
    if platform not in ("arch","cachyos","omarchy"):
        raise ValueError("Diagnóstico systemd não suportado neste ambiente")
    checks={"boot":[["systemd-analyze","time"],["systemd-analyze","blame","--no-pager"],["systemd-analyze","critical-chain","--no-pager"]],
            "services":[["systemctl","--user","list-units","--type=service","--no-pager","--plain"],
                        ["systemctl","list-units","--type=service","--no-pager","--plain"]]}
    if name not in checks:
        raise ValueError("Diagnóstico desconhecido")
    output=[]
    for argv in checks[name]:
        result=core.query(argv)
        output.append({"command":shlex.join(argv),"available":bool(result and not result.returncode),
                       "lines":result.stdout.splitlines()[:120] if result and not result.returncode else []})
    return {"distribution":platform,"read_only":True,"checks":output}
