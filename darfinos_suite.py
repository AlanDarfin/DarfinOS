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
 "herbstluftwm":("herbstluftwm","herbstluftwm","X11; configuração manual"),
 "river":("River","river","Wayland; configuração manual"),
 "dwm":("dwm","dwm","X11; se disponível nas fontes nativas"),
 "fluxbox":("Fluxbox","fluxbox","X11; configuração manual"),
 "windowmaker":("Window Maker","windowmaker","X11; estilo clássico"),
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
 "backup":("Backup e armazenamento","restic rclone rsync ncdu"),
 "reference":("Consulta e documentação","man tldr w3m lynx translate-shell"),
 "pocket":("Ferramentas de bolso","bc units calcurse qrencode openssl"),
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

MOBILE_DETAILS={
 "essentials":"Busca e navegação, Git, SSH, multiplexação e arquivos. Ex.: rg texto ou tmux.",
 "files":"Documentos, PDFs, imagens e arquivos compactados. Ex.: yazi ou pdftotext.",
 "network":"Diagnóstico de DNS, rotas e conexões autorizadas. Ex.: dig example.org.",
 "development":"Compiladores, linguagens e editor. Ex.: python ou nvim.",
 "media":"Conversão de mídia e imagens locais. Ex.: ffmpeg -i video.mp4 audio.mp3.",
 "productivity":"Notas Markdown, RSS, tarefas e SQLite. Ex.: glow README.md.",
 "android":"Integração Android; Termux:API requer app compatível e permissões. Nenhum daemon é iniciado.",
 "shell":"Fish, Zsh, Starship e navegação rápida; não troca shell padrão.",
 "proot":"Motor PRoot e gerenciador de distribuições. Ex.: proot install na Suite.",
 "backup":"Backups e inspeção de armazenamento. Ex.: ncdu HOME; revise antes de excluir.",
 "reference":"Manuais, leitura web textual e consulta de comandos. Ex.: tldr tar.",
 "pocket":"Calculadora, conversão, calendário e QR local. Ex.: bc ou calcurse.",
}

def profiles(kind):
    source={"desktop":DESKTOPS,"setup":PROFILES,"mobile":MOBILE}.get(kind)
    if source is None: raise ValueError("Categoria desconhecida")
    return [{"id":key,"title":val[0],"packages":val[1].split(),"detail":val[2] if len(val)>2 else MOBILE_DETAILS[key]} for key,val in source.items()]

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

def ensure_hushlogin():
    p=Path.home()/".hushlogin"
    if p.is_symlink() or (p.exists() and not p.is_file()): raise ValueError("Arquivo de login inseguro")
    if not p.exists():
        fd=os.open(p,os.O_CREAT|os.O_EXCL|os.O_WRONLY|os.O_NOFOLLOW,0o600)
        os.close(fd)

def quiet_login(apply=False):
    mobile_only()
    p=Path.home()/".hushlogin"
    print("Suprimir MOTD original: "+str(p))
    if not apply: return 0
    if p.is_symlink() or (p.exists() and not p.is_file()): raise ValueError("Arquivo de login inseguro")
    if p.exists(): return 0
    if not confirm("SILENCIAR"): return 1
    ensure_hushlogin()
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
    status=query(result["status"]) if shutil.which(result["status"][0]) else None
    result["inspection"]={"exit":status.returncode if status else None,"output":status.stdout[:4000] if status else "", "error":status.stderr[:1000] if status else ""}
    print(json.dumps({"environment":env,"service":service,**result},ensure_ascii=False,indent=2))
    if not apply: return 0
    if env["distribution"]!="artix": raise ValueError("Instale o perfil setup correspondente.")
    if result["installed"]: return 0
    if not result["package"]: raise ValueError("Pacote do init ausente no índice Artix")
    if not confirm("SERVICO"): return 1
    if environment()!=env: raise ValueError("Ambiente mudou")
    available,installed=inventory(env)
    if result["companion"] in installed: return 0
    if available.get(result["companion"])!=result["package"]: raise ValueError("Origem do pacote mudou; revise novamente")
    return run(["sudo","pacman","-S","--needed",result["package"]])

