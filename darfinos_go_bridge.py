#!/usr/bin/env python3
"""Versioned, local-only adapter for the Go frontend. Keep policy in legacy backend."""
import argparse
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
from datetime import datetime

ROOT = Path(__file__).resolve().parent
SCRIPT = ROOT / "DarfinOSInstallScript.sh"
spec = importlib.util.spec_from_file_location("darfinos_legacy", ROOT / "DarfinOSInstallScript-TUI.py")
legacy = importlib.util.module_from_spec(spec)
sys.modules[spec.name] = legacy
spec.loader.exec_module(legacy)


def state(ids=()):
    steps = legacy.parse_script(SCRIPT)
    distro, blocked, warnings = legacy.distribution_compatibility(SCRIPT)
    st = legacy.State(steps, "Go bridge", selected=set(ids), distribution=distro,
                      blocked=blocked, warnings=warnings)
    return st


def catalog():
    st = state()
    legacy.load_package_preview(st, SCRIPT)
    from dataclasses import replace
    presets = {"manual": []}
    preset_info = {"manual": {"description": "Seleção manual", "blocked": "", "declared": []}}
    for name in legacy.PRESETS:
        candidate = replace(st, selected=set())
        info = {"description": legacy.PRESETS[name][0], "blocked": "", "declared": sorted(legacy.preset_selection(name, st.steps))}
        try:
            legacy.apply_preset(candidate, name)
        except ValueError as exc:
            info["blocked"] = str(exc)
            preset_info[name] = info
            continue
        presets[name] = sorted(candidate.selected)
        preset_info[name] = info
    try:
        checks = legacy.module_checks(SCRIPT)
    except ValueError:
        checks = {}
    initial = st.distribution if st.distribution in ("termux", "cachyos", "omarchy") else "manual"
    return {"schema": 1, "distribution": st.distribution, "presets": presets, "presetInfo": preset_info, "defaultPreset": initial,
            "steps": [{"id": s.name, "title": legacy.display_title(st, s),
                       "description": " · ".join(x for x in legacy.display_explanation(st,s) if x), "group": s.group,
                       "dependencies": st.required_deps(s),
                       "packages": ["%s (%s)" % (name, manager)
                                    for manager, name in st.packages.get(s.name, [])],
                       "blocked": st.blocked.get(s.name, ""),
                       "status": "blocked" if s.name in st.blocked else checks.get(s.name, {}).get("status", "unknown").replace("missing", "not_detected"),
                       "warning": " · ".join(x for x in (st.warnings.get(s.name, ""), checks.get(s.name, {}).get("reason", "")) if x)} for s in st.steps]}


def plan(ids):
    st = state(ids)
    if not ids or not st.selected <= st.lookup.keys():
        raise ValueError("Seleção vazia ou inválida.")
    if st.distribution == "unsupported" or st.selected & st.blocked.keys():
        raise ValueError("Seleção incompatível com a distribuição.")
    requested = set(st.selected)
    st.add_deps()
    cmd = legacy.command(SCRIPT, st)
    names = [s.name for s in st.steps if s.name in st.selected]
    legacy.load_package_preview(st, SCRIPT)
    payload = {"schema": 1, "distribution": st.distribution,
               "script_sha256": legacy.sha(SCRIPT),
               "requested": sorted(requested), "steps": names,
               "added": sorted(st.selected - requested),
               "warnings": {s: st.warnings[s] for s in names if s in st.warnings},
               "packages": {s: ["%s (%s)" % (name, manager)
                                 for manager, name in st.packages.get(s, [])] for s in names},
               "note": "Prévia estática parcial. O Bash confirma e verifica condições reais.",
               "commands": [__import__("shlex").join(cmd)]}
    payload["token"] = hashlib.sha256(json.dumps(payload, sort_keys=True, ensure_ascii=False).encode()).hexdigest()
    return payload, cmd


def portable_preview(name):
    st = state()
    if st.distribution not in ("arch", "cachyos", "omarchy", "artix", "termux"):
        raise ValueError("Ambiente não homologado.")
    if name not in legacy.PRESETS:
        raise ValueError("Preset desconhecido.")
    if st.distribution == "termux" and name not in ("termux", "safe"):
        raise ValueError("Use o preset auxiliar Termux ou safe.")
    declared = legacy.preset_selection(name, st.steps)
    legacy.apply_preset(st, name)
    if not st.selected:
        raise ValueError("Nenhuma ação compatível na máquina de destino.")
    local, _ = plan(st.selected)
    return {"schema": 1, "distribution": st.distribution, "profile": name,
            "steps": local["steps"], "omitted": sorted(declared - st.selected),
            "added": local["added"], "warnings": local["warnings"],
            "packages": local["packages"],
            "note": "Prévia somente leitura. Pacotes são estimativas do catálogo local. Nenhuma autorização foi produzida."}


