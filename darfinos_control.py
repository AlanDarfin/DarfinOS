#!/usr/bin/env python3
"""DarfinOS Control Center: diagnósticos e backups locais, sem sudo ou instalação.

Não executa alterações de pacotes. Recuperação só modifica arquivos de configuração
da lista permitida mediante --apply; operações que sobrescrevem requerem --overwrite.
"""
from __future__ import annotations

import argparse
import difflib
import hashlib
import json
import os
import platform
import re
import shlex
import shutil
import subprocess
import sys
import tempfile
import xml.etree.ElementTree as ET
import zipfile
from datetime import datetime, timezone
from pathlib import Path, PurePosixPath

PROFILE_PATTERN = re.compile(r"[A-Za-z0-9_-]{1,40}\Z")
MAX_FILE = 2 * 1024 * 1024
MAX_ARCHIVE = 20 * 1024 * 1024
MAX_ENTRIES = 80
SCHEMA = 1
CONFIG_FILES = (
    ".config/darfinos-tui/profile.json",
    ".config/fish/config.fish",
    ".config/starship.toml",
    ".config/fastfetch/config.jsonc",
)


def now() -> str:
    return datetime.now(timezone.utc).isoformat()


def home_dir(home: Path | None = None) -> Path:
    return (home or Path.home()).expanduser().resolve()


def valid_name(value: str) -> str:
    if not PROFILE_PATTERN.fullmatch(value):
        raise ValueError("Nome inválido: use 1-40 letras ASCII, números, - ou _.")
    return value


def profile_path(name: str, home: Path | None = None) -> Path:
    root = home_dir(home)
    parent = root
    for segment in (".config", "darfinos-tui", "profiles"):
        parent = parent / segment
        if parent.is_symlink():
            raise ValueError("Diretório de perfis contém link simbólico")
    return parent / (valid_name(name) + ".json")


def load_profile(name: str, home: Path | None = None) -> dict:
    file = profile_path(name, home)
    if file.is_symlink():
        raise ValueError("Perfil não pode ser um link simbólico")
    payload = json.loads(file.read_text(encoding="utf-8"))
    if not isinstance(payload, dict) or not isinstance(payload.get("selected"), list):
        raise ValueError("Perfil inválido: falta selected")
    selected = payload["selected"]
    if (len(selected) > 80 or
            any(not isinstance(item, str) or not re.fullmatch(r"[A-Za-z0-9_-]{1,50}", item)
                for item in selected)):
        raise ValueError("Perfil inválido: etapas malformadas")
    return {"version": 1, "selected": sorted(set(selected)), "yes": False}


def save_private_json(path: Path, data: dict, overwrite: bool = False) -> None:
    if path.is_symlink() or (path.exists() and not overwrite):
        raise FileExistsError(f"Destino já existe ou é um link simbólico: {path}")
    path.parent.mkdir(parents=True, exist_ok=True)
    fd, temp = tempfile.mkstemp(dir=path.parent, prefix=".darfinos-")
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as stream:
            os.fchmod(stream.fileno(), 0o600)
            json.dump(data, stream, indent=2, ensure_ascii=False)
            stream.write("\n")
        if overwrite:
            os.replace(temp, path)
        else:
            # Link atômico no mesmo filesystem: nunca sobrescreve destino criado
            # entre a verificação inicial e a gravação.
            os.link(temp, path)
    finally:
        Path(temp).unlink(missing_ok=True)


def export_profile(name: str, destination: Path, home: Path | None = None) -> None:
    data = load_profile(name, home)
    save_private_json(destination.expanduser(), data)


def import_profile(source: Path, name: str, home: Path | None = None,
                   replace: bool = False) -> None:
    if source.is_symlink() or source.stat().st_size > MAX_FILE:
        raise ValueError("Arquivo de perfil inseguro ou muito grande")
    payload = json.loads(source.read_text(encoding="utf-8"))
    if not isinstance(payload, dict) or not isinstance(payload.get("selected"), list):
        raise ValueError("Perfil sem lista selected")
    selected = payload["selected"]
    if (len(selected) > 80 or
            any(not isinstance(x, str) or not re.fullmatch(r"[A-Za-z0-9_-]{1,50}", x)
                for x in selected)):
        raise ValueError("Etapas inválidas no perfil")
    # Nunca importa --yes automaticamente de arquivos externos.
    save_private_json(profile_path(name, home),
                      {"version": 1, "selected": sorted(set(selected)), "yes": False},
                      overwrite=replace)


def diff_profiles(left: str, right: str, home: Path | None = None) -> dict:
    a = set(load_profile(left, home)["selected"])
    b = set(load_profile(right, home)["selected"])
    return {"base": left, "target": right, "add": sorted(b-a), "remove": sorted(a-b),
            "unchanged": len(a & b)}


def _read_only(argv: list[str]) -> dict:
    if not shutil.which(argv[0]):
        return {"available": False}
    try:
        process = subprocess.run(argv, capture_output=True, text=True, timeout=7,
                                 check=False)
        return {"available": True, "code": process.returncode,
                "lines": len(process.stdout.splitlines()),
                "output": process.stdout[:8192].strip()}
    except (OSError, subprocess.TimeoutExpired) as exc:
        return {"available": True, "error": type(exc).__name__}


def system_status(home: Path | None = None) -> dict:
    root = home_dir(home)
    history = root / ".local/state/darfinos-tui/runs"
    latest = None
    if history.is_dir():
        files = sorted(history.glob("run-*.json"), reverse=True)
        for path in files:
            try:
                if path.stat().st_size > MAX_FILE:
                    continue
                data = json.loads(path.read_text(encoding="utf-8"))
            except (OSError, ValueError, TypeError):
                continue
            if isinstance(data, dict):
                latest = {"state": data.get("state"), "started_at": data.get("started_at")}
                break
    from darfinos_suite import environment, query
    env = environment()
    mobile = env["distribution"] == "termux"
    if mobile:
        result = query(["dpkg-query", "-W", "-f=${Package}\\t${Status}\\n"], 8)
        packages = {"code": result.returncode, "lines": sum(line.endswith("\tinstall ok installed") for line in result.stdout.splitlines())} if result is not None else {}
    else:
        packages = _read_only(["pacman", "-Qq"])
    root_fs = _read_only(["findmnt", "-n", "-o", "FSTYPE", "/"])
    available = None
    try:
        available = round(shutil.disk_usage(root).free / 1024**3, 2)
    except OSError:
        pass
    return {
        "arch": Path("/etc/arch-release").is_file(),
        "distribution": env["distribution"],
        "package_manager": "pkg / dpkg" if mobile else "pacman" if env["distribution"] in ("arch","cachyos","omarchy","artix") else None,
        "platform": platform.system(),
        "root": os.geteuid() == 0 if hasattr(os, "geteuid") else False,
        "tools": {x: bool(shutil.which(x)) for x in
                  (("pkg", "dpkg-query", "curl", "git", "fish", "starship", "proot-distro", "termux-info") if mobile else ("pacman", "sudo", "curl", "topgrade", "arch-update", "flatpak", "git"))},
        "packages_installed": packages.get("lines")
        if packages.get("code") == 0 else None,
        "filesystem": root_fs.get("output") if root_fs.get("code") == 0 else None,
        "free_home_gib": available,
        "last_run": latest,
        "profiles": sorted(p.stem for p in
                           (root / ".config/darfinos-tui/profiles").glob("*.json")
                           if PROFILE_PATTERN.fullmatch(p.stem) and not p.is_symlink()),
    }


def snapshot_status() -> dict:
    import darfinos_suite as suite
    env = suite.environment()
    if env["guest"] or env["distribution"] not in ("arch", "cachyos", "omarchy", "artix"):
        return {"scope": "Host não suportado; nenhuma sondagem de snapshot executada."}
    fs = _read_only(["findmnt", "-n", "-o", "FSTYPE", "--target", "/"])
    fs_type = fs.get("output", "").strip() if fs.get("code") == 0 else None
    tools = {name: bool(shutil.which(name)) for name in ("snapper", "timeshift", "omarchy-snapshot", "lvs")}
    provider = "Omarchy (ferramenta detectada; use o fluxo nativo)" if env["distribution"] == "omarchy" and tools["omarchy-snapshot"] else None
    root_config = None
    if fs_type == "btrfs" and tools["snapper"]:
        import csv
        configs = _read_only(["snapper", "--csvout", "--no-headers", "list-configs", "--columns", "config,subvolume"])
        if configs.get("code") == 0:
            root_config = any(len(row) == 2 and row[1] == "/" for row in csv.reader(configs["output"].splitlines()))
    return {"root_filesystem": fs_type, "detected_tools": tools, "native_provider": provider,
            "snapper_root_config_detected": root_config,
            "scope": "Detecção apenas: ferramenta presente não comprova snapshot utilizável ou cobertura do HOME.",
            "automatic_snapshot": False}


def maintenance_status(home: Path | None = None) -> dict:
    """Inventário observacional de ferramentas, tray e timers de atualização.

    Indica o que foi detectado, não declara que uma atualização funcionará.
    Não roda `topgrade` ou `arch-update --check`, nem modifica serviços.
    """
    root = home_dir(home)
    tools = {tool: bool(shutil.which(tool))
             for tool in ("topgrade", "arch-update", "arch-update-tray")}
    autostart_dir = root / ".config/autostart"
    autostart = []
    if autostart_dir.is_dir() and not autostart_dir.is_symlink():
        autostart = sorted(
            entry.name for entry in autostart_dir.glob("*.desktop")
            if "arch-update" in entry.name.casefold() and not entry.is_symlink()
        )
    timers: dict = {"available": False, "arch_update_detected": None}
    if shutil.which("systemctl"):
        query = _read_only(["systemctl", "--user", "list-timers", "--all",
                            "--no-pager", "--no-legend"])
        if query.get("code") == 0:
            timers = {"available": True, "arch_update_detected":
                      "arch-update" in query.get("output", "").casefold()}
        else:
            timers = {"available": False, "arch_update_detected": None,
                      "reason": "systemctl --user não acessível nesta sessão"}
    pacdiff = _read_only(["pacdiff", "--output"])
    pending = (pacdiff.get("output", "").splitlines() if pacdiff.get("code") == 0 else None)
    return {
        "config_review": {"pending": pending,
                          "note": "Lista somente leitura. Use Arch-Update para revisar."},
        "tools": tools,
        "arch_update_autostart_entries": autostart,
        "user_timers": timers,
        "note": "Detecção local parcial; iniciar bandeja e atualizar exigem teste em sessão gráfica.",
    }


def _allowed(relative: str) -> bool:
    path = PurePosixPath(relative)
    if str(path) != relative or path.is_absolute() or ".." in path.parts:
        return False
    if relative in CONFIG_FILES:
        return True
    return (len(path.parts) == 4 and
            path.parts[:3] == (".config", "darfinos-tui", "profiles") and
            path.suffix == ".json" and PROFILE_PATTERN.fullmatch(path.stem) is not None)


