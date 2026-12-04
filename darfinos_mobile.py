"""DarfinOS Mobile Home: narrow terminal launcher and explicit device queries."""
from __future__ import annotations

import curses
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import textwrap
import darfinos_suite as suite

APPS={
    "fish":("Fish","Shell interativo",["fish"]),
    "bash":("Bash","Shell tradicional",["bash"]),
    "yazi":("Yazi","Gerenciador de arquivos",["yazi"]),
    "ranger":("Ranger","Navegador de arquivos",["ranger"]),
    "nano":("Nano","Editor de texto",["nano"]),
    "neovim":("Neovim","Editor de código",["nvim"]),
    "tmux":("Tmux","Sessões e painéis",["tmux"]),
    "btop":("Btop","Monitor de recursos",["btop"]),
    "glow":("Glow","Leitor Markdown",["glow"]),
    "newsboat":("Newsboat","Leitor RSS",["newsboat"]),
    "tasks":("Taskwarrior","Lista de tarefas",["task","list"]),
    "calendar":("Calcurse","Agenda local",["calcurse"]),
    "calculator":("bc","Calculadora",["bc"]),
    "storage":("Ncdu","Uso de armazenamento",["ncdu"]),
}
DEVICE={
    "battery":("Bateria",["termux-battery-status"]),
    "volume":("Volume",["termux-volume"]),
    "wifi":("Conexão Wi-Fi",["termux-wifi-connectioninfo"]),
}
CAPABILITIES={
    "battery":"termux-battery-status","volume":"termux-volume",
    "wifi":"termux-wifi-connectioninfo","brightness":"termux-brightness",
    "clipboard":"termux-clipboard-set","notifications":"termux-notification",
    "share":"termux-share","vibration":"termux-vibrate",
    "x11":"termux-x11","proot":"proot-distro",
}
MODES={
    "minimal":["essentials"],
    "terminal":["essentials","shell"],
    "mobile":["essentials","files","productivity","pocket","android"],
    "developer":["essentials","shell","development"],
    "tablet":["essentials","files","media","productivity"],
    "desktop":["essentials","shell","proot","files"],
    "hybrid":["essentials","shell","files","proot","productivity"],
}

def features():
    suite.mobile_only()
    return {"features":{key:{"command":cmd,"status":"unknown" if shutil.which(cmd) else "unavailable"}
                         for key,cmd in CAPABILITIES.items()},
            "note":"Comando presente não confirma aplicativo Android, permissão ou sessão ativa. Consulte o recurso explicitamente."}

def device(name):
    suite.mobile_only()
    if name not in DEVICE:
        raise ValueError("Consulta não cadastrada")
    label,argv=DEVICE[name]
    if not shutil.which(argv[0]):
        return {"name":name,"status":"unavailable","note":"Instale o pacote termux-api e o aplicativo complementar compatível."}
    r=suite.query(argv,8)
    if not r or r.returncode:
        return {"name":name,"status":"unknown","note":"Sem resposta válida; confira aplicativo Termux:API e permissões."}
    try:
        data=json.loads(r.stdout)
        if not isinstance(data,(dict,list)) or (isinstance(data,dict) and "error" in data):
            raise ValueError("Resposta inválida")
    except (ValueError,TypeError):
        return {"name":name,"status":"unknown","note":"API não forneceu JSON válido."}
    return {"name":name,"status":"available","data":data}

def apps():
    return [{"id":key,"title":label,"detail":detail,"argv":argv}
            for key,(label,detail,argv) in APPS.items() if shutil.which(argv[0])]

def launch(name):
    suite.mobile_only()
    if name not in APPS:
        raise ValueError("Aplicativo fora do catálogo")
    argv=APPS[name][2]
    exe=shutil.which(argv[0])
    if not exe:
        raise ValueError("Aplicativo não instalado")
    return subprocess.run([exe,*argv[1:]],check=False).returncode

def mode(name,apply=False):
    suite.mobile_only()
    if name not in MODES:
        raise ValueError("Modo desconhecido")
    # A mode is an actual package selection, not an alleged performance boost.
    return suite.install_profiles("mobile",MODES[name],apply)