def labs_view():
    st = state()
    rows = []
    for item in legacy.labs_catalog(SCRIPT):
        step = item.get("step", "")
        if not step or step not in st.lookup:
            blocked = "Guia de referência; não possui instalador."
        else:
            blocked = st.blocked.get(step, "")
        rows.append({"id": item["id"], "step": step, "title": item["id"],
                     "description": item["description"] + "\n" + item["url"],
                     "group": item["mode"], "warning": item["risk"], "blocked": blocked,
                     "status": "blocked" if blocked else "unknown"})
    return {"schema": 1, "distribution": st.distribution, "steps": rows,
            "note": "Labs: consulte risco e upstream. Planos são somente leitura."}


def recovery_view(name):
    import re
    if not re.fullmatch(r"run-[0-9TZ]+\.json", name):
        raise ValueError("Registro inválido.")
    path = legacy.RUN_DIR / name
    if path.is_symlink() or not path.is_file() or path.stat().st_size > 4*1024*1024:
        raise ValueError("Registro inválido.")
    record = json.loads(path.read_text(encoding="utf-8"))
    if record.get("schema") != 1:
        raise ValueError("Registro incompatível.")
    retry, warning = legacy.recovery_selection(state(), SCRIPT, record)
    return {"schema": 1, "selected": sorted(retry), "warning": warning,
            "note": "Prévia de recuperação. Não executa novamente etapas nem altera o sistema."}


def main(argv=None):
    p = argparse.ArgumentParser()
    sub = p.add_subparsers(dest="action", required=True)
    sub.add_parser("catalog")
    portable = sub.add_parser("portable-preview")
    portable.add_argument("name")
    from darfinos_go_catalog import attach
    attach(sub)
    sub.add_parser("labs-catalog")
    audit = sub.add_parser("audit-selection")
    audit.add_argument("ids", nargs="+")
    recovery = sub.add_parser("recovery-plan")
    recovery.add_argument("name")
    lab = sub.add_parser("labs-plan")
    lab.add_argument("ids", nargs="+")
    for action in ("plan", "apply"):
        sp = sub.add_parser(action)
        sp.add_argument("ids", nargs="+")
        if action == "apply":
            sp.add_argument("--token", required=True)
    args = p.parse_args(argv)
    try:
        if args.action.startswith("store-"):
            from darfinos_go_catalog import dispatch
            return dispatch(args)
        if args.action == "audit-selection":
            st = state(args.ids)
            if not st.selected or not st.selected <= st.lookup.keys():
                raise ValueError("Seleção inválida.")
            value = legacy.audit_selected(st, SCRIPT)
        elif args.action == "recovery-plan":
            value = recovery_view(args.name)
        elif args.action == "labs-catalog":
            value = labs_view()
        elif args.action == "labs-plan":
            rows = {x["id"]: x for x in labs_view()["steps"]}
            if not args.ids or any(i not in rows or rows[i]["blocked"] for i in args.ids):
                raise ValueError("Lab indisponível; consulte os detalhes.")
            value, _ = plan([rows[i]["step"] for i in args.ids])
        elif args.action == "portable-preview":
            value = portable_preview(args.name)
        elif args.action == "catalog":
            value = catalog()
        else:
            value, cmd = plan(args.ids)
            if args.action == "apply":
                if value["token"] != args.token:
                    raise ValueError("Plano mudou. Revise a seleção novamente.")
                if not sys.stdin.isatty() or not sys.stdout.isatty():
                    raise ValueError("Instalação exige terminal interativo.")
                print("Etapas:", ", ".join(value["steps"]))
                if input("Executar este plano (pode pedir sudo)? [s/N]: ").strip().lower() not in ("s", "sim"):
                    return 1
                checked, checked_cmd = plan(args.ids)
                if checked["token"] != args.token or checked_cmd != cmd:
                    raise ValueError("Plano mudou após confirmação.")
                log = legacy.LOG_DIR / ("install-go-" + datetime.now().strftime("%Y%m%d-%H%M%S-%f") + ".log")
                journal, data = legacy.prepare_run(SCRIPT, value["steps"], log)
                return legacy.stream_install_v4(cmd, value["steps"], log, journal, data)
        print(json.dumps(value, ensure_ascii=False))
        return 0
    except (OSError, ValueError, EOFError) as exc:
        print("DarfinOS:", exc, file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
