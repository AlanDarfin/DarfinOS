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
    for name in legacy.PRESETS:
        candidate = replace(st, selected=set())
        try:
            legacy.apply_preset(candidate, name)
        except ValueError:
            continue
        presets[name] = sorted(candidate.selected)
    initial = st.distribution if st.distribution in ("termux", "cachyos", "omarchy") else "manual"
    return {"schema": 1, "distribution": st.distribution, "presets": presets, "defaultPreset": initial,
            "steps": [{"id": s.name, "title": legacy.display_title(st, s),
                       "description": " · ".join(x for x in legacy.display_explanation(st,s) if x), "group": s.group,
                       "dependencies": st.required_deps(s),
                       "packages": ["%s (%s)" % (name, manager)
                                    for manager, name in st.packages.get(s.name, [])],
                       "blocked": st.blocked.get(s.name, ""),
                       "warning": st.warnings.get(s.name, "")} for s in st.steps]}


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


def main(argv=None):
    p = argparse.ArgumentParser()
    sub = p.add_subparsers(dest="action", required=True)
    sub.add_parser("catalog")
    from darfinos_go_catalog import attach
    attach(sub)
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
        if args.action == "catalog":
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
