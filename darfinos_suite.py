#!/usr/bin/env python3
"""DarfinOS Arch Suite. Explicit plans for already-installed systems."""
from __future__ import annotations
import argparse
import hashlib
import json
import os
from pathlib import Path
import platform
import re
import shlex
import shutil
import subprocess
import sys
import tempfile

DESKTOPS={
 "gnome":("GNOME","gnome gnome-tweaks","Wayland/X11"),
 "plasma":("KDE Plasma","plasma-meta konsole dolphin","Wayland/X11"),
 "xfce":("Xfce","xfce4 xfce4-goodies","X11"),
 "cinnamon":("Cinnamon","cinnamon nemo","X11"),
 "mate":("MATE","mate mate-extra","X11"),
 "lxqt":("LXQt","lxqt breeze-icons","X11/Wayland"),
 "lxde":("LXDE","lxde","X11"),
 "budgie":("Budgie","budgie-desktop","Wayland/X11 conforme versão"),
 "deepin":("Deepin","deepin","Conforme versão"),
 "cosmic":("COSMIC","cosmic-session cosmic-terminal cosmic-files","Wayland"),
 "i3":("i3","i3-wm i3status i3lock dmenu","X11"),
 "awesome":("Awesome","awesome","X11"),
 "bspwm":("bspwm","bspwm sxhkd","X11"),
 "qtile":("Qtile","qtile","X11/Wayland"),
 "enlightenment":("Enlightenment","enlightenment","X11/Wayland"),
 "sway":("Sway","sway swaybg waybar foot","Wayland"),
 "hyprland":("Hyprland","hyprland waybar foot","Wayland"),
 "niri":("Niri","niri waybar foot","Wayland"),
 "labwc":("Labwc","labwc waybar foot","Wayland"),
 "openbox":("Openbox","openbox tint2","X11"),
 "xorg":("X.Org","xorg-server xorg-xinit","X11"),
}
# Package names are candidates; no custom repositories or AUR are added.
PROFILES={
 "audio-pipewire":("Áudio PipeWire","pipewire pipewire-pulse wireplumber","Audio moderno; não ativa nem substitui serviços silenciosamente."),
 "audio-pulseaudio":("Áudio PulseAudio","pulseaudio pulseaudio-alsa","Alternativa ao PipeWire; revise conflitos do pacman."),
 "network":("NetworkManager","networkmanager","Gerenciador de conexões; serviço separado."),
 "network-iwd":("iwd","iwd","Backend Wi-Fi; não migra conexão ativa."),
 "bluetooth":("Bluetooth","bluez bluez-utils","Conecte periféricos; serviço separado."),
 "printing":("Impressão","cups cups-pdf","Impressão e PDF; serviço separado."),
 "greeter-sddm":("SDDM","sddm","Tela de login; não substitui o login ativo."),
 "greeter-gdm":("GDM","gdm","Tela de login GNOME; não ativa automaticamente."),
 "greeter-lightdm":("LightDM","lightdm lightdm-gtk-greeter","Tela de login alternativa."),
 "intel":("Gráficos Intel","mesa vulkan-intel intel-media-driver","Somente pacotes de userspace; não troca kernel."),
 "amd":("Gráficos AMD","mesa vulkan-radeon libva-mesa-driver","Somente userspace; confira GPU e arquitetura."),
 "nouveau":("Gráficos Nouveau","mesa vulkan-nouveau","Alternativa aberta; confira suporte da GPU."),
 "kernel-linux":("Kernel Linux","linux linux-headers","Instalação avançada; exige revisão de boot e espaço."),
 "kernel-lts":("Kernel LTS","linux-lts linux-lts-headers","Instalação avançada; não altera bootloader."),
 "kernel-zen":("Kernel Zen","linux-zen linux-zen-headers","Instalação avançada; não altera bootloader."),
 "firmware":("Firmware","linux-firmware","Pacotes de firmware; não altera hardware diretamente."),
 "server-ssh":("OpenSSH","openssh","Servidor/cliente; não abre portas nem ativa servidor."),
 "server-web":("Nginx","nginx","Servidor web; não inicia automaticamente."),
 "server-database":("PostgreSQL","postgresql","Banco de dados; inicialização separada."),
 "firewall":("Firewall","nftables","Somente pacote; regras permanecem manuais."),
 "virtualization":("Virtualização","qemu-desktop libvirt virt-manager","Sem iniciar daemons ou alterar grupos."),
 "filesystems":("Ferramentas de arquivos","btrfs-progs dosfstools e2fsprogs xfsprogs","Sem formatar discos."),
 "base-dev":("Desenvolvimento","base-devel git python","Ferramentas de compilação e programação."),
 "flatpak":("Flatpak","flatpak","Sem adicionar remotos automaticamente."),
 "admin":("Administração","htop btop rsync jq ripgrep tmux","Ferramentas de diagnóstico e administração."),
}
MOBILE={
 "essentials":("Essenciais de bolso","git curl wget jq ripgrep fd bat eza fzf zoxide tmux fastfetch btop nano less openssh file tree unzip zip tar xz"),
 "files":("Arquivos e documentos","yazi ranger chafa poppler pandoc rsync p7zip unrar"),
 "network":("Rede e diagnóstico","dnsutils iproute2 inetutils traceroute openssl netcat-openbsd whois"),
 "development":("Desenvolvimento","python nodejs clang make cmake pkg-config rust golang neovim shellcheck"),
 "media":("Multimídia","ffmpeg imagemagick yt-dlp"),
 "productivity":("Produtividade","taskwarrior glow newsboat git-delta sqlite"),
 "android":("Integração Android","termux-api termux-tools termux-services"),
 "shell":("Shells e produtividade","fish zsh starship zoxide fzf"),
 "proot":("Ambientes Linux","proot proot-distro"),
}
ARCHIVES={
 "aarch64":"dabc2382ddcb725969cf7b9e2f3b102ec862ea6e0294198a30c71e9a4b837f81",
 "arm":"811bc341419c08b68f3c9ee68af546f8195f82660d9a11c54d916c1c353b8d90",
 "x86_64":"5829c102ff1789d0e026ede65685221433e0b5c18002e70471a52b752c761be2",
}
SERVICE_PACKAGES={"networkmanager":"networkmanager","bluetoothd":"bluez","cupsd":"cups","sshd":"openssh","sddm":"sddm","gdm":"gdm","lightdm":"lightdm","nginx":"nginx"}
TOKEN=re.compile(r"^[a-zA-Z0-9][a-zA-Z0-9_.+@-]{0,99}$")
ARTIX_REPOS={"system","world","galaxy","lib32","system-gremlins","world-gremlins","galaxy-gremlins","lib32-gremlins","system-goblins","world-goblins","galaxy-goblins","lib32-goblins"}

