#!/usr/bin/env python3
"""Adaptive baseline inspired by LinuxToys and CachyOS, no copied configs."""
import argparse
import hashlib
import json
from pathlib import Path
import shlex
import shutil
import subprocess
import sys

import darfinos_suite as suite

FLATHUB = "https://flathub.org/repo/flathub.flatpakrepo"


def read(path):
    try:
        return Path(path).read_text().strip()
    except OSError:
        return ""


def query(args):
    result = suite.query(args, 8)
    return result.stdout if result is not None and not result.returncode else None


def facts():
    env = suite.environment()
    dist = env["distribution"]
    local = None
    if not env["guest"] and dist in ("arch", "cachyos", "omarchy", "artix", "termux"):
        from darfinos_go_catalog import local_packages
        local = local_packages(dist)
    remotes = query(["flatpak", "remotes", "--columns=name"]) if shutil.which("flatpak") else ""
    swap = read("/proc/swaps")
    mem = read("/proc/meminfo").splitlines()
    ram = next((line.split()[1] for line in mem if line.startswith("MemTotal:") and len(line.split()) > 1), "?")
    disks = []
    for node in sorted(Path("/sys/block").glob("*")):
        if node.name.startswith(("loop", "ram", "zram", "dm-", "sr")):
            continue
        sched = read(node / "queue/scheduler")
        if sched:
            disks.append(node.name + ": " + sched)
    return {"env": env, "local": local, "remotes": remotes, "zram": "/dev/zram" in swap,
            "zswap": read("/sys/module/zswap/parameters/enabled"), "ram_kib": ram,
            "swappiness": read("/proc/sys/vm/swappiness"), "disks": disks,
            "battery": any(read(p / "type") == "Battery" for p in Path("/sys/class/power_supply").glob("*")),
            "sched_ext": read("/sys/kernel/sched_ext/state"),
            "multilib": query(["pacman-conf", "--repo-list"]) if dist in ("arch", "cachyos", "omarchy") else None}


def entries(f):
    env, local = f["env"], f["local"]
    dist = env["distribution"]
    rows = []
    def add(ident,title,description,group,pkgs=(),blocked="",status=None,warning=""):
        if status is None:
            status = "unknown" if local is None else "installed" if pkgs and all(p in local for p in pkgs) else "partial" if any(p in local for p in pkgs) else "not_detected"
        rows.append({"id":ident,"title":title,"description":description,"group":group,
                     "packages":list(pkgs),"blocked":blocked,"warning":warning,"status":status})
    if env["guest"] or dist == "unsupported":
        add("host-policy","Ambiente isolado","PRoot ou sistema não homologado: não alterar o host.","Segurança",blocked="Somente diagnóstico.",status="blocked")
        return rows
    if dist == "termux":
        add("mobile-base","Ferramentas básicas Termux","Busca, processos e rede; sem alterar Android.","Terminal",("termux-tools","procps","curl","git","ripgrep"))
        add("mobile-storage","Armazenamento","Inspecione armazenamento sem conceder permissões automaticamente.","Terminal",("ncdu",))
        add("mobile-host","Memória e energia Android","O kernel e os serviços pertencem ao Android.","Desempenho",blocked="Não aplicável no Termux.",status="blocked")
        return rows
    if dist not in ("arch","cachyos","omarchy","artix"):
        return rows
    remotes = f["remotes"]
    add("flathub","Flatpak + Flathub","Instala Flatpak se ausente e adiciona Flathub ao usuário.","Aplicativos",("flatpak",),
        blocked="Não foi possível verificar remotes; revise manualmente." if remotes is None else "",
        status="installed" if remotes is not None and "flathub" in remotes.splitlines() else "unknown" if remotes is None else "not_detected",
        warning="Não substitui remotes existentes.")
    add("maintenance","Ferramentas de manutenção","paccache, checkupdates e utilitários do pacman; nenhum timer ativado.","Manutenção",("pacman-contrib",))
    add("disk-health","Saúde do armazenamento","Ferramentas SMART e NVMe; não modifica discos.","Manutenção",("smartmontools","nvme-cli"))
    add("firewall-tools","Ferramenta de firewall","Instala UFW sem habilitar ou mudar regras.","Segurança",("ufw",),
        blocked="Firewall existente detectado; preserve a política atual." if local is not None and any(x in local for x in ("firewalld","ufw")) else "")
    if env["init"] == "systemd" and dist == "arch" and not f["zram"] and f["zswap"].lower() not in ("y","1") and local is not None and not any(x in local for x in ("zram-generator","systemd-swap","zramd")):
        add("zram-tools","Preparar ZRAM","Instala apenas o gerador; configure tamanho, zswap e hibernação separadamente.","Memória",("zram-generator",))
    add("memory-audit","Memória e swap",f"RAM KiB: {f['ram_kib']}; ZRAM: {f['zram']}; Zswap: {f['zswap'] or '?'}; swappiness: {f['swappiness'] or '?'}. Preservar swap e hibernação.", "Memória",blocked="Diagnóstico; nenhum sysctl automático.",status="installed" if f["zram"] else "unknown")
    add("io-audit","Scheduler de armazenamento","; ".join(f["disks"]) or "Dispositivos não detectados.", "Desempenho",blocked="Diagnóstico; medir antes de alterar BFQ, mq-deadline ou none.",status="unknown")
    add("energy-audit","Energia e escalonador",("Notebook/bateria. " if f["battery"] else "Bateria não detectada. ")+"Sched-ext: "+(f["sched_ext"] or "não detectado")+". Preserve TLP, PPD, tuned ou ananicy existentes; performance sob demanda.", "Desempenho",blocked="Não trocar serviços ou governador automaticamente.",status="unknown")
    if dist in ("arch","cachyos","omarchy") and env["arch"] == "x86_64":
        enabled=f["multilib"] is not None and "multilib" in f["multilib"].splitlines()
        add("multilib","Multilib (Steam/Wine)","Repositório 32 bits opcional; revisar configuração e fazer atualização completa após habilitar.","Aplicativos",blocked="Alteração de repositório requer revisão manual.",status="installed" if enabled else "unknown" if f["multilib"] is None else "not_detected")
    if dist in ("cachyos","omarchy","artix"):
        add("native-policy","Preservar política da distribuição","Não importar repositórios, kernels, mirrors ou serviços do CachyOS para outras distribuições. Artix usa seu init; Omarchy mantém Hyprland.","Segurança",blocked="Política nativa preservada.",status="installed")
    return rows


