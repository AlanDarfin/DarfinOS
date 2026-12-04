"""Explicit, reversible tweaks. Never enables global services or edits boot/network config."""
from __future__ import annotations
import json
import os
from pathlib import Path
import re
import shlex
import shutil
import subprocess

import darfinos_indie as core
import indie_extras as extras

INSPECT = {
    "ananicy": [["systemctl","is-active","ananicy-cpp.service"],["systemctl","is-active","ananicy.service"]],
    "earlyoom": [["systemctl","is-active","earlyoom.service"],["systemctl","is-active","systemd-oomd.service"]],
    "gamemode": [["gamemoded","-s"]],
    "profile-sync-daemon": [["free","-h"],["systemctl","--user","is-active","psd.service"]],
    "uresourced": [["systemctl","is-active","uresourced.service"],["stat","-fc","%T","/sys/fs/cgroup"]],
    "btrfs-assistant": [["findmnt","-n","-o","FSTYPE","/"],["findmnt","-n","-o","FSTYPE","/home"]],
    "power-profiles": [["powerprofilesctl","get"],["powerprofilesctl","list"],["systemctl","is-active","tlp.service"],["systemctl","is-active","tuned.service"],["systemctl","is-active","tuned-ppd.service"]],
    "service-optimizer": [["systemctl","--user","list-units","--type=service","--no-pager","--plain"]],
    "boot-analyzer": [["systemd-analyze","time"],["systemd-analyze","critical-chain","--no-pager"]],
    "storage-analyzer": [["df","-h",str(Path.home())]],
    "bbr": [["sysctl","-n","net.ipv4.tcp_available_congestion_control"],["sysctl","-n","net.ipv4.tcp_congestion_control"]],
    "zram": [["zramctl"],["swapon","--show"]],
    "iwd": [["systemctl","is-active","iwd.service"],["systemctl","is-active","NetworkManager.service"]],
    "grub-btrfs": [["findmnt","-n","-o","FSTYPE","/"],["systemctl","is-active","grub-btrfsd.service"]],
}
KEYS={"bbr": "net.ipv4.tcp_congestion_control","power-profiles": "profile"}
ALLOWED={"bbr":{"bbr","cubic","reno"},"power-profiles":{"balanced","power-saver","performance"}}
MARKER=extras.MARKER


def inspect(name):
    if name not in INSPECT:
        raise ValueError("Ajuste desconhecido")
    platform=core.distro()
    item=next(x for x in core.catalog()["tools"] if x["id"]==name)
    if platform not in item["distros"]:
        return {"id":name,"distribution":platform,"status":"blocked","note":item["note"],"checks":[]}
    checks=[]
    for argv in INSPECT[name]:
        r=core.query(argv)
        checks.append({"command":shlex.join(argv),"exit":r.returncode if r else None,
                       "output":r.stdout.strip()[:4000] if r else ""})
    return {"id":name,"distribution":platform,"status":"inspection","note":item["note"],"checks":checks}


def read_current(name):
    argv=["sysctl","-n",KEYS["bbr"]] if name=="bbr" else ["powerprofilesctl","get"]
    result=core.query(argv)
    value=result.stdout.strip() if result and result.returncode==0 else ""
    if value not in ALLOWED[name]:
        raise ValueError("Valor atual desconhecido; não é seguro substituir")
    return value


def guard(name,value,platform):
    if name not in ALLOWED or value not in ALLOWED[name]:
        raise ValueError("Ajuste/valor não suportado")
    if name=="bbr":
        if platform!="arch":
            raise ValueError("BBR gerenciado apenas em Arch puro; preserve políticas CachyOS/Omarchy")
        result=core.query(["sysctl","-n","net.ipv4.tcp_available_congestion_control"])
        if not result or result.returncode or value not in result.stdout.split():
            raise ValueError("Algoritmo indisponível no kernel; nenhum módulo será carregado")
    else:
        if platform not in ("arch","cachyos"):
            raise ValueError("Preserve política de energia nativa deste ambiente")
        for unit in ("tlp.service","tuned.service","tuned-ppd.service"):
            result=core.query(["systemctl","is-active",unit])
            if result is None or result.stdout.strip() not in ("inactive","failed","unknown"):
                raise ValueError("Política de energia ativa ou não verificável: "+unit)
        result=core.query(["powerprofilesctl","list"])
        if not result or result.returncode or not re.search(r"(?m)^\s*\*?\s*"+re.escape(value)+r":",result.stdout):
            raise ValueError("Perfil indisponível")