def rows():
    result=[("Arch Suite","Instalar e configurar módulos","suite",None),
            ("Arch PRoot","Abrir ambiente Arch, se instalado","proot",None),
            ("Mobile Desktop","Xfce e i3 pelo Termux:X11","x11",None),
            ("Recursos Android","Ver comandos presentes, sem testar permissões","features",None)]
    result += [(label,"Consultar Termux:API sob demanda","device",key) for key,(label,argv) in DEVICE.items() if shutil.which(argv[0])]
    result += [(item["title"],item["detail"],"app",item["id"]) for item in apps()]
    return result

def hit_test(kind,x,y,top,count,height,width):
    if kind in ("up","down"):
        return kind,None
    if kind not in ("click","double") or not (0<=x<width and 2<=y<2+height):
        return None,None
    index=top+y-2
    if not 0<=index<count:
        return None,None
    return ("open" if kind=="double" else "focus"),index

def mouse():
    try:
        _,x,y,_,flags=curses.getmouse()
    except curses.error:
        return None
    for name,kind in (("BUTTON4_PRESSED","up"),("BUTTON5_PRESSED","down"),("BUTTON1_DOUBLE_CLICKED","double"),("BUTTON1_CLICKED","click")):
        if flags & getattr(curses,name,0):
            return kind,x,y
    return None

def activate(row):
    _,_,kind,value=row
    if kind=="suite":
        for p in suite.profiles("mobile"): print(p["id"],"·",p["title"],"·",p["detail"])
        ids=input("Perfis separados por espaço (Enter volta): ").split()
        return suite.install_profiles("mobile",ids,True) if ids else 0
    if kind=="proot":
        if not shutil.which("proot-distro") or not suite.proot_exists():
            print("Arch PRoot ainda não detectado. Instale-o pela Arch Suite.")
            return 1
        return suite.proot_action("enter")
    if kind=="x11": return x11_menu()
    if kind=="app": return launch(value)
    data=features() if kind=="features" else device(value)
    print(json.dumps(data,ensure_ascii=False,indent=2))
    return 0

def home_screen(win):
    try: curses.curs_set(0)
    except curses.error: pass
    win.keypad(True)
    try:
        curses.start_color()
        curses.use_default_colors()
        curses.init_pair(1,curses.COLOR_YELLOW,-1)
        accent=curses.color_pair(1)|curses.A_BOLD
    except curses.error: accent=curses.A_BOLD
    try:
        curses.mousemask(curses.ALL_MOUSE_EVENTS)
        curses.mouseinterval(180)
    except curses.error: pass
    items=rows()
    cursor=top=0
    while True:
        h,w=win.getmaxyx()
        win.erase()
        def put(y,x,value,style=0):
            if 0<=y<h and 0<=x<w-1:
                try: win.addnstr(y,x,str(value),max(0,w-x-1),style)
                except curses.error: pass
        if h<8 or w<20:
            put(0,0,"Amplie terminal · Q sai")
            win.refresh()
            if win.getch() in (27,ord("q"),ord("Q")): return
            continue
        height=max(1,h-6)
        cursor=max(0,min(cursor,len(items)-1))
        top=max(0,min(top,max(0,len(items)-height)))
        if cursor<top: top=cursor
        if cursor>=top+height: top=cursor-height+1
        put(0,1,"DARFINOS MOBILE",accent)
        put(1,1,f"{cursor+1}/{len(items)} · aplicativos e controles")
        for i in range(top,min(top+height,len(items))):
            put(2+i-top,1,("› " if i==cursor else "  ")+items[i][0],curses.A_REVERSE if i==cursor else 0)
        for i,line in enumerate(textwrap.wrap(items[cursor][1],max(1,w-3))[:2]):
            put(h-4+i,1,line,accent if i==0 else 0)
        put(h-2,1,"↑↓ selecionar · Enter abrir")
        put(h-1,1,"R atualizar · Q voltar")
        win.refresh()
        key=win.getch()
        if key in (27,ord("q"),ord("Q")): return
        if key==curses.KEY_RESIZE: continue
        if key==curses.KEY_MOUSE:
            event=mouse()
            if not event: continue
            action,index=hit_test(*event,top,len(items),height,w)
            if action in ("up","down"): cursor+=-3 if action=="up" else 3; continue
            if index is None: continue
            cursor=index
            if action=="focus": continue
            key=10
        if key in (curses.KEY_UP,ord("k")): cursor-=1
        elif key in (curses.KEY_DOWN,ord("j")): cursor+=1
        elif key==curses.KEY_NPAGE: cursor+=height
        elif key==curses.KEY_PPAGE: cursor-=height
        elif key==curses.KEY_HOME: cursor=0
        elif key==curses.KEY_END: cursor=len(items)-1
        elif key in (ord("r"),ord("R")): items=rows()
        elif key in (10,13,curses.KEY_ENTER):
            curses.def_prog_mode()
            curses.endwin()
            try:
                activate(items[cursor])
                input("\nEnter para voltar...")
            except (ValueError,OSError,EOFError,KeyboardInterrupt) as exc:
                print(str(exc),file=sys.stderr)
                try: input("Enter para voltar...")
                except (EOFError,KeyboardInterrupt): pass
            finally:
                curses.reset_prog_mode()
                win.refresh()
                items=rows()

