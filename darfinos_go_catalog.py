"""Local catalog adapter. No index refresh or privileged query."""
import hashlib
import json
import shlex
import shutil
import subprocess
import sys

import darfinos_indie as indie
import darfinos_suite as suite

KINDS = ("indie", "desktop", "setup", "mobile", "recommended", "performance", "styles", "repository", "workspace", "services", "style-undo", "style-file-undo")


def attach(sub):
    for action in ("store-catalog", "store-plan", "store-apply", "store-user-apply"):
        p = sub.add_parser(action)
        p.add_argument("kind", choices=KINDS)
        if action == "store-catalog":
            p.add_argument("--query", default="")
        if action != "store-catalog":
            p.add_argument("ids", nargs="+")
        if action in ("store-apply", "store-user-apply"):
            p.add_argument("--token", required=True)


def local_packages(dist):
    if dist == "termux":
        result = indie.query(["dpkg-query", "-W", "-f=${Package}\\t${Status}\\n"])
        if result is not None and result.returncode == 0:
            return {x.split("\t", 1)[0] for x in result.stdout.splitlines()
                    if x.endswith("\tinstall ok installed")}
    elif dist in ("arch", "cachyos", "omarchy", "artix"):
        result = indie.query(["pacman", "-Qq"])
        if result is not None and result.returncode == 0:
            return set(result.stdout.splitlines())
    return None


def profile_block(kind, entry, env):
    dist = env["distribution"]
    if env["guest"] or dist == "unsupported" or (kind == "mobile") != (dist == "termux"):
        return "Perfil incompatível com o ambiente."
    if kind == "desktop" and dist == "omarchy":
        return "Omarchy: preserve Hyprland."
    ident = entry["id"]
    if kind == "setup" and ident.startswith("kernel-") and (dist != "arch" or env["init"] != "systemd"):
        return "Kernel: apenas Arch com systemd."
    if kind == "setup" and dist == "artix" and ident == "greeter-gdm":
        return "Perfil não homologado para Artix."
    return ""