def _safe_target(root: Path, relative: str) -> Path:
    if not _allowed(relative):
        raise ValueError(f"Caminho não permitido: {relative}")
    target = root / relative
    current = root
    for part in PurePosixPath(relative).parts:
        current = current / part
        if current.is_symlink():
            raise ValueError(f"Link simbólico não permitido: {current}")
    return target


def _candidate_files(root: Path) -> list[str]:
    files = list(CONFIG_FILES)
    profiles = root / ".config/darfinos-tui/profiles"
    if profiles.is_dir() and not profiles.is_symlink():
        files += [f".config/darfinos-tui/profiles/{p.name}"
                  for p in profiles.glob("*.json") if PROFILE_PATTERN.fullmatch(p.stem)]
    return sorted(set(files))


def create_backup(destination: Path, home: Path | None = None) -> dict:
    root = home_dir(home)
    files: list[tuple[str, bytes]] = []
    for relative in _candidate_files(root):
        target = _safe_target(root, relative)
        if not target.is_file():
            continue
        if target.stat().st_size > MAX_FILE:
            raise ValueError(f"Arquivo muito grande: {relative}")
        files.append((relative, target.read_bytes()))
    if not files:
        raise ValueError("Nenhum arquivo de configuração permitido foi encontrado")
    if len(files) > MAX_ENTRIES or sum(len(data) for _, data in files) > MAX_ARCHIVE:
        raise ValueError("Excesso de arquivos ou tamanho total para backup")
    manifest = {"schema": SCHEMA, "created_at": now(), "files": [
        {"path": relative, "sha256": hashlib.sha256(data).hexdigest(), "size": len(data)}
        for relative, data in files]}
    destination = destination.expanduser()
    if destination.exists() or destination.is_symlink():
        raise FileExistsError(f"Backup já existe: {destination}")
    destination.parent.mkdir(parents=True, exist_ok=True)
    fd, temp = tempfile.mkstemp(dir=destination.parent, prefix=".darfinos-backup-")
    try:
        os.fchmod(fd, 0o600)
        with os.fdopen(fd, "wb") as stream:
            with zipfile.ZipFile(stream, "w", compression=zipfile.ZIP_DEFLATED) as archive:
                archive.writestr("manifest.json", json.dumps(manifest, ensure_ascii=False))
                for relative, data in files:
                    archive.writestr("files/" + relative, data)
        if Path(temp).stat().st_size > MAX_ARCHIVE:
            raise ValueError("Backup ultrapassou limite de tamanho")
        # Evita substituir outro backup criado durante a gravação.
        os.link(temp, destination)
    finally:
        Path(temp).unlink(missing_ok=True)
    return manifest


def inspect_backup(source: Path, home: Path | None = None) -> tuple[dict, list[tuple[Path, bytes]]]:
    root = home_dir(home)
    if source.is_symlink() or source.stat().st_size > MAX_ARCHIVE:
        raise ValueError("Arquivo de backup inseguro ou acima do limite")
    with zipfile.ZipFile(source) as archive:
        names = archive.namelist()
        if len(names) > MAX_ENTRIES + 1 or len(names) != len(set(names)) or "manifest.json" not in names:
            raise ValueError("Backup com entradas inválidas")
        info = archive.getinfo("manifest.json")
        if info.file_size > MAX_FILE:
            raise ValueError("Manifesto muito grande")
        manifest = json.loads(archive.read("manifest.json"))
        if (not isinstance(manifest, dict) or manifest.get("schema") != SCHEMA or
                not isinstance(manifest.get("files"), list)):
            raise ValueError("Schema do backup incompatível")
        files = manifest["files"]
        expected = {"manifest.json"} | {"files/" + x["path"] for x in files
                                            if isinstance(x, dict) and isinstance(x.get("path"), str)}
        if len(files) > MAX_ENTRIES or set(names) != expected or len(expected) != len(names):
            raise ValueError("Entradas inesperadas no backup")
        restored = []
        total_size = 0
        for item in files:
            relative = item["path"]
            target = _safe_target(root, relative)
            member = archive.getinfo("files/" + relative)
            if (member.file_size > MAX_FILE or member.file_size != item.get("size") or
                    member.compress_size > MAX_ARCHIVE):
                raise ValueError(f"Tamanho inválido: {relative}")
            total_size += member.file_size
            if total_size > MAX_ARCHIVE:
                raise ValueError("Backup ultrapassa o limite total descompactado")
            data = archive.read(member)
            if hashlib.sha256(data).hexdigest() != item.get("sha256"):
                raise ValueError(f"SHA256 inválido: {relative}")
            restored.append((target, data))
    return manifest, restored


def restore_backup(source: Path, home: Path | None = None, apply: bool = False,
                   overwrite: bool = False) -> list[dict]:
    """Restaura arquivos em duas fases, revertendo substituições se ocorrer falha.

    A operação protege apenas os arquivos controlados pelo DarfinOS no HOME.
    Não é um snapshot transacional do sistema (ou de arquivos modificados
    simultaneamente por outras aplicações).
    """
    root = home_dir(home)
    _, files = inspect_backup(source, root)
    report = []
    for target, data in files:
        exists = target.exists()
        if exists and not target.is_file():
            raise ValueError(f"Destino não é arquivo regular: {target}")
        identical = (exists and target.stat().st_size == len(data)
                     and target.read_bytes() == data)
        report.append({"path": str(target), "exists": exists, "identical": bool(identical)})
    if not apply:
        return report

    # Pré-verificar todos os destinos, evitando modificar metade deles antes
    # de perceber um conflito ou diretório simbólico.
    for target, _ in files:
        relative = target.relative_to(root).as_posix()
        _safe_target(root, relative)
        if target.exists() and not overwrite:
            raise FileExistsError(f"Arquivo existente: {target} (use --overwrite)")
    marker = datetime.now(timezone.utc).strftime("%Y%m%d%H%M%S%f")
    backups = {}
    for target, _ in files:
        previous = target.with_name(target.name + f".darfinos-pre-restore-{marker}.bak")
        if previous.exists() or previous.is_symlink():
            raise FileExistsError(f"Backup preventivo já existe: {previous}")
        backups[target] = previous

    # Escrever TODOS os arquivos temporários antes de substituir um existente.
    staged: dict[Path, Path] = {}
    applied: list[tuple[Path, Path | None]] = []
    try:
        for target, data in files:
            _safe_target(root, target.relative_to(root).as_posix())
            target.parent.mkdir(parents=True, exist_ok=True)
            fd, temp = tempfile.mkstemp(dir=target.parent, prefix=".darfinos-restore-")
            pending = Path(temp)
            staged[target] = pending
            with os.fdopen(fd, "wb") as stream:
                os.fchmod(stream.fileno(), 0o600)
                stream.write(data)
                stream.flush()
                os.fsync(stream.fileno())

        for target, _ in files:
            _safe_target(root, target.relative_to(root).as_posix())
            previous = backups[target] if target.exists() else None
            if previous is not None:
                os.replace(target, previous)
            # Registrar a mudança antes do próximo replace para proteger
            # inclusive falhas que ocorram entre o backup e a instalação.
            applied.append((target, previous))
            os.replace(staged[target], target)
    except OSError as exc:
        # Reversão na ordem inversa. Se não conseguirmos restaurar um destino,
        # preservar o .bak e informar explicitamente o problema.
        rollback_errors = []
        for target, previous in reversed(applied):
            try:
                if previous is None:
                    target.unlink(missing_ok=True)
                else:
                    os.replace(previous, target)
            except OSError as undo:
                rollback_errors.append(f"{target}: {undo}")
        if rollback_errors:
            raise RuntimeError("Falha ao restaurar: " + str(exc) +
                               "; reversão parcial: " + "; ".join(rollback_errors)) from exc
        raise
    finally:
        for path in staged.values():
            path.unlink(missing_ok=True)
    return report

STYLE_PROFILES = {
    "terminal": "Fish, Starship e Fastfetch do DarfinOS",
    "i3-compacto": "i3 compacto para telas de 720p",
    "workstation-1995": "Window Maker grafite e amarelo",
    "sonicde-kvantum": "Kvantum com KvDark em grafite e amarelo, sem mudar o painel",
    "i3-notebook": "DarfinOS Notebook 720p · painel, áudio, rede, calendário e Fastfetch",
    "adwaita-yellow": "Adwaita Yellow global · GTK escuro, fontes e ícones DarfinOS",
    "gruvbox-dark": "Gruvbox escuro global · GTK, Qt/Kvantum, KDE, i3 Notebook e terminal na mesma paleta",
}
STYLE_ROOT = ".local/state/darfinos-customization"
DEFAULT_ACCENT = "#ffcb2e"
NOTEBOOK_I3_CONFIG = ".config/i3/config"
NOTEBOOK_STYLE_DIR = ".config/darfinos/i3-notebook"
NOTEBOOK_STYLE_FILES = ("session.sh", "desktop.py", "panel.py", "media.py", "windows.py", "switcher.py", "settings.py", "mouse.py", "flatpak.py", "tray.py",
                        "rofi.rasi", "dunstrc", "status.toml",
                        "polybar.ini", "wallpaper.svg", "fastfetch.jsonc", "logo.png")
