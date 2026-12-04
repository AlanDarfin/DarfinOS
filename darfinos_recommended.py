#!/usr/bin/env python3
"""Adaptive baseline inspired by LinuxToys and CachyOS, no copied configs."""
import argparse
import hashlib
import json
import re
import tempfile
import uuid
import os
from pathlib import Path
import shlex
import shutil
import subprocess
import sys

import darfinos_suite as suite

FLATHUB = "https://flathub.org/repo/flathub.flatpakrepo"
PACMAN_CONF = Path("/etc/pacman.conf")


def multilib_edit(raw):
    # Accept only the stock commented section, never rewrite arbitrary mirrors.
    pattern = rb"(?m)^([ \t]*)#[ \t]*\[multilib\][ \t]*\r?\n([ \t]*)#[ \t]*Include[ \t]*=[ \t]*/etc/pacman\.d/mirrorlist[ \t]*\r?$"
    if re.search(rb"(?m)^[ \t]*\[multilib\]", raw):
        raise ValueError("Multilib já configurado.")
    changed, count = re.subn(pattern, lambda m: m.group(1)+b"[multilib]\n"+m.group(2)+b"Include = /etc/pacman.d/mirrorlist", raw)
    if count != 1:
        raise ValueError("Seção multilib não padronizada; revise manualmente.")
    return changed


def multilib_digest():
    try:
        if PACMAN_CONF.is_symlink() or not PACMAN_CONF.is_file(): return ""
        raw=PACMAN_CONF.read_bytes()
        multilib_edit(raw)
        return hashlib.sha256(raw).hexdigest()
    except (OSError, ValueError):
        return ""


