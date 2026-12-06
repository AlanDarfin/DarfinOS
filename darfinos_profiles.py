#!/usr/bin/env python3
"""Reviewed native package profiles and existing reversible appearance plans."""
import argparse
import hashlib
import json
import os
import re
from pathlib import Path
import shlex
import shutil
import subprocess
import sys
import darfinos_suite as suite
import darfinos_control as control

PROFILES = {
    "balanced": ("Balanced", "Monitoramento e manutenção, sem forçar frequência de CPU.", ("btop","pacman-contrib","smartmontools"), ("btop","procps","ncdu")),
    "gaming": ("Gaming", "GameMode, MangoHud e diagnóstico Vulkan. Não troca kernel, drivers nem pausa serviços.", ("gamemode","mangohud","vulkan-tools"), ("btop","procps")),
    "laptop": ("Laptop", "Diagnóstico de bateria, energia e armazenamento; preserva o gerenciador de energia ativo.", ("powertop","upower","smartmontools"), ("btop","procps")),
    "workstation": ("Workstation", "Diagnóstico de recursos, compilação e sessões de terminal.", ("btop","git","ripgrep","tmux","base-devel"), ("btop","git","ripgrep","tmux","clang")),
    "minimal": ("Minimal", "Ferramentas essenciais leves; não remove pacotes existentes.", ("htop","ripgrep","curl"), ("htop","ripgrep","curl")),
}
ROOT=Path(__file__).resolve().parent


def digest(value):
    return hashlib.sha256(json.dumps(value,sort_keys=True,ensure_ascii=False).encode()).hexdigest()


def catalog(kind):
    env=suite.environment()
    dist=env["distribution"]
    supported=not env["guest"] and dist in ("arch","artix","cachyos","omarchy","termux")
    rows=[]
    if kind=="performance":
        from darfinos_go_catalog import local_packages
        local=local_packages(dist) if supported else None
        for ident,(title,desc,desktop,mobile) in PROFILES.items():
            pkgs=mobile if dist=="termux" else desktop
            present=[] if local is None else [p for p in pkgs if p in local]
            blocked="" if supported else "Ambiente isolado ou não homologado."
            if dist=="termux" and ident in ("gaming","laptop"): desc+=" No Android: apenas ferramentas de diagnóstico; sem controle de kernel/energia."
            rows.append({"id":ident,"title":title,"description":desc,"group":"Perfil","packages":list(pkgs),
                         "blocked":blocked,"warning":"Escolha um perfil; não modifica serviços, kernel ou sysctl.",
                         "status":"blocked" if blocked else "installed" if len(present)==len(pkgs) else "partial" if present else "unknown" if local is None else "not_detected"})
    elif kind=="styles":
        for ident,title in control.STYLE_PROFILES.items():
            blocked="" if supported and dist in ("arch","artix","cachyos","omarchy") else "Tema desktop indisponível neste ambiente."
            if dist=="omarchy" and ident!="terminal": blocked="Omarchy: preserve o tema/sessão nativos."
            rows.append({"id":ident,"title":ident,"description":title,"group":"Tema do sistema","blocked":blocked,
                         "warning":"Prévia de todos os arquivos, backup e histórico de reversão.","status":"blocked" if blocked else "unknown"})
    else: raise ValueError("Categoria desconhecida.")
    return {"schema":1,"distribution":dist,"steps":rows}


def style_report(ident):
    changes,preview=control.style_preview(ident)
    # Bind the exact previous and proposed contents, not just the file names.
    evidence={p:[hashlib.sha256(x).hexdigest() if x is not None else None for x in pair] for p,pair in changes.items()}
    return changes,preview,digest(evidence)


def plan(kind,ids,prepared_style=None):
    if len(ids)!=1: raise ValueError("Selecione exatamente um perfil.")
    ident=ids[0]
    c=catalog(kind); rows={x["id"]:x for x in c["steps"]}
    if ident not in rows or rows[ident]["blocked"]: raise ValueError("Perfil indisponível.")
    row=rows[ident]; env=suite.environment()
    if env["distribution"]!=c["distribution"] or env["guest"]: raise ValueError("Ambiente mudou.")
    packages={}; warnings={}; cmds=[]; denied=""; evidence={}
    if kind=="performance":
        avail,installed=suite.inventory(env)
        wanted=row["packages"]; missing=[p for p in wanted if p not in installed and p not in avail]
        present=[p for p in wanted if p in installed]
        targets=[avail[p] for p in wanted if p not in installed and p in avail]
        packages={ident:targets,"Já presentes":present,"Indisponíveis":missing}
        if missing: warnings[ident]="Indisponíveis serão omitidos explicitamente: "+", ".join(missing)
        if not targets and missing: denied="Nenhum pacote adicional disponível."
        if targets: cmds=[(["pkg","install"] if c["distribution"]=="termux" else ["sudo","pacman","-S","--needed"])+targets]
        commands=[shlex.join(cmd) for cmd in cmds]
        note="Perfil de ferramentas, não troca governador, serviços, kernel ou scheduler. Pacotes indisponíveis não serão instalados."
    else:
        changes,preview,checksum=prepared_style if prepared_style is not None else style_report(ident)
        evidence={"style_sha256":checksum}
        packages={ident:sorted(changes)}
        warnings[ident]=preview
        cmds=[[sys.executable,str(ROOT/"darfinos_profiles.py"),"style-apply",ident,checksum]] if changes else []
        commands=["Aplicar arquivos revisados e criar backup"] if cmds else []
        note="Altera somente os arquivos do perfil no HOME; use histórico e style-undo para reverter."
    payload={"schema":1,"distribution":c["distribution"],"requested":ids,"steps":list(packages),"added":[],
             "warnings":warnings,"packages":packages,"commands":commands,"denied":denied,"note":note}
    payload["token"]=digest([env,payload,cmds,evidence])
    return payload,cmds