def query(argv,timeout=15):
    try:
        return subprocess.run(argv,capture_output=True,text=True,check=False,timeout=timeout,env={**os.environ,"LC_ALL":"C"})
    except (OSError,subprocess.TimeoutExpired):
        return None

def os_id(path=Path("/etc/os-release")):
    try:
        for line in path.read_text().splitlines():
            if line.startswith("ID="): return line[3:].strip().strip('"').strip("'").lower()
    except OSError: pass
    return ""

def environment():
    ident=os_id()
    prefix=os.environ.get("PREFIX","")
    native=prefix.startswith("/data/") and prefix.endswith("/files/usr") and shutil.which("pkg")==prefix+"/bin/pkg" and not Path("/etc/arch-release").exists() and not ident in ("artix","arch","cachyos")
    if native:
        return {"distribution":"termux","init":"android","arch":platform.machine(),"guest":False}
    guest=bool(os.environ.get("PD_CONTAINER") or os.environ.get("PROOT_TMP_DIR") or os.environ.get("container") in ("proot","proot-distro")) or (ident=="arch" and prefix.startswith("/data/"))
    if ident in ("arch","cachyos","omarchy","artix"):
        if ident=="arch" and (Path("/usr/share/omarchy").exists() or Path("/etc/omarchy-release").exists() or shutil.which("omarchy-update")): ident="omarchy"
        return {"distribution":ident,"init":"none" if guest else detect_init(ident),"arch":platform.machine(),"guest":guest}
    return {"distribution":"unsupported","init":"unknown","arch":platform.machine(),"guest":guest}