NOTEBOOK_THEME_HOME = ".themes/DarfinOS-Notebook"
NOTEBOOK_FILES_THEME = f"{NOTEBOOK_THEME_HOME}/gtk-3.0/gtk.css"
NOTEBOOK_APPEARANCE = {
    f"{NOTEBOOK_STYLE_DIR}/appearance/gtk-3.0/settings.ini": "gtk-defaults.ini",
    f"{NOTEBOOK_STYLE_DIR}/appearance/gtk-4.0/settings.ini": "gtk-defaults.ini",
    f"{NOTEBOOK_THEME_HOME}/index.theme": "index.theme",
    NOTEBOOK_FILES_THEME: "files.css",
    f"{NOTEBOOK_THEME_HOME}/gtk-2.0/gtkrc": "gtk2.rc",
    f"{NOTEBOOK_THEME_HOME}/gtk-4.0/gtk.css": "gtk4.css",
    f"{NOTEBOOK_THEME_HOME}/Kvantum/DarfinOS-Notebook.kvconfig": "kvantum.ini",
    f"{NOTEBOOK_STYLE_DIR}/appearance/Trolltech.conf": "qt4.conf",
    f"{NOTEBOOK_STYLE_DIR}/appearance/Kvantum/kvantum.kvconfig": None,
}
NOTEBOOK_KDE_GLOBALS = f"{NOTEBOOK_STYLE_DIR}/appearance/kdeglobals"
NOTEBOOK_KDE_SCHEME = f"{NOTEBOOK_STYLE_DIR}/appearance/share/color-schemes/DarfinOSNotebook.colors"
NOTEBOOK_DOLPHIN_CONFIG = f"{NOTEBOOK_STYLE_DIR}/appearance/dolphinrc"
NOTEBOOK_KDE_PATHS = (NOTEBOOK_KDE_GLOBALS, NOTEBOOK_KDE_SCHEME, NOTEBOOK_DOLPHIN_CONFIG)
NOTEBOOK_KVANTUM_SELECTOR = ".config/Kvantum/kvantum.kvconfig"
NOTEBOOK_KVANTUM_SVG = f"{NOTEBOOK_THEME_HOME}/Kvantum/DarfinOS-Notebook.svg"
NOTEBOOK_FASTFETCH_DEFAULTS = (".config/fastfetch/config.jsonc", ".config/fastfetch/logo.png")
FASTFETCH_DEFAULT_ACCENT = "38;2;255;203;46"
GLOBAL_STYLE_DIR = ".config/darfinos/global-appearance"
GLOBAL_THEME_ASSETS = {
    f"{GLOBAL_STYLE_DIR}/gtk-3.0/gtk.css": "files.css",
    f"{GLOBAL_STYLE_DIR}/gtk-4.0/gtk.css": "gtk4.css",
    f"{GLOBAL_STYLE_DIR}/gtk-2.0/gtkrc": "gtk2.rc",
}
GLOBAL_GTK_FILES = (".config/gtk-3.0/settings.ini", ".config/gtk-4.0/settings.ini",
                    ".config/gtk-3.0/gtk.css", ".config/gtk-4.0/gtk.css", ".gtkrc-2.0")

# Gruvbox profile: the palette captured from the user's current GTK/KDE setup.
GRUV_ACCENT = "#7b8014"
GRUV_DIR = ".config/darfinos/global-appearance/gruvbox"
GRUV_ASSETS = {
    f"{GRUV_DIR}/gtk-3.0/gtk.css": "files.css",
    f"{GRUV_DIR}/gtk-4.0/gtk.css": "gtk4.css",
    f"{GRUV_DIR}/gtk-2.0/gtkrc": "gtk2.rc",
    f"{GRUV_DIR}/color-schemes/DarfinOSGruvbox.colors": "kde.colors",
    f"{GRUV_DIR}/starship.toml": "gruvbox-starship.toml",
}
GRUV_GTK_SETTINGS = (".config/gtk-3.0/settings.ini", ".config/gtk-4.0/settings.ini")
GRUV_GTK_CSS = (".config/gtk-3.0/gtk.css", ".config/gtk-4.0/gtk.css")
GRUV_GTK_FILES = (*GRUV_GTK_SETTINGS, *GRUV_GTK_CSS, ".gtkrc-2.0")
GRUV_KDE_GLOBALS = ".config/kdeglobals"
GRUV_KVANTUM_SELECTOR = ".config/Kvantum/kvantum.kvconfig"
GRUV_KVANTUM_DIR = ".config/Kvantum/DarfinOSGruvbox"
GRUV_KVANTUM_FILES = (f"{GRUV_KVANTUM_DIR}/DarfinOSGruvbox.kvconfig",
                      f"{GRUV_KVANTUM_DIR}/DarfinOSGruvbox.svg")
GRUV_TERMINAL_FILES = (".config/starship.toml", ".config/fish/conf.d/90-darfinos.fish")
# Notebook assets are profile-owned; applying them does not touch the user's i3 config.
GRUV_NOTEBOOK_FILES = tuple(f"{NOTEBOOK_STYLE_DIR}/{name}" for name in
                            ("rofi.rasi", "dunstrc", "polybar.ini", "status.toml"))
GRUV_SWAPS = {
    "#20242b": "#282828", "#171a1f": "#1d2021", "#252930": "#32302f",
    "#2c313a": "#3c3836", "#39404b": "#504945", "#454a54": "#665c54",
    "#535c6a": "#7c6f64", "#303641": "#3c3836", "#13151a": "#1d2021",
    "#626c7b": "#928374", "#9299a5": "#a89984", "#f2f2f2": "#ebdbb2",
    "#ffffff": "#fbf1c7", "#a8adb7": "#a89984", "#c0c4cd": "#bdae93",
    "#d3bc86": "#d79921", "#ff7b7b": "#fb4934", "#ffcb2e": GRUV_ACCENT,
    "#4b4333": "#504945", "#bc9859": "#d79921", "#efd799": "#fbf1c7",
}


def _style_path(root: Path, relative: str) -> Path:
    """Only called with built-in paths (or paths from the fixed profile allowlist)."""
    current = root
    for part in PurePosixPath(relative).parts:
        current /= part
        if current.is_symlink():
            raise ValueError(f"Link simbólico não permitido: {current}")
    return current


def _style_read(path: Path) -> bytes | None:
    if not path.exists():
        return None
    if not path.is_file() or path.stat().st_size > MAX_FILE:
        raise ValueError(f"Arquivo não regular ou acima do limite: {path}")
    return path.read_bytes()


def _style_write(path: Path, data: bytes, mode: int = 0o600) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    fd, staged = tempfile.mkstemp(dir=path.parent, prefix=".darfinos-style-")
    try:
        with os.fdopen(fd, "wb") as f:
            os.fchmod(f.fileno(), mode & 0o777)
            f.write(data)
        os.replace(staged, path)
    finally:
        Path(staged).unlink(missing_ok=True)


def _edit_ini(data: bytes | None, group: str, key: str, value: str) -> bytes:
    """Set one key in a flat KConfig/QSettings group without serializing other settings."""
    text = (data or b"").decode()
    lines = text.splitlines(keepends=True)
    headers = [i for i, line in enumerate(lines) if line.strip() == f"[{group}]"]
    if any(line.strip().startswith(f"[{group}][") for line in lines):
        raise ValueError(f"Grupo protegido ou não plano: {group}")
    if len(headers) > 1:
        raise ValueError(f"Grupo duplicado: {group}")
    if not headers:
        ending = "" if not text or text.endswith("\n") else "\n"
        return (text + ending + f"\n[{group}]\n{key}={value}\n").encode()
    start = headers[0] + 1
    end = next((i for i in range(start, len(lines)) if lines[i].lstrip().startswith("[")), len(lines))
    key_pattern = re.compile(r"^\s*" + re.escape(key) + r"(?:\s*=|\[)")
    existing = [i for i in range(start, end) if key_pattern.match(lines[i])]
    if len(existing) > 1 or (existing and "[" in lines[existing[0]].split("=", 1)[0]):
        raise ValueError(f"Chave duplicada ou protegida: {group}/{key}")
    if existing:
        lines[existing[0]] = f"{key}={value}\n"
    else:
        if end and not lines[end-1].endswith("\n"):
            lines[end-1] += "\n"
        lines.insert(end, f"{key}={value}\n")
    return "".join(lines).encode()


def _render_style(template: str, accent: str) -> bytes:
    """Render the only placeholder used by bundled DarfinOS templates.
    
    Chezmoi remains an optional Labs tool, not a dependency for appearance.
    Never evaluate arbitrary template expressions or user's dotfiles.
    """
    if not re.fullmatch(r"#[0-9a-fA-F]{6}", accent):
        raise ValueError("Use uma cor hexadecimal #RRGGBB.")
    # CSS/Python may use literal braces; match only the supported expression.
    return template.replace("{{ .accent }}", accent).encode("utf-8")


def _style_paths(profile: str) -> tuple[str, ...]:
    return {
        "terminal": (".config/fish/conf.d/90-darfinos.fish", ".config/starship.toml",
                     ".config/fastfetch/config.jsonc", ".config/fastfetch/logo.png"),
        "i3-compacto": (".config/i3/config",),
        "adwaita-yellow": (*GLOBAL_THEME_ASSETS, *GLOBAL_GTK_FILES),
        "gruvbox-dark": (*GRUV_ASSETS, *GRUV_GTK_FILES, GRUV_KDE_GLOBALS,
                         GRUV_KVANTUM_SELECTOR, *GRUV_KVANTUM_FILES,
                         *GRUV_TERMINAL_FILES, *GRUV_NOTEBOOK_FILES),
        "i3-notebook": (NOTEBOOK_I3_CONFIG, *(f"{NOTEBOOK_STYLE_DIR}/{name}" for name in NOTEBOOK_STYLE_FILES),
                        *NOTEBOOK_APPEARANCE, *NOTEBOOK_KDE_PATHS, NOTEBOOK_KVANTUM_SELECTOR, NOTEBOOK_KVANTUM_SVG, *NOTEBOOK_FASTFETCH_DEFAULTS),
        "workstation-1995": ("GNUstep/Library/WindowMaker/Styles/DarfinOS-1995.style",),
        "sonicde-kvantum": (".config/kdeglobals", ".config/Kvantum/kvantum.kvconfig",
                           ".config/Kvantum/DarfinOSGold/DarfinOSGold.kvconfig",
                           ".config/Kvantum/DarfinOSGold/DarfinOSGold.svg"),
    }[profile]


KVANTUM_BASE = Path("/usr/share/Kvantum/KvDark")


def _global_gtk_plan(root, current, source, accent):
    upstream = _style_path(root, ".themes/Adwaita-yellow-dark/gtk-3.0/gtk.css")
    if not upstream.is_file():
        raise ValueError("Instale o Adwaita Yellow com python3 scripts/adwaita_yellow.py antes de aplicar este perfil.")
    files = []
    for template in GLOBAL_THEME_ASSETS.values():
        text = (source / "themes/i3-notebook" / template).read_text(encoding="utf-8")
        if template == "gtk2.rc":
            # The cursor remains the session's selected theme and size.
            text = "\n".join(line for line in text.splitlines() if not line.startswith("gtk-cursor-")) + "\n"
        files.append(_render_style(text, accent))
    for version, relative in zip((3, 4), GLOBAL_GTK_FILES[:2]):
        data = current[relative]
        # Upstream supplies GTK3; GTK4 is our explicit compatibility layer.
        for key, value in (("gtk-theme-name", "Adwaita-yellow-dark" if version == 3 else "Adwaita"),
                           ("gtk-font-name", "OpenMono 10"),
                           ("gtk-icon-theme-name", "Papirus-Yellow"),
                           ("gtk-application-prefer-dark-theme", "true")):
            data = _edit_ini(data, "Settings", key, value)
        files.append(data)
    for version, relative in zip((3, 4), GLOBAL_GTK_FILES[2:4]):
        text = (current[relative] or b"").decode()
        # Replace only our managed block, preserving the user's other CSS.
        text = re.sub(r"(?ms)^/\* DarfinOS global appearance \*/\n.*?^/\* End DarfinOS global appearance \*/\n?", "", text)
        asset = _style_path(root, f"{GLOBAL_STYLE_DIR}/gtk-{version}.0/gtk.css").as_uri()
        block = f'/* DarfinOS global appearance */\n@import url("{asset}");\n/* End DarfinOS global appearance */\n'
        files.append((text + ("\n" if text and not text.endswith("\n") else "") + block).encode())
    text = (current[GLOBAL_GTK_FILES[-1]] or b"").decode()
    text = re.sub(r"(?ms)^# DarfinOS global appearance\n.*?^# End DarfinOS global appearance\n?", "", text)
    asset = str(_style_path(root, f"{GLOBAL_STYLE_DIR}/gtk-2.0/gtkrc"))
    asset = asset.replace("\\", "\\\\").replace('"', '\\"')
    block = f'# DarfinOS global appearance\ninclude "{asset}"\n# End DarfinOS global appearance\n'
    files.append((text + ("\n" if text and not text.endswith("\n") else "") + block).encode())
    return tuple(files)