def service_action_plan(service,action,env=None):
    env=environment() if env is None else env
    if service not in SERVICE_PACKAGES or action not in ("start","stop"):
        raise ValueError("Serviço ou ação não suportada")
    if env["guest"] or env["distribution"] not in ("arch","cachyos","artix","omarchy"):
        raise ValueError("Serviços de host indisponíveis")
    init=env["init"]
    if service in ("networkmanager","sddm","gdm","lightdm"):
        raise ValueError("Gerenciador de rede/login: use procedimento nativo após preparar recuperação")
    if init=="systemd":
        name={"bluetoothd":"bluetooth","cupsd":"cups"}.get(service,service)
        result=query(["systemctl","show",name+".service","--property=LoadState","--value"])
        if not result or result.returncode or result.stdout.strip()!="loaded": raise ValueError("Unidade indisponível")
        argv=["sudo","systemctl",action,name+".service"]
    elif init=="openrc":
        result=query(["rc-service","--exists",service])
        if not result or result.returncode: raise ValueError("Serviço OpenRC indisponível")
        argv=["sudo","rc-service",service,action]
    elif init=="runit":
        directory=next((str(root/service) for root in map(Path,("/run/runit/service","/run/service","/var/service","/run/runit/runsvdir/current")) if (root/service/"supervise").is_dir()),None)
        if not directory: raise ValueError("Serviço runit não supervisionado; revise runsvdir ativo")
        argv=["sudo","sv","up" if action=="start" else "down",directory]
    elif init=="s6":
        result=query(["s6-rc-db","list","all"])
        if not result or result.returncode or service not in result.stdout.splitlines(): raise ValueError("Serviço não encontrado no banco s6-rc")
        argv=["sudo","s6-rc","-u" if action=="start" else "-d","change",service]
    elif init=="dinit":
        result=query(["dinitctl","status",service])
        if not result or result.returncode: raise ValueError("Serviço dinit não carregado; revise definição e dependências")
        argv=["sudo","dinitctl",action,service]
    else: raise ValueError("Init ativo não identificado")
    return {"environment":env,"service":service,"action":action,"command":argv,
        "note":"Ação temporária no serviço selecionado. Não configura autostart nem troca init. Iniciar serviços pode expor portas; revise configuração e firewall."}

def service_action(service,action,apply=False):
    report=service_action_plan(service,action)
    print(json.dumps(report,ensure_ascii=False,indent=2))
    if not apply: return 0
    if not confirm("SERVICO"): return 1
    if service_action_plan(service,action)!=report: raise ValueError("Estado mudou; revise novamente")
    return run(report["command"])

def system_report():
    env=environment()
    checks={}
    for name,argv in (("kernel",["uname","-r"]),("disk",["df","-h",str(Path.home())]),("memory",["free","-h"]),("boot",["lsblk","-f"])):
        if shutil.which(argv[0]):
            r=query(argv)
            checks[name]=r.stdout[:6000] if r and not r.returncode else "indisponível"
    return {"environment":env,"checks":checks,"note":"Somente leitura. Locale, timezone, bootloader, usuários e discos não são alterados."}


KEYS="extra-keys = [['ESC','TAB','CTRL','ALT','LEFT','DOWN','RIGHT'],['/','-','HOME','UP','END','PGUP','PGDN']]"

def merge_mobile_keys(text):
    """Replace just the extra-keys property; reject continuation ambiguity."""
    lines=text.splitlines(keepends=True)
    if any(line.rstrip("\r\n").endswith("\\") and not line.lstrip().startswith(("#","!")) for line in lines):
        raise ValueError("termux.properties contém continuação de linha; revise manualmente")
    matches=[i for i,line in enumerate(lines) if re.match(r"^\s*extra-keys\s*[:=]",line)]
    if len(matches)>1: raise ValueError("Há múltiplas definições extra-keys; revise manualmente")
    if matches:
        lines[matches[0]]=KEYS+"\n"
    else:
        if lines and not lines[-1].endswith("\n"): lines[-1]+="\n"
        lines.append(KEYS+"\n")
    return "".join(lines)

def safe_owned_file(path):
    home=Path.home()
    relative=path.relative_to(home)
    for n in range(1,len(relative.parts)+1):
        if home.joinpath(*relative.parts[:n]).is_symlink(): raise ValueError("Link simbólico preservado")
    if path.exists() and (not path.is_file() or path.stat().st_uid!=os.getuid()): raise ValueError("Arquivo não regular ou externo")
    return path

def write_config(path,content):
    safe_owned_file(path)
    path.parent.mkdir(mode=0o700,parents=True,exist_ok=True)
    backup=path.with_name(path.name+".pre-darfinos-suite")
    safe_owned_file(backup)
    if path.exists() and path.read_text(encoding="utf-8")==content: return
    if path.exists() and not backup.exists():
        with path.open("rb") as src, backup.open("xb") as dst: shutil.copyfileobj(src,dst)
        backup.chmod(0o600)
    fd,name=tempfile.mkstemp(prefix=".darfinos-",dir=path.parent)
    try:
        with os.fdopen(fd,"w",encoding="utf-8") as f: f.write(content)
        Path(name).replace(path)
    finally:
        Path(name).unlink(missing_ok=True)

