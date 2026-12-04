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