NOTEBOOK_KVANTUM_PALETTE = {
    "trough": "#303641", "border": "#454a54", "handle": "#c0c4cd",
    "base": "#171a1f", "surface": "#2c313a", "pressed": "#4b4333",
    "focus": "#39404b", "panel": "#20242b", "scroll": "#626c7b",
    "scroll_focus": "#9299a5",
}
GRUV_KVANTUM_PALETTE = {
    "trough": "#3c3836", "border": "#665c54", "handle": "#bdae93",
    "base": "#1d2021", "surface": "#3c3836", "pressed": "#504945",
    "focus": "#504945", "panel": "#282828", "scroll": "#7c6f64",
    "scroll_focus": "#a89984",
}


def _rgb(color: str) -> str:
    return ",".join(str(int(color[i:i + 2], 16)) for i in (1, 3, 5))


def _gruv_palette(text: str) -> str:
    """Translate the Notebook graphite scale into the captured Gruvbox scale."""
    text = text.replace("DarfinOS Notebook", "DarfinOS Gruvbox Dark")
    for old, new in GRUV_SWAPS.items():
        text = text.replace(old, new).replace(_rgb(old), _rgb(new))
    return text


GRUV_KDE_COLORS = {
    "Colors:Window": {"BackgroundNormal": "#282828", "BackgroundAlternate": "#32302f",
                      "ForegroundNormal": "#ebdbb2", "ForegroundInactive": "#a89984",
                      "ForegroundActive": "{{ .accent }}", "ForegroundLink": "#cbd321",
                      "DecorationFocus": "{{ .accent }}", "DecorationHover": "{{ .accent }}"},
    "Colors:View": {"BackgroundNormal": "#1d2021", "BackgroundAlternate": "#32302f",
                    "ForegroundNormal": "#ebdbb2", "ForegroundInactive": "#a89984",
                    "ForegroundActive": "{{ .accent }}", "ForegroundLink": "#cbd321",
                    "DecorationFocus": "{{ .accent }}", "DecorationHover": "{{ .accent }}"},
    "Colors:Button": {"BackgroundNormal": "#3c3836", "BackgroundAlternate": "#504945",
                      "ForegroundNormal": "#ebdbb2", "ForegroundActive": "{{ .accent }}",
                      "ForegroundLink": "#cbd321", "DecorationFocus": "{{ .accent }}",
                      "DecorationHover": "{{ .accent }}"},
    "Colors:Selection": {"BackgroundNormal": "#626519", "BackgroundAlternate": "#7b8014",
                         "ForegroundNormal": "#fbf1c7", "ForegroundActive": "{{ .accent }}",
                         "ForegroundInactive": "#a89984", "ForegroundLink": "#cbd321",
                         "DecorationFocus": "{{ .accent }}", "DecorationHover": "{{ .accent }}"},
    "Colors:Tooltip": {"BackgroundNormal": "#282828", "BackgroundAlternate": "#32302f",
                       "ForegroundNormal": "#ebdbb2", "ForegroundLink": "#cbd321",
                       "DecorationFocus": "{{ .accent }}", "DecorationHover": "{{ .accent }}"},
    "Colors:Complementary": {"BackgroundNormal": "#282828", "ForegroundNormal": "#ebdbb2",
                             "ForegroundActive": "{{ .accent }}", "ForegroundLink": "#cbd321",
                             "DecorationFocus": "{{ .accent }}", "DecorationHover": "{{ .accent }}"},
}
GRUV_KV_EXTRA_SWAPS = {
    "white": "#ebdbb2", "black": "#1d2021", "#000000": "#1d2021",
    "#2E2E2E": "#1d2021", "#383838": "#32302f", "#3D3D3E": "#282828",
    "#646464": "#7c6f64", "#555555": "#665c54", "#1e1e1e": "#1d2021",
    "#3C3C3C": "#3c3836", "#c3c3c3": "#7b8014", "#b9b9b9": "#626519",
    "#A0A0A0": "#a89984", "#2EB8E6": "#cbd321", "#FF6666": "#fb4934",
}
GRUV_KV_CONFIG_COLORS = {
    "window.color": "#282828", "base.color": "#1d2021", "alt.base.color": "#32302f",
    "button.color": "#3c3836", "light.color": "#7c6f64", "mid.light.color": "#665c54",
    "dark.color": "#1d2021", "mid.color": "#3c3836", "inactive.highlight.color": "#626519",
    "text.color": "#ebdbb2", "window.text.color": "#ebdbb2", "button.text.color": "#ebdbb2",
    "disabled.text.color": "#a89984", "tooltip.text.color": "#ebdbb2",
    "highlight.text.color": "#1d2021", "link.color": "#cbd321",
    "link.visited.color": "#d79921", "progress.indicator.text.color": "#1d2021",
}


def _gruvbox_plan(root, current, source, accent: str):
    """One captured Gruvbox palette applied to GTK, Qt, KDE, shell and Notebook."""
    theme = source / "themes/i3-notebook"
    rgb_accent = _rgb(accent)
    files = []
    for relative, name in GRUV_ASSETS.items():
        text = (source / "themes/gruvbox-dark" / name).read_text(encoding="utf-8") \
            if name.endswith(".toml") else (theme / name).read_text(encoding="utf-8")
        if name == "kde.colors":
            data = _gruv_palette(text).replace("{{ .accent }}", rgb_accent).encode()
        else:
            text = _gruv_palette(text)
            if name == "gtk2.rc":
                # The cursor belongs to the session, not to this palette.
                text = "\n".join(line for line in text.splitlines()
                                 if not line.startswith("gtk-cursor-")) + "\n"
            data = _render_style(text, accent)
        files.append(data)

    for relative in GRUV_GTK_SETTINGS:
        data = current[relative]
        for key, value in (("gtk-theme-name", "Adwaita"),
                           ("gtk-font-name", "OpenMono 10"),
                           ("gtk-monospace-font-name", "OpenMono Nerd 10"),
                           ("gtk-icon-theme-name", "Gruvbox-Plus-Dark"),
                           ("gtk-application-prefer-dark-theme", "true")):
            data = _edit_ini(data, "Settings", key, value)
        files.append(data)

    # The generated CSS is inert unless the live gtk.css imports it. Keep any
    # other user CSS and replace only our managed block, as in the global profile.
    for version, relative in zip((3, 4), GRUV_GTK_CSS):
        asset = _style_path(root, f"{GRUV_DIR}/gtk-{version}.0/gtk.css").as_uri()
        text = (current[relative] or b"").decode()
        text = re.sub(r"(?ms)^/\* DarfinOS Gruvbox \*/\n.*?^/\* End DarfinOS Gruvbox \*/\n?", "", text)
        block = f'/* DarfinOS Gruvbox */\n@import url("{asset}");\n/* End DarfinOS Gruvbox */\n'
        files.append((text + ("\n" if text and not text.endswith("\n") else "") + block).encode())

    text = (current[GRUV_GTK_FILES[-1]] or b"").decode()
    text = re.sub(r"(?ms)^# DarfinOS global appearance\n.*?^# End DarfinOS global appearance\n?", "", text)
    asset = str(_style_path(root, f"{GRUV_DIR}/gtk-2.0/gtkrc")).replace("\\", "\\\\").replace('"', '\\"')
    files.append((text + ("\n" if text and not text.endswith("\n") else "") +
                  f'# DarfinOS global appearance\ninclude "{asset}"\n'
                  '# End DarfinOS global appearance\n').encode())

    kde = current[GRUV_KDE_GLOBALS]
    for group, keys in GRUV_KDE_COLORS.items():
        for key, color in keys.items():
            value = rgb_accent if color == "{{ .accent }}" else _rgb(color)
            kde = _edit_ini(kde, group, key, value)
    for group, key, value in (("General", "AccentColor", rgb_accent),
                              ("General", "ColorScheme", "DarfinOSGruvbox"),
                              ("General", "font", "OpenMono,10,-1,5,50,0,0,0,0,0"),
                              ("General", "fixed", "OpenMono Nerd,11,-1,5,50,0,0,0,0,0"),
                              ("KDE", "widgetStyle", "kvantum"),
                              ("UiSettings", "ColorScheme", "DarfinOSGruvbox")):
        kde = _edit_ini(kde, group, key, value)
    files.append(kde)

    files.append(_edit_ini(current[GRUV_KVANTUM_SELECTOR], "General", "theme", "DarfinOSGruvbox"))

    base = KVANTUM_BASE
    config = _style_read(base / "KvDark.kvconfig")
    svg = _style_read(base / "KvDark.svg")
    if config is None or svg is None:
        raise ValueError("Instale lab_kvantum para usar o tema KvDark como base do Gruvbox.")
    config = _edit_ini(config, "GeneralColors", "highlight.color", accent)
    config = _edit_ini(config, "%General", "comment", "DarfinOS Gruvbox Dark (based on KvDark by Tsu Jan)")
    for key, color in GRUV_KV_CONFIG_COLORS.items():
        config = _edit_ini(config, "GeneralColors", key, color)
    config_text = config.decode()
    for old, new in GRUV_KV_EXTRA_SWAPS.items():
        config_text = config_text.replace(old, new)
    config_text = config_text.replace("text.shadow=true", "text.shadow=false")
    files.append(config_text.encode())
    files.append(_notebook_kvantum_svg(svg, accent, GRUV_KVANTUM_PALETTE))

    files.append(_render_style((source / "themes/gruvbox-dark/gruvbox-starship.toml").read_text(encoding="utf-8"), accent))
    files.append(b"if status is-interactive; and type -q starship\n    starship init fish | source\nend\n")

    for name in ("rofi.rasi", "dunstrc", "polybar.ini", "status.toml"):
        files.append(_render_style(_gruv_palette((theme / name).read_text(encoding="utf-8")), accent))
    return {rel: (current[rel], data) for rel, data in zip(_style_paths("gruvbox-dark"), files)}