def detect_init(ident):
    if ident!="artix":
        try: return "systemd" if Path("/proc/1/comm").read_text().strip()=="systemd" else "unknown"
        except OSError: return "unknown"
    # Check active service manager/runtime first; never infer from an installed
    # binary alone when several init packages or chroot environments coexist.
    try: pid=Path("/proc/1/comm").read_text().strip()
    except OSError: pid=""
    if pid=="runit": return "runit"
    if pid in ("s6-svscan","s6-linux-init"): return "s6"
    if pid=="dinit": return "dinit"
    if pid in ("init","openrc-init") and Path("/run/openrc").is_dir(): return "openrc"
    result=query(["pacman","-Qq"])
    packages=set(result.stdout.splitlines()) if result and not result.returncode else set()
    candidates=[name for name,package in (("openrc","openrc"),("runit","runit"),("s6","s6-base"),("dinit","dinit")) if package in packages]
    if len(candidates)==1 and pid in ("init","openrc-init","runit","s6-svscan","s6-linux-init","dinit"):
        return candidates[0]
    return "unknown"

def confirm(word):
    if os.geteuid()==0 or not sys.stdin.isatty() or not sys.stdout.isatty():
        raise ValueError("Use um terminal interativo como usuário comum.")
    return input("Digite "+word+" para confirmar: ").strip()==word

def run(argv):
    print("$ "+shlex.join(argv),flush=True)
    return subprocess.run(argv,check=False).returncode

def inventory(env):
    native=env["distribution"]=="termux"
    r=query(["apt-cache","pkgnames"] if native else ["pacman","-Sl"],45)
    if not r or r.returncode: raise ValueError("Índice local indisponível; atualize pelo gerenciador nativo.")
    available={}
    for line in r.stdout.splitlines():
        parts=line.split()
        if native and len(parts)==1 and TOKEN.fullmatch(parts[0]): available.setdefault(parts[0],parts[0])
        elif not native and len(parts)>=3 and TOKEN.fullmatch(parts[1]):
            if env["distribution"]=="artix" and parts[0] not in ARTIX_REPOS: continue
            available.setdefault(parts[1],parts[0]+"/"+parts[1] if env["distribution"]=="artix" else parts[1])
    r=query(["dpkg-query","-W","-f=\x24{Package}\\t\x24{Status}\\n"] if native else ["pacman","-Qq"])
    if not r or r.returncode: raise ValueError("Inventário de pacotes instalados indisponível")
    installed={line.split("\t",1)[0] for line in r.stdout.splitlines() if line.endswith("\tinstall ok installed")} if native else set(r.stdout.splitlines())
    return available,installed

def profiles(kind):
    source={"desktop":DESKTOPS,"setup":PROFILES,"mobile":MOBILE}.get(kind)
    if source is None: raise ValueError("Categoria desconhecida")
    return [{"id":key,"title":val[0],"packages":val[1].split(),"detail":val[2] if len(val)>2 else "Ferramentas opcionais de bolso."} for key,val in source.items()]

def group_packages(group,available):
    r=query(["pacman","-Sgq",group])
    if not r or r.returncode: return []
    names=list(dict.fromkeys(r.stdout.splitlines()))
    return names if names and all(TOKEN.fullmatch(n) and n in available for n in names) else []

