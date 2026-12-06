"""Read-only versioned template adapter. No installer UI, commands or writes to HOME."""
import argparse
import base64
import json
from pathlib import Path
import tempfile
import sys
import darfinos_control as control

def response(version, action):
    if version != 1:
        raise ValueError("unsupported protocol")
    if action == "capabilities":
        return {"schema": 1, "operations": ["template.i3-compacto", "template.i3-notebook"]}
    if action == "template.i3-notebook":
        # Never take over global Kvantum or standalone Fastfetch configuration.
        excluded = (control.NOTEBOOK_KVANTUM_SELECTOR, *control.NOTEBOOK_FASTFETCH_DEFAULTS)
        with tempfile.TemporaryDirectory() as temp:
            plan = control._style_plan("i3-notebook", Path(temp), control.DEFAULT_ACCENT)
        return {"schema": 1, "action": action, "files": {
            path: base64.b64encode(new).decode("ascii")
            for path, (_, new) in plan.items() if path not in excluded
        }}
    if action != "template.i3-compacto":
        raise ValueError("unsupported operation")
    # Render the existing preset against an empty disposable directory.
    with tempfile.TemporaryDirectory() as temp:
        plan = control._style_plan("i3-compacto", Path(temp), control.DEFAULT_ACCENT)
        _, data = plan[".config/i3/config"]
    return {"schema": 1, "action": action, "content": base64.b64encode(data).decode("ascii")}

def main():
    p = argparse.ArgumentParser()
    p.add_argument("--protocol", required=True, type=int)
    p.add_argument("operation")
    args = p.parse_args()
    try:
        print(json.dumps(response(args.protocol, args.operation)))
        return 0
    except (ValueError, OSError, KeyError, RuntimeError):
        print(json.dumps({"schema": 1, "error": "operation unavailable"}))
        return 2

if __name__ == "__main__":
    sys.exit(main())