def enable_multilib(expected):
    env=suite.environment()
    if env["distribution"]!="arch" or env["guest"] or env["arch"]!="x86_64" or os.geteuid()==0:
        raise ValueError("Multilib automático apenas no Arch x86-64 nativo, como usuário comum.")
    if not expected or expected!=multilib_digest():
        raise ValueError("pacman.conf mudou ou não possui seção oficial reconhecida.")
    raw=PACMAN_CONF.read_bytes()
    if hashlib.sha256(raw).hexdigest()!=expected: raise ValueError("Configuração mudou.")
    changed=multilib_edit(raw)
    print("Será habilitado [multilib] e executado pacman -Syu completo; nenhuma troca de mirrors.")
    if not suite.confirm("MULTILIB"): return 1
    with tempfile.TemporaryDirectory() as tmp:
        proposed=Path(tmp)/"pacman.conf"; proposed.write_bytes(changed)
        report=query(["pacman-conf","--config",str(proposed),"--repo-list"])
        if report is None or "multilib" not in report.splitlines(): raise ValueError("Configuração proposta não passou no pacman-conf.")
        if expected!=multilib_digest(): raise ValueError("Configuração mudou após confirmação.")
        suffix=uuid.uuid4().hex
        backup=str(PACMAN_CONF)+".darfinos-"+suffix+".bak"
        staging=str(PACMAN_CONF)+".darfinos-"+suffix+".tmp"
        subprocess.run(["sudo","cp","-p","--",str(PACMAN_CONF),backup],check=True)
        try:
            subprocess.run(["sudo","install","-o","root","-g","root","-m","0644","--",str(proposed),staging],check=True)
            if expected!=multilib_digest(): raise ValueError("Configuração mudou durante a operação.")
            subprocess.run(["sudo","mv","-T","--",staging,str(PACMAN_CONF)],check=True)
        finally:
            subprocess.run(["sudo","rm","-f","--",staging],check=False)
        print("Backup:",backup,flush=True)
    result=subprocess.run(["sudo","pacman","-Syu"],check=False)
    if result.returncode: print("Atualização não concluída: finalize pacman -Syu antes de instalar novos pacotes.",file=sys.stderr)
    return result.returncode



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
            "multilib": query(["pacman-conf", "--repo-list"]) if dist in ("arch", "cachyos", "omarchy") else None,
            "multilib_digest": multilib_digest() if dist=="arch" and not env["guest"] and env["arch"]=="x86_64" else ""}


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
        eligible = not enabled and dist=="arch" and f["multilib"] is not None and bool(f.get("multilib_digest"))
        add("multilib","Multilib (Steam/Wine)","Repositório 32 bits opcional; backup, validação e atualização completa; selecione separadamente.","Aplicativos",blocked="" if eligible else "Já habilitado ou configuração não homologada; preservar configuração.",status="installed" if enabled else "unknown" if f["multilib"] is None else "not_detected",warning="Exige uma segunda confirmação MULTILIB e pacman -Syu.")
    if dist in ("cachyos","omarchy","artix"):
        add("native-policy","Preservar política da distribuição","Não importar repositórios, kernels, mirrors ou serviços do CachyOS para outras distribuições. Artix usa seu init; Omarchy mantém Hyprland.","Segurança",blocked="Política nativa preservada.",status="installed")
    contexts = {
        "flathub": ("Fonte Flatpak: " + ("remotes desconhecidos" if remotes is None else "Flathub já listado" if "flathub" in remotes.splitlines() else "Flathub não listado"),
                    "Adiciona só o remoto de usuário; nenhum app é instalado.", "Remova o remoto somente se não houver apps que dependam dele."),
        "maintenance": ("Inventário nativo; não atualiza o índice.", "Ferramentas de consulta e cache, sem timer.", "Nenhum serviço configurado; revise dependentes antes de remover pacotes."),
        "disk-health": ("Dispositivos locais e fontes nativas.", "Adiciona ferramentas de leitura SMART/NVMe.", "Nenhuma configuração de disco para desfazer."),
        "zram-tools": ("Sem ZRAM ativa, zswap ativa ou gerador concorrente detectado.", "Instala o gerador; não configura a swap.", "Nenhuma ativação ou alteração de hibernação para desfazer."),
        "multilib": ("Política efetiva do pacman e configuração local.", "Habilita o repositório e requer atualização integral, após revisão separada.", "Guarda cópia do pacman.conf; a cópia não reverte pacotes."),
        "memory-audit": ("Dados locais de swap e memória.", "Só exibe a configuração atual.", "Nenhuma alteração."),
        "io-audit": ("Schedulers publicados pelo kernel.", "Só exibe as opções e o estado atual.", "Nenhuma alteração."),
        "energy-audit": ("Bateria e estado sched-ext consultados localmente.", "Só exibe as capacidades; não substitui serviços.", "Nenhuma alteração."),
    }
    for ident, title, description, pkgs, detected in (
        ("writing-tools", "Escrita no terminal", "Leitura Markdown, busca no acervo e comparação de revisões.", ("glow", "ripgrep", "git"), "Ferramentas já instaladas comparadas com a seleção."),
        ("dev-workspace", "Workspace de desenvolvimento", "Git, busca e sessões de terminal persistentes.", ("git", "ripgrep", "tmux"), "Ferramentas já instaladas comparadas com a seleção."),
        ("gaming-tools", "Diagnóstico para jogos", "GameMode e inspeção Vulkan; sem troca de driver ou modo de energia.", ("gamemode", "vulkan-tools"), "Nenhum driver ou GPU é presumido."),
    ):
        add(ident, title, description, "Perfis opcionais", pkgs)
        contexts[ident] = (detected, "Prévia somente de pacotes das fontes nativas disponíveis; nada é ativado automaticamente.",
                           "Nenhum dotfile ou serviço para restaurar. Revise dependências antes de remover pacotes.")
    if f["battery"]:
        add("laptop-tools", "Diagnóstico de notebook", "Consulta bateria e armazenamento sem alterar o gerenciador de energia.",
            "Perfis opcionais", ("upower", "smartmontools"))
        contexts["laptop-tools"] = ("Bateria detectada em /sys/class/power_supply.", "Lista ferramentas de consulta, sem mudar política de energia.", "Nenhum serviço ou perfil é alterado.")
    for row in rows:
        identified, effect, recovery = contexts.get(row["id"], ("Estado local: " + row["status"], row["description"], "Revise a origem e impactos antes de aplicar."))
        row["detected"], row["effect"], row["recovery"] = identified, effect, recovery
        row["source"] = "Flatpak: Flathub (remoto de usuário)" if row["id"] == "flathub" else "Repositórios nativos; AUR fora desta tela" if row["packages"] or row["id"] == "multilib" else "Diagnóstico local"
        row["description"] += "\nDetectado: " + identified + "\nEfeito: " + effect + "\nReversão: " + recovery + "\nOrigem: " + row["source"]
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
    if "multilib" in ids:
        if ids!=["multilib"]: raise ValueError("Selecione multilib separadamente; requer atualização completa.")
        cmds=[[sys.executable,str(Path(__file__).resolve()),"--enable-multilib",f["multilib_digest"]]]
        payload={"schema":1,"distribution":env["distribution"],"requested":ids,"steps":ids,"added":[],"warnings":{"multilib":rows["multilib"]["warning"]},"packages":{},"commands":["Backup e habilitação da seção oficial [multilib]","sudo pacman -Syu"],"denied":"","note":"Somente a seção multilib; sem refresh parcial."}
        payload["token"]=hashlib.sha256(json.dumps([env,cmds,payload],sort_keys=True,ensure_ascii=False).encode()).hexdigest()
        return payload,cmds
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
    p.add_argument("--enable-multilib",help=argparse.SUPPRESS)
    args=p.parse_args(argv)
    try:
        if args.enable_multilib: return enable_multilib(args.enable_multilib)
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
    except (OSError,ValueError,EOFError,subprocess.SubprocessError) as exc:
        print("DarfinOS:",exc,file=sys.stderr)
        return 2


if __name__=="__main__":
    sys.exit(main())