def package_plan(kind,ids,env=None,inventory_data=None):
    env=environment() if env is None else env
    dist=env["distribution"]
    if dist=="unsupported" or (kind=="mobile")!=(dist=="termux"): raise ValueError("Perfil incompatível com o ambiente")
    if env["guest"]: raise ValueError("PRoot: use o pacman dentro do ambiente; não aplique perfis de host.")
    if kind=="desktop" and dist=="omarchy": raise ValueError("Omarchy: preserve a sessão Hyprland nativa.")
    entries={x["id"]:x for x in profiles(kind)}
    if not ids or any(x not in entries for x in ids): raise ValueError("Perfil desconhecido")
    if kind=="setup" and any(x.startswith("kernel-") for x in ids) and (dist!="arch" or env["init"]!="systemd"): raise ValueError("Kernels: apenas Arch com systemd; preserve o kernel nativo das demais distribuições.")
    if kind=="setup" and {"audio-pipewire","audio-pulseaudio"}<=set(ids): raise ValueError("Escolha somente um sistema de áudio")
    if dist=="artix" and kind=="setup" and any(x in {"greeter-gdm","kernel-linux","kernel-lts","kernel-zen"} for x in ids): raise ValueError("Perfil não homologado para Artix")
    available,installed=inventory(env) if inventory_data is None else inventory_data
    missing=[]; targets=[]; present=[]
    for ident in dict.fromkeys(ids):
        for name in entries[ident]["packages"]:
            if name in installed: present.append(name); continue
            if name in available: targets.append(available[name]); continue
            group=group_packages(name,available) if dist!="termux" else []
            if group:
                targets.extend(available[n] for n in group if n not in installed)
            else: missing.append(name)
    return {"environment":env,"category":kind,"profiles":list(dict.fromkeys(ids)),"installed":sorted(set(present)),"missing":sorted(set(missing)),"targets":list(dict.fromkeys(targets)),"note":"Sem ativar serviços, mudar login, formatar discos ou substituir sessão automaticamente."}

def install_profiles(kind,ids,apply=False):
    report=package_plan(kind,ids)
    print(json.dumps(report,ensure_ascii=False,indent=2))
    if not apply: return 0
    # Desktop/setup are all-or-nothing if a candidate is missing. Mobile offers
    # the available subset but only with explicit separate consent.
    if report["missing"] and kind!="mobile": raise ValueError("Perfil incompleto; selecione alternativas ou revise o índice.")
    if report["missing"] and not confirm("PARCIAL"): return 1
    if not report["targets"]: return 0
    if not confirm("INSTALAR"): return 1
    if package_plan(kind,ids)!=report: raise ValueError("Plano mudou; revise novamente.")
    argv=["pkg","install"] if kind=="mobile" else ["sudo","pacman","-S","--needed"]
    return run(argv+report["targets"])

def mobile_only():
    env=environment()
    if env["distribution"]!="termux" or os.geteuid()==0: raise ValueError("Use Termux nativo sem root.")
    return env

def quiet_login(apply=False):
    mobile_only()
    p=Path.home()/".hushlogin"
    print("Suprimir MOTD original: "+str(p))
    if not apply: return 0
    if p.is_symlink() or (p.exists() and not p.is_file()): raise ValueError("Arquivo de login inseguro")
    if p.exists(): return 0
    if not confirm("SILENCIAR"): return 1
    fd=os.open(p,os.O_CREAT|os.O_EXCL|os.O_WRONLY|os.O_NOFOLLOW,0o600)
    os.close(fd)
    return 0

def proot_arch(arch):
    return "arm" if arch.startswith("armv") else arch

def proot_install_plan(arch,modern):
    arch=proot_arch(arch)
    if arch not in ARCHIVES: raise ValueError("Arquitetura não homologada")
    if not modern: return {"arch":arch,"mode":"legacy","command":["proot-distro","install","archlinux"]}
    filename="archlinux-"+arch+"-pd-v4.34.2.tar.xz"
    return {"arch":arch,"mode":"archive","url":"https://github.com/termux/proot-distro/releases/download/v4.34.2/"+filename,"sha256":ARCHIVES[arch],"name":"archlinux","filename":filename}

def proot_modern():
    r=query(["proot-distro","install","--help"])
    if not r or r.returncode: raise ValueError("proot-distro indisponível; instale perfil mobile proot.")
    if "--name" in r.stdout: return True
    if "--override-alias" in r.stdout: return False
    raise ValueError("Versão PRoot-Distro desconhecida")