def _notebook_kvantum_svg(data: bytes, accent: str, palette: dict | None = None) -> bytes:
    """Replace KvDark's glossy widget paints with a flat palette.

    Geometry, opacity, masks and indicator drawings stay upstream. Recoloring
    QPalette alone leaves these SVG gradients visible in Dolphin and Qt apps.
    """
    p = palette or NOTEBOOK_KVANTUM_PALETTE
    tree = ET.fromstring(data)
    ET.register_namespace("", "http://www.w3.org/2000/svg")
    ET.register_namespace("xlink", "http://www.w3.org/1999/xlink")
    for identifier, color in (("slider-normal", p["trough"]), ("slider-toggled", accent)):
        if not any(node.get("id") == identifier for node in tree):
            # Missing centers otherwise use embedded glossy/blue artwork.
            ET.SubElement(tree, "{http://www.w3.org/2000/svg}rect",
                          {"id": identifier, "width": "16", "height": "16", "fill": color})

    def paints(name):
        if name.startswith(("progress-", "expand-progress-", "slider-toggled", "itemview-toggled", "itemview-pressed")):
            return accent, accent
        if name.startswith(("tab-toggled-top", "floating-tab-toggled-top")):
            return accent, accent
        if name.startswith(("button-", "tbutton-")):
            state = name.split("-", 2)[1]
            surface = {"focused": p["focus"], "pressed": p["pressed"], "toggled": p["pressed"]}.get(state, p["surface"])
            return surface, accent if state in ("focused", "pressed", "toggled") else p["border"]
        if name.startswith(("lineedit-", "border-lineedit-", "expand-lineedit-")):
            return p["base"], accent if "-focused" in name else p["border"]
        if name.startswith("slidercursor-"):
            color = p["border"] if "-disabled" in name else accent if any(state in name for state in ("-focused", "-pressed")) else p["handle"]
            return color, p["border"]
        if name.startswith("scrollbarslider-"):
            color = accent if "-pressed" in name else p["scroll_focus"] if "-focused" in name else p["scroll"]
            return color, color
        if name.startswith(("slider-", "scrollbargroove-")):
            return p["trough"], p["border"]
        if name.startswith(("checkbox-", "radio-")):
            return p["surface"], accent if any(state in name for state in ("-focused", "-checked", "-tristate")) else p["border"]
        if name.startswith(("tab-", "floating-tab-")):
            return p["surface"] if "-toggled" in name else p["panel"], p["border"]
        if name.startswith(("toolbar-", "tabframe-", "tabBarFrame-", "group-")):
            return p["panel"], p["border"]
        if name.startswith(("header-", "splitter-grip-", "resize-grip-")):
            return p["border"], p["border"]
        return None

    gradient = re.compile(r"(?<![\w-])(fill|stroke)\s*:\s*url\(#[^)]+\)")
    for node in tree:
        name = node.get("id", "")
        colors = paints(name)
        if colors is None:
            continue
        surface, border = colors
        checked = name.startswith(("checkbox-checked", "checkbox-tristate", "radio-checked"))
        # KvDark also simulates bevels with translucent white/black bands.
        # The same surface color under those bands keeps the existing alpha
        # and rounded geometry without retaining the metallic highlight.
        flat_surface = not name.startswith(("checkbox-", "radio-", "slidercursor-",
                                            "header-", "splitter-grip-", "resize-grip-"))
        gradient_fills = 0
        for child in node.iter():
            style = child.get("style", "")
            fill = surface
            if checked and ("fill:url(" in style or "fill: url(" in style):
                # Keep the checked glyph distinct from its flat background.
                fill = surface if gradient_fills == 0 else accent
                gradient_fills += 1
            if style:
                child.set("style", gradient.sub(lambda match: match[1] + ":" + (fill if match[1] == "fill" else border), style))
            if flat_surface:
                style = child.get("style", "")
                # Keep explicit empty fills and masks; normalize only the
                # rendered widget shapes, including their implicit black fill.
                style = re.sub(r"(?<![\w-])fill\s*:\s*([^;]+)",
                               lambda match: match[0] if match[1].strip() == "none" else "fill:" + surface,
                               style)
                if style:
                    child.set("style", style)
                if child.tag.rsplit("}", 1)[-1] in ("path", "rect", "circle", "ellipse", "polygon", "polyline"):
                    if child.get("fill") != "none" and not re.search(r"(?<![\w-])fill\s*:\s*none\b", style):
                        child.set("fill", surface)
            for attribute, color in (("fill", fill), ("stroke", border)):
                if child.get(attribute, "").strip().startswith("url(#"):
                    child.set(attribute, color)
    return ET.tostring(tree, encoding="utf-8")


def _fastfetch_theme(source: Path, accent: str) -> tuple[bytes, bytes]:
    config = (source / "Fastfetch/config.jsonc").read_text(encoding="utf-8")
    # Raw SGR is also understood by versions of Fastfetch before hex support.
    rgb = ";".join(str(int(accent[i:i + 2], 16)) for i in (1, 3, 5))
    return (config.replace(FASTFETCH_DEFAULT_ACCENT, f"38;2;{rgb}").encode("utf-8"),
            (source / "Fastfetch/logo.png").read_bytes())


def _style_plan(profile: str, root: Path, accent: str) -> dict[str, tuple[bytes | None, bytes]]:
    if profile not in STYLE_PROFILES:
        raise ValueError("Perfil desconhecido.")
    if not re.fullmatch(r"#[0-9a-fA-F]{6}", accent):
        raise ValueError("Use uma cor hexadecimal #RRGGBB.")
    paths = _style_paths(profile)
    if profile == "i3-notebook":
        if not (KVANTUM_BASE / "KvDark.svg").is_file():
            paths = tuple(rel for rel in paths if rel != NOTEBOOK_KVANTUM_SVG)
        # Make plain fastfetch work on a fresh install, but never take over a
        # pre-existing Fastfetch config or logo (including symlinks).
        candidates = (*NOTEBOOK_FASTFETCH_DEFAULTS, ".config/fastfetch/config.json")
        try:
            occupied = any(_style_path(root, rel).exists() for rel in candidates)
        except ValueError:
            occupied = True
        if occupied:
            paths = paths[:-len(NOTEBOOK_FASTFETCH_DEFAULTS)]
    current = {rel: _style_read(_style_path(root, rel)) for rel in paths}
    source = Path(__file__).resolve().parent
    if profile == "adwaita-yellow":
        files = _global_gtk_plan(root, current, source, accent)
    elif profile == "gruvbox-dark":
        return _gruvbox_plan(root, current, source, accent)
    elif profile == "terminal":
        files = (
            b"if status is-interactive; and type -q starship\n    starship init fish | source\nend\n",
            _render_style('add_newline = false\n[character]\nsuccess_symbol = "[❯]({{ .accent }})"\nerror_symbol = "[❯](bold red)"\n', accent),
            *_fastfetch_theme(source, accent),
        )
    elif profile == "i3-compacto":
        files = (_render_style('''# DarfinOS · i3 compacto
set $mod Mod4
font pango:OpenMono 9
default_border pixel 2
default_floating_border pixel 2
gaps inner 4
gaps outer 0
floating_modifier $mod
bindsym $mod+Return exec i3-sensible-terminal
bindsym $mod+d exec dmenu_run
bindsym $mod+Shift+q kill
bindsym $mod+Shift+r restart
bindsym $mod+Left focus left
bindsym $mod+Down focus down
bindsym $mod+Up focus up
bindsym $mod+Right focus right
bindsym $mod+Shift+Left move left
bindsym $mod+Shift+Down move down
bindsym $mod+Shift+Up move up
bindsym $mod+Shift+Right move right
bindsym $mod+h split h
bindsym $mod+v split v
bindsym $mod+w layout tabbed
bindsym $mod+e layout toggle split
bindsym $mod+f fullscreen toggle
bindsym $mod+Shift+space floating toggle
bindsym $mod+1 workspace number 1
bindsym $mod+2 workspace number 2
bindsym $mod+3 workspace number 3
bindsym $mod+Shift+1 move container to workspace number 1
bindsym $mod+Shift+2 move container to workspace number 2
bindsym $mod+Shift+3 move container to workspace number 3
client.focused {{ .accent }} #1c2026 #ffffff {{ .accent }} {{ .accent }}
bar {
    status_command i3status
    colors {
        background #171a1f
        statusline #f2f2f2
        focused_workspace {{ .accent }} #272727 #ffffff
    }
}
''', accent),)
    elif profile == "i3-notebook":
        theme = source / "themes/i3-notebook"
        templates = ((theme / name).read_text(encoding="utf-8")
                     for name in ("config", *NOTEBOOK_STYLE_FILES[:-2]))
        files = tuple(_render_style(text, accent) if "{{ .accent }}" in text else text.encode()
                      for text in templates)
        fetch_config, logo = _fastfetch_theme(source, accent)
        files += (fetch_config, logo)
        for name in NOTEBOOK_APPEARANCE.values():
            data = _render_style((theme / name).read_text(encoding="utf-8"), accent) if name else b"[General]\ntheme=DarfinOS-Notebook\n"
            files += (data,)
        # KColorScheme uses CSV RGB values rather than CSS hex. Lock only the
        # color keys in the Notebook search path so inherited KDE colors don't
        # win, without touching ~/.config/kdeglobals or the user's app state.
        rgb = ",".join(str(int(accent[j:j+2], 16)) for j in (1, 3, 5))
        kde = (theme / "kde.colors").read_text(encoding="utf-8").replace("{{ .accent }}", rgb)
        kde_globals = re.sub(r"(?m)^([^=\n]+)=", r"\1[$i]=", kde)
        files += (kde_globals.encode(), kde.encode(),
                  b"[UiSettings]\nColorScheme[$i]=DarfinOSNotebook\n")
        # Kvantum reads the user's selector before XDG_CONFIG_DIRS. Update only
        # this one key, with the same preview, history and drift-aware undo as
        # the other appearance files; preserve per-application style overrides.
        files += (_edit_ini(current[NOTEBOOK_KVANTUM_SELECTOR], "General", "theme", "DarfinOS-Notebook"),)
        if NOTEBOOK_KVANTUM_SVG in paths:
            files += (_notebook_kvantum_svg((KVANTUM_BASE / "KvDark.svg").read_bytes(), accent),)
        if len(paths) > len(files):
            files += (fetch_config, logo)
    elif profile == "workstation-1995":
        files = (_render_style('''{
  FTitleBack = (solid, "#2a2d32");
  FTitleColor = "{{ .accent }}";
  UTitleBack = (solid, "#1b1d20");
  UTitleColor = "#d4d4d4";
  MenuTitleBack = (solid, "#2a2d32");
  MenuTitleColor = "{{ .accent }}";
  MenuTextBack = (solid, "#1b1d20");
  MenuTextColor = "#f0f0f0";
  IconBack = (solid, "#30343a");
}
''', accent),)
    else:
        base = KVANTUM_BASE
        theme_config = _style_read(base / "KvDark.kvconfig")
        theme_svg = _style_read(base / "KvDark.svg")
        if theme_config is None or theme_svg is None:
            raise ValueError("Instale lab_kvantum para usar o tema base KvDark.")
        theme_config = _edit_ini(theme_config, "GeneralColors", "highlight.color", accent)
        theme_config = _edit_ini(theme_config, "GeneralColors", "link.color", accent)
        theme_config = _edit_ini(theme_config, "%General", "comment", "DarfinOSGold (based on KvDark by Tsu Jan)")
        # Kvantum is a Qt application style, not a shell/panel/window decoration.
        files = (_edit_ini(current[paths[0]], "KDE", "widgetStyle", "kvantum"),
                 _edit_ini(current[paths[1]], "General", "theme", "DarfinOSGold"),
                 theme_config, theme_svg)
    return {rel: (current[rel], data) for rel, data in zip(paths, files)}