def home():
    suite.mobile_only()
    if not sys.stdin.isatty() or not sys.stdout.isatty():
        raise ValueError("Mobile Home exige terminal interativo.")
    curses.wrapper(home_screen)
    return 0


# Graphical guests use a fixed container and a finite set of package profiles.
# Never install host desktop profiles inside PRoot or start a system init.
X11_PROFILES={
    "xfce":("Xfce",["xfce4","xfce4-terminal","dbus","xorg-xdpyinfo","ttf-dejavu"],"/usr/bin/xfce4-session"),
    "i3":("i3",["i3-wm","i3status","dmenu","xterm","dbus","xorg-xdpyinfo","ttf-dejavu"],"/usr/bin/i3"),
}
X11_APK="https://github.com/termux/termux-x11/releases/tag/nightly"

def x11_display(value):
    if type(value) is not int or not 1<=value<=9:
        raise ValueError("Display permitido: 1 a 9")
    return ":"+str(value)

def x11_flags(help_text, graphical):
    if "--isolated" not in help_text:
        raise ValueError("PRoot-Distro sem opção --isolated; atualize pelo Termux")
    result=["--isolated"]
    if graphical:
        if "--shared-x11" in help_text: result.append("--shared-x11")
        elif "--shared-tmp" in help_text: result.append("--shared-tmp")
        else: raise ValueError("PRoot-Distro sem compartilhamento X11 compatível")
    return result

def guest_login(graphical=False):
    suite.mobile_only()
    if not shutil.which("proot-distro") or not suite.proot_exists():
        raise ValueError("Instale primeiro o Arch PRoot pela Suite")
    r=suite.query(["proot-distro","login","--help"])
    if not r or r.returncode:
        raise ValueError("Não foi possível verificar opções do PRoot-Distro")
    return ["proot-distro","login",*x11_flags(r.stdout,graphical),"archlinux","--"]

def guest_identity(base):
    # Query inside the container rather than trusting its alias or following a
    # guest absolute symlink on the host. Older rootfs may migrate on first login.
    result=suite.query(base+["/usr/bin/cat","/etc/os-release"],30)
    if not result or result.returncode:
        raise ValueError("Não foi possível identificar o guest")
    ident=next((line[3:].strip().strip('"').strip("'") for line in result.stdout.splitlines() if line.startswith("ID=")),"")
    if ident not in ("arch","archarm"):
        raise ValueError("O alias archlinux não aponta para Arch/Arch Linux ARM")
    return ident

def x11_socket(display):
    return Path(os.environ["PREFIX"])/"tmp/.X11-unix"/("X"+str(display))