def proot_exists():
    prefix=Path(os.environ["PREFIX"])/"var/lib/proot-distro"
    return any(p.exists() or p.is_symlink() for p in (prefix/"installed-rootfs/archlinux",prefix/"containers/archlinux"))

def proot_install(apply=False):
    env=mobile_only()
    if proot_exists():
        print("Arch já existe; use proot-distro login archlinux. Nenhuma reinstalação.")
        return 0
    if not shutil.which("proot-distro"):
        print("Primeiro instale: python3 darfinos_suite.py mobile install proot --apply")
        return 2
    report=proot_install_plan(env["arch"],proot_modern())
    print(json.dumps(report,ensure_ascii=False,indent=2))
    if not apply: return 0
    if not confirm("ARCH"): return 1
    if proot_exists(): raise ValueError("Ambiente apareceu; não sobrescrever")
    if report["mode"]=="legacy": return run(report["command"])
    if shutil.disk_usage(Path.home()).free<2*1024**3: raise ValueError("Reserve pelo menos 2 GiB livres para download e extração.")
    with tempfile.TemporaryDirectory(prefix="darfinos-arch-") as folder:
        file=Path(folder)/report["filename"]
        rc=run(["curl","--proto","=https","--proto-redir","=https","-fL","--retry","2","--connect-timeout","20","--max-time","1800","-o",str(file),report["url"]])
        if rc: return rc
        digest=hashlib.sha256()
        with file.open("rb") as f:
            for chunk in iter(lambda:f.read(1024*1024),b""): digest.update(chunk)
        if digest.hexdigest()!=report["sha256"]: raise ValueError("SHA256 do rootfs inválido")
        return run(["proot-distro","install","--name","archlinux","--architecture",report["arch"],str(file)])

def proot_action(action,apply=False):
    mobile_only()
    if action=="install": return proot_install(apply)
    if not shutil.which("proot-distro"): raise ValueError("Instale o perfil mobile proot primeiro")
    if action=="list": return run(["proot-distro","list"])
    if action=="enter": return run(["proot-distro","login","archlinux"])
    if action=="update":
        argv=["proot-distro","login","archlinux","--","/usr/bin/pacman","-Syu"]
        print(shlex.join(argv))
        return run(argv) if apply and confirm("ATUALIZAR") else 0
    raise ValueError("Ação desconhecida")

def init_commands(init,service):
    if service not in SERVICE_PACKAGES: raise ValueError("Serviço fora do catálogo")
    if init=="systemd": return {"status":["systemctl","status",service if service not in ("networkmanager","bluetoothd","cupsd") else {"networkmanager":"NetworkManager","bluetoothd":"bluetooth","cupsd":"cups"}[service],"--no-pager"]}
    if init=="openrc": return {"status":["rc-service",service,"status"],"guide":"rc-update add SERVICO default (somente após revisar)."}
    if init=="runit": return {"status":["sv","status",service],"guide":"Revise /etc/runit/sv e o runsvdir ativo; não criar links automaticamente."}
    if init=="s6": return {"status":["s6-rc","-a","list"],"guide":"Inspecione o banco s6-rc e o bundle default antes de habilitar."}
    if init=="dinit": return {"status":["dinitctl","status",service],"guide":"dinitctl enable SERVICO após revisar dependências."}
    raise ValueError("Init ativo não identificado")

def service_report(service,apply=False):
    env=environment()
    if env["guest"] or env["distribution"] not in ("arch","cachyos","omarchy","artix"): raise ValueError("Serviço de host indisponível")
    result=init_commands(env["init"],service)
    if env["distribution"]=="artix":
        name=SERVICE_PACKAGES[service]+"-"+env["init"]
        available,installed=inventory(env)
        result.update(companion=name,installed=name in installed,package=available.get(name))
    print(json.dumps({"environment":env,"service":service,**result},ensure_ascii=False,indent=2))
    if not apply: return 0
    if env["distribution"]!="artix": raise ValueError("Instale o perfil setup correspondente.")
    if result["installed"]: return 0
    if not result["package"]: raise ValueError("Pacote do init ausente no índice Artix")
    if not confirm("SERVICO"): return 1
    if environment()!=env: raise ValueError("Ambiente mudou")
    return run(["sudo","pacman","-S","--needed",result["package"]])