def mobile_config(apply=False):
    mobile_only()
    path=safe_owned_file(Path.home()/".termux/termux.properties")
    old=path.read_text(encoding="utf-8") if path.exists() else ""
    config=merge_mobile_keys(old)
    print(json.dumps({"motd":"~/.hushlogin","properties":str(path),"extra_keys":KEYS,
          "note":"Mantém as demais propriedades; backup único antes de alterar. Nenhum acesso ao armazenamento compartilhado solicitado."},ensure_ascii=False,indent=2))
    if not apply: return 0
    if not confirm("MOBILE"): return 1
    if (path.read_text(encoding="utf-8") if path.exists() else "")!=old: raise ValueError("Configuração mudou; revise novamente")
    ensure_hushlogin()
    write_config(path,config)
    if shutil.which("termux-reload-settings"): run(["termux-reload-settings"])
    return 0

def storage_access(apply=False):
    mobile_only()
    print("termux-setup-storage solicita permissão Android e cria atalhos em ~/storage.")
    if not apply: return 0
    if not confirm("ARMAZENAMENTO"): return 1
    return run(["termux-setup-storage"])

def settings_report():
    env=environment()
    checks={}
    for name,argv in (("hostname",["hostname"]),("locale",["locale"]),("timezone",["date","+%Z %z"]),("keymap",["localectl","status"]),("bootloader",["bootctl","status","--no-pager"])):
        if name in ("keymap","bootloader") and env["init"]!="systemd": continue
        if shutil.which(argv[0]):
            r=query(argv)
            checks[name]=r.stdout[:6000] if r and not r.returncode else "indisponível"
    return {"environment":env,"settings":checks,
        "guided":["timezone","hostname","locale","keymap","users","bootloader","disk","encryption","swap"],
        "note":"Bootloader, usuários, partições, criptografia e swap: inspeção/guia, sem mutação. Locale/timezone/hostname/keymap aplicáveis apenas em host Arch systemd nesta fase."}

def settings_plan(name,value,env=None):
    env=environment() if env is None else env
    if env["distribution"]!="arch" or env["init"]!="systemd" or env["guest"]: raise ValueError("Alteração disponível apenas no host Arch/systemd; preserve configuração das demais distribuições.")
    if name=="timezone":
        if not re.fullmatch(r"[A-Za-z0-9_+-]+(?:/[A-Za-z0-9_+-]+){0,3}",value) or not (Path("/usr/share/zoneinfo")/value).is_file(): raise ValueError("Timezone não encontrado")
        old=query(["timedatectl","show","-p","Timezone","--value"])
        command=["sudo","timedatectl","set-timezone",value]
    elif name=="hostname":
        if not re.fullmatch(r"[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?",value): raise ValueError("Hostname inválido")
        old=query(["hostnamectl","--static"])
        command=["sudo","hostnamectl","set-hostname",value]
    elif name=="locale":
        if not re.fullmatch(r"[a-zA-Z]{2,3}_[a-zA-Z]{2,3}\.UTF-8",value): raise ValueError("Locale UTF-8 inválido")
        installed=query(["locale","-a"])
        if not installed or installed.returncode or value.lower().replace("-","") not in [x.lower().replace("-","") for x in installed.stdout.splitlines()]: raise ValueError("Locale ainda não gerado; revise /etc/locale.gen e locale-gen manualmente")
        old=query(["localectl","status"])
        command=["sudo","localectl","set-locale","LANG="+value]
    elif name=="keymap":
        if not TOKEN.fullmatch(value): raise ValueError("Keymap inválido")
        available=query(["localectl","list-keymaps"])
        if not available or available.returncode or value not in available.stdout.splitlines(): raise ValueError("Keymap não encontrado")
        old=query(["localectl","status"])
        command=["sudo","localectl","--no-convert","set-keymap",value]
    else: raise ValueError("Configuração desconhecida")
    if not old or old.returncode: raise ValueError("Não foi possível consultar a configuração anterior")
    return {"environment":env,"setting":name,"before":old.stdout.strip(),"after":value,"command":command,
            "note":"Altera somente a opção escolhida. Guarde o valor anterior para reversão manual."}

def settings_apply(name,value,apply=False):
    report=settings_plan(name,value)
    print(json.dumps(report,ensure_ascii=False,indent=2))
    if not apply: return 0
    if not confirm("CONFIGURAR"): return 1
    if settings_plan(name,value)!=report: raise ValueError("Estado mudou; revise novamente")
    return run(report["command"])