def x11_status(display=1):
    suite.mobile_only()
    x11_display(display)
    socket=x11_socket(display)
    apk=suite.query(["/system/bin/pm","path","com.termux.x11"],5)
    apk_present=bool(apk and not apk.returncode and any(l.startswith("package:") for l in apk.stdout.splitlines()))
    return {"display":x11_display(display),"companion":bool(shutil.which("termux-x11")),
            "android_app":"detected" if apk_present else "unverified",
            "guest_detected":suite.proot_exists(),"socket_present":socket.is_socket(),
            "socket_path":str(socket),"apk_release":X11_APK,
            "profiles":list(X11_PROFILES),
            "note":"Socket não comprova sessão ativa. APK deve ser instalado pelo usuário; PRoot não é isolamento de segurança."}

def x11_host_install(apply=False):
    suite.mobile_only()
    plan={"repository":["pkg","install","x11-repo"],
          "companion":["pkg","install","termux-x11-nightly"],
          "android_app":X11_APK,
          "note":"Adiciona repositório gráfico oficial Termux; APK separado. Nenhum APK instalado automaticamente."}
    print(json.dumps(plan,ensure_ascii=False,indent=2))
    if not apply: return 0
    if not suite.confirm("X11"): return 1
    if shutil.which("termux-x11"):
        print("Comando termux-x11 já instalado.")
        return 0
    rc=suite.run(plan["repository"])
    if rc: return rc
    r=suite.query(["apt-cache","show","termux-x11-nightly"])
    if not r or r.returncode or "Package: termux-x11-nightly" not in r.stdout.splitlines():
        raise ValueError("Pacote complementar não encontrado; confira x11-repo e índice do Termux")
    return suite.run(plan["companion"])

def x11_guest_install(profile,apply=False):
    if profile not in X11_PROFILES: raise ValueError("Perfil gráfico inválido")
    base=guest_login()
    _,packages,_=X11_PROFILES[profile]
    argv=base+["/usr/bin/pacman","-Syu","--needed",*packages]
    print(json.dumps({"profile":profile,"command":argv,"note":"Atualização completa do guest Arch e instalação de pacotes nativos; sem alterar pacotes do host ou iniciar serviços."},ensure_ascii=False,indent=2))
    if not apply: return 0
    if not suite.confirm("DESKTOP"): return 1
    if guest_login()!=base: raise ValueError("Configuração PRoot mudou")
    guest_identity(base)
    return suite.run(argv)

def x11_session_plan(profile,display,dpi,legacy=False,bgra=False):
    if profile not in X11_PROFILES: raise ValueError("Perfil gráfico inválido")
    name=x11_display(display)
    if type(dpi) is not int or not 72<=dpi<=240: raise ValueError("DPI permitido: 72 a 240")
    base=guest_login(True)
    server=["termux-x11",name,"-nolisten","tcp","-dpi",str(dpi)]
    if legacy: server.append("-legacy-drawing")
    if bgra: server.append("-force-bgra")
    client=base+["/usr/bin/env","DISPLAY="+name,"/usr/bin/dbus-run-session","--",X11_PROFILES[profile][2]]
    probe=base+["/usr/bin/env","DISPLAY="+name,"/usr/bin/xdpyinfo"]
    return {"profile":profile,"display":name,"server":server,"client":client,"probe":probe,
        "sharing":next(x for x in base if x.startswith("--shared-")),
        "note":"Servidor local, sem TCP. Não compartilha HOME nem armazenamento por solicitação. X11 não isola clientes entre si."}

def x11_server(display=1,dpi=120,legacy=False,bgra=False,apply=False):
    suite.mobile_only()
    name=x11_display(display)
    if type(dpi) is not int or not 72<=dpi<=240: raise ValueError("DPI permitido: 72 a 240")
    argv=["termux-x11",name,"-nolisten","tcp","-dpi",str(dpi)]
    if legacy: argv.append("-legacy-drawing")
    if bgra: argv.append("-force-bgra")
    print(json.dumps({"command":argv,"note":"Execute em uma sessão Termux dedicada; Ctrl+C encerra o processo em primeiro plano. Não encerra outros servidores."},ensure_ascii=False,indent=2))
    if not apply: return 0
    if not shutil.which(argv[0]): raise ValueError("Instale x11 host e o aplicativo Android")
    path=x11_socket(display)
    if path.exists() or path.is_symlink():
        raise ValueError("Display ocupado ou socket residual; revise manualmente, não removeremos")
    if not suite.confirm("X11"): return 1
    if path.exists() or path.is_symlink(): raise ValueError("Display mudou")
    # Foreground server: no background PID guessing, pkill, or socket removal.
    env={k:v for k,v in os.environ.items() if k!="TERMUX_X11_XSTARTUP"}
    env["TMPDIR"]=str(Path(os.environ["PREFIX"])/"tmp")
    return subprocess.run(argv,env=env,check=False).returncode

