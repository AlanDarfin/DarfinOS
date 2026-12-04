#!/usr/bin/env python3
"""DarfinOS Indie Workstation: catalog, native package plans, local reports, MCP."""
from __future__ import annotations
import argparse
import datetime
import json
import os
from pathlib import Path
import re
import shlex
import shutil
import subprocess
import sys
import tarfile
import tempfile

ROOT = Path(__file__).resolve().parent
SUPPORTED = {"arch", "cachyos", "omarchy", "termux"}
TOKEN = re.compile(r"^[A-Za-z0-9][A-Za-z0-9_.+@-]{0,99}$")
TASKS = {"system-report": "daily", "updates": "daily", "storage": "weekly", "backup": "weekly"}
GUIDES = {
    "dotfiles-sync": "Revisar git status e diff; sincronização remota exige autorização.",
    "game-pause": "Selecionar serviços e implementar restauração antes de ativar.",
    "theme-switch": "Usar Oficina de Temas; troca agendada ainda experimental.",
}


def query(argv, timeout=8):
    try:
        return subprocess.run(argv, capture_output=True, text=True, timeout=timeout,
                              env={**os.environ, "LC_ALL": "C"}, check=False)
    except (OSError, subprocess.TimeoutExpired):
        return None


def distro():
    result = query(["bash", str(ROOT / "DarfinOSInstallScript.sh"), "--distribution"], 25)
    first = result.stdout.splitlines()[0].split("\t") if result and result.returncode == 0 and result.stdout else []
    return first[1] if len(first) == 2 and first[0] == "distribution" and first[1] in SUPPORTED else "unsupported"


def catalog(path=None):
    data = json.loads((path or ROOT / "indie-catalog.json").read_text(encoding="utf-8"))
    if data.get("schema") != 1:
        raise ValueError("Manifesto inválido")
    seen = set()
    for item in data["tools"]:
        if (not TOKEN.fullmatch(item["id"]) or item["id"] in seen or item["group"] not in data["groups"]
                or item["mode"] not in ("package", "guide", "builtin") or not set(item["distros"]) <= SUPPORTED):
            raise ValueError("Entrada inválida")
        seen.add(item["id"])
        for key in ("arch", "termux", "aur", "requires"):
            if not isinstance(item[key], list) or any(not TOKEN.fullmatch(x) for x in item[key]):
                raise ValueError("Identificador inválido")
    return data


def filtered(group=None, search=""):
    q = search.casefold()
    return [x for x in catalog()["tools"] if (not group or x["group"] == group)
            and q in " ".join((x["id"], x["title"], x["description"], x["group"])).casefold()]


def installed(platform):
    if platform == "termux":
        result = query(["dpkg-query", "-W", "-f=${Package}\\t${Status}\\n"])
        return {x.split("\t", 1)[0] for x in result.stdout.splitlines() if x.endswith("\tinstall ok installed")} if result and not result.returncode else set()
    result = query(["pacman", "-Qq"]) if platform in SUPPORTED else None
    return set(result.stdout.splitlines()) if result and not result.returncode else set()


def available(manager, package):
    if not TOKEN.fullmatch(package):
        return False
    argv = ["apt-cache", "show", package] if manager == "pkg" else [manager, "-Si", package]
    result = query(argv, 20 if manager in ("paru", "yay") else 5)
    if not result or result.returncode:
        return False
    if manager == "pkg":
        return "Package: " + package in result.stdout.splitlines()
    return any(re.fullmatch(r"Name\s*:\s*" + re.escape(package) + r"\s*", x) for x in result.stdout.splitlines())


def plan(ids, platform=None, aur=False):
    platform = distro() if platform is None else platform
    items = {x["id"]: x for x in catalog()["tools"]}
    if not ids or any(x not in items for x in ids):
        raise ValueError("Selecione IDs existentes no catálogo")
    local = installed(platform)
    helper = next((x for x in ("paru", "yay") if shutil.which(x)), None) if aur and platform in ("arch", "cachyos") else None
    cache, rows = {}, []
    for ident in dict.fromkeys(ids):
        item = items[ident]
        row = {"id": ident, "title": item["title"], "status": "unavailable", "manager": None,
               "package": None, "note": item["note"], "upstream": item["upstream"]}
        if platform not in item["distros"]:
            row["status"] = "blocked"
        elif item["mode"] != "package":
            row["status"] = item["mode"]
        elif any(not shutil.which(x) for x in item["requires"]):
            row.update(status="blocked", reason="Pré-requisitos: " + ", ".join(item["requires"]))
        else:
            native = "pkg" if platform == "termux" else "pacman"
            candidates = [(native, x) for x in item["termux" if platform == "termux" else "arch"]]
            if helper:
                candidates += [(helper, x) for x in item["aur"]]
            found = next(((m,p) for m,p in candidates if p in local), None)
            if found:
                row.update(status="installed", manager=found[0], package=found[1])
            else:
                for manager, package in candidates:
                    key = (manager, package)
                    if key not in cache:
                        cache[key] = available(manager, package)
                    if cache[key]:
                        row.update(status="ready", manager=manager, package=package)
                        break
                if row["status"] == "unavailable":
                    row["reason"] = "Candidato não encontrado nas fontes consultadas."
        rows.append(row)
    return {"distribution": platform, "aur_opt_in": bool(helper), "items": rows,
            "note": "Plano local; não atualizar índices, instalar ou ativar serviços automaticamente."}