def style_preview(profile: str, accent: str = DEFAULT_ACCENT, home: Path | None = None) -> tuple[dict[str, tuple[bytes | None, bytes]], str]:
    plan = _style_plan(profile, home_dir(home), accent)
    lines = [f"{profile} · {STYLE_PROFILES[profile]}", ""]
    for rel, (old, new) in plan.items():
        if old == new:
            lines.append(f"  {rel}: idêntico")
            continue
        if rel.endswith((".png", ".svg")):
            lines.append(f"  {rel}: {'novo' if old is None else 'mudança'} ({len(new)} bytes)")
            continue
        before = (old or b"").decode(errors="replace").splitlines(keepends=True)
        after = new.decode().splitlines(keepends=True)
        lines.extend(line.rstrip("\n") for line in difflib.unified_diff(
            before, after, fromfile=("atual/" + rel if old is not None else "/dev/null"),
            tofile="perfil/" + rel, n=2))
    if all(old == new for old, new in plan.values()):
        lines.append("Nada a mudar.")
    return plan, "\n".join(lines)


def _style_hash(data: bytes | None) -> str | None:
    return hashlib.sha256(data).hexdigest() if data is not None else None


def _style_apply_report(profile: str, message: str) -> str:
    if profile == "adwaita-yellow":
        return message + "\nAparência GTK global salva. Reabra os aplicativos ou entre novamente na sessão para carregar o tema."
    if profile == "gruvbox-dark":
        return (message + "\nGruvbox Dark aplicado em GTK, Qt/Kvantum, KDE, shell e i3 Notebook."
                "\nReabra os aplicativos; para Qt/Kvantum entre novamente na sessão SonicDE."
                "\nO cursor da sessão e o logo do Fastfetch não foram alterados.")
    if profile != "i3-notebook":
        return message
    return (message + "\nAtive o visual com Super+Shift+C na sessão i3 (barra, fundo e cursor)."
            "\nFeche e reabra os aplicativos para carregar o tema GTK/Qt/Flatpak."
            "\nEntre novamente na sessão i3 para iniciar ou atualizar os applets e as notificações.")


def style_apply(profile: str, plan: dict, selected: list[str], home: Path | None = None) -> str:
    root = home_dir(home)
    allowed = set(_style_paths(profile))
    if not selected or not set(selected) <= set(plan) <= allowed:
        raise ValueError("Selecione apenas arquivos do perfil.")
    if profile == "adwaita-yellow" and set(selected).intersection(GLOBAL_GTK_FILES):
        for rel in GLOBAL_THEME_ASSETS:
            if rel not in selected and _style_read(_style_path(root, rel)) != plan[rel][1]:
                raise ValueError("Aplique também os recursos do tema global Adwaita Yellow.")
    if profile == "i3-notebook" and NOTEBOOK_I3_CONFIG in selected:
        required = (f"{NOTEBOOK_STYLE_DIR}/{name}" for name in NOTEBOOK_STYLE_FILES)
        for rel in (*required, *NOTEBOOK_APPEARANCE, *NOTEBOOK_KDE_PATHS, NOTEBOOK_KVANTUM_SELECTOR):
            if rel not in selected and (rel not in plan or _style_read(_style_path(root, rel)) != plan[rel][1]):
                raise ValueError("Para ativar o i3 Notebook, aplique também os arquivos do perfil.")
    if profile == "i3-notebook" and set(selected).intersection(NOTEBOOK_FASTFETCH_DEFAULTS):
        if not set(NOTEBOOK_FASTFETCH_DEFAULTS) <= set(selected):
            raise ValueError("Para instalar o Fastfetch padrão, selecione o tema e o logo juntos.")
        for rel in (*NOTEBOOK_FASTFETCH_DEFAULTS, ".config/fastfetch/config.json"):
            if _style_path(root, rel).exists():
                raise ValueError("Já existe uma configuração ou logo do Fastfetch. Refazer a prévia preserva seus arquivos.")
    changes = {rel: plan[rel] for rel in dict.fromkeys(selected) if plan[rel][0] != plan[rel][1]}
    if profile == "i3-notebook" and NOTEBOOK_I3_CONFIG in changes:
        # Publish the entry point after the files it uses.
        changes[NOTEBOOK_I3_CONFIG] = changes.pop(NOTEBOOK_I3_CONFIG)
    if not changes:
        return _style_apply_report(profile, "Nada a mudar.")
    for rel, (old, _) in changes.items():
        if _style_read(_style_path(root, rel)) != old:
            raise ValueError(f"Arquivo mudou desde a prévia: {rel}")
    directory = _style_path(root, STYLE_ROOT)
    directory.mkdir(parents=True, exist_ok=True, mode=0o700)
    journal = Path(tempfile.mkdtemp(dir=directory, prefix=profile + "-"))
    manifest = {}
    for idx, (rel, (old, new)) in enumerate(changes.items()):
        if old is not None:
            _style_write(journal / str(idx), old)
        manifest[rel] = {"backup": str(idx) if old is not None else None,
                         "before": _style_hash(old), "after": _style_hash(new),
                         "mode": _style_path(root, rel).stat().st_mode & 0o777 if old is not None else 0o600}
    _style_write(journal / "manifest.json", json.dumps({"profile": profile, "files": manifest}).encode())
    try:
        for rel, (old, new) in changes.items():
            target = _style_path(root, rel)
            if _style_read(target) != old:
                raise ValueError(f"Arquivo mudou durante a aplicação: {rel}")
            _style_write(target, new, manifest[rel]["mode"])
    except (ValueError, OSError) as exc:
        try:
            style_undo(journal.name, apply=True, home=root)
        except (ValueError, OSError) as restore:
            raise RuntimeError(f"{exc}. Reversão incompleta: {restore}. Cópias: {journal.name}") from exc
        raise RuntimeError(f"{exc}. As alterações aplicadas foram revertidas. Cópias: {journal.name}") from exc
    return _style_apply_report(profile, f"Perfil aplicado. Desfazer: {journal.name}")


def style_undo(run: str, apply: bool = False, home: Path | None = None, *, only: str | None = None) -> str:
    if not re.fullmatch(r"[a-z0-9-]+-[A-Za-z0-9_]{8}", run):
        raise ValueError("Identificador de aplicação inválido.")
    root = home_dir(home)
    journal = _style_path(root, STYLE_ROOT + "/" + run)
    payload = json.loads(_style_read(_style_path(root, STYLE_ROOT + "/" + run + "/manifest.json")) or b"{}")
    profile = payload["profile"]
    allowed = set(_style_paths(profile))
    files = payload["files"]
    if not isinstance(files, dict) or not set(files) <= allowed:
        raise ValueError("Registro de personalização inválido.")
    if only is not None:
        standalone = (set(_style_paths(profile)) if profile in ("i3-compacto", "workstation-1995") else
                      {".config/starship.toml", ".config/fish/conf.d/90-darfinos.fish"} if profile == "terminal" else set())
        if only not in standalone or only not in files:
            raise ValueError("Arquivo não admite restauração isolada; revise o conjunto do tema.")
        files = {only: files[only]}
    actions = []
    for rel, item in files.items():
        target = _style_path(root, rel)
        current = _style_read(target)
        if _style_hash(current) != item["after"]:
            actions.append((rel, False, current, None))
            continue
        backup = item["backup"]
        if backup is not None and not re.fullmatch(r"[0-9]+", backup):
            raise ValueError("Nome de cópia inválido.")
        old = (_style_read(_style_path(root, (journal / backup).relative_to(root).as_posix()))
               if backup is not None else None)
        if _style_hash(old) != item["before"]:
            raise ValueError(f"Cópia de {rel} ausente ou alterada.")
        actions.append((rel, True, current, old))
    report = []
    for rel, ready, current, old in actions:
        target = _style_path(root, rel)
        if not ready or _style_read(target) != current:
            report.append(f"{rel}: mantido (mudou depois do perfil ou já foi restaurado)")
            continue
        if apply:
            if old is None:
                target.unlink()
            else:
                _style_write(target, old, files[rel].get("mode", 0o600))
        report.append(f"{rel}: {'restaurado' if apply else 'pronto para desfazer'}")
        if only is not None and not apply:
            if max(len(current or b""), len(old or b"")) <= 8192 and b"\0" not in (current or b"") + (old or b""):
                before = (current or b"").decode(errors="replace").splitlines()
                after = (old or b"").decode(errors="replace").splitlines()
                report.extend(line[:400] for line in list(difflib.unified_diff(before, after, fromfile="atual", tofile="cópia", n=2))[:100])
            else:
                report.append("Prévia do conteúdo omitida: arquivo binário ou acima de 8 KiB.")
    return "\n".join(report) or "Nada a desfazer."


def style_history(home: Path | None = None) -> list[str]:
    root = home_dir(home)
    folder = _style_path(root, STYLE_ROOT)
    if not folder.is_dir():
        return []
    runs = [p for p in folder.iterdir() if not p.is_symlink() and
            not (p / "manifest.json").is_symlink() and (p / "manifest.json").is_file()]
    return [p.name for p in sorted(runs, key=lambda p: p.stat().st_mtime, reverse=True)]