def catalog():
    f=facts()
    return {"schema":1,"distribution":f["env"]["distribution"],"steps":entries(f)}


def plan(ids):
    if not ids or len(set(ids)) != len(ids):
        raise ValueError("Seleção vazia ou duplicada.")
    f=facts()
    env=f["env"]
    rows={x["id"]:x for x in entries(f)}
    if any(i not in rows or rows[i]["blocked"] for i in ids):
        raise ValueError("Recomendação bloqueada ou desconhecida.")
    if f["local"] is None:
        raise ValueError("Inventário local indisponível.")
    avail,installed=suite.inventory(env)
    targets=[]
    for i in ids:
        for p in rows[i]["packages"]:
            if p not in installed:
                if p not in avail:
                    raise ValueError("Pacote indisponível nas fontes nativas: "+p)
                targets.append(avail[p])
    cmds=[]
    if targets:
        cmds.append((["pkg","install"] if env["distribution"]=="termux" else ["sudo","pacman","-S","--needed"])+list(dict.fromkeys(targets)))
    if "flathub" in ids and "flathub" not in f["remotes"].splitlines():
        cmds.append(["flatpak","remote-add","--user","--if-not-exists","flathub",FLATHUB])
    payload={"schema":1,"distribution":env["distribution"],"requested":ids,"steps":ids,"added":[],
             "warnings":{i:rows[i]["warning"] for i in ids if rows[i]["warning"]},
             "packages":{i:rows[i]["packages"] for i in ids},"commands":[shlex.join(x) for x in cmds],
             "denied":"","note":"Não altera kernel, serviços, sysctl ou repositórios do pacman. Sem refresh parcial."}
    payload["token"]=hashlib.sha256(json.dumps([env,payload],sort_keys=True,ensure_ascii=False).encode()).hexdigest()
    return payload,cmds


def main(argv=None):
    p=argparse.ArgumentParser(description="DarfinOS recomendações; sem argumentos apenas diagnóstico.")
    p.add_argument("--apply",nargs="+",metavar="ID")
    p.add_argument("--json",action="store_true")
    args=p.parse_args(argv)
    try:
        if not args.apply:
            c=catalog()
            if args.json: print(json.dumps(c,ensure_ascii=False))
            else:
                print("DarfinOS · Recomendações · "+c["distribution"])
                for x in c["steps"]:
                    print(x["id"]+" ["+x["status"]+"] "+x["title"]+": "+x["description"])
                    if x["blocked"]: print("  "+x["blocked"])
            return 0
        report,cmds=plan(args.apply)
        print(json.dumps(report,ensure_ascii=False,indent=2))
        if not cmds: return 0
        if not suite.confirm("INSTALAR"): return 1
        checked,again=plan(args.apply)
        if checked["token"]!=report["token"] or again!=cmds: raise ValueError("Plano alterado.")
        for cmd in cmds:
            if (code:=subprocess.run(cmd,check=False).returncode): return code
        return 0
    except (OSError,ValueError,EOFError) as exc:
        print("DarfinOS:",exc,file=sys.stderr)
        return 2


if __name__=="__main__":
    sys.exit(main())