def x11_session(profile,display=1,dpi=120,legacy=False,bgra=False,apply=False):
    report=x11_session_plan(profile,display,dpi,legacy,bgra)
    print(json.dumps(report,ensure_ascii=False,indent=2))
    if not apply: return 0
    if not shutil.which("termux-x11"): raise ValueError("Instale x11 host e o aplicativo Android")
    if not x11_socket(display).is_socket():
        raise ValueError("Inicie o servidor em outra sessão Termux com x11 server --apply")
    if not suite.confirm("SESSAO"): return 1
    if x11_session_plan(profile,display,dpi,legacy,bgra)!=report:
        raise ValueError("Configuração PRoot mudou")
    guest_identity(guest_login())
    # Check the actual X connection before starting any window manager.
    result=suite.query(report["probe"],12)
    if not result or result.returncode:
        raise ValueError("Conexão X11 falhou; confira DISPLAY, aplicativo, socket e xorg-xdpyinfo")
    return suite.run(report["client"])

def x11_menu():
    suite.mobile_only()
    while True:
        print("\nMOBILE DESKTOP / TERMUX:X11")
        print("1. Diagnóstico\n2. Instalar servidor Termux\n3. Instalar Xfce no Arch\n4. Instalar i3 no Arch\n5. Iniciar servidor (terminal dedicado)\n6. Abrir Xfce\n7. Abrir i3\nQ. Voltar")
        key=input("> ").strip().lower()
        if key in ("q",""): return 0
        try:
            if key=="1": print(json.dumps(x11_status(),ensure_ascii=False,indent=2))
            elif key=="2": x11_host_install(True)
            elif key in ("3","4"): x11_guest_install("xfce" if key=="3" else "i3",True)
            elif key=="5": x11_server(apply=True)
            elif key in ("6","7"): x11_session("xfce" if key=="6" else "i3",apply=True)
        except (ValueError,OSError) as exc: print(str(exc),file=sys.stderr)
        except KeyboardInterrupt: return 0

def attach_x11(sub):
    parser=sub.add_parser("x11",help="Termux:X11 e desktop no Arch PRoot")
    actions=parser.add_subparsers(dest="x11_action",required=True)
    p=actions.add_parser("status")
    p.add_argument("--display",type=int,default=1)
    p=actions.add_parser("host")
    p.add_argument("--apply",action="store_true")
    p=actions.add_parser("install")
    p.add_argument("profile",choices=sorted(X11_PROFILES))
    p.add_argument("--apply",action="store_true")
    for name in ("server","start"):
        p=actions.add_parser(name)
        if name=="start": p.add_argument("profile",choices=sorted(X11_PROFILES))
        p.add_argument("--display",type=int,default=1)
        p.add_argument("--dpi",type=int,default=120)
        p.add_argument("--legacy-drawing",action="store_true")
        p.add_argument("--force-bgra",action="store_true")
        p.add_argument("--apply",action="store_true")
    actions.add_parser("menu")

def dispatch_x11(args):
    if args.x11_action=="status":
        print(json.dumps(x11_status(args.display),ensure_ascii=False,indent=2)); return 0
    if args.x11_action=="host": return x11_host_install(args.apply)
    if args.x11_action=="install": return x11_guest_install(args.profile,args.apply)
    if args.x11_action=="menu": return x11_menu()
    options=(args.display,args.dpi,args.legacy_drawing,args.force_bgra,args.apply)
    if args.x11_action=="server": return x11_server(*options)
    return x11_session(args.profile,*options)