def catalog(kind, search=""):
    if kind == "style-file-undo":
        env = suite.environment()
        rows = []
        if not env["guest"] and env["distribution"] in ("arch", "cachyos", "omarchy", "artix"):
            import darfinos_control as control
            for run in control.style_history()[:20]:
                try:
                    for index, path in enumerate(undo_files(run)):
                        rows.append({"id": f"{run}:{index}", "title": path, "group": "Restauração seletiva",
                                     "description": run + " · revisa diff local antes de restaurar", "status": "unknown"})
                except (OSError, ValueError, KeyError, TypeError):
                    continue
        return {"schema": 1, "distribution": env["distribution"], "steps": rows, "note": "Somente arquivos independentes gerenciados pela Suite."}
    if kind == "style-undo":
        import darfinos_control as control
        env = suite.environment()
        blocked = "Ambiente não suportado." if env["guest"] or env["distribution"] not in ("arch", "cachyos", "omarchy", "artix") else ""
        return {"schema": 1, "distribution": env["distribution"], "steps": [{"id": x, "title": x, "description": "Revise a restauração antes de confirmar.", "group": "Recuperação", "blocked": blocked, "status": "blocked" if blocked else "unknown"} for x in control.style_history()[:100]], "note": "Histórico de personalização; não sobrescreve edições posteriores."}
    if kind == "services":
        env = suite.environment()
        blocked = "Serviços de host indisponíveis." if env["guest"] or env["distribution"] not in ("arch", "cachyos", "omarchy", "artix") else ""
        return {"schema": 1, "distribution": env["distribution"], "steps": [{"id": k, "title": k, "group": env["init"], "description": "Inspeciona o serviço e planos temporários de início/parada.", "packages": [p], "blocked": blocked, "status": "blocked" if blocked else "unknown"} for k,p in sorted(suite.SERVICE_PACKAGES.items())]}
    if kind in ("repository", "workspace"):
        import darfinos_workspace as workspace
        return workspace.catalog(kind, search)
    if kind in ("performance", "styles"):
        import darfinos_profiles as profiles
        return profiles.catalog(kind)
    if kind == "recommended":
        import darfinos_recommended as rec
        return rec.catalog()
    rows = []
    env = suite.environment()
    dist = indie.distro() if kind == "indie" else env["distribution"]
    local = local_packages(dist)
    if kind == "indie":
        for x in indie.catalog()["tools"]:
            candidates = x["termux"] if dist == "termux" else x["arch"]
            all_candidates = candidates + (x["aur"] if dist != "termux" else [])
            blocked = ""
            if dist not in x["distros"]:
                blocked = "Distribuição não suportada por este item."
            elif x["mode"] != "package":
                blocked = "Guia ou recurso interno; use a interface clássica."
            elif any(not shutil.which(r) for r in x["requires"]):
                blocked = "Pré-requisitos: " + ", ".join(x["requires"])
            elif not candidates and not (local is not None and any(p in local for p in all_candidates)):
                blocked = "Sem candidato nativo; AUR não habilitado nesta interface."
            present = local is not None and any(p in local for p in all_candidates)
            complete = present and (dist == "termux" or all(p in local for p in x.get("extra_arch", [])))
            status = "blocked" if blocked else "installed" if complete else "partial" if present else "unknown" if local is None else "not_detected"
            rows.append({"id": x["id"], "title": x.get("display_title", x["title"]),
                         "description": x["description"] + "\n" + x.get("example", "") + "\n" + x["upstream"],
                         "group": x["group"], "packages": candidates + ([] if dist == "termux" else x.get("extra_arch", [])),
                         "blocked": blocked, "warning": x["note"], "status": status})
    else:
        for x in suite.profiles(kind):
            blocked = profile_block(kind, x, env)
            # Groups may expand into many packages; don't claim full installation from a group name.
            present = [] if local is None else [p for p in x["packages"] if p in local]
            status = "blocked" if blocked else "installed" if len(present) == len(x["packages"]) else "partial" if present else "unknown" if local is None else "not_detected"
            rows.append({"id": x["id"], "title": x["title"], "description": x["detail"],
                         "group": {"desktop": "Desktop / WM", "setup": "Sistema", "mobile": "Termux"}[kind],
                         "packages": x["packages"], "blocked": blocked, "status": status})
    return {"schema": 1, "distribution": dist, "steps": rows}