def commands(report):
    platform = report["distribution"]
    if platform not in SUPPORTED or any(x["status"] not in ("ready", "installed") for x in report["items"]):
        raise ValueError("Plano contém itens manuais, bloqueados ou indisponíveis.")
    groups = {}
    for x in report["items"]:
        if x["status"] != "ready":
            continue
        m,p = x["manager"],x["package"]
        if m not in ("pacman","pkg","yay","paru") or not TOKEN.fullmatch(p or "") or (platform == "termux") != (m == "pkg"):
            raise ValueError("Transação inválida")
        if m in ("yay","paru") and (platform not in ("arch","cachyos") or not report["aur_opt_in"]):
            raise ValueError("AUR não autorizado")
        groups.setdefault(m,[]).append(p)
    result = []
    for m in ("pacman","pkg","yay","paru"):
        if m not in groups:
            continue
        pkgs = list(dict.fromkeys(groups[m]))
        result.append((["sudo","pacman","-S","--needed"] if m == "pacman" else ["pkg","install"] if m == "pkg" else [m,"-S","--needed"]) + pkgs)
    return result


def confirm(word):
    if os.geteuid() == 0 or not sys.stdin.isatty() or not sys.stdout.isatty():
        raise ValueError("Execute como usuário normal em terminal interativo")
    return input("Digite " + word + " para confirmar: ").strip() == word


def install(ids, aur=False, apply=False):
    report = plan(ids, aur=aur)
    print(json.dumps(report,ensure_ascii=False,indent=2))
    cmds = commands(report)
    for cmd in cmds:
        print(shlex.join(cmd))
    if not cmds or not apply:
        return 0
    if not confirm("INSTALAR"):
        return 1
    checked = plan(ids, aur=aur)
    if checked["distribution"] != report["distribution"] or commands(checked) != cmds:
        raise ValueError("O plano mudou; revise novamente.")
    for cmd in cmds:
        result = subprocess.run(cmd, check=False)
        if result.returncode:
            return result.returncode
    return 0


def safe_dir(path):
    home = Path.home()
    current = home
    parts = path.relative_to(home).parts
    if not parts or ".." in parts:
        raise ValueError("Diretório inválido")
    for part in parts:
        current /= part
        if current.is_symlink() or (current.exists() and not current.is_dir()):
            raise ValueError("Diretório inseguro")
        current.mkdir(mode=0o700, exist_ok=True)
    if current.stat().st_uid != os.getuid():
        raise ValueError("Diretório externo")
    return current


def report(task):
    platform = distro()
    if platform not in SUPPORTED or task not in TASKS:
        raise ValueError("Ambiente ou tarefa não suportada")
    if task == "updates":
        result = query(["apt","list","--upgradable"] if platform == "termux" else ["pacman","-Qu"])
        return {"task":task,"distribution":platform,"local_index_only":True,
                "available":bool(result and not result.returncode),
                "updates":result.stdout.splitlines()[:200] if result and not result.returncode else []}
    if task in ("system-report","storage"):
        disk = shutil.disk_usage(Path.home())
        return {"task":task,"distribution":platform,"total_bytes":disk.total,"used_bytes":disk.used,"free_bytes":disk.free}
    if not confirm("BACKUP"):
        raise ValueError("Backup cancelado")
    root = safe_dir(Path.home()/".local/state/darfinos-indie/backups")
    root.chmod(0o700)
    files = [".config/darfinos/termux-starship.toml",".config/darfinos/termux-fastfetch.jsonc",
             ".config/fish/conf.d/darfinos.fish",".config/fish/conf.d/98-darfinos-mobile.fish",
             ".config/fish/themes/DarfinOS.theme",".termux/colors.properties"]
    fd,name = tempfile.mkstemp(prefix="darfinos-config-",suffix=".tar.gz",dir=root)
    count = 0
    try:
        with os.fdopen(fd,"wb") as file, tarfile.open(fileobj=file,mode="w:gz",dereference=False) as archive:
            for rel in files:
                path = Path.home()/rel
                chain = [Path.home().joinpath(*Path(rel).parts[:n]) for n in range(1,len(Path(rel).parts)+1)]
                if any(p.is_symlink() for p in chain) or not path.is_file() or path.stat().st_size > 1024*1024:
                    continue
                archive.add(path,arcname=rel,recursive=False)
                count += 1
    except BaseException:
        Path(name).unlink(missing_ok=True)
        raise
    return {"task":task,"distribution":platform,"archive":name,"files":count,"note":"Backup privado e limitado; não inclui toda a HOME nem restaura automaticamente."}