def system_report():
    env=environment()
    checks={}
    for name,argv in (("kernel",["uname","-r"]),("disk",["df","-h",str(Path.home())]),("memory",["free","-h"]),("boot",["lsblk","-f"])):
        if shutil.which(argv[0]):
            r=query(argv)
            checks[name]=r.stdout[:6000] if r and not r.returncode else "indisponível"
    return {"environment":env,"checks":checks,"note":"Somente leitura. Locale, timezone, bootloader, usuários e discos não são alterados."}

def menu():
    if not sys.stdin.isatty(): raise ValueError("Menu requer terminal")
    env=environment()
    print("\nDARFINOS / ARCH SUITE · "+env["distribution"]+" / "+env["init"])
    while True:
        kinds=("mobile",) if env["distribution"]=="termux" else ("desktop","setup")
        print("\n1. Perfis "+kinds[0])
        if len(kinds)>1: print("2. Configuração do sistema")
        else: print("2. Arch PRoot\n3. Silenciar boas-vindas")
        print("D. Diagnóstico · Q. Voltar")
        key=input("> ").strip().lower()
        if key in ("q","0",""): return 0
        try:
            if key=="d": print(json.dumps(system_report(),ensure_ascii=False,indent=2))
            elif key=="2" and env["distribution"]=="termux":
                action=input("Arch [install/list/enter/update]: ").strip()
                proot_action(action,action in ("install","update"))
            elif key=="3" and env["distribution"]=="termux": quiet_login(True)
            elif key in ("1","2") and int(key)<=len(kinds):
                kind=kinds[int(key)-1]
                for p in profiles(kind): print(p["id"],"·",p["title"],"·",p["detail"])
                ids=input("IDs separados por espaços (Enter volta): ").split()
                if ids: install_profiles(kind,ids,True)
        except (ValueError,OSError) as e: print(str(e),file=sys.stderr)

def main(argv=None):
    parser=argparse.ArgumentParser(description="DarfinOS Arch Suite")
    sub=parser.add_subparsers(dest="cmd",required=True)
    for kind in ("desktop","setup","mobile"):
        p=sub.add_parser(kind)
        p.add_argument("action",choices=("list","plan","install"))
        p.add_argument("ids",nargs="*")
        p.add_argument("--apply",action="store_true")
    p=sub.add_parser("proot")
    p.add_argument("action",choices=("install","list","enter","update"))
    p.add_argument("--apply",action="store_true")
    p=sub.add_parser("quiet-login")
    p.add_argument("--apply",action="store_true")
    p=sub.add_parser("service")
    p.add_argument("name",choices=sorted(SERVICE_PACKAGES))
    p.add_argument("--apply",action="store_true")
    sub.add_parser("doctor")
    sub.add_parser("menu")
    args=parser.parse_args(argv)
    try:
        if args.cmd in ("desktop","setup","mobile"):
            if args.action=="list": print(json.dumps(profiles(args.cmd),ensure_ascii=False,indent=2)); return 0
            return install_profiles(args.cmd,args.ids,args.action=="install" and args.apply)
        if args.cmd=="proot": return proot_action(args.action,args.apply)
        if args.cmd=="quiet-login": return quiet_login(args.apply)
        if args.cmd=="service": return service_report(args.name,args.apply)
        if args.cmd=="menu": return menu()
        print(json.dumps(system_report(),ensure_ascii=False,indent=2)); return 0
    except (ValueError,OSError,EOFError) as exc:
        print("DarfinOS Suite: "+str(exc),file=sys.stderr); return 2
    except KeyboardInterrupt: return 130

if __name__=="__main__":
    raise SystemExit(main())