def plan(kind, ids):
    if kind == "style-file-undo":
        return undo_file_plan(ids)[0], []
    if kind == "style-undo":
        return undo_plan(ids)
    if kind == "services":
        import io
        from contextlib import redirect_stdout
        env = suite.environment()
        rows = {x["id"]: x for x in catalog(kind)["steps"]}
        if len(ids) != 1 or ids[0] not in rows or rows[ids[0]]["blocked"]:
            raise ValueError("Selecione um serviço disponível.")
        ident = ids[0]
        out = io.StringIO()
        with redirect_stdout(out):
            suite.service_report(ident, False)
        report = out.getvalue()
        commands = []
        for action in ("start", "stop"):
            try:
                commands.append(shlex.join(suite.service_action_plan(ident, action, env)["command"]))
            except ValueError as exc:
                report += "\n" + action + ": " + str(exc)
        payload = {"schema": 1, "distribution": env["distribution"], "requested": ids, "steps": ids,
                   "added": [], "warnings": {ident: report}, "packages": {}, "commands": commands,
                   "denied": "Execução de serviços ainda não migrada.", "note": "Consulta e planos de serviço, sem executar."}
        payload["token"] = hashlib.sha256(json.dumps([kind, env, payload], sort_keys=True).encode()).hexdigest()
        return payload, []
    if kind in ("repository", "workspace"):
        import darfinos_workspace as workspace
        return workspace.plan(kind, ids)
    if not ids or len(ids) != len(set(ids)):
        raise ValueError("Seleção vazia ou duplicada.")
    if kind in ("performance", "styles"):
        import darfinos_profiles as profiles
        return profiles.plan(kind, ids)
    if kind == "recommended":
        import darfinos_recommended as rec
        return rec.plan(ids)
    denied = ""
    if kind == "indie":
        report = indie.plan(ids, aur=False)
        steps = [x["id"] for x in report["items"]]
        packages = {x["id"]: [x["package"]] if x.get("package") else [] for x in report["items"]}
        for x in report["items"]:
            packages[x["id"]].extend(x.get("dependencies", []))
        warnings = {x["id"]: x["status"] + " · " + x.get("reason", x["note"]) for x in report["items"]}
        try:
            cmds = indie.commands(report)
        except ValueError as exc:
            cmds, denied = [], str(exc)
        dist = report["distribution"]
    else:
        report = suite.package_plan(kind, ids)
        dist = report["environment"]["distribution"]
        steps = report["profiles"]
        packages = {"Pacotes a instalar": report["targets"], "Já instalados": report["installed"],
                    "Indisponíveis": report["missing"]}
        warnings = {}
        if report["missing"] and kind != "mobile":
            denied = "Perfil incompleto; revise os pacotes indisponíveis."
        elif report["missing"]:
            # No implicit partial installations; the classic CLI retains that option.
            denied = "Perfil mobile parcial; ajuste a seleção ou use a CLI clássica."
        cmds = [] if denied or not report["targets"] else [
            (["pkg", "install"] if kind == "mobile" else ["sudo", "pacman", "-S", "--needed"]) + report["targets"]]
    # Include the exact backend report and argv in the review digest.
    payload = {"schema": 1, "distribution": dist, "requested": ids,
               "steps": steps if kind == "indie" else steps + list(packages),
               "added": [], "warnings": warnings, "packages": packages,
               "note": report["note"], "commands": [shlex.join(c) for c in cmds],
               "denied": denied}
    payload["token"] = hashlib.sha256(json.dumps([kind, report, payload], sort_keys=True, ensure_ascii=False).encode()).hexdigest()
    return payload, cmds


def undo_files(run):
    import re
    import darfinos_control as control
    if not re.fullmatch(r"[a-z0-9-]+-[A-Za-z0-9_]{8}", run):
        raise ValueError("Registro inválido.")
    raw = control._style_read(control._style_path(control.home_dir(), control.STYLE_ROOT + "/" + run + "/manifest.json"))
    payload = json.loads(raw or b"{}")
    profile, files = payload.get("profile"), payload.get("files")
    if not isinstance(files, dict):
        raise ValueError("Registro inválido.")
    if profile in ("i3-compacto", "workstation-1995"):
        allowed = set(control._style_paths(profile))
    elif profile == "terminal":
        allowed = {".config/starship.toml", ".config/fish/conf.d/90-darfinos.fish"}
    else:
        return []
    return sorted(allowed & files.keys())


def undo_file_plan(ids):
    import re
    import darfinos_control as control
    env = suite.environment()
    if len(ids) != 1 or env["guest"] or env["distribution"] not in ("arch", "cachyos", "omarchy", "artix"):
        raise ValueError("Selecione um arquivo da Suite neste host.")
    match = re.fullmatch(r"([a-z0-9-]+-[A-Za-z0-9_]{8}):([0-9])", ids[0])
    if not match:
        raise ValueError("Registro de arquivo inválido.")
    run, index = match[1], int(match[2])
    files = undo_files(run)
    if index >= len(files):
        raise ValueError("Arquivo não pertence ao registro.")
    path = files[index]
    report = control.style_undo(run, only=path)
    manifest = control._style_read(control._style_path(control.home_dir(), control.STYLE_ROOT + "/" + run + "/manifest.json"))
    if not manifest:
        raise ValueError("Registro ausente.")
    payload = {"schema": 1, "distribution": env["distribution"], "requested": ids, "steps": [path],
               "added": [], "warnings": {path: report}, "packages": {},
               "commands": [], "denied": "" if ": pronto para desfazer" in report.splitlines()[0] else "Arquivo editado ou já restaurado.",
               "note": "Restaura somente o arquivo selecionado do registro local; não restaura um snapshot do sistema."}
    payload["token"] = hashlib.sha256(json.dumps([payload, hashlib.sha256(manifest).hexdigest()], sort_keys=True).encode()).hexdigest()
    return payload, run, path