def run_task(task):
    data = report(task)
    data["time"] = datetime.datetime.now(datetime.timezone.utc).isoformat()
    root = safe_dir(Path.home()/".local/state/darfinos-indie")
    root.chmod(0o700)
    fd,name = tempfile.mkstemp(prefix=".report-",dir=root)
    tmp = Path(name)
    try:
        with os.fdopen(fd,"w",encoding="utf-8") as f:
            json.dump(data,f,ensure_ascii=False,indent=2)
        tmp.replace(root/(task+".json"))
    finally:
        tmp.unlink(missing_ok=True)
    return data


def unit_quote(value):
    if any(c in value for c in ("\n","\r","\0")):
        raise ValueError("Caminho inválido")
    return '"' + value.replace("\\","\\\\").replace('"','\\"').replace("%","%%").replace("$","$$") + '"'


def timer_plan(task, frequency=None):
    if task not in TASKS or task == "backup":
        raise ValueError("Timer disponível apenas para relatórios; backup requer confirmação interativa.")
    frequency = frequency or TASKS[task]
    if frequency not in ("daily","weekly"):
        raise ValueError("Frequência inválida")
    runner = unit_quote(str(ROOT/"darfinos_indie.py"))
    python = unit_quote(sys.executable)
    service = "[Unit]\nDescription=DarfinOS report " + task + "\n[Service]\nType=oneshot\nExecStart=" + python+" "+runner+" automata run "+task+"\nUMask=0077\nNoNewPrivileges=yes\n"
    timer = "[Unit]\nDescription=DarfinOS report timer\n[Timer]\nOnCalendar="+frequency+"\nPersistent=true\nRandomizedDelaySec=5m\n[Install]\nWantedBy=timers.target\n"
    return {"task":task,"frequency":frequency,"service":service,"timer":timer,
            "note":"Prévia apenas. Requer checkout persistente e systemd --user; não funciona no Termux."}


def task_list():
    return {"tasks":TASKS,"guides":GUIDES,"note":"Execução manual; nenhuma automação ativa por padrão."}


TOOLS = {
    "darfinos_list_modules": {},
    "darfinos_search_packages": {"query":{"type":"string"}},
    "darfinos_system_status": {},
    "darfinos_generate_plan": {"ids":{"type":"array","items":{"type":"string"},"minItems":1,"maxItems":12}},
    "darfinos_inspect_module": {"id":{"type":"string"}},
    "darfinos_preview_theme": {},
    "darfinos_install_module": {"id":{"type":"string"}},
    "darfinos_manage_automation": {},
    "darfinos_rollback": {},
}


def mcp_call(name,args):
    if name == "darfinos_list_modules":
        return [{"id":x["id"],"title":x["title"],"group":x["group"],"mode":x["mode"]} for x in catalog()["tools"]]
    if name == "darfinos_search_packages":
        return filtered(search=str(args.get("query","")))
    if name == "darfinos_system_status":
        disk = shutil.disk_usage(Path.home())
        return {"distribution":distro(),"total_bytes":disk.total,"free_bytes":disk.free}
    if name == "darfinos_generate_plan":
        ids = args.get("ids")
        if not isinstance(ids,list) or not 1 <= len(ids) <= 12 or any(not isinstance(x,str) for x in ids):
            raise ValueError("Selecione de 1 a 12 IDs")
        return plan(ids)
    if name in ("darfinos_inspect_module","darfinos_install_module"):
        item = next((x for x in catalog()["tools"] if x["id"] == args.get("id")),None)
        if item is None:
            raise ValueError("Módulo desconhecido")
        if name == "darfinos_inspect_module":
            return item
        return {"executed":False,"plan":plan([item["id"]]),"local_command":"python3 darfinos_indie.py install "+item["id"]+" --apply"}
    if name == "darfinos_preview_theme":
        return [x for x in filtered("Ricing") if x["mode"] == "guide"]
    if name == "darfinos_manage_automation":
        return task_list()
    if name == "darfinos_rollback":
        return {"executed":False,"note":"Revisar transação nativa e histórico da Oficina; nenhuma remoção automática."}
    raise ValueError("Ferramenta desconhecida")


