#!/usr/bin/env python3
"""Opt-in Darsh, terminal workspace and native repository explorer."""
import hashlib
import json
import os
from pathlib import Path
import shlex
import shutil
import subprocess
import sys
import darfinos_suite as suite

ROOT=Path(__file__).resolve().parent
TOOLS={
 "logs":("lnav","Logs locais; darfinos workspace tool lnav ARQUIVO","lnav","lnav"),
 "json":("jless","JSON local; darfinos workspace tool jless ARQUIVO","jless","jless"),
 "gitui":("GitUI","Git interativo; alternativa opcional ao Lazygit","gitui","gitui"),
 "network-route":("Trippy","Diagnóstico com alvo explícito; a Suite não inicia sondagens","trippy",None),
 "files":("Yazi","Arquivos e prévias","yazi","yazi"),
 "editor":("Neovim","Editor de texto e código","neovim","neovim"),
 "markdown":("Glow","Leitura Markdown","glow","glow"),
 "images":("Chafa","Imagens no terminal","chafa","chafa"),
 "sessions":("Zellij","Sessões e painéis","zellij","zellij"),
 "tmux":("Tmux","Multiplexador","tmux","tmux"),
 "monitor":("Btop","CPU, memória, processos","btop","btop"),
 "web":("Lynx","Navegação textual; não substitui todo navegador moderno","lynx","lynx"),
 "browsh":("Browsh","Navegador interativo no terminal; requer Firefox e instalação opcional (AUR/manual)","browsh",None),
 "rss":("Newsboat","Leitor RSS","newsboat","newsboat"),
 "calendar":("Calcurse","Agenda local","calcurse","calcurse"),
 "tasks":("Taskwarrior","Tarefas","task","taskwarrior"),
 "media":("MPV","Mídia; depende da saída disponível","mpv","mpv"),
 "convert":("FFmpeg","Conversão multimídia","ffmpeg","ffmpeg"),
 "search":("FZF","Busca interativa","fzf","fzf"),
 "navigation":("Zoxide","Navegação rápida","zoxide","zoxide"),
 "git":("Lazygit","Git interativo","lazygit","lazygit"),
 "disk":("Ncdu","Armazenamento","ncdu","ncdu"),
 "pdf":("Poppler","Texto e PDF","poppler","poppler"),
 "notes":("Obsidian desktop + CLI","Registre o CLI nas configurações do desktop.","obsidian",None),
 "prompt":("Starship","Prompt personalizável","starship","starship"),
 "shell":("Bash / Darsh","Perfil Bash opt-in do DarfinOS","bash","bash"),
}
def inventory():
    env=suite.environment()
    dist=env["distribution"]
    if env["guest"] or dist not in ("arch","cachyos","omarchy","artix","termux"):
        raise ValueError("Ambiente não homologado.")
    available,installed=suite.inventory(env)
    # A manually installed release binary is usable even without a pacman record.
    installed=set(installed)
    if shutil.which("browsh"):
        installed.add("browsh")
    # Use exactly the native package candidates already filtered by Suite.
    return dist,available,installed

def catalog(kind, search=""):
    dist,available,installed=inventory()
    steps=[]
    if kind=="repository":
        if len(search)>200: raise ValueError("Busca muito longa.")
        q=search.casefold().strip()
        matches=[name for name,target in available.items() if q in (name+" "+target).casefold()]
        matches.sort(key=lambda name:(name.casefold()!=q,not name.casefold().startswith(q),name))
        for name in matches[:160]:
            target=available[name]
            group=target.split("/",1)[0] if "/" in target else "Índice local"
            steps.append({"id":name,"title":name,"group":group,"description":"Candidato nativo: "+target,"status":"installed" if name in installed else "not_detected","packages":[target]})
        note=f"{len(matches)} resultados · até 160 por busca. / e Enter consultam o índice."
    elif kind=="workspace":
        for key,(title,desc,desktop,mobile) in TOOLS.items():
            name=mobile if dist=="termux" else desktop
            if name and (name in available or name in installed):
                blocked=""
            elif key=="browsh":
                blocked="Instalação manual/AUR; requer Firefox e não é gerenciada pela suíte."
            else:
                blocked="Indisponível nas fontes nativas."
            steps.append({"id":key,"title":title,"description":desc,"group":"Terminal-first","packages":[name] if name else [],"blocked":blocked,"status":"installed" if name in installed else "blocked" if blocked else "not_detected"})
        note="Ferramentas opcionais; não remove desktop."
    else: raise ValueError("Categoria desconhecida.")
    return {"schema":1,"distribution":dist,"steps":steps,"note":note}

def plan(kind,ids):
    if not ids or len(ids)>160 or len(ids)!=len(set(ids)): raise ValueError("Seleção inválida.")
    dist,available,installed=inventory()
    packages={};targets=[]
    for ident in ids:
        if kind=="repository": name=ident
        elif kind=="workspace" and ident in TOOLS: name=TOOLS[ident][3 if dist=="termux" else 2]
        else: raise ValueError("Item desconhecido.")
        if not name or (name not in available and name not in installed): raise ValueError("Pacote indisponível: "+ident)
        target=available.get(name,name);packages[ident]=[target]
        if name not in installed: targets.append(target)
    cmds=[(["pkg","install"] if dist=="termux" else ["sudo","pacman","-S","--needed"])+list(dict.fromkeys(targets))] if targets else []
    payload={"schema":1,"distribution":dist,"requested":ids,"steps":ids,"added":[],"warnings":{},"packages":packages,"commands":[shlex.join(c) for c in cmds],"denied":"","note":"Índice local: não atualiza repos, não usa AUR e não remove pacotes."}
    payload["token"]=hashlib.sha256(json.dumps([kind,payload,cmds],sort_keys=True,ensure_ascii=False).encode()).hexdigest()
    return payload,cmds

def obsidian_cli():
    env=suite.environment()
    if env["distribution"]=="termux" or env["guest"]:
        raise ValueError("CLI oficial requer Obsidian desktop em execução; no Termux use Markdown local.")
    path=Path.home()/".local/bin/obsidian"
    if not path.is_file() or not os.access(path,os.X_OK):
        raise ValueError("Ative a interface de linha de comando em Configurações > Geral no Obsidian e registre o CLI.")
    return str(path)

def main():
    args=sys.argv[1:]
    try:
        if args==["darsh"]:
            bash=shutil.which("bash")
            if not bash or not sys.stdin.isatty(): raise ValueError("Darsh exige Bash e terminal interativo.")
            os.chdir(Path.home())
            return subprocess.run([bash,"--noprofile","--rcfile",str(ROOT/"shell/darsh.bash"),"-i"],check=False).returncode
        if args==["obsidian-status"]:
            print("Obsidian CLI — requer desktop em execução.")
            try: print("Registrado: "+obsidian_cli())
            except ValueError as exc: print(str(exc))
            print("Exemplo: darfinos obsidian help")
            return 0
        if args and args[0]=="obsidian":
            return subprocess.run([obsidian_cli()]+args[1:],check=False).returncode
        raise ValueError("Use darsh, obsidian-status ou obsidian.")
    except (OSError,ValueError) as exc:
        print("DarfinOS:",exc,file=sys.stderr);return 2
if __name__=="__main__":sys.exit(main())