def undo_plan(ids):
    import re
    import darfinos_control as control
    if len(ids) != 1 or not re.fullmatch(r"[a-z0-9-]+-[A-Za-z0-9_]{8}", ids[0]):
        raise ValueError("Selecione uma aplicação válida.")
    env = suite.environment()
    if env["guest"] or env["distribution"] not in ("arch", "cachyos", "omarchy", "artix"):
        raise ValueError("Ambiente incompatível.")
    ident = ids[0]
    report = control.style_undo(ident, False)
    root = control.home_dir()
    manifest = control._style_read(control._style_path(root, control.STYLE_ROOT + "/" + ident + "/manifest.json"))
    if not manifest:
        raise ValueError("Registro ausente.")
    payload = {"schema": 1, "distribution": env["distribution"], "requested": ids,
               "steps": ids, "added": [], "warnings": {ident: report}, "packages": {},
               "commands": ["Restaurar apenas arquivos revisados e inalterados"], "denied": "",
               "note": "Arquivos modificados após a aplicação serão preservados."}
    payload["token"] = hashlib.sha256(json.dumps([env, payload, hashlib.sha256(manifest).hexdigest()], sort_keys=True).encode()).hexdigest()
    return payload, []


def apply_user_plan(kind, ids, token):
    # Fixed, nonprivileged file operations only. No arbitrary commands or sudo.
    import os
    import darfinos_control as control
    import darfinos_profiles as profiles
    if os.geteuid() == 0 or kind not in ("styles", "style-undo", "style-file-undo") or len(ids) != 1:
        raise ValueError("Operação não autorizada neste executor.")
    if kind == "styles":
        prepared = profiles.style_report(ids[0])
        report, _ = profiles.plan(kind, ids, prepared_style=prepared)
        if report["denied"] or report["token"] != token:
            raise ValueError("Plano mudou. Revise novamente.")
        changes = prepared[0]
        return control.style_apply(ids[0], changes, list(changes))
    if kind == "style-file-undo":
        report, run, path = undo_file_plan(ids)
        if report["denied"] or report["token"] != token:
            raise ValueError("Arquivo ou histórico mudou. Revise novamente.")
        return control.style_undo(run, True, only=path)
    report, _ = undo_plan(ids)
    if report["token"] != token:
        raise ValueError("Histórico mudou. Revise novamente.")
    return control.style_undo(ids[0], True)


def dispatch(args):
    if args.action == "store-catalog":
        print(json.dumps(catalog(args.kind, args.query), ensure_ascii=False))
        return 0
    if args.action == "store-user-apply":
        print(apply_user_plan(args.kind, args.ids, args.token))
        return 0
    payload, cmds = plan(args.kind, args.ids)
    if args.action == "store-plan":
        print(json.dumps(payload, ensure_ascii=False))
        return 0
    if payload["denied"] or payload["token"] != args.token:
        raise ValueError("Plano bloqueado ou alterado. Revise novamente.")
    if not sys.stdin.isatty() or not sys.stdout.isatty():
        raise ValueError("Instalação exige terminal interativo.")
    if not cmds:
        print("Nenhum pacote a instalar.")
        return 0
    for cmd in cmds:
        print(shlex.join(cmd))
    if not suite.confirm("INSTALAR"):
        return 1
    checked, checked_cmds = plan(args.kind, args.ids)
    if checked["token"] != args.token or checked_cmds != cmds:
        raise ValueError("Plano mudou após confirmação.")
    for cmd in cmds:
        result = subprocess.run(cmd, check=False)
        if result.returncode:
            return result.returncode
    return 0