def journal(name,create=False):
    if name not in ALLOWED:
        raise ValueError("Ajuste inválido")
    root=Path.home()/".local/state/darfinos-indie"
    if create:
        root=core.safe_dir(root)
        root.chmod(0o700)
    elif any(p.is_symlink() for p in (root,root.parent,root.parent.parent)):
        raise ValueError("Diretório de estado inseguro")
    return root/("tweak-"+name+".json")


def read_journal(name):
    path=journal(name)
    if path.is_symlink() or (path.exists() and (not path.is_file() or path.stat().st_uid!=os.getuid())):
        raise ValueError("Journal inseguro")
    if not path.exists():
        return None
    raw=path.read_text(encoding="utf-8")
    if not raw.startswith(MARKER):
        raise ValueError("Journal externo")
    data=json.loads(raw[len(MARKER):])
    if not isinstance(data,dict) or data.get("before") not in ALLOWED[name] or data.get("after") not in ALLOWED[name] or data.get("distribution") not in core.SUPPORTED:
        raise ValueError("Journal inválido")
    return data


def save_journal(name,data):
    extras.write_managed(journal(name,True),MARKER+json.dumps(data,indent=2)+"\n",marker=MARKER)


def command(name,value):
    if name not in ALLOWED or value not in ALLOWED[name]:
        raise ValueError("Valor inválido")
    return ["sudo","sysctl","-w",KEYS["bbr"]+"="+value] if name=="bbr" else ["powerprofilesctl","set",value]


def plan(name,value):
    platform=core.distro()
    guard(name,value,platform)
    return {"id":name,"distribution":platform,"before":read_current(name),"after":value,
            "command":command(name,value),"note":"Sem editar arquivos de sistema. BBR afeta conexões novas; perfis podem ser gerenciados pelo daemon."}


def apply(name,value,execute=False):
    data=plan(name,value)
    print(json.dumps(data,ensure_ascii=False,indent=2))
    if not execute or data["before"]==data["after"]:
        return 0
    if read_journal(name) is not None:
        raise ValueError("Existe journal anterior; use tweak rollback antes de nova alteração")
    if not core.confirm("APLICAR"):
        return 1
    if plan(name,value)!=data:
        raise ValueError("Estado mudou; revise novamente")
    save_journal(name,{k:data[k] for k in ("before","after","distribution")})
    result=subprocess.run(data["command"],check=False)
    if result.returncode or read_current(name)!=value:
        raise ValueError("Aplicação não confirmada; journal preservado para inspeção/rollback")
    return 0


def rollback(name,execute=False):
    data=read_journal(name)
    if data is None:
        print("Nenhum journal pendente.")
        return 0
    platform=core.distro()
    if platform!=data["distribution"]:
        raise ValueError("Distribuição mudou")
    current=read_current(name)
    if current not in (data["before"],data["after"]):
        raise ValueError("Valor foi alterado externamente; não sobrescrever")
    print(json.dumps({"id":name,"current":current,"restore":data["before"],"command":command(name,data["before"])},indent=2))
    if not execute:
        return 0
    if not core.confirm("REVERTER"):
        return 1
    if read_journal(name)!=data or read_current(name)!=current:
        raise ValueError("Estado mudou")
    if current!=data["before"]:
        guard(name,data["before"],platform)
        result=subprocess.run(command(name,data["before"]),check=False)
        if result.returncode or read_current(name)!=data["before"]:
            raise ValueError("Reversão não confirmada; journal preservado")
    journal(name).unlink()
    return 0


def attach(sub):
    p=sub.add_parser("tweak").add_subparsers(dest="tweak_action",required=True)
    p.add_parser("list")
    i=p.add_parser("inspect")
    i.add_argument("name",choices=sorted(INSPECT))
    a=p.add_parser("apply")
    a.add_argument("name",choices=sorted(ALLOWED))
    a.add_argument("value")
    a.add_argument("--apply",action="store_true")
    r=p.add_parser("rollback")
    r.add_argument("name",choices=sorted(ALLOWED))
    r.add_argument("--apply",action="store_true")


def dispatch(args):
    if args.tweak_action=="apply": return apply(args.name,args.value,args.apply)
    if args.tweak_action=="rollback": return rollback(args.name,args.apply)
    data=inspect(args.name) if args.tweak_action=="inspect" else [{"id":name,"mode":"reversible" if name in ALLOWED else "inspection"} for name in INSPECT]
    print(json.dumps(data,ensure_ascii=False,indent=2))
    return 0
