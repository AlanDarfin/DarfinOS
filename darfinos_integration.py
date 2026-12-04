#!/usr/bin/env python3
"""Optional, user-local desktop entry and shell completions."""
import argparse
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import darfinos_suite as suite

ROOT=Path(__file__).resolve().parent

def desktop_exec(path):
    value=str(path)
    if any(ord(c)<32 for c in value): raise ValueError("Caminho inválido.")
    # Desktop Entry Exec escaping plus literal field-code percent.
    return '"'+value.replace("\\","\\\\\\\\").replace('"','\\"').replace('$','\\$').replace('`','\\`').replace('%','%%')+'"'

def write_new(path,body):
    path.parent.mkdir(parents=True,exist_ok=True)
    if path.is_symlink() or path.exists():
        if path.is_file() and not path.is_symlink() and path.read_bytes()==body: return
        raise ValueError("Arquivo existente preservado: "+str(path))
    with tempfile.NamedTemporaryFile(dir=path.parent,delete=False) as tmp:
        tmp.write(body);name=Path(tmp.name)
    try:
        name.chmod(0o644)
        os.link(name,path)
    finally: name.unlink(missing_ok=True)

def main(argv=None):
    p=argparse.ArgumentParser()
    p.add_argument("kind",choices=("desktop","bash","fish","zsh"))
    p.add_argument("--apply",action="store_true")
    a=p.parse_args(argv)
    try:
        if os.geteuid()==0: raise ValueError("Execute como usuário comum.")
        home=Path.home()
        data=Path(os.environ.get("XDG_DATA_HOME",home/".local/share"))
        config=Path(os.environ.get("XDG_CONFIG_HOME",home/".config"))
        exe=shutil.which("darfinos")
        if not exe or Path(exe).resolve()!=ROOT/"darfinos":
            raise ValueError("Use o executável instalado no PATH.")
        if a.kind=="desktop":
            env=suite.environment()
            if env["guest"] or env["distribution"] not in ("arch","artix","cachyos","omarchy"):
                raise ValueError("Atalho desktop somente em host Linux suportado.")
            path=data/"applications"/"darfinos-app.desktop"
            body=("""[Desktop Entry]
Type=Application
Name=DarfinOS
Comment=Central de controle do sistema
Icon=utilities-terminal
Terminal=true
Categories=System;Settings;
Exec="""+desktop_exec(exe)+"\n").encode()
        else:
            path={"bash":data/"bash-completion/completions/darfinos","fish":config/"fish/completions/darfinos.fish","zsh":data/"zsh/site-functions/_darfinos"}[a.kind]
            body=subprocess.check_output([exe,"completion",a.kind],timeout=10)
        print(path)
        if not a.apply: return 0
        if not suite.confirm("INTEGRAR"): return 1
        write_new(path,body)
        if a.kind=="zsh": print("Adicione o diretório ao fpath antes de compinit, se necessário.")
        return 0
    except (OSError,ValueError,subprocess.SubprocessError) as exc:
        print(exc,file=sys.stderr);return 2

if __name__=="__main__": sys.exit(main())