def menu():
    if not sys.stdin.isatty(): raise ValueError("Menu requer terminal")
    env=environment()
    print("\nDARFINOS / ARCH SUITE · "+env["distribution"]+" / "+env["init"])
    while True:
        kinds=("mobile",) if env["distribution"]=="termux" else ("desktop","setup")
        print("\n1. Perfis "+kinds[0])
        if len(kinds)>1: print("2. Configuração do sistema")
        else: print("2. Arch PRoot\n3. Silenciar boas-vindas\n4. Teclas extras e MOTD\n5. Acesso ao armazenamento Android\n6. Mobile Home\n7. Mobile Desktop (X11)")
        if env["distribution"]!="termux": print("3. Configurações locais · 4. Serviços / init")
        print("D. Diagnóstico · Q. Voltar")
        key=input("> ").strip().lower()
        if key in ("q","0",""): return 0
        try:
            if key=="d": print(json.dumps(system_report(),ensure_ascii=False,indent=2))
            elif key=="2" and env["distribution"]=="termux":
                action=input("Arch [install/list/enter/update]: ").strip()
                proot_action(action,action in ("install","update"))
            elif key=="3" and env["distribution"]=="termux": quiet_login(True)
            elif key=="4" and env["distribution"]=="termux": mobile_config(True)
            elif key=="5" and env["distribution"]=="termux": storage_access(True)
            elif key=="6" and env["distribution"]=="termux":
                from darfinos_mobile import home
                home()
            elif key=="7" and env["distribution"]=="termux":
                from darfinos_mobile import x11_menu
                x11_menu()
            elif key=="3":
                print(json.dumps(settings_report(),ensure_ascii=False,indent=2))
                name=input("timezone/hostname/locale/keymap (Enter volta): ").strip()
                if name: settings_apply(name,input("Novo valor: ").strip(),True)
            elif key=="4":
                print("Serviços: "+", ".join(SERVICE_PACKAGES))
                name=input("Serviço (Enter volta): ").strip()
                if name: service_report(name,False)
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
    p.add_argument("--action",choices=("start","stop"))
    p.add_argument("--apply",action="store_true")
    for name in ("mobile-config","storage-access"):
        p=sub.add_parser(name)
        p.add_argument("--apply",action="store_true")
    sub.add_parser("settings")
    p=sub.add_parser("configure")
    p.add_argument("name",choices=("timezone","hostname","locale","keymap"))
    p.add_argument("value")
    p.add_argument("--apply",action="store_true")
    sub.add_parser("mobile-home")
    sub.add_parser("mobile-features")
    p=sub.add_parser("mobile-device")
    p.add_argument("name",choices=("battery","volume","wifi"))
    p=sub.add_parser("mobile-mode")
    p.add_argument("name",choices=("minimal","terminal","mobile","developer","tablet","desktop","hybrid"))
    p.add_argument("--apply",action="store_true")
    from darfinos_mobile import attach_x11
    attach_x11(sub)
    sub.add_parser("doctor")
    sub.add_parser("menu")
    args=parser.parse_args(argv)
    try:
        if args.cmd in ("desktop","setup","mobile"):
            if args.action=="list": print(json.dumps(profiles(args.cmd),ensure_ascii=False,indent=2)); return 0
            return install_profiles(args.cmd,args.ids,args.action=="install" and args.apply)
        if args.cmd=="proot": return proot_action(args.action,args.apply)
        if args.cmd=="quiet-login": return quiet_login(args.apply)
        if args.cmd=="service": return service_action(args.name,args.action,args.apply) if args.action else service_report(args.name,args.apply)
        if args.cmd=="mobile-config": return mobile_config(args.apply)
        if args.cmd=="storage-access": return storage_access(args.apply)
        if args.cmd=="settings": print(json.dumps(settings_report(),ensure_ascii=False,indent=2)); return 0
        if args.cmd=="configure": return settings_apply(args.name,args.value,args.apply)
        if args.cmd in ("mobile-home","mobile-features","mobile-device","mobile-mode"):
            import darfinos_mobile as mobile
            if args.cmd=="mobile-home": return mobile.home()
            if args.cmd=="mobile-mode": return mobile.mode(args.name,args.apply)
            data=mobile.features() if args.cmd=="mobile-features" else mobile.device(args.name)
            print(json.dumps(data,ensure_ascii=False,indent=2)); return 0
        if args.cmd=="x11":
            from darfinos_mobile import dispatch_x11
            return dispatch_x11(args)
        if args.cmd=="menu": return menu()
        print(json.dumps(system_report(),ensure_ascii=False,indent=2)); return 0
    except (ValueError,OSError,EOFError) as exc:
        print("DarfinOS Suite: "+str(exc),file=sys.stderr); return 2
    except KeyboardInterrupt: return 130

if __name__=="__main__":
    raise SystemExit(main())