def rpc(req):
    if not isinstance(req,dict) or req.get("jsonrpc") != "2.0":
        return {"jsonrpc":"2.0","id":None,"error":{"code":-32600,"message":"Invalid Request"}}
    if "id" not in req:
        return None
    method = req.get("method")
    response = {"jsonrpc":"2.0","id":req["id"]}
    params = req.get("params") or {}
    try:
        if not isinstance(params,dict):
            raise ValueError("Invalid params")
        if method == "initialize":
            requested = params.get("protocolVersion")
            version = requested if requested in ("2024-11-05","2025-03-26","2025-06-18","2025-11-25") else "2025-03-26"
            response["result"] = {"protocolVersion":version,"capabilities":{"tools":{}},"serverInfo":{"name":"DarfinOS Indie","version":"0.1.0"}}
        elif method == "ping":
            response["result"] = {}
        elif method == "tools/list":
            response["result"] = {"tools":[{"name":n,"description":("Somente leitura/plano local: "+n),
                "inputSchema":{"type":"object","properties":p,"required":list(p),"additionalProperties":False},
                "annotations":{"readOnlyHint":True,"destructiveHint":False,"openWorldHint":False}} for n,p in TOOLS.items()]}
        elif method == "tools/call":
            name,args = params.get("name"),params.get("arguments",{})
            if not isinstance(args,dict) or name not in TOOLS or set(args) != set(TOOLS[name]):
                raise ValueError("Invalid tool arguments")
            value = mcp_call(name,args)
            response["result"] = {"content":[{"type":"text","text":json.dumps(value,ensure_ascii=False)}],"isError":False}
        else:
            response["error"] = {"code":-32601,"message":"Method not found"}
    except (ValueError,KeyError,TypeError,OSError) as exc:
        if method == "tools/call":
            response["result"] = {"content":[{"type":"text","text":str(exc)}],"isError":True}
        else:
            response["error"] = {"code":-32602,"message":"Invalid params"}
    return response


def mcp():
    for line in sys.stdin:
        try:
            if len(line)>65536:
                raise ValueError("Request too large")
            response = rpc(json.loads(line))
        except (ValueError,RecursionError):
            response = {"jsonrpc":"2.0","id":None,"error":{"code":-32700,"message":"Parse error"}}
        if response is not None:
            print(json.dumps(response,ensure_ascii=False),flush=True)
    return 0


def main(argv=None):
    parser = argparse.ArgumentParser(description="DarfinOS V6 · Indie Workstation")
    sub = parser.add_subparsers(dest="cmd",required=True)
    p = sub.add_parser("list")
    p.add_argument("--group",choices=catalog()["groups"])
    p.add_argument("--search",default="")
    for name in ("plan","install"):
        p = sub.add_parser(name)
        p.add_argument("ids",nargs="+")
        p.add_argument("--aur",action="store_true")
        if name == "install":
            p.add_argument("--apply",action="store_true")
    sub.add_parser("mcp")
    au = sub.add_parser("automata").add_subparsers(dest="action",required=True)
    au.add_parser("list")
    p = au.add_parser("run")
    p.add_argument("task",choices=TASKS)
    p = au.add_parser("timer-plan")
    p.add_argument("task",choices=TASKS)
    p.add_argument("--frequency",choices=("daily","weekly"))
    args = parser.parse_args(argv)
    try:
        if args.cmd == "list":
            value = filtered(args.group,args.search)
        elif args.cmd == "plan":
            value = plan(args.ids,aur=args.aur)
        elif args.cmd == "install":
            return install(args.ids,args.aur,args.apply)
        elif args.cmd == "mcp":
            return mcp()
        elif args.action == "list":
            value = task_list()
        elif args.action == "run":
            value = run_task(args.task)
        else:
            value = timer_plan(args.task,args.frequency)
        print(json.dumps(value,ensure_ascii=False,indent=2))
        return 0
    except (ValueError,OSError,KeyError,TypeError) as exc:
        print("DarfinOS Indie: "+str(exc),file=sys.stderr)
        return 2


if __name__ == "__main__":
    raise SystemExit(main())