def theme_palette(image: Path) -> dict[str, str]:
    tool = shutil.which("matugen")
    if not tool:
        raise ValueError("Instale lab_matugen para gerar a paleta.")
    image = image.expanduser().resolve(strict=True)
    if not image.is_file():
        raise ValueError("Informe um arquivo de imagem.")
    with tempfile.TemporaryDirectory(prefix="darfinos-matugen-") as folder:
        config = Path(folder) / "config.toml"
        config.write_text("[config]\n[templates]\n", encoding="utf-8")
        p = subprocess.run([tool, "--config", str(config), "image", str(image), "--json", "hex",
                            "--dry-run", "--source-color-index", "0"],
                           capture_output=True, text=True, timeout=45)
    if p.returncode:
        raise RuntimeError(p.stderr.strip() or "Matugen não conseguiu ler a imagem.")
    raw = json.loads(p.stdout)["colors"]
    dark = raw.get("dark", raw)  # Matugen 4 groups modes by color name.
    colors = {}
    for key in ("primary", "secondary", "background", "on_background"):
        value = dark.get(key)
        if isinstance(value, dict):
            value = value.get("dark", value)
            if isinstance(value, dict):
                value = value.get("color") or value.get("hex")
        if isinstance(value, str) and re.fullmatch(r"#[0-9a-fA-F]{6}", value):
            colors[key] = value
    if "primary" not in colors:
        raise ValueError("Matugen não retornou uma cor de destaque válida.")
    return colors


def configure_maintenance_timer(enabled: bool, home: Path | None = None) -> str:
    """Opt-in, read-only periodic check. It never schedules upgrades or backups."""
    root = home_dir(home)
    systemctl = shutil.which("systemctl")
    if not systemctl:
        raise ValueError("systemctl indisponível.")
    unit = "darfinos-config-review"
    units = _style_path(root, ".config/systemd/user")
    timer = _style_path(root, f".config/systemd/user/{unit}.timer")
    service = _style_path(root, f".config/systemd/user/{unit}.service")
    def systemd(*args: str) -> None:
        proc = subprocess.run([systemctl, "--user", *args], capture_output=True, text=True, timeout=12)
        if proc.returncode:
            raise RuntimeError(proc.stderr.strip() or "Falha no systemd do usuário.")
    if not enabled:
        if not timer.exists():
            return "Timer do DarfinOS não está instalado."
        if not (_style_read(timer) or b"").startswith(b"# Managed by DarfinOS\n"):
            raise ValueError("Timer existente não pertence ao DarfinOS.")
        systemd("disable", "--now", unit + ".timer")
        return "Timer do DarfinOS desativado."
    python = str(Path(sys.executable).resolve())
    script = str(Path(__file__).resolve())
    # systemd tokenization is not shell syntax; escape quoting and specifiers.
    def quote(value: str) -> str:
        if any(ch in value for ch in "\n\r"):
            raise ValueError("Caminho do Control Center inválido para o timer.")
        return '"' + value.replace("\\", "\\\\").replace('"', '\\"').replace("%", "%%").replace("$", "$$") + '"'
    content = {
        service: ("# Managed by DarfinOS\n[Unit]\nDescription=DarfinOS read-only configuration review\n"
                  "[Service]\nType=oneshot\n"
                  f"ExecStart={quote(python)} {quote(script)} maintenance-notify\n").encode(),
        timer: ("# Managed by DarfinOS\n[Unit]\nDescription=Weekly DarfinOS configuration review\n"
                "[Timer]\nOnCalendar=weekly\nPersistent=true\n"
                f"Unit={unit}.service\n[Install]\nWantedBy=timers.target\n").encode(),
    }
    for path, data in content.items():
        previous = _style_read(path)
        if previous is not None and not previous.startswith(b"# Managed by DarfinOS\n"):
            raise ValueError(f"Arquivo externo existente: {path.name}")
    units.mkdir(parents=True, exist_ok=True)
    for path, data in content.items():
        if _style_read(path) != data:
            _style_write(path, data)
    systemd("daemon-reload")
    systemd("enable", "--now", unit + ".timer")
    return "Timer semanal ativado. Ele só verifica pendências e avisa."


def maintenance_notify() -> None:
    pending = maintenance_status()["config_review"]["pending"]
    if pending is None:
        print("Não foi possível consultar pendências. Verifique se pacman-contrib está instalado.")
    elif pending:
        message = f"{len(pending)} arquivos .pacnew/.pacsave ou .pacorig para revisar com Arch-Update."
        print(message)
        if shutil.which("notify-send"):
            subprocess.run(["notify-send", "DarfinOS · revisão de configuração", message],
                           check=False, timeout=8)
    else:
        print("Nenhum arquivo de configuração pendente.")


# Auditoria de uso: somente leitura. Nenhuma função aqui remove pacotes.
AUDIT_CRITICAL = frozenset({
    "base", "base-devel", "bash", "glibc", "gcc", "linux", "linux-headers", "linux-lts",
    "linux-zen", "grub", "systemd", "pacman", "sudo", "networkmanager", "openssh",
    "coreutils", "filesystem", "findutils", "grep", "sed", "gawk", "perl", "python",
    "xz", "zlib", "openssl", "ca-certificates", "pacman-contrib", "reflector",
    "linux-firmware", "intel-ucode", "amd-ucode", "efibootmgr", "plymouth",
    "mesa", "libva-intel-driver", "vulkan-intel", "vulkan-radeon",
    "pipewire", "pipewire-alsa", "pipewire-pulse", "wireplumber",
    "gst-plugin-pipewire", "alsa-lib", "alsa-plugins",
})


def _audit_lines(argv: list[str], timeout: int = 8, user: bool = False) -> list[str] | None:
    if not shutil.which(argv[0]):
        return None
    try:
        result = subprocess.run(argv, capture_output=True, text=True, timeout=timeout,
                                check=False, env={**os.environ, "LC_ALL": "C"})
    except (OSError, subprocess.TimeoutExpired):
        return None
    return result.stdout.splitlines() if result.returncode == 0 else None


def _audit_evidence(home: Path) -> dict[str, list[str]]:
    running = _audit_lines(["ps", "-eo", "comm="], timeout=5) or []
    units = (_audit_lines(["systemctl", "list-unit-files", "--state=enabled",
                           "--no-legend", "--plain"], timeout=8) or [])
    user_units = (_audit_lines(["systemctl", "--user", "list-unit-files", "--state=enabled",
                                "--no-legend", "--plain"], timeout=8) or [])
    autostart = []
    for folder in (home / ".config/autostart", Path("/etc/xdg/autostart")):
        if folder.is_dir():
            autostart += [p.stem for p in folder.glob("*.desktop") if not p.is_symlink()]
    normalize = lambda value: re.sub(r"[^a-z0-9]", "", value.casefold())
    unit_names = [line.split()[0].split("@")[0].split(".")[0]
                  for line in units + user_units if line.strip()]
    history = set()
    for path in (home / ".local/share/fish/fish_history", home / ".bash_history",
                 home / ".zsh_history", home / ".local/share/recently-used.xbel"):
        if not path.is_file() or path.is_symlink() or path.stat().st_size > 2_000_000:
            continue
        try:
            text = path.read_text(encoding="utf-8", errors="replace")
        except OSError:
            continue
        for token in re.findall(r"[A-Za-z0-9_.-]{3,}", text):
            history.add(normalize(token))
    return {
        "running": sorted({normalize(name) for name in running if name.strip()}),
        "enabled_units": sorted({normalize(name) for name in unit_names if name}),
        "autostart": sorted({normalize(name) for name in autostart}),
        "history": sorted(history),
    }


def project_packages(source: Path | None = None) -> set[str]:
    """Pacotes literais que o instalador DarfinOS sabe gerenciar."""
    script = source or Path(__file__).resolve().parent / "DarfinOSInstallScript.sh"
    if not script.is_file():
        return set()
    try:
        text = script.read_text(encoding="utf-8")
    except OSError:
        return set()
    found = set()
    calls = re.findall(r"\binstall_pkgs\s+((?:[^\n]*\\\n)*[^\n#]+)", text)
    calls += re.findall(r"\brequired=\(([^)]*)\)", text)
    for call in calls:
        clean = call.replace("\\\n", " ")
        try:
            tokens = shlex.split(clean)
        except ValueError:
            tokens = clean.split()
        for token in tokens:
            if re.fullmatch(r"[A-Za-z0-9_.+@-]+", token):
                found.add(token.casefold())
    return found


def usage_audit(home: Path | None = None, manifest: dict | None = None) -> dict:
    """Relatório somente leitura: o que está instalado e o que parece sem uso.

    "Sem uso" é heurística (processos, serviços habilitados, autostart e, se
    fornecido, o manifesto do projeto). Nunca autoriza remoção automática.
    """
    root = home_dir(home)
    pacman = shutil.which("pacman")
    native = _audit_lines(["pacman", "-Qq"], timeout=8) if pacman else None
    explicit = _audit_lines(["pacman", "-Qqe"], timeout=8) if pacman else None
    orphans = _audit_lines(["pacman", "-Qqdt"], timeout=8) if pacman else None
    foreign = _audit_lines(["pacman", "-Qqm"], timeout=8) if pacman else None
    flatpak = _audit_lines(["flatpak", "list", "--app", "--columns=application"], timeout=10)

    required_by: dict[str, list[str]] = {}
    info = _audit_lines(["pacman", "-Qi"], timeout=15) if pacman else None
    if info:
        for block in "\n".join(info).split("\n\n"):
            name = re.search(r"(?m)^Name\s*:\s*(\S+)", block)
            needed = re.search(r"(?m)^Required By\s*:\s*(.*)$", block)
            if name:
                value = needed[1].strip() if needed else ""
                required_by[name[1]] = value.split() if value and value != "None" else []

    evidence = _audit_evidence(root)
    project = project_packages()
    manifest_packages: set[str] = set()
    if isinstance(manifest, dict):
        for step in manifest.get("steps", []):
            if not isinstance(step, dict):
                continue
            for package in step.get("packages", []):
                if isinstance(package, dict) and isinstance(package.get("name"), str):
                    manifest_packages.add(package["name"].casefold())

    signals = set().union(*(set(values) for values in evidence.values())) if evidence else set()

    def reason(name: str) -> list[str]:
        token = re.sub(r"[^a-z0-9]", "", name.casefold())
        found = []
        for kind, values in evidence.items():
            if token in values:
                found.append(kind)
        if name.casefold() in project or token in project:
            found.append("projeto")
        if name.casefold() in manifest_packages or token in manifest_packages:
            found.append("manifest")
        if name in AUDIT_CRITICAL:
            found.append("critico")
        if name.endswith(("-keyring", "-mirrorlist")) or "mirrorlist" in name:
            found.append("repositorio")
        if name.endswith(("-meta", "-firmware")) or "firmware" in name:
            found.append("sistema")
        if required_by.get(name):
            found.append("requerido")
        return found

    candidates = [{"package": name, "evidence": reason(name), "required_by": required_by.get(name, [])}
                  for name in (explicit or []) if not reason(name)]
    orphans = orphans or []
    suggestions = []
    if orphans:
        suggestions.append("sudo pacman -Rns " + " ".join(orphans[:40]) +
                           (" ..." if len(orphans) > 40 else ""))
    for item in candidates[:15]:
        suggestions.append(f"sudo pacman -R {item['package']}  # revise antes")

    return {
        "read_only": True,
        "tools": {"pacman": bool(pacman), "flatpak": bool(shutil.which("flatpak")),
                  "systemctl": bool(shutil.which("systemctl"))},
        "counts": {
            "native": len(native) if native is not None else None,
            "explicit": len(explicit) if explicit is not None else None,
            "dependencies": (len(native) - len(explicit)) if native is not None and explicit is not None else None,
            "orphan_dependencies": len(orphans) if pacman else None,
            "foreign_aur": len(foreign) if foreign is not None else None,
            "flatpak_apps": len(flatpak) if flatpak is not None else None,
        },
        "orphan_dependencies": orphans,
        "foreign_aur": foreign or [],
        "flatpak_apps": flatpak or [],
        "unused_candidates": candidates,
        "evidence": evidence,
        "suggestions": suggestions,
        "note": ("Nenhum comando foi executado. 'Sem evidência' é heurística: "
                 "um pacote pode ser necessário para outro app, um script ou um dispositivo."),
    }