def performance_status():
    from darfinos_recommended import facts
    f = facts()
    env = f["env"]
    supported = not env["guest"] and env["distribution"] in ("arch", "cachyos", "omarchy", "artix")
    if not supported:
        return {"distribution": env["distribution"], "scope": "Sem acesso ao desempenho do host",
                "temporary_profile": False}
    profile = None
    if shutil.which("powerprofilesctl"):
        result = suite.query(["powerprofilesctl", "get"], 5)
        if result is not None and result.returncode == 0:
            profile = result.stdout.strip()
    return {"distribution": env["distribution"], "kernel": os.uname().release,
            "active_power_profile": profile, "temporary_profile": bool(profile),
            "sched_ext": f["sched_ext"] or None, "zram": f["zram"], "zswap": f["zswap"] or None,
            "swappiness": f["swappiness"] or None, "disk_schedulers": f["disks"],
            "note": "Leitura local. PERFIL temporário depende do daemon existente: darfinos performance energy performance -- PROGRAMA."}


def energy_command(mode,command):
    env=suite.environment()
    if env["guest"] or env["distribution"] not in ("arch","artix","cachyos","omarchy") or os.geteuid()==0:
        raise ValueError("Perfil de energia exige host Linux suportado, sem root.")
    if mode not in ("performance","power-saver") or not command or not shutil.which("powerprofilesctl"):
        raise ValueError("Modo, comando ou powerprofilesctl indisponível.")
    result=suite.query(["powerprofilesctl","list"],8)
    if result is None or result.returncode or not re.search(r"(?m)^\s*\*?\s*"+re.escape(mode)+r"\s*:",result.stdout):
        raise ValueError("Perfil não oferecido pelo daemon atual; não será instalado ou substituído.")
    return ["powerprofilesctl","launch","--profile",mode,"--"]+command


def main(argv=None):
    p=argparse.ArgumentParser()
    sub=p.add_subparsers(dest="action")
    sub.add_parser("list")
    sub.add_parser("status")
    for action in ("plan","apply"):
        sp=sub.add_parser(action);sp.add_argument("profile",choices=PROFILES)
    sp=sub.add_parser("style-apply",help=argparse.SUPPRESS);sp.add_argument("name",choices=control.STYLE_PROFILES);sp.add_argument("checksum")
    sp=sub.add_parser("game",help="Executar jogo via GameMode existente, sem instalar nem usar shell.");sp.add_argument("command",nargs=argparse.REMAINDER)
    sp=sub.add_parser("energy",help="Manter perfil de energia apenas durante um comando.");sp.add_argument("mode",choices=("performance","power-saver"));sp.add_argument("command",nargs=argparse.REMAINDER)
    args=p.parse_args(argv)
    try:
        if args.action in (None,"list"):
            print(json.dumps(catalog("performance"),ensure_ascii=False,indent=2));return 0
        if args.action=="status":
            print(json.dumps(performance_status(),ensure_ascii=False,indent=2));return 0
        if args.action=="energy":
            command=args.command[1:] if args.command[:1]==["--"] else args.command
            return subprocess.run(energy_command(args.mode,command),check=False).returncode
        if args.action=="game":
            env=suite.environment()
            command=args.command[1:] if args.command[:1]==["--"] else args.command
            if env["guest"] or env["distribution"] not in ("arch","artix","omarchy","cachyos") or os.geteuid()==0 or not shutil.which("gamemoderun") or not command:
                raise ValueError("GameMode exige host Linux suportado, ferramenta instalada e comando de jogo.")
            return subprocess.run(["gamemoderun"]+command,check=False).returncode
        if args.action=="style-apply":
            row=next(x for x in catalog("styles")["steps"] if x["id"]==args.name)
            if row["blocked"]: raise ValueError(row["blocked"])
            changes,preview,checksum=style_report(args.name)
            if checksum!=args.checksum: raise ValueError("Arquivos mudaram; revise a prévia novamente.")
            print(preview)
            if not suite.confirm("TEMA"): return 1
            changes,_,checksum=style_report(args.name)
            if checksum!=args.checksum: raise ValueError("Arquivos mudaram após confirmação.")
            print(control.style_apply(args.name,changes,list(changes)))
            return 0
        report,cmds=plan("performance",[args.profile]);print(json.dumps(report,ensure_ascii=False,indent=2))
        if args.action=="plan": return 0
        if report["denied"]: raise ValueError(report["denied"])
        if not cmds: return 0
        if not suite.confirm("INSTALAR"): return 1
        checked,again=plan("performance",[args.profile])
        if checked["token"]!=report["token"] or again!=cmds: raise ValueError("Plano mudou.")
        for cmd in cmds:
            if (code:=subprocess.run(cmd,check=False).returncode): return code
        return 0
    except (OSError,ValueError,KeyError,EOFError) as exc:
        print("DarfinOS:",exc,file=sys.stderr);return 2


if __name__=="__main__":
    sys.exit(main())