def usage_report(audit: dict) -> str:
    lines = ["DarfinOS · auditoria de uso (somente leitura, sem sudo)", ""]
    for key, value in audit["counts"].items():
        lines.append(f"  {key}: {'indisponível' if value is None else value}")
    lines += ["", f"Órfãos (pacman -Qdt): {len(audit['orphan_dependencies'])}",
              *("  " + name for name in audit["orphan_dependencies"][:40]),
              "", f"Candidatos sem evidência de uso: {len(audit['unused_candidates'])}"]
    for item in audit["unused_candidates"][:40]:
        required = (" requerido por: " + ", ".join(item["required_by"][:3])) if item["required_by"] else ""
        lines.append(f"  {item['package']}{required}")
    lines += ["", "AUR/foreign: " + str(len(audit["foreign_aur"])),
              "Flatpak: " + str(len(audit["flatpak_apps"])),
              "", "Comandos sugeridos (NÃO executados):",
              *("  " + item for item in audit["suggestions"]),
              "", audit["note"]]
    return "\n".join(lines)


def xfce_look(apply: bool = False) -> str:
    query = shutil.which("xfconf-query")
    if not query:
        raise ValueError("Instale lab_desktop_config para usar Xfconf.")
    if not os.environ.get("DISPLAY") or "xfce" not in os.environ.get("XDG_CURRENT_DESKTOP", "").lower():
        raise ValueError("Abra esta opção dentro de uma sessão Xfce.")
    props = [
        ("xsettings", "/Net/ThemeName", "Chicago95"),
        ("xsettings", "/Net/IconThemeName", "Chicago95"),
        ("xsettings", "/Gtk/CursorThemeName", "Chicago95_Standard_Cursors"),
        ("xfwm4", "/general/theme", "Chicago95"),
    ]
    paths = [".themes/Chicago95/index.theme", ".icons/Chicago95/index.theme",
             ".icons/Chicago95_Standard_Cursors/index.theme"]
    if not all((Path.home() / path).is_file() for path in paths):
        raise ValueError("Instale lab_chicago95 antes de aplicar o tema.")
    lines = []
    planned = []
    for channel, prop, value in props:
        command = [query, "--channel", channel, "--property", prop]
        old = subprocess.run(command, capture_output=True, text=True, timeout=8,
                             env={**os.environ, "LC_ALL": "C"})
        if old.returncode and "does not exist" not in old.stderr:
            raise RuntimeError(old.stderr.strip() or "Não foi possível consultar a sessão Xfce.")
        previous = old.stdout.strip() if not old.returncode else None
        lines.append(f"{channel}/{prop}: {previous or '(padrão)'} → {value}")
        if previous != value:
            planned.append((command, previous, value))
    if apply:
        applied = []
        try:
            for command, previous, value in planned:
                extra = [] if previous is not None else ["--create", "--type", "string"]
                changed = subprocess.run(command + extra + ["--set", value], capture_output=True,
                                         text=True, timeout=8)
                if changed.returncode:
                    raise RuntimeError(changed.stderr.strip() or f"Falha ao ajustar {command[-1]}.")
                applied.append((command, previous))
        except (RuntimeError, OSError, subprocess.TimeoutExpired) as error:
            for command, previous in reversed(applied):
                options = ["--reset"] if previous is None else ["--set", previous]
                reverted = subprocess.run(command + options, capture_output=True, text=True, timeout=8)
                if reverted.returncode:
                    raise RuntimeError(f"{error}. Não foi possível reverter {command[-1]}.") from error
            raise
    return "\n".join(lines)


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="DarfinOS Control Center · sem sudo")
    sub = parser.add_subparsers(dest="action", required=True)
    status = sub.add_parser("status", help="Estado do sistema (somente leitura)")
    status.add_argument("--json", action="store_true")
    usage = sub.add_parser("usage", help="Auditoria de uso de pacman/AUR/Flatpak (não remove nada)")
    usage.add_argument("--json", action="store_true")
    usage.add_argument("--manifest", type=Path,
                       help="JSON do TUI (--manifest) para marcar pacotes usados pelo projeto")
    maintenance = sub.add_parser("maintenance", help="Verificar Topgrade/Arch-Update sem executar")
    maintenance.add_argument("--json", action="store_true")
    exp = sub.add_parser("profile-export", help="Exportar perfil para JSON")
    exp.add_argument("name")
    exp.add_argument("path", type=Path)
    imp = sub.add_parser("profile-import", help="Importar perfil com execução automática desativada")
    imp.add_argument("path", type=Path)
    imp.add_argument("name")
    imp.add_argument("--replace", action="store_true")
    diff = sub.add_parser("profile-diff", help="Comparar etapas entre dois perfis")
    diff.add_argument("base")
    diff.add_argument("target")
    backup = sub.add_parser("backup", help="Criar arquivo ZIP com configurações permitidas")
    backup.add_argument("path", type=Path)
    restore = sub.add_parser("restore", help="Inspecionar backup; restaurar apenas com --apply")
    restore.add_argument("path", type=Path)
    restore.add_argument("--apply", action="store_true")
    restore.add_argument("--overwrite", action="store_true")
    sub.add_parser("styles", help="Listar perfis de personalização")
    style = sub.add_parser("style", help="Prévia ou aplicação seletiva de perfil")
    style.add_argument("name", choices=STYLE_PROFILES)
    style.add_argument("--accent", default=DEFAULT_ACCENT)
    style.add_argument("--apply", action="store_true")
    selection = style.add_mutually_exclusive_group()
    selection.add_argument("--file", action="append", default=[], help="Arquivo relativo ao HOME; pode repetir")
    selection.add_argument("--all-files", action="store_true", help="Selecionar todos os arquivos deste perfil")
    sub.add_parser("style-history", help="Listar aplicações que podem ser desfeitas")
    undo = sub.add_parser("style-undo", help="Prévia ou desfazer alterações de uma aplicação")
    undo.add_argument("run")
    undo.add_argument("--apply", action="store_true")
    palette = sub.add_parser("palette", help="Gerar uma prévia de paleta sem mudar o tema")
    palette.add_argument("image", type=Path)
    timer = sub.add_parser("maintenance-timer", help="Ativar ou desativar a revisão semanal de configuração")
    timer.add_argument("mode", choices=("enable", "disable"))
    sub.add_parser("maintenance-notify", help="Checar pendências e avisar, sem aplicar mudanças")
    xfce = sub.add_parser("xfce-look", help="Prévia ou ativação pontual do Chicago95 no Xfce")
    xfce.add_argument("--apply", action="store_true")
    args = parser.parse_args(argv)
    try:
        if args.action == "maintenance-timer":
            print(configure_maintenance_timer(args.mode == "enable"))
        elif args.action == "maintenance-notify":
            maintenance_notify()
        elif args.action == "xfce-look":
            print(xfce_look(args.apply))
        elif args.action == "styles":
            for name, description in STYLE_PROFILES.items():
                print(f"{name}: {description}")
        elif args.action == "style":
            plan, preview = style_preview(args.name, args.accent)
            if args.apply:
                print(style_apply(args.name, plan, list(plan) if args.all_files else args.file))
            else:
                print(preview)
        elif args.action == "style-history":
            print("\n".join(style_history()) or "Sem aplicações.")
        elif args.action == "style-undo":
            print(style_undo(args.run, args.apply))
        elif args.action == "palette":
            print(json.dumps(theme_palette(args.image), indent=2))
        elif args.action == "status":
            result = system_status()
            if args.json:
                print(json.dumps(result, ensure_ascii=False, indent=2))
            else:
                print("DarfinOS · Diagnóstico local (somente leitura)")
                for key, value in result.items():
                    print(f"  {key}: {value}")
        elif args.action == "usage":
            manifest = None
            if args.manifest:
                manifest = json.loads(args.manifest.read_text(encoding="utf-8"))
                if not isinstance(manifest, dict):
                    raise ValueError("Manifesto inválido")
            result = usage_audit(manifest=manifest)
            print(json.dumps(result, ensure_ascii=False, indent=2) if args.json else usage_report(result))
        elif args.action == "maintenance":
            result = maintenance_status()
            # Snapshot probing is opt-in via this report, not the health/timer path.
            result["snapshots"] = snapshot_status()
            if args.json:
                print(json.dumps(result, ensure_ascii=False, indent=2))
            else:
                print("DarfinOS · Ferramentas de manutenção (somente leitura)")
                for key, value in result.items():
                    print(f"  {key}: {value}")
        elif args.action == "profile-export":
            export_profile(args.name, args.path)
            print(f"Perfil exportado para {args.path}")
        elif args.action == "profile-import":
            import_profile(args.path, args.name, replace=args.replace)
            print(f"Perfil {args.name} importado com yes=false")
        elif args.action == "profile-diff":
            print(json.dumps(diff_profiles(args.base, args.target), indent=2))
        elif args.action == "backup":
            result = create_backup(args.path)
            print(f"Backup criado: {args.path} ({len(result['files'])} arquivos)")
            print("Atenção: o ZIP pode conter dados privados de configurações. Não o compartilhe.")
        elif args.action == "restore":
            result = restore_backup(args.path, apply=args.apply, overwrite=args.overwrite)
            for item in result:
                print(f"{item['path']}: {'existente' if item['exists'] else 'novo'}"
                      f"{' · idêntico' if item['identical'] else ''}")
            print("Restauração aplicada." if args.apply else
                  "Apenas prévia. Para aplicar, use --apply; sobrescrever exige --overwrite.")
        return 0
    except (OSError, ValueError, KeyError, TypeError, zipfile.BadZipFile, RuntimeError, subprocess.TimeoutExpired) as exc:
        print(f"DarfinOS: {exc}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
