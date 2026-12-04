#!/usr/bin/env bash
# Headless X11 test. Run only in a disposable environment with the profile packages.
set -eEuo pipefail
trap 'printf "Falha no smoke X11, linha %s: %s\n" "$LINENO" "$BASH_COMMAND" >&2' ERR
if [[ "${1:-}" != "--dbus" ]]; then
  exec dbus-run-session -- bash "$0" --dbus
fi
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
export HOME="$tmp/home" XDG_RUNTIME_DIR="$tmp/run"
export XDG_CONFIG_HOME="$HOME/.config" XDG_DATA_HOME="$HOME/.local/share"
export XDG_CURRENT_DESKTOP=i3 TERMINAL=xterm
unset BROWSER
export NO_AT_BRIDGE=1
# Exercise the real controls with a simulated backend. Never change host audio.
mkdir -p "$tmp/bin"
export PATH="$tmp/bin:$PATH" DARFINOS_TEST_AUDIO="$tmp"
printf '0.55\n' > "$tmp/sink"
printf '0.35\n' > "$tmp/source"
cat > "$tmp/bin/wpctl" <<'AUDIO'
#!/bin/sh
case " $* " in
  *" @DEFAULT_AUDIO_SINK@ "*) device=sink ;;
  *" @DEFAULT_AUDIO_SOURCE@ "*) device=source ;;
  *) exit 1 ;;
esac
state="$DARFINOS_TEST_AUDIO/$device"
case "$1" in
  get-volume)
    printf 'Volume: %s' "$(cat "$state")"
    if [ -e "$state.mute" ]; then printf ' [MUTED]'; fi
    printf '\n' ;;
  set-volume)
    for level do :; done
    awk -v level="$level" -v current="$(cat "$state")" 'BEGIN {
      value = level / 100
      if (level ~ /[+]$/) value = current + value
      if (level ~ /-$/) value = current - value
      printf "%.2f\n", value < 0 ? 0 : (value > 1 ? 1 : value)
    }' > "$state" ;;
  set-mute) if [ -e "$state.mute" ]; then rm "$state.mute"; else touch "$state.mute"; fi ;;
  *) exit 1 ;;
esac
AUDIO
printf '60\n' > "$tmp/backlight"
cat > "$tmp/bin/brightnessctl" <<'BACKLIGHT'
#!/bin/sh
state="$DARFINOS_TEST_AUDIO/backlight"
case "$*" in
  '--class=backlight --machine-readable info')
    level=$(cat "$state")
    printf 'intel_backlight,backlight,%s,%s%%,100\n' "$level" "$level" ;;
  '--class=backlight --min-value=1 set 5%+') value=$(($(cat "$state") + 5)) ;;
  '--class=backlight --min-value=1 set 5%-') value=$(($(cat "$state") - 5)) ;;
  '--class=backlight --min-value=1 set '*) value=${4%%%} ;;
  *) exit 1 ;;
esac
if [ -n "${value:-}" ]; then printf '%s\n' "$value" > "$state"; fi
BACKLIGHT
chmod +x "$tmp/bin/brightnessctl"
# No Bluetooth adapter or real power changes are needed for the smoke test.
cat > "$tmp/bin/systemctl" <<'SYSTEMCTL'
#!/bin/sh
case "$*" in
  'is-active bluetooth.service')
    if [ -f "$DARFINOS_TEST_AUDIO/bt-enabled" ]; then echo active; else echo inactive; exit 3; fi ;;
  'start bluetooth.service') touch "$DARFINOS_TEST_AUDIO/bt-enabled" ;;
  reboot|poweroff|suspend) printf '%s\n' "$1" > "$DARFINOS_TEST_AUDIO/power-event" ;;
  *) exit 1 ;;
esac
SYSTEMCTL
cat > "$tmp/bin/bluetoothctl" <<'BLUEZ'
#!/bin/sh
[ "$1" = show ] || exit 1
printf 'Controller TEST\n\tPowered: no\n'
BLUEZ
chmod +x "$tmp/bin/systemctl" "$tmp/bin/bluetoothctl"
chmod +x "$tmp/bin/wpctl"
mkdir -m 700 "$HOME" "$XDG_RUNTIME_DIR"
test_cursor="$XDG_DATA_HOME/icons/Bibata-NotebookTest"
mkdir -p "$XDG_CONFIG_HOME" "$test_cursor/cursors"
cp /usr/share/icons/Adwaita/cursors/left_ptr "$test_cursor/cursors/left_ptr"
ln -s left_ptr "$test_cursor/cursors/default"
printf '[Icon Theme]\nName=Notebook cursor fixture\nInherits=Adwaita\n' > "$test_cursor/index.theme"
printf "[Mouse]\ncursorTheme=Bibata-NotebookTest\ncursorSize=32\n" >"$XDG_CONFIG_HOME/kcminputrc"
x_pid= i3_pid= status_pid= mpris_pid= tray_steam_pid= tray_connect_pid=
cleanup() {
  local status=$?
  if (( status )); then
    printf 'Diagnóstico final X11 (DISPLAY=%s)\n' "${DISPLAY:-não definido}" >&2
    if [[ -n "${DISPLAY:-}" ]]; then
      timeout 2 xrandr --current >&2 || :
      timeout 2 i3-msg -t get_workspaces >&2 || :
      timeout 2 xdotool search --name '^darfinos-notebook-bar "$tmp/xvfb.log" "$tmp/polybar.log" "$tmp/dolphin.log" "$tmp"/gtk-*.log "$tmp"/qt-*.log >&2 || :
    if [[ -f "$tmp/widgets.hist" ]]; then sort -nr "$tmp/widgets.hist" | head -20 >&2 || :; fi
  fi
  [[ -z "$tray_steam_pid" ]] || kill "$tray_steam_pid" 2>/dev/null || :
  [[ -z "$tray_connect_pid" ]] || kill "$tray_connect_pid" 2>/dev/null || :
  [[ -z "$mpris_pid" ]] || kill "$mpris_pid" 2>/dev/null || :
  [[ -z "$status_pid" ]] || kill "$status_pid" 2>/dev/null || :
  [[ -z "$i3_pid" ]] || kill "$i3_pid" 2>/dev/null || :
  [[ -z "$x_pid" ]] || kill "$x_pid" 2>/dev/null || :
  wait || :
  rm -rf "$tmp"
}
trap cleanup EXIT
await_result() {
  for ((i = 0; i < 50; i++)); do
    if "$@"; then return 0; fi
    sleep 0.1
  done
  printf 'Timed out: %s\n' "$*" >&2
  return 1
}

# Bounded readiness checks have their own explicit deadline. Keep the exact
# geometry and pixel assertions; a missing sample is never treated as a match.
await_x11() {
  local label=$1
  shift
  local deadline=$((SECONDS + 15))
  while (( SECONDS < deadline )); do
    if "$@"; then return 0; fi
    sleep 0.1
  done
  printf 'X11 timeout: %s (%s)\n' "$label" "$*" >&2
  printf 'X11 timeout: %s (%s)\n' "$label" "$*" >> "$tmp/x11-condition"
  return 1
}
x11_ready() {
  kill -0 "$x_pid" 2>/dev/null &&
    timeout 2 xrandr --current >/dev/null 2>&1
}
cursor_sample() {
  local sample
  if ! sample=$(timeout 2 python tests/i3_notebook_mouse_fixture.py cursor 2>"$tmp/cursor-probe.log"); then
    return 1
  fi
  [[ "$sample" =~ ^[1-9][0-9]*x[1-9][0-9]*\+[0-9]+\+[0-9]+[[:space:]][a-f0-9]{64}$ ]] || return 1
  printf '%s\n' "$sample"
}
capture_cursor() {
  local sample
  sample=$(cursor_sample) || return 1
  printf '%s\n' "$sample" > "$tmp/cursor-sample"
}

python scripts/papirus_yellow.py
grep -Fx 'Theme=Papirus-Yellow' "$XDG_CONFIG_HOME/kdeglobals"
grep -Fx 'Theme=Papirus-Yellow' "$HOME/.trinity/share/config/kdeglobals"
python darfinos_control.py style i3-notebook --apply --all-files
profile="$XDG_CONFIG_HOME/darfinos/i3-notebook"
i3 -C -c "$XDG_CONFIG_HOME/i3/config"
rofi -no-config -rasi-validate "$profile/rofi.rasi"

Xvfb -displayfd 3 -screen 0 1280x720x24 -nolisten tcp 3>"$tmp/display" >"$tmp/xvfb.log" 2>&1 &
x_pid=$!
await_x11 "Xvfb displayfd" test -s "$tmp/display"
export DISPLAY=":$(cat "$tmp/display")"
await_x11 "Xvfb conectado e RandR disponível" x11_ready
i3 -c "$XDG_CONFIG_HOME/i3/config" >"$tmp/i3.log" 2>&1 &
i3_pid=$!
wm_ready() { kill -0 "$i3_pid" 2>/dev/null && timeout 2 i3-msg -t get_workspaces >/dev/null 2>&1; }
await_x11 "i3 IPC disponível" wm_ready
xrandr --current | grep -F '1280x720'
bar_mapped() { timeout 2 xdotool search --onlyvisible --name '^darfinos-notebook-bar
bar_hidden() { ! bar_mapped; }
await_x11 "Polybar mapeada" bar_mapped
bar_window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar
bar_pid=$(xdotool getwindowpid "$bar_window")
xwininfo -id "$bar_window" > "$tmp/bar-geometry"
grep -Eq 'Absolute upper-left Y:[[:space:]]+0$' "$tmp/bar-geometry"
grep -Eq 'Width:[[:space:]]+1280$' "$tmp/bar-geometry"
grep -Eq 'Height:[[:space:]]+28$' "$tmp/bar-geometry"
xprop -id "$bar_window" _NET_WM_WINDOW_TYPE | grep -Fq _NET_WM_WINDOW_TYPE_DOCK
[[ "$(i3-msg -t get_bar_config notebook | python -c 'import json, sys; print(json.load(sys.stdin)["mode"])')" == invisible ]]
cursor_loaded() { xrdb -query | grep -q 'Xcursor.theme:.*Bibata-NotebookTest'; }
await_x11 "Xresources do cursor" cursor_loaded
xsettings_ready() { timeout 2 dump_xsettings 2>/dev/null | grep -Fq 'Gtk/CursorThemeName "Bibata-NotebookTest"'; }
await_x11 "XSETTINGS do cursor" xsettings_ready

# Test both GTK versions installed by the runner and the same Qt style
# through two different Qt ABIs. The tests share the real Notebook environment.
dump_xsettings | grep -F 'Net/ThemeName "DarfinOS-Notebook"'
dump_xsettings | grep -F 'Net/IconThemeName "Papirus-Yellow"'
dump_xsettings | grep -F 'Gtk/FontName "OpenMono 10"'
dump_xsettings | grep -F 'Gtk/ApplicationPreferDarkTheme 1'
dump_xsettings | grep -F 'Gtk/CursorThemeName "Bibata-NotebookTest"'
dump_xsettings | grep -F 'Gtk/CursorThemeSize 32'
sh "$profile/session.sh" themed sh -c '
  test "$XCURSOR_THEME" = Bibata-NotebookTest &&
  test "$XCURSOR_SIZE" = 32 &&
  case "$XCURSOR_PATH" in "$XDG_DATA_HOME/icons:"*) true ;; *) false ;; esac
'
for gtk in 3 4; do
  timeout 20 sh "$profile/session.sh" themed python - "$gtk" <<'GTK_THEME'
import gi
import sys
major = int(sys.argv[1])
gi.require_version("Gtk", f"{major}.0")
gi.require_version("Gdk", f"{major}.0")
from gi.repository import Gdk, Gtk
Gtk.init() if major == 4 else Gtk.init([])
window = Gtk.Window()
assert Gtk.Settings.get_default().get_property("gtk-theme-name") == "DarfinOS-Notebook"
settings = Gtk.Settings.get_default()
assert settings.get_property("gtk-icon-theme-name") == "Papirus-Yellow"
assert settings.get_property("gtk-font-name") == "OpenMono 10", settings.get_property("gtk-font-name")
assert settings.get_property("gtk-cursor-theme-name") == "Bibata-NotebookTest"
assert settings.get_property("gtk-cursor-theme-size") == 32
font = window.get_pango_context().get_font_description()
assert font.get_family() == "OpenMono", font.to_string()
if major == 4:
    icons = Gtk.IconTheme.get_for_display(Gdk.Display.get_default())
    path = icons.lookup_icon("folder", None, 48, 1, Gtk.TextDirection.NONE,
                             Gtk.IconLookupFlags(0)).get_file().get_path()
else:
    icons = Gtk.IconTheme.get_default()
    path = icons.lookup_icon("folder", 48, Gtk.IconLookupFlags(0)).get_filename()
from pathlib import Path
assert Path(path).resolve().name == "folder-yellow.svg", path
if major == 3:
    valid, color = window.get_style_context().lookup_color("theme_selected_bg_color")
    assert valid and tuple(round(component * 255) for component in (color.red, color.green, color.blue)) == (255, 203, 46)
window.destroy()
GTK_THEME
done
for qt in 5 6; do
  timeout 20 sh "$profile/session.sh" themed python - "$qt" <<'QT_THEME'
import importlib
import sys
qt = importlib.import_module(f"PyQt{sys.argv[1]}.QtWidgets")
gui = importlib.import_module(f"PyQt{sys.argv[1]}.QtGui")
app = qt.QApplication(["notebook-theme-probe"])
window = qt.QWidget()
assert app.font().family() == "OpenMono", app.font().toString()
assert app.font().pointSize() == 10, app.font().toString()
assert gui.QIcon.themeName() == "Papirus-Yellow", gui.QIcon.themeName()
assert not gui.QIcon.fromTheme("folder").isNull()
assert app.style().objectName().lower() == "kvantum", app.style().objectName()
palette = app.palette()
assert palette.highlight().color().name() == "#ffcb2e", palette.highlight().color().name()
assert palette.window().color().name() == "#20242b", palette.window().color().name()
QT_THEME
done

# Compare the cursor's actual XFixes pixels in every toolkit, including libadwaita.
xdotool mousemove 640 716
await_x11 "amostra XFixes inicial" capture_cursor
toolkit_cursor=$(cat "$tmp/cursor-sample")
toolkit_cursor_matches() {
  local cursor_x cursor_y actual
  read -r cursor_x cursor_y < <(xwininfo -id "$1" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {print x+w-12, y+h-12}')
  xdotool mousemove "$cursor_x" "$cursor_y"
  actual=$(cursor_sample) || return 1
  [[ "$actual" == "$toolkit_cursor" ]] || {
    printf 'Cursor em %s: %s (esperado %s)\n' "$2" "$actual" "$toolkit_cursor" >&2
    return 1
  }
}

# Use the actual preview-like widgets, not only a symbolic named color.
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then mkdir -p "$DARFINOS_PREVIEW_DIR"; fi
for gtk in 3 4 adw; do
  sh "$profile/session.sh" themed python tests/i3_notebook_theme_fixture.py "$gtk" >"$tmp/gtk-$gtk.log" 2>&1 &
  status_pid=$!
  gtk_title="Notebook GTK$gtk swatches"
  if [[ "$gtk" == adw ]]; then gtk_title="Notebook Adw swatches"; fi
  gtk_visible() { xdotool search --onlyvisible --name "^$gtk_title$" >/dev/null 2>&1; }
  await_result gtk_visible
  gtk_window=$(xdotool search --onlyvisible --name "^$gtk_title$")
  gold_visible() {
    magick import -window "$1" -depth 8 -format %c histogram:info:- >"$tmp/widgets.hist"
    python tests/i3_notebook_color_fixture.py "$tmp/widgets.hist" "$2" 100
  }
  await_result gold_visible "$gtk_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$gtk_window" "$gtk_title"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$gtk_window" "$DARFINOS_PREVIEW_DIR/gtk-$gtk-gold.png"
  fi
  if grep -F 'Theme parsing error' "$tmp/gtk-$gtk.log"; then exit 1; fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Qt uses the real selection/progress/slider drawing, font and folder icon too.
for qt in 5 6; do
  sh "$profile/session.sh" themed python tests/i3_notebook_qt_fixture.py "$qt" >"$tmp/qt-$qt.log" 2>&1 &
  status_pid=$!
  qt_visible() { xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$" >/dev/null 2>&1; }
  await_result qt_visible
  qt_window=$(xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$")
  await_result gold_visible "$qt_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$qt_window" "Qt$qt"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$qt_window" "$DARFINOS_PREVIEW_DIR/qt-$qt-gold.png"
  fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Reproduce the inherited blue KDE palette without changing it on disk.
cat >"$XDG_CONFIG_HOME/kdeglobals" <<'KDE_BLUE'
[Colors:Selection]
BackgroundNormal=23,99,190
[Colors:View]
BackgroundNormal=31,45,72
KDE_BLUE
cat >"$XDG_CONFIG_HOME/dolphinrc" <<'DOLPHIN_BLUE'
[UiSettings]
ColorScheme=BreezeDark
DOLPHIN_BLUE
[[ "$(sh "$profile/session.sh" themed kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 255,203,46 ]]
touch "$HOME/selected-item.txt"
sh "$profile/session.sh" dolphin --select "$HOME/selected-item.txt" >"$tmp/dolphin.log" 2>&1 &
status_pid=$!
dolphin_visible() { xdotool search --onlyvisible --class '^dolphin$' >/dev/null 2>&1; }
await_result dolphin_visible
dolphin_window=$(xdotool search --onlyvisible --class '^dolphin$' | head -1)
await_result gold_visible "$dolphin_window" 160
[[ "$(kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 23,99,190 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window "$dolphin_window" "$DARFINOS_PREVIEW_DIR/dolphin-gold.png"
fi
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Default wallpaper is applied at login, before any user image is selected.
wallpaper_loaded() { xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'; }
await_result wallpaper_loaded
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  mkdir -p "$DARFINOS_PREVIEW_DIR"
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-720p.png"
fi

# Check the actual Polybar payload, including loaded i3, fonts and launchers.
status_ready() {
  grep -Fq 'session.sh" shortcuts' "$tmp/polybar.log" && grep -Fq 'Área de trab' "$tmp/polybar.log" &&
    grep -Fq '󰕾 55%' "$tmp/polybar.log" && grep -Fq '󰍬 35%' "$tmp/polybar.log"
}
polybar -l info -s -c "$profile/polybar.ini" notebook >"$tmp/polybar.log" 2>&1 &
status_pid=$!
await_result status_ready
for action in apps window-list shortcuts wallpaper; do
  grep -Fq "session.sh\" $action:" "$tmp/polybar.log"
done
for font in 'OpenMono Nerd' PowerlineSymbols; do
  grep -F "Loaded font" "$tmp/i3.log" | grep -Fq "$font"
done
if grep -Eq 'Ignoring unmatched character|Unrecognized tag|Unclosed action' "$tmp/i3.log"; then
  cat "$tmp/i3.log" >&2
  exit 1
fi
! grep -Fq 'media play-pause' "$tmp/polybar.log"
printf 'Playing' > "$tmp/player-state"
python tests/i3_notebook_mpris_fixture.py "$tmp/player-state" "$tmp/media-event" &
mpris_pid=$!
media_playing() { grep -Fq 'media play-pause darfinos.test:} 󰏤' "$tmp/polybar.log"; }
await_result media_playing
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/media-720p.png"
fi
sh "$profile/session.sh" media next darfinos.test
[[ "$(cat "$tmp/media-event")" == Next ]]
sh "$profile/session.sh" media previous darfinos.test
[[ "$(cat "$tmp/media-event")" == Previous ]]
sh "$profile/session.sh" media play-pause darfinos.test
media_paused() { grep -Fq 'media play-pause darfinos.test:} 󰐊' "$tmp/polybar.log"; }
await_result media_paused
[[ "$(cat "$tmp/media-event")" == PlayPause ]]
kill "$mpris_pid"
wait "$mpris_pid" || :
mpris_pid=
media_hidden() {
  local line
  line=$(grep -F '%{l}' "$tmp/polybar.log" | tail -1)
  [[ -n "$line" && "$line" != *'media play-pause'* ]]
}
await_result media_hidden
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Click the Apps label, then close the actual Rofi launcher.
xdotool mousemove 35 14 click 1
rofi_visible() { xdotool search --onlyvisible --class rofi >/dev/null 2>&1; }
await_result rofi_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/rofi-720p.png"
fi
xdotool key Escape
rofi_closed() { ! rofi_visible; }
await_result rofi_closed

popup_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$' >/dev/null 2>&1; }
popup_closed() { ! popup_visible; }
popup_y() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | grep -Eq 'Absolute upper-left Y:[[:space:]]+2[89]$'
}
# A root click opens the desktop menu, with no clipping at the bottom right.
xdotool mousemove 1276 715 click 3
await_result popup_visible
context_menu_position() {
  local window
  window=$(xdotool search --onlyvisible --name '^Área de trabalho$' | tail -1) || return 1
  [[ -n "$window" ]] && xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x > 750 && y > 280 && w > 50 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result context_menu_position
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-menu-720p.png"
fi
xdotool key Escape
await_result popup_closed

# Prove the right-click pass-through with an independent X11 application.
python tests/i3_notebook_mouse_fixture.py "$tmp/app-right-click" &
status_pid=$!
find_test_app() {
  test_app=$(xdotool search --onlyvisible --name '^DarfinOS mouse fixture$' | tail -1)
  [[ -n "$test_app" ]]
}
await_result find_test_app
xdotool mousemove --window "$test_app" 55 60 click 3
await_result test -f "$tmp/app-right-click"
popup_closed
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Compare the real X11 cursor pixels on the root, on the bar and in GTK.
cursor_stamp() { cursor_sample; }
xdotool mousemove 450 360
await_x11 "amostra XFixes da raiz" capture_cursor
root_cursor=$(cat "$tmp/cursor-sample")
printf 'Cursor na área de trabalho: %s\n' "$root_cursor"
check_cursor() {
  local actual
  actual=$(cursor_stamp) || return 1
  [[ "$actual" == "$root_cursor" ]] || { printf 'Cursor em %s: %s\n' "$1" "$actual" >&2; return 1; }
}
xdotool mousemove 35 14
await_x11 "cursor XFixes sobre a barra" check_cursor barra

xdotool key super+F3
await_result popup_visible
await_result popup_y
audio_window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')
xdotool mousemove --sync --window "$audio_window" 35 25
await_x11 "cursor XFixes sobre o popup" check_cursor popup
# The first available slider gets keyboard focus after the audio backend responds.
# End moves it to 100%; tab to the mic and use Home to verify independence.
audio_output_changed() {
  xdotool key End
  [[ "$(cat "$tmp/sink")" == 1.00 ]]
}
await_result audio_output_changed
[[ "$(cat "$tmp/source")" == 0.35 ]]
xdotool key Tab Tab Home
audio_input_changed() { [[ "$(cat "$tmp/source")" == 0.00 ]]; }
await_result audio_input_changed
[[ "$(cat "$tmp/sink")" == 1.00 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/audio-720p.png"
fi
xdotool key Escape
await_result popup_closed
xdotool key super+F5
await_result popup_visible
calendar_title() { [[ "$(xdotool getwindowname "$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')")" == Calendário ]]; }
await_result calendar_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/calendar-720p.png"
fi
xdotool key Escape
await_result popup_closed
# The power icon is the last module on the right.
xdotool mousemove 1266 14 click 1
await_result popup_visible
session_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Sessão ]]
}
await_result session_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/session-720p.png"
fi
# Navigate from Fechar to Desligar. Cancel first, then explicitly confirm.
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Escape
await_result popup_closed
xdotool key super+F6
await_result session_title
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Shift+Tab Return
await_result test -s "$tmp/power-event"
[[ "$(cat "$tmp/power-event")" == poweroff ]]
await_result popup_closed
# Verify the real Bluetooth module is clickable even with its service disabled.
# No backlight in Xvfb, so bronze on the bar uniquely identifies Bluetooth.
find_bluetooth() {
  bluetooth_x=$(magick import -window root -crop 1280x1+0+3 -depth 8 txt:- |
    awk 'toupper($0) ~ /#BC9859/ {split($1, p, ","); total+=p[1]; count++} END {if (count) print int(total/count); else exit 1}')
}
await_result find_bluetooth
xdotool mousemove "$bluetooth_x" 14 click 1
bluetooth_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Bluetooth ]]
}
await_result bluetooth_title
bluetooth_contained() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x >= 0 && y >= 28 && w > 0 && w <= 370 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result bluetooth_contained
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/bluetooth-off-720p.png"
fi
xdotool key Tab Return
await_result test -f "$tmp/bt-enabled"
await_result bluetooth_contained
xdotool key Escape
await_result popup_closed

fastfetch_output=$(sh "$profile/session.sh" fastfetch --pipe)
[[ "$fastfetch_output" == *Fastfetch* && "$fastfetch_output" == *SYSTEM* ]]
[[ -s "$profile/logo.png" && -s "$XDG_CONFIG_HOME/fastfetch/logo.png" ]]
xdotool key super+F4
fastfetch_visible() { xdotool search --onlyvisible --name '^DarfinOS · Fastfetch$' >/dev/null 2>&1; }
await_result fastfetch_visible
xdotool key super+q
fastfetch_closed() { ! fastfetch_visible; }
await_result fastfetch_closed

# Exercise the real XDG/GTK launch path with two disposable desktop entries.
mkdir -p "$XDG_DATA_HOME/applications"
cat > "$XDG_CONFIG_HOME/mimeapps.list" <<'MIME'
[Default Applications]
x-scheme-handler/http=darfinos-test-browser.desktop;
x-scheme-handler/https=darfinos-test-browser.desktop;
inode/directory=darfinos-test-files.desktop;
MIME
cat > "$XDG_DATA_HOME/applications/darfinos-test-browser.desktop" <<'BROWSER_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test Browser
Exec=touch browser-started
Path=/
NoDisplay=true
MimeType=x-scheme-handler/http;x-scheme-handler/https;
BROWSER_APP
cat > "$XDG_DATA_HOME/applications/darfinos-test-files.desktop" <<'FILES_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test File Manager
Exec=touch files-started
Path=/
NoDisplay=true
MimeType=inode/directory;
FILES_APP
sed -i "s|^Path=/$|Path=$HOME|" "$XDG_DATA_HOME"/applications/*.desktop
xdotool key super+b
await_result test -f "$HOME/browser-started"
sh "$profile/session.sh" files
await_result test -f "$HOME/files-started"
xdotool key super+e
thunar_visible() { xdotool search --onlyvisible --class '^Thunar$' >/dev/null 2>&1; }
await_result thunar_visible
thunar_window=$(xdotool search --onlyvisible --class '^Thunar$' | head -1)
thunar_pid=$(xdotool getwindowpid "$thunar_window")
tr '\0' '\n' <"/proc/$thunar_pid/environ" | grep -Fx 'GTK_THEME=DarfinOS-Notebook'
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/files-720p.png"
fi
i3-msg '[class="^Thunar$"] kill' >/dev/null
bar_mapped

terminal_visible() { xdotool search --onlyvisible --class '^XTerm$' >/dev/null 2>&1; }
xdotool key super+Return
await_result terminal_visible
xdotool key super+shift+0
xdotool key super+0
workspace_focused() {
  i3-msg -t get_workspaces | python -c 'import json, sys; assert any(w["focused"] and w["num"] == int(sys.argv[1]) for w in json.load(sys.stdin))' "$1" 2>/dev/null
}
await_result workspace_focused 10
await_result terminal_visible
xdotool key super+ctrl+Tab
await_result workspace_focused 1
xdotool key super+ctrl+Tab
await_result workspace_focused 10
xdotool key super+shift+q
xdotool key super+1
await_result workspace_focused 1

# Verify task actions and Alt+Tab using separate, ordinary i3 windows.
xterm -T 'Teste A' -name task-a -e sleep 50 &
xterm -T 'Teste B' -name task-b -e sleep 50 &
focused_title() { [[ "$(xdotool getactivewindow getwindowname)" == "$1" ]]; }
task_state() {
  python - "$profile" "$@" <<'STATE'
import sys
sys.path.insert(0, sys.argv[1])
from windows import snapshot
title, key, value = sys.argv[2:]
assert any(w.title == title and bool(getattr(w, key)) == (value == "yes") for w in snapshot())
STATE
}
await_result task_state 'Teste A' hidden no
await_result task_state 'Teste B' hidden no
i3-msg '[instance="^task-a$"] focus' >/dev/null
await_result focused_title 'Teste A'
xdotool keydown Alt_L key Tab
switcher_visible() { xdotool search --onlyvisible --class '^DarfinOSAltTab$' >/dev/null 2>&1; }
await_result switcher_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/alt-tab-720p.png"
fi
xdotool keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab
await_result switcher_visible
xdotool key Escape keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab key Shift+Tab keyup Alt_L
await_result focused_title 'Teste B'
xdotool key super+m
await_result task_state 'Teste B' hidden yes
await_result focused_title 'Teste A'
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating no
await_result focused_title 'Teste B'
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized yes
await_result task_state 'Teste B' floating yes
bar_mapped
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized no
await_result task_state 'Teste B' floating no
xdotool key super+shift+space
await_result task_state 'Teste B' floating yes
xdotool key super+m
await_result task_state 'Teste B' hidden yes
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating yes

# The streamed module exposes only IDs, no titles or shell code from apps.
task_dock_ready() {
  grep -Fq 'session.sh" window-focus ' "$tmp/tasks.log" &&
    grep -Fq 'session.sh" window-list-minimized:' "$tmp/tasks.log"
}
sh "$profile/session.sh" window-dock > "$tmp/tasks.log" &
status_pid=$!
xdotool key super+m
await_result task_dock_ready
i3-msg '[instance="^task-(a|b)$"] kill' >/dev/null
kill "$status_pid"
wait "$status_pid" || :
status_pid=

xdotool key super+F7
settings_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookSettings$' >/dev/null 2>&1; }
await_result settings_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/settings-720p.png"
fi
xdotool key Escape
python - "$profile" <<'PREFERENCES'
import sys
sys.path.insert(0, sys.argv[1])
from settings import DEFAULTS, OVERRIDES, render, write_preferences
data = render(dict(DEFAULTS, inner=12, mouse=False))
write_preferences(data)
assert OVERRIDES.read_text() == data
PREFERENCES
i3 -C -c "$XDG_CONFIG_HOME/i3/config"

# Toggle via the configured keybinding, and verify that a hidden bar can return.
xdotool key super+shift+b
await_result bar_hidden
xdotool key super+shift+b
await_result bar_mapped
[[ "$(xdotool getwindowpid "$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')")" == "$bar_pid" ]]

python - "$profile" <<'WALLPAPER'
import base64
import json
from pathlib import Path
import sys
profile = Path(sys.argv[1])
image = profile / "test wallpaper.png"
image.write_bytes(base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jXioAAAAASUVORK5CYII="))
(profile / "desktop.json").write_text(json.dumps({"wallpaper": str(image)}))
WALLPAPER
python "$profile/desktop.py" desktop-start
xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'

bar_has_height() {
  local window geometry
  window=$(timeout 2 xdotool search --onlyvisible --name '^darfinos-notebook-bar
# Exercise the negative geometry path without changing the real assertion.
# A live 28px dock must never be accepted as a 32px dock.
await_x11 "altura inicial da Polybar" bar_has_height 28
if bar_has_height 32; then
  echo 'Falha: geometria incorreta aceita antes do reload' >&2
  exit 1
fi
# X11 can reuse a window ID on restart. Change a visible setting to prove the
# config was actually read again, and ensure a second dock was not created.
sed -i 's/^height = 28px$/height = 32px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 32
sed -i 's/^height = 32px$/height = 28px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 28

# Exercise wheel events on the actual modules with deterministic positions
# independent of the status text, fonts and battery on the test machine.
sed -i -e 's/^modules-left =.*/modules-left = audio brightness/' -e 's/^modules-right =.*/modules-right =/' -e 's/^height = 28px$/height = 29px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 29
printf '0.55\n' > "$tmp/sink"
sleep 0.2
xdotool mousemove 40 14 click 4
await_result grep -Fx 0.60 "$tmp/sink"
xdotool click 5
await_result grep -Fx 0.55 "$tmp/sink"
# The audio prefix, icon and padding take about 70 px in this minimal bar.
xdotool mousemove 100 14 click 4
await_result grep -Fx 65 "$tmp/backlight"
xdotool click 5
await_result grep -Fx 60 "$tmp/backlight"
xdotool click 1
find_brightness_popup() { xdotool search --onlyvisible --name '^Brilho$' >/dev/null 2>&1; }
await_result find_brightness_popup
xdotool key Home
await_result grep -Fx 1 "$tmp/backlight"
xdotool key Escape
await_result popup_closed

pocket_visible() {
  i3-msg -t get_tree | python -c '
import json, sys
def check(node, workspace=""):
    if node["type"] == "workspace":
        workspace = node["name"]
    if "darfinos-pocket" in node.get("marks", []):
        return workspace != "__i3_scratch"
    return any(check(child, workspace) for child in node["nodes"] + node["floating_nodes"])
sys.exit(check(json.load(sys.stdin)) != (sys.argv[1] == "yes"))
' "$1"
}
sh "$profile/session.sh" pocket
await_result pocket_visible yes
sh "$profile/session.sh" pocket
await_result pocket_visible no
sh "$profile/session.sh" pocket
await_result pocket_visible yes

dunst_ready() { [[ "$(dunstctl is-paused 2>/dev/null)" == false ]]; }
await_result dunst_ready
dunstify -a DarfinOS "DarfinOS" "Notificações prontas"
notification_visible() { [[ "$(dunstctl count displayed)" == 1 ]]; }
await_result notification_visible
dunstctl close-all
dunstctl history-pop
await_result notification_visible
dunstctl close-all
dunstctl set-paused true
[[ "$(dunstctl is-paused)" == true ]]
dunstctl set-paused false

# Shared notification center uses the same Dunst state as the bar and shortcuts.
source tests/integration_i3_notebook_notifications.sh

# Background apps remain accessible even when they have no i3 window.
source tests/integration_i3_notebook_tray.sh
echo 'i3 Notebook: X11 720p, Polybar geometry and toggling, cursor image, desktop menu and right-click pass-through, wallpaper, Rofi click, audio and backlight wheel, audio sliders, calendar, session, Fastfetch, XDG launchers, workspace keys, Alt+Tab, media dock, GTK3/GTK4 rendered accents, Qt5/Qt6, themed Dolphin and Thunar, contained Bluetooth popup, window dock, minimize/maximize, graphical preferences, scratchpad and Dunst verified.'
 >&2 || :
    fi
    if [[ -f "$tmp/x11-condition" ]]; then cat "$tmp/x11-condition" >&2; fi
    if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
      mkdir -p "$DARFINOS_PREVIEW_DIR"
      for log in i3.log xvfb.log polybar.log x11-condition bar-geometry cursor-probe.log; do
        [[ ! -f "$tmp/$log" ]] || cp "$tmp/$log" "$DARFINOS_PREVIEW_DIR/$log"
      done
    fi
    tail -n 80 "$tmp/i3.log" "$tmp/xvfb.log" "$tmp/polybar.log" "$tmp/dolphin.log" "$tmp"/gtk-*.log "$tmp"/qt-*.log >&2 || :
    if [[ -f "$tmp/widgets.hist" ]]; then sort -nr "$tmp/widgets.hist" | head -20 >&2 || :; fi
  fi
  [[ -z "$tray_steam_pid" ]] || kill "$tray_steam_pid" 2>/dev/null || :
  [[ -z "$tray_connect_pid" ]] || kill "$tray_connect_pid" 2>/dev/null || :
  [[ -z "$mpris_pid" ]] || kill "$mpris_pid" 2>/dev/null || :
  [[ -z "$status_pid" ]] || kill "$status_pid" 2>/dev/null || :
  [[ -z "$i3_pid" ]] || kill "$i3_pid" 2>/dev/null || :
  [[ -z "$x_pid" ]] || kill "$x_pid" 2>/dev/null || :
  wait || :
  rm -rf "$tmp"
}
trap cleanup EXIT
await_result() {
  for ((i = 0; i < 50; i++)); do
    if "$@"; then return 0; fi
    sleep 0.1
  done
  printf 'Timed out: %s\n' "$*" >&2
  return 1
}

python scripts/papirus_yellow.py
grep -Fx 'Theme=Papirus-Yellow' "$XDG_CONFIG_HOME/kdeglobals"
grep -Fx 'Theme=Papirus-Yellow' "$HOME/.trinity/share/config/kdeglobals"
python darfinos_control.py style i3-notebook --apply --all-files
profile="$XDG_CONFIG_HOME/darfinos/i3-notebook"
i3 -C -c "$XDG_CONFIG_HOME/i3/config"
rofi -no-config -rasi-validate "$profile/rofi.rasi"

Xvfb -displayfd 3 -screen 0 1280x720x24 -nolisten tcp 3>"$tmp/display" >"$tmp/xvfb.log" 2>&1 &
x_pid=$!
await_result test -s "$tmp/display"
export DISPLAY=":$(cat "$tmp/display")"
i3 -c "$XDG_CONFIG_HOME/i3/config" >"$tmp/i3.log" 2>&1 &
i3_pid=$!
wm_ready() { i3-msg -t get_workspaces >/dev/null 2>&1; }
await_result wm_ready
xrandr --current | grep -F '1280x720'
bar_mapped() { xdotool search --onlyvisible --name '^darfinos-notebook-bar$' >/dev/null 2>&1; }
bar_hidden() { ! bar_mapped; }
await_result bar_mapped
bar_window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')
bar_pid=$(xdotool getwindowpid "$bar_window")
xwininfo -id "$bar_window" > "$tmp/bar-geometry"
grep -Eq 'Absolute upper-left Y:[[:space:]]+0$' "$tmp/bar-geometry"
grep -Eq 'Width:[[:space:]]+1280$' "$tmp/bar-geometry"
grep -Eq 'Height:[[:space:]]+28$' "$tmp/bar-geometry"
xprop -id "$bar_window" _NET_WM_WINDOW_TYPE | grep -Fq _NET_WM_WINDOW_TYPE_DOCK
[[ "$(i3-msg -t get_bar_config notebook | python -c 'import json, sys; print(json.load(sys.stdin)["mode"])')" == invisible ]]
cursor_loaded() { xrdb -query | grep -q 'Xcursor.theme:.*Bibata-NotebookTest'; }
await_result cursor_loaded

# Test both GTK versions installed by the runner and the same Qt style
# through two different Qt ABIs. The tests share the real Notebook environment.
dump_xsettings | grep -F 'Net/ThemeName "DarfinOS-Notebook"'
dump_xsettings | grep -F 'Net/IconThemeName "Papirus-Yellow"'
dump_xsettings | grep -F 'Gtk/FontName "OpenMono 10"'
dump_xsettings | grep -F 'Gtk/ApplicationPreferDarkTheme 1'
dump_xsettings | grep -F 'Gtk/CursorThemeName "Bibata-NotebookTest"'
dump_xsettings | grep -F 'Gtk/CursorThemeSize 32'
sh "$profile/session.sh" themed sh -c '
  test "$XCURSOR_THEME" = Bibata-NotebookTest &&
  test "$XCURSOR_SIZE" = 32 &&
  case "$XCURSOR_PATH" in "$XDG_DATA_HOME/icons:"*) true ;; *) false ;; esac
'
for gtk in 3 4; do
  timeout 20 sh "$profile/session.sh" themed python - "$gtk" <<'GTK_THEME'
import gi
import sys
major = int(sys.argv[1])
gi.require_version("Gtk", f"{major}.0")
gi.require_version("Gdk", f"{major}.0")
from gi.repository import Gdk, Gtk
Gtk.init() if major == 4 else Gtk.init([])
window = Gtk.Window()
assert Gtk.Settings.get_default().get_property("gtk-theme-name") == "DarfinOS-Notebook"
settings = Gtk.Settings.get_default()
assert settings.get_property("gtk-icon-theme-name") == "Papirus-Yellow"
assert settings.get_property("gtk-font-name") == "OpenMono 10", settings.get_property("gtk-font-name")
assert settings.get_property("gtk-cursor-theme-name") == "Bibata-NotebookTest"
assert settings.get_property("gtk-cursor-theme-size") == 32
font = window.get_pango_context().get_font_description()
assert font.get_family() == "OpenMono", font.to_string()
if major == 4:
    icons = Gtk.IconTheme.get_for_display(Gdk.Display.get_default())
    path = icons.lookup_icon("folder", None, 48, 1, Gtk.TextDirection.NONE,
                             Gtk.IconLookupFlags(0)).get_file().get_path()
else:
    icons = Gtk.IconTheme.get_default()
    path = icons.lookup_icon("folder", 48, Gtk.IconLookupFlags(0)).get_filename()
from pathlib import Path
assert Path(path).resolve().name == "folder-yellow.svg", path
if major == 3:
    valid, color = window.get_style_context().lookup_color("theme_selected_bg_color")
    assert valid and tuple(round(component * 255) for component in (color.red, color.green, color.blue)) == (255, 203, 46)
window.destroy()
GTK_THEME
done
for qt in 5 6; do
  timeout 20 sh "$profile/session.sh" themed python - "$qt" <<'QT_THEME'
import importlib
import sys
qt = importlib.import_module(f"PyQt{sys.argv[1]}.QtWidgets")
gui = importlib.import_module(f"PyQt{sys.argv[1]}.QtGui")
app = qt.QApplication(["notebook-theme-probe"])
window = qt.QWidget()
assert app.font().family() == "OpenMono", app.font().toString()
assert app.font().pointSize() == 10, app.font().toString()
assert gui.QIcon.themeName() == "Papirus-Yellow", gui.QIcon.themeName()
assert not gui.QIcon.fromTheme("folder").isNull()
assert app.style().objectName().lower() == "kvantum", app.style().objectName()
palette = app.palette()
assert palette.highlight().color().name() == "#ffcb2e", palette.highlight().color().name()
assert palette.window().color().name() == "#20242b", palette.window().color().name()
QT_THEME
done

# Compare the cursor's actual XFixes pixels in every toolkit, including libadwaita.
xdotool mousemove 640 716
toolkit_cursor=$(python tests/i3_notebook_mouse_fixture.py cursor)
toolkit_cursor_matches() {
  local cursor_x cursor_y actual
  read -r cursor_x cursor_y < <(xwininfo -id "$1" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {print x+w-12, y+h-12}')
  xdotool mousemove "$cursor_x" "$cursor_y"
  actual=$(python tests/i3_notebook_mouse_fixture.py cursor)
  [[ "$actual" == "$toolkit_cursor" ]] || {
    printf 'Cursor em %s: %s (esperado %s)\n' "$2" "$actual" "$toolkit_cursor" >&2
    return 1
  }
}

# Use the actual preview-like widgets, not only a symbolic named color.
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then mkdir -p "$DARFINOS_PREVIEW_DIR"; fi
for gtk in 3 4 adw; do
  sh "$profile/session.sh" themed python tests/i3_notebook_theme_fixture.py "$gtk" >"$tmp/gtk-$gtk.log" 2>&1 &
  status_pid=$!
  gtk_title="Notebook GTK$gtk swatches"
  if [[ "$gtk" == adw ]]; then gtk_title="Notebook Adw swatches"; fi
  gtk_visible() { xdotool search --onlyvisible --name "^$gtk_title$" >/dev/null 2>&1; }
  await_result gtk_visible
  gtk_window=$(xdotool search --onlyvisible --name "^$gtk_title$")
  gold_visible() {
    magick import -window "$1" -depth 8 -format %c histogram:info:- >"$tmp/widgets.hist"
    python tests/i3_notebook_color_fixture.py "$tmp/widgets.hist" "$2" 100
  }
  await_result gold_visible "$gtk_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$gtk_window" "$gtk_title"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$gtk_window" "$DARFINOS_PREVIEW_DIR/gtk-$gtk-gold.png"
  fi
  if grep -F 'Theme parsing error' "$tmp/gtk-$gtk.log"; then exit 1; fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Qt uses the real selection/progress/slider drawing, font and folder icon too.
for qt in 5 6; do
  sh "$profile/session.sh" themed python tests/i3_notebook_qt_fixture.py "$qt" >"$tmp/qt-$qt.log" 2>&1 &
  status_pid=$!
  qt_visible() { xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$" >/dev/null 2>&1; }
  await_result qt_visible
  qt_window=$(xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$")
  await_result gold_visible "$qt_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$qt_window" "Qt$qt"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$qt_window" "$DARFINOS_PREVIEW_DIR/qt-$qt-gold.png"
  fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Reproduce the inherited blue KDE palette without changing it on disk.
cat >"$XDG_CONFIG_HOME/kdeglobals" <<'KDE_BLUE'
[Colors:Selection]
BackgroundNormal=23,99,190
[Colors:View]
BackgroundNormal=31,45,72
KDE_BLUE
cat >"$XDG_CONFIG_HOME/dolphinrc" <<'DOLPHIN_BLUE'
[UiSettings]
ColorScheme=BreezeDark
DOLPHIN_BLUE
[[ "$(sh "$profile/session.sh" themed kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 255,203,46 ]]
touch "$HOME/selected-item.txt"
sh "$profile/session.sh" dolphin --select "$HOME/selected-item.txt" >"$tmp/dolphin.log" 2>&1 &
status_pid=$!
dolphin_visible() { xdotool search --onlyvisible --class '^dolphin$' >/dev/null 2>&1; }
await_result dolphin_visible
dolphin_window=$(xdotool search --onlyvisible --class '^dolphin$' | head -1)
await_result gold_visible "$dolphin_window" 160
[[ "$(kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 23,99,190 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window "$dolphin_window" "$DARFINOS_PREVIEW_DIR/dolphin-gold.png"
fi
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Default wallpaper is applied at login, before any user image is selected.
wallpaper_loaded() { xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'; }
await_result wallpaper_loaded
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  mkdir -p "$DARFINOS_PREVIEW_DIR"
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-720p.png"
fi

# Check the actual Polybar payload, including loaded i3, fonts and launchers.
status_ready() {
  grep -Fq 'session.sh" shortcuts' "$tmp/polybar.log" && grep -Fq 'Área de trab' "$tmp/polybar.log" &&
    grep -Fq '󰕾 55%' "$tmp/polybar.log" && grep -Fq '󰍬 35%' "$tmp/polybar.log"
}
polybar -l info -s -c "$profile/polybar.ini" notebook >"$tmp/polybar.log" 2>&1 &
status_pid=$!
await_result status_ready
for action in apps window-list shortcuts wallpaper; do
  grep -Fq "session.sh\" $action:" "$tmp/polybar.log"
done
for font in 'OpenMono Nerd' PowerlineSymbols; do
  grep -F "Loaded font" "$tmp/i3.log" | grep -Fq "$font"
done
if grep -Eq 'Ignoring unmatched character|Unrecognized tag|Unclosed action' "$tmp/i3.log"; then
  cat "$tmp/i3.log" >&2
  exit 1
fi
! grep -Fq 'media play-pause' "$tmp/polybar.log"
printf 'Playing' > "$tmp/player-state"
python tests/i3_notebook_mpris_fixture.py "$tmp/player-state" "$tmp/media-event" &
mpris_pid=$!
media_playing() { grep -Fq 'media play-pause darfinos.test:} 󰏤' "$tmp/polybar.log"; }
await_result media_playing
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/media-720p.png"
fi
sh "$profile/session.sh" media next darfinos.test
[[ "$(cat "$tmp/media-event")" == Next ]]
sh "$profile/session.sh" media previous darfinos.test
[[ "$(cat "$tmp/media-event")" == Previous ]]
sh "$profile/session.sh" media play-pause darfinos.test
media_paused() { grep -Fq 'media play-pause darfinos.test:} 󰐊' "$tmp/polybar.log"; }
await_result media_paused
[[ "$(cat "$tmp/media-event")" == PlayPause ]]
kill "$mpris_pid"
wait "$mpris_pid" || :
mpris_pid=
media_hidden() {
  local line
  line=$(grep -F '%{l}' "$tmp/polybar.log" | tail -1)
  [[ -n "$line" && "$line" != *'media play-pause'* ]]
}
await_result media_hidden
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Click the Apps label, then close the actual Rofi launcher.
xdotool mousemove 35 14 click 1
rofi_visible() { xdotool search --onlyvisible --class rofi >/dev/null 2>&1; }
await_result rofi_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/rofi-720p.png"
fi
xdotool key Escape
rofi_closed() { ! rofi_visible; }
await_result rofi_closed

popup_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$' >/dev/null 2>&1; }
popup_closed() { ! popup_visible; }
popup_y() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | grep -Eq 'Absolute upper-left Y:[[:space:]]+2[89]$'
}
# A root click opens the desktop menu, with no clipping at the bottom right.
xdotool mousemove 1276 715 click 3
await_result popup_visible
context_menu_position() {
  local window
  window=$(xdotool search --onlyvisible --name '^Área de trabalho$' | tail -1) || return 1
  [[ -n "$window" ]] && xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x > 750 && y > 280 && w > 50 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result context_menu_position
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-menu-720p.png"
fi
xdotool key Escape
await_result popup_closed

# Prove the right-click pass-through with an independent X11 application.
python tests/i3_notebook_mouse_fixture.py "$tmp/app-right-click" &
status_pid=$!
find_test_app() {
  test_app=$(xdotool search --onlyvisible --name '^DarfinOS mouse fixture$' | tail -1)
  [[ -n "$test_app" ]]
}
await_result find_test_app
xdotool mousemove --window "$test_app" 55 60 click 3
await_result test -f "$tmp/app-right-click"
popup_closed
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Compare the real X11 cursor pixels on the root, on the bar and in GTK.
cursor_stamp() { python tests/i3_notebook_mouse_fixture.py cursor; }
xdotool mousemove --sync 450 360
root_cursor=$(cursor_stamp)
printf 'Cursor na área de trabalho: %s\n' "$root_cursor"
check_cursor() {
  local actual
  actual=$(cursor_stamp) || return 1
  [[ "$actual" == "$root_cursor" ]] || { printf 'Cursor em %s: %s\n' "$1" "$actual" >&2; return 1; }
}
xdotool mousemove --sync 35 14
await_result check_cursor barra

xdotool key super+F3
await_result popup_visible
await_result popup_y
audio_window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')
xdotool mousemove --sync --window "$audio_window" 35 25
await_result check_cursor popup
# The first available slider gets keyboard focus after the audio backend responds.
# End moves it to 100%; tab to the mic and use Home to verify independence.
audio_output_changed() {
  xdotool key End
  [[ "$(cat "$tmp/sink")" == 1.00 ]]
}
await_result audio_output_changed
[[ "$(cat "$tmp/source")" == 0.35 ]]
xdotool key Tab Tab Home
audio_input_changed() { [[ "$(cat "$tmp/source")" == 0.00 ]]; }
await_result audio_input_changed
[[ "$(cat "$tmp/sink")" == 1.00 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/audio-720p.png"
fi
xdotool key Escape
await_result popup_closed
xdotool key super+F5
await_result popup_visible
calendar_title() { [[ "$(xdotool getwindowname "$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')")" == Calendário ]]; }
await_result calendar_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/calendar-720p.png"
fi
xdotool key Escape
await_result popup_closed
# The power icon is the last module on the right.
xdotool mousemove 1266 14 click 1
await_result popup_visible
session_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Sessão ]]
}
await_result session_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/session-720p.png"
fi
# Navigate from Fechar to Desligar. Cancel first, then explicitly confirm.
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Escape
await_result popup_closed
xdotool key super+F6
await_result session_title
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Shift+Tab Return
await_result test -s "$tmp/power-event"
[[ "$(cat "$tmp/power-event")" == poweroff ]]
await_result popup_closed
# Verify the real Bluetooth module is clickable even with its service disabled.
# No backlight in Xvfb, so bronze on the bar uniquely identifies Bluetooth.
find_bluetooth() {
  bluetooth_x=$(magick import -window root -crop 1280x1+0+3 -depth 8 txt:- |
    awk 'toupper($0) ~ /#BC9859/ {split($1, p, ","); total+=p[1]; count++} END {if (count) print int(total/count); else exit 1}')
}
await_result find_bluetooth
xdotool mousemove "$bluetooth_x" 14 click 1
bluetooth_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Bluetooth ]]
}
await_result bluetooth_title
bluetooth_contained() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x >= 0 && y >= 28 && w > 0 && w <= 370 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result bluetooth_contained
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/bluetooth-off-720p.png"
fi
xdotool key Tab Return
await_result test -f "$tmp/bt-enabled"
await_result bluetooth_contained
xdotool key Escape
await_result popup_closed

fastfetch_output=$(sh "$profile/session.sh" fastfetch --pipe)
[[ "$fastfetch_output" == *Fastfetch* && "$fastfetch_output" == *SYSTEM* ]]
[[ -s "$profile/logo.png" && -s "$XDG_CONFIG_HOME/fastfetch/logo.png" ]]
xdotool key super+F4
fastfetch_visible() { xdotool search --onlyvisible --name '^DarfinOS · Fastfetch$' >/dev/null 2>&1; }
await_result fastfetch_visible
xdotool key super+q
fastfetch_closed() { ! fastfetch_visible; }
await_result fastfetch_closed

# Exercise the real XDG/GTK launch path with two disposable desktop entries.
mkdir -p "$XDG_DATA_HOME/applications"
cat > "$XDG_CONFIG_HOME/mimeapps.list" <<'MIME'
[Default Applications]
x-scheme-handler/http=darfinos-test-browser.desktop;
x-scheme-handler/https=darfinos-test-browser.desktop;
inode/directory=darfinos-test-files.desktop;
MIME
cat > "$XDG_DATA_HOME/applications/darfinos-test-browser.desktop" <<'BROWSER_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test Browser
Exec=touch browser-started
Path=/
NoDisplay=true
MimeType=x-scheme-handler/http;x-scheme-handler/https;
BROWSER_APP
cat > "$XDG_DATA_HOME/applications/darfinos-test-files.desktop" <<'FILES_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test File Manager
Exec=touch files-started
Path=/
NoDisplay=true
MimeType=inode/directory;
FILES_APP
sed -i "s|^Path=/$|Path=$HOME|" "$XDG_DATA_HOME"/applications/*.desktop
xdotool key super+b
await_result test -f "$HOME/browser-started"
sh "$profile/session.sh" files
await_result test -f "$HOME/files-started"
xdotool key super+e
thunar_visible() { xdotool search --onlyvisible --class '^Thunar$' >/dev/null 2>&1; }
await_result thunar_visible
thunar_window=$(xdotool search --onlyvisible --class '^Thunar$' | head -1)
thunar_pid=$(xdotool getwindowpid "$thunar_window")
tr '\0' '\n' <"/proc/$thunar_pid/environ" | grep -Fx 'GTK_THEME=DarfinOS-Notebook'
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/files-720p.png"
fi
i3-msg '[class="^Thunar$"] kill' >/dev/null
bar_mapped

terminal_visible() { xdotool search --onlyvisible --class '^XTerm$' >/dev/null 2>&1; }
xdotool key super+Return
await_result terminal_visible
xdotool key super+shift+0
xdotool key super+0
workspace_focused() {
  i3-msg -t get_workspaces | python -c 'import json, sys; assert any(w["focused"] and w["num"] == int(sys.argv[1]) for w in json.load(sys.stdin))' "$1" 2>/dev/null
}
await_result workspace_focused 10
await_result terminal_visible
xdotool key super+ctrl+Tab
await_result workspace_focused 1
xdotool key super+ctrl+Tab
await_result workspace_focused 10
xdotool key super+shift+q
xdotool key super+1
await_result workspace_focused 1

# Verify task actions and Alt+Tab using separate, ordinary i3 windows.
xterm -T 'Teste A' -name task-a -e sleep 50 &
xterm -T 'Teste B' -name task-b -e sleep 50 &
focused_title() { [[ "$(xdotool getactivewindow getwindowname)" == "$1" ]]; }
task_state() {
  python - "$profile" "$@" <<'STATE'
import sys
sys.path.insert(0, sys.argv[1])
from windows import snapshot
title, key, value = sys.argv[2:]
assert any(w.title == title and bool(getattr(w, key)) == (value == "yes") for w in snapshot())
STATE
}
await_result task_state 'Teste A' hidden no
await_result task_state 'Teste B' hidden no
i3-msg '[instance="^task-a$"] focus' >/dev/null
await_result focused_title 'Teste A'
xdotool keydown Alt_L key Tab
switcher_visible() { xdotool search --onlyvisible --class '^DarfinOSAltTab$' >/dev/null 2>&1; }
await_result switcher_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/alt-tab-720p.png"
fi
xdotool keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab
await_result switcher_visible
xdotool key Escape keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab key Shift+Tab keyup Alt_L
await_result focused_title 'Teste B'
xdotool key super+m
await_result task_state 'Teste B' hidden yes
await_result focused_title 'Teste A'
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating no
await_result focused_title 'Teste B'
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized yes
await_result task_state 'Teste B' floating yes
bar_mapped
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized no
await_result task_state 'Teste B' floating no
xdotool key super+shift+space
await_result task_state 'Teste B' floating yes
xdotool key super+m
await_result task_state 'Teste B' hidden yes
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating yes

# The streamed module exposes only IDs, no titles or shell code from apps.
task_dock_ready() {
  grep -Fq 'session.sh" window-focus ' "$tmp/tasks.log" &&
    grep -Fq 'session.sh" window-list-minimized:' "$tmp/tasks.log"
}
sh "$profile/session.sh" window-dock > "$tmp/tasks.log" &
status_pid=$!
xdotool key super+m
await_result task_dock_ready
i3-msg '[instance="^task-(a|b)$"] kill' >/dev/null
kill "$status_pid"
wait "$status_pid" || :
status_pid=

xdotool key super+F7
settings_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookSettings$' >/dev/null 2>&1; }
await_result settings_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/settings-720p.png"
fi
xdotool key Escape
python - "$profile" <<'PREFERENCES'
import sys
sys.path.insert(0, sys.argv[1])
from settings import DEFAULTS, OVERRIDES, render, write_preferences
data = render(dict(DEFAULTS, inner=12, mouse=False))
write_preferences(data)
assert OVERRIDES.read_text() == data
PREFERENCES
i3 -C -c "$XDG_CONFIG_HOME/i3/config"

# Toggle via the configured keybinding, and verify that a hidden bar can return.
xdotool key super+shift+b
await_result bar_hidden
xdotool key super+shift+b
await_result bar_mapped
[[ "$(xdotool getwindowpid "$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')")" == "$bar_pid" ]]

python - "$profile" <<'WALLPAPER'
import base64
import json
from pathlib import Path
import sys
profile = Path(sys.argv[1])
image = profile / "test wallpaper.png"
image.write_bytes(base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jXioAAAAASUVORK5CYII="))
(profile / "desktop.json").write_text(json.dumps({"wallpaper": str(image)}))
WALLPAPER
python "$profile/desktop.py" desktop-start
xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'

bar_has_height() {
  local window
  window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$') || return 1
  [[ "$window" != *$'\n'* ]] && xwininfo -id "$window" 2>/dev/null | grep -Eq "Height:[[:space:]]+$1$"
}
# X11 can reuse a window ID on restart. Change a visible setting to prove the
# config was actually read again, and ensure a second dock was not created.
sed -i 's/^height = 28px$/height = 32px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 32
sed -i 's/^height = 32px$/height = 28px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 28

# Exercise wheel events on the actual modules with deterministic positions
# independent of the status text, fonts and battery on the test machine.
sed -i -e 's/^modules-left =.*/modules-left = audio brightness/' -e 's/^modules-right =.*/modules-right =/' -e 's/^height = 28px$/height = 29px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 29
printf '0.55\n' > "$tmp/sink"
sleep 0.2
xdotool mousemove 40 14 click 4
await_result grep -Fx 0.60 "$tmp/sink"
xdotool click 5
await_result grep -Fx 0.55 "$tmp/sink"
# The audio prefix, icon and padding take about 70 px in this minimal bar.
xdotool mousemove 100 14 click 4
await_result grep -Fx 65 "$tmp/backlight"
xdotool click 5
await_result grep -Fx 60 "$tmp/backlight"
xdotool click 1
find_brightness_popup() { xdotool search --onlyvisible --name '^Brilho$' >/dev/null 2>&1; }
await_result find_brightness_popup
xdotool key Home
await_result grep -Fx 1 "$tmp/backlight"
xdotool key Escape
await_result popup_closed

pocket_visible() {
  i3-msg -t get_tree | python -c '
import json, sys
def check(node, workspace=""):
    if node["type"] == "workspace":
        workspace = node["name"]
    if "darfinos-pocket" in node.get("marks", []):
        return workspace != "__i3_scratch"
    return any(check(child, workspace) for child in node["nodes"] + node["floating_nodes"])
sys.exit(check(json.load(sys.stdin)) != (sys.argv[1] == "yes"))
' "$1"
}
sh "$profile/session.sh" pocket
await_result pocket_visible yes
sh "$profile/session.sh" pocket
await_result pocket_visible no
sh "$profile/session.sh" pocket
await_result pocket_visible yes

dunst_ready() { [[ "$(dunstctl is-paused 2>/dev/null)" == false ]]; }
await_result dunst_ready
dunstify -a DarfinOS "DarfinOS" "Notificações prontas"
notification_visible() { [[ "$(dunstctl count displayed)" == 1 ]]; }
await_result notification_visible
dunstctl close-all
dunstctl history-pop
await_result notification_visible
dunstctl close-all
dunstctl set-paused true
[[ "$(dunstctl is-paused)" == true ]]
dunstctl set-paused false

# Shared notification center uses the same Dunst state as the bar and shortcuts.
source tests/integration_i3_notebook_notifications.sh

# Background apps remain accessible even when they have no i3 window.
source tests/integration_i3_notebook_tray.sh
echo 'i3 Notebook: X11 720p, Polybar geometry and toggling, cursor image, desktop menu and right-click pass-through, wallpaper, Rofi click, audio and backlight wheel, audio sliders, calendar, session, Fastfetch, XDG launchers, workspace keys, Alt+Tab, media dock, GTK3/GTK4 rendered accents, Qt5/Qt6, themed Dolphin and Thunar, contained Bluetooth popup, window dock, minimize/maximize, graphical preferences, scratchpad and Dunst verified.'
 >/dev/null 2>&1; }
bar_hidden() { ! bar_mapped; }
await_result bar_mapped
bar_window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')
bar_pid=$(xdotool getwindowpid "$bar_window")
xwininfo -id "$bar_window" > "$tmp/bar-geometry"
grep -Eq 'Absolute upper-left Y:[[:space:]]+0$' "$tmp/bar-geometry"
grep -Eq 'Width:[[:space:]]+1280$' "$tmp/bar-geometry"
grep -Eq 'Height:[[:space:]]+28$' "$tmp/bar-geometry"
xprop -id "$bar_window" _NET_WM_WINDOW_TYPE | grep -Fq _NET_WM_WINDOW_TYPE_DOCK
[[ "$(i3-msg -t get_bar_config notebook | python -c 'import json, sys; print(json.load(sys.stdin)["mode"])')" == invisible ]]
cursor_loaded() { xrdb -query | grep -q 'Xcursor.theme:.*Bibata-NotebookTest'; }
await_result cursor_loaded

# Test both GTK versions installed by the runner and the same Qt style
# through two different Qt ABIs. The tests share the real Notebook environment.
dump_xsettings | grep -F 'Net/ThemeName "DarfinOS-Notebook"'
dump_xsettings | grep -F 'Net/IconThemeName "Papirus-Yellow"'
dump_xsettings | grep -F 'Gtk/FontName "OpenMono 10"'
dump_xsettings | grep -F 'Gtk/ApplicationPreferDarkTheme 1'
dump_xsettings | grep -F 'Gtk/CursorThemeName "Bibata-NotebookTest"'
dump_xsettings | grep -F 'Gtk/CursorThemeSize 32'
sh "$profile/session.sh" themed sh -c '
  test "$XCURSOR_THEME" = Bibata-NotebookTest &&
  test "$XCURSOR_SIZE" = 32 &&
  case "$XCURSOR_PATH" in "$XDG_DATA_HOME/icons:"*) true ;; *) false ;; esac
'
for gtk in 3 4; do
  timeout 20 sh "$profile/session.sh" themed python - "$gtk" <<'GTK_THEME'
import gi
import sys
major = int(sys.argv[1])
gi.require_version("Gtk", f"{major}.0")
gi.require_version("Gdk", f"{major}.0")
from gi.repository import Gdk, Gtk
Gtk.init() if major == 4 else Gtk.init([])
window = Gtk.Window()
assert Gtk.Settings.get_default().get_property("gtk-theme-name") == "DarfinOS-Notebook"
settings = Gtk.Settings.get_default()
assert settings.get_property("gtk-icon-theme-name") == "Papirus-Yellow"
assert settings.get_property("gtk-font-name") == "OpenMono 10", settings.get_property("gtk-font-name")
assert settings.get_property("gtk-cursor-theme-name") == "Bibata-NotebookTest"
assert settings.get_property("gtk-cursor-theme-size") == 32
font = window.get_pango_context().get_font_description()
assert font.get_family() == "OpenMono", font.to_string()
if major == 4:
    icons = Gtk.IconTheme.get_for_display(Gdk.Display.get_default())
    path = icons.lookup_icon("folder", None, 48, 1, Gtk.TextDirection.NONE,
                             Gtk.IconLookupFlags(0)).get_file().get_path()
else:
    icons = Gtk.IconTheme.get_default()
    path = icons.lookup_icon("folder", 48, Gtk.IconLookupFlags(0)).get_filename()
from pathlib import Path
assert Path(path).resolve().name == "folder-yellow.svg", path
if major == 3:
    valid, color = window.get_style_context().lookup_color("theme_selected_bg_color")
    assert valid and tuple(round(component * 255) for component in (color.red, color.green, color.blue)) == (255, 203, 46)
window.destroy()
GTK_THEME
done
for qt in 5 6; do
  timeout 20 sh "$profile/session.sh" themed python - "$qt" <<'QT_THEME'
import importlib
import sys
qt = importlib.import_module(f"PyQt{sys.argv[1]}.QtWidgets")
gui = importlib.import_module(f"PyQt{sys.argv[1]}.QtGui")
app = qt.QApplication(["notebook-theme-probe"])
window = qt.QWidget()
assert app.font().family() == "OpenMono", app.font().toString()
assert app.font().pointSize() == 10, app.font().toString()
assert gui.QIcon.themeName() == "Papirus-Yellow", gui.QIcon.themeName()
assert not gui.QIcon.fromTheme("folder").isNull()
assert app.style().objectName().lower() == "kvantum", app.style().objectName()
palette = app.palette()
assert palette.highlight().color().name() == "#ffcb2e", palette.highlight().color().name()
assert palette.window().color().name() == "#20242b", palette.window().color().name()
QT_THEME
done

# Compare the cursor's actual XFixes pixels in every toolkit, including libadwaita.
xdotool mousemove 640 716
toolkit_cursor=$(python tests/i3_notebook_mouse_fixture.py cursor)
toolkit_cursor_matches() {
  local cursor_x cursor_y actual
  read -r cursor_x cursor_y < <(xwininfo -id "$1" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {print x+w-12, y+h-12}')
  xdotool mousemove "$cursor_x" "$cursor_y"
  actual=$(python tests/i3_notebook_mouse_fixture.py cursor)
  [[ "$actual" == "$toolkit_cursor" ]] || {
    printf 'Cursor em %s: %s (esperado %s)\n' "$2" "$actual" "$toolkit_cursor" >&2
    return 1
  }
}

# Use the actual preview-like widgets, not only a symbolic named color.
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then mkdir -p "$DARFINOS_PREVIEW_DIR"; fi
for gtk in 3 4 adw; do
  sh "$profile/session.sh" themed python tests/i3_notebook_theme_fixture.py "$gtk" >"$tmp/gtk-$gtk.log" 2>&1 &
  status_pid=$!
  gtk_title="Notebook GTK$gtk swatches"
  if [[ "$gtk" == adw ]]; then gtk_title="Notebook Adw swatches"; fi
  gtk_visible() { xdotool search --onlyvisible --name "^$gtk_title$" >/dev/null 2>&1; }
  await_result gtk_visible
  gtk_window=$(xdotool search --onlyvisible --name "^$gtk_title$")
  gold_visible() {
    magick import -window "$1" -depth 8 -format %c histogram:info:- >"$tmp/widgets.hist"
    python tests/i3_notebook_color_fixture.py "$tmp/widgets.hist" "$2" 100
  }
  await_result gold_visible "$gtk_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$gtk_window" "$gtk_title"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$gtk_window" "$DARFINOS_PREVIEW_DIR/gtk-$gtk-gold.png"
  fi
  if grep -F 'Theme parsing error' "$tmp/gtk-$gtk.log"; then exit 1; fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Qt uses the real selection/progress/slider drawing, font and folder icon too.
for qt in 5 6; do
  sh "$profile/session.sh" themed python tests/i3_notebook_qt_fixture.py "$qt" >"$tmp/qt-$qt.log" 2>&1 &
  status_pid=$!
  qt_visible() { xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$" >/dev/null 2>&1; }
  await_result qt_visible
  qt_window=$(xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$")
  await_result gold_visible "$qt_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$qt_window" "Qt$qt"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$qt_window" "$DARFINOS_PREVIEW_DIR/qt-$qt-gold.png"
  fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Reproduce the inherited blue KDE palette without changing it on disk.
cat >"$XDG_CONFIG_HOME/kdeglobals" <<'KDE_BLUE'
[Colors:Selection]
BackgroundNormal=23,99,190
[Colors:View]
BackgroundNormal=31,45,72
KDE_BLUE
cat >"$XDG_CONFIG_HOME/dolphinrc" <<'DOLPHIN_BLUE'
[UiSettings]
ColorScheme=BreezeDark
DOLPHIN_BLUE
[[ "$(sh "$profile/session.sh" themed kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 255,203,46 ]]
touch "$HOME/selected-item.txt"
sh "$profile/session.sh" dolphin --select "$HOME/selected-item.txt" >"$tmp/dolphin.log" 2>&1 &
status_pid=$!
dolphin_visible() { xdotool search --onlyvisible --class '^dolphin$' >/dev/null 2>&1; }
await_result dolphin_visible
dolphin_window=$(xdotool search --onlyvisible --class '^dolphin$' | head -1)
await_result gold_visible "$dolphin_window" 160
[[ "$(kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 23,99,190 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window "$dolphin_window" "$DARFINOS_PREVIEW_DIR/dolphin-gold.png"
fi
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Default wallpaper is applied at login, before any user image is selected.
wallpaper_loaded() { xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'; }
await_result wallpaper_loaded
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  mkdir -p "$DARFINOS_PREVIEW_DIR"
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-720p.png"
fi

# Check the actual Polybar payload, including loaded i3, fonts and launchers.
status_ready() {
  grep -Fq 'session.sh" shortcuts' "$tmp/polybar.log" && grep -Fq 'Área de trab' "$tmp/polybar.log" &&
    grep -Fq '󰕾 55%' "$tmp/polybar.log" && grep -Fq '󰍬 35%' "$tmp/polybar.log"
}
polybar -l info -s -c "$profile/polybar.ini" notebook >"$tmp/polybar.log" 2>&1 &
status_pid=$!
await_result status_ready
for action in apps window-list shortcuts wallpaper; do
  grep -Fq "session.sh\" $action:" "$tmp/polybar.log"
done
for font in 'OpenMono Nerd' PowerlineSymbols; do
  grep -F "Loaded font" "$tmp/i3.log" | grep -Fq "$font"
done
if grep -Eq 'Ignoring unmatched character|Unrecognized tag|Unclosed action' "$tmp/i3.log"; then
  cat "$tmp/i3.log" >&2
  exit 1
fi
! grep -Fq 'media play-pause' "$tmp/polybar.log"
printf 'Playing' > "$tmp/player-state"
python tests/i3_notebook_mpris_fixture.py "$tmp/player-state" "$tmp/media-event" &
mpris_pid=$!
media_playing() { grep -Fq 'media play-pause darfinos.test:} 󰏤' "$tmp/polybar.log"; }
await_result media_playing
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/media-720p.png"
fi
sh "$profile/session.sh" media next darfinos.test
[[ "$(cat "$tmp/media-event")" == Next ]]
sh "$profile/session.sh" media previous darfinos.test
[[ "$(cat "$tmp/media-event")" == Previous ]]
sh "$profile/session.sh" media play-pause darfinos.test
media_paused() { grep -Fq 'media play-pause darfinos.test:} 󰐊' "$tmp/polybar.log"; }
await_result media_paused
[[ "$(cat "$tmp/media-event")" == PlayPause ]]
kill "$mpris_pid"
wait "$mpris_pid" || :
mpris_pid=
media_hidden() {
  local line
  line=$(grep -F '%{l}' "$tmp/polybar.log" | tail -1)
  [[ -n "$line" && "$line" != *'media play-pause'* ]]
}
await_result media_hidden
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Click the Apps label, then close the actual Rofi launcher.
xdotool mousemove 35 14 click 1
rofi_visible() { xdotool search --onlyvisible --class rofi >/dev/null 2>&1; }
await_result rofi_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/rofi-720p.png"
fi
xdotool key Escape
rofi_closed() { ! rofi_visible; }
await_result rofi_closed

popup_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$' >/dev/null 2>&1; }
popup_closed() { ! popup_visible; }
popup_y() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | grep -Eq 'Absolute upper-left Y:[[:space:]]+2[89]$'
}
# A root click opens the desktop menu, with no clipping at the bottom right.
xdotool mousemove 1276 715 click 3
await_result popup_visible
context_menu_position() {
  local window
  window=$(xdotool search --onlyvisible --name '^Área de trabalho$' | tail -1) || return 1
  [[ -n "$window" ]] && xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x > 750 && y > 280 && w > 50 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result context_menu_position
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-menu-720p.png"
fi
xdotool key Escape
await_result popup_closed

# Prove the right-click pass-through with an independent X11 application.
python tests/i3_notebook_mouse_fixture.py "$tmp/app-right-click" &
status_pid=$!
find_test_app() {
  test_app=$(xdotool search --onlyvisible --name '^DarfinOS mouse fixture$' | tail -1)
  [[ -n "$test_app" ]]
}
await_result find_test_app
xdotool mousemove --window "$test_app" 55 60 click 3
await_result test -f "$tmp/app-right-click"
popup_closed
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Compare the real X11 cursor pixels on the root, on the bar and in GTK.
cursor_stamp() { python tests/i3_notebook_mouse_fixture.py cursor; }
xdotool mousemove --sync 450 360
root_cursor=$(cursor_stamp)
printf 'Cursor na área de trabalho: %s\n' "$root_cursor"
check_cursor() {
  local actual
  actual=$(cursor_stamp) || return 1
  [[ "$actual" == "$root_cursor" ]] || { printf 'Cursor em %s: %s\n' "$1" "$actual" >&2; return 1; }
}
xdotool mousemove --sync 35 14
await_result check_cursor barra

xdotool key super+F3
await_result popup_visible
await_result popup_y
audio_window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')
xdotool mousemove --sync --window "$audio_window" 35 25
await_result check_cursor popup
# The first available slider gets keyboard focus after the audio backend responds.
# End moves it to 100%; tab to the mic and use Home to verify independence.
audio_output_changed() {
  xdotool key End
  [[ "$(cat "$tmp/sink")" == 1.00 ]]
}
await_result audio_output_changed
[[ "$(cat "$tmp/source")" == 0.35 ]]
xdotool key Tab Tab Home
audio_input_changed() { [[ "$(cat "$tmp/source")" == 0.00 ]]; }
await_result audio_input_changed
[[ "$(cat "$tmp/sink")" == 1.00 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/audio-720p.png"
fi
xdotool key Escape
await_result popup_closed
xdotool key super+F5
await_result popup_visible
calendar_title() { [[ "$(xdotool getwindowname "$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')")" == Calendário ]]; }
await_result calendar_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/calendar-720p.png"
fi
xdotool key Escape
await_result popup_closed
# The power icon is the last module on the right.
xdotool mousemove 1266 14 click 1
await_result popup_visible
session_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Sessão ]]
}
await_result session_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/session-720p.png"
fi
# Navigate from Fechar to Desligar. Cancel first, then explicitly confirm.
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Escape
await_result popup_closed
xdotool key super+F6
await_result session_title
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Shift+Tab Return
await_result test -s "$tmp/power-event"
[[ "$(cat "$tmp/power-event")" == poweroff ]]
await_result popup_closed
# Verify the real Bluetooth module is clickable even with its service disabled.
# No backlight in Xvfb, so bronze on the bar uniquely identifies Bluetooth.
find_bluetooth() {
  bluetooth_x=$(magick import -window root -crop 1280x1+0+3 -depth 8 txt:- |
    awk 'toupper($0) ~ /#BC9859/ {split($1, p, ","); total+=p[1]; count++} END {if (count) print int(total/count); else exit 1}')
}
await_result find_bluetooth
xdotool mousemove "$bluetooth_x" 14 click 1
bluetooth_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Bluetooth ]]
}
await_result bluetooth_title
bluetooth_contained() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x >= 0 && y >= 28 && w > 0 && w <= 370 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result bluetooth_contained
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/bluetooth-off-720p.png"
fi
xdotool key Tab Return
await_result test -f "$tmp/bt-enabled"
await_result bluetooth_contained
xdotool key Escape
await_result popup_closed

fastfetch_output=$(sh "$profile/session.sh" fastfetch --pipe)
[[ "$fastfetch_output" == *Fastfetch* && "$fastfetch_output" == *SYSTEM* ]]
[[ -s "$profile/logo.png" && -s "$XDG_CONFIG_HOME/fastfetch/logo.png" ]]
xdotool key super+F4
fastfetch_visible() { xdotool search --onlyvisible --name '^DarfinOS · Fastfetch$' >/dev/null 2>&1; }
await_result fastfetch_visible
xdotool key super+q
fastfetch_closed() { ! fastfetch_visible; }
await_result fastfetch_closed

# Exercise the real XDG/GTK launch path with two disposable desktop entries.
mkdir -p "$XDG_DATA_HOME/applications"
cat > "$XDG_CONFIG_HOME/mimeapps.list" <<'MIME'
[Default Applications]
x-scheme-handler/http=darfinos-test-browser.desktop;
x-scheme-handler/https=darfinos-test-browser.desktop;
inode/directory=darfinos-test-files.desktop;
MIME
cat > "$XDG_DATA_HOME/applications/darfinos-test-browser.desktop" <<'BROWSER_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test Browser
Exec=touch browser-started
Path=/
NoDisplay=true
MimeType=x-scheme-handler/http;x-scheme-handler/https;
BROWSER_APP
cat > "$XDG_DATA_HOME/applications/darfinos-test-files.desktop" <<'FILES_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test File Manager
Exec=touch files-started
Path=/
NoDisplay=true
MimeType=inode/directory;
FILES_APP
sed -i "s|^Path=/$|Path=$HOME|" "$XDG_DATA_HOME"/applications/*.desktop
xdotool key super+b
await_result test -f "$HOME/browser-started"
sh "$profile/session.sh" files
await_result test -f "$HOME/files-started"
xdotool key super+e
thunar_visible() { xdotool search --onlyvisible --class '^Thunar$' >/dev/null 2>&1; }
await_result thunar_visible
thunar_window=$(xdotool search --onlyvisible --class '^Thunar$' | head -1)
thunar_pid=$(xdotool getwindowpid "$thunar_window")
tr '\0' '\n' <"/proc/$thunar_pid/environ" | grep -Fx 'GTK_THEME=DarfinOS-Notebook'
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/files-720p.png"
fi
i3-msg '[class="^Thunar$"] kill' >/dev/null
bar_mapped

terminal_visible() { xdotool search --onlyvisible --class '^XTerm$' >/dev/null 2>&1; }
xdotool key super+Return
await_result terminal_visible
xdotool key super+shift+0
xdotool key super+0
workspace_focused() {
  i3-msg -t get_workspaces | python -c 'import json, sys; assert any(w["focused"] and w["num"] == int(sys.argv[1]) for w in json.load(sys.stdin))' "$1" 2>/dev/null
}
await_result workspace_focused 10
await_result terminal_visible
xdotool key super+ctrl+Tab
await_result workspace_focused 1
xdotool key super+ctrl+Tab
await_result workspace_focused 10
xdotool key super+shift+q
xdotool key super+1
await_result workspace_focused 1

# Verify task actions and Alt+Tab using separate, ordinary i3 windows.
xterm -T 'Teste A' -name task-a -e sleep 50 &
xterm -T 'Teste B' -name task-b -e sleep 50 &
focused_title() { [[ "$(xdotool getactivewindow getwindowname)" == "$1" ]]; }
task_state() {
  python - "$profile" "$@" <<'STATE'
import sys
sys.path.insert(0, sys.argv[1])
from windows import snapshot
title, key, value = sys.argv[2:]
assert any(w.title == title and bool(getattr(w, key)) == (value == "yes") for w in snapshot())
STATE
}
await_result task_state 'Teste A' hidden no
await_result task_state 'Teste B' hidden no
i3-msg '[instance="^task-a$"] focus' >/dev/null
await_result focused_title 'Teste A'
xdotool keydown Alt_L key Tab
switcher_visible() { xdotool search --onlyvisible --class '^DarfinOSAltTab$' >/dev/null 2>&1; }
await_result switcher_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/alt-tab-720p.png"
fi
xdotool keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab
await_result switcher_visible
xdotool key Escape keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab key Shift+Tab keyup Alt_L
await_result focused_title 'Teste B'
xdotool key super+m
await_result task_state 'Teste B' hidden yes
await_result focused_title 'Teste A'
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating no
await_result focused_title 'Teste B'
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized yes
await_result task_state 'Teste B' floating yes
bar_mapped
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized no
await_result task_state 'Teste B' floating no
xdotool key super+shift+space
await_result task_state 'Teste B' floating yes
xdotool key super+m
await_result task_state 'Teste B' hidden yes
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating yes

# The streamed module exposes only IDs, no titles or shell code from apps.
task_dock_ready() {
  grep -Fq 'session.sh" window-focus ' "$tmp/tasks.log" &&
    grep -Fq 'session.sh" window-list-minimized:' "$tmp/tasks.log"
}
sh "$profile/session.sh" window-dock > "$tmp/tasks.log" &
status_pid=$!
xdotool key super+m
await_result task_dock_ready
i3-msg '[instance="^task-(a|b)$"] kill' >/dev/null
kill "$status_pid"
wait "$status_pid" || :
status_pid=

xdotool key super+F7
settings_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookSettings$' >/dev/null 2>&1; }
await_result settings_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/settings-720p.png"
fi
xdotool key Escape
python - "$profile" <<'PREFERENCES'
import sys
sys.path.insert(0, sys.argv[1])
from settings import DEFAULTS, OVERRIDES, render, write_preferences
data = render(dict(DEFAULTS, inner=12, mouse=False))
write_preferences(data)
assert OVERRIDES.read_text() == data
PREFERENCES
i3 -C -c "$XDG_CONFIG_HOME/i3/config"

# Toggle via the configured keybinding, and verify that a hidden bar can return.
xdotool key super+shift+b
await_result bar_hidden
xdotool key super+shift+b
await_result bar_mapped
[[ "$(xdotool getwindowpid "$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')")" == "$bar_pid" ]]

python - "$profile" <<'WALLPAPER'
import base64
import json
from pathlib import Path
import sys
profile = Path(sys.argv[1])
image = profile / "test wallpaper.png"
image.write_bytes(base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jXioAAAAASUVORK5CYII="))
(profile / "desktop.json").write_text(json.dumps({"wallpaper": str(image)}))
WALLPAPER
python "$profile/desktop.py" desktop-start
xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'

bar_has_height() {
  local window
  window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$') || return 1
  [[ "$window" != *$'\n'* ]] && xwininfo -id "$window" 2>/dev/null | grep -Eq "Height:[[:space:]]+$1$"
}
# X11 can reuse a window ID on restart. Change a visible setting to prove the
# config was actually read again, and ensure a second dock was not created.
sed -i 's/^height = 28px$/height = 32px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 32
sed -i 's/^height = 32px$/height = 28px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 28

# Exercise wheel events on the actual modules with deterministic positions
# independent of the status text, fonts and battery on the test machine.
sed -i -e 's/^modules-left =.*/modules-left = audio brightness/' -e 's/^modules-right =.*/modules-right =/' -e 's/^height = 28px$/height = 29px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 29
printf '0.55\n' > "$tmp/sink"
sleep 0.2
xdotool mousemove 40 14 click 4
await_result grep -Fx 0.60 "$tmp/sink"
xdotool click 5
await_result grep -Fx 0.55 "$tmp/sink"
# The audio prefix, icon and padding take about 70 px in this minimal bar.
xdotool mousemove 100 14 click 4
await_result grep -Fx 65 "$tmp/backlight"
xdotool click 5
await_result grep -Fx 60 "$tmp/backlight"
xdotool click 1
find_brightness_popup() { xdotool search --onlyvisible --name '^Brilho$' >/dev/null 2>&1; }
await_result find_brightness_popup
xdotool key Home
await_result grep -Fx 1 "$tmp/backlight"
xdotool key Escape
await_result popup_closed

pocket_visible() {
  i3-msg -t get_tree | python -c '
import json, sys
def check(node, workspace=""):
    if node["type"] == "workspace":
        workspace = node["name"]
    if "darfinos-pocket" in node.get("marks", []):
        return workspace != "__i3_scratch"
    return any(check(child, workspace) for child in node["nodes"] + node["floating_nodes"])
sys.exit(check(json.load(sys.stdin)) != (sys.argv[1] == "yes"))
' "$1"
}
sh "$profile/session.sh" pocket
await_result pocket_visible yes
sh "$profile/session.sh" pocket
await_result pocket_visible no
sh "$profile/session.sh" pocket
await_result pocket_visible yes

dunst_ready() { [[ "$(dunstctl is-paused 2>/dev/null)" == false ]]; }
await_result dunst_ready
dunstify -a DarfinOS "DarfinOS" "Notificações prontas"
notification_visible() { [[ "$(dunstctl count displayed)" == 1 ]]; }
await_result notification_visible
dunstctl close-all
dunstctl history-pop
await_result notification_visible
dunstctl close-all
dunstctl set-paused true
[[ "$(dunstctl is-paused)" == true ]]
dunstctl set-paused false

# Shared notification center uses the same Dunst state as the bar and shortcuts.
source tests/integration_i3_notebook_notifications.sh

# Background apps remain accessible even when they have no i3 window.
source tests/integration_i3_notebook_tray.sh
echo 'i3 Notebook: X11 720p, Polybar geometry and toggling, cursor image, desktop menu and right-click pass-through, wallpaper, Rofi click, audio and backlight wheel, audio sliders, calendar, session, Fastfetch, XDG launchers, workspace keys, Alt+Tab, media dock, GTK3/GTK4 rendered accents, Qt5/Qt6, themed Dolphin and Thunar, contained Bluetooth popup, window dock, minimize/maximize, graphical preferences, scratchpad and Dunst verified.'
 >&2 || :
    fi
    if [[ -f "$tmp/x11-condition" ]]; then cat "$tmp/x11-condition" >&2; fi
    if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
      mkdir -p "$DARFINOS_PREVIEW_DIR"
      for log in i3.log xvfb.log polybar.log x11-condition bar-geometry cursor-probe.log; do
        [[ ! -f "$tmp/$log" ]] || cp "$tmp/$log" "$DARFINOS_PREVIEW_DIR/$log"
      done
    fi
    tail -n 80 "$tmp/i3.log" "$tmp/xvfb.log" "$tmp/polybar.log" "$tmp/dolphin.log" "$tmp"/gtk-*.log "$tmp"/qt-*.log >&2 || :
    if [[ -f "$tmp/widgets.hist" ]]; then sort -nr "$tmp/widgets.hist" | head -20 >&2 || :; fi
  fi
  [[ -z "$tray_steam_pid" ]] || kill "$tray_steam_pid" 2>/dev/null || :
  [[ -z "$tray_connect_pid" ]] || kill "$tray_connect_pid" 2>/dev/null || :
  [[ -z "$mpris_pid" ]] || kill "$mpris_pid" 2>/dev/null || :
  [[ -z "$status_pid" ]] || kill "$status_pid" 2>/dev/null || :
  [[ -z "$i3_pid" ]] || kill "$i3_pid" 2>/dev/null || :
  [[ -z "$x_pid" ]] || kill "$x_pid" 2>/dev/null || :
  wait || :
  rm -rf "$tmp"
}
trap cleanup EXIT
await_result() {
  for ((i = 0; i < 50; i++)); do
    if "$@"; then return 0; fi
    sleep 0.1
  done
  printf 'Timed out: %s\n' "$*" >&2
  return 1
}

python scripts/papirus_yellow.py
grep -Fx 'Theme=Papirus-Yellow' "$XDG_CONFIG_HOME/kdeglobals"
grep -Fx 'Theme=Papirus-Yellow' "$HOME/.trinity/share/config/kdeglobals"
python darfinos_control.py style i3-notebook --apply --all-files
profile="$XDG_CONFIG_HOME/darfinos/i3-notebook"
i3 -C -c "$XDG_CONFIG_HOME/i3/config"
rofi -no-config -rasi-validate "$profile/rofi.rasi"

Xvfb -displayfd 3 -screen 0 1280x720x24 -nolisten tcp 3>"$tmp/display" >"$tmp/xvfb.log" 2>&1 &
x_pid=$!
await_result test -s "$tmp/display"
export DISPLAY=":$(cat "$tmp/display")"
i3 -c "$XDG_CONFIG_HOME/i3/config" >"$tmp/i3.log" 2>&1 &
i3_pid=$!
wm_ready() { i3-msg -t get_workspaces >/dev/null 2>&1; }
await_result wm_ready
xrandr --current | grep -F '1280x720'
bar_mapped() { xdotool search --onlyvisible --name '^darfinos-notebook-bar$' >/dev/null 2>&1; }
bar_hidden() { ! bar_mapped; }
await_result bar_mapped
bar_window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')
bar_pid=$(xdotool getwindowpid "$bar_window")
xwininfo -id "$bar_window" > "$tmp/bar-geometry"
grep -Eq 'Absolute upper-left Y:[[:space:]]+0$' "$tmp/bar-geometry"
grep -Eq 'Width:[[:space:]]+1280$' "$tmp/bar-geometry"
grep -Eq 'Height:[[:space:]]+28$' "$tmp/bar-geometry"
xprop -id "$bar_window" _NET_WM_WINDOW_TYPE | grep -Fq _NET_WM_WINDOW_TYPE_DOCK
[[ "$(i3-msg -t get_bar_config notebook | python -c 'import json, sys; print(json.load(sys.stdin)["mode"])')" == invisible ]]
cursor_loaded() { xrdb -query | grep -q 'Xcursor.theme:.*Bibata-NotebookTest'; }
await_result cursor_loaded

# Test both GTK versions installed by the runner and the same Qt style
# through two different Qt ABIs. The tests share the real Notebook environment.
dump_xsettings | grep -F 'Net/ThemeName "DarfinOS-Notebook"'
dump_xsettings | grep -F 'Net/IconThemeName "Papirus-Yellow"'
dump_xsettings | grep -F 'Gtk/FontName "OpenMono 10"'
dump_xsettings | grep -F 'Gtk/ApplicationPreferDarkTheme 1'
dump_xsettings | grep -F 'Gtk/CursorThemeName "Bibata-NotebookTest"'
dump_xsettings | grep -F 'Gtk/CursorThemeSize 32'
sh "$profile/session.sh" themed sh -c '
  test "$XCURSOR_THEME" = Bibata-NotebookTest &&
  test "$XCURSOR_SIZE" = 32 &&
  case "$XCURSOR_PATH" in "$XDG_DATA_HOME/icons:"*) true ;; *) false ;; esac
'
for gtk in 3 4; do
  timeout 20 sh "$profile/session.sh" themed python - "$gtk" <<'GTK_THEME'
import gi
import sys
major = int(sys.argv[1])
gi.require_version("Gtk", f"{major}.0")
gi.require_version("Gdk", f"{major}.0")
from gi.repository import Gdk, Gtk
Gtk.init() if major == 4 else Gtk.init([])
window = Gtk.Window()
assert Gtk.Settings.get_default().get_property("gtk-theme-name") == "DarfinOS-Notebook"
settings = Gtk.Settings.get_default()
assert settings.get_property("gtk-icon-theme-name") == "Papirus-Yellow"
assert settings.get_property("gtk-font-name") == "OpenMono 10", settings.get_property("gtk-font-name")
assert settings.get_property("gtk-cursor-theme-name") == "Bibata-NotebookTest"
assert settings.get_property("gtk-cursor-theme-size") == 32
font = window.get_pango_context().get_font_description()
assert font.get_family() == "OpenMono", font.to_string()
if major == 4:
    icons = Gtk.IconTheme.get_for_display(Gdk.Display.get_default())
    path = icons.lookup_icon("folder", None, 48, 1, Gtk.TextDirection.NONE,
                             Gtk.IconLookupFlags(0)).get_file().get_path()
else:
    icons = Gtk.IconTheme.get_default()
    path = icons.lookup_icon("folder", 48, Gtk.IconLookupFlags(0)).get_filename()
from pathlib import Path
assert Path(path).resolve().name == "folder-yellow.svg", path
if major == 3:
    valid, color = window.get_style_context().lookup_color("theme_selected_bg_color")
    assert valid and tuple(round(component * 255) for component in (color.red, color.green, color.blue)) == (255, 203, 46)
window.destroy()
GTK_THEME
done
for qt in 5 6; do
  timeout 20 sh "$profile/session.sh" themed python - "$qt" <<'QT_THEME'
import importlib
import sys
qt = importlib.import_module(f"PyQt{sys.argv[1]}.QtWidgets")
gui = importlib.import_module(f"PyQt{sys.argv[1]}.QtGui")
app = qt.QApplication(["notebook-theme-probe"])
window = qt.QWidget()
assert app.font().family() == "OpenMono", app.font().toString()
assert app.font().pointSize() == 10, app.font().toString()
assert gui.QIcon.themeName() == "Papirus-Yellow", gui.QIcon.themeName()
assert not gui.QIcon.fromTheme("folder").isNull()
assert app.style().objectName().lower() == "kvantum", app.style().objectName()
palette = app.palette()
assert palette.highlight().color().name() == "#ffcb2e", palette.highlight().color().name()
assert palette.window().color().name() == "#20242b", palette.window().color().name()
QT_THEME
done

# Compare the cursor's actual XFixes pixels in every toolkit, including libadwaita.
xdotool mousemove 640 716
toolkit_cursor=$(python tests/i3_notebook_mouse_fixture.py cursor)
toolkit_cursor_matches() {
  local cursor_x cursor_y actual
  read -r cursor_x cursor_y < <(xwininfo -id "$1" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {print x+w-12, y+h-12}')
  xdotool mousemove "$cursor_x" "$cursor_y"
  actual=$(python tests/i3_notebook_mouse_fixture.py cursor)
  [[ "$actual" == "$toolkit_cursor" ]] || {
    printf 'Cursor em %s: %s (esperado %s)\n' "$2" "$actual" "$toolkit_cursor" >&2
    return 1
  }
}

# Use the actual preview-like widgets, not only a symbolic named color.
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then mkdir -p "$DARFINOS_PREVIEW_DIR"; fi
for gtk in 3 4 adw; do
  sh "$profile/session.sh" themed python tests/i3_notebook_theme_fixture.py "$gtk" >"$tmp/gtk-$gtk.log" 2>&1 &
  status_pid=$!
  gtk_title="Notebook GTK$gtk swatches"
  if [[ "$gtk" == adw ]]; then gtk_title="Notebook Adw swatches"; fi
  gtk_visible() { xdotool search --onlyvisible --name "^$gtk_title$" >/dev/null 2>&1; }
  await_result gtk_visible
  gtk_window=$(xdotool search --onlyvisible --name "^$gtk_title$")
  gold_visible() {
    magick import -window "$1" -depth 8 -format %c histogram:info:- >"$tmp/widgets.hist"
    python tests/i3_notebook_color_fixture.py "$tmp/widgets.hist" "$2" 100
  }
  await_result gold_visible "$gtk_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$gtk_window" "$gtk_title"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$gtk_window" "$DARFINOS_PREVIEW_DIR/gtk-$gtk-gold.png"
  fi
  if grep -F 'Theme parsing error' "$tmp/gtk-$gtk.log"; then exit 1; fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Qt uses the real selection/progress/slider drawing, font and folder icon too.
for qt in 5 6; do
  sh "$profile/session.sh" themed python tests/i3_notebook_qt_fixture.py "$qt" >"$tmp/qt-$qt.log" 2>&1 &
  status_pid=$!
  qt_visible() { xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$" >/dev/null 2>&1; }
  await_result qt_visible
  qt_window=$(xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$")
  await_result gold_visible "$qt_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$qt_window" "Qt$qt"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$qt_window" "$DARFINOS_PREVIEW_DIR/qt-$qt-gold.png"
  fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Reproduce the inherited blue KDE palette without changing it on disk.
cat >"$XDG_CONFIG_HOME/kdeglobals" <<'KDE_BLUE'
[Colors:Selection]
BackgroundNormal=23,99,190
[Colors:View]
BackgroundNormal=31,45,72
KDE_BLUE
cat >"$XDG_CONFIG_HOME/dolphinrc" <<'DOLPHIN_BLUE'
[UiSettings]
ColorScheme=BreezeDark
DOLPHIN_BLUE
[[ "$(sh "$profile/session.sh" themed kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 255,203,46 ]]
touch "$HOME/selected-item.txt"
sh "$profile/session.sh" dolphin --select "$HOME/selected-item.txt" >"$tmp/dolphin.log" 2>&1 &
status_pid=$!
dolphin_visible() { xdotool search --onlyvisible --class '^dolphin$' >/dev/null 2>&1; }
await_result dolphin_visible
dolphin_window=$(xdotool search --onlyvisible --class '^dolphin$' | head -1)
await_result gold_visible "$dolphin_window" 160
[[ "$(kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 23,99,190 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window "$dolphin_window" "$DARFINOS_PREVIEW_DIR/dolphin-gold.png"
fi
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Default wallpaper is applied at login, before any user image is selected.
wallpaper_loaded() { xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'; }
await_result wallpaper_loaded
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  mkdir -p "$DARFINOS_PREVIEW_DIR"
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-720p.png"
fi

# Check the actual Polybar payload, including loaded i3, fonts and launchers.
status_ready() {
  grep -Fq 'session.sh" shortcuts' "$tmp/polybar.log" && grep -Fq 'Área de trab' "$tmp/polybar.log" &&
    grep -Fq '󰕾 55%' "$tmp/polybar.log" && grep -Fq '󰍬 35%' "$tmp/polybar.log"
}
polybar -l info -s -c "$profile/polybar.ini" notebook >"$tmp/polybar.log" 2>&1 &
status_pid=$!
await_result status_ready
for action in apps window-list shortcuts wallpaper; do
  grep -Fq "session.sh\" $action:" "$tmp/polybar.log"
done
for font in 'OpenMono Nerd' PowerlineSymbols; do
  grep -F "Loaded font" "$tmp/i3.log" | grep -Fq "$font"
done
if grep -Eq 'Ignoring unmatched character|Unrecognized tag|Unclosed action' "$tmp/i3.log"; then
  cat "$tmp/i3.log" >&2
  exit 1
fi
! grep -Fq 'media play-pause' "$tmp/polybar.log"
printf 'Playing' > "$tmp/player-state"
python tests/i3_notebook_mpris_fixture.py "$tmp/player-state" "$tmp/media-event" &
mpris_pid=$!
media_playing() { grep -Fq 'media play-pause darfinos.test:} 󰏤' "$tmp/polybar.log"; }
await_result media_playing
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/media-720p.png"
fi
sh "$profile/session.sh" media next darfinos.test
[[ "$(cat "$tmp/media-event")" == Next ]]
sh "$profile/session.sh" media previous darfinos.test
[[ "$(cat "$tmp/media-event")" == Previous ]]
sh "$profile/session.sh" media play-pause darfinos.test
media_paused() { grep -Fq 'media play-pause darfinos.test:} 󰐊' "$tmp/polybar.log"; }
await_result media_paused
[[ "$(cat "$tmp/media-event")" == PlayPause ]]
kill "$mpris_pid"
wait "$mpris_pid" || :
mpris_pid=
media_hidden() {
  local line
  line=$(grep -F '%{l}' "$tmp/polybar.log" | tail -1)
  [[ -n "$line" && "$line" != *'media play-pause'* ]]
}
await_result media_hidden
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Click the Apps label, then close the actual Rofi launcher.
xdotool mousemove 35 14 click 1
rofi_visible() { xdotool search --onlyvisible --class rofi >/dev/null 2>&1; }
await_result rofi_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/rofi-720p.png"
fi
xdotool key Escape
rofi_closed() { ! rofi_visible; }
await_result rofi_closed

popup_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$' >/dev/null 2>&1; }
popup_closed() { ! popup_visible; }
popup_y() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | grep -Eq 'Absolute upper-left Y:[[:space:]]+2[89]$'
}
# A root click opens the desktop menu, with no clipping at the bottom right.
xdotool mousemove 1276 715 click 3
await_result popup_visible
context_menu_position() {
  local window
  window=$(xdotool search --onlyvisible --name '^Área de trabalho$' | tail -1) || return 1
  [[ -n "$window" ]] && xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x > 750 && y > 280 && w > 50 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result context_menu_position
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-menu-720p.png"
fi
xdotool key Escape
await_result popup_closed

# Prove the right-click pass-through with an independent X11 application.
python tests/i3_notebook_mouse_fixture.py "$tmp/app-right-click" &
status_pid=$!
find_test_app() {
  test_app=$(xdotool search --onlyvisible --name '^DarfinOS mouse fixture$' | tail -1)
  [[ -n "$test_app" ]]
}
await_result find_test_app
xdotool mousemove --window "$test_app" 55 60 click 3
await_result test -f "$tmp/app-right-click"
popup_closed
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Compare the real X11 cursor pixels on the root, on the bar and in GTK.
cursor_stamp() { python tests/i3_notebook_mouse_fixture.py cursor; }
xdotool mousemove --sync 450 360
root_cursor=$(cursor_stamp)
printf 'Cursor na área de trabalho: %s\n' "$root_cursor"
check_cursor() {
  local actual
  actual=$(cursor_stamp) || return 1
  [[ "$actual" == "$root_cursor" ]] || { printf 'Cursor em %s: %s\n' "$1" "$actual" >&2; return 1; }
}
xdotool mousemove --sync 35 14
await_result check_cursor barra

xdotool key super+F3
await_result popup_visible
await_result popup_y
audio_window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')
xdotool mousemove --sync --window "$audio_window" 35 25
await_result check_cursor popup
# The first available slider gets keyboard focus after the audio backend responds.
# End moves it to 100%; tab to the mic and use Home to verify independence.
audio_output_changed() {
  xdotool key End
  [[ "$(cat "$tmp/sink")" == 1.00 ]]
}
await_result audio_output_changed
[[ "$(cat "$tmp/source")" == 0.35 ]]
xdotool key Tab Tab Home
audio_input_changed() { [[ "$(cat "$tmp/source")" == 0.00 ]]; }
await_result audio_input_changed
[[ "$(cat "$tmp/sink")" == 1.00 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/audio-720p.png"
fi
xdotool key Escape
await_result popup_closed
xdotool key super+F5
await_result popup_visible
calendar_title() { [[ "$(xdotool getwindowname "$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')")" == Calendário ]]; }
await_result calendar_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/calendar-720p.png"
fi
xdotool key Escape
await_result popup_closed
# The power icon is the last module on the right.
xdotool mousemove 1266 14 click 1
await_result popup_visible
session_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Sessão ]]
}
await_result session_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/session-720p.png"
fi
# Navigate from Fechar to Desligar. Cancel first, then explicitly confirm.
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Escape
await_result popup_closed
xdotool key super+F6
await_result session_title
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Shift+Tab Return
await_result test -s "$tmp/power-event"
[[ "$(cat "$tmp/power-event")" == poweroff ]]
await_result popup_closed
# Verify the real Bluetooth module is clickable even with its service disabled.
# No backlight in Xvfb, so bronze on the bar uniquely identifies Bluetooth.
find_bluetooth() {
  bluetooth_x=$(magick import -window root -crop 1280x1+0+3 -depth 8 txt:- |
    awk 'toupper($0) ~ /#BC9859/ {split($1, p, ","); total+=p[1]; count++} END {if (count) print int(total/count); else exit 1}')
}
await_result find_bluetooth
xdotool mousemove "$bluetooth_x" 14 click 1
bluetooth_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Bluetooth ]]
}
await_result bluetooth_title
bluetooth_contained() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x >= 0 && y >= 28 && w > 0 && w <= 370 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result bluetooth_contained
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/bluetooth-off-720p.png"
fi
xdotool key Tab Return
await_result test -f "$tmp/bt-enabled"
await_result bluetooth_contained
xdotool key Escape
await_result popup_closed

fastfetch_output=$(sh "$profile/session.sh" fastfetch --pipe)
[[ "$fastfetch_output" == *Fastfetch* && "$fastfetch_output" == *SYSTEM* ]]
[[ -s "$profile/logo.png" && -s "$XDG_CONFIG_HOME/fastfetch/logo.png" ]]
xdotool key super+F4
fastfetch_visible() { xdotool search --onlyvisible --name '^DarfinOS · Fastfetch$' >/dev/null 2>&1; }
await_result fastfetch_visible
xdotool key super+q
fastfetch_closed() { ! fastfetch_visible; }
await_result fastfetch_closed

# Exercise the real XDG/GTK launch path with two disposable desktop entries.
mkdir -p "$XDG_DATA_HOME/applications"
cat > "$XDG_CONFIG_HOME/mimeapps.list" <<'MIME'
[Default Applications]
x-scheme-handler/http=darfinos-test-browser.desktop;
x-scheme-handler/https=darfinos-test-browser.desktop;
inode/directory=darfinos-test-files.desktop;
MIME
cat > "$XDG_DATA_HOME/applications/darfinos-test-browser.desktop" <<'BROWSER_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test Browser
Exec=touch browser-started
Path=/
NoDisplay=true
MimeType=x-scheme-handler/http;x-scheme-handler/https;
BROWSER_APP
cat > "$XDG_DATA_HOME/applications/darfinos-test-files.desktop" <<'FILES_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test File Manager
Exec=touch files-started
Path=/
NoDisplay=true
MimeType=inode/directory;
FILES_APP
sed -i "s|^Path=/$|Path=$HOME|" "$XDG_DATA_HOME"/applications/*.desktop
xdotool key super+b
await_result test -f "$HOME/browser-started"
sh "$profile/session.sh" files
await_result test -f "$HOME/files-started"
xdotool key super+e
thunar_visible() { xdotool search --onlyvisible --class '^Thunar$' >/dev/null 2>&1; }
await_result thunar_visible
thunar_window=$(xdotool search --onlyvisible --class '^Thunar$' | head -1)
thunar_pid=$(xdotool getwindowpid "$thunar_window")
tr '\0' '\n' <"/proc/$thunar_pid/environ" | grep -Fx 'GTK_THEME=DarfinOS-Notebook'
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/files-720p.png"
fi
i3-msg '[class="^Thunar$"] kill' >/dev/null
bar_mapped

terminal_visible() { xdotool search --onlyvisible --class '^XTerm$' >/dev/null 2>&1; }
xdotool key super+Return
await_result terminal_visible
xdotool key super+shift+0
xdotool key super+0
workspace_focused() {
  i3-msg -t get_workspaces | python -c 'import json, sys; assert any(w["focused"] and w["num"] == int(sys.argv[1]) for w in json.load(sys.stdin))' "$1" 2>/dev/null
}
await_result workspace_focused 10
await_result terminal_visible
xdotool key super+ctrl+Tab
await_result workspace_focused 1
xdotool key super+ctrl+Tab
await_result workspace_focused 10
xdotool key super+shift+q
xdotool key super+1
await_result workspace_focused 1

# Verify task actions and Alt+Tab using separate, ordinary i3 windows.
xterm -T 'Teste A' -name task-a -e sleep 50 &
xterm -T 'Teste B' -name task-b -e sleep 50 &
focused_title() { [[ "$(xdotool getactivewindow getwindowname)" == "$1" ]]; }
task_state() {
  python - "$profile" "$@" <<'STATE'
import sys
sys.path.insert(0, sys.argv[1])
from windows import snapshot
title, key, value = sys.argv[2:]
assert any(w.title == title and bool(getattr(w, key)) == (value == "yes") for w in snapshot())
STATE
}
await_result task_state 'Teste A' hidden no
await_result task_state 'Teste B' hidden no
i3-msg '[instance="^task-a$"] focus' >/dev/null
await_result focused_title 'Teste A'
xdotool keydown Alt_L key Tab
switcher_visible() { xdotool search --onlyvisible --class '^DarfinOSAltTab$' >/dev/null 2>&1; }
await_result switcher_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/alt-tab-720p.png"
fi
xdotool keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab
await_result switcher_visible
xdotool key Escape keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab key Shift+Tab keyup Alt_L
await_result focused_title 'Teste B'
xdotool key super+m
await_result task_state 'Teste B' hidden yes
await_result focused_title 'Teste A'
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating no
await_result focused_title 'Teste B'
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized yes
await_result task_state 'Teste B' floating yes
bar_mapped
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized no
await_result task_state 'Teste B' floating no
xdotool key super+shift+space
await_result task_state 'Teste B' floating yes
xdotool key super+m
await_result task_state 'Teste B' hidden yes
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating yes

# The streamed module exposes only IDs, no titles or shell code from apps.
task_dock_ready() {
  grep -Fq 'session.sh" window-focus ' "$tmp/tasks.log" &&
    grep -Fq 'session.sh" window-list-minimized:' "$tmp/tasks.log"
}
sh "$profile/session.sh" window-dock > "$tmp/tasks.log" &
status_pid=$!
xdotool key super+m
await_result task_dock_ready
i3-msg '[instance="^task-(a|b)$"] kill' >/dev/null
kill "$status_pid"
wait "$status_pid" || :
status_pid=

xdotool key super+F7
settings_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookSettings$' >/dev/null 2>&1; }
await_result settings_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/settings-720p.png"
fi
xdotool key Escape
python - "$profile" <<'PREFERENCES'
import sys
sys.path.insert(0, sys.argv[1])
from settings import DEFAULTS, OVERRIDES, render, write_preferences
data = render(dict(DEFAULTS, inner=12, mouse=False))
write_preferences(data)
assert OVERRIDES.read_text() == data
PREFERENCES
i3 -C -c "$XDG_CONFIG_HOME/i3/config"

# Toggle via the configured keybinding, and verify that a hidden bar can return.
xdotool key super+shift+b
await_result bar_hidden
xdotool key super+shift+b
await_result bar_mapped
[[ "$(xdotool getwindowpid "$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')")" == "$bar_pid" ]]

python - "$profile" <<'WALLPAPER'
import base64
import json
from pathlib import Path
import sys
profile = Path(sys.argv[1])
image = profile / "test wallpaper.png"
image.write_bytes(base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jXioAAAAASUVORK5CYII="))
(profile / "desktop.json").write_text(json.dumps({"wallpaper": str(image)}))
WALLPAPER
python "$profile/desktop.py" desktop-start
xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'

bar_has_height() {
  local window
  window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$') || return 1
  [[ "$window" != *$'\n'* ]] && xwininfo -id "$window" 2>/dev/null | grep -Eq "Height:[[:space:]]+$1$"
}
# X11 can reuse a window ID on restart. Change a visible setting to prove the
# config was actually read again, and ensure a second dock was not created.
sed -i 's/^height = 28px$/height = 32px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 32
sed -i 's/^height = 32px$/height = 28px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 28

# Exercise wheel events on the actual modules with deterministic positions
# independent of the status text, fonts and battery on the test machine.
sed -i -e 's/^modules-left =.*/modules-left = audio brightness/' -e 's/^modules-right =.*/modules-right =/' -e 's/^height = 28px$/height = 29px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 29
printf '0.55\n' > "$tmp/sink"
sleep 0.2
xdotool mousemove 40 14 click 4
await_result grep -Fx 0.60 "$tmp/sink"
xdotool click 5
await_result grep -Fx 0.55 "$tmp/sink"
# The audio prefix, icon and padding take about 70 px in this minimal bar.
xdotool mousemove 100 14 click 4
await_result grep -Fx 65 "$tmp/backlight"
xdotool click 5
await_result grep -Fx 60 "$tmp/backlight"
xdotool click 1
find_brightness_popup() { xdotool search --onlyvisible --name '^Brilho$' >/dev/null 2>&1; }
await_result find_brightness_popup
xdotool key Home
await_result grep -Fx 1 "$tmp/backlight"
xdotool key Escape
await_result popup_closed

pocket_visible() {
  i3-msg -t get_tree | python -c '
import json, sys
def check(node, workspace=""):
    if node["type"] == "workspace":
        workspace = node["name"]
    if "darfinos-pocket" in node.get("marks", []):
        return workspace != "__i3_scratch"
    return any(check(child, workspace) for child in node["nodes"] + node["floating_nodes"])
sys.exit(check(json.load(sys.stdin)) != (sys.argv[1] == "yes"))
' "$1"
}
sh "$profile/session.sh" pocket
await_result pocket_visible yes
sh "$profile/session.sh" pocket
await_result pocket_visible no
sh "$profile/session.sh" pocket
await_result pocket_visible yes

dunst_ready() { [[ "$(dunstctl is-paused 2>/dev/null)" == false ]]; }
await_result dunst_ready
dunstify -a DarfinOS "DarfinOS" "Notificações prontas"
notification_visible() { [[ "$(dunstctl count displayed)" == 1 ]]; }
await_result notification_visible
dunstctl close-all
dunstctl history-pop
await_result notification_visible
dunstctl close-all
dunstctl set-paused true
[[ "$(dunstctl is-paused)" == true ]]
dunstctl set-paused false

# Shared notification center uses the same Dunst state as the bar and shortcuts.
source tests/integration_i3_notebook_notifications.sh

# Background apps remain accessible even when they have no i3 window.
source tests/integration_i3_notebook_tray.sh
echo 'i3 Notebook: X11 720p, Polybar geometry and toggling, cursor image, desktop menu and right-click pass-through, wallpaper, Rofi click, audio and backlight wheel, audio sliders, calendar, session, Fastfetch, XDG launchers, workspace keys, Alt+Tab, media dock, GTK3/GTK4 rendered accents, Qt5/Qt6, themed Dolphin and Thunar, contained Bluetooth popup, window dock, minimize/maximize, graphical preferences, scratchpad and Dunst verified.'
)
bar_pid=$(xdotool getwindowpid "$bar_window")
xwininfo -id "$bar_window" > "$tmp/bar-geometry"
grep -Eq 'Absolute upper-left Y:[[:space:]]+0$' "$tmp/bar-geometry"
grep -Eq 'Width:[[:space:]]+1280$' "$tmp/bar-geometry"
grep -Eq 'Height:[[:space:]]+28$' "$tmp/bar-geometry"
xprop -id "$bar_window" _NET_WM_WINDOW_TYPE | grep -Fq _NET_WM_WINDOW_TYPE_DOCK
[[ "$(i3-msg -t get_bar_config notebook | python -c 'import json, sys; print(json.load(sys.stdin)["mode"])')" == invisible ]]
cursor_loaded() { xrdb -query | grep -q 'Xcursor.theme:.*Bibata-NotebookTest'; }
await_result cursor_loaded

# Test both GTK versions installed by the runner and the same Qt style
# through two different Qt ABIs. The tests share the real Notebook environment.
dump_xsettings | grep -F 'Net/ThemeName "DarfinOS-Notebook"'
dump_xsettings | grep -F 'Net/IconThemeName "Papirus-Yellow"'
dump_xsettings | grep -F 'Gtk/FontName "OpenMono 10"'
dump_xsettings | grep -F 'Gtk/ApplicationPreferDarkTheme 1'
dump_xsettings | grep -F 'Gtk/CursorThemeName "Bibata-NotebookTest"'
dump_xsettings | grep -F 'Gtk/CursorThemeSize 32'
sh "$profile/session.sh" themed sh -c '
  test "$XCURSOR_THEME" = Bibata-NotebookTest &&
  test "$XCURSOR_SIZE" = 32 &&
  case "$XCURSOR_PATH" in "$XDG_DATA_HOME/icons:"*) true ;; *) false ;; esac
'
for gtk in 3 4; do
  timeout 20 sh "$profile/session.sh" themed python - "$gtk" <<'GTK_THEME'
import gi
import sys
major = int(sys.argv[1])
gi.require_version("Gtk", f"{major}.0")
gi.require_version("Gdk", f"{major}.0")
from gi.repository import Gdk, Gtk
Gtk.init() if major == 4 else Gtk.init([])
window = Gtk.Window()
assert Gtk.Settings.get_default().get_property("gtk-theme-name") == "DarfinOS-Notebook"
settings = Gtk.Settings.get_default()
assert settings.get_property("gtk-icon-theme-name") == "Papirus-Yellow"
assert settings.get_property("gtk-font-name") == "OpenMono 10", settings.get_property("gtk-font-name")
assert settings.get_property("gtk-cursor-theme-name") == "Bibata-NotebookTest"
assert settings.get_property("gtk-cursor-theme-size") == 32
font = window.get_pango_context().get_font_description()
assert font.get_family() == "OpenMono", font.to_string()
if major == 4:
    icons = Gtk.IconTheme.get_for_display(Gdk.Display.get_default())
    path = icons.lookup_icon("folder", None, 48, 1, Gtk.TextDirection.NONE,
                             Gtk.IconLookupFlags(0)).get_file().get_path()
else:
    icons = Gtk.IconTheme.get_default()
    path = icons.lookup_icon("folder", 48, Gtk.IconLookupFlags(0)).get_filename()
from pathlib import Path
assert Path(path).resolve().name == "folder-yellow.svg", path
if major == 3:
    valid, color = window.get_style_context().lookup_color("theme_selected_bg_color")
    assert valid and tuple(round(component * 255) for component in (color.red, color.green, color.blue)) == (255, 203, 46)
window.destroy()
GTK_THEME
done
for qt in 5 6; do
  timeout 20 sh "$profile/session.sh" themed python - "$qt" <<'QT_THEME'
import importlib
import sys
qt = importlib.import_module(f"PyQt{sys.argv[1]}.QtWidgets")
gui = importlib.import_module(f"PyQt{sys.argv[1]}.QtGui")
app = qt.QApplication(["notebook-theme-probe"])
window = qt.QWidget()
assert app.font().family() == "OpenMono", app.font().toString()
assert app.font().pointSize() == 10, app.font().toString()
assert gui.QIcon.themeName() == "Papirus-Yellow", gui.QIcon.themeName()
assert not gui.QIcon.fromTheme("folder").isNull()
assert app.style().objectName().lower() == "kvantum", app.style().objectName()
palette = app.palette()
assert palette.highlight().color().name() == "#ffcb2e", palette.highlight().color().name()
assert palette.window().color().name() == "#20242b", palette.window().color().name()
QT_THEME
done

# Compare the cursor's actual XFixes pixels in every toolkit, including libadwaita.
xdotool mousemove 640 716
toolkit_cursor=$(python tests/i3_notebook_mouse_fixture.py cursor)
toolkit_cursor_matches() {
  local cursor_x cursor_y actual
  read -r cursor_x cursor_y < <(xwininfo -id "$1" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {print x+w-12, y+h-12}')
  xdotool mousemove "$cursor_x" "$cursor_y"
  actual=$(python tests/i3_notebook_mouse_fixture.py cursor)
  [[ "$actual" == "$toolkit_cursor" ]] || {
    printf 'Cursor em %s: %s (esperado %s)\n' "$2" "$actual" "$toolkit_cursor" >&2
    return 1
  }
}

# Use the actual preview-like widgets, not only a symbolic named color.
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then mkdir -p "$DARFINOS_PREVIEW_DIR"; fi
for gtk in 3 4 adw; do
  sh "$profile/session.sh" themed python tests/i3_notebook_theme_fixture.py "$gtk" >"$tmp/gtk-$gtk.log" 2>&1 &
  status_pid=$!
  gtk_title="Notebook GTK$gtk swatches"
  if [[ "$gtk" == adw ]]; then gtk_title="Notebook Adw swatches"; fi
  gtk_visible() { xdotool search --onlyvisible --name "^$gtk_title$" >/dev/null 2>&1; }
  await_result gtk_visible
  gtk_window=$(xdotool search --onlyvisible --name "^$gtk_title$")
  gold_visible() {
    magick import -window "$1" -depth 8 -format %c histogram:info:- >"$tmp/widgets.hist"
    python tests/i3_notebook_color_fixture.py "$tmp/widgets.hist" "$2" 100
  }
  await_result gold_visible "$gtk_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$gtk_window" "$gtk_title"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$gtk_window" "$DARFINOS_PREVIEW_DIR/gtk-$gtk-gold.png"
  fi
  if grep -F 'Theme parsing error' "$tmp/gtk-$gtk.log"; then exit 1; fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Qt uses the real selection/progress/slider drawing, font and folder icon too.
for qt in 5 6; do
  sh "$profile/session.sh" themed python tests/i3_notebook_qt_fixture.py "$qt" >"$tmp/qt-$qt.log" 2>&1 &
  status_pid=$!
  qt_visible() { xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$" >/dev/null 2>&1; }
  await_result qt_visible
  qt_window=$(xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$")
  await_result gold_visible "$qt_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$qt_window" "Qt$qt"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$qt_window" "$DARFINOS_PREVIEW_DIR/qt-$qt-gold.png"
  fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Reproduce the inherited blue KDE palette without changing it on disk.
cat >"$XDG_CONFIG_HOME/kdeglobals" <<'KDE_BLUE'
[Colors:Selection]
BackgroundNormal=23,99,190
[Colors:View]
BackgroundNormal=31,45,72
KDE_BLUE
cat >"$XDG_CONFIG_HOME/dolphinrc" <<'DOLPHIN_BLUE'
[UiSettings]
ColorScheme=BreezeDark
DOLPHIN_BLUE
[[ "$(sh "$profile/session.sh" themed kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 255,203,46 ]]
touch "$HOME/selected-item.txt"
sh "$profile/session.sh" dolphin --select "$HOME/selected-item.txt" >"$tmp/dolphin.log" 2>&1 &
status_pid=$!
dolphin_visible() { xdotool search --onlyvisible --class '^dolphin$' >/dev/null 2>&1; }
await_result dolphin_visible
dolphin_window=$(xdotool search --onlyvisible --class '^dolphin$' | head -1)
await_result gold_visible "$dolphin_window" 160
[[ "$(kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 23,99,190 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window "$dolphin_window" "$DARFINOS_PREVIEW_DIR/dolphin-gold.png"
fi
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Default wallpaper is applied at login, before any user image is selected.
wallpaper_loaded() { xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'; }
await_result wallpaper_loaded
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  mkdir -p "$DARFINOS_PREVIEW_DIR"
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-720p.png"
fi

# Check the actual Polybar payload, including loaded i3, fonts and launchers.
status_ready() {
  grep -Fq 'session.sh" shortcuts' "$tmp/polybar.log" && grep -Fq 'Área de trab' "$tmp/polybar.log" &&
    grep -Fq '󰕾 55%' "$tmp/polybar.log" && grep -Fq '󰍬 35%' "$tmp/polybar.log"
}
polybar -l info -s -c "$profile/polybar.ini" notebook >"$tmp/polybar.log" 2>&1 &
status_pid=$!
await_result status_ready
for action in apps window-list shortcuts wallpaper; do
  grep -Fq "session.sh\" $action:" "$tmp/polybar.log"
done
for font in 'OpenMono Nerd' PowerlineSymbols; do
  grep -F "Loaded font" "$tmp/i3.log" | grep -Fq "$font"
done
if grep -Eq 'Ignoring unmatched character|Unrecognized tag|Unclosed action' "$tmp/i3.log"; then
  cat "$tmp/i3.log" >&2
  exit 1
fi
! grep -Fq 'media play-pause' "$tmp/polybar.log"
printf 'Playing' > "$tmp/player-state"
python tests/i3_notebook_mpris_fixture.py "$tmp/player-state" "$tmp/media-event" &
mpris_pid=$!
media_playing() { grep -Fq 'media play-pause darfinos.test:} 󰏤' "$tmp/polybar.log"; }
await_result media_playing
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/media-720p.png"
fi
sh "$profile/session.sh" media next darfinos.test
[[ "$(cat "$tmp/media-event")" == Next ]]
sh "$profile/session.sh" media previous darfinos.test
[[ "$(cat "$tmp/media-event")" == Previous ]]
sh "$profile/session.sh" media play-pause darfinos.test
media_paused() { grep -Fq 'media play-pause darfinos.test:} 󰐊' "$tmp/polybar.log"; }
await_result media_paused
[[ "$(cat "$tmp/media-event")" == PlayPause ]]
kill "$mpris_pid"
wait "$mpris_pid" || :
mpris_pid=
media_hidden() {
  local line
  line=$(grep -F '%{l}' "$tmp/polybar.log" | tail -1)
  [[ -n "$line" && "$line" != *'media play-pause'* ]]
}
await_result media_hidden
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Click the Apps label, then close the actual Rofi launcher.
xdotool mousemove 35 14 click 1
rofi_visible() { xdotool search --onlyvisible --class rofi >/dev/null 2>&1; }
await_result rofi_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/rofi-720p.png"
fi
xdotool key Escape
rofi_closed() { ! rofi_visible; }
await_result rofi_closed

popup_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$' >/dev/null 2>&1; }
popup_closed() { ! popup_visible; }
popup_y() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | grep -Eq 'Absolute upper-left Y:[[:space:]]+2[89]$'
}
# A root click opens the desktop menu, with no clipping at the bottom right.
xdotool mousemove 1276 715 click 3
await_result popup_visible
context_menu_position() {
  local window
  window=$(xdotool search --onlyvisible --name '^Área de trabalho$' | tail -1) || return 1
  [[ -n "$window" ]] && xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x > 750 && y > 280 && w > 50 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result context_menu_position
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-menu-720p.png"
fi
xdotool key Escape
await_result popup_closed

# Prove the right-click pass-through with an independent X11 application.
python tests/i3_notebook_mouse_fixture.py "$tmp/app-right-click" &
status_pid=$!
find_test_app() {
  test_app=$(xdotool search --onlyvisible --name '^DarfinOS mouse fixture$' | tail -1)
  [[ -n "$test_app" ]]
}
await_result find_test_app
xdotool mousemove --window "$test_app" 55 60 click 3
await_result test -f "$tmp/app-right-click"
popup_closed
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Compare the real X11 cursor pixels on the root, on the bar and in GTK.
cursor_stamp() { python tests/i3_notebook_mouse_fixture.py cursor; }
xdotool mousemove --sync 450 360
root_cursor=$(cursor_stamp)
printf 'Cursor na área de trabalho: %s\n' "$root_cursor"
check_cursor() {
  local actual
  actual=$(cursor_stamp) || return 1
  [[ "$actual" == "$root_cursor" ]] || { printf 'Cursor em %s: %s\n' "$1" "$actual" >&2; return 1; }
}
xdotool mousemove --sync 35 14
await_result check_cursor barra

xdotool key super+F3
await_result popup_visible
await_result popup_y
audio_window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')
xdotool mousemove --sync --window "$audio_window" 35 25
await_result check_cursor popup
# The first available slider gets keyboard focus after the audio backend responds.
# End moves it to 100%; tab to the mic and use Home to verify independence.
audio_output_changed() {
  xdotool key End
  [[ "$(cat "$tmp/sink")" == 1.00 ]]
}
await_result audio_output_changed
[[ "$(cat "$tmp/source")" == 0.35 ]]
xdotool key Tab Tab Home
audio_input_changed() { [[ "$(cat "$tmp/source")" == 0.00 ]]; }
await_result audio_input_changed
[[ "$(cat "$tmp/sink")" == 1.00 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/audio-720p.png"
fi
xdotool key Escape
await_result popup_closed
xdotool key super+F5
await_result popup_visible
calendar_title() { [[ "$(xdotool getwindowname "$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')")" == Calendário ]]; }
await_result calendar_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/calendar-720p.png"
fi
xdotool key Escape
await_result popup_closed
# The power icon is the last module on the right.
xdotool mousemove 1266 14 click 1
await_result popup_visible
session_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Sessão ]]
}
await_result session_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/session-720p.png"
fi
# Navigate from Fechar to Desligar. Cancel first, then explicitly confirm.
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Escape
await_result popup_closed
xdotool key super+F6
await_result session_title
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Shift+Tab Return
await_result test -s "$tmp/power-event"
[[ "$(cat "$tmp/power-event")" == poweroff ]]
await_result popup_closed
# Verify the real Bluetooth module is clickable even with its service disabled.
# No backlight in Xvfb, so bronze on the bar uniquely identifies Bluetooth.
find_bluetooth() {
  bluetooth_x=$(magick import -window root -crop 1280x1+0+3 -depth 8 txt:- |
    awk 'toupper($0) ~ /#BC9859/ {split($1, p, ","); total+=p[1]; count++} END {if (count) print int(total/count); else exit 1}')
}
await_result find_bluetooth
xdotool mousemove "$bluetooth_x" 14 click 1
bluetooth_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Bluetooth ]]
}
await_result bluetooth_title
bluetooth_contained() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x >= 0 && y >= 28 && w > 0 && w <= 370 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result bluetooth_contained
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/bluetooth-off-720p.png"
fi
xdotool key Tab Return
await_result test -f "$tmp/bt-enabled"
await_result bluetooth_contained
xdotool key Escape
await_result popup_closed

fastfetch_output=$(sh "$profile/session.sh" fastfetch --pipe)
[[ "$fastfetch_output" == *Fastfetch* && "$fastfetch_output" == *SYSTEM* ]]
[[ -s "$profile/logo.png" && -s "$XDG_CONFIG_HOME/fastfetch/logo.png" ]]
xdotool key super+F4
fastfetch_visible() { xdotool search --onlyvisible --name '^DarfinOS · Fastfetch$' >/dev/null 2>&1; }
await_result fastfetch_visible
xdotool key super+q
fastfetch_closed() { ! fastfetch_visible; }
await_result fastfetch_closed

# Exercise the real XDG/GTK launch path with two disposable desktop entries.
mkdir -p "$XDG_DATA_HOME/applications"
cat > "$XDG_CONFIG_HOME/mimeapps.list" <<'MIME'
[Default Applications]
x-scheme-handler/http=darfinos-test-browser.desktop;
x-scheme-handler/https=darfinos-test-browser.desktop;
inode/directory=darfinos-test-files.desktop;
MIME
cat > "$XDG_DATA_HOME/applications/darfinos-test-browser.desktop" <<'BROWSER_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test Browser
Exec=touch browser-started
Path=/
NoDisplay=true
MimeType=x-scheme-handler/http;x-scheme-handler/https;
BROWSER_APP
cat > "$XDG_DATA_HOME/applications/darfinos-test-files.desktop" <<'FILES_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test File Manager
Exec=touch files-started
Path=/
NoDisplay=true
MimeType=inode/directory;
FILES_APP
sed -i "s|^Path=/$|Path=$HOME|" "$XDG_DATA_HOME"/applications/*.desktop
xdotool key super+b
await_result test -f "$HOME/browser-started"
sh "$profile/session.sh" files
await_result test -f "$HOME/files-started"
xdotool key super+e
thunar_visible() { xdotool search --onlyvisible --class '^Thunar$' >/dev/null 2>&1; }
await_result thunar_visible
thunar_window=$(xdotool search --onlyvisible --class '^Thunar$' | head -1)
thunar_pid=$(xdotool getwindowpid "$thunar_window")
tr '\0' '\n' <"/proc/$thunar_pid/environ" | grep -Fx 'GTK_THEME=DarfinOS-Notebook'
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/files-720p.png"
fi
i3-msg '[class="^Thunar$"] kill' >/dev/null
bar_mapped

terminal_visible() { xdotool search --onlyvisible --class '^XTerm$' >/dev/null 2>&1; }
xdotool key super+Return
await_result terminal_visible
xdotool key super+shift+0
xdotool key super+0
workspace_focused() {
  i3-msg -t get_workspaces | python -c 'import json, sys; assert any(w["focused"] and w["num"] == int(sys.argv[1]) for w in json.load(sys.stdin))' "$1" 2>/dev/null
}
await_result workspace_focused 10
await_result terminal_visible
xdotool key super+ctrl+Tab
await_result workspace_focused 1
xdotool key super+ctrl+Tab
await_result workspace_focused 10
xdotool key super+shift+q
xdotool key super+1
await_result workspace_focused 1

# Verify task actions and Alt+Tab using separate, ordinary i3 windows.
xterm -T 'Teste A' -name task-a -e sleep 50 &
xterm -T 'Teste B' -name task-b -e sleep 50 &
focused_title() { [[ "$(xdotool getactivewindow getwindowname)" == "$1" ]]; }
task_state() {
  python - "$profile" "$@" <<'STATE'
import sys
sys.path.insert(0, sys.argv[1])
from windows import snapshot
title, key, value = sys.argv[2:]
assert any(w.title == title and bool(getattr(w, key)) == (value == "yes") for w in snapshot())
STATE
}
await_result task_state 'Teste A' hidden no
await_result task_state 'Teste B' hidden no
i3-msg '[instance="^task-a$"] focus' >/dev/null
await_result focused_title 'Teste A'
xdotool keydown Alt_L key Tab
switcher_visible() { xdotool search --onlyvisible --class '^DarfinOSAltTab$' >/dev/null 2>&1; }
await_result switcher_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/alt-tab-720p.png"
fi
xdotool keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab
await_result switcher_visible
xdotool key Escape keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab key Shift+Tab keyup Alt_L
await_result focused_title 'Teste B'
xdotool key super+m
await_result task_state 'Teste B' hidden yes
await_result focused_title 'Teste A'
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating no
await_result focused_title 'Teste B'
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized yes
await_result task_state 'Teste B' floating yes
bar_mapped
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized no
await_result task_state 'Teste B' floating no
xdotool key super+shift+space
await_result task_state 'Teste B' floating yes
xdotool key super+m
await_result task_state 'Teste B' hidden yes
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating yes

# The streamed module exposes only IDs, no titles or shell code from apps.
task_dock_ready() {
  grep -Fq 'session.sh" window-focus ' "$tmp/tasks.log" &&
    grep -Fq 'session.sh" window-list-minimized:' "$tmp/tasks.log"
}
sh "$profile/session.sh" window-dock > "$tmp/tasks.log" &
status_pid=$!
xdotool key super+m
await_result task_dock_ready
i3-msg '[instance="^task-(a|b)$"] kill' >/dev/null
kill "$status_pid"
wait "$status_pid" || :
status_pid=

xdotool key super+F7
settings_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookSettings$' >/dev/null 2>&1; }
await_result settings_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/settings-720p.png"
fi
xdotool key Escape
python - "$profile" <<'PREFERENCES'
import sys
sys.path.insert(0, sys.argv[1])
from settings import DEFAULTS, OVERRIDES, render, write_preferences
data = render(dict(DEFAULTS, inner=12, mouse=False))
write_preferences(data)
assert OVERRIDES.read_text() == data
PREFERENCES
i3 -C -c "$XDG_CONFIG_HOME/i3/config"

# Toggle via the configured keybinding, and verify that a hidden bar can return.
xdotool key super+shift+b
await_result bar_hidden
xdotool key super+shift+b
await_result bar_mapped
[[ "$(xdotool getwindowpid "$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')")" == "$bar_pid" ]]

python - "$profile" <<'WALLPAPER'
import base64
import json
from pathlib import Path
import sys
profile = Path(sys.argv[1])
image = profile / "test wallpaper.png"
image.write_bytes(base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jXioAAAAASUVORK5CYII="))
(profile / "desktop.json").write_text(json.dumps({"wallpaper": str(image)}))
WALLPAPER
python "$profile/desktop.py" desktop-start
xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'

bar_has_height() {
  local window
  window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$') || return 1
  [[ "$window" != *$'\n'* ]] && xwininfo -id "$window" 2>/dev/null | grep -Eq "Height:[[:space:]]+$1$"
}
# X11 can reuse a window ID on restart. Change a visible setting to prove the
# config was actually read again, and ensure a second dock was not created.
sed -i 's/^height = 28px$/height = 32px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 32
sed -i 's/^height = 32px$/height = 28px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 28

# Exercise wheel events on the actual modules with deterministic positions
# independent of the status text, fonts and battery on the test machine.
sed -i -e 's/^modules-left =.*/modules-left = audio brightness/' -e 's/^modules-right =.*/modules-right =/' -e 's/^height = 28px$/height = 29px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 29
printf '0.55\n' > "$tmp/sink"
sleep 0.2
xdotool mousemove 40 14 click 4
await_result grep -Fx 0.60 "$tmp/sink"
xdotool click 5
await_result grep -Fx 0.55 "$tmp/sink"
# The audio prefix, icon and padding take about 70 px in this minimal bar.
xdotool mousemove 100 14 click 4
await_result grep -Fx 65 "$tmp/backlight"
xdotool click 5
await_result grep -Fx 60 "$tmp/backlight"
xdotool click 1
find_brightness_popup() { xdotool search --onlyvisible --name '^Brilho$' >/dev/null 2>&1; }
await_result find_brightness_popup
xdotool key Home
await_result grep -Fx 1 "$tmp/backlight"
xdotool key Escape
await_result popup_closed

pocket_visible() {
  i3-msg -t get_tree | python -c '
import json, sys
def check(node, workspace=""):
    if node["type"] == "workspace":
        workspace = node["name"]
    if "darfinos-pocket" in node.get("marks", []):
        return workspace != "__i3_scratch"
    return any(check(child, workspace) for child in node["nodes"] + node["floating_nodes"])
sys.exit(check(json.load(sys.stdin)) != (sys.argv[1] == "yes"))
' "$1"
}
sh "$profile/session.sh" pocket
await_result pocket_visible yes
sh "$profile/session.sh" pocket
await_result pocket_visible no
sh "$profile/session.sh" pocket
await_result pocket_visible yes

dunst_ready() { [[ "$(dunstctl is-paused 2>/dev/null)" == false ]]; }
await_result dunst_ready
dunstify -a DarfinOS "DarfinOS" "Notificações prontas"
notification_visible() { [[ "$(dunstctl count displayed)" == 1 ]]; }
await_result notification_visible
dunstctl close-all
dunstctl history-pop
await_result notification_visible
dunstctl close-all
dunstctl set-paused true
[[ "$(dunstctl is-paused)" == true ]]
dunstctl set-paused false

# Shared notification center uses the same Dunst state as the bar and shortcuts.
source tests/integration_i3_notebook_notifications.sh

# Background apps remain accessible even when they have no i3 window.
source tests/integration_i3_notebook_tray.sh
echo 'i3 Notebook: X11 720p, Polybar geometry and toggling, cursor image, desktop menu and right-click pass-through, wallpaper, Rofi click, audio and backlight wheel, audio sliders, calendar, session, Fastfetch, XDG launchers, workspace keys, Alt+Tab, media dock, GTK3/GTK4 rendered accents, Qt5/Qt6, themed Dolphin and Thunar, contained Bluetooth popup, window dock, minimize/maximize, graphical preferences, scratchpad and Dunst verified.'
 >&2 || :
    fi
    if [[ -f "$tmp/x11-condition" ]]; then cat "$tmp/x11-condition" >&2; fi
    if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
      mkdir -p "$DARFINOS_PREVIEW_DIR"
      for log in i3.log xvfb.log polybar.log x11-condition bar-geometry cursor-probe.log; do
        [[ ! -f "$tmp/$log" ]] || cp "$tmp/$log" "$DARFINOS_PREVIEW_DIR/$log"
      done
    fi
    tail -n 80 "$tmp/i3.log" "$tmp/xvfb.log" "$tmp/polybar.log" "$tmp/dolphin.log" "$tmp"/gtk-*.log "$tmp"/qt-*.log >&2 || :
    if [[ -f "$tmp/widgets.hist" ]]; then sort -nr "$tmp/widgets.hist" | head -20 >&2 || :; fi
  fi
  [[ -z "$tray_steam_pid" ]] || kill "$tray_steam_pid" 2>/dev/null || :
  [[ -z "$tray_connect_pid" ]] || kill "$tray_connect_pid" 2>/dev/null || :
  [[ -z "$mpris_pid" ]] || kill "$mpris_pid" 2>/dev/null || :
  [[ -z "$status_pid" ]] || kill "$status_pid" 2>/dev/null || :
  [[ -z "$i3_pid" ]] || kill "$i3_pid" 2>/dev/null || :
  [[ -z "$x_pid" ]] || kill "$x_pid" 2>/dev/null || :
  wait || :
  rm -rf "$tmp"
}
trap cleanup EXIT
await_result() {
  for ((i = 0; i < 50; i++)); do
    if "$@"; then return 0; fi
    sleep 0.1
  done
  printf 'Timed out: %s\n' "$*" >&2
  return 1
}

python scripts/papirus_yellow.py
grep -Fx 'Theme=Papirus-Yellow' "$XDG_CONFIG_HOME/kdeglobals"
grep -Fx 'Theme=Papirus-Yellow' "$HOME/.trinity/share/config/kdeglobals"
python darfinos_control.py style i3-notebook --apply --all-files
profile="$XDG_CONFIG_HOME/darfinos/i3-notebook"
i3 -C -c "$XDG_CONFIG_HOME/i3/config"
rofi -no-config -rasi-validate "$profile/rofi.rasi"

Xvfb -displayfd 3 -screen 0 1280x720x24 -nolisten tcp 3>"$tmp/display" >"$tmp/xvfb.log" 2>&1 &
x_pid=$!
await_result test -s "$tmp/display"
export DISPLAY=":$(cat "$tmp/display")"
i3 -c "$XDG_CONFIG_HOME/i3/config" >"$tmp/i3.log" 2>&1 &
i3_pid=$!
wm_ready() { i3-msg -t get_workspaces >/dev/null 2>&1; }
await_result wm_ready
xrandr --current | grep -F '1280x720'
bar_mapped() { xdotool search --onlyvisible --name '^darfinos-notebook-bar$' >/dev/null 2>&1; }
bar_hidden() { ! bar_mapped; }
await_result bar_mapped
bar_window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')
bar_pid=$(xdotool getwindowpid "$bar_window")
xwininfo -id "$bar_window" > "$tmp/bar-geometry"
grep -Eq 'Absolute upper-left Y:[[:space:]]+0$' "$tmp/bar-geometry"
grep -Eq 'Width:[[:space:]]+1280$' "$tmp/bar-geometry"
grep -Eq 'Height:[[:space:]]+28$' "$tmp/bar-geometry"
xprop -id "$bar_window" _NET_WM_WINDOW_TYPE | grep -Fq _NET_WM_WINDOW_TYPE_DOCK
[[ "$(i3-msg -t get_bar_config notebook | python -c 'import json, sys; print(json.load(sys.stdin)["mode"])')" == invisible ]]
cursor_loaded() { xrdb -query | grep -q 'Xcursor.theme:.*Bibata-NotebookTest'; }
await_result cursor_loaded

# Test both GTK versions installed by the runner and the same Qt style
# through two different Qt ABIs. The tests share the real Notebook environment.
dump_xsettings | grep -F 'Net/ThemeName "DarfinOS-Notebook"'
dump_xsettings | grep -F 'Net/IconThemeName "Papirus-Yellow"'
dump_xsettings | grep -F 'Gtk/FontName "OpenMono 10"'
dump_xsettings | grep -F 'Gtk/ApplicationPreferDarkTheme 1'
dump_xsettings | grep -F 'Gtk/CursorThemeName "Bibata-NotebookTest"'
dump_xsettings | grep -F 'Gtk/CursorThemeSize 32'
sh "$profile/session.sh" themed sh -c '
  test "$XCURSOR_THEME" = Bibata-NotebookTest &&
  test "$XCURSOR_SIZE" = 32 &&
  case "$XCURSOR_PATH" in "$XDG_DATA_HOME/icons:"*) true ;; *) false ;; esac
'
for gtk in 3 4; do
  timeout 20 sh "$profile/session.sh" themed python - "$gtk" <<'GTK_THEME'
import gi
import sys
major = int(sys.argv[1])
gi.require_version("Gtk", f"{major}.0")
gi.require_version("Gdk", f"{major}.0")
from gi.repository import Gdk, Gtk
Gtk.init() if major == 4 else Gtk.init([])
window = Gtk.Window()
assert Gtk.Settings.get_default().get_property("gtk-theme-name") == "DarfinOS-Notebook"
settings = Gtk.Settings.get_default()
assert settings.get_property("gtk-icon-theme-name") == "Papirus-Yellow"
assert settings.get_property("gtk-font-name") == "OpenMono 10", settings.get_property("gtk-font-name")
assert settings.get_property("gtk-cursor-theme-name") == "Bibata-NotebookTest"
assert settings.get_property("gtk-cursor-theme-size") == 32
font = window.get_pango_context().get_font_description()
assert font.get_family() == "OpenMono", font.to_string()
if major == 4:
    icons = Gtk.IconTheme.get_for_display(Gdk.Display.get_default())
    path = icons.lookup_icon("folder", None, 48, 1, Gtk.TextDirection.NONE,
                             Gtk.IconLookupFlags(0)).get_file().get_path()
else:
    icons = Gtk.IconTheme.get_default()
    path = icons.lookup_icon("folder", 48, Gtk.IconLookupFlags(0)).get_filename()
from pathlib import Path
assert Path(path).resolve().name == "folder-yellow.svg", path
if major == 3:
    valid, color = window.get_style_context().lookup_color("theme_selected_bg_color")
    assert valid and tuple(round(component * 255) for component in (color.red, color.green, color.blue)) == (255, 203, 46)
window.destroy()
GTK_THEME
done
for qt in 5 6; do
  timeout 20 sh "$profile/session.sh" themed python - "$qt" <<'QT_THEME'
import importlib
import sys
qt = importlib.import_module(f"PyQt{sys.argv[1]}.QtWidgets")
gui = importlib.import_module(f"PyQt{sys.argv[1]}.QtGui")
app = qt.QApplication(["notebook-theme-probe"])
window = qt.QWidget()
assert app.font().family() == "OpenMono", app.font().toString()
assert app.font().pointSize() == 10, app.font().toString()
assert gui.QIcon.themeName() == "Papirus-Yellow", gui.QIcon.themeName()
assert not gui.QIcon.fromTheme("folder").isNull()
assert app.style().objectName().lower() == "kvantum", app.style().objectName()
palette = app.palette()
assert palette.highlight().color().name() == "#ffcb2e", palette.highlight().color().name()
assert palette.window().color().name() == "#20242b", palette.window().color().name()
QT_THEME
done

# Compare the cursor's actual XFixes pixels in every toolkit, including libadwaita.
xdotool mousemove 640 716
toolkit_cursor=$(python tests/i3_notebook_mouse_fixture.py cursor)
toolkit_cursor_matches() {
  local cursor_x cursor_y actual
  read -r cursor_x cursor_y < <(xwininfo -id "$1" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {print x+w-12, y+h-12}')
  xdotool mousemove "$cursor_x" "$cursor_y"
  actual=$(python tests/i3_notebook_mouse_fixture.py cursor)
  [[ "$actual" == "$toolkit_cursor" ]] || {
    printf 'Cursor em %s: %s (esperado %s)\n' "$2" "$actual" "$toolkit_cursor" >&2
    return 1
  }
}

# Use the actual preview-like widgets, not only a symbolic named color.
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then mkdir -p "$DARFINOS_PREVIEW_DIR"; fi
for gtk in 3 4 adw; do
  sh "$profile/session.sh" themed python tests/i3_notebook_theme_fixture.py "$gtk" >"$tmp/gtk-$gtk.log" 2>&1 &
  status_pid=$!
  gtk_title="Notebook GTK$gtk swatches"
  if [[ "$gtk" == adw ]]; then gtk_title="Notebook Adw swatches"; fi
  gtk_visible() { xdotool search --onlyvisible --name "^$gtk_title$" >/dev/null 2>&1; }
  await_result gtk_visible
  gtk_window=$(xdotool search --onlyvisible --name "^$gtk_title$")
  gold_visible() {
    magick import -window "$1" -depth 8 -format %c histogram:info:- >"$tmp/widgets.hist"
    python tests/i3_notebook_color_fixture.py "$tmp/widgets.hist" "$2" 100
  }
  await_result gold_visible "$gtk_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$gtk_window" "$gtk_title"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$gtk_window" "$DARFINOS_PREVIEW_DIR/gtk-$gtk-gold.png"
  fi
  if grep -F 'Theme parsing error' "$tmp/gtk-$gtk.log"; then exit 1; fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Qt uses the real selection/progress/slider drawing, font and folder icon too.
for qt in 5 6; do
  sh "$profile/session.sh" themed python tests/i3_notebook_qt_fixture.py "$qt" >"$tmp/qt-$qt.log" 2>&1 &
  status_pid=$!
  qt_visible() { xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$" >/dev/null 2>&1; }
  await_result qt_visible
  qt_window=$(xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$")
  await_result gold_visible "$qt_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$qt_window" "Qt$qt"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$qt_window" "$DARFINOS_PREVIEW_DIR/qt-$qt-gold.png"
  fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Reproduce the inherited blue KDE palette without changing it on disk.
cat >"$XDG_CONFIG_HOME/kdeglobals" <<'KDE_BLUE'
[Colors:Selection]
BackgroundNormal=23,99,190
[Colors:View]
BackgroundNormal=31,45,72
KDE_BLUE
cat >"$XDG_CONFIG_HOME/dolphinrc" <<'DOLPHIN_BLUE'
[UiSettings]
ColorScheme=BreezeDark
DOLPHIN_BLUE
[[ "$(sh "$profile/session.sh" themed kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 255,203,46 ]]
touch "$HOME/selected-item.txt"
sh "$profile/session.sh" dolphin --select "$HOME/selected-item.txt" >"$tmp/dolphin.log" 2>&1 &
status_pid=$!
dolphin_visible() { xdotool search --onlyvisible --class '^dolphin$' >/dev/null 2>&1; }
await_result dolphin_visible
dolphin_window=$(xdotool search --onlyvisible --class '^dolphin$' | head -1)
await_result gold_visible "$dolphin_window" 160
[[ "$(kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 23,99,190 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window "$dolphin_window" "$DARFINOS_PREVIEW_DIR/dolphin-gold.png"
fi
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Default wallpaper is applied at login, before any user image is selected.
wallpaper_loaded() { xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'; }
await_result wallpaper_loaded
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  mkdir -p "$DARFINOS_PREVIEW_DIR"
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-720p.png"
fi

# Check the actual Polybar payload, including loaded i3, fonts and launchers.
status_ready() {
  grep -Fq 'session.sh" shortcuts' "$tmp/polybar.log" && grep -Fq 'Área de trab' "$tmp/polybar.log" &&
    grep -Fq '󰕾 55%' "$tmp/polybar.log" && grep -Fq '󰍬 35%' "$tmp/polybar.log"
}
polybar -l info -s -c "$profile/polybar.ini" notebook >"$tmp/polybar.log" 2>&1 &
status_pid=$!
await_result status_ready
for action in apps window-list shortcuts wallpaper; do
  grep -Fq "session.sh\" $action:" "$tmp/polybar.log"
done
for font in 'OpenMono Nerd' PowerlineSymbols; do
  grep -F "Loaded font" "$tmp/i3.log" | grep -Fq "$font"
done
if grep -Eq 'Ignoring unmatched character|Unrecognized tag|Unclosed action' "$tmp/i3.log"; then
  cat "$tmp/i3.log" >&2
  exit 1
fi
! grep -Fq 'media play-pause' "$tmp/polybar.log"
printf 'Playing' > "$tmp/player-state"
python tests/i3_notebook_mpris_fixture.py "$tmp/player-state" "$tmp/media-event" &
mpris_pid=$!
media_playing() { grep -Fq 'media play-pause darfinos.test:} 󰏤' "$tmp/polybar.log"; }
await_result media_playing
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/media-720p.png"
fi
sh "$profile/session.sh" media next darfinos.test
[[ "$(cat "$tmp/media-event")" == Next ]]
sh "$profile/session.sh" media previous darfinos.test
[[ "$(cat "$tmp/media-event")" == Previous ]]
sh "$profile/session.sh" media play-pause darfinos.test
media_paused() { grep -Fq 'media play-pause darfinos.test:} 󰐊' "$tmp/polybar.log"; }
await_result media_paused
[[ "$(cat "$tmp/media-event")" == PlayPause ]]
kill "$mpris_pid"
wait "$mpris_pid" || :
mpris_pid=
media_hidden() {
  local line
  line=$(grep -F '%{l}' "$tmp/polybar.log" | tail -1)
  [[ -n "$line" && "$line" != *'media play-pause'* ]]
}
await_result media_hidden
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Click the Apps label, then close the actual Rofi launcher.
xdotool mousemove 35 14 click 1
rofi_visible() { xdotool search --onlyvisible --class rofi >/dev/null 2>&1; }
await_result rofi_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/rofi-720p.png"
fi
xdotool key Escape
rofi_closed() { ! rofi_visible; }
await_result rofi_closed

popup_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$' >/dev/null 2>&1; }
popup_closed() { ! popup_visible; }
popup_y() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | grep -Eq 'Absolute upper-left Y:[[:space:]]+2[89]$'
}
# A root click opens the desktop menu, with no clipping at the bottom right.
xdotool mousemove 1276 715 click 3
await_result popup_visible
context_menu_position() {
  local window
  window=$(xdotool search --onlyvisible --name '^Área de trabalho$' | tail -1) || return 1
  [[ -n "$window" ]] && xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x > 750 && y > 280 && w > 50 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result context_menu_position
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-menu-720p.png"
fi
xdotool key Escape
await_result popup_closed

# Prove the right-click pass-through with an independent X11 application.
python tests/i3_notebook_mouse_fixture.py "$tmp/app-right-click" &
status_pid=$!
find_test_app() {
  test_app=$(xdotool search --onlyvisible --name '^DarfinOS mouse fixture$' | tail -1)
  [[ -n "$test_app" ]]
}
await_result find_test_app
xdotool mousemove --window "$test_app" 55 60 click 3
await_result test -f "$tmp/app-right-click"
popup_closed
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Compare the real X11 cursor pixels on the root, on the bar and in GTK.
cursor_stamp() { python tests/i3_notebook_mouse_fixture.py cursor; }
xdotool mousemove --sync 450 360
root_cursor=$(cursor_stamp)
printf 'Cursor na área de trabalho: %s\n' "$root_cursor"
check_cursor() {
  local actual
  actual=$(cursor_stamp) || return 1
  [[ "$actual" == "$root_cursor" ]] || { printf 'Cursor em %s: %s\n' "$1" "$actual" >&2; return 1; }
}
xdotool mousemove --sync 35 14
await_result check_cursor barra

xdotool key super+F3
await_result popup_visible
await_result popup_y
audio_window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')
xdotool mousemove --sync --window "$audio_window" 35 25
await_result check_cursor popup
# The first available slider gets keyboard focus after the audio backend responds.
# End moves it to 100%; tab to the mic and use Home to verify independence.
audio_output_changed() {
  xdotool key End
  [[ "$(cat "$tmp/sink")" == 1.00 ]]
}
await_result audio_output_changed
[[ "$(cat "$tmp/source")" == 0.35 ]]
xdotool key Tab Tab Home
audio_input_changed() { [[ "$(cat "$tmp/source")" == 0.00 ]]; }
await_result audio_input_changed
[[ "$(cat "$tmp/sink")" == 1.00 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/audio-720p.png"
fi
xdotool key Escape
await_result popup_closed
xdotool key super+F5
await_result popup_visible
calendar_title() { [[ "$(xdotool getwindowname "$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')")" == Calendário ]]; }
await_result calendar_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/calendar-720p.png"
fi
xdotool key Escape
await_result popup_closed
# The power icon is the last module on the right.
xdotool mousemove 1266 14 click 1
await_result popup_visible
session_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Sessão ]]
}
await_result session_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/session-720p.png"
fi
# Navigate from Fechar to Desligar. Cancel first, then explicitly confirm.
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Escape
await_result popup_closed
xdotool key super+F6
await_result session_title
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Shift+Tab Return
await_result test -s "$tmp/power-event"
[[ "$(cat "$tmp/power-event")" == poweroff ]]
await_result popup_closed
# Verify the real Bluetooth module is clickable even with its service disabled.
# No backlight in Xvfb, so bronze on the bar uniquely identifies Bluetooth.
find_bluetooth() {
  bluetooth_x=$(magick import -window root -crop 1280x1+0+3 -depth 8 txt:- |
    awk 'toupper($0) ~ /#BC9859/ {split($1, p, ","); total+=p[1]; count++} END {if (count) print int(total/count); else exit 1}')
}
await_result find_bluetooth
xdotool mousemove "$bluetooth_x" 14 click 1
bluetooth_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Bluetooth ]]
}
await_result bluetooth_title
bluetooth_contained() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x >= 0 && y >= 28 && w > 0 && w <= 370 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result bluetooth_contained
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/bluetooth-off-720p.png"
fi
xdotool key Tab Return
await_result test -f "$tmp/bt-enabled"
await_result bluetooth_contained
xdotool key Escape
await_result popup_closed

fastfetch_output=$(sh "$profile/session.sh" fastfetch --pipe)
[[ "$fastfetch_output" == *Fastfetch* && "$fastfetch_output" == *SYSTEM* ]]
[[ -s "$profile/logo.png" && -s "$XDG_CONFIG_HOME/fastfetch/logo.png" ]]
xdotool key super+F4
fastfetch_visible() { xdotool search --onlyvisible --name '^DarfinOS · Fastfetch$' >/dev/null 2>&1; }
await_result fastfetch_visible
xdotool key super+q
fastfetch_closed() { ! fastfetch_visible; }
await_result fastfetch_closed

# Exercise the real XDG/GTK launch path with two disposable desktop entries.
mkdir -p "$XDG_DATA_HOME/applications"
cat > "$XDG_CONFIG_HOME/mimeapps.list" <<'MIME'
[Default Applications]
x-scheme-handler/http=darfinos-test-browser.desktop;
x-scheme-handler/https=darfinos-test-browser.desktop;
inode/directory=darfinos-test-files.desktop;
MIME
cat > "$XDG_DATA_HOME/applications/darfinos-test-browser.desktop" <<'BROWSER_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test Browser
Exec=touch browser-started
Path=/
NoDisplay=true
MimeType=x-scheme-handler/http;x-scheme-handler/https;
BROWSER_APP
cat > "$XDG_DATA_HOME/applications/darfinos-test-files.desktop" <<'FILES_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test File Manager
Exec=touch files-started
Path=/
NoDisplay=true
MimeType=inode/directory;
FILES_APP
sed -i "s|^Path=/$|Path=$HOME|" "$XDG_DATA_HOME"/applications/*.desktop
xdotool key super+b
await_result test -f "$HOME/browser-started"
sh "$profile/session.sh" files
await_result test -f "$HOME/files-started"
xdotool key super+e
thunar_visible() { xdotool search --onlyvisible --class '^Thunar$' >/dev/null 2>&1; }
await_result thunar_visible
thunar_window=$(xdotool search --onlyvisible --class '^Thunar$' | head -1)
thunar_pid=$(xdotool getwindowpid "$thunar_window")
tr '\0' '\n' <"/proc/$thunar_pid/environ" | grep -Fx 'GTK_THEME=DarfinOS-Notebook'
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/files-720p.png"
fi
i3-msg '[class="^Thunar$"] kill' >/dev/null
bar_mapped

terminal_visible() { xdotool search --onlyvisible --class '^XTerm$' >/dev/null 2>&1; }
xdotool key super+Return
await_result terminal_visible
xdotool key super+shift+0
xdotool key super+0
workspace_focused() {
  i3-msg -t get_workspaces | python -c 'import json, sys; assert any(w["focused"] and w["num"] == int(sys.argv[1]) for w in json.load(sys.stdin))' "$1" 2>/dev/null
}
await_result workspace_focused 10
await_result terminal_visible
xdotool key super+ctrl+Tab
await_result workspace_focused 1
xdotool key super+ctrl+Tab
await_result workspace_focused 10
xdotool key super+shift+q
xdotool key super+1
await_result workspace_focused 1

# Verify task actions and Alt+Tab using separate, ordinary i3 windows.
xterm -T 'Teste A' -name task-a -e sleep 50 &
xterm -T 'Teste B' -name task-b -e sleep 50 &
focused_title() { [[ "$(xdotool getactivewindow getwindowname)" == "$1" ]]; }
task_state() {
  python - "$profile" "$@" <<'STATE'
import sys
sys.path.insert(0, sys.argv[1])
from windows import snapshot
title, key, value = sys.argv[2:]
assert any(w.title == title and bool(getattr(w, key)) == (value == "yes") for w in snapshot())
STATE
}
await_result task_state 'Teste A' hidden no
await_result task_state 'Teste B' hidden no
i3-msg '[instance="^task-a$"] focus' >/dev/null
await_result focused_title 'Teste A'
xdotool keydown Alt_L key Tab
switcher_visible() { xdotool search --onlyvisible --class '^DarfinOSAltTab$' >/dev/null 2>&1; }
await_result switcher_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/alt-tab-720p.png"
fi
xdotool keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab
await_result switcher_visible
xdotool key Escape keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab key Shift+Tab keyup Alt_L
await_result focused_title 'Teste B'
xdotool key super+m
await_result task_state 'Teste B' hidden yes
await_result focused_title 'Teste A'
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating no
await_result focused_title 'Teste B'
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized yes
await_result task_state 'Teste B' floating yes
bar_mapped
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized no
await_result task_state 'Teste B' floating no
xdotool key super+shift+space
await_result task_state 'Teste B' floating yes
xdotool key super+m
await_result task_state 'Teste B' hidden yes
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating yes

# The streamed module exposes only IDs, no titles or shell code from apps.
task_dock_ready() {
  grep -Fq 'session.sh" window-focus ' "$tmp/tasks.log" &&
    grep -Fq 'session.sh" window-list-minimized:' "$tmp/tasks.log"
}
sh "$profile/session.sh" window-dock > "$tmp/tasks.log" &
status_pid=$!
xdotool key super+m
await_result task_dock_ready
i3-msg '[instance="^task-(a|b)$"] kill' >/dev/null
kill "$status_pid"
wait "$status_pid" || :
status_pid=

xdotool key super+F7
settings_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookSettings$' >/dev/null 2>&1; }
await_result settings_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/settings-720p.png"
fi
xdotool key Escape
python - "$profile" <<'PREFERENCES'
import sys
sys.path.insert(0, sys.argv[1])
from settings import DEFAULTS, OVERRIDES, render, write_preferences
data = render(dict(DEFAULTS, inner=12, mouse=False))
write_preferences(data)
assert OVERRIDES.read_text() == data
PREFERENCES
i3 -C -c "$XDG_CONFIG_HOME/i3/config"

# Toggle via the configured keybinding, and verify that a hidden bar can return.
xdotool key super+shift+b
await_result bar_hidden
xdotool key super+shift+b
await_result bar_mapped
[[ "$(xdotool getwindowpid "$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')")" == "$bar_pid" ]]

python - "$profile" <<'WALLPAPER'
import base64
import json
from pathlib import Path
import sys
profile = Path(sys.argv[1])
image = profile / "test wallpaper.png"
image.write_bytes(base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jXioAAAAASUVORK5CYII="))
(profile / "desktop.json").write_text(json.dumps({"wallpaper": str(image)}))
WALLPAPER
python "$profile/desktop.py" desktop-start
xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'

bar_has_height() {
  local window
  window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$') || return 1
  [[ "$window" != *$'\n'* ]] && xwininfo -id "$window" 2>/dev/null | grep -Eq "Height:[[:space:]]+$1$"
}
# X11 can reuse a window ID on restart. Change a visible setting to prove the
# config was actually read again, and ensure a second dock was not created.
sed -i 's/^height = 28px$/height = 32px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 32
sed -i 's/^height = 32px$/height = 28px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 28

# Exercise wheel events on the actual modules with deterministic positions
# independent of the status text, fonts and battery on the test machine.
sed -i -e 's/^modules-left =.*/modules-left = audio brightness/' -e 's/^modules-right =.*/modules-right =/' -e 's/^height = 28px$/height = 29px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 29
printf '0.55\n' > "$tmp/sink"
sleep 0.2
xdotool mousemove 40 14 click 4
await_result grep -Fx 0.60 "$tmp/sink"
xdotool click 5
await_result grep -Fx 0.55 "$tmp/sink"
# The audio prefix, icon and padding take about 70 px in this minimal bar.
xdotool mousemove 100 14 click 4
await_result grep -Fx 65 "$tmp/backlight"
xdotool click 5
await_result grep -Fx 60 "$tmp/backlight"
xdotool click 1
find_brightness_popup() { xdotool search --onlyvisible --name '^Brilho$' >/dev/null 2>&1; }
await_result find_brightness_popup
xdotool key Home
await_result grep -Fx 1 "$tmp/backlight"
xdotool key Escape
await_result popup_closed

pocket_visible() {
  i3-msg -t get_tree | python -c '
import json, sys
def check(node, workspace=""):
    if node["type"] == "workspace":
        workspace = node["name"]
    if "darfinos-pocket" in node.get("marks", []):
        return workspace != "__i3_scratch"
    return any(check(child, workspace) for child in node["nodes"] + node["floating_nodes"])
sys.exit(check(json.load(sys.stdin)) != (sys.argv[1] == "yes"))
' "$1"
}
sh "$profile/session.sh" pocket
await_result pocket_visible yes
sh "$profile/session.sh" pocket
await_result pocket_visible no
sh "$profile/session.sh" pocket
await_result pocket_visible yes

dunst_ready() { [[ "$(dunstctl is-paused 2>/dev/null)" == false ]]; }
await_result dunst_ready
dunstify -a DarfinOS "DarfinOS" "Notificações prontas"
notification_visible() { [[ "$(dunstctl count displayed)" == 1 ]]; }
await_result notification_visible
dunstctl close-all
dunstctl history-pop
await_result notification_visible
dunstctl close-all
dunstctl set-paused true
[[ "$(dunstctl is-paused)" == true ]]
dunstctl set-paused false

# Shared notification center uses the same Dunst state as the bar and shortcuts.
source tests/integration_i3_notebook_notifications.sh

# Background apps remain accessible even when they have no i3 window.
source tests/integration_i3_notebook_tray.sh
echo 'i3 Notebook: X11 720p, Polybar geometry and toggling, cursor image, desktop menu and right-click pass-through, wallpaper, Rofi click, audio and backlight wheel, audio sliders, calendar, session, Fastfetch, XDG launchers, workspace keys, Alt+Tab, media dock, GTK3/GTK4 rendered accents, Qt5/Qt6, themed Dolphin and Thunar, contained Bluetooth popup, window dock, minimize/maximize, graphical preferences, scratchpad and Dunst verified.'
 >/dev/null 2>&1; }
bar_hidden() { ! bar_mapped; }
await_result bar_mapped
bar_window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')
bar_pid=$(xdotool getwindowpid "$bar_window")
xwininfo -id "$bar_window" > "$tmp/bar-geometry"
grep -Eq 'Absolute upper-left Y:[[:space:]]+0$' "$tmp/bar-geometry"
grep -Eq 'Width:[[:space:]]+1280$' "$tmp/bar-geometry"
grep -Eq 'Height:[[:space:]]+28$' "$tmp/bar-geometry"
xprop -id "$bar_window" _NET_WM_WINDOW_TYPE | grep -Fq _NET_WM_WINDOW_TYPE_DOCK
[[ "$(i3-msg -t get_bar_config notebook | python -c 'import json, sys; print(json.load(sys.stdin)["mode"])')" == invisible ]]
cursor_loaded() { xrdb -query | grep -q 'Xcursor.theme:.*Bibata-NotebookTest'; }
await_result cursor_loaded

# Test both GTK versions installed by the runner and the same Qt style
# through two different Qt ABIs. The tests share the real Notebook environment.
dump_xsettings | grep -F 'Net/ThemeName "DarfinOS-Notebook"'
dump_xsettings | grep -F 'Net/IconThemeName "Papirus-Yellow"'
dump_xsettings | grep -F 'Gtk/FontName "OpenMono 10"'
dump_xsettings | grep -F 'Gtk/ApplicationPreferDarkTheme 1'
dump_xsettings | grep -F 'Gtk/CursorThemeName "Bibata-NotebookTest"'
dump_xsettings | grep -F 'Gtk/CursorThemeSize 32'
sh "$profile/session.sh" themed sh -c '
  test "$XCURSOR_THEME" = Bibata-NotebookTest &&
  test "$XCURSOR_SIZE" = 32 &&
  case "$XCURSOR_PATH" in "$XDG_DATA_HOME/icons:"*) true ;; *) false ;; esac
'
for gtk in 3 4; do
  timeout 20 sh "$profile/session.sh" themed python - "$gtk" <<'GTK_THEME'
import gi
import sys
major = int(sys.argv[1])
gi.require_version("Gtk", f"{major}.0")
gi.require_version("Gdk", f"{major}.0")
from gi.repository import Gdk, Gtk
Gtk.init() if major == 4 else Gtk.init([])
window = Gtk.Window()
assert Gtk.Settings.get_default().get_property("gtk-theme-name") == "DarfinOS-Notebook"
settings = Gtk.Settings.get_default()
assert settings.get_property("gtk-icon-theme-name") == "Papirus-Yellow"
assert settings.get_property("gtk-font-name") == "OpenMono 10", settings.get_property("gtk-font-name")
assert settings.get_property("gtk-cursor-theme-name") == "Bibata-NotebookTest"
assert settings.get_property("gtk-cursor-theme-size") == 32
font = window.get_pango_context().get_font_description()
assert font.get_family() == "OpenMono", font.to_string()
if major == 4:
    icons = Gtk.IconTheme.get_for_display(Gdk.Display.get_default())
    path = icons.lookup_icon("folder", None, 48, 1, Gtk.TextDirection.NONE,
                             Gtk.IconLookupFlags(0)).get_file().get_path()
else:
    icons = Gtk.IconTheme.get_default()
    path = icons.lookup_icon("folder", 48, Gtk.IconLookupFlags(0)).get_filename()
from pathlib import Path
assert Path(path).resolve().name == "folder-yellow.svg", path
if major == 3:
    valid, color = window.get_style_context().lookup_color("theme_selected_bg_color")
    assert valid and tuple(round(component * 255) for component in (color.red, color.green, color.blue)) == (255, 203, 46)
window.destroy()
GTK_THEME
done
for qt in 5 6; do
  timeout 20 sh "$profile/session.sh" themed python - "$qt" <<'QT_THEME'
import importlib
import sys
qt = importlib.import_module(f"PyQt{sys.argv[1]}.QtWidgets")
gui = importlib.import_module(f"PyQt{sys.argv[1]}.QtGui")
app = qt.QApplication(["notebook-theme-probe"])
window = qt.QWidget()
assert app.font().family() == "OpenMono", app.font().toString()
assert app.font().pointSize() == 10, app.font().toString()
assert gui.QIcon.themeName() == "Papirus-Yellow", gui.QIcon.themeName()
assert not gui.QIcon.fromTheme("folder").isNull()
assert app.style().objectName().lower() == "kvantum", app.style().objectName()
palette = app.palette()
assert palette.highlight().color().name() == "#ffcb2e", palette.highlight().color().name()
assert palette.window().color().name() == "#20242b", palette.window().color().name()
QT_THEME
done

# Compare the cursor's actual XFixes pixels in every toolkit, including libadwaita.
xdotool mousemove 640 716
toolkit_cursor=$(python tests/i3_notebook_mouse_fixture.py cursor)
toolkit_cursor_matches() {
  local cursor_x cursor_y actual
  read -r cursor_x cursor_y < <(xwininfo -id "$1" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {print x+w-12, y+h-12}')
  xdotool mousemove "$cursor_x" "$cursor_y"
  actual=$(python tests/i3_notebook_mouse_fixture.py cursor)
  [[ "$actual" == "$toolkit_cursor" ]] || {
    printf 'Cursor em %s: %s (esperado %s)\n' "$2" "$actual" "$toolkit_cursor" >&2
    return 1
  }
}

# Use the actual preview-like widgets, not only a symbolic named color.
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then mkdir -p "$DARFINOS_PREVIEW_DIR"; fi
for gtk in 3 4 adw; do
  sh "$profile/session.sh" themed python tests/i3_notebook_theme_fixture.py "$gtk" >"$tmp/gtk-$gtk.log" 2>&1 &
  status_pid=$!
  gtk_title="Notebook GTK$gtk swatches"
  if [[ "$gtk" == adw ]]; then gtk_title="Notebook Adw swatches"; fi
  gtk_visible() { xdotool search --onlyvisible --name "^$gtk_title$" >/dev/null 2>&1; }
  await_result gtk_visible
  gtk_window=$(xdotool search --onlyvisible --name "^$gtk_title$")
  gold_visible() {
    magick import -window "$1" -depth 8 -format %c histogram:info:- >"$tmp/widgets.hist"
    python tests/i3_notebook_color_fixture.py "$tmp/widgets.hist" "$2" 100
  }
  await_result gold_visible "$gtk_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$gtk_window" "$gtk_title"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$gtk_window" "$DARFINOS_PREVIEW_DIR/gtk-$gtk-gold.png"
  fi
  if grep -F 'Theme parsing error' "$tmp/gtk-$gtk.log"; then exit 1; fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Qt uses the real selection/progress/slider drawing, font and folder icon too.
for qt in 5 6; do
  sh "$profile/session.sh" themed python tests/i3_notebook_qt_fixture.py "$qt" >"$tmp/qt-$qt.log" 2>&1 &
  status_pid=$!
  qt_visible() { xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$" >/dev/null 2>&1; }
  await_result qt_visible
  qt_window=$(xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$")
  await_result gold_visible "$qt_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$qt_window" "Qt$qt"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$qt_window" "$DARFINOS_PREVIEW_DIR/qt-$qt-gold.png"
  fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Reproduce the inherited blue KDE palette without changing it on disk.
cat >"$XDG_CONFIG_HOME/kdeglobals" <<'KDE_BLUE'
[Colors:Selection]
BackgroundNormal=23,99,190
[Colors:View]
BackgroundNormal=31,45,72
KDE_BLUE
cat >"$XDG_CONFIG_HOME/dolphinrc" <<'DOLPHIN_BLUE'
[UiSettings]
ColorScheme=BreezeDark
DOLPHIN_BLUE
[[ "$(sh "$profile/session.sh" themed kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 255,203,46 ]]
touch "$HOME/selected-item.txt"
sh "$profile/session.sh" dolphin --select "$HOME/selected-item.txt" >"$tmp/dolphin.log" 2>&1 &
status_pid=$!
dolphin_visible() { xdotool search --onlyvisible --class '^dolphin$' >/dev/null 2>&1; }
await_result dolphin_visible
dolphin_window=$(xdotool search --onlyvisible --class '^dolphin$' | head -1)
await_result gold_visible "$dolphin_window" 160
[[ "$(kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 23,99,190 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window "$dolphin_window" "$DARFINOS_PREVIEW_DIR/dolphin-gold.png"
fi
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Default wallpaper is applied at login, before any user image is selected.
wallpaper_loaded() { xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'; }
await_result wallpaper_loaded
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  mkdir -p "$DARFINOS_PREVIEW_DIR"
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-720p.png"
fi

# Check the actual Polybar payload, including loaded i3, fonts and launchers.
status_ready() {
  grep -Fq 'session.sh" shortcuts' "$tmp/polybar.log" && grep -Fq 'Área de trab' "$tmp/polybar.log" &&
    grep -Fq '󰕾 55%' "$tmp/polybar.log" && grep -Fq '󰍬 35%' "$tmp/polybar.log"
}
polybar -l info -s -c "$profile/polybar.ini" notebook >"$tmp/polybar.log" 2>&1 &
status_pid=$!
await_result status_ready
for action in apps window-list shortcuts wallpaper; do
  grep -Fq "session.sh\" $action:" "$tmp/polybar.log"
done
for font in 'OpenMono Nerd' PowerlineSymbols; do
  grep -F "Loaded font" "$tmp/i3.log" | grep -Fq "$font"
done
if grep -Eq 'Ignoring unmatched character|Unrecognized tag|Unclosed action' "$tmp/i3.log"; then
  cat "$tmp/i3.log" >&2
  exit 1
fi
! grep -Fq 'media play-pause' "$tmp/polybar.log"
printf 'Playing' > "$tmp/player-state"
python tests/i3_notebook_mpris_fixture.py "$tmp/player-state" "$tmp/media-event" &
mpris_pid=$!
media_playing() { grep -Fq 'media play-pause darfinos.test:} 󰏤' "$tmp/polybar.log"; }
await_result media_playing
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/media-720p.png"
fi
sh "$profile/session.sh" media next darfinos.test
[[ "$(cat "$tmp/media-event")" == Next ]]
sh "$profile/session.sh" media previous darfinos.test
[[ "$(cat "$tmp/media-event")" == Previous ]]
sh "$profile/session.sh" media play-pause darfinos.test
media_paused() { grep -Fq 'media play-pause darfinos.test:} 󰐊' "$tmp/polybar.log"; }
await_result media_paused
[[ "$(cat "$tmp/media-event")" == PlayPause ]]
kill "$mpris_pid"
wait "$mpris_pid" || :
mpris_pid=
media_hidden() {
  local line
  line=$(grep -F '%{l}' "$tmp/polybar.log" | tail -1)
  [[ -n "$line" && "$line" != *'media play-pause'* ]]
}
await_result media_hidden
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Click the Apps label, then close the actual Rofi launcher.
xdotool mousemove 35 14 click 1
rofi_visible() { xdotool search --onlyvisible --class rofi >/dev/null 2>&1; }
await_result rofi_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/rofi-720p.png"
fi
xdotool key Escape
rofi_closed() { ! rofi_visible; }
await_result rofi_closed

popup_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$' >/dev/null 2>&1; }
popup_closed() { ! popup_visible; }
popup_y() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | grep -Eq 'Absolute upper-left Y:[[:space:]]+2[89]$'
}
# A root click opens the desktop menu, with no clipping at the bottom right.
xdotool mousemove 1276 715 click 3
await_result popup_visible
context_menu_position() {
  local window
  window=$(xdotool search --onlyvisible --name '^Área de trabalho$' | tail -1) || return 1
  [[ -n "$window" ]] && xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x > 750 && y > 280 && w > 50 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result context_menu_position
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-menu-720p.png"
fi
xdotool key Escape
await_result popup_closed

# Prove the right-click pass-through with an independent X11 application.
python tests/i3_notebook_mouse_fixture.py "$tmp/app-right-click" &
status_pid=$!
find_test_app() {
  test_app=$(xdotool search --onlyvisible --name '^DarfinOS mouse fixture$' | tail -1)
  [[ -n "$test_app" ]]
}
await_result find_test_app
xdotool mousemove --window "$test_app" 55 60 click 3
await_result test -f "$tmp/app-right-click"
popup_closed
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Compare the real X11 cursor pixels on the root, on the bar and in GTK.
cursor_stamp() { python tests/i3_notebook_mouse_fixture.py cursor; }
xdotool mousemove --sync 450 360
root_cursor=$(cursor_stamp)
printf 'Cursor na área de trabalho: %s\n' "$root_cursor"
check_cursor() {
  local actual
  actual=$(cursor_stamp) || return 1
  [[ "$actual" == "$root_cursor" ]] || { printf 'Cursor em %s: %s\n' "$1" "$actual" >&2; return 1; }
}
xdotool mousemove --sync 35 14
await_result check_cursor barra

xdotool key super+F3
await_result popup_visible
await_result popup_y
audio_window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')
xdotool mousemove --sync --window "$audio_window" 35 25
await_result check_cursor popup
# The first available slider gets keyboard focus after the audio backend responds.
# End moves it to 100%; tab to the mic and use Home to verify independence.
audio_output_changed() {
  xdotool key End
  [[ "$(cat "$tmp/sink")" == 1.00 ]]
}
await_result audio_output_changed
[[ "$(cat "$tmp/source")" == 0.35 ]]
xdotool key Tab Tab Home
audio_input_changed() { [[ "$(cat "$tmp/source")" == 0.00 ]]; }
await_result audio_input_changed
[[ "$(cat "$tmp/sink")" == 1.00 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/audio-720p.png"
fi
xdotool key Escape
await_result popup_closed
xdotool key super+F5
await_result popup_visible
calendar_title() { [[ "$(xdotool getwindowname "$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')")" == Calendário ]]; }
await_result calendar_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/calendar-720p.png"
fi
xdotool key Escape
await_result popup_closed
# The power icon is the last module on the right.
xdotool mousemove 1266 14 click 1
await_result popup_visible
session_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Sessão ]]
}
await_result session_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/session-720p.png"
fi
# Navigate from Fechar to Desligar. Cancel first, then explicitly confirm.
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Escape
await_result popup_closed
xdotool key super+F6
await_result session_title
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Shift+Tab Return
await_result test -s "$tmp/power-event"
[[ "$(cat "$tmp/power-event")" == poweroff ]]
await_result popup_closed
# Verify the real Bluetooth module is clickable even with its service disabled.
# No backlight in Xvfb, so bronze on the bar uniquely identifies Bluetooth.
find_bluetooth() {
  bluetooth_x=$(magick import -window root -crop 1280x1+0+3 -depth 8 txt:- |
    awk 'toupper($0) ~ /#BC9859/ {split($1, p, ","); total+=p[1]; count++} END {if (count) print int(total/count); else exit 1}')
}
await_result find_bluetooth
xdotool mousemove "$bluetooth_x" 14 click 1
bluetooth_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Bluetooth ]]
}
await_result bluetooth_title
bluetooth_contained() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x >= 0 && y >= 28 && w > 0 && w <= 370 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result bluetooth_contained
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/bluetooth-off-720p.png"
fi
xdotool key Tab Return
await_result test -f "$tmp/bt-enabled"
await_result bluetooth_contained
xdotool key Escape
await_result popup_closed

fastfetch_output=$(sh "$profile/session.sh" fastfetch --pipe)
[[ "$fastfetch_output" == *Fastfetch* && "$fastfetch_output" == *SYSTEM* ]]
[[ -s "$profile/logo.png" && -s "$XDG_CONFIG_HOME/fastfetch/logo.png" ]]
xdotool key super+F4
fastfetch_visible() { xdotool search --onlyvisible --name '^DarfinOS · Fastfetch$' >/dev/null 2>&1; }
await_result fastfetch_visible
xdotool key super+q
fastfetch_closed() { ! fastfetch_visible; }
await_result fastfetch_closed

# Exercise the real XDG/GTK launch path with two disposable desktop entries.
mkdir -p "$XDG_DATA_HOME/applications"
cat > "$XDG_CONFIG_HOME/mimeapps.list" <<'MIME'
[Default Applications]
x-scheme-handler/http=darfinos-test-browser.desktop;
x-scheme-handler/https=darfinos-test-browser.desktop;
inode/directory=darfinos-test-files.desktop;
MIME
cat > "$XDG_DATA_HOME/applications/darfinos-test-browser.desktop" <<'BROWSER_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test Browser
Exec=touch browser-started
Path=/
NoDisplay=true
MimeType=x-scheme-handler/http;x-scheme-handler/https;
BROWSER_APP
cat > "$XDG_DATA_HOME/applications/darfinos-test-files.desktop" <<'FILES_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test File Manager
Exec=touch files-started
Path=/
NoDisplay=true
MimeType=inode/directory;
FILES_APP
sed -i "s|^Path=/$|Path=$HOME|" "$XDG_DATA_HOME"/applications/*.desktop
xdotool key super+b
await_result test -f "$HOME/browser-started"
sh "$profile/session.sh" files
await_result test -f "$HOME/files-started"
xdotool key super+e
thunar_visible() { xdotool search --onlyvisible --class '^Thunar$' >/dev/null 2>&1; }
await_result thunar_visible
thunar_window=$(xdotool search --onlyvisible --class '^Thunar$' | head -1)
thunar_pid=$(xdotool getwindowpid "$thunar_window")
tr '\0' '\n' <"/proc/$thunar_pid/environ" | grep -Fx 'GTK_THEME=DarfinOS-Notebook'
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/files-720p.png"
fi
i3-msg '[class="^Thunar$"] kill' >/dev/null
bar_mapped

terminal_visible() { xdotool search --onlyvisible --class '^XTerm$' >/dev/null 2>&1; }
xdotool key super+Return
await_result terminal_visible
xdotool key super+shift+0
xdotool key super+0
workspace_focused() {
  i3-msg -t get_workspaces | python -c 'import json, sys; assert any(w["focused"] and w["num"] == int(sys.argv[1]) for w in json.load(sys.stdin))' "$1" 2>/dev/null
}
await_result workspace_focused 10
await_result terminal_visible
xdotool key super+ctrl+Tab
await_result workspace_focused 1
xdotool key super+ctrl+Tab
await_result workspace_focused 10
xdotool key super+shift+q
xdotool key super+1
await_result workspace_focused 1

# Verify task actions and Alt+Tab using separate, ordinary i3 windows.
xterm -T 'Teste A' -name task-a -e sleep 50 &
xterm -T 'Teste B' -name task-b -e sleep 50 &
focused_title() { [[ "$(xdotool getactivewindow getwindowname)" == "$1" ]]; }
task_state() {
  python - "$profile" "$@" <<'STATE'
import sys
sys.path.insert(0, sys.argv[1])
from windows import snapshot
title, key, value = sys.argv[2:]
assert any(w.title == title and bool(getattr(w, key)) == (value == "yes") for w in snapshot())
STATE
}
await_result task_state 'Teste A' hidden no
await_result task_state 'Teste B' hidden no
i3-msg '[instance="^task-a$"] focus' >/dev/null
await_result focused_title 'Teste A'
xdotool keydown Alt_L key Tab
switcher_visible() { xdotool search --onlyvisible --class '^DarfinOSAltTab$' >/dev/null 2>&1; }
await_result switcher_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/alt-tab-720p.png"
fi
xdotool keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab
await_result switcher_visible
xdotool key Escape keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab key Shift+Tab keyup Alt_L
await_result focused_title 'Teste B'
xdotool key super+m
await_result task_state 'Teste B' hidden yes
await_result focused_title 'Teste A'
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating no
await_result focused_title 'Teste B'
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized yes
await_result task_state 'Teste B' floating yes
bar_mapped
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized no
await_result task_state 'Teste B' floating no
xdotool key super+shift+space
await_result task_state 'Teste B' floating yes
xdotool key super+m
await_result task_state 'Teste B' hidden yes
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating yes

# The streamed module exposes only IDs, no titles or shell code from apps.
task_dock_ready() {
  grep -Fq 'session.sh" window-focus ' "$tmp/tasks.log" &&
    grep -Fq 'session.sh" window-list-minimized:' "$tmp/tasks.log"
}
sh "$profile/session.sh" window-dock > "$tmp/tasks.log" &
status_pid=$!
xdotool key super+m
await_result task_dock_ready
i3-msg '[instance="^task-(a|b)$"] kill' >/dev/null
kill "$status_pid"
wait "$status_pid" || :
status_pid=

xdotool key super+F7
settings_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookSettings$' >/dev/null 2>&1; }
await_result settings_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/settings-720p.png"
fi
xdotool key Escape
python - "$profile" <<'PREFERENCES'
import sys
sys.path.insert(0, sys.argv[1])
from settings import DEFAULTS, OVERRIDES, render, write_preferences
data = render(dict(DEFAULTS, inner=12, mouse=False))
write_preferences(data)
assert OVERRIDES.read_text() == data
PREFERENCES
i3 -C -c "$XDG_CONFIG_HOME/i3/config"

# Toggle via the configured keybinding, and verify that a hidden bar can return.
xdotool key super+shift+b
await_result bar_hidden
xdotool key super+shift+b
await_result bar_mapped
[[ "$(xdotool getwindowpid "$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')")" == "$bar_pid" ]]

python - "$profile" <<'WALLPAPER'
import base64
import json
from pathlib import Path
import sys
profile = Path(sys.argv[1])
image = profile / "test wallpaper.png"
image.write_bytes(base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jXioAAAAASUVORK5CYII="))
(profile / "desktop.json").write_text(json.dumps({"wallpaper": str(image)}))
WALLPAPER
python "$profile/desktop.py" desktop-start
xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'

bar_has_height() {
  local window
  window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$') || return 1
  [[ "$window" != *$'\n'* ]] && xwininfo -id "$window" 2>/dev/null | grep -Eq "Height:[[:space:]]+$1$"
}
# X11 can reuse a window ID on restart. Change a visible setting to prove the
# config was actually read again, and ensure a second dock was not created.
sed -i 's/^height = 28px$/height = 32px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 32
sed -i 's/^height = 32px$/height = 28px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 28

# Exercise wheel events on the actual modules with deterministic positions
# independent of the status text, fonts and battery on the test machine.
sed -i -e 's/^modules-left =.*/modules-left = audio brightness/' -e 's/^modules-right =.*/modules-right =/' -e 's/^height = 28px$/height = 29px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 29
printf '0.55\n' > "$tmp/sink"
sleep 0.2
xdotool mousemove 40 14 click 4
await_result grep -Fx 0.60 "$tmp/sink"
xdotool click 5
await_result grep -Fx 0.55 "$tmp/sink"
# The audio prefix, icon and padding take about 70 px in this minimal bar.
xdotool mousemove 100 14 click 4
await_result grep -Fx 65 "$tmp/backlight"
xdotool click 5
await_result grep -Fx 60 "$tmp/backlight"
xdotool click 1
find_brightness_popup() { xdotool search --onlyvisible --name '^Brilho$' >/dev/null 2>&1; }
await_result find_brightness_popup
xdotool key Home
await_result grep -Fx 1 "$tmp/backlight"
xdotool key Escape
await_result popup_closed

pocket_visible() {
  i3-msg -t get_tree | python -c '
import json, sys
def check(node, workspace=""):
    if node["type"] == "workspace":
        workspace = node["name"]
    if "darfinos-pocket" in node.get("marks", []):
        return workspace != "__i3_scratch"
    return any(check(child, workspace) for child in node["nodes"] + node["floating_nodes"])
sys.exit(check(json.load(sys.stdin)) != (sys.argv[1] == "yes"))
' "$1"
}
sh "$profile/session.sh" pocket
await_result pocket_visible yes
sh "$profile/session.sh" pocket
await_result pocket_visible no
sh "$profile/session.sh" pocket
await_result pocket_visible yes

dunst_ready() { [[ "$(dunstctl is-paused 2>/dev/null)" == false ]]; }
await_result dunst_ready
dunstify -a DarfinOS "DarfinOS" "Notificações prontas"
notification_visible() { [[ "$(dunstctl count displayed)" == 1 ]]; }
await_result notification_visible
dunstctl close-all
dunstctl history-pop
await_result notification_visible
dunstctl close-all
dunstctl set-paused true
[[ "$(dunstctl is-paused)" == true ]]
dunstctl set-paused false

# Shared notification center uses the same Dunst state as the bar and shortcuts.
source tests/integration_i3_notebook_notifications.sh

# Background apps remain accessible even when they have no i3 window.
source tests/integration_i3_notebook_tray.sh
echo 'i3 Notebook: X11 720p, Polybar geometry and toggling, cursor image, desktop menu and right-click pass-through, wallpaper, Rofi click, audio and backlight wheel, audio sliders, calendar, session, Fastfetch, XDG launchers, workspace keys, Alt+Tab, media dock, GTK3/GTK4 rendered accents, Qt5/Qt6, themed Dolphin and Thunar, contained Bluetooth popup, window dock, minimize/maximize, graphical preferences, scratchpad and Dunst verified.'
 >&2 || :
    fi
    if [[ -f "$tmp/x11-condition" ]]; then cat "$tmp/x11-condition" >&2; fi
    if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
      mkdir -p "$DARFINOS_PREVIEW_DIR"
      for log in i3.log xvfb.log polybar.log x11-condition bar-geometry cursor-probe.log; do
        [[ ! -f "$tmp/$log" ]] || cp "$tmp/$log" "$DARFINOS_PREVIEW_DIR/$log"
      done
    fi
    tail -n 80 "$tmp/i3.log" "$tmp/xvfb.log" "$tmp/polybar.log" "$tmp/dolphin.log" "$tmp"/gtk-*.log "$tmp"/qt-*.log >&2 || :
    if [[ -f "$tmp/widgets.hist" ]]; then sort -nr "$tmp/widgets.hist" | head -20 >&2 || :; fi
  fi
  [[ -z "$tray_steam_pid" ]] || kill "$tray_steam_pid" 2>/dev/null || :
  [[ -z "$tray_connect_pid" ]] || kill "$tray_connect_pid" 2>/dev/null || :
  [[ -z "$mpris_pid" ]] || kill "$mpris_pid" 2>/dev/null || :
  [[ -z "$status_pid" ]] || kill "$status_pid" 2>/dev/null || :
  [[ -z "$i3_pid" ]] || kill "$i3_pid" 2>/dev/null || :
  [[ -z "$x_pid" ]] || kill "$x_pid" 2>/dev/null || :
  wait || :
  rm -rf "$tmp"
}
trap cleanup EXIT
await_result() {
  for ((i = 0; i < 50; i++)); do
    if "$@"; then return 0; fi
    sleep 0.1
  done
  printf 'Timed out: %s\n' "$*" >&2
  return 1
}

python scripts/papirus_yellow.py
grep -Fx 'Theme=Papirus-Yellow' "$XDG_CONFIG_HOME/kdeglobals"
grep -Fx 'Theme=Papirus-Yellow' "$HOME/.trinity/share/config/kdeglobals"
python darfinos_control.py style i3-notebook --apply --all-files
profile="$XDG_CONFIG_HOME/darfinos/i3-notebook"
i3 -C -c "$XDG_CONFIG_HOME/i3/config"
rofi -no-config -rasi-validate "$profile/rofi.rasi"

Xvfb -displayfd 3 -screen 0 1280x720x24 -nolisten tcp 3>"$tmp/display" >"$tmp/xvfb.log" 2>&1 &
x_pid=$!
await_result test -s "$tmp/display"
export DISPLAY=":$(cat "$tmp/display")"
i3 -c "$XDG_CONFIG_HOME/i3/config" >"$tmp/i3.log" 2>&1 &
i3_pid=$!
wm_ready() { i3-msg -t get_workspaces >/dev/null 2>&1; }
await_result wm_ready
xrandr --current | grep -F '1280x720'
bar_mapped() { xdotool search --onlyvisible --name '^darfinos-notebook-bar$' >/dev/null 2>&1; }
bar_hidden() { ! bar_mapped; }
await_result bar_mapped
bar_window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')
bar_pid=$(xdotool getwindowpid "$bar_window")
xwininfo -id "$bar_window" > "$tmp/bar-geometry"
grep -Eq 'Absolute upper-left Y:[[:space:]]+0$' "$tmp/bar-geometry"
grep -Eq 'Width:[[:space:]]+1280$' "$tmp/bar-geometry"
grep -Eq 'Height:[[:space:]]+28$' "$tmp/bar-geometry"
xprop -id "$bar_window" _NET_WM_WINDOW_TYPE | grep -Fq _NET_WM_WINDOW_TYPE_DOCK
[[ "$(i3-msg -t get_bar_config notebook | python -c 'import json, sys; print(json.load(sys.stdin)["mode"])')" == invisible ]]
cursor_loaded() { xrdb -query | grep -q 'Xcursor.theme:.*Bibata-NotebookTest'; }
await_result cursor_loaded

# Test both GTK versions installed by the runner and the same Qt style
# through two different Qt ABIs. The tests share the real Notebook environment.
dump_xsettings | grep -F 'Net/ThemeName "DarfinOS-Notebook"'
dump_xsettings | grep -F 'Net/IconThemeName "Papirus-Yellow"'
dump_xsettings | grep -F 'Gtk/FontName "OpenMono 10"'
dump_xsettings | grep -F 'Gtk/ApplicationPreferDarkTheme 1'
dump_xsettings | grep -F 'Gtk/CursorThemeName "Bibata-NotebookTest"'
dump_xsettings | grep -F 'Gtk/CursorThemeSize 32'
sh "$profile/session.sh" themed sh -c '
  test "$XCURSOR_THEME" = Bibata-NotebookTest &&
  test "$XCURSOR_SIZE" = 32 &&
  case "$XCURSOR_PATH" in "$XDG_DATA_HOME/icons:"*) true ;; *) false ;; esac
'
for gtk in 3 4; do
  timeout 20 sh "$profile/session.sh" themed python - "$gtk" <<'GTK_THEME'
import gi
import sys
major = int(sys.argv[1])
gi.require_version("Gtk", f"{major}.0")
gi.require_version("Gdk", f"{major}.0")
from gi.repository import Gdk, Gtk
Gtk.init() if major == 4 else Gtk.init([])
window = Gtk.Window()
assert Gtk.Settings.get_default().get_property("gtk-theme-name") == "DarfinOS-Notebook"
settings = Gtk.Settings.get_default()
assert settings.get_property("gtk-icon-theme-name") == "Papirus-Yellow"
assert settings.get_property("gtk-font-name") == "OpenMono 10", settings.get_property("gtk-font-name")
assert settings.get_property("gtk-cursor-theme-name") == "Bibata-NotebookTest"
assert settings.get_property("gtk-cursor-theme-size") == 32
font = window.get_pango_context().get_font_description()
assert font.get_family() == "OpenMono", font.to_string()
if major == 4:
    icons = Gtk.IconTheme.get_for_display(Gdk.Display.get_default())
    path = icons.lookup_icon("folder", None, 48, 1, Gtk.TextDirection.NONE,
                             Gtk.IconLookupFlags(0)).get_file().get_path()
else:
    icons = Gtk.IconTheme.get_default()
    path = icons.lookup_icon("folder", 48, Gtk.IconLookupFlags(0)).get_filename()
from pathlib import Path
assert Path(path).resolve().name == "folder-yellow.svg", path
if major == 3:
    valid, color = window.get_style_context().lookup_color("theme_selected_bg_color")
    assert valid and tuple(round(component * 255) for component in (color.red, color.green, color.blue)) == (255, 203, 46)
window.destroy()
GTK_THEME
done
for qt in 5 6; do
  timeout 20 sh "$profile/session.sh" themed python - "$qt" <<'QT_THEME'
import importlib
import sys
qt = importlib.import_module(f"PyQt{sys.argv[1]}.QtWidgets")
gui = importlib.import_module(f"PyQt{sys.argv[1]}.QtGui")
app = qt.QApplication(["notebook-theme-probe"])
window = qt.QWidget()
assert app.font().family() == "OpenMono", app.font().toString()
assert app.font().pointSize() == 10, app.font().toString()
assert gui.QIcon.themeName() == "Papirus-Yellow", gui.QIcon.themeName()
assert not gui.QIcon.fromTheme("folder").isNull()
assert app.style().objectName().lower() == "kvantum", app.style().objectName()
palette = app.palette()
assert palette.highlight().color().name() == "#ffcb2e", palette.highlight().color().name()
assert palette.window().color().name() == "#20242b", palette.window().color().name()
QT_THEME
done

# Compare the cursor's actual XFixes pixels in every toolkit, including libadwaita.
xdotool mousemove 640 716
toolkit_cursor=$(python tests/i3_notebook_mouse_fixture.py cursor)
toolkit_cursor_matches() {
  local cursor_x cursor_y actual
  read -r cursor_x cursor_y < <(xwininfo -id "$1" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {print x+w-12, y+h-12}')
  xdotool mousemove "$cursor_x" "$cursor_y"
  actual=$(python tests/i3_notebook_mouse_fixture.py cursor)
  [[ "$actual" == "$toolkit_cursor" ]] || {
    printf 'Cursor em %s: %s (esperado %s)\n' "$2" "$actual" "$toolkit_cursor" >&2
    return 1
  }
}

# Use the actual preview-like widgets, not only a symbolic named color.
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then mkdir -p "$DARFINOS_PREVIEW_DIR"; fi
for gtk in 3 4 adw; do
  sh "$profile/session.sh" themed python tests/i3_notebook_theme_fixture.py "$gtk" >"$tmp/gtk-$gtk.log" 2>&1 &
  status_pid=$!
  gtk_title="Notebook GTK$gtk swatches"
  if [[ "$gtk" == adw ]]; then gtk_title="Notebook Adw swatches"; fi
  gtk_visible() { xdotool search --onlyvisible --name "^$gtk_title$" >/dev/null 2>&1; }
  await_result gtk_visible
  gtk_window=$(xdotool search --onlyvisible --name "^$gtk_title$")
  gold_visible() {
    magick import -window "$1" -depth 8 -format %c histogram:info:- >"$tmp/widgets.hist"
    python tests/i3_notebook_color_fixture.py "$tmp/widgets.hist" "$2" 100
  }
  await_result gold_visible "$gtk_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$gtk_window" "$gtk_title"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$gtk_window" "$DARFINOS_PREVIEW_DIR/gtk-$gtk-gold.png"
  fi
  if grep -F 'Theme parsing error' "$tmp/gtk-$gtk.log"; then exit 1; fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Qt uses the real selection/progress/slider drawing, font and folder icon too.
for qt in 5 6; do
  sh "$profile/session.sh" themed python tests/i3_notebook_qt_fixture.py "$qt" >"$tmp/qt-$qt.log" 2>&1 &
  status_pid=$!
  qt_visible() { xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$" >/dev/null 2>&1; }
  await_result qt_visible
  qt_window=$(xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$")
  await_result gold_visible "$qt_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$qt_window" "Qt$qt"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$qt_window" "$DARFINOS_PREVIEW_DIR/qt-$qt-gold.png"
  fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Reproduce the inherited blue KDE palette without changing it on disk.
cat >"$XDG_CONFIG_HOME/kdeglobals" <<'KDE_BLUE'
[Colors:Selection]
BackgroundNormal=23,99,190
[Colors:View]
BackgroundNormal=31,45,72
KDE_BLUE
cat >"$XDG_CONFIG_HOME/dolphinrc" <<'DOLPHIN_BLUE'
[UiSettings]
ColorScheme=BreezeDark
DOLPHIN_BLUE
[[ "$(sh "$profile/session.sh" themed kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 255,203,46 ]]
touch "$HOME/selected-item.txt"
sh "$profile/session.sh" dolphin --select "$HOME/selected-item.txt" >"$tmp/dolphin.log" 2>&1 &
status_pid=$!
dolphin_visible() { xdotool search --onlyvisible --class '^dolphin$' >/dev/null 2>&1; }
await_result dolphin_visible
dolphin_window=$(xdotool search --onlyvisible --class '^dolphin$' | head -1)
await_result gold_visible "$dolphin_window" 160
[[ "$(kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 23,99,190 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window "$dolphin_window" "$DARFINOS_PREVIEW_DIR/dolphin-gold.png"
fi
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Default wallpaper is applied at login, before any user image is selected.
wallpaper_loaded() { xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'; }
await_result wallpaper_loaded
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  mkdir -p "$DARFINOS_PREVIEW_DIR"
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-720p.png"
fi

# Check the actual Polybar payload, including loaded i3, fonts and launchers.
status_ready() {
  grep -Fq 'session.sh" shortcuts' "$tmp/polybar.log" && grep -Fq 'Área de trab' "$tmp/polybar.log" &&
    grep -Fq '󰕾 55%' "$tmp/polybar.log" && grep -Fq '󰍬 35%' "$tmp/polybar.log"
}
polybar -l info -s -c "$profile/polybar.ini" notebook >"$tmp/polybar.log" 2>&1 &
status_pid=$!
await_result status_ready
for action in apps window-list shortcuts wallpaper; do
  grep -Fq "session.sh\" $action:" "$tmp/polybar.log"
done
for font in 'OpenMono Nerd' PowerlineSymbols; do
  grep -F "Loaded font" "$tmp/i3.log" | grep -Fq "$font"
done
if grep -Eq 'Ignoring unmatched character|Unrecognized tag|Unclosed action' "$tmp/i3.log"; then
  cat "$tmp/i3.log" >&2
  exit 1
fi
! grep -Fq 'media play-pause' "$tmp/polybar.log"
printf 'Playing' > "$tmp/player-state"
python tests/i3_notebook_mpris_fixture.py "$tmp/player-state" "$tmp/media-event" &
mpris_pid=$!
media_playing() { grep -Fq 'media play-pause darfinos.test:} 󰏤' "$tmp/polybar.log"; }
await_result media_playing
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/media-720p.png"
fi
sh "$profile/session.sh" media next darfinos.test
[[ "$(cat "$tmp/media-event")" == Next ]]
sh "$profile/session.sh" media previous darfinos.test
[[ "$(cat "$tmp/media-event")" == Previous ]]
sh "$profile/session.sh" media play-pause darfinos.test
media_paused() { grep -Fq 'media play-pause darfinos.test:} 󰐊' "$tmp/polybar.log"; }
await_result media_paused
[[ "$(cat "$tmp/media-event")" == PlayPause ]]
kill "$mpris_pid"
wait "$mpris_pid" || :
mpris_pid=
media_hidden() {
  local line
  line=$(grep -F '%{l}' "$tmp/polybar.log" | tail -1)
  [[ -n "$line" && "$line" != *'media play-pause'* ]]
}
await_result media_hidden
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Click the Apps label, then close the actual Rofi launcher.
xdotool mousemove 35 14 click 1
rofi_visible() { xdotool search --onlyvisible --class rofi >/dev/null 2>&1; }
await_result rofi_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/rofi-720p.png"
fi
xdotool key Escape
rofi_closed() { ! rofi_visible; }
await_result rofi_closed

popup_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$' >/dev/null 2>&1; }
popup_closed() { ! popup_visible; }
popup_y() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | grep -Eq 'Absolute upper-left Y:[[:space:]]+2[89]$'
}
# A root click opens the desktop menu, with no clipping at the bottom right.
xdotool mousemove 1276 715 click 3
await_result popup_visible
context_menu_position() {
  local window
  window=$(xdotool search --onlyvisible --name '^Área de trabalho$' | tail -1) || return 1
  [[ -n "$window" ]] && xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x > 750 && y > 280 && w > 50 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result context_menu_position
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-menu-720p.png"
fi
xdotool key Escape
await_result popup_closed

# Prove the right-click pass-through with an independent X11 application.
python tests/i3_notebook_mouse_fixture.py "$tmp/app-right-click" &
status_pid=$!
find_test_app() {
  test_app=$(xdotool search --onlyvisible --name '^DarfinOS mouse fixture$' | tail -1)
  [[ -n "$test_app" ]]
}
await_result find_test_app
xdotool mousemove --window "$test_app" 55 60 click 3
await_result test -f "$tmp/app-right-click"
popup_closed
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Compare the real X11 cursor pixels on the root, on the bar and in GTK.
cursor_stamp() { python tests/i3_notebook_mouse_fixture.py cursor; }
xdotool mousemove --sync 450 360
root_cursor=$(cursor_stamp)
printf 'Cursor na área de trabalho: %s\n' "$root_cursor"
check_cursor() {
  local actual
  actual=$(cursor_stamp) || return 1
  [[ "$actual" == "$root_cursor" ]] || { printf 'Cursor em %s: %s\n' "$1" "$actual" >&2; return 1; }
}
xdotool mousemove --sync 35 14
await_result check_cursor barra

xdotool key super+F3
await_result popup_visible
await_result popup_y
audio_window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')
xdotool mousemove --sync --window "$audio_window" 35 25
await_result check_cursor popup
# The first available slider gets keyboard focus after the audio backend responds.
# End moves it to 100%; tab to the mic and use Home to verify independence.
audio_output_changed() {
  xdotool key End
  [[ "$(cat "$tmp/sink")" == 1.00 ]]
}
await_result audio_output_changed
[[ "$(cat "$tmp/source")" == 0.35 ]]
xdotool key Tab Tab Home
audio_input_changed() { [[ "$(cat "$tmp/source")" == 0.00 ]]; }
await_result audio_input_changed
[[ "$(cat "$tmp/sink")" == 1.00 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/audio-720p.png"
fi
xdotool key Escape
await_result popup_closed
xdotool key super+F5
await_result popup_visible
calendar_title() { [[ "$(xdotool getwindowname "$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')")" == Calendário ]]; }
await_result calendar_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/calendar-720p.png"
fi
xdotool key Escape
await_result popup_closed
# The power icon is the last module on the right.
xdotool mousemove 1266 14 click 1
await_result popup_visible
session_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Sessão ]]
}
await_result session_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/session-720p.png"
fi
# Navigate from Fechar to Desligar. Cancel first, then explicitly confirm.
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Escape
await_result popup_closed
xdotool key super+F6
await_result session_title
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Shift+Tab Return
await_result test -s "$tmp/power-event"
[[ "$(cat "$tmp/power-event")" == poweroff ]]
await_result popup_closed
# Verify the real Bluetooth module is clickable even with its service disabled.
# No backlight in Xvfb, so bronze on the bar uniquely identifies Bluetooth.
find_bluetooth() {
  bluetooth_x=$(magick import -window root -crop 1280x1+0+3 -depth 8 txt:- |
    awk 'toupper($0) ~ /#BC9859/ {split($1, p, ","); total+=p[1]; count++} END {if (count) print int(total/count); else exit 1}')
}
await_result find_bluetooth
xdotool mousemove "$bluetooth_x" 14 click 1
bluetooth_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Bluetooth ]]
}
await_result bluetooth_title
bluetooth_contained() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x >= 0 && y >= 28 && w > 0 && w <= 370 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result bluetooth_contained
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/bluetooth-off-720p.png"
fi
xdotool key Tab Return
await_result test -f "$tmp/bt-enabled"
await_result bluetooth_contained
xdotool key Escape
await_result popup_closed

fastfetch_output=$(sh "$profile/session.sh" fastfetch --pipe)
[[ "$fastfetch_output" == *Fastfetch* && "$fastfetch_output" == *SYSTEM* ]]
[[ -s "$profile/logo.png" && -s "$XDG_CONFIG_HOME/fastfetch/logo.png" ]]
xdotool key super+F4
fastfetch_visible() { xdotool search --onlyvisible --name '^DarfinOS · Fastfetch$' >/dev/null 2>&1; }
await_result fastfetch_visible
xdotool key super+q
fastfetch_closed() { ! fastfetch_visible; }
await_result fastfetch_closed

# Exercise the real XDG/GTK launch path with two disposable desktop entries.
mkdir -p "$XDG_DATA_HOME/applications"
cat > "$XDG_CONFIG_HOME/mimeapps.list" <<'MIME'
[Default Applications]
x-scheme-handler/http=darfinos-test-browser.desktop;
x-scheme-handler/https=darfinos-test-browser.desktop;
inode/directory=darfinos-test-files.desktop;
MIME
cat > "$XDG_DATA_HOME/applications/darfinos-test-browser.desktop" <<'BROWSER_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test Browser
Exec=touch browser-started
Path=/
NoDisplay=true
MimeType=x-scheme-handler/http;x-scheme-handler/https;
BROWSER_APP
cat > "$XDG_DATA_HOME/applications/darfinos-test-files.desktop" <<'FILES_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test File Manager
Exec=touch files-started
Path=/
NoDisplay=true
MimeType=inode/directory;
FILES_APP
sed -i "s|^Path=/$|Path=$HOME|" "$XDG_DATA_HOME"/applications/*.desktop
xdotool key super+b
await_result test -f "$HOME/browser-started"
sh "$profile/session.sh" files
await_result test -f "$HOME/files-started"
xdotool key super+e
thunar_visible() { xdotool search --onlyvisible --class '^Thunar$' >/dev/null 2>&1; }
await_result thunar_visible
thunar_window=$(xdotool search --onlyvisible --class '^Thunar$' | head -1)
thunar_pid=$(xdotool getwindowpid "$thunar_window")
tr '\0' '\n' <"/proc/$thunar_pid/environ" | grep -Fx 'GTK_THEME=DarfinOS-Notebook'
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/files-720p.png"
fi
i3-msg '[class="^Thunar$"] kill' >/dev/null
bar_mapped

terminal_visible() { xdotool search --onlyvisible --class '^XTerm$' >/dev/null 2>&1; }
xdotool key super+Return
await_result terminal_visible
xdotool key super+shift+0
xdotool key super+0
workspace_focused() {
  i3-msg -t get_workspaces | python -c 'import json, sys; assert any(w["focused"] and w["num"] == int(sys.argv[1]) for w in json.load(sys.stdin))' "$1" 2>/dev/null
}
await_result workspace_focused 10
await_result terminal_visible
xdotool key super+ctrl+Tab
await_result workspace_focused 1
xdotool key super+ctrl+Tab
await_result workspace_focused 10
xdotool key super+shift+q
xdotool key super+1
await_result workspace_focused 1

# Verify task actions and Alt+Tab using separate, ordinary i3 windows.
xterm -T 'Teste A' -name task-a -e sleep 50 &
xterm -T 'Teste B' -name task-b -e sleep 50 &
focused_title() { [[ "$(xdotool getactivewindow getwindowname)" == "$1" ]]; }
task_state() {
  python - "$profile" "$@" <<'STATE'
import sys
sys.path.insert(0, sys.argv[1])
from windows import snapshot
title, key, value = sys.argv[2:]
assert any(w.title == title and bool(getattr(w, key)) == (value == "yes") for w in snapshot())
STATE
}
await_result task_state 'Teste A' hidden no
await_result task_state 'Teste B' hidden no
i3-msg '[instance="^task-a$"] focus' >/dev/null
await_result focused_title 'Teste A'
xdotool keydown Alt_L key Tab
switcher_visible() { xdotool search --onlyvisible --class '^DarfinOSAltTab$' >/dev/null 2>&1; }
await_result switcher_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/alt-tab-720p.png"
fi
xdotool keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab
await_result switcher_visible
xdotool key Escape keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab key Shift+Tab keyup Alt_L
await_result focused_title 'Teste B'
xdotool key super+m
await_result task_state 'Teste B' hidden yes
await_result focused_title 'Teste A'
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating no
await_result focused_title 'Teste B'
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized yes
await_result task_state 'Teste B' floating yes
bar_mapped
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized no
await_result task_state 'Teste B' floating no
xdotool key super+shift+space
await_result task_state 'Teste B' floating yes
xdotool key super+m
await_result task_state 'Teste B' hidden yes
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating yes

# The streamed module exposes only IDs, no titles or shell code from apps.
task_dock_ready() {
  grep -Fq 'session.sh" window-focus ' "$tmp/tasks.log" &&
    grep -Fq 'session.sh" window-list-minimized:' "$tmp/tasks.log"
}
sh "$profile/session.sh" window-dock > "$tmp/tasks.log" &
status_pid=$!
xdotool key super+m
await_result task_dock_ready
i3-msg '[instance="^task-(a|b)$"] kill' >/dev/null
kill "$status_pid"
wait "$status_pid" || :
status_pid=

xdotool key super+F7
settings_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookSettings$' >/dev/null 2>&1; }
await_result settings_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/settings-720p.png"
fi
xdotool key Escape
python - "$profile" <<'PREFERENCES'
import sys
sys.path.insert(0, sys.argv[1])
from settings import DEFAULTS, OVERRIDES, render, write_preferences
data = render(dict(DEFAULTS, inner=12, mouse=False))
write_preferences(data)
assert OVERRIDES.read_text() == data
PREFERENCES
i3 -C -c "$XDG_CONFIG_HOME/i3/config"

# Toggle via the configured keybinding, and verify that a hidden bar can return.
xdotool key super+shift+b
await_result bar_hidden
xdotool key super+shift+b
await_result bar_mapped
[[ "$(xdotool getwindowpid "$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')")" == "$bar_pid" ]]

python - "$profile" <<'WALLPAPER'
import base64
import json
from pathlib import Path
import sys
profile = Path(sys.argv[1])
image = profile / "test wallpaper.png"
image.write_bytes(base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jXioAAAAASUVORK5CYII="))
(profile / "desktop.json").write_text(json.dumps({"wallpaper": str(image)}))
WALLPAPER
python "$profile/desktop.py" desktop-start
xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'

bar_has_height() {
  local window
  window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$') || return 1
  [[ "$window" != *$'\n'* ]] && xwininfo -id "$window" 2>/dev/null | grep -Eq "Height:[[:space:]]+$1$"
}
# X11 can reuse a window ID on restart. Change a visible setting to prove the
# config was actually read again, and ensure a second dock was not created.
sed -i 's/^height = 28px$/height = 32px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 32
sed -i 's/^height = 32px$/height = 28px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 28

# Exercise wheel events on the actual modules with deterministic positions
# independent of the status text, fonts and battery on the test machine.
sed -i -e 's/^modules-left =.*/modules-left = audio brightness/' -e 's/^modules-right =.*/modules-right =/' -e 's/^height = 28px$/height = 29px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 29
printf '0.55\n' > "$tmp/sink"
sleep 0.2
xdotool mousemove 40 14 click 4
await_result grep -Fx 0.60 "$tmp/sink"
xdotool click 5
await_result grep -Fx 0.55 "$tmp/sink"
# The audio prefix, icon and padding take about 70 px in this minimal bar.
xdotool mousemove 100 14 click 4
await_result grep -Fx 65 "$tmp/backlight"
xdotool click 5
await_result grep -Fx 60 "$tmp/backlight"
xdotool click 1
find_brightness_popup() { xdotool search --onlyvisible --name '^Brilho$' >/dev/null 2>&1; }
await_result find_brightness_popup
xdotool key Home
await_result grep -Fx 1 "$tmp/backlight"
xdotool key Escape
await_result popup_closed

pocket_visible() {
  i3-msg -t get_tree | python -c '
import json, sys
def check(node, workspace=""):
    if node["type"] == "workspace":
        workspace = node["name"]
    if "darfinos-pocket" in node.get("marks", []):
        return workspace != "__i3_scratch"
    return any(check(child, workspace) for child in node["nodes"] + node["floating_nodes"])
sys.exit(check(json.load(sys.stdin)) != (sys.argv[1] == "yes"))
' "$1"
}
sh "$profile/session.sh" pocket
await_result pocket_visible yes
sh "$profile/session.sh" pocket
await_result pocket_visible no
sh "$profile/session.sh" pocket
await_result pocket_visible yes

dunst_ready() { [[ "$(dunstctl is-paused 2>/dev/null)" == false ]]; }
await_result dunst_ready
dunstify -a DarfinOS "DarfinOS" "Notificações prontas"
notification_visible() { [[ "$(dunstctl count displayed)" == 1 ]]; }
await_result notification_visible
dunstctl close-all
dunstctl history-pop
await_result notification_visible
dunstctl close-all
dunstctl set-paused true
[[ "$(dunstctl is-paused)" == true ]]
dunstctl set-paused false

# Shared notification center uses the same Dunst state as the bar and shortcuts.
source tests/integration_i3_notebook_notifications.sh

# Background apps remain accessible even when they have no i3 window.
source tests/integration_i3_notebook_tray.sh
echo 'i3 Notebook: X11 720p, Polybar geometry and toggling, cursor image, desktop menu and right-click pass-through, wallpaper, Rofi click, audio and backlight wheel, audio sliders, calendar, session, Fastfetch, XDG launchers, workspace keys, Alt+Tab, media dock, GTK3/GTK4 rendered accents, Qt5/Qt6, themed Dolphin and Thunar, contained Bluetooth popup, window dock, minimize/maximize, graphical preferences, scratchpad and Dunst verified.'
) || {
    printf 'Polybar: nenhuma janela visível; altura esperada %s\n' "$1" > "$tmp/bar-geometry"
    return 1
  }
  if [[ "$window" == *
# X11 can reuse a window ID on restart. Change a visible setting to prove the
# config was actually read again, and ensure a second dock was not created.
sed -i 's/^height = 28px$/height = 32px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 32
sed -i 's/^height = 32px$/height = 28px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 28

# Exercise wheel events on the actual modules with deterministic positions
# independent of the status text, fonts and battery on the test machine.
sed -i -e 's/^modules-left =.*/modules-left = audio brightness/' -e 's/^modules-right =.*/modules-right =/' -e 's/^height = 28px$/height = 29px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 29
printf '0.55\n' > "$tmp/sink"
sleep 0.2
xdotool mousemove 40 14 click 4
await_result grep -Fx 0.60 "$tmp/sink"
xdotool click 5
await_result grep -Fx 0.55 "$tmp/sink"
# The audio prefix, icon and padding take about 70 px in this minimal bar.
xdotool mousemove 100 14 click 4
await_result grep -Fx 65 "$tmp/backlight"
xdotool click 5
await_result grep -Fx 60 "$tmp/backlight"
xdotool click 1
find_brightness_popup() { xdotool search --onlyvisible --name '^Brilho$' >/dev/null 2>&1; }
await_result find_brightness_popup
xdotool key Home
await_result grep -Fx 1 "$tmp/backlight"
xdotool key Escape
await_result popup_closed

pocket_visible() {
  i3-msg -t get_tree | python -c '
import json, sys
def check(node, workspace=""):
    if node["type"] == "workspace":
        workspace = node["name"]
    if "darfinos-pocket" in node.get("marks", []):
        return workspace != "__i3_scratch"
    return any(check(child, workspace) for child in node["nodes"] + node["floating_nodes"])
sys.exit(check(json.load(sys.stdin)) != (sys.argv[1] == "yes"))
' "$1"
}
sh "$profile/session.sh" pocket
await_result pocket_visible yes
sh "$profile/session.sh" pocket
await_result pocket_visible no
sh "$profile/session.sh" pocket
await_result pocket_visible yes

dunst_ready() { [[ "$(dunstctl is-paused 2>/dev/null)" == false ]]; }
await_result dunst_ready
dunstify -a DarfinOS "DarfinOS" "Notificações prontas"
notification_visible() { [[ "$(dunstctl count displayed)" == 1 ]]; }
await_result notification_visible
dunstctl close-all
dunstctl history-pop
await_result notification_visible
dunstctl close-all
dunstctl set-paused true
[[ "$(dunstctl is-paused)" == true ]]
dunstctl set-paused false

# Shared notification center uses the same Dunst state as the bar and shortcuts.
source tests/integration_i3_notebook_notifications.sh

# Background apps remain accessible even when they have no i3 window.
source tests/integration_i3_notebook_tray.sh
echo 'i3 Notebook: X11 720p, Polybar geometry and toggling, cursor image, desktop menu and right-click pass-through, wallpaper, Rofi click, audio and backlight wheel, audio sliders, calendar, session, Fastfetch, XDG launchers, workspace keys, Alt+Tab, media dock, GTK3/GTK4 rendered accents, Qt5/Qt6, themed Dolphin and Thunar, contained Bluetooth popup, window dock, minimize/maximize, graphical preferences, scratchpad and Dunst verified.'
 >&2 || :
    fi
    if [[ -f "$tmp/x11-condition" ]]; then cat "$tmp/x11-condition" >&2; fi
    if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
      mkdir -p "$DARFINOS_PREVIEW_DIR"
      for log in i3.log xvfb.log polybar.log x11-condition bar-geometry cursor-probe.log; do
        [[ ! -f "$tmp/$log" ]] || cp "$tmp/$log" "$DARFINOS_PREVIEW_DIR/$log"
      done
    fi
    tail -n 80 "$tmp/i3.log" "$tmp/xvfb.log" "$tmp/polybar.log" "$tmp/dolphin.log" "$tmp"/gtk-*.log "$tmp"/qt-*.log >&2 || :
    if [[ -f "$tmp/widgets.hist" ]]; then sort -nr "$tmp/widgets.hist" | head -20 >&2 || :; fi
  fi
  [[ -z "$tray_steam_pid" ]] || kill "$tray_steam_pid" 2>/dev/null || :
  [[ -z "$tray_connect_pid" ]] || kill "$tray_connect_pid" 2>/dev/null || :
  [[ -z "$mpris_pid" ]] || kill "$mpris_pid" 2>/dev/null || :
  [[ -z "$status_pid" ]] || kill "$status_pid" 2>/dev/null || :
  [[ -z "$i3_pid" ]] || kill "$i3_pid" 2>/dev/null || :
  [[ -z "$x_pid" ]] || kill "$x_pid" 2>/dev/null || :
  wait || :
  rm -rf "$tmp"
}
trap cleanup EXIT
await_result() {
  for ((i = 0; i < 50; i++)); do
    if "$@"; then return 0; fi
    sleep 0.1
  done
  printf 'Timed out: %s\n' "$*" >&2
  return 1
}

python scripts/papirus_yellow.py
grep -Fx 'Theme=Papirus-Yellow' "$XDG_CONFIG_HOME/kdeglobals"
grep -Fx 'Theme=Papirus-Yellow' "$HOME/.trinity/share/config/kdeglobals"
python darfinos_control.py style i3-notebook --apply --all-files
profile="$XDG_CONFIG_HOME/darfinos/i3-notebook"
i3 -C -c "$XDG_CONFIG_HOME/i3/config"
rofi -no-config -rasi-validate "$profile/rofi.rasi"

Xvfb -displayfd 3 -screen 0 1280x720x24 -nolisten tcp 3>"$tmp/display" >"$tmp/xvfb.log" 2>&1 &
x_pid=$!
await_result test -s "$tmp/display"
export DISPLAY=":$(cat "$tmp/display")"
i3 -c "$XDG_CONFIG_HOME/i3/config" >"$tmp/i3.log" 2>&1 &
i3_pid=$!
wm_ready() { i3-msg -t get_workspaces >/dev/null 2>&1; }
await_result wm_ready
xrandr --current | grep -F '1280x720'
bar_mapped() { xdotool search --onlyvisible --name '^darfinos-notebook-bar$' >/dev/null 2>&1; }
bar_hidden() { ! bar_mapped; }
await_result bar_mapped
bar_window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')
bar_pid=$(xdotool getwindowpid "$bar_window")
xwininfo -id "$bar_window" > "$tmp/bar-geometry"
grep -Eq 'Absolute upper-left Y:[[:space:]]+0$' "$tmp/bar-geometry"
grep -Eq 'Width:[[:space:]]+1280$' "$tmp/bar-geometry"
grep -Eq 'Height:[[:space:]]+28$' "$tmp/bar-geometry"
xprop -id "$bar_window" _NET_WM_WINDOW_TYPE | grep -Fq _NET_WM_WINDOW_TYPE_DOCK
[[ "$(i3-msg -t get_bar_config notebook | python -c 'import json, sys; print(json.load(sys.stdin)["mode"])')" == invisible ]]
cursor_loaded() { xrdb -query | grep -q 'Xcursor.theme:.*Bibata-NotebookTest'; }
await_result cursor_loaded

# Test both GTK versions installed by the runner and the same Qt style
# through two different Qt ABIs. The tests share the real Notebook environment.
dump_xsettings | grep -F 'Net/ThemeName "DarfinOS-Notebook"'
dump_xsettings | grep -F 'Net/IconThemeName "Papirus-Yellow"'
dump_xsettings | grep -F 'Gtk/FontName "OpenMono 10"'
dump_xsettings | grep -F 'Gtk/ApplicationPreferDarkTheme 1'
dump_xsettings | grep -F 'Gtk/CursorThemeName "Bibata-NotebookTest"'
dump_xsettings | grep -F 'Gtk/CursorThemeSize 32'
sh "$profile/session.sh" themed sh -c '
  test "$XCURSOR_THEME" = Bibata-NotebookTest &&
  test "$XCURSOR_SIZE" = 32 &&
  case "$XCURSOR_PATH" in "$XDG_DATA_HOME/icons:"*) true ;; *) false ;; esac
'
for gtk in 3 4; do
  timeout 20 sh "$profile/session.sh" themed python - "$gtk" <<'GTK_THEME'
import gi
import sys
major = int(sys.argv[1])
gi.require_version("Gtk", f"{major}.0")
gi.require_version("Gdk", f"{major}.0")
from gi.repository import Gdk, Gtk
Gtk.init() if major == 4 else Gtk.init([])
window = Gtk.Window()
assert Gtk.Settings.get_default().get_property("gtk-theme-name") == "DarfinOS-Notebook"
settings = Gtk.Settings.get_default()
assert settings.get_property("gtk-icon-theme-name") == "Papirus-Yellow"
assert settings.get_property("gtk-font-name") == "OpenMono 10", settings.get_property("gtk-font-name")
assert settings.get_property("gtk-cursor-theme-name") == "Bibata-NotebookTest"
assert settings.get_property("gtk-cursor-theme-size") == 32
font = window.get_pango_context().get_font_description()
assert font.get_family() == "OpenMono", font.to_string()
if major == 4:
    icons = Gtk.IconTheme.get_for_display(Gdk.Display.get_default())
    path = icons.lookup_icon("folder", None, 48, 1, Gtk.TextDirection.NONE,
                             Gtk.IconLookupFlags(0)).get_file().get_path()
else:
    icons = Gtk.IconTheme.get_default()
    path = icons.lookup_icon("folder", 48, Gtk.IconLookupFlags(0)).get_filename()
from pathlib import Path
assert Path(path).resolve().name == "folder-yellow.svg", path
if major == 3:
    valid, color = window.get_style_context().lookup_color("theme_selected_bg_color")
    assert valid and tuple(round(component * 255) for component in (color.red, color.green, color.blue)) == (255, 203, 46)
window.destroy()
GTK_THEME
done
for qt in 5 6; do
  timeout 20 sh "$profile/session.sh" themed python - "$qt" <<'QT_THEME'
import importlib
import sys
qt = importlib.import_module(f"PyQt{sys.argv[1]}.QtWidgets")
gui = importlib.import_module(f"PyQt{sys.argv[1]}.QtGui")
app = qt.QApplication(["notebook-theme-probe"])
window = qt.QWidget()
assert app.font().family() == "OpenMono", app.font().toString()
assert app.font().pointSize() == 10, app.font().toString()
assert gui.QIcon.themeName() == "Papirus-Yellow", gui.QIcon.themeName()
assert not gui.QIcon.fromTheme("folder").isNull()
assert app.style().objectName().lower() == "kvantum", app.style().objectName()
palette = app.palette()
assert palette.highlight().color().name() == "#ffcb2e", palette.highlight().color().name()
assert palette.window().color().name() == "#20242b", palette.window().color().name()
QT_THEME
done

# Compare the cursor's actual XFixes pixels in every toolkit, including libadwaita.
xdotool mousemove 640 716
toolkit_cursor=$(python tests/i3_notebook_mouse_fixture.py cursor)
toolkit_cursor_matches() {
  local cursor_x cursor_y actual
  read -r cursor_x cursor_y < <(xwininfo -id "$1" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {print x+w-12, y+h-12}')
  xdotool mousemove "$cursor_x" "$cursor_y"
  actual=$(python tests/i3_notebook_mouse_fixture.py cursor)
  [[ "$actual" == "$toolkit_cursor" ]] || {
    printf 'Cursor em %s: %s (esperado %s)\n' "$2" "$actual" "$toolkit_cursor" >&2
    return 1
  }
}

# Use the actual preview-like widgets, not only a symbolic named color.
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then mkdir -p "$DARFINOS_PREVIEW_DIR"; fi
for gtk in 3 4 adw; do
  sh "$profile/session.sh" themed python tests/i3_notebook_theme_fixture.py "$gtk" >"$tmp/gtk-$gtk.log" 2>&1 &
  status_pid=$!
  gtk_title="Notebook GTK$gtk swatches"
  if [[ "$gtk" == adw ]]; then gtk_title="Notebook Adw swatches"; fi
  gtk_visible() { xdotool search --onlyvisible --name "^$gtk_title$" >/dev/null 2>&1; }
  await_result gtk_visible
  gtk_window=$(xdotool search --onlyvisible --name "^$gtk_title$")
  gold_visible() {
    magick import -window "$1" -depth 8 -format %c histogram:info:- >"$tmp/widgets.hist"
    python tests/i3_notebook_color_fixture.py "$tmp/widgets.hist" "$2" 100
  }
  await_result gold_visible "$gtk_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$gtk_window" "$gtk_title"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$gtk_window" "$DARFINOS_PREVIEW_DIR/gtk-$gtk-gold.png"
  fi
  if grep -F 'Theme parsing error' "$tmp/gtk-$gtk.log"; then exit 1; fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Qt uses the real selection/progress/slider drawing, font and folder icon too.
for qt in 5 6; do
  sh "$profile/session.sh" themed python tests/i3_notebook_qt_fixture.py "$qt" >"$tmp/qt-$qt.log" 2>&1 &
  status_pid=$!
  qt_visible() { xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$" >/dev/null 2>&1; }
  await_result qt_visible
  qt_window=$(xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$")
  await_result gold_visible "$qt_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$qt_window" "Qt$qt"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$qt_window" "$DARFINOS_PREVIEW_DIR/qt-$qt-gold.png"
  fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Reproduce the inherited blue KDE palette without changing it on disk.
cat >"$XDG_CONFIG_HOME/kdeglobals" <<'KDE_BLUE'
[Colors:Selection]
BackgroundNormal=23,99,190
[Colors:View]
BackgroundNormal=31,45,72
KDE_BLUE
cat >"$XDG_CONFIG_HOME/dolphinrc" <<'DOLPHIN_BLUE'
[UiSettings]
ColorScheme=BreezeDark
DOLPHIN_BLUE
[[ "$(sh "$profile/session.sh" themed kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 255,203,46 ]]
touch "$HOME/selected-item.txt"
sh "$profile/session.sh" dolphin --select "$HOME/selected-item.txt" >"$tmp/dolphin.log" 2>&1 &
status_pid=$!
dolphin_visible() { xdotool search --onlyvisible --class '^dolphin$' >/dev/null 2>&1; }
await_result dolphin_visible
dolphin_window=$(xdotool search --onlyvisible --class '^dolphin$' | head -1)
await_result gold_visible "$dolphin_window" 160
[[ "$(kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 23,99,190 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window "$dolphin_window" "$DARFINOS_PREVIEW_DIR/dolphin-gold.png"
fi
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Default wallpaper is applied at login, before any user image is selected.
wallpaper_loaded() { xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'; }
await_result wallpaper_loaded
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  mkdir -p "$DARFINOS_PREVIEW_DIR"
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-720p.png"
fi

# Check the actual Polybar payload, including loaded i3, fonts and launchers.
status_ready() {
  grep -Fq 'session.sh" shortcuts' "$tmp/polybar.log" && grep -Fq 'Área de trab' "$tmp/polybar.log" &&
    grep -Fq '󰕾 55%' "$tmp/polybar.log" && grep -Fq '󰍬 35%' "$tmp/polybar.log"
}
polybar -l info -s -c "$profile/polybar.ini" notebook >"$tmp/polybar.log" 2>&1 &
status_pid=$!
await_result status_ready
for action in apps window-list shortcuts wallpaper; do
  grep -Fq "session.sh\" $action:" "$tmp/polybar.log"
done
for font in 'OpenMono Nerd' PowerlineSymbols; do
  grep -F "Loaded font" "$tmp/i3.log" | grep -Fq "$font"
done
if grep -Eq 'Ignoring unmatched character|Unrecognized tag|Unclosed action' "$tmp/i3.log"; then
  cat "$tmp/i3.log" >&2
  exit 1
fi
! grep -Fq 'media play-pause' "$tmp/polybar.log"
printf 'Playing' > "$tmp/player-state"
python tests/i3_notebook_mpris_fixture.py "$tmp/player-state" "$tmp/media-event" &
mpris_pid=$!
media_playing() { grep -Fq 'media play-pause darfinos.test:} 󰏤' "$tmp/polybar.log"; }
await_result media_playing
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/media-720p.png"
fi
sh "$profile/session.sh" media next darfinos.test
[[ "$(cat "$tmp/media-event")" == Next ]]
sh "$profile/session.sh" media previous darfinos.test
[[ "$(cat "$tmp/media-event")" == Previous ]]
sh "$profile/session.sh" media play-pause darfinos.test
media_paused() { grep -Fq 'media play-pause darfinos.test:} 󰐊' "$tmp/polybar.log"; }
await_result media_paused
[[ "$(cat "$tmp/media-event")" == PlayPause ]]
kill "$mpris_pid"
wait "$mpris_pid" || :
mpris_pid=
media_hidden() {
  local line
  line=$(grep -F '%{l}' "$tmp/polybar.log" | tail -1)
  [[ -n "$line" && "$line" != *'media play-pause'* ]]
}
await_result media_hidden
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Click the Apps label, then close the actual Rofi launcher.
xdotool mousemove 35 14 click 1
rofi_visible() { xdotool search --onlyvisible --class rofi >/dev/null 2>&1; }
await_result rofi_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/rofi-720p.png"
fi
xdotool key Escape
rofi_closed() { ! rofi_visible; }
await_result rofi_closed

popup_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$' >/dev/null 2>&1; }
popup_closed() { ! popup_visible; }
popup_y() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | grep -Eq 'Absolute upper-left Y:[[:space:]]+2[89]$'
}
# A root click opens the desktop menu, with no clipping at the bottom right.
xdotool mousemove 1276 715 click 3
await_result popup_visible
context_menu_position() {
  local window
  window=$(xdotool search --onlyvisible --name '^Área de trabalho$' | tail -1) || return 1
  [[ -n "$window" ]] && xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x > 750 && y > 280 && w > 50 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result context_menu_position
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-menu-720p.png"
fi
xdotool key Escape
await_result popup_closed

# Prove the right-click pass-through with an independent X11 application.
python tests/i3_notebook_mouse_fixture.py "$tmp/app-right-click" &
status_pid=$!
find_test_app() {
  test_app=$(xdotool search --onlyvisible --name '^DarfinOS mouse fixture$' | tail -1)
  [[ -n "$test_app" ]]
}
await_result find_test_app
xdotool mousemove --window "$test_app" 55 60 click 3
await_result test -f "$tmp/app-right-click"
popup_closed
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Compare the real X11 cursor pixels on the root, on the bar and in GTK.
cursor_stamp() { python tests/i3_notebook_mouse_fixture.py cursor; }
xdotool mousemove --sync 450 360
root_cursor=$(cursor_stamp)
printf 'Cursor na área de trabalho: %s\n' "$root_cursor"
check_cursor() {
  local actual
  actual=$(cursor_stamp) || return 1
  [[ "$actual" == "$root_cursor" ]] || { printf 'Cursor em %s: %s\n' "$1" "$actual" >&2; return 1; }
}
xdotool mousemove --sync 35 14
await_result check_cursor barra

xdotool key super+F3
await_result popup_visible
await_result popup_y
audio_window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')
xdotool mousemove --sync --window "$audio_window" 35 25
await_result check_cursor popup
# The first available slider gets keyboard focus after the audio backend responds.
# End moves it to 100%; tab to the mic and use Home to verify independence.
audio_output_changed() {
  xdotool key End
  [[ "$(cat "$tmp/sink")" == 1.00 ]]
}
await_result audio_output_changed
[[ "$(cat "$tmp/source")" == 0.35 ]]
xdotool key Tab Tab Home
audio_input_changed() { [[ "$(cat "$tmp/source")" == 0.00 ]]; }
await_result audio_input_changed
[[ "$(cat "$tmp/sink")" == 1.00 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/audio-720p.png"
fi
xdotool key Escape
await_result popup_closed
xdotool key super+F5
await_result popup_visible
calendar_title() { [[ "$(xdotool getwindowname "$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')")" == Calendário ]]; }
await_result calendar_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/calendar-720p.png"
fi
xdotool key Escape
await_result popup_closed
# The power icon is the last module on the right.
xdotool mousemove 1266 14 click 1
await_result popup_visible
session_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Sessão ]]
}
await_result session_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/session-720p.png"
fi
# Navigate from Fechar to Desligar. Cancel first, then explicitly confirm.
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Escape
await_result popup_closed
xdotool key super+F6
await_result session_title
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Shift+Tab Return
await_result test -s "$tmp/power-event"
[[ "$(cat "$tmp/power-event")" == poweroff ]]
await_result popup_closed
# Verify the real Bluetooth module is clickable even with its service disabled.
# No backlight in Xvfb, so bronze on the bar uniquely identifies Bluetooth.
find_bluetooth() {
  bluetooth_x=$(magick import -window root -crop 1280x1+0+3 -depth 8 txt:- |
    awk 'toupper($0) ~ /#BC9859/ {split($1, p, ","); total+=p[1]; count++} END {if (count) print int(total/count); else exit 1}')
}
await_result find_bluetooth
xdotool mousemove "$bluetooth_x" 14 click 1
bluetooth_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Bluetooth ]]
}
await_result bluetooth_title
bluetooth_contained() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x >= 0 && y >= 28 && w > 0 && w <= 370 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result bluetooth_contained
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/bluetooth-off-720p.png"
fi
xdotool key Tab Return
await_result test -f "$tmp/bt-enabled"
await_result bluetooth_contained
xdotool key Escape
await_result popup_closed

fastfetch_output=$(sh "$profile/session.sh" fastfetch --pipe)
[[ "$fastfetch_output" == *Fastfetch* && "$fastfetch_output" == *SYSTEM* ]]
[[ -s "$profile/logo.png" && -s "$XDG_CONFIG_HOME/fastfetch/logo.png" ]]
xdotool key super+F4
fastfetch_visible() { xdotool search --onlyvisible --name '^DarfinOS · Fastfetch$' >/dev/null 2>&1; }
await_result fastfetch_visible
xdotool key super+q
fastfetch_closed() { ! fastfetch_visible; }
await_result fastfetch_closed

# Exercise the real XDG/GTK launch path with two disposable desktop entries.
mkdir -p "$XDG_DATA_HOME/applications"
cat > "$XDG_CONFIG_HOME/mimeapps.list" <<'MIME'
[Default Applications]
x-scheme-handler/http=darfinos-test-browser.desktop;
x-scheme-handler/https=darfinos-test-browser.desktop;
inode/directory=darfinos-test-files.desktop;
MIME
cat > "$XDG_DATA_HOME/applications/darfinos-test-browser.desktop" <<'BROWSER_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test Browser
Exec=touch browser-started
Path=/
NoDisplay=true
MimeType=x-scheme-handler/http;x-scheme-handler/https;
BROWSER_APP
cat > "$XDG_DATA_HOME/applications/darfinos-test-files.desktop" <<'FILES_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test File Manager
Exec=touch files-started
Path=/
NoDisplay=true
MimeType=inode/directory;
FILES_APP
sed -i "s|^Path=/$|Path=$HOME|" "$XDG_DATA_HOME"/applications/*.desktop
xdotool key super+b
await_result test -f "$HOME/browser-started"
sh "$profile/session.sh" files
await_result test -f "$HOME/files-started"
xdotool key super+e
thunar_visible() { xdotool search --onlyvisible --class '^Thunar$' >/dev/null 2>&1; }
await_result thunar_visible
thunar_window=$(xdotool search --onlyvisible --class '^Thunar$' | head -1)
thunar_pid=$(xdotool getwindowpid "$thunar_window")
tr '\0' '\n' <"/proc/$thunar_pid/environ" | grep -Fx 'GTK_THEME=DarfinOS-Notebook'
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/files-720p.png"
fi
i3-msg '[class="^Thunar$"] kill' >/dev/null
bar_mapped

terminal_visible() { xdotool search --onlyvisible --class '^XTerm$' >/dev/null 2>&1; }
xdotool key super+Return
await_result terminal_visible
xdotool key super+shift+0
xdotool key super+0
workspace_focused() {
  i3-msg -t get_workspaces | python -c 'import json, sys; assert any(w["focused"] and w["num"] == int(sys.argv[1]) for w in json.load(sys.stdin))' "$1" 2>/dev/null
}
await_result workspace_focused 10
await_result terminal_visible
xdotool key super+ctrl+Tab
await_result workspace_focused 1
xdotool key super+ctrl+Tab
await_result workspace_focused 10
xdotool key super+shift+q
xdotool key super+1
await_result workspace_focused 1

# Verify task actions and Alt+Tab using separate, ordinary i3 windows.
xterm -T 'Teste A' -name task-a -e sleep 50 &
xterm -T 'Teste B' -name task-b -e sleep 50 &
focused_title() { [[ "$(xdotool getactivewindow getwindowname)" == "$1" ]]; }
task_state() {
  python - "$profile" "$@" <<'STATE'
import sys
sys.path.insert(0, sys.argv[1])
from windows import snapshot
title, key, value = sys.argv[2:]
assert any(w.title == title and bool(getattr(w, key)) == (value == "yes") for w in snapshot())
STATE
}
await_result task_state 'Teste A' hidden no
await_result task_state 'Teste B' hidden no
i3-msg '[instance="^task-a$"] focus' >/dev/null
await_result focused_title 'Teste A'
xdotool keydown Alt_L key Tab
switcher_visible() { xdotool search --onlyvisible --class '^DarfinOSAltTab$' >/dev/null 2>&1; }
await_result switcher_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/alt-tab-720p.png"
fi
xdotool keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab
await_result switcher_visible
xdotool key Escape keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab key Shift+Tab keyup Alt_L
await_result focused_title 'Teste B'
xdotool key super+m
await_result task_state 'Teste B' hidden yes
await_result focused_title 'Teste A'
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating no
await_result focused_title 'Teste B'
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized yes
await_result task_state 'Teste B' floating yes
bar_mapped
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized no
await_result task_state 'Teste B' floating no
xdotool key super+shift+space
await_result task_state 'Teste B' floating yes
xdotool key super+m
await_result task_state 'Teste B' hidden yes
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating yes

# The streamed module exposes only IDs, no titles or shell code from apps.
task_dock_ready() {
  grep -Fq 'session.sh" window-focus ' "$tmp/tasks.log" &&
    grep -Fq 'session.sh" window-list-minimized:' "$tmp/tasks.log"
}
sh "$profile/session.sh" window-dock > "$tmp/tasks.log" &
status_pid=$!
xdotool key super+m
await_result task_dock_ready
i3-msg '[instance="^task-(a|b)$"] kill' >/dev/null
kill "$status_pid"
wait "$status_pid" || :
status_pid=

xdotool key super+F7
settings_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookSettings$' >/dev/null 2>&1; }
await_result settings_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/settings-720p.png"
fi
xdotool key Escape
python - "$profile" <<'PREFERENCES'
import sys
sys.path.insert(0, sys.argv[1])
from settings import DEFAULTS, OVERRIDES, render, write_preferences
data = render(dict(DEFAULTS, inner=12, mouse=False))
write_preferences(data)
assert OVERRIDES.read_text() == data
PREFERENCES
i3 -C -c "$XDG_CONFIG_HOME/i3/config"

# Toggle via the configured keybinding, and verify that a hidden bar can return.
xdotool key super+shift+b
await_result bar_hidden
xdotool key super+shift+b
await_result bar_mapped
[[ "$(xdotool getwindowpid "$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')")" == "$bar_pid" ]]

python - "$profile" <<'WALLPAPER'
import base64
import json
from pathlib import Path
import sys
profile = Path(sys.argv[1])
image = profile / "test wallpaper.png"
image.write_bytes(base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jXioAAAAASUVORK5CYII="))
(profile / "desktop.json").write_text(json.dumps({"wallpaper": str(image)}))
WALLPAPER
python "$profile/desktop.py" desktop-start
xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'

bar_has_height() {
  local window
  window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$') || return 1
  [[ "$window" != *$'\n'* ]] && xwininfo -id "$window" 2>/dev/null | grep -Eq "Height:[[:space:]]+$1$"
}
# X11 can reuse a window ID on restart. Change a visible setting to prove the
# config was actually read again, and ensure a second dock was not created.
sed -i 's/^height = 28px$/height = 32px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 32
sed -i 's/^height = 32px$/height = 28px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 28

# Exercise wheel events on the actual modules with deterministic positions
# independent of the status text, fonts and battery on the test machine.
sed -i -e 's/^modules-left =.*/modules-left = audio brightness/' -e 's/^modules-right =.*/modules-right =/' -e 's/^height = 28px$/height = 29px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 29
printf '0.55\n' > "$tmp/sink"
sleep 0.2
xdotool mousemove 40 14 click 4
await_result grep -Fx 0.60 "$tmp/sink"
xdotool click 5
await_result grep -Fx 0.55 "$tmp/sink"
# The audio prefix, icon and padding take about 70 px in this minimal bar.
xdotool mousemove 100 14 click 4
await_result grep -Fx 65 "$tmp/backlight"
xdotool click 5
await_result grep -Fx 60 "$tmp/backlight"
xdotool click 1
find_brightness_popup() { xdotool search --onlyvisible --name '^Brilho$' >/dev/null 2>&1; }
await_result find_brightness_popup
xdotool key Home
await_result grep -Fx 1 "$tmp/backlight"
xdotool key Escape
await_result popup_closed

pocket_visible() {
  i3-msg -t get_tree | python -c '
import json, sys
def check(node, workspace=""):
    if node["type"] == "workspace":
        workspace = node["name"]
    if "darfinos-pocket" in node.get("marks", []):
        return workspace != "__i3_scratch"
    return any(check(child, workspace) for child in node["nodes"] + node["floating_nodes"])
sys.exit(check(json.load(sys.stdin)) != (sys.argv[1] == "yes"))
' "$1"
}
sh "$profile/session.sh" pocket
await_result pocket_visible yes
sh "$profile/session.sh" pocket
await_result pocket_visible no
sh "$profile/session.sh" pocket
await_result pocket_visible yes

dunst_ready() { [[ "$(dunstctl is-paused 2>/dev/null)" == false ]]; }
await_result dunst_ready
dunstify -a DarfinOS "DarfinOS" "Notificações prontas"
notification_visible() { [[ "$(dunstctl count displayed)" == 1 ]]; }
await_result notification_visible
dunstctl close-all
dunstctl history-pop
await_result notification_visible
dunstctl close-all
dunstctl set-paused true
[[ "$(dunstctl is-paused)" == true ]]
dunstctl set-paused false

# Shared notification center uses the same Dunst state as the bar and shortcuts.
source tests/integration_i3_notebook_notifications.sh

# Background apps remain accessible even when they have no i3 window.
source tests/integration_i3_notebook_tray.sh
echo 'i3 Notebook: X11 720p, Polybar geometry and toggling, cursor image, desktop menu and right-click pass-through, wallpaper, Rofi click, audio and backlight wheel, audio sliders, calendar, session, Fastfetch, XDG launchers, workspace keys, Alt+Tab, media dock, GTK3/GTK4 rendered accents, Qt5/Qt6, themed Dolphin and Thunar, contained Bluetooth popup, window dock, minimize/maximize, graphical preferences, scratchpad and Dunst verified.'
 >/dev/null 2>&1; }
bar_hidden() { ! bar_mapped; }
await_result bar_mapped
bar_window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')
bar_pid=$(xdotool getwindowpid "$bar_window")
xwininfo -id "$bar_window" > "$tmp/bar-geometry"
grep -Eq 'Absolute upper-left Y:[[:space:]]+0$' "$tmp/bar-geometry"
grep -Eq 'Width:[[:space:]]+1280$' "$tmp/bar-geometry"
grep -Eq 'Height:[[:space:]]+28$' "$tmp/bar-geometry"
xprop -id "$bar_window" _NET_WM_WINDOW_TYPE | grep -Fq _NET_WM_WINDOW_TYPE_DOCK
[[ "$(i3-msg -t get_bar_config notebook | python -c 'import json, sys; print(json.load(sys.stdin)["mode"])')" == invisible ]]
cursor_loaded() { xrdb -query | grep -q 'Xcursor.theme:.*Bibata-NotebookTest'; }
await_result cursor_loaded

# Test both GTK versions installed by the runner and the same Qt style
# through two different Qt ABIs. The tests share the real Notebook environment.
dump_xsettings | grep -F 'Net/ThemeName "DarfinOS-Notebook"'
dump_xsettings | grep -F 'Net/IconThemeName "Papirus-Yellow"'
dump_xsettings | grep -F 'Gtk/FontName "OpenMono 10"'
dump_xsettings | grep -F 'Gtk/ApplicationPreferDarkTheme 1'
dump_xsettings | grep -F 'Gtk/CursorThemeName "Bibata-NotebookTest"'
dump_xsettings | grep -F 'Gtk/CursorThemeSize 32'
sh "$profile/session.sh" themed sh -c '
  test "$XCURSOR_THEME" = Bibata-NotebookTest &&
  test "$XCURSOR_SIZE" = 32 &&
  case "$XCURSOR_PATH" in "$XDG_DATA_HOME/icons:"*) true ;; *) false ;; esac
'
for gtk in 3 4; do
  timeout 20 sh "$profile/session.sh" themed python - "$gtk" <<'GTK_THEME'
import gi
import sys
major = int(sys.argv[1])
gi.require_version("Gtk", f"{major}.0")
gi.require_version("Gdk", f"{major}.0")
from gi.repository import Gdk, Gtk
Gtk.init() if major == 4 else Gtk.init([])
window = Gtk.Window()
assert Gtk.Settings.get_default().get_property("gtk-theme-name") == "DarfinOS-Notebook"
settings = Gtk.Settings.get_default()
assert settings.get_property("gtk-icon-theme-name") == "Papirus-Yellow"
assert settings.get_property("gtk-font-name") == "OpenMono 10", settings.get_property("gtk-font-name")
assert settings.get_property("gtk-cursor-theme-name") == "Bibata-NotebookTest"
assert settings.get_property("gtk-cursor-theme-size") == 32
font = window.get_pango_context().get_font_description()
assert font.get_family() == "OpenMono", font.to_string()
if major == 4:
    icons = Gtk.IconTheme.get_for_display(Gdk.Display.get_default())
    path = icons.lookup_icon("folder", None, 48, 1, Gtk.TextDirection.NONE,
                             Gtk.IconLookupFlags(0)).get_file().get_path()
else:
    icons = Gtk.IconTheme.get_default()
    path = icons.lookup_icon("folder", 48, Gtk.IconLookupFlags(0)).get_filename()
from pathlib import Path
assert Path(path).resolve().name == "folder-yellow.svg", path
if major == 3:
    valid, color = window.get_style_context().lookup_color("theme_selected_bg_color")
    assert valid and tuple(round(component * 255) for component in (color.red, color.green, color.blue)) == (255, 203, 46)
window.destroy()
GTK_THEME
done
for qt in 5 6; do
  timeout 20 sh "$profile/session.sh" themed python - "$qt" <<'QT_THEME'
import importlib
import sys
qt = importlib.import_module(f"PyQt{sys.argv[1]}.QtWidgets")
gui = importlib.import_module(f"PyQt{sys.argv[1]}.QtGui")
app = qt.QApplication(["notebook-theme-probe"])
window = qt.QWidget()
assert app.font().family() == "OpenMono", app.font().toString()
assert app.font().pointSize() == 10, app.font().toString()
assert gui.QIcon.themeName() == "Papirus-Yellow", gui.QIcon.themeName()
assert not gui.QIcon.fromTheme("folder").isNull()
assert app.style().objectName().lower() == "kvantum", app.style().objectName()
palette = app.palette()
assert palette.highlight().color().name() == "#ffcb2e", palette.highlight().color().name()
assert palette.window().color().name() == "#20242b", palette.window().color().name()
QT_THEME
done

# Compare the cursor's actual XFixes pixels in every toolkit, including libadwaita.
xdotool mousemove 640 716
toolkit_cursor=$(python tests/i3_notebook_mouse_fixture.py cursor)
toolkit_cursor_matches() {
  local cursor_x cursor_y actual
  read -r cursor_x cursor_y < <(xwininfo -id "$1" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {print x+w-12, y+h-12}')
  xdotool mousemove "$cursor_x" "$cursor_y"
  actual=$(python tests/i3_notebook_mouse_fixture.py cursor)
  [[ "$actual" == "$toolkit_cursor" ]] || {
    printf 'Cursor em %s: %s (esperado %s)\n' "$2" "$actual" "$toolkit_cursor" >&2
    return 1
  }
}

# Use the actual preview-like widgets, not only a symbolic named color.
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then mkdir -p "$DARFINOS_PREVIEW_DIR"; fi
for gtk in 3 4 adw; do
  sh "$profile/session.sh" themed python tests/i3_notebook_theme_fixture.py "$gtk" >"$tmp/gtk-$gtk.log" 2>&1 &
  status_pid=$!
  gtk_title="Notebook GTK$gtk swatches"
  if [[ "$gtk" == adw ]]; then gtk_title="Notebook Adw swatches"; fi
  gtk_visible() { xdotool search --onlyvisible --name "^$gtk_title$" >/dev/null 2>&1; }
  await_result gtk_visible
  gtk_window=$(xdotool search --onlyvisible --name "^$gtk_title$")
  gold_visible() {
    magick import -window "$1" -depth 8 -format %c histogram:info:- >"$tmp/widgets.hist"
    python tests/i3_notebook_color_fixture.py "$tmp/widgets.hist" "$2" 100
  }
  await_result gold_visible "$gtk_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$gtk_window" "$gtk_title"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$gtk_window" "$DARFINOS_PREVIEW_DIR/gtk-$gtk-gold.png"
  fi
  if grep -F 'Theme parsing error' "$tmp/gtk-$gtk.log"; then exit 1; fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Qt uses the real selection/progress/slider drawing, font and folder icon too.
for qt in 5 6; do
  sh "$profile/session.sh" themed python tests/i3_notebook_qt_fixture.py "$qt" >"$tmp/qt-$qt.log" 2>&1 &
  status_pid=$!
  qt_visible() { xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$" >/dev/null 2>&1; }
  await_result qt_visible
  qt_window=$(xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$")
  await_result gold_visible "$qt_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$qt_window" "Qt$qt"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$qt_window" "$DARFINOS_PREVIEW_DIR/qt-$qt-gold.png"
  fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Reproduce the inherited blue KDE palette without changing it on disk.
cat >"$XDG_CONFIG_HOME/kdeglobals" <<'KDE_BLUE'
[Colors:Selection]
BackgroundNormal=23,99,190
[Colors:View]
BackgroundNormal=31,45,72
KDE_BLUE
cat >"$XDG_CONFIG_HOME/dolphinrc" <<'DOLPHIN_BLUE'
[UiSettings]
ColorScheme=BreezeDark
DOLPHIN_BLUE
[[ "$(sh "$profile/session.sh" themed kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 255,203,46 ]]
touch "$HOME/selected-item.txt"
sh "$profile/session.sh" dolphin --select "$HOME/selected-item.txt" >"$tmp/dolphin.log" 2>&1 &
status_pid=$!
dolphin_visible() { xdotool search --onlyvisible --class '^dolphin$' >/dev/null 2>&1; }
await_result dolphin_visible
dolphin_window=$(xdotool search --onlyvisible --class '^dolphin$' | head -1)
await_result gold_visible "$dolphin_window" 160
[[ "$(kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 23,99,190 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window "$dolphin_window" "$DARFINOS_PREVIEW_DIR/dolphin-gold.png"
fi
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Default wallpaper is applied at login, before any user image is selected.
wallpaper_loaded() { xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'; }
await_result wallpaper_loaded
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  mkdir -p "$DARFINOS_PREVIEW_DIR"
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-720p.png"
fi

# Check the actual Polybar payload, including loaded i3, fonts and launchers.
status_ready() {
  grep -Fq 'session.sh" shortcuts' "$tmp/polybar.log" && grep -Fq 'Área de trab' "$tmp/polybar.log" &&
    grep -Fq '󰕾 55%' "$tmp/polybar.log" && grep -Fq '󰍬 35%' "$tmp/polybar.log"
}
polybar -l info -s -c "$profile/polybar.ini" notebook >"$tmp/polybar.log" 2>&1 &
status_pid=$!
await_result status_ready
for action in apps window-list shortcuts wallpaper; do
  grep -Fq "session.sh\" $action:" "$tmp/polybar.log"
done
for font in 'OpenMono Nerd' PowerlineSymbols; do
  grep -F "Loaded font" "$tmp/i3.log" | grep -Fq "$font"
done
if grep -Eq 'Ignoring unmatched character|Unrecognized tag|Unclosed action' "$tmp/i3.log"; then
  cat "$tmp/i3.log" >&2
  exit 1
fi
! grep -Fq 'media play-pause' "$tmp/polybar.log"
printf 'Playing' > "$tmp/player-state"
python tests/i3_notebook_mpris_fixture.py "$tmp/player-state" "$tmp/media-event" &
mpris_pid=$!
media_playing() { grep -Fq 'media play-pause darfinos.test:} 󰏤' "$tmp/polybar.log"; }
await_result media_playing
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/media-720p.png"
fi
sh "$profile/session.sh" media next darfinos.test
[[ "$(cat "$tmp/media-event")" == Next ]]
sh "$profile/session.sh" media previous darfinos.test
[[ "$(cat "$tmp/media-event")" == Previous ]]
sh "$profile/session.sh" media play-pause darfinos.test
media_paused() { grep -Fq 'media play-pause darfinos.test:} 󰐊' "$tmp/polybar.log"; }
await_result media_paused
[[ "$(cat "$tmp/media-event")" == PlayPause ]]
kill "$mpris_pid"
wait "$mpris_pid" || :
mpris_pid=
media_hidden() {
  local line
  line=$(grep -F '%{l}' "$tmp/polybar.log" | tail -1)
  [[ -n "$line" && "$line" != *'media play-pause'* ]]
}
await_result media_hidden
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Click the Apps label, then close the actual Rofi launcher.
xdotool mousemove 35 14 click 1
rofi_visible() { xdotool search --onlyvisible --class rofi >/dev/null 2>&1; }
await_result rofi_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/rofi-720p.png"
fi
xdotool key Escape
rofi_closed() { ! rofi_visible; }
await_result rofi_closed

popup_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$' >/dev/null 2>&1; }
popup_closed() { ! popup_visible; }
popup_y() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | grep -Eq 'Absolute upper-left Y:[[:space:]]+2[89]$'
}
# A root click opens the desktop menu, with no clipping at the bottom right.
xdotool mousemove 1276 715 click 3
await_result popup_visible
context_menu_position() {
  local window
  window=$(xdotool search --onlyvisible --name '^Área de trabalho$' | tail -1) || return 1
  [[ -n "$window" ]] && xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x > 750 && y > 280 && w > 50 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result context_menu_position
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-menu-720p.png"
fi
xdotool key Escape
await_result popup_closed

# Prove the right-click pass-through with an independent X11 application.
python tests/i3_notebook_mouse_fixture.py "$tmp/app-right-click" &
status_pid=$!
find_test_app() {
  test_app=$(xdotool search --onlyvisible --name '^DarfinOS mouse fixture$' | tail -1)
  [[ -n "$test_app" ]]
}
await_result find_test_app
xdotool mousemove --window "$test_app" 55 60 click 3
await_result test -f "$tmp/app-right-click"
popup_closed
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Compare the real X11 cursor pixels on the root, on the bar and in GTK.
cursor_stamp() { python tests/i3_notebook_mouse_fixture.py cursor; }
xdotool mousemove --sync 450 360
root_cursor=$(cursor_stamp)
printf 'Cursor na área de trabalho: %s\n' "$root_cursor"
check_cursor() {
  local actual
  actual=$(cursor_stamp) || return 1
  [[ "$actual" == "$root_cursor" ]] || { printf 'Cursor em %s: %s\n' "$1" "$actual" >&2; return 1; }
}
xdotool mousemove --sync 35 14
await_result check_cursor barra

xdotool key super+F3
await_result popup_visible
await_result popup_y
audio_window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')
xdotool mousemove --sync --window "$audio_window" 35 25
await_result check_cursor popup
# The first available slider gets keyboard focus after the audio backend responds.
# End moves it to 100%; tab to the mic and use Home to verify independence.
audio_output_changed() {
  xdotool key End
  [[ "$(cat "$tmp/sink")" == 1.00 ]]
}
await_result audio_output_changed
[[ "$(cat "$tmp/source")" == 0.35 ]]
xdotool key Tab Tab Home
audio_input_changed() { [[ "$(cat "$tmp/source")" == 0.00 ]]; }
await_result audio_input_changed
[[ "$(cat "$tmp/sink")" == 1.00 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/audio-720p.png"
fi
xdotool key Escape
await_result popup_closed
xdotool key super+F5
await_result popup_visible
calendar_title() { [[ "$(xdotool getwindowname "$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')")" == Calendário ]]; }
await_result calendar_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/calendar-720p.png"
fi
xdotool key Escape
await_result popup_closed
# The power icon is the last module on the right.
xdotool mousemove 1266 14 click 1
await_result popup_visible
session_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Sessão ]]
}
await_result session_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/session-720p.png"
fi
# Navigate from Fechar to Desligar. Cancel first, then explicitly confirm.
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Escape
await_result popup_closed
xdotool key super+F6
await_result session_title
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Shift+Tab Return
await_result test -s "$tmp/power-event"
[[ "$(cat "$tmp/power-event")" == poweroff ]]
await_result popup_closed
# Verify the real Bluetooth module is clickable even with its service disabled.
# No backlight in Xvfb, so bronze on the bar uniquely identifies Bluetooth.
find_bluetooth() {
  bluetooth_x=$(magick import -window root -crop 1280x1+0+3 -depth 8 txt:- |
    awk 'toupper($0) ~ /#BC9859/ {split($1, p, ","); total+=p[1]; count++} END {if (count) print int(total/count); else exit 1}')
}
await_result find_bluetooth
xdotool mousemove "$bluetooth_x" 14 click 1
bluetooth_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Bluetooth ]]
}
await_result bluetooth_title
bluetooth_contained() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x >= 0 && y >= 28 && w > 0 && w <= 370 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result bluetooth_contained
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/bluetooth-off-720p.png"
fi
xdotool key Tab Return
await_result test -f "$tmp/bt-enabled"
await_result bluetooth_contained
xdotool key Escape
await_result popup_closed

fastfetch_output=$(sh "$profile/session.sh" fastfetch --pipe)
[[ "$fastfetch_output" == *Fastfetch* && "$fastfetch_output" == *SYSTEM* ]]
[[ -s "$profile/logo.png" && -s "$XDG_CONFIG_HOME/fastfetch/logo.png" ]]
xdotool key super+F4
fastfetch_visible() { xdotool search --onlyvisible --name '^DarfinOS · Fastfetch$' >/dev/null 2>&1; }
await_result fastfetch_visible
xdotool key super+q
fastfetch_closed() { ! fastfetch_visible; }
await_result fastfetch_closed

# Exercise the real XDG/GTK launch path with two disposable desktop entries.
mkdir -p "$XDG_DATA_HOME/applications"
cat > "$XDG_CONFIG_HOME/mimeapps.list" <<'MIME'
[Default Applications]
x-scheme-handler/http=darfinos-test-browser.desktop;
x-scheme-handler/https=darfinos-test-browser.desktop;
inode/directory=darfinos-test-files.desktop;
MIME
cat > "$XDG_DATA_HOME/applications/darfinos-test-browser.desktop" <<'BROWSER_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test Browser
Exec=touch browser-started
Path=/
NoDisplay=true
MimeType=x-scheme-handler/http;x-scheme-handler/https;
BROWSER_APP
cat > "$XDG_DATA_HOME/applications/darfinos-test-files.desktop" <<'FILES_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test File Manager
Exec=touch files-started
Path=/
NoDisplay=true
MimeType=inode/directory;
FILES_APP
sed -i "s|^Path=/$|Path=$HOME|" "$XDG_DATA_HOME"/applications/*.desktop
xdotool key super+b
await_result test -f "$HOME/browser-started"
sh "$profile/session.sh" files
await_result test -f "$HOME/files-started"
xdotool key super+e
thunar_visible() { xdotool search --onlyvisible --class '^Thunar$' >/dev/null 2>&1; }
await_result thunar_visible
thunar_window=$(xdotool search --onlyvisible --class '^Thunar$' | head -1)
thunar_pid=$(xdotool getwindowpid "$thunar_window")
tr '\0' '\n' <"/proc/$thunar_pid/environ" | grep -Fx 'GTK_THEME=DarfinOS-Notebook'
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/files-720p.png"
fi
i3-msg '[class="^Thunar$"] kill' >/dev/null
bar_mapped

terminal_visible() { xdotool search --onlyvisible --class '^XTerm$' >/dev/null 2>&1; }
xdotool key super+Return
await_result terminal_visible
xdotool key super+shift+0
xdotool key super+0
workspace_focused() {
  i3-msg -t get_workspaces | python -c 'import json, sys; assert any(w["focused"] and w["num"] == int(sys.argv[1]) for w in json.load(sys.stdin))' "$1" 2>/dev/null
}
await_result workspace_focused 10
await_result terminal_visible
xdotool key super+ctrl+Tab
await_result workspace_focused 1
xdotool key super+ctrl+Tab
await_result workspace_focused 10
xdotool key super+shift+q
xdotool key super+1
await_result workspace_focused 1

# Verify task actions and Alt+Tab using separate, ordinary i3 windows.
xterm -T 'Teste A' -name task-a -e sleep 50 &
xterm -T 'Teste B' -name task-b -e sleep 50 &
focused_title() { [[ "$(xdotool getactivewindow getwindowname)" == "$1" ]]; }
task_state() {
  python - "$profile" "$@" <<'STATE'
import sys
sys.path.insert(0, sys.argv[1])
from windows import snapshot
title, key, value = sys.argv[2:]
assert any(w.title == title and bool(getattr(w, key)) == (value == "yes") for w in snapshot())
STATE
}
await_result task_state 'Teste A' hidden no
await_result task_state 'Teste B' hidden no
i3-msg '[instance="^task-a$"] focus' >/dev/null
await_result focused_title 'Teste A'
xdotool keydown Alt_L key Tab
switcher_visible() { xdotool search --onlyvisible --class '^DarfinOSAltTab$' >/dev/null 2>&1; }
await_result switcher_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/alt-tab-720p.png"
fi
xdotool keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab
await_result switcher_visible
xdotool key Escape keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab key Shift+Tab keyup Alt_L
await_result focused_title 'Teste B'
xdotool key super+m
await_result task_state 'Teste B' hidden yes
await_result focused_title 'Teste A'
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating no
await_result focused_title 'Teste B'
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized yes
await_result task_state 'Teste B' floating yes
bar_mapped
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized no
await_result task_state 'Teste B' floating no
xdotool key super+shift+space
await_result task_state 'Teste B' floating yes
xdotool key super+m
await_result task_state 'Teste B' hidden yes
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating yes

# The streamed module exposes only IDs, no titles or shell code from apps.
task_dock_ready() {
  grep -Fq 'session.sh" window-focus ' "$tmp/tasks.log" &&
    grep -Fq 'session.sh" window-list-minimized:' "$tmp/tasks.log"
}
sh "$profile/session.sh" window-dock > "$tmp/tasks.log" &
status_pid=$!
xdotool key super+m
await_result task_dock_ready
i3-msg '[instance="^task-(a|b)$"] kill' >/dev/null
kill "$status_pid"
wait "$status_pid" || :
status_pid=

xdotool key super+F7
settings_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookSettings$' >/dev/null 2>&1; }
await_result settings_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/settings-720p.png"
fi
xdotool key Escape
python - "$profile" <<'PREFERENCES'
import sys
sys.path.insert(0, sys.argv[1])
from settings import DEFAULTS, OVERRIDES, render, write_preferences
data = render(dict(DEFAULTS, inner=12, mouse=False))
write_preferences(data)
assert OVERRIDES.read_text() == data
PREFERENCES
i3 -C -c "$XDG_CONFIG_HOME/i3/config"

# Toggle via the configured keybinding, and verify that a hidden bar can return.
xdotool key super+shift+b
await_result bar_hidden
xdotool key super+shift+b
await_result bar_mapped
[[ "$(xdotool getwindowpid "$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')")" == "$bar_pid" ]]

python - "$profile" <<'WALLPAPER'
import base64
import json
from pathlib import Path
import sys
profile = Path(sys.argv[1])
image = profile / "test wallpaper.png"
image.write_bytes(base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jXioAAAAASUVORK5CYII="))
(profile / "desktop.json").write_text(json.dumps({"wallpaper": str(image)}))
WALLPAPER
python "$profile/desktop.py" desktop-start
xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'

bar_has_height() {
  local window
  window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$') || return 1
  [[ "$window" != *$'\n'* ]] && xwininfo -id "$window" 2>/dev/null | grep -Eq "Height:[[:space:]]+$1$"
}
# X11 can reuse a window ID on restart. Change a visible setting to prove the
# config was actually read again, and ensure a second dock was not created.
sed -i 's/^height = 28px$/height = 32px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 32
sed -i 's/^height = 32px$/height = 28px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 28

# Exercise wheel events on the actual modules with deterministic positions
# independent of the status text, fonts and battery on the test machine.
sed -i -e 's/^modules-left =.*/modules-left = audio brightness/' -e 's/^modules-right =.*/modules-right =/' -e 's/^height = 28px$/height = 29px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 29
printf '0.55\n' > "$tmp/sink"
sleep 0.2
xdotool mousemove 40 14 click 4
await_result grep -Fx 0.60 "$tmp/sink"
xdotool click 5
await_result grep -Fx 0.55 "$tmp/sink"
# The audio prefix, icon and padding take about 70 px in this minimal bar.
xdotool mousemove 100 14 click 4
await_result grep -Fx 65 "$tmp/backlight"
xdotool click 5
await_result grep -Fx 60 "$tmp/backlight"
xdotool click 1
find_brightness_popup() { xdotool search --onlyvisible --name '^Brilho$' >/dev/null 2>&1; }
await_result find_brightness_popup
xdotool key Home
await_result grep -Fx 1 "$tmp/backlight"
xdotool key Escape
await_result popup_closed

pocket_visible() {
  i3-msg -t get_tree | python -c '
import json, sys
def check(node, workspace=""):
    if node["type"] == "workspace":
        workspace = node["name"]
    if "darfinos-pocket" in node.get("marks", []):
        return workspace != "__i3_scratch"
    return any(check(child, workspace) for child in node["nodes"] + node["floating_nodes"])
sys.exit(check(json.load(sys.stdin)) != (sys.argv[1] == "yes"))
' "$1"
}
sh "$profile/session.sh" pocket
await_result pocket_visible yes
sh "$profile/session.sh" pocket
await_result pocket_visible no
sh "$profile/session.sh" pocket
await_result pocket_visible yes

dunst_ready() { [[ "$(dunstctl is-paused 2>/dev/null)" == false ]]; }
await_result dunst_ready
dunstify -a DarfinOS "DarfinOS" "Notificações prontas"
notification_visible() { [[ "$(dunstctl count displayed)" == 1 ]]; }
await_result notification_visible
dunstctl close-all
dunstctl history-pop
await_result notification_visible
dunstctl close-all
dunstctl set-paused true
[[ "$(dunstctl is-paused)" == true ]]
dunstctl set-paused false

# Shared notification center uses the same Dunst state as the bar and shortcuts.
source tests/integration_i3_notebook_notifications.sh

# Background apps remain accessible even when they have no i3 window.
source tests/integration_i3_notebook_tray.sh
echo 'i3 Notebook: X11 720p, Polybar geometry and toggling, cursor image, desktop menu and right-click pass-through, wallpaper, Rofi click, audio and backlight wheel, audio sliders, calendar, session, Fastfetch, XDG launchers, workspace keys, Alt+Tab, media dock, GTK3/GTK4 rendered accents, Qt5/Qt6, themed Dolphin and Thunar, contained Bluetooth popup, window dock, minimize/maximize, graphical preferences, scratchpad and Dunst verified.'
 >&2 || :
    fi
    if [[ -f "$tmp/x11-condition" ]]; then cat "$tmp/x11-condition" >&2; fi
    if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
      mkdir -p "$DARFINOS_PREVIEW_DIR"
      for log in i3.log xvfb.log polybar.log x11-condition bar-geometry cursor-probe.log; do
        [[ ! -f "$tmp/$log" ]] || cp "$tmp/$log" "$DARFINOS_PREVIEW_DIR/$log"
      done
    fi
    tail -n 80 "$tmp/i3.log" "$tmp/xvfb.log" "$tmp/polybar.log" "$tmp/dolphin.log" "$tmp"/gtk-*.log "$tmp"/qt-*.log >&2 || :
    if [[ -f "$tmp/widgets.hist" ]]; then sort -nr "$tmp/widgets.hist" | head -20 >&2 || :; fi
  fi
  [[ -z "$tray_steam_pid" ]] || kill "$tray_steam_pid" 2>/dev/null || :
  [[ -z "$tray_connect_pid" ]] || kill "$tray_connect_pid" 2>/dev/null || :
  [[ -z "$mpris_pid" ]] || kill "$mpris_pid" 2>/dev/null || :
  [[ -z "$status_pid" ]] || kill "$status_pid" 2>/dev/null || :
  [[ -z "$i3_pid" ]] || kill "$i3_pid" 2>/dev/null || :
  [[ -z "$x_pid" ]] || kill "$x_pid" 2>/dev/null || :
  wait || :
  rm -rf "$tmp"
}
trap cleanup EXIT
await_result() {
  for ((i = 0; i < 50; i++)); do
    if "$@"; then return 0; fi
    sleep 0.1
  done
  printf 'Timed out: %s\n' "$*" >&2
  return 1
}

python scripts/papirus_yellow.py
grep -Fx 'Theme=Papirus-Yellow' "$XDG_CONFIG_HOME/kdeglobals"
grep -Fx 'Theme=Papirus-Yellow' "$HOME/.trinity/share/config/kdeglobals"
python darfinos_control.py style i3-notebook --apply --all-files
profile="$XDG_CONFIG_HOME/darfinos/i3-notebook"
i3 -C -c "$XDG_CONFIG_HOME/i3/config"
rofi -no-config -rasi-validate "$profile/rofi.rasi"

Xvfb -displayfd 3 -screen 0 1280x720x24 -nolisten tcp 3>"$tmp/display" >"$tmp/xvfb.log" 2>&1 &
x_pid=$!
await_result test -s "$tmp/display"
export DISPLAY=":$(cat "$tmp/display")"
i3 -c "$XDG_CONFIG_HOME/i3/config" >"$tmp/i3.log" 2>&1 &
i3_pid=$!
wm_ready() { i3-msg -t get_workspaces >/dev/null 2>&1; }
await_result wm_ready
xrandr --current | grep -F '1280x720'
bar_mapped() { xdotool search --onlyvisible --name '^darfinos-notebook-bar$' >/dev/null 2>&1; }
bar_hidden() { ! bar_mapped; }
await_result bar_mapped
bar_window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')
bar_pid=$(xdotool getwindowpid "$bar_window")
xwininfo -id "$bar_window" > "$tmp/bar-geometry"
grep -Eq 'Absolute upper-left Y:[[:space:]]+0$' "$tmp/bar-geometry"
grep -Eq 'Width:[[:space:]]+1280$' "$tmp/bar-geometry"
grep -Eq 'Height:[[:space:]]+28$' "$tmp/bar-geometry"
xprop -id "$bar_window" _NET_WM_WINDOW_TYPE | grep -Fq _NET_WM_WINDOW_TYPE_DOCK
[[ "$(i3-msg -t get_bar_config notebook | python -c 'import json, sys; print(json.load(sys.stdin)["mode"])')" == invisible ]]
cursor_loaded() { xrdb -query | grep -q 'Xcursor.theme:.*Bibata-NotebookTest'; }
await_result cursor_loaded

# Test both GTK versions installed by the runner and the same Qt style
# through two different Qt ABIs. The tests share the real Notebook environment.
dump_xsettings | grep -F 'Net/ThemeName "DarfinOS-Notebook"'
dump_xsettings | grep -F 'Net/IconThemeName "Papirus-Yellow"'
dump_xsettings | grep -F 'Gtk/FontName "OpenMono 10"'
dump_xsettings | grep -F 'Gtk/ApplicationPreferDarkTheme 1'
dump_xsettings | grep -F 'Gtk/CursorThemeName "Bibata-NotebookTest"'
dump_xsettings | grep -F 'Gtk/CursorThemeSize 32'
sh "$profile/session.sh" themed sh -c '
  test "$XCURSOR_THEME" = Bibata-NotebookTest &&
  test "$XCURSOR_SIZE" = 32 &&
  case "$XCURSOR_PATH" in "$XDG_DATA_HOME/icons:"*) true ;; *) false ;; esac
'
for gtk in 3 4; do
  timeout 20 sh "$profile/session.sh" themed python - "$gtk" <<'GTK_THEME'
import gi
import sys
major = int(sys.argv[1])
gi.require_version("Gtk", f"{major}.0")
gi.require_version("Gdk", f"{major}.0")
from gi.repository import Gdk, Gtk
Gtk.init() if major == 4 else Gtk.init([])
window = Gtk.Window()
assert Gtk.Settings.get_default().get_property("gtk-theme-name") == "DarfinOS-Notebook"
settings = Gtk.Settings.get_default()
assert settings.get_property("gtk-icon-theme-name") == "Papirus-Yellow"
assert settings.get_property("gtk-font-name") == "OpenMono 10", settings.get_property("gtk-font-name")
assert settings.get_property("gtk-cursor-theme-name") == "Bibata-NotebookTest"
assert settings.get_property("gtk-cursor-theme-size") == 32
font = window.get_pango_context().get_font_description()
assert font.get_family() == "OpenMono", font.to_string()
if major == 4:
    icons = Gtk.IconTheme.get_for_display(Gdk.Display.get_default())
    path = icons.lookup_icon("folder", None, 48, 1, Gtk.TextDirection.NONE,
                             Gtk.IconLookupFlags(0)).get_file().get_path()
else:
    icons = Gtk.IconTheme.get_default()
    path = icons.lookup_icon("folder", 48, Gtk.IconLookupFlags(0)).get_filename()
from pathlib import Path
assert Path(path).resolve().name == "folder-yellow.svg", path
if major == 3:
    valid, color = window.get_style_context().lookup_color("theme_selected_bg_color")
    assert valid and tuple(round(component * 255) for component in (color.red, color.green, color.blue)) == (255, 203, 46)
window.destroy()
GTK_THEME
done
for qt in 5 6; do
  timeout 20 sh "$profile/session.sh" themed python - "$qt" <<'QT_THEME'
import importlib
import sys
qt = importlib.import_module(f"PyQt{sys.argv[1]}.QtWidgets")
gui = importlib.import_module(f"PyQt{sys.argv[1]}.QtGui")
app = qt.QApplication(["notebook-theme-probe"])
window = qt.QWidget()
assert app.font().family() == "OpenMono", app.font().toString()
assert app.font().pointSize() == 10, app.font().toString()
assert gui.QIcon.themeName() == "Papirus-Yellow", gui.QIcon.themeName()
assert not gui.QIcon.fromTheme("folder").isNull()
assert app.style().objectName().lower() == "kvantum", app.style().objectName()
palette = app.palette()
assert palette.highlight().color().name() == "#ffcb2e", palette.highlight().color().name()
assert palette.window().color().name() == "#20242b", palette.window().color().name()
QT_THEME
done

# Compare the cursor's actual XFixes pixels in every toolkit, including libadwaita.
xdotool mousemove 640 716
toolkit_cursor=$(python tests/i3_notebook_mouse_fixture.py cursor)
toolkit_cursor_matches() {
  local cursor_x cursor_y actual
  read -r cursor_x cursor_y < <(xwininfo -id "$1" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {print x+w-12, y+h-12}')
  xdotool mousemove "$cursor_x" "$cursor_y"
  actual=$(python tests/i3_notebook_mouse_fixture.py cursor)
  [[ "$actual" == "$toolkit_cursor" ]] || {
    printf 'Cursor em %s: %s (esperado %s)\n' "$2" "$actual" "$toolkit_cursor" >&2
    return 1
  }
}

# Use the actual preview-like widgets, not only a symbolic named color.
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then mkdir -p "$DARFINOS_PREVIEW_DIR"; fi
for gtk in 3 4 adw; do
  sh "$profile/session.sh" themed python tests/i3_notebook_theme_fixture.py "$gtk" >"$tmp/gtk-$gtk.log" 2>&1 &
  status_pid=$!
  gtk_title="Notebook GTK$gtk swatches"
  if [[ "$gtk" == adw ]]; then gtk_title="Notebook Adw swatches"; fi
  gtk_visible() { xdotool search --onlyvisible --name "^$gtk_title$" >/dev/null 2>&1; }
  await_result gtk_visible
  gtk_window=$(xdotool search --onlyvisible --name "^$gtk_title$")
  gold_visible() {
    magick import -window "$1" -depth 8 -format %c histogram:info:- >"$tmp/widgets.hist"
    python tests/i3_notebook_color_fixture.py "$tmp/widgets.hist" "$2" 100
  }
  await_result gold_visible "$gtk_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$gtk_window" "$gtk_title"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$gtk_window" "$DARFINOS_PREVIEW_DIR/gtk-$gtk-gold.png"
  fi
  if grep -F 'Theme parsing error' "$tmp/gtk-$gtk.log"; then exit 1; fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Qt uses the real selection/progress/slider drawing, font and folder icon too.
for qt in 5 6; do
  sh "$profile/session.sh" themed python tests/i3_notebook_qt_fixture.py "$qt" >"$tmp/qt-$qt.log" 2>&1 &
  status_pid=$!
  qt_visible() { xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$" >/dev/null 2>&1; }
  await_result qt_visible
  qt_window=$(xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$")
  await_result gold_visible "$qt_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$qt_window" "Qt$qt"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$qt_window" "$DARFINOS_PREVIEW_DIR/qt-$qt-gold.png"
  fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Reproduce the inherited blue KDE palette without changing it on disk.
cat >"$XDG_CONFIG_HOME/kdeglobals" <<'KDE_BLUE'
[Colors:Selection]
BackgroundNormal=23,99,190
[Colors:View]
BackgroundNormal=31,45,72
KDE_BLUE
cat >"$XDG_CONFIG_HOME/dolphinrc" <<'DOLPHIN_BLUE'
[UiSettings]
ColorScheme=BreezeDark
DOLPHIN_BLUE
[[ "$(sh "$profile/session.sh" themed kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 255,203,46 ]]
touch "$HOME/selected-item.txt"
sh "$profile/session.sh" dolphin --select "$HOME/selected-item.txt" >"$tmp/dolphin.log" 2>&1 &
status_pid=$!
dolphin_visible() { xdotool search --onlyvisible --class '^dolphin$' >/dev/null 2>&1; }
await_result dolphin_visible
dolphin_window=$(xdotool search --onlyvisible --class '^dolphin$' | head -1)
await_result gold_visible "$dolphin_window" 160
[[ "$(kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 23,99,190 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window "$dolphin_window" "$DARFINOS_PREVIEW_DIR/dolphin-gold.png"
fi
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Default wallpaper is applied at login, before any user image is selected.
wallpaper_loaded() { xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'; }
await_result wallpaper_loaded
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  mkdir -p "$DARFINOS_PREVIEW_DIR"
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-720p.png"
fi

# Check the actual Polybar payload, including loaded i3, fonts and launchers.
status_ready() {
  grep -Fq 'session.sh" shortcuts' "$tmp/polybar.log" && grep -Fq 'Área de trab' "$tmp/polybar.log" &&
    grep -Fq '󰕾 55%' "$tmp/polybar.log" && grep -Fq '󰍬 35%' "$tmp/polybar.log"
}
polybar -l info -s -c "$profile/polybar.ini" notebook >"$tmp/polybar.log" 2>&1 &
status_pid=$!
await_result status_ready
for action in apps window-list shortcuts wallpaper; do
  grep -Fq "session.sh\" $action:" "$tmp/polybar.log"
done
for font in 'OpenMono Nerd' PowerlineSymbols; do
  grep -F "Loaded font" "$tmp/i3.log" | grep -Fq "$font"
done
if grep -Eq 'Ignoring unmatched character|Unrecognized tag|Unclosed action' "$tmp/i3.log"; then
  cat "$tmp/i3.log" >&2
  exit 1
fi
! grep -Fq 'media play-pause' "$tmp/polybar.log"
printf 'Playing' > "$tmp/player-state"
python tests/i3_notebook_mpris_fixture.py "$tmp/player-state" "$tmp/media-event" &
mpris_pid=$!
media_playing() { grep -Fq 'media play-pause darfinos.test:} 󰏤' "$tmp/polybar.log"; }
await_result media_playing
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/media-720p.png"
fi
sh "$profile/session.sh" media next darfinos.test
[[ "$(cat "$tmp/media-event")" == Next ]]
sh "$profile/session.sh" media previous darfinos.test
[[ "$(cat "$tmp/media-event")" == Previous ]]
sh "$profile/session.sh" media play-pause darfinos.test
media_paused() { grep -Fq 'media play-pause darfinos.test:} 󰐊' "$tmp/polybar.log"; }
await_result media_paused
[[ "$(cat "$tmp/media-event")" == PlayPause ]]
kill "$mpris_pid"
wait "$mpris_pid" || :
mpris_pid=
media_hidden() {
  local line
  line=$(grep -F '%{l}' "$tmp/polybar.log" | tail -1)
  [[ -n "$line" && "$line" != *'media play-pause'* ]]
}
await_result media_hidden
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Click the Apps label, then close the actual Rofi launcher.
xdotool mousemove 35 14 click 1
rofi_visible() { xdotool search --onlyvisible --class rofi >/dev/null 2>&1; }
await_result rofi_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/rofi-720p.png"
fi
xdotool key Escape
rofi_closed() { ! rofi_visible; }
await_result rofi_closed

popup_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$' >/dev/null 2>&1; }
popup_closed() { ! popup_visible; }
popup_y() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | grep -Eq 'Absolute upper-left Y:[[:space:]]+2[89]$'
}
# A root click opens the desktop menu, with no clipping at the bottom right.
xdotool mousemove 1276 715 click 3
await_result popup_visible
context_menu_position() {
  local window
  window=$(xdotool search --onlyvisible --name '^Área de trabalho$' | tail -1) || return 1
  [[ -n "$window" ]] && xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x > 750 && y > 280 && w > 50 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result context_menu_position
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-menu-720p.png"
fi
xdotool key Escape
await_result popup_closed

# Prove the right-click pass-through with an independent X11 application.
python tests/i3_notebook_mouse_fixture.py "$tmp/app-right-click" &
status_pid=$!
find_test_app() {
  test_app=$(xdotool search --onlyvisible --name '^DarfinOS mouse fixture$' | tail -1)
  [[ -n "$test_app" ]]
}
await_result find_test_app
xdotool mousemove --window "$test_app" 55 60 click 3
await_result test -f "$tmp/app-right-click"
popup_closed
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Compare the real X11 cursor pixels on the root, on the bar and in GTK.
cursor_stamp() { python tests/i3_notebook_mouse_fixture.py cursor; }
xdotool mousemove --sync 450 360
root_cursor=$(cursor_stamp)
printf 'Cursor na área de trabalho: %s\n' "$root_cursor"
check_cursor() {
  local actual
  actual=$(cursor_stamp) || return 1
  [[ "$actual" == "$root_cursor" ]] || { printf 'Cursor em %s: %s\n' "$1" "$actual" >&2; return 1; }
}
xdotool mousemove --sync 35 14
await_result check_cursor barra

xdotool key super+F3
await_result popup_visible
await_result popup_y
audio_window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')
xdotool mousemove --sync --window "$audio_window" 35 25
await_result check_cursor popup
# The first available slider gets keyboard focus after the audio backend responds.
# End moves it to 100%; tab to the mic and use Home to verify independence.
audio_output_changed() {
  xdotool key End
  [[ "$(cat "$tmp/sink")" == 1.00 ]]
}
await_result audio_output_changed
[[ "$(cat "$tmp/source")" == 0.35 ]]
xdotool key Tab Tab Home
audio_input_changed() { [[ "$(cat "$tmp/source")" == 0.00 ]]; }
await_result audio_input_changed
[[ "$(cat "$tmp/sink")" == 1.00 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/audio-720p.png"
fi
xdotool key Escape
await_result popup_closed
xdotool key super+F5
await_result popup_visible
calendar_title() { [[ "$(xdotool getwindowname "$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')")" == Calendário ]]; }
await_result calendar_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/calendar-720p.png"
fi
xdotool key Escape
await_result popup_closed
# The power icon is the last module on the right.
xdotool mousemove 1266 14 click 1
await_result popup_visible
session_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Sessão ]]
}
await_result session_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/session-720p.png"
fi
# Navigate from Fechar to Desligar. Cancel first, then explicitly confirm.
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Escape
await_result popup_closed
xdotool key super+F6
await_result session_title
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Shift+Tab Return
await_result test -s "$tmp/power-event"
[[ "$(cat "$tmp/power-event")" == poweroff ]]
await_result popup_closed
# Verify the real Bluetooth module is clickable even with its service disabled.
# No backlight in Xvfb, so bronze on the bar uniquely identifies Bluetooth.
find_bluetooth() {
  bluetooth_x=$(magick import -window root -crop 1280x1+0+3 -depth 8 txt:- |
    awk 'toupper($0) ~ /#BC9859/ {split($1, p, ","); total+=p[1]; count++} END {if (count) print int(total/count); else exit 1}')
}
await_result find_bluetooth
xdotool mousemove "$bluetooth_x" 14 click 1
bluetooth_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Bluetooth ]]
}
await_result bluetooth_title
bluetooth_contained() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x >= 0 && y >= 28 && w > 0 && w <= 370 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result bluetooth_contained
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/bluetooth-off-720p.png"
fi
xdotool key Tab Return
await_result test -f "$tmp/bt-enabled"
await_result bluetooth_contained
xdotool key Escape
await_result popup_closed

fastfetch_output=$(sh "$profile/session.sh" fastfetch --pipe)
[[ "$fastfetch_output" == *Fastfetch* && "$fastfetch_output" == *SYSTEM* ]]
[[ -s "$profile/logo.png" && -s "$XDG_CONFIG_HOME/fastfetch/logo.png" ]]
xdotool key super+F4
fastfetch_visible() { xdotool search --onlyvisible --name '^DarfinOS · Fastfetch$' >/dev/null 2>&1; }
await_result fastfetch_visible
xdotool key super+q
fastfetch_closed() { ! fastfetch_visible; }
await_result fastfetch_closed

# Exercise the real XDG/GTK launch path with two disposable desktop entries.
mkdir -p "$XDG_DATA_HOME/applications"
cat > "$XDG_CONFIG_HOME/mimeapps.list" <<'MIME'
[Default Applications]
x-scheme-handler/http=darfinos-test-browser.desktop;
x-scheme-handler/https=darfinos-test-browser.desktop;
inode/directory=darfinos-test-files.desktop;
MIME
cat > "$XDG_DATA_HOME/applications/darfinos-test-browser.desktop" <<'BROWSER_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test Browser
Exec=touch browser-started
Path=/
NoDisplay=true
MimeType=x-scheme-handler/http;x-scheme-handler/https;
BROWSER_APP
cat > "$XDG_DATA_HOME/applications/darfinos-test-files.desktop" <<'FILES_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test File Manager
Exec=touch files-started
Path=/
NoDisplay=true
MimeType=inode/directory;
FILES_APP
sed -i "s|^Path=/$|Path=$HOME|" "$XDG_DATA_HOME"/applications/*.desktop
xdotool key super+b
await_result test -f "$HOME/browser-started"
sh "$profile/session.sh" files
await_result test -f "$HOME/files-started"
xdotool key super+e
thunar_visible() { xdotool search --onlyvisible --class '^Thunar$' >/dev/null 2>&1; }
await_result thunar_visible
thunar_window=$(xdotool search --onlyvisible --class '^Thunar$' | head -1)
thunar_pid=$(xdotool getwindowpid "$thunar_window")
tr '\0' '\n' <"/proc/$thunar_pid/environ" | grep -Fx 'GTK_THEME=DarfinOS-Notebook'
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/files-720p.png"
fi
i3-msg '[class="^Thunar$"] kill' >/dev/null
bar_mapped

terminal_visible() { xdotool search --onlyvisible --class '^XTerm$' >/dev/null 2>&1; }
xdotool key super+Return
await_result terminal_visible
xdotool key super+shift+0
xdotool key super+0
workspace_focused() {
  i3-msg -t get_workspaces | python -c 'import json, sys; assert any(w["focused"] and w["num"] == int(sys.argv[1]) for w in json.load(sys.stdin))' "$1" 2>/dev/null
}
await_result workspace_focused 10
await_result terminal_visible
xdotool key super+ctrl+Tab
await_result workspace_focused 1
xdotool key super+ctrl+Tab
await_result workspace_focused 10
xdotool key super+shift+q
xdotool key super+1
await_result workspace_focused 1

# Verify task actions and Alt+Tab using separate, ordinary i3 windows.
xterm -T 'Teste A' -name task-a -e sleep 50 &
xterm -T 'Teste B' -name task-b -e sleep 50 &
focused_title() { [[ "$(xdotool getactivewindow getwindowname)" == "$1" ]]; }
task_state() {
  python - "$profile" "$@" <<'STATE'
import sys
sys.path.insert(0, sys.argv[1])
from windows import snapshot
title, key, value = sys.argv[2:]
assert any(w.title == title and bool(getattr(w, key)) == (value == "yes") for w in snapshot())
STATE
}
await_result task_state 'Teste A' hidden no
await_result task_state 'Teste B' hidden no
i3-msg '[instance="^task-a$"] focus' >/dev/null
await_result focused_title 'Teste A'
xdotool keydown Alt_L key Tab
switcher_visible() { xdotool search --onlyvisible --class '^DarfinOSAltTab$' >/dev/null 2>&1; }
await_result switcher_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/alt-tab-720p.png"
fi
xdotool keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab
await_result switcher_visible
xdotool key Escape keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab key Shift+Tab keyup Alt_L
await_result focused_title 'Teste B'
xdotool key super+m
await_result task_state 'Teste B' hidden yes
await_result focused_title 'Teste A'
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating no
await_result focused_title 'Teste B'
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized yes
await_result task_state 'Teste B' floating yes
bar_mapped
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized no
await_result task_state 'Teste B' floating no
xdotool key super+shift+space
await_result task_state 'Teste B' floating yes
xdotool key super+m
await_result task_state 'Teste B' hidden yes
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating yes

# The streamed module exposes only IDs, no titles or shell code from apps.
task_dock_ready() {
  grep -Fq 'session.sh" window-focus ' "$tmp/tasks.log" &&
    grep -Fq 'session.sh" window-list-minimized:' "$tmp/tasks.log"
}
sh "$profile/session.sh" window-dock > "$tmp/tasks.log" &
status_pid=$!
xdotool key super+m
await_result task_dock_ready
i3-msg '[instance="^task-(a|b)$"] kill' >/dev/null
kill "$status_pid"
wait "$status_pid" || :
status_pid=

xdotool key super+F7
settings_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookSettings$' >/dev/null 2>&1; }
await_result settings_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/settings-720p.png"
fi
xdotool key Escape
python - "$profile" <<'PREFERENCES'
import sys
sys.path.insert(0, sys.argv[1])
from settings import DEFAULTS, OVERRIDES, render, write_preferences
data = render(dict(DEFAULTS, inner=12, mouse=False))
write_preferences(data)
assert OVERRIDES.read_text() == data
PREFERENCES
i3 -C -c "$XDG_CONFIG_HOME/i3/config"

# Toggle via the configured keybinding, and verify that a hidden bar can return.
xdotool key super+shift+b
await_result bar_hidden
xdotool key super+shift+b
await_result bar_mapped
[[ "$(xdotool getwindowpid "$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')")" == "$bar_pid" ]]

python - "$profile" <<'WALLPAPER'
import base64
import json
from pathlib import Path
import sys
profile = Path(sys.argv[1])
image = profile / "test wallpaper.png"
image.write_bytes(base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jXioAAAAASUVORK5CYII="))
(profile / "desktop.json").write_text(json.dumps({"wallpaper": str(image)}))
WALLPAPER
python "$profile/desktop.py" desktop-start
xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'

bar_has_height() {
  local window
  window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$') || return 1
  [[ "$window" != *$'\n'* ]] && xwininfo -id "$window" 2>/dev/null | grep -Eq "Height:[[:space:]]+$1$"
}
# X11 can reuse a window ID on restart. Change a visible setting to prove the
# config was actually read again, and ensure a second dock was not created.
sed -i 's/^height = 28px$/height = 32px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 32
sed -i 's/^height = 32px$/height = 28px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 28

# Exercise wheel events on the actual modules with deterministic positions
# independent of the status text, fonts and battery on the test machine.
sed -i -e 's/^modules-left =.*/modules-left = audio brightness/' -e 's/^modules-right =.*/modules-right =/' -e 's/^height = 28px$/height = 29px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 29
printf '0.55\n' > "$tmp/sink"
sleep 0.2
xdotool mousemove 40 14 click 4
await_result grep -Fx 0.60 "$tmp/sink"
xdotool click 5
await_result grep -Fx 0.55 "$tmp/sink"
# The audio prefix, icon and padding take about 70 px in this minimal bar.
xdotool mousemove 100 14 click 4
await_result grep -Fx 65 "$tmp/backlight"
xdotool click 5
await_result grep -Fx 60 "$tmp/backlight"
xdotool click 1
find_brightness_popup() { xdotool search --onlyvisible --name '^Brilho$' >/dev/null 2>&1; }
await_result find_brightness_popup
xdotool key Home
await_result grep -Fx 1 "$tmp/backlight"
xdotool key Escape
await_result popup_closed

pocket_visible() {
  i3-msg -t get_tree | python -c '
import json, sys
def check(node, workspace=""):
    if node["type"] == "workspace":
        workspace = node["name"]
    if "darfinos-pocket" in node.get("marks", []):
        return workspace != "__i3_scratch"
    return any(check(child, workspace) for child in node["nodes"] + node["floating_nodes"])
sys.exit(check(json.load(sys.stdin)) != (sys.argv[1] == "yes"))
' "$1"
}
sh "$profile/session.sh" pocket
await_result pocket_visible yes
sh "$profile/session.sh" pocket
await_result pocket_visible no
sh "$profile/session.sh" pocket
await_result pocket_visible yes

dunst_ready() { [[ "$(dunstctl is-paused 2>/dev/null)" == false ]]; }
await_result dunst_ready
dunstify -a DarfinOS "DarfinOS" "Notificações prontas"
notification_visible() { [[ "$(dunstctl count displayed)" == 1 ]]; }
await_result notification_visible
dunstctl close-all
dunstctl history-pop
await_result notification_visible
dunstctl close-all
dunstctl set-paused true
[[ "$(dunstctl is-paused)" == true ]]
dunstctl set-paused false

# Shared notification center uses the same Dunst state as the bar and shortcuts.
source tests/integration_i3_notebook_notifications.sh

# Background apps remain accessible even when they have no i3 window.
source tests/integration_i3_notebook_tray.sh
echo 'i3 Notebook: X11 720p, Polybar geometry and toggling, cursor image, desktop menu and right-click pass-through, wallpaper, Rofi click, audio and backlight wheel, audio sliders, calendar, session, Fastfetch, XDG launchers, workspace keys, Alt+Tab, media dock, GTK3/GTK4 rendered accents, Qt5/Qt6, themed Dolphin and Thunar, contained Bluetooth popup, window dock, minimize/maximize, graphical preferences, scratchpad and Dunst verified.'
)
bar_pid=$(xdotool getwindowpid "$bar_window")
xwininfo -id "$bar_window" > "$tmp/bar-geometry"
grep -Eq 'Absolute upper-left Y:[[:space:]]+0$' "$tmp/bar-geometry"
grep -Eq 'Width:[[:space:]]+1280$' "$tmp/bar-geometry"
grep -Eq 'Height:[[:space:]]+28$' "$tmp/bar-geometry"
xprop -id "$bar_window" _NET_WM_WINDOW_TYPE | grep -Fq _NET_WM_WINDOW_TYPE_DOCK
[[ "$(i3-msg -t get_bar_config notebook | python -c 'import json, sys; print(json.load(sys.stdin)["mode"])')" == invisible ]]
cursor_loaded() { xrdb -query | grep -q 'Xcursor.theme:.*Bibata-NotebookTest'; }
await_result cursor_loaded

# Test both GTK versions installed by the runner and the same Qt style
# through two different Qt ABIs. The tests share the real Notebook environment.
dump_xsettings | grep -F 'Net/ThemeName "DarfinOS-Notebook"'
dump_xsettings | grep -F 'Net/IconThemeName "Papirus-Yellow"'
dump_xsettings | grep -F 'Gtk/FontName "OpenMono 10"'
dump_xsettings | grep -F 'Gtk/ApplicationPreferDarkTheme 1'
dump_xsettings | grep -F 'Gtk/CursorThemeName "Bibata-NotebookTest"'
dump_xsettings | grep -F 'Gtk/CursorThemeSize 32'
sh "$profile/session.sh" themed sh -c '
  test "$XCURSOR_THEME" = Bibata-NotebookTest &&
  test "$XCURSOR_SIZE" = 32 &&
  case "$XCURSOR_PATH" in "$XDG_DATA_HOME/icons:"*) true ;; *) false ;; esac
'
for gtk in 3 4; do
  timeout 20 sh "$profile/session.sh" themed python - "$gtk" <<'GTK_THEME'
import gi
import sys
major = int(sys.argv[1])
gi.require_version("Gtk", f"{major}.0")
gi.require_version("Gdk", f"{major}.0")
from gi.repository import Gdk, Gtk
Gtk.init() if major == 4 else Gtk.init([])
window = Gtk.Window()
assert Gtk.Settings.get_default().get_property("gtk-theme-name") == "DarfinOS-Notebook"
settings = Gtk.Settings.get_default()
assert settings.get_property("gtk-icon-theme-name") == "Papirus-Yellow"
assert settings.get_property("gtk-font-name") == "OpenMono 10", settings.get_property("gtk-font-name")
assert settings.get_property("gtk-cursor-theme-name") == "Bibata-NotebookTest"
assert settings.get_property("gtk-cursor-theme-size") == 32
font = window.get_pango_context().get_font_description()
assert font.get_family() == "OpenMono", font.to_string()
if major == 4:
    icons = Gtk.IconTheme.get_for_display(Gdk.Display.get_default())
    path = icons.lookup_icon("folder", None, 48, 1, Gtk.TextDirection.NONE,
                             Gtk.IconLookupFlags(0)).get_file().get_path()
else:
    icons = Gtk.IconTheme.get_default()
    path = icons.lookup_icon("folder", 48, Gtk.IconLookupFlags(0)).get_filename()
from pathlib import Path
assert Path(path).resolve().name == "folder-yellow.svg", path
if major == 3:
    valid, color = window.get_style_context().lookup_color("theme_selected_bg_color")
    assert valid and tuple(round(component * 255) for component in (color.red, color.green, color.blue)) == (255, 203, 46)
window.destroy()
GTK_THEME
done
for qt in 5 6; do
  timeout 20 sh "$profile/session.sh" themed python - "$qt" <<'QT_THEME'
import importlib
import sys
qt = importlib.import_module(f"PyQt{sys.argv[1]}.QtWidgets")
gui = importlib.import_module(f"PyQt{sys.argv[1]}.QtGui")
app = qt.QApplication(["notebook-theme-probe"])
window = qt.QWidget()
assert app.font().family() == "OpenMono", app.font().toString()
assert app.font().pointSize() == 10, app.font().toString()
assert gui.QIcon.themeName() == "Papirus-Yellow", gui.QIcon.themeName()
assert not gui.QIcon.fromTheme("folder").isNull()
assert app.style().objectName().lower() == "kvantum", app.style().objectName()
palette = app.palette()
assert palette.highlight().color().name() == "#ffcb2e", palette.highlight().color().name()
assert palette.window().color().name() == "#20242b", palette.window().color().name()
QT_THEME
done

# Compare the cursor's actual XFixes pixels in every toolkit, including libadwaita.
xdotool mousemove 640 716
toolkit_cursor=$(python tests/i3_notebook_mouse_fixture.py cursor)
toolkit_cursor_matches() {
  local cursor_x cursor_y actual
  read -r cursor_x cursor_y < <(xwininfo -id "$1" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {print x+w-12, y+h-12}')
  xdotool mousemove "$cursor_x" "$cursor_y"
  actual=$(python tests/i3_notebook_mouse_fixture.py cursor)
  [[ "$actual" == "$toolkit_cursor" ]] || {
    printf 'Cursor em %s: %s (esperado %s)\n' "$2" "$actual" "$toolkit_cursor" >&2
    return 1
  }
}

# Use the actual preview-like widgets, not only a symbolic named color.
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then mkdir -p "$DARFINOS_PREVIEW_DIR"; fi
for gtk in 3 4 adw; do
  sh "$profile/session.sh" themed python tests/i3_notebook_theme_fixture.py "$gtk" >"$tmp/gtk-$gtk.log" 2>&1 &
  status_pid=$!
  gtk_title="Notebook GTK$gtk swatches"
  if [[ "$gtk" == adw ]]; then gtk_title="Notebook Adw swatches"; fi
  gtk_visible() { xdotool search --onlyvisible --name "^$gtk_title$" >/dev/null 2>&1; }
  await_result gtk_visible
  gtk_window=$(xdotool search --onlyvisible --name "^$gtk_title$")
  gold_visible() {
    magick import -window "$1" -depth 8 -format %c histogram:info:- >"$tmp/widgets.hist"
    python tests/i3_notebook_color_fixture.py "$tmp/widgets.hist" "$2" 100
  }
  await_result gold_visible "$gtk_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$gtk_window" "$gtk_title"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$gtk_window" "$DARFINOS_PREVIEW_DIR/gtk-$gtk-gold.png"
  fi
  if grep -F 'Theme parsing error' "$tmp/gtk-$gtk.log"; then exit 1; fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Qt uses the real selection/progress/slider drawing, font and folder icon too.
for qt in 5 6; do
  sh "$profile/session.sh" themed python tests/i3_notebook_qt_fixture.py "$qt" >"$tmp/qt-$qt.log" 2>&1 &
  status_pid=$!
  qt_visible() { xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$" >/dev/null 2>&1; }
  await_result qt_visible
  qt_window=$(xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$")
  await_result gold_visible "$qt_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$qt_window" "Qt$qt"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$qt_window" "$DARFINOS_PREVIEW_DIR/qt-$qt-gold.png"
  fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Reproduce the inherited blue KDE palette without changing it on disk.
cat >"$XDG_CONFIG_HOME/kdeglobals" <<'KDE_BLUE'
[Colors:Selection]
BackgroundNormal=23,99,190
[Colors:View]
BackgroundNormal=31,45,72
KDE_BLUE
cat >"$XDG_CONFIG_HOME/dolphinrc" <<'DOLPHIN_BLUE'
[UiSettings]
ColorScheme=BreezeDark
DOLPHIN_BLUE
[[ "$(sh "$profile/session.sh" themed kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 255,203,46 ]]
touch "$HOME/selected-item.txt"
sh "$profile/session.sh" dolphin --select "$HOME/selected-item.txt" >"$tmp/dolphin.log" 2>&1 &
status_pid=$!
dolphin_visible() { xdotool search --onlyvisible --class '^dolphin$' >/dev/null 2>&1; }
await_result dolphin_visible
dolphin_window=$(xdotool search --onlyvisible --class '^dolphin$' | head -1)
await_result gold_visible "$dolphin_window" 160
[[ "$(kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 23,99,190 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window "$dolphin_window" "$DARFINOS_PREVIEW_DIR/dolphin-gold.png"
fi
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Default wallpaper is applied at login, before any user image is selected.
wallpaper_loaded() { xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'; }
await_result wallpaper_loaded
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  mkdir -p "$DARFINOS_PREVIEW_DIR"
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-720p.png"
fi

# Check the actual Polybar payload, including loaded i3, fonts and launchers.
status_ready() {
  grep -Fq 'session.sh" shortcuts' "$tmp/polybar.log" && grep -Fq 'Área de trab' "$tmp/polybar.log" &&
    grep -Fq '󰕾 55%' "$tmp/polybar.log" && grep -Fq '󰍬 35%' "$tmp/polybar.log"
}
polybar -l info -s -c "$profile/polybar.ini" notebook >"$tmp/polybar.log" 2>&1 &
status_pid=$!
await_result status_ready
for action in apps window-list shortcuts wallpaper; do
  grep -Fq "session.sh\" $action:" "$tmp/polybar.log"
done
for font in 'OpenMono Nerd' PowerlineSymbols; do
  grep -F "Loaded font" "$tmp/i3.log" | grep -Fq "$font"
done
if grep -Eq 'Ignoring unmatched character|Unrecognized tag|Unclosed action' "$tmp/i3.log"; then
  cat "$tmp/i3.log" >&2
  exit 1
fi
! grep -Fq 'media play-pause' "$tmp/polybar.log"
printf 'Playing' > "$tmp/player-state"
python tests/i3_notebook_mpris_fixture.py "$tmp/player-state" "$tmp/media-event" &
mpris_pid=$!
media_playing() { grep -Fq 'media play-pause darfinos.test:} 󰏤' "$tmp/polybar.log"; }
await_result media_playing
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/media-720p.png"
fi
sh "$profile/session.sh" media next darfinos.test
[[ "$(cat "$tmp/media-event")" == Next ]]
sh "$profile/session.sh" media previous darfinos.test
[[ "$(cat "$tmp/media-event")" == Previous ]]
sh "$profile/session.sh" media play-pause darfinos.test
media_paused() { grep -Fq 'media play-pause darfinos.test:} 󰐊' "$tmp/polybar.log"; }
await_result media_paused
[[ "$(cat "$tmp/media-event")" == PlayPause ]]
kill "$mpris_pid"
wait "$mpris_pid" || :
mpris_pid=
media_hidden() {
  local line
  line=$(grep -F '%{l}' "$tmp/polybar.log" | tail -1)
  [[ -n "$line" && "$line" != *'media play-pause'* ]]
}
await_result media_hidden
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Click the Apps label, then close the actual Rofi launcher.
xdotool mousemove 35 14 click 1
rofi_visible() { xdotool search --onlyvisible --class rofi >/dev/null 2>&1; }
await_result rofi_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/rofi-720p.png"
fi
xdotool key Escape
rofi_closed() { ! rofi_visible; }
await_result rofi_closed

popup_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$' >/dev/null 2>&1; }
popup_closed() { ! popup_visible; }
popup_y() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | grep -Eq 'Absolute upper-left Y:[[:space:]]+2[89]$'
}
# A root click opens the desktop menu, with no clipping at the bottom right.
xdotool mousemove 1276 715 click 3
await_result popup_visible
context_menu_position() {
  local window
  window=$(xdotool search --onlyvisible --name '^Área de trabalho$' | tail -1) || return 1
  [[ -n "$window" ]] && xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x > 750 && y > 280 && w > 50 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result context_menu_position
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-menu-720p.png"
fi
xdotool key Escape
await_result popup_closed

# Prove the right-click pass-through with an independent X11 application.
python tests/i3_notebook_mouse_fixture.py "$tmp/app-right-click" &
status_pid=$!
find_test_app() {
  test_app=$(xdotool search --onlyvisible --name '^DarfinOS mouse fixture$' | tail -1)
  [[ -n "$test_app" ]]
}
await_result find_test_app
xdotool mousemove --window "$test_app" 55 60 click 3
await_result test -f "$tmp/app-right-click"
popup_closed
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Compare the real X11 cursor pixels on the root, on the bar and in GTK.
cursor_stamp() { python tests/i3_notebook_mouse_fixture.py cursor; }
xdotool mousemove --sync 450 360
root_cursor=$(cursor_stamp)
printf 'Cursor na área de trabalho: %s\n' "$root_cursor"
check_cursor() {
  local actual
  actual=$(cursor_stamp) || return 1
  [[ "$actual" == "$root_cursor" ]] || { printf 'Cursor em %s: %s\n' "$1" "$actual" >&2; return 1; }
}
xdotool mousemove --sync 35 14
await_result check_cursor barra

xdotool key super+F3
await_result popup_visible
await_result popup_y
audio_window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')
xdotool mousemove --sync --window "$audio_window" 35 25
await_result check_cursor popup
# The first available slider gets keyboard focus after the audio backend responds.
# End moves it to 100%; tab to the mic and use Home to verify independence.
audio_output_changed() {
  xdotool key End
  [[ "$(cat "$tmp/sink")" == 1.00 ]]
}
await_result audio_output_changed
[[ "$(cat "$tmp/source")" == 0.35 ]]
xdotool key Tab Tab Home
audio_input_changed() { [[ "$(cat "$tmp/source")" == 0.00 ]]; }
await_result audio_input_changed
[[ "$(cat "$tmp/sink")" == 1.00 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/audio-720p.png"
fi
xdotool key Escape
await_result popup_closed
xdotool key super+F5
await_result popup_visible
calendar_title() { [[ "$(xdotool getwindowname "$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')")" == Calendário ]]; }
await_result calendar_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/calendar-720p.png"
fi
xdotool key Escape
await_result popup_closed
# The power icon is the last module on the right.
xdotool mousemove 1266 14 click 1
await_result popup_visible
session_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Sessão ]]
}
await_result session_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/session-720p.png"
fi
# Navigate from Fechar to Desligar. Cancel first, then explicitly confirm.
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Escape
await_result popup_closed
xdotool key super+F6
await_result session_title
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Shift+Tab Return
await_result test -s "$tmp/power-event"
[[ "$(cat "$tmp/power-event")" == poweroff ]]
await_result popup_closed
# Verify the real Bluetooth module is clickable even with its service disabled.
# No backlight in Xvfb, so bronze on the bar uniquely identifies Bluetooth.
find_bluetooth() {
  bluetooth_x=$(magick import -window root -crop 1280x1+0+3 -depth 8 txt:- |
    awk 'toupper($0) ~ /#BC9859/ {split($1, p, ","); total+=p[1]; count++} END {if (count) print int(total/count); else exit 1}')
}
await_result find_bluetooth
xdotool mousemove "$bluetooth_x" 14 click 1
bluetooth_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Bluetooth ]]
}
await_result bluetooth_title
bluetooth_contained() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x >= 0 && y >= 28 && w > 0 && w <= 370 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result bluetooth_contained
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/bluetooth-off-720p.png"
fi
xdotool key Tab Return
await_result test -f "$tmp/bt-enabled"
await_result bluetooth_contained
xdotool key Escape
await_result popup_closed

fastfetch_output=$(sh "$profile/session.sh" fastfetch --pipe)
[[ "$fastfetch_output" == *Fastfetch* && "$fastfetch_output" == *SYSTEM* ]]
[[ -s "$profile/logo.png" && -s "$XDG_CONFIG_HOME/fastfetch/logo.png" ]]
xdotool key super+F4
fastfetch_visible() { xdotool search --onlyvisible --name '^DarfinOS · Fastfetch$' >/dev/null 2>&1; }
await_result fastfetch_visible
xdotool key super+q
fastfetch_closed() { ! fastfetch_visible; }
await_result fastfetch_closed

# Exercise the real XDG/GTK launch path with two disposable desktop entries.
mkdir -p "$XDG_DATA_HOME/applications"
cat > "$XDG_CONFIG_HOME/mimeapps.list" <<'MIME'
[Default Applications]
x-scheme-handler/http=darfinos-test-browser.desktop;
x-scheme-handler/https=darfinos-test-browser.desktop;
inode/directory=darfinos-test-files.desktop;
MIME
cat > "$XDG_DATA_HOME/applications/darfinos-test-browser.desktop" <<'BROWSER_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test Browser
Exec=touch browser-started
Path=/
NoDisplay=true
MimeType=x-scheme-handler/http;x-scheme-handler/https;
BROWSER_APP
cat > "$XDG_DATA_HOME/applications/darfinos-test-files.desktop" <<'FILES_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test File Manager
Exec=touch files-started
Path=/
NoDisplay=true
MimeType=inode/directory;
FILES_APP
sed -i "s|^Path=/$|Path=$HOME|" "$XDG_DATA_HOME"/applications/*.desktop
xdotool key super+b
await_result test -f "$HOME/browser-started"
sh "$profile/session.sh" files
await_result test -f "$HOME/files-started"
xdotool key super+e
thunar_visible() { xdotool search --onlyvisible --class '^Thunar$' >/dev/null 2>&1; }
await_result thunar_visible
thunar_window=$(xdotool search --onlyvisible --class '^Thunar$' | head -1)
thunar_pid=$(xdotool getwindowpid "$thunar_window")
tr '\0' '\n' <"/proc/$thunar_pid/environ" | grep -Fx 'GTK_THEME=DarfinOS-Notebook'
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/files-720p.png"
fi
i3-msg '[class="^Thunar$"] kill' >/dev/null
bar_mapped

terminal_visible() { xdotool search --onlyvisible --class '^XTerm$' >/dev/null 2>&1; }
xdotool key super+Return
await_result terminal_visible
xdotool key super+shift+0
xdotool key super+0
workspace_focused() {
  i3-msg -t get_workspaces | python -c 'import json, sys; assert any(w["focused"] and w["num"] == int(sys.argv[1]) for w in json.load(sys.stdin))' "$1" 2>/dev/null
}
await_result workspace_focused 10
await_result terminal_visible
xdotool key super+ctrl+Tab
await_result workspace_focused 1
xdotool key super+ctrl+Tab
await_result workspace_focused 10
xdotool key super+shift+q
xdotool key super+1
await_result workspace_focused 1

# Verify task actions and Alt+Tab using separate, ordinary i3 windows.
xterm -T 'Teste A' -name task-a -e sleep 50 &
xterm -T 'Teste B' -name task-b -e sleep 50 &
focused_title() { [[ "$(xdotool getactivewindow getwindowname)" == "$1" ]]; }
task_state() {
  python - "$profile" "$@" <<'STATE'
import sys
sys.path.insert(0, sys.argv[1])
from windows import snapshot
title, key, value = sys.argv[2:]
assert any(w.title == title and bool(getattr(w, key)) == (value == "yes") for w in snapshot())
STATE
}
await_result task_state 'Teste A' hidden no
await_result task_state 'Teste B' hidden no
i3-msg '[instance="^task-a$"] focus' >/dev/null
await_result focused_title 'Teste A'
xdotool keydown Alt_L key Tab
switcher_visible() { xdotool search --onlyvisible --class '^DarfinOSAltTab$' >/dev/null 2>&1; }
await_result switcher_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/alt-tab-720p.png"
fi
xdotool keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab
await_result switcher_visible
xdotool key Escape keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab key Shift+Tab keyup Alt_L
await_result focused_title 'Teste B'
xdotool key super+m
await_result task_state 'Teste B' hidden yes
await_result focused_title 'Teste A'
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating no
await_result focused_title 'Teste B'
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized yes
await_result task_state 'Teste B' floating yes
bar_mapped
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized no
await_result task_state 'Teste B' floating no
xdotool key super+shift+space
await_result task_state 'Teste B' floating yes
xdotool key super+m
await_result task_state 'Teste B' hidden yes
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating yes

# The streamed module exposes only IDs, no titles or shell code from apps.
task_dock_ready() {
  grep -Fq 'session.sh" window-focus ' "$tmp/tasks.log" &&
    grep -Fq 'session.sh" window-list-minimized:' "$tmp/tasks.log"
}
sh "$profile/session.sh" window-dock > "$tmp/tasks.log" &
status_pid=$!
xdotool key super+m
await_result task_dock_ready
i3-msg '[instance="^task-(a|b)$"] kill' >/dev/null
kill "$status_pid"
wait "$status_pid" || :
status_pid=

xdotool key super+F7
settings_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookSettings$' >/dev/null 2>&1; }
await_result settings_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/settings-720p.png"
fi
xdotool key Escape
python - "$profile" <<'PREFERENCES'
import sys
sys.path.insert(0, sys.argv[1])
from settings import DEFAULTS, OVERRIDES, render, write_preferences
data = render(dict(DEFAULTS, inner=12, mouse=False))
write_preferences(data)
assert OVERRIDES.read_text() == data
PREFERENCES
i3 -C -c "$XDG_CONFIG_HOME/i3/config"

# Toggle via the configured keybinding, and verify that a hidden bar can return.
xdotool key super+shift+b
await_result bar_hidden
xdotool key super+shift+b
await_result bar_mapped
[[ "$(xdotool getwindowpid "$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')")" == "$bar_pid" ]]

python - "$profile" <<'WALLPAPER'
import base64
import json
from pathlib import Path
import sys
profile = Path(sys.argv[1])
image = profile / "test wallpaper.png"
image.write_bytes(base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jXioAAAAASUVORK5CYII="))
(profile / "desktop.json").write_text(json.dumps({"wallpaper": str(image)}))
WALLPAPER
python "$profile/desktop.py" desktop-start
xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'

bar_has_height() {
  local window
  window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$') || return 1
  [[ "$window" != *$'\n'* ]] && xwininfo -id "$window" 2>/dev/null | grep -Eq "Height:[[:space:]]+$1$"
}
# X11 can reuse a window ID on restart. Change a visible setting to prove the
# config was actually read again, and ensure a second dock was not created.
sed -i 's/^height = 28px$/height = 32px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 32
sed -i 's/^height = 32px$/height = 28px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 28

# Exercise wheel events on the actual modules with deterministic positions
# independent of the status text, fonts and battery on the test machine.
sed -i -e 's/^modules-left =.*/modules-left = audio brightness/' -e 's/^modules-right =.*/modules-right =/' -e 's/^height = 28px$/height = 29px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 29
printf '0.55\n' > "$tmp/sink"
sleep 0.2
xdotool mousemove 40 14 click 4
await_result grep -Fx 0.60 "$tmp/sink"
xdotool click 5
await_result grep -Fx 0.55 "$tmp/sink"
# The audio prefix, icon and padding take about 70 px in this minimal bar.
xdotool mousemove 100 14 click 4
await_result grep -Fx 65 "$tmp/backlight"
xdotool click 5
await_result grep -Fx 60 "$tmp/backlight"
xdotool click 1
find_brightness_popup() { xdotool search --onlyvisible --name '^Brilho$' >/dev/null 2>&1; }
await_result find_brightness_popup
xdotool key Home
await_result grep -Fx 1 "$tmp/backlight"
xdotool key Escape
await_result popup_closed

pocket_visible() {
  i3-msg -t get_tree | python -c '
import json, sys
def check(node, workspace=""):
    if node["type"] == "workspace":
        workspace = node["name"]
    if "darfinos-pocket" in node.get("marks", []):
        return workspace != "__i3_scratch"
    return any(check(child, workspace) for child in node["nodes"] + node["floating_nodes"])
sys.exit(check(json.load(sys.stdin)) != (sys.argv[1] == "yes"))
' "$1"
}
sh "$profile/session.sh" pocket
await_result pocket_visible yes
sh "$profile/session.sh" pocket
await_result pocket_visible no
sh "$profile/session.sh" pocket
await_result pocket_visible yes

dunst_ready() { [[ "$(dunstctl is-paused 2>/dev/null)" == false ]]; }
await_result dunst_ready
dunstify -a DarfinOS "DarfinOS" "Notificações prontas"
notification_visible() { [[ "$(dunstctl count displayed)" == 1 ]]; }
await_result notification_visible
dunstctl close-all
dunstctl history-pop
await_result notification_visible
dunstctl close-all
dunstctl set-paused true
[[ "$(dunstctl is-paused)" == true ]]
dunstctl set-paused false

# Shared notification center uses the same Dunst state as the bar and shortcuts.
source tests/integration_i3_notebook_notifications.sh

# Background apps remain accessible even when they have no i3 window.
source tests/integration_i3_notebook_tray.sh
echo 'i3 Notebook: X11 720p, Polybar geometry and toggling, cursor image, desktop menu and right-click pass-through, wallpaper, Rofi click, audio and backlight wheel, audio sliders, calendar, session, Fastfetch, XDG launchers, workspace keys, Alt+Tab, media dock, GTK3/GTK4 rendered accents, Qt5/Qt6, themed Dolphin and Thunar, contained Bluetooth popup, window dock, minimize/maximize, graphical preferences, scratchpad and Dunst verified.'
 >&2 || :
    fi
    if [[ -f "$tmp/x11-condition" ]]; then cat "$tmp/x11-condition" >&2; fi
    if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
      mkdir -p "$DARFINOS_PREVIEW_DIR"
      for log in i3.log xvfb.log polybar.log x11-condition bar-geometry cursor-probe.log; do
        [[ ! -f "$tmp/$log" ]] || cp "$tmp/$log" "$DARFINOS_PREVIEW_DIR/$log"
      done
    fi
    tail -n 80 "$tmp/i3.log" "$tmp/xvfb.log" "$tmp/polybar.log" "$tmp/dolphin.log" "$tmp"/gtk-*.log "$tmp"/qt-*.log >&2 || :
    if [[ -f "$tmp/widgets.hist" ]]; then sort -nr "$tmp/widgets.hist" | head -20 >&2 || :; fi
  fi
  [[ -z "$tray_steam_pid" ]] || kill "$tray_steam_pid" 2>/dev/null || :
  [[ -z "$tray_connect_pid" ]] || kill "$tray_connect_pid" 2>/dev/null || :
  [[ -z "$mpris_pid" ]] || kill "$mpris_pid" 2>/dev/null || :
  [[ -z "$status_pid" ]] || kill "$status_pid" 2>/dev/null || :
  [[ -z "$i3_pid" ]] || kill "$i3_pid" 2>/dev/null || :
  [[ -z "$x_pid" ]] || kill "$x_pid" 2>/dev/null || :
  wait || :
  rm -rf "$tmp"
}
trap cleanup EXIT
await_result() {
  for ((i = 0; i < 50; i++)); do
    if "$@"; then return 0; fi
    sleep 0.1
  done
  printf 'Timed out: %s\n' "$*" >&2
  return 1
}

python scripts/papirus_yellow.py
grep -Fx 'Theme=Papirus-Yellow' "$XDG_CONFIG_HOME/kdeglobals"
grep -Fx 'Theme=Papirus-Yellow' "$HOME/.trinity/share/config/kdeglobals"
python darfinos_control.py style i3-notebook --apply --all-files
profile="$XDG_CONFIG_HOME/darfinos/i3-notebook"
i3 -C -c "$XDG_CONFIG_HOME/i3/config"
rofi -no-config -rasi-validate "$profile/rofi.rasi"

Xvfb -displayfd 3 -screen 0 1280x720x24 -nolisten tcp 3>"$tmp/display" >"$tmp/xvfb.log" 2>&1 &
x_pid=$!
await_result test -s "$tmp/display"
export DISPLAY=":$(cat "$tmp/display")"
i3 -c "$XDG_CONFIG_HOME/i3/config" >"$tmp/i3.log" 2>&1 &
i3_pid=$!
wm_ready() { i3-msg -t get_workspaces >/dev/null 2>&1; }
await_result wm_ready
xrandr --current | grep -F '1280x720'
bar_mapped() { xdotool search --onlyvisible --name '^darfinos-notebook-bar$' >/dev/null 2>&1; }
bar_hidden() { ! bar_mapped; }
await_result bar_mapped
bar_window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')
bar_pid=$(xdotool getwindowpid "$bar_window")
xwininfo -id "$bar_window" > "$tmp/bar-geometry"
grep -Eq 'Absolute upper-left Y:[[:space:]]+0$' "$tmp/bar-geometry"
grep -Eq 'Width:[[:space:]]+1280$' "$tmp/bar-geometry"
grep -Eq 'Height:[[:space:]]+28$' "$tmp/bar-geometry"
xprop -id "$bar_window" _NET_WM_WINDOW_TYPE | grep -Fq _NET_WM_WINDOW_TYPE_DOCK
[[ "$(i3-msg -t get_bar_config notebook | python -c 'import json, sys; print(json.load(sys.stdin)["mode"])')" == invisible ]]
cursor_loaded() { xrdb -query | grep -q 'Xcursor.theme:.*Bibata-NotebookTest'; }
await_result cursor_loaded

# Test both GTK versions installed by the runner and the same Qt style
# through two different Qt ABIs. The tests share the real Notebook environment.
dump_xsettings | grep -F 'Net/ThemeName "DarfinOS-Notebook"'
dump_xsettings | grep -F 'Net/IconThemeName "Papirus-Yellow"'
dump_xsettings | grep -F 'Gtk/FontName "OpenMono 10"'
dump_xsettings | grep -F 'Gtk/ApplicationPreferDarkTheme 1'
dump_xsettings | grep -F 'Gtk/CursorThemeName "Bibata-NotebookTest"'
dump_xsettings | grep -F 'Gtk/CursorThemeSize 32'
sh "$profile/session.sh" themed sh -c '
  test "$XCURSOR_THEME" = Bibata-NotebookTest &&
  test "$XCURSOR_SIZE" = 32 &&
  case "$XCURSOR_PATH" in "$XDG_DATA_HOME/icons:"*) true ;; *) false ;; esac
'
for gtk in 3 4; do
  timeout 20 sh "$profile/session.sh" themed python - "$gtk" <<'GTK_THEME'
import gi
import sys
major = int(sys.argv[1])
gi.require_version("Gtk", f"{major}.0")
gi.require_version("Gdk", f"{major}.0")
from gi.repository import Gdk, Gtk
Gtk.init() if major == 4 else Gtk.init([])
window = Gtk.Window()
assert Gtk.Settings.get_default().get_property("gtk-theme-name") == "DarfinOS-Notebook"
settings = Gtk.Settings.get_default()
assert settings.get_property("gtk-icon-theme-name") == "Papirus-Yellow"
assert settings.get_property("gtk-font-name") == "OpenMono 10", settings.get_property("gtk-font-name")
assert settings.get_property("gtk-cursor-theme-name") == "Bibata-NotebookTest"
assert settings.get_property("gtk-cursor-theme-size") == 32
font = window.get_pango_context().get_font_description()
assert font.get_family() == "OpenMono", font.to_string()
if major == 4:
    icons = Gtk.IconTheme.get_for_display(Gdk.Display.get_default())
    path = icons.lookup_icon("folder", None, 48, 1, Gtk.TextDirection.NONE,
                             Gtk.IconLookupFlags(0)).get_file().get_path()
else:
    icons = Gtk.IconTheme.get_default()
    path = icons.lookup_icon("folder", 48, Gtk.IconLookupFlags(0)).get_filename()
from pathlib import Path
assert Path(path).resolve().name == "folder-yellow.svg", path
if major == 3:
    valid, color = window.get_style_context().lookup_color("theme_selected_bg_color")
    assert valid and tuple(round(component * 255) for component in (color.red, color.green, color.blue)) == (255, 203, 46)
window.destroy()
GTK_THEME
done
for qt in 5 6; do
  timeout 20 sh "$profile/session.sh" themed python - "$qt" <<'QT_THEME'
import importlib
import sys
qt = importlib.import_module(f"PyQt{sys.argv[1]}.QtWidgets")
gui = importlib.import_module(f"PyQt{sys.argv[1]}.QtGui")
app = qt.QApplication(["notebook-theme-probe"])
window = qt.QWidget()
assert app.font().family() == "OpenMono", app.font().toString()
assert app.font().pointSize() == 10, app.font().toString()
assert gui.QIcon.themeName() == "Papirus-Yellow", gui.QIcon.themeName()
assert not gui.QIcon.fromTheme("folder").isNull()
assert app.style().objectName().lower() == "kvantum", app.style().objectName()
palette = app.palette()
assert palette.highlight().color().name() == "#ffcb2e", palette.highlight().color().name()
assert palette.window().color().name() == "#20242b", palette.window().color().name()
QT_THEME
done

# Compare the cursor's actual XFixes pixels in every toolkit, including libadwaita.
xdotool mousemove 640 716
toolkit_cursor=$(python tests/i3_notebook_mouse_fixture.py cursor)
toolkit_cursor_matches() {
  local cursor_x cursor_y actual
  read -r cursor_x cursor_y < <(xwininfo -id "$1" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {print x+w-12, y+h-12}')
  xdotool mousemove "$cursor_x" "$cursor_y"
  actual=$(python tests/i3_notebook_mouse_fixture.py cursor)
  [[ "$actual" == "$toolkit_cursor" ]] || {
    printf 'Cursor em %s: %s (esperado %s)\n' "$2" "$actual" "$toolkit_cursor" >&2
    return 1
  }
}

# Use the actual preview-like widgets, not only a symbolic named color.
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then mkdir -p "$DARFINOS_PREVIEW_DIR"; fi
for gtk in 3 4 adw; do
  sh "$profile/session.sh" themed python tests/i3_notebook_theme_fixture.py "$gtk" >"$tmp/gtk-$gtk.log" 2>&1 &
  status_pid=$!
  gtk_title="Notebook GTK$gtk swatches"
  if [[ "$gtk" == adw ]]; then gtk_title="Notebook Adw swatches"; fi
  gtk_visible() { xdotool search --onlyvisible --name "^$gtk_title$" >/dev/null 2>&1; }
  await_result gtk_visible
  gtk_window=$(xdotool search --onlyvisible --name "^$gtk_title$")
  gold_visible() {
    magick import -window "$1" -depth 8 -format %c histogram:info:- >"$tmp/widgets.hist"
    python tests/i3_notebook_color_fixture.py "$tmp/widgets.hist" "$2" 100
  }
  await_result gold_visible "$gtk_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$gtk_window" "$gtk_title"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$gtk_window" "$DARFINOS_PREVIEW_DIR/gtk-$gtk-gold.png"
  fi
  if grep -F 'Theme parsing error' "$tmp/gtk-$gtk.log"; then exit 1; fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Qt uses the real selection/progress/slider drawing, font and folder icon too.
for qt in 5 6; do
  sh "$profile/session.sh" themed python tests/i3_notebook_qt_fixture.py "$qt" >"$tmp/qt-$qt.log" 2>&1 &
  status_pid=$!
  qt_visible() { xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$" >/dev/null 2>&1; }
  await_result qt_visible
  qt_window=$(xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$")
  await_result gold_visible "$qt_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$qt_window" "Qt$qt"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$qt_window" "$DARFINOS_PREVIEW_DIR/qt-$qt-gold.png"
  fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Reproduce the inherited blue KDE palette without changing it on disk.
cat >"$XDG_CONFIG_HOME/kdeglobals" <<'KDE_BLUE'
[Colors:Selection]
BackgroundNormal=23,99,190
[Colors:View]
BackgroundNormal=31,45,72
KDE_BLUE
cat >"$XDG_CONFIG_HOME/dolphinrc" <<'DOLPHIN_BLUE'
[UiSettings]
ColorScheme=BreezeDark
DOLPHIN_BLUE
[[ "$(sh "$profile/session.sh" themed kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 255,203,46 ]]
touch "$HOME/selected-item.txt"
sh "$profile/session.sh" dolphin --select "$HOME/selected-item.txt" >"$tmp/dolphin.log" 2>&1 &
status_pid=$!
dolphin_visible() { xdotool search --onlyvisible --class '^dolphin$' >/dev/null 2>&1; }
await_result dolphin_visible
dolphin_window=$(xdotool search --onlyvisible --class '^dolphin$' | head -1)
await_result gold_visible "$dolphin_window" 160
[[ "$(kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 23,99,190 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window "$dolphin_window" "$DARFINOS_PREVIEW_DIR/dolphin-gold.png"
fi
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Default wallpaper is applied at login, before any user image is selected.
wallpaper_loaded() { xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'; }
await_result wallpaper_loaded
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  mkdir -p "$DARFINOS_PREVIEW_DIR"
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-720p.png"
fi

# Check the actual Polybar payload, including loaded i3, fonts and launchers.
status_ready() {
  grep -Fq 'session.sh" shortcuts' "$tmp/polybar.log" && grep -Fq 'Área de trab' "$tmp/polybar.log" &&
    grep -Fq '󰕾 55%' "$tmp/polybar.log" && grep -Fq '󰍬 35%' "$tmp/polybar.log"
}
polybar -l info -s -c "$profile/polybar.ini" notebook >"$tmp/polybar.log" 2>&1 &
status_pid=$!
await_result status_ready
for action in apps window-list shortcuts wallpaper; do
  grep -Fq "session.sh\" $action:" "$tmp/polybar.log"
done
for font in 'OpenMono Nerd' PowerlineSymbols; do
  grep -F "Loaded font" "$tmp/i3.log" | grep -Fq "$font"
done
if grep -Eq 'Ignoring unmatched character|Unrecognized tag|Unclosed action' "$tmp/i3.log"; then
  cat "$tmp/i3.log" >&2
  exit 1
fi
! grep -Fq 'media play-pause' "$tmp/polybar.log"
printf 'Playing' > "$tmp/player-state"
python tests/i3_notebook_mpris_fixture.py "$tmp/player-state" "$tmp/media-event" &
mpris_pid=$!
media_playing() { grep -Fq 'media play-pause darfinos.test:} 󰏤' "$tmp/polybar.log"; }
await_result media_playing
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/media-720p.png"
fi
sh "$profile/session.sh" media next darfinos.test
[[ "$(cat "$tmp/media-event")" == Next ]]
sh "$profile/session.sh" media previous darfinos.test
[[ "$(cat "$tmp/media-event")" == Previous ]]
sh "$profile/session.sh" media play-pause darfinos.test
media_paused() { grep -Fq 'media play-pause darfinos.test:} 󰐊' "$tmp/polybar.log"; }
await_result media_paused
[[ "$(cat "$tmp/media-event")" == PlayPause ]]
kill "$mpris_pid"
wait "$mpris_pid" || :
mpris_pid=
media_hidden() {
  local line
  line=$(grep -F '%{l}' "$tmp/polybar.log" | tail -1)
  [[ -n "$line" && "$line" != *'media play-pause'* ]]
}
await_result media_hidden
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Click the Apps label, then close the actual Rofi launcher.
xdotool mousemove 35 14 click 1
rofi_visible() { xdotool search --onlyvisible --class rofi >/dev/null 2>&1; }
await_result rofi_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/rofi-720p.png"
fi
xdotool key Escape
rofi_closed() { ! rofi_visible; }
await_result rofi_closed

popup_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$' >/dev/null 2>&1; }
popup_closed() { ! popup_visible; }
popup_y() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | grep -Eq 'Absolute upper-left Y:[[:space:]]+2[89]$'
}
# A root click opens the desktop menu, with no clipping at the bottom right.
xdotool mousemove 1276 715 click 3
await_result popup_visible
context_menu_position() {
  local window
  window=$(xdotool search --onlyvisible --name '^Área de trabalho$' | tail -1) || return 1
  [[ -n "$window" ]] && xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x > 750 && y > 280 && w > 50 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result context_menu_position
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-menu-720p.png"
fi
xdotool key Escape
await_result popup_closed

# Prove the right-click pass-through with an independent X11 application.
python tests/i3_notebook_mouse_fixture.py "$tmp/app-right-click" &
status_pid=$!
find_test_app() {
  test_app=$(xdotool search --onlyvisible --name '^DarfinOS mouse fixture$' | tail -1)
  [[ -n "$test_app" ]]
}
await_result find_test_app
xdotool mousemove --window "$test_app" 55 60 click 3
await_result test -f "$tmp/app-right-click"
popup_closed
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Compare the real X11 cursor pixels on the root, on the bar and in GTK.
cursor_stamp() { python tests/i3_notebook_mouse_fixture.py cursor; }
xdotool mousemove --sync 450 360
root_cursor=$(cursor_stamp)
printf 'Cursor na área de trabalho: %s\n' "$root_cursor"
check_cursor() {
  local actual
  actual=$(cursor_stamp) || return 1
  [[ "$actual" == "$root_cursor" ]] || { printf 'Cursor em %s: %s\n' "$1" "$actual" >&2; return 1; }
}
xdotool mousemove --sync 35 14
await_result check_cursor barra

xdotool key super+F3
await_result popup_visible
await_result popup_y
audio_window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')
xdotool mousemove --sync --window "$audio_window" 35 25
await_result check_cursor popup
# The first available slider gets keyboard focus after the audio backend responds.
# End moves it to 100%; tab to the mic and use Home to verify independence.
audio_output_changed() {
  xdotool key End
  [[ "$(cat "$tmp/sink")" == 1.00 ]]
}
await_result audio_output_changed
[[ "$(cat "$tmp/source")" == 0.35 ]]
xdotool key Tab Tab Home
audio_input_changed() { [[ "$(cat "$tmp/source")" == 0.00 ]]; }
await_result audio_input_changed
[[ "$(cat "$tmp/sink")" == 1.00 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/audio-720p.png"
fi
xdotool key Escape
await_result popup_closed
xdotool key super+F5
await_result popup_visible
calendar_title() { [[ "$(xdotool getwindowname "$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')")" == Calendário ]]; }
await_result calendar_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/calendar-720p.png"
fi
xdotool key Escape
await_result popup_closed
# The power icon is the last module on the right.
xdotool mousemove 1266 14 click 1
await_result popup_visible
session_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Sessão ]]
}
await_result session_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/session-720p.png"
fi
# Navigate from Fechar to Desligar. Cancel first, then explicitly confirm.
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Escape
await_result popup_closed
xdotool key super+F6
await_result session_title
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Shift+Tab Return
await_result test -s "$tmp/power-event"
[[ "$(cat "$tmp/power-event")" == poweroff ]]
await_result popup_closed
# Verify the real Bluetooth module is clickable even with its service disabled.
# No backlight in Xvfb, so bronze on the bar uniquely identifies Bluetooth.
find_bluetooth() {
  bluetooth_x=$(magick import -window root -crop 1280x1+0+3 -depth 8 txt:- |
    awk 'toupper($0) ~ /#BC9859/ {split($1, p, ","); total+=p[1]; count++} END {if (count) print int(total/count); else exit 1}')
}
await_result find_bluetooth
xdotool mousemove "$bluetooth_x" 14 click 1
bluetooth_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Bluetooth ]]
}
await_result bluetooth_title
bluetooth_contained() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x >= 0 && y >= 28 && w > 0 && w <= 370 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result bluetooth_contained
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/bluetooth-off-720p.png"
fi
xdotool key Tab Return
await_result test -f "$tmp/bt-enabled"
await_result bluetooth_contained
xdotool key Escape
await_result popup_closed

fastfetch_output=$(sh "$profile/session.sh" fastfetch --pipe)
[[ "$fastfetch_output" == *Fastfetch* && "$fastfetch_output" == *SYSTEM* ]]
[[ -s "$profile/logo.png" && -s "$XDG_CONFIG_HOME/fastfetch/logo.png" ]]
xdotool key super+F4
fastfetch_visible() { xdotool search --onlyvisible --name '^DarfinOS · Fastfetch$' >/dev/null 2>&1; }
await_result fastfetch_visible
xdotool key super+q
fastfetch_closed() { ! fastfetch_visible; }
await_result fastfetch_closed

# Exercise the real XDG/GTK launch path with two disposable desktop entries.
mkdir -p "$XDG_DATA_HOME/applications"
cat > "$XDG_CONFIG_HOME/mimeapps.list" <<'MIME'
[Default Applications]
x-scheme-handler/http=darfinos-test-browser.desktop;
x-scheme-handler/https=darfinos-test-browser.desktop;
inode/directory=darfinos-test-files.desktop;
MIME
cat > "$XDG_DATA_HOME/applications/darfinos-test-browser.desktop" <<'BROWSER_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test Browser
Exec=touch browser-started
Path=/
NoDisplay=true
MimeType=x-scheme-handler/http;x-scheme-handler/https;
BROWSER_APP
cat > "$XDG_DATA_HOME/applications/darfinos-test-files.desktop" <<'FILES_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test File Manager
Exec=touch files-started
Path=/
NoDisplay=true
MimeType=inode/directory;
FILES_APP
sed -i "s|^Path=/$|Path=$HOME|" "$XDG_DATA_HOME"/applications/*.desktop
xdotool key super+b
await_result test -f "$HOME/browser-started"
sh "$profile/session.sh" files
await_result test -f "$HOME/files-started"
xdotool key super+e
thunar_visible() { xdotool search --onlyvisible --class '^Thunar$' >/dev/null 2>&1; }
await_result thunar_visible
thunar_window=$(xdotool search --onlyvisible --class '^Thunar$' | head -1)
thunar_pid=$(xdotool getwindowpid "$thunar_window")
tr '\0' '\n' <"/proc/$thunar_pid/environ" | grep -Fx 'GTK_THEME=DarfinOS-Notebook'
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/files-720p.png"
fi
i3-msg '[class="^Thunar$"] kill' >/dev/null
bar_mapped

terminal_visible() { xdotool search --onlyvisible --class '^XTerm$' >/dev/null 2>&1; }
xdotool key super+Return
await_result terminal_visible
xdotool key super+shift+0
xdotool key super+0
workspace_focused() {
  i3-msg -t get_workspaces | python -c 'import json, sys; assert any(w["focused"] and w["num"] == int(sys.argv[1]) for w in json.load(sys.stdin))' "$1" 2>/dev/null
}
await_result workspace_focused 10
await_result terminal_visible
xdotool key super+ctrl+Tab
await_result workspace_focused 1
xdotool key super+ctrl+Tab
await_result workspace_focused 10
xdotool key super+shift+q
xdotool key super+1
await_result workspace_focused 1

# Verify task actions and Alt+Tab using separate, ordinary i3 windows.
xterm -T 'Teste A' -name task-a -e sleep 50 &
xterm -T 'Teste B' -name task-b -e sleep 50 &
focused_title() { [[ "$(xdotool getactivewindow getwindowname)" == "$1" ]]; }
task_state() {
  python - "$profile" "$@" <<'STATE'
import sys
sys.path.insert(0, sys.argv[1])
from windows import snapshot
title, key, value = sys.argv[2:]
assert any(w.title == title and bool(getattr(w, key)) == (value == "yes") for w in snapshot())
STATE
}
await_result task_state 'Teste A' hidden no
await_result task_state 'Teste B' hidden no
i3-msg '[instance="^task-a$"] focus' >/dev/null
await_result focused_title 'Teste A'
xdotool keydown Alt_L key Tab
switcher_visible() { xdotool search --onlyvisible --class '^DarfinOSAltTab$' >/dev/null 2>&1; }
await_result switcher_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/alt-tab-720p.png"
fi
xdotool keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab
await_result switcher_visible
xdotool key Escape keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab key Shift+Tab keyup Alt_L
await_result focused_title 'Teste B'
xdotool key super+m
await_result task_state 'Teste B' hidden yes
await_result focused_title 'Teste A'
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating no
await_result focused_title 'Teste B'
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized yes
await_result task_state 'Teste B' floating yes
bar_mapped
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized no
await_result task_state 'Teste B' floating no
xdotool key super+shift+space
await_result task_state 'Teste B' floating yes
xdotool key super+m
await_result task_state 'Teste B' hidden yes
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating yes

# The streamed module exposes only IDs, no titles or shell code from apps.
task_dock_ready() {
  grep -Fq 'session.sh" window-focus ' "$tmp/tasks.log" &&
    grep -Fq 'session.sh" window-list-minimized:' "$tmp/tasks.log"
}
sh "$profile/session.sh" window-dock > "$tmp/tasks.log" &
status_pid=$!
xdotool key super+m
await_result task_dock_ready
i3-msg '[instance="^task-(a|b)$"] kill' >/dev/null
kill "$status_pid"
wait "$status_pid" || :
status_pid=

xdotool key super+F7
settings_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookSettings$' >/dev/null 2>&1; }
await_result settings_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/settings-720p.png"
fi
xdotool key Escape
python - "$profile" <<'PREFERENCES'
import sys
sys.path.insert(0, sys.argv[1])
from settings import DEFAULTS, OVERRIDES, render, write_preferences
data = render(dict(DEFAULTS, inner=12, mouse=False))
write_preferences(data)
assert OVERRIDES.read_text() == data
PREFERENCES
i3 -C -c "$XDG_CONFIG_HOME/i3/config"

# Toggle via the configured keybinding, and verify that a hidden bar can return.
xdotool key super+shift+b
await_result bar_hidden
xdotool key super+shift+b
await_result bar_mapped
[[ "$(xdotool getwindowpid "$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')")" == "$bar_pid" ]]

python - "$profile" <<'WALLPAPER'
import base64
import json
from pathlib import Path
import sys
profile = Path(sys.argv[1])
image = profile / "test wallpaper.png"
image.write_bytes(base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jXioAAAAASUVORK5CYII="))
(profile / "desktop.json").write_text(json.dumps({"wallpaper": str(image)}))
WALLPAPER
python "$profile/desktop.py" desktop-start
xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'

bar_has_height() {
  local window
  window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$') || return 1
  [[ "$window" != *$'\n'* ]] && xwininfo -id "$window" 2>/dev/null | grep -Eq "Height:[[:space:]]+$1$"
}
# X11 can reuse a window ID on restart. Change a visible setting to prove the
# config was actually read again, and ensure a second dock was not created.
sed -i 's/^height = 28px$/height = 32px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 32
sed -i 's/^height = 32px$/height = 28px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 28

# Exercise wheel events on the actual modules with deterministic positions
# independent of the status text, fonts and battery on the test machine.
sed -i -e 's/^modules-left =.*/modules-left = audio brightness/' -e 's/^modules-right =.*/modules-right =/' -e 's/^height = 28px$/height = 29px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 29
printf '0.55\n' > "$tmp/sink"
sleep 0.2
xdotool mousemove 40 14 click 4
await_result grep -Fx 0.60 "$tmp/sink"
xdotool click 5
await_result grep -Fx 0.55 "$tmp/sink"
# The audio prefix, icon and padding take about 70 px in this minimal bar.
xdotool mousemove 100 14 click 4
await_result grep -Fx 65 "$tmp/backlight"
xdotool click 5
await_result grep -Fx 60 "$tmp/backlight"
xdotool click 1
find_brightness_popup() { xdotool search --onlyvisible --name '^Brilho$' >/dev/null 2>&1; }
await_result find_brightness_popup
xdotool key Home
await_result grep -Fx 1 "$tmp/backlight"
xdotool key Escape
await_result popup_closed

pocket_visible() {
  i3-msg -t get_tree | python -c '
import json, sys
def check(node, workspace=""):
    if node["type"] == "workspace":
        workspace = node["name"]
    if "darfinos-pocket" in node.get("marks", []):
        return workspace != "__i3_scratch"
    return any(check(child, workspace) for child in node["nodes"] + node["floating_nodes"])
sys.exit(check(json.load(sys.stdin)) != (sys.argv[1] == "yes"))
' "$1"
}
sh "$profile/session.sh" pocket
await_result pocket_visible yes
sh "$profile/session.sh" pocket
await_result pocket_visible no
sh "$profile/session.sh" pocket
await_result pocket_visible yes

dunst_ready() { [[ "$(dunstctl is-paused 2>/dev/null)" == false ]]; }
await_result dunst_ready
dunstify -a DarfinOS "DarfinOS" "Notificações prontas"
notification_visible() { [[ "$(dunstctl count displayed)" == 1 ]]; }
await_result notification_visible
dunstctl close-all
dunstctl history-pop
await_result notification_visible
dunstctl close-all
dunstctl set-paused true
[[ "$(dunstctl is-paused)" == true ]]
dunstctl set-paused false

# Shared notification center uses the same Dunst state as the bar and shortcuts.
source tests/integration_i3_notebook_notifications.sh

# Background apps remain accessible even when they have no i3 window.
source tests/integration_i3_notebook_tray.sh
echo 'i3 Notebook: X11 720p, Polybar geometry and toggling, cursor image, desktop menu and right-click pass-through, wallpaper, Rofi click, audio and backlight wheel, audio sliders, calendar, session, Fastfetch, XDG launchers, workspace keys, Alt+Tab, media dock, GTK3/GTK4 rendered accents, Qt5/Qt6, themed Dolphin and Thunar, contained Bluetooth popup, window dock, minimize/maximize, graphical preferences, scratchpad and Dunst verified.'
 >/dev/null 2>&1; }
bar_hidden() { ! bar_mapped; }
await_result bar_mapped
bar_window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')
bar_pid=$(xdotool getwindowpid "$bar_window")
xwininfo -id "$bar_window" > "$tmp/bar-geometry"
grep -Eq 'Absolute upper-left Y:[[:space:]]+0$' "$tmp/bar-geometry"
grep -Eq 'Width:[[:space:]]+1280$' "$tmp/bar-geometry"
grep -Eq 'Height:[[:space:]]+28$' "$tmp/bar-geometry"
xprop -id "$bar_window" _NET_WM_WINDOW_TYPE | grep -Fq _NET_WM_WINDOW_TYPE_DOCK
[[ "$(i3-msg -t get_bar_config notebook | python -c 'import json, sys; print(json.load(sys.stdin)["mode"])')" == invisible ]]
cursor_loaded() { xrdb -query | grep -q 'Xcursor.theme:.*Bibata-NotebookTest'; }
await_result cursor_loaded

# Test both GTK versions installed by the runner and the same Qt style
# through two different Qt ABIs. The tests share the real Notebook environment.
dump_xsettings | grep -F 'Net/ThemeName "DarfinOS-Notebook"'
dump_xsettings | grep -F 'Net/IconThemeName "Papirus-Yellow"'
dump_xsettings | grep -F 'Gtk/FontName "OpenMono 10"'
dump_xsettings | grep -F 'Gtk/ApplicationPreferDarkTheme 1'
dump_xsettings | grep -F 'Gtk/CursorThemeName "Bibata-NotebookTest"'
dump_xsettings | grep -F 'Gtk/CursorThemeSize 32'
sh "$profile/session.sh" themed sh -c '
  test "$XCURSOR_THEME" = Bibata-NotebookTest &&
  test "$XCURSOR_SIZE" = 32 &&
  case "$XCURSOR_PATH" in "$XDG_DATA_HOME/icons:"*) true ;; *) false ;; esac
'
for gtk in 3 4; do
  timeout 20 sh "$profile/session.sh" themed python - "$gtk" <<'GTK_THEME'
import gi
import sys
major = int(sys.argv[1])
gi.require_version("Gtk", f"{major}.0")
gi.require_version("Gdk", f"{major}.0")
from gi.repository import Gdk, Gtk
Gtk.init() if major == 4 else Gtk.init([])
window = Gtk.Window()
assert Gtk.Settings.get_default().get_property("gtk-theme-name") == "DarfinOS-Notebook"
settings = Gtk.Settings.get_default()
assert settings.get_property("gtk-icon-theme-name") == "Papirus-Yellow"
assert settings.get_property("gtk-font-name") == "OpenMono 10", settings.get_property("gtk-font-name")
assert settings.get_property("gtk-cursor-theme-name") == "Bibata-NotebookTest"
assert settings.get_property("gtk-cursor-theme-size") == 32
font = window.get_pango_context().get_font_description()
assert font.get_family() == "OpenMono", font.to_string()
if major == 4:
    icons = Gtk.IconTheme.get_for_display(Gdk.Display.get_default())
    path = icons.lookup_icon("folder", None, 48, 1, Gtk.TextDirection.NONE,
                             Gtk.IconLookupFlags(0)).get_file().get_path()
else:
    icons = Gtk.IconTheme.get_default()
    path = icons.lookup_icon("folder", 48, Gtk.IconLookupFlags(0)).get_filename()
from pathlib import Path
assert Path(path).resolve().name == "folder-yellow.svg", path
if major == 3:
    valid, color = window.get_style_context().lookup_color("theme_selected_bg_color")
    assert valid and tuple(round(component * 255) for component in (color.red, color.green, color.blue)) == (255, 203, 46)
window.destroy()
GTK_THEME
done
for qt in 5 6; do
  timeout 20 sh "$profile/session.sh" themed python - "$qt" <<'QT_THEME'
import importlib
import sys
qt = importlib.import_module(f"PyQt{sys.argv[1]}.QtWidgets")
gui = importlib.import_module(f"PyQt{sys.argv[1]}.QtGui")
app = qt.QApplication(["notebook-theme-probe"])
window = qt.QWidget()
assert app.font().family() == "OpenMono", app.font().toString()
assert app.font().pointSize() == 10, app.font().toString()
assert gui.QIcon.themeName() == "Papirus-Yellow", gui.QIcon.themeName()
assert not gui.QIcon.fromTheme("folder").isNull()
assert app.style().objectName().lower() == "kvantum", app.style().objectName()
palette = app.palette()
assert palette.highlight().color().name() == "#ffcb2e", palette.highlight().color().name()
assert palette.window().color().name() == "#20242b", palette.window().color().name()
QT_THEME
done

# Compare the cursor's actual XFixes pixels in every toolkit, including libadwaita.
xdotool mousemove 640 716
toolkit_cursor=$(python tests/i3_notebook_mouse_fixture.py cursor)
toolkit_cursor_matches() {
  local cursor_x cursor_y actual
  read -r cursor_x cursor_y < <(xwininfo -id "$1" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {print x+w-12, y+h-12}')
  xdotool mousemove "$cursor_x" "$cursor_y"
  actual=$(python tests/i3_notebook_mouse_fixture.py cursor)
  [[ "$actual" == "$toolkit_cursor" ]] || {
    printf 'Cursor em %s: %s (esperado %s)\n' "$2" "$actual" "$toolkit_cursor" >&2
    return 1
  }
}

# Use the actual preview-like widgets, not only a symbolic named color.
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then mkdir -p "$DARFINOS_PREVIEW_DIR"; fi
for gtk in 3 4 adw; do
  sh "$profile/session.sh" themed python tests/i3_notebook_theme_fixture.py "$gtk" >"$tmp/gtk-$gtk.log" 2>&1 &
  status_pid=$!
  gtk_title="Notebook GTK$gtk swatches"
  if [[ "$gtk" == adw ]]; then gtk_title="Notebook Adw swatches"; fi
  gtk_visible() { xdotool search --onlyvisible --name "^$gtk_title$" >/dev/null 2>&1; }
  await_result gtk_visible
  gtk_window=$(xdotool search --onlyvisible --name "^$gtk_title$")
  gold_visible() {
    magick import -window "$1" -depth 8 -format %c histogram:info:- >"$tmp/widgets.hist"
    python tests/i3_notebook_color_fixture.py "$tmp/widgets.hist" "$2" 100
  }
  await_result gold_visible "$gtk_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$gtk_window" "$gtk_title"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$gtk_window" "$DARFINOS_PREVIEW_DIR/gtk-$gtk-gold.png"
  fi
  if grep -F 'Theme parsing error' "$tmp/gtk-$gtk.log"; then exit 1; fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Qt uses the real selection/progress/slider drawing, font and folder icon too.
for qt in 5 6; do
  sh "$profile/session.sh" themed python tests/i3_notebook_qt_fixture.py "$qt" >"$tmp/qt-$qt.log" 2>&1 &
  status_pid=$!
  qt_visible() { xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$" >/dev/null 2>&1; }
  await_result qt_visible
  qt_window=$(xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$")
  await_result gold_visible "$qt_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$qt_window" "Qt$qt"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$qt_window" "$DARFINOS_PREVIEW_DIR/qt-$qt-gold.png"
  fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Reproduce the inherited blue KDE palette without changing it on disk.
cat >"$XDG_CONFIG_HOME/kdeglobals" <<'KDE_BLUE'
[Colors:Selection]
BackgroundNormal=23,99,190
[Colors:View]
BackgroundNormal=31,45,72
KDE_BLUE
cat >"$XDG_CONFIG_HOME/dolphinrc" <<'DOLPHIN_BLUE'
[UiSettings]
ColorScheme=BreezeDark
DOLPHIN_BLUE
[[ "$(sh "$profile/session.sh" themed kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 255,203,46 ]]
touch "$HOME/selected-item.txt"
sh "$profile/session.sh" dolphin --select "$HOME/selected-item.txt" >"$tmp/dolphin.log" 2>&1 &
status_pid=$!
dolphin_visible() { xdotool search --onlyvisible --class '^dolphin$' >/dev/null 2>&1; }
await_result dolphin_visible
dolphin_window=$(xdotool search --onlyvisible --class '^dolphin$' | head -1)
await_result gold_visible "$dolphin_window" 160
[[ "$(kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 23,99,190 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window "$dolphin_window" "$DARFINOS_PREVIEW_DIR/dolphin-gold.png"
fi
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Default wallpaper is applied at login, before any user image is selected.
wallpaper_loaded() { xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'; }
await_result wallpaper_loaded
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  mkdir -p "$DARFINOS_PREVIEW_DIR"
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-720p.png"
fi

# Check the actual Polybar payload, including loaded i3, fonts and launchers.
status_ready() {
  grep -Fq 'session.sh" shortcuts' "$tmp/polybar.log" && grep -Fq 'Área de trab' "$tmp/polybar.log" &&
    grep -Fq '󰕾 55%' "$tmp/polybar.log" && grep -Fq '󰍬 35%' "$tmp/polybar.log"
}
polybar -l info -s -c "$profile/polybar.ini" notebook >"$tmp/polybar.log" 2>&1 &
status_pid=$!
await_result status_ready
for action in apps window-list shortcuts wallpaper; do
  grep -Fq "session.sh\" $action:" "$tmp/polybar.log"
done
for font in 'OpenMono Nerd' PowerlineSymbols; do
  grep -F "Loaded font" "$tmp/i3.log" | grep -Fq "$font"
done
if grep -Eq 'Ignoring unmatched character|Unrecognized tag|Unclosed action' "$tmp/i3.log"; then
  cat "$tmp/i3.log" >&2
  exit 1
fi
! grep -Fq 'media play-pause' "$tmp/polybar.log"
printf 'Playing' > "$tmp/player-state"
python tests/i3_notebook_mpris_fixture.py "$tmp/player-state" "$tmp/media-event" &
mpris_pid=$!
media_playing() { grep -Fq 'media play-pause darfinos.test:} 󰏤' "$tmp/polybar.log"; }
await_result media_playing
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/media-720p.png"
fi
sh "$profile/session.sh" media next darfinos.test
[[ "$(cat "$tmp/media-event")" == Next ]]
sh "$profile/session.sh" media previous darfinos.test
[[ "$(cat "$tmp/media-event")" == Previous ]]
sh "$profile/session.sh" media play-pause darfinos.test
media_paused() { grep -Fq 'media play-pause darfinos.test:} 󰐊' "$tmp/polybar.log"; }
await_result media_paused
[[ "$(cat "$tmp/media-event")" == PlayPause ]]
kill "$mpris_pid"
wait "$mpris_pid" || :
mpris_pid=
media_hidden() {
  local line
  line=$(grep -F '%{l}' "$tmp/polybar.log" | tail -1)
  [[ -n "$line" && "$line" != *'media play-pause'* ]]
}
await_result media_hidden
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Click the Apps label, then close the actual Rofi launcher.
xdotool mousemove 35 14 click 1
rofi_visible() { xdotool search --onlyvisible --class rofi >/dev/null 2>&1; }
await_result rofi_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/rofi-720p.png"
fi
xdotool key Escape
rofi_closed() { ! rofi_visible; }
await_result rofi_closed

popup_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$' >/dev/null 2>&1; }
popup_closed() { ! popup_visible; }
popup_y() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | grep -Eq 'Absolute upper-left Y:[[:space:]]+2[89]$'
}
# A root click opens the desktop menu, with no clipping at the bottom right.
xdotool mousemove 1276 715 click 3
await_result popup_visible
context_menu_position() {
  local window
  window=$(xdotool search --onlyvisible --name '^Área de trabalho$' | tail -1) || return 1
  [[ -n "$window" ]] && xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x > 750 && y > 280 && w > 50 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result context_menu_position
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-menu-720p.png"
fi
xdotool key Escape
await_result popup_closed

# Prove the right-click pass-through with an independent X11 application.
python tests/i3_notebook_mouse_fixture.py "$tmp/app-right-click" &
status_pid=$!
find_test_app() {
  test_app=$(xdotool search --onlyvisible --name '^DarfinOS mouse fixture$' | tail -1)
  [[ -n "$test_app" ]]
}
await_result find_test_app
xdotool mousemove --window "$test_app" 55 60 click 3
await_result test -f "$tmp/app-right-click"
popup_closed
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Compare the real X11 cursor pixels on the root, on the bar and in GTK.
cursor_stamp() { python tests/i3_notebook_mouse_fixture.py cursor; }
xdotool mousemove --sync 450 360
root_cursor=$(cursor_stamp)
printf 'Cursor na área de trabalho: %s\n' "$root_cursor"
check_cursor() {
  local actual
  actual=$(cursor_stamp) || return 1
  [[ "$actual" == "$root_cursor" ]] || { printf 'Cursor em %s: %s\n' "$1" "$actual" >&2; return 1; }
}
xdotool mousemove --sync 35 14
await_result check_cursor barra

xdotool key super+F3
await_result popup_visible
await_result popup_y
audio_window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')
xdotool mousemove --sync --window "$audio_window" 35 25
await_result check_cursor popup
# The first available slider gets keyboard focus after the audio backend responds.
# End moves it to 100%; tab to the mic and use Home to verify independence.
audio_output_changed() {
  xdotool key End
  [[ "$(cat "$tmp/sink")" == 1.00 ]]
}
await_result audio_output_changed
[[ "$(cat "$tmp/source")" == 0.35 ]]
xdotool key Tab Tab Home
audio_input_changed() { [[ "$(cat "$tmp/source")" == 0.00 ]]; }
await_result audio_input_changed
[[ "$(cat "$tmp/sink")" == 1.00 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/audio-720p.png"
fi
xdotool key Escape
await_result popup_closed
xdotool key super+F5
await_result popup_visible
calendar_title() { [[ "$(xdotool getwindowname "$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')")" == Calendário ]]; }
await_result calendar_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/calendar-720p.png"
fi
xdotool key Escape
await_result popup_closed
# The power icon is the last module on the right.
xdotool mousemove 1266 14 click 1
await_result popup_visible
session_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Sessão ]]
}
await_result session_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/session-720p.png"
fi
# Navigate from Fechar to Desligar. Cancel first, then explicitly confirm.
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Escape
await_result popup_closed
xdotool key super+F6
await_result session_title
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Shift+Tab Return
await_result test -s "$tmp/power-event"
[[ "$(cat "$tmp/power-event")" == poweroff ]]
await_result popup_closed
# Verify the real Bluetooth module is clickable even with its service disabled.
# No backlight in Xvfb, so bronze on the bar uniquely identifies Bluetooth.
find_bluetooth() {
  bluetooth_x=$(magick import -window root -crop 1280x1+0+3 -depth 8 txt:- |
    awk 'toupper($0) ~ /#BC9859/ {split($1, p, ","); total+=p[1]; count++} END {if (count) print int(total/count); else exit 1}')
}
await_result find_bluetooth
xdotool mousemove "$bluetooth_x" 14 click 1
bluetooth_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Bluetooth ]]
}
await_result bluetooth_title
bluetooth_contained() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x >= 0 && y >= 28 && w > 0 && w <= 370 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result bluetooth_contained
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/bluetooth-off-720p.png"
fi
xdotool key Tab Return
await_result test -f "$tmp/bt-enabled"
await_result bluetooth_contained
xdotool key Escape
await_result popup_closed

fastfetch_output=$(sh "$profile/session.sh" fastfetch --pipe)
[[ "$fastfetch_output" == *Fastfetch* && "$fastfetch_output" == *SYSTEM* ]]
[[ -s "$profile/logo.png" && -s "$XDG_CONFIG_HOME/fastfetch/logo.png" ]]
xdotool key super+F4
fastfetch_visible() { xdotool search --onlyvisible --name '^DarfinOS · Fastfetch$' >/dev/null 2>&1; }
await_result fastfetch_visible
xdotool key super+q
fastfetch_closed() { ! fastfetch_visible; }
await_result fastfetch_closed

# Exercise the real XDG/GTK launch path with two disposable desktop entries.
mkdir -p "$XDG_DATA_HOME/applications"
cat > "$XDG_CONFIG_HOME/mimeapps.list" <<'MIME'
[Default Applications]
x-scheme-handler/http=darfinos-test-browser.desktop;
x-scheme-handler/https=darfinos-test-browser.desktop;
inode/directory=darfinos-test-files.desktop;
MIME
cat > "$XDG_DATA_HOME/applications/darfinos-test-browser.desktop" <<'BROWSER_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test Browser
Exec=touch browser-started
Path=/
NoDisplay=true
MimeType=x-scheme-handler/http;x-scheme-handler/https;
BROWSER_APP
cat > "$XDG_DATA_HOME/applications/darfinos-test-files.desktop" <<'FILES_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test File Manager
Exec=touch files-started
Path=/
NoDisplay=true
MimeType=inode/directory;
FILES_APP
sed -i "s|^Path=/$|Path=$HOME|" "$XDG_DATA_HOME"/applications/*.desktop
xdotool key super+b
await_result test -f "$HOME/browser-started"
sh "$profile/session.sh" files
await_result test -f "$HOME/files-started"
xdotool key super+e
thunar_visible() { xdotool search --onlyvisible --class '^Thunar$' >/dev/null 2>&1; }
await_result thunar_visible
thunar_window=$(xdotool search --onlyvisible --class '^Thunar$' | head -1)
thunar_pid=$(xdotool getwindowpid "$thunar_window")
tr '\0' '\n' <"/proc/$thunar_pid/environ" | grep -Fx 'GTK_THEME=DarfinOS-Notebook'
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/files-720p.png"
fi
i3-msg '[class="^Thunar$"] kill' >/dev/null
bar_mapped

terminal_visible() { xdotool search --onlyvisible --class '^XTerm$' >/dev/null 2>&1; }
xdotool key super+Return
await_result terminal_visible
xdotool key super+shift+0
xdotool key super+0
workspace_focused() {
  i3-msg -t get_workspaces | python -c 'import json, sys; assert any(w["focused"] and w["num"] == int(sys.argv[1]) for w in json.load(sys.stdin))' "$1" 2>/dev/null
}
await_result workspace_focused 10
await_result terminal_visible
xdotool key super+ctrl+Tab
await_result workspace_focused 1
xdotool key super+ctrl+Tab
await_result workspace_focused 10
xdotool key super+shift+q
xdotool key super+1
await_result workspace_focused 1

# Verify task actions and Alt+Tab using separate, ordinary i3 windows.
xterm -T 'Teste A' -name task-a -e sleep 50 &
xterm -T 'Teste B' -name task-b -e sleep 50 &
focused_title() { [[ "$(xdotool getactivewindow getwindowname)" == "$1" ]]; }
task_state() {
  python - "$profile" "$@" <<'STATE'
import sys
sys.path.insert(0, sys.argv[1])
from windows import snapshot
title, key, value = sys.argv[2:]
assert any(w.title == title and bool(getattr(w, key)) == (value == "yes") for w in snapshot())
STATE
}
await_result task_state 'Teste A' hidden no
await_result task_state 'Teste B' hidden no
i3-msg '[instance="^task-a$"] focus' >/dev/null
await_result focused_title 'Teste A'
xdotool keydown Alt_L key Tab
switcher_visible() { xdotool search --onlyvisible --class '^DarfinOSAltTab$' >/dev/null 2>&1; }
await_result switcher_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/alt-tab-720p.png"
fi
xdotool keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab
await_result switcher_visible
xdotool key Escape keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab key Shift+Tab keyup Alt_L
await_result focused_title 'Teste B'
xdotool key super+m
await_result task_state 'Teste B' hidden yes
await_result focused_title 'Teste A'
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating no
await_result focused_title 'Teste B'
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized yes
await_result task_state 'Teste B' floating yes
bar_mapped
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized no
await_result task_state 'Teste B' floating no
xdotool key super+shift+space
await_result task_state 'Teste B' floating yes
xdotool key super+m
await_result task_state 'Teste B' hidden yes
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating yes

# The streamed module exposes only IDs, no titles or shell code from apps.
task_dock_ready() {
  grep -Fq 'session.sh" window-focus ' "$tmp/tasks.log" &&
    grep -Fq 'session.sh" window-list-minimized:' "$tmp/tasks.log"
}
sh "$profile/session.sh" window-dock > "$tmp/tasks.log" &
status_pid=$!
xdotool key super+m
await_result task_dock_ready
i3-msg '[instance="^task-(a|b)$"] kill' >/dev/null
kill "$status_pid"
wait "$status_pid" || :
status_pid=

xdotool key super+F7
settings_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookSettings$' >/dev/null 2>&1; }
await_result settings_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/settings-720p.png"
fi
xdotool key Escape
python - "$profile" <<'PREFERENCES'
import sys
sys.path.insert(0, sys.argv[1])
from settings import DEFAULTS, OVERRIDES, render, write_preferences
data = render(dict(DEFAULTS, inner=12, mouse=False))
write_preferences(data)
assert OVERRIDES.read_text() == data
PREFERENCES
i3 -C -c "$XDG_CONFIG_HOME/i3/config"

# Toggle via the configured keybinding, and verify that a hidden bar can return.
xdotool key super+shift+b
await_result bar_hidden
xdotool key super+shift+b
await_result bar_mapped
[[ "$(xdotool getwindowpid "$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')")" == "$bar_pid" ]]

python - "$profile" <<'WALLPAPER'
import base64
import json
from pathlib import Path
import sys
profile = Path(sys.argv[1])
image = profile / "test wallpaper.png"
image.write_bytes(base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jXioAAAAASUVORK5CYII="))
(profile / "desktop.json").write_text(json.dumps({"wallpaper": str(image)}))
WALLPAPER
python "$profile/desktop.py" desktop-start
xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'

bar_has_height() {
  local window
  window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$') || return 1
  [[ "$window" != *$'\n'* ]] && xwininfo -id "$window" 2>/dev/null | grep -Eq "Height:[[:space:]]+$1$"
}
# X11 can reuse a window ID on restart. Change a visible setting to prove the
# config was actually read again, and ensure a second dock was not created.
sed -i 's/^height = 28px$/height = 32px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 32
sed -i 's/^height = 32px$/height = 28px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 28

# Exercise wheel events on the actual modules with deterministic positions
# independent of the status text, fonts and battery on the test machine.
sed -i -e 's/^modules-left =.*/modules-left = audio brightness/' -e 's/^modules-right =.*/modules-right =/' -e 's/^height = 28px$/height = 29px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 29
printf '0.55\n' > "$tmp/sink"
sleep 0.2
xdotool mousemove 40 14 click 4
await_result grep -Fx 0.60 "$tmp/sink"
xdotool click 5
await_result grep -Fx 0.55 "$tmp/sink"
# The audio prefix, icon and padding take about 70 px in this minimal bar.
xdotool mousemove 100 14 click 4
await_result grep -Fx 65 "$tmp/backlight"
xdotool click 5
await_result grep -Fx 60 "$tmp/backlight"
xdotool click 1
find_brightness_popup() { xdotool search --onlyvisible --name '^Brilho$' >/dev/null 2>&1; }
await_result find_brightness_popup
xdotool key Home
await_result grep -Fx 1 "$tmp/backlight"
xdotool key Escape
await_result popup_closed

pocket_visible() {
  i3-msg -t get_tree | python -c '
import json, sys
def check(node, workspace=""):
    if node["type"] == "workspace":
        workspace = node["name"]
    if "darfinos-pocket" in node.get("marks", []):
        return workspace != "__i3_scratch"
    return any(check(child, workspace) for child in node["nodes"] + node["floating_nodes"])
sys.exit(check(json.load(sys.stdin)) != (sys.argv[1] == "yes"))
' "$1"
}
sh "$profile/session.sh" pocket
await_result pocket_visible yes
sh "$profile/session.sh" pocket
await_result pocket_visible no
sh "$profile/session.sh" pocket
await_result pocket_visible yes

dunst_ready() { [[ "$(dunstctl is-paused 2>/dev/null)" == false ]]; }
await_result dunst_ready
dunstify -a DarfinOS "DarfinOS" "Notificações prontas"
notification_visible() { [[ "$(dunstctl count displayed)" == 1 ]]; }
await_result notification_visible
dunstctl close-all
dunstctl history-pop
await_result notification_visible
dunstctl close-all
dunstctl set-paused true
[[ "$(dunstctl is-paused)" == true ]]
dunstctl set-paused false

# Shared notification center uses the same Dunst state as the bar and shortcuts.
source tests/integration_i3_notebook_notifications.sh

# Background apps remain accessible even when they have no i3 window.
source tests/integration_i3_notebook_tray.sh
echo 'i3 Notebook: X11 720p, Polybar geometry and toggling, cursor image, desktop menu and right-click pass-through, wallpaper, Rofi click, audio and backlight wheel, audio sliders, calendar, session, Fastfetch, XDG launchers, workspace keys, Alt+Tab, media dock, GTK3/GTK4 rendered accents, Qt5/Qt6, themed Dolphin and Thunar, contained Bluetooth popup, window dock, minimize/maximize, graphical preferences, scratchpad and Dunst verified.'
 >&2 || :
    fi
    if [[ -f "$tmp/x11-condition" ]]; then cat "$tmp/x11-condition" >&2; fi
    if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
      mkdir -p "$DARFINOS_PREVIEW_DIR"
      for log in i3.log xvfb.log polybar.log x11-condition bar-geometry cursor-probe.log; do
        [[ ! -f "$tmp/$log" ]] || cp "$tmp/$log" "$DARFINOS_PREVIEW_DIR/$log"
      done
    fi
    tail -n 80 "$tmp/i3.log" "$tmp/xvfb.log" "$tmp/polybar.log" "$tmp/dolphin.log" "$tmp"/gtk-*.log "$tmp"/qt-*.log >&2 || :
    if [[ -f "$tmp/widgets.hist" ]]; then sort -nr "$tmp/widgets.hist" | head -20 >&2 || :; fi
  fi
  [[ -z "$tray_steam_pid" ]] || kill "$tray_steam_pid" 2>/dev/null || :
  [[ -z "$tray_connect_pid" ]] || kill "$tray_connect_pid" 2>/dev/null || :
  [[ -z "$mpris_pid" ]] || kill "$mpris_pid" 2>/dev/null || :
  [[ -z "$status_pid" ]] || kill "$status_pid" 2>/dev/null || :
  [[ -z "$i3_pid" ]] || kill "$i3_pid" 2>/dev/null || :
  [[ -z "$x_pid" ]] || kill "$x_pid" 2>/dev/null || :
  wait || :
  rm -rf "$tmp"
}
trap cleanup EXIT
await_result() {
  for ((i = 0; i < 50; i++)); do
    if "$@"; then return 0; fi
    sleep 0.1
  done
  printf 'Timed out: %s\n' "$*" >&2
  return 1
}

python scripts/papirus_yellow.py
grep -Fx 'Theme=Papirus-Yellow' "$XDG_CONFIG_HOME/kdeglobals"
grep -Fx 'Theme=Papirus-Yellow' "$HOME/.trinity/share/config/kdeglobals"
python darfinos_control.py style i3-notebook --apply --all-files
profile="$XDG_CONFIG_HOME/darfinos/i3-notebook"
i3 -C -c "$XDG_CONFIG_HOME/i3/config"
rofi -no-config -rasi-validate "$profile/rofi.rasi"

Xvfb -displayfd 3 -screen 0 1280x720x24 -nolisten tcp 3>"$tmp/display" >"$tmp/xvfb.log" 2>&1 &
x_pid=$!
await_result test -s "$tmp/display"
export DISPLAY=":$(cat "$tmp/display")"
i3 -c "$XDG_CONFIG_HOME/i3/config" >"$tmp/i3.log" 2>&1 &
i3_pid=$!
wm_ready() { i3-msg -t get_workspaces >/dev/null 2>&1; }
await_result wm_ready
xrandr --current | grep -F '1280x720'
bar_mapped() { xdotool search --onlyvisible --name '^darfinos-notebook-bar$' >/dev/null 2>&1; }
bar_hidden() { ! bar_mapped; }
await_result bar_mapped
bar_window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')
bar_pid=$(xdotool getwindowpid "$bar_window")
xwininfo -id "$bar_window" > "$tmp/bar-geometry"
grep -Eq 'Absolute upper-left Y:[[:space:]]+0$' "$tmp/bar-geometry"
grep -Eq 'Width:[[:space:]]+1280$' "$tmp/bar-geometry"
grep -Eq 'Height:[[:space:]]+28$' "$tmp/bar-geometry"
xprop -id "$bar_window" _NET_WM_WINDOW_TYPE | grep -Fq _NET_WM_WINDOW_TYPE_DOCK
[[ "$(i3-msg -t get_bar_config notebook | python -c 'import json, sys; print(json.load(sys.stdin)["mode"])')" == invisible ]]
cursor_loaded() { xrdb -query | grep -q 'Xcursor.theme:.*Bibata-NotebookTest'; }
await_result cursor_loaded

# Test both GTK versions installed by the runner and the same Qt style
# through two different Qt ABIs. The tests share the real Notebook environment.
dump_xsettings | grep -F 'Net/ThemeName "DarfinOS-Notebook"'
dump_xsettings | grep -F 'Net/IconThemeName "Papirus-Yellow"'
dump_xsettings | grep -F 'Gtk/FontName "OpenMono 10"'
dump_xsettings | grep -F 'Gtk/ApplicationPreferDarkTheme 1'
dump_xsettings | grep -F 'Gtk/CursorThemeName "Bibata-NotebookTest"'
dump_xsettings | grep -F 'Gtk/CursorThemeSize 32'
sh "$profile/session.sh" themed sh -c '
  test "$XCURSOR_THEME" = Bibata-NotebookTest &&
  test "$XCURSOR_SIZE" = 32 &&
  case "$XCURSOR_PATH" in "$XDG_DATA_HOME/icons:"*) true ;; *) false ;; esac
'
for gtk in 3 4; do
  timeout 20 sh "$profile/session.sh" themed python - "$gtk" <<'GTK_THEME'
import gi
import sys
major = int(sys.argv[1])
gi.require_version("Gtk", f"{major}.0")
gi.require_version("Gdk", f"{major}.0")
from gi.repository import Gdk, Gtk
Gtk.init() if major == 4 else Gtk.init([])
window = Gtk.Window()
assert Gtk.Settings.get_default().get_property("gtk-theme-name") == "DarfinOS-Notebook"
settings = Gtk.Settings.get_default()
assert settings.get_property("gtk-icon-theme-name") == "Papirus-Yellow"
assert settings.get_property("gtk-font-name") == "OpenMono 10", settings.get_property("gtk-font-name")
assert settings.get_property("gtk-cursor-theme-name") == "Bibata-NotebookTest"
assert settings.get_property("gtk-cursor-theme-size") == 32
font = window.get_pango_context().get_font_description()
assert font.get_family() == "OpenMono", font.to_string()
if major == 4:
    icons = Gtk.IconTheme.get_for_display(Gdk.Display.get_default())
    path = icons.lookup_icon("folder", None, 48, 1, Gtk.TextDirection.NONE,
                             Gtk.IconLookupFlags(0)).get_file().get_path()
else:
    icons = Gtk.IconTheme.get_default()
    path = icons.lookup_icon("folder", 48, Gtk.IconLookupFlags(0)).get_filename()
from pathlib import Path
assert Path(path).resolve().name == "folder-yellow.svg", path
if major == 3:
    valid, color = window.get_style_context().lookup_color("theme_selected_bg_color")
    assert valid and tuple(round(component * 255) for component in (color.red, color.green, color.blue)) == (255, 203, 46)
window.destroy()
GTK_THEME
done
for qt in 5 6; do
  timeout 20 sh "$profile/session.sh" themed python - "$qt" <<'QT_THEME'
import importlib
import sys
qt = importlib.import_module(f"PyQt{sys.argv[1]}.QtWidgets")
gui = importlib.import_module(f"PyQt{sys.argv[1]}.QtGui")
app = qt.QApplication(["notebook-theme-probe"])
window = qt.QWidget()
assert app.font().family() == "OpenMono", app.font().toString()
assert app.font().pointSize() == 10, app.font().toString()
assert gui.QIcon.themeName() == "Papirus-Yellow", gui.QIcon.themeName()
assert not gui.QIcon.fromTheme("folder").isNull()
assert app.style().objectName().lower() == "kvantum", app.style().objectName()
palette = app.palette()
assert palette.highlight().color().name() == "#ffcb2e", palette.highlight().color().name()
assert palette.window().color().name() == "#20242b", palette.window().color().name()
QT_THEME
done

# Compare the cursor's actual XFixes pixels in every toolkit, including libadwaita.
xdotool mousemove 640 716
toolkit_cursor=$(python tests/i3_notebook_mouse_fixture.py cursor)
toolkit_cursor_matches() {
  local cursor_x cursor_y actual
  read -r cursor_x cursor_y < <(xwininfo -id "$1" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {print x+w-12, y+h-12}')
  xdotool mousemove "$cursor_x" "$cursor_y"
  actual=$(python tests/i3_notebook_mouse_fixture.py cursor)
  [[ "$actual" == "$toolkit_cursor" ]] || {
    printf 'Cursor em %s: %s (esperado %s)\n' "$2" "$actual" "$toolkit_cursor" >&2
    return 1
  }
}

# Use the actual preview-like widgets, not only a symbolic named color.
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then mkdir -p "$DARFINOS_PREVIEW_DIR"; fi
for gtk in 3 4 adw; do
  sh "$profile/session.sh" themed python tests/i3_notebook_theme_fixture.py "$gtk" >"$tmp/gtk-$gtk.log" 2>&1 &
  status_pid=$!
  gtk_title="Notebook GTK$gtk swatches"
  if [[ "$gtk" == adw ]]; then gtk_title="Notebook Adw swatches"; fi
  gtk_visible() { xdotool search --onlyvisible --name "^$gtk_title$" >/dev/null 2>&1; }
  await_result gtk_visible
  gtk_window=$(xdotool search --onlyvisible --name "^$gtk_title$")
  gold_visible() {
    magick import -window "$1" -depth 8 -format %c histogram:info:- >"$tmp/widgets.hist"
    python tests/i3_notebook_color_fixture.py "$tmp/widgets.hist" "$2" 100
  }
  await_result gold_visible "$gtk_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$gtk_window" "$gtk_title"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$gtk_window" "$DARFINOS_PREVIEW_DIR/gtk-$gtk-gold.png"
  fi
  if grep -F 'Theme parsing error' "$tmp/gtk-$gtk.log"; then exit 1; fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Qt uses the real selection/progress/slider drawing, font and folder icon too.
for qt in 5 6; do
  sh "$profile/session.sh" themed python tests/i3_notebook_qt_fixture.py "$qt" >"$tmp/qt-$qt.log" 2>&1 &
  status_pid=$!
  qt_visible() { xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$" >/dev/null 2>&1; }
  await_result qt_visible
  qt_window=$(xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$")
  await_result gold_visible "$qt_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$qt_window" "Qt$qt"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$qt_window" "$DARFINOS_PREVIEW_DIR/qt-$qt-gold.png"
  fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Reproduce the inherited blue KDE palette without changing it on disk.
cat >"$XDG_CONFIG_HOME/kdeglobals" <<'KDE_BLUE'
[Colors:Selection]
BackgroundNormal=23,99,190
[Colors:View]
BackgroundNormal=31,45,72
KDE_BLUE
cat >"$XDG_CONFIG_HOME/dolphinrc" <<'DOLPHIN_BLUE'
[UiSettings]
ColorScheme=BreezeDark
DOLPHIN_BLUE
[[ "$(sh "$profile/session.sh" themed kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 255,203,46 ]]
touch "$HOME/selected-item.txt"
sh "$profile/session.sh" dolphin --select "$HOME/selected-item.txt" >"$tmp/dolphin.log" 2>&1 &
status_pid=$!
dolphin_visible() { xdotool search --onlyvisible --class '^dolphin$' >/dev/null 2>&1; }
await_result dolphin_visible
dolphin_window=$(xdotool search --onlyvisible --class '^dolphin$' | head -1)
await_result gold_visible "$dolphin_window" 160
[[ "$(kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 23,99,190 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window "$dolphin_window" "$DARFINOS_PREVIEW_DIR/dolphin-gold.png"
fi
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Default wallpaper is applied at login, before any user image is selected.
wallpaper_loaded() { xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'; }
await_result wallpaper_loaded
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  mkdir -p "$DARFINOS_PREVIEW_DIR"
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-720p.png"
fi

# Check the actual Polybar payload, including loaded i3, fonts and launchers.
status_ready() {
  grep -Fq 'session.sh" shortcuts' "$tmp/polybar.log" && grep -Fq 'Área de trab' "$tmp/polybar.log" &&
    grep -Fq '󰕾 55%' "$tmp/polybar.log" && grep -Fq '󰍬 35%' "$tmp/polybar.log"
}
polybar -l info -s -c "$profile/polybar.ini" notebook >"$tmp/polybar.log" 2>&1 &
status_pid=$!
await_result status_ready
for action in apps window-list shortcuts wallpaper; do
  grep -Fq "session.sh\" $action:" "$tmp/polybar.log"
done
for font in 'OpenMono Nerd' PowerlineSymbols; do
  grep -F "Loaded font" "$tmp/i3.log" | grep -Fq "$font"
done
if grep -Eq 'Ignoring unmatched character|Unrecognized tag|Unclosed action' "$tmp/i3.log"; then
  cat "$tmp/i3.log" >&2
  exit 1
fi
! grep -Fq 'media play-pause' "$tmp/polybar.log"
printf 'Playing' > "$tmp/player-state"
python tests/i3_notebook_mpris_fixture.py "$tmp/player-state" "$tmp/media-event" &
mpris_pid=$!
media_playing() { grep -Fq 'media play-pause darfinos.test:} 󰏤' "$tmp/polybar.log"; }
await_result media_playing
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/media-720p.png"
fi
sh "$profile/session.sh" media next darfinos.test
[[ "$(cat "$tmp/media-event")" == Next ]]
sh "$profile/session.sh" media previous darfinos.test
[[ "$(cat "$tmp/media-event")" == Previous ]]
sh "$profile/session.sh" media play-pause darfinos.test
media_paused() { grep -Fq 'media play-pause darfinos.test:} 󰐊' "$tmp/polybar.log"; }
await_result media_paused
[[ "$(cat "$tmp/media-event")" == PlayPause ]]
kill "$mpris_pid"
wait "$mpris_pid" || :
mpris_pid=
media_hidden() {
  local line
  line=$(grep -F '%{l}' "$tmp/polybar.log" | tail -1)
  [[ -n "$line" && "$line" != *'media play-pause'* ]]
}
await_result media_hidden
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Click the Apps label, then close the actual Rofi launcher.
xdotool mousemove 35 14 click 1
rofi_visible() { xdotool search --onlyvisible --class rofi >/dev/null 2>&1; }
await_result rofi_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/rofi-720p.png"
fi
xdotool key Escape
rofi_closed() { ! rofi_visible; }
await_result rofi_closed

popup_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$' >/dev/null 2>&1; }
popup_closed() { ! popup_visible; }
popup_y() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | grep -Eq 'Absolute upper-left Y:[[:space:]]+2[89]$'
}
# A root click opens the desktop menu, with no clipping at the bottom right.
xdotool mousemove 1276 715 click 3
await_result popup_visible
context_menu_position() {
  local window
  window=$(xdotool search --onlyvisible --name '^Área de trabalho$' | tail -1) || return 1
  [[ -n "$window" ]] && xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x > 750 && y > 280 && w > 50 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result context_menu_position
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-menu-720p.png"
fi
xdotool key Escape
await_result popup_closed

# Prove the right-click pass-through with an independent X11 application.
python tests/i3_notebook_mouse_fixture.py "$tmp/app-right-click" &
status_pid=$!
find_test_app() {
  test_app=$(xdotool search --onlyvisible --name '^DarfinOS mouse fixture$' | tail -1)
  [[ -n "$test_app" ]]
}
await_result find_test_app
xdotool mousemove --window "$test_app" 55 60 click 3
await_result test -f "$tmp/app-right-click"
popup_closed
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Compare the real X11 cursor pixels on the root, on the bar and in GTK.
cursor_stamp() { python tests/i3_notebook_mouse_fixture.py cursor; }
xdotool mousemove --sync 450 360
root_cursor=$(cursor_stamp)
printf 'Cursor na área de trabalho: %s\n' "$root_cursor"
check_cursor() {
  local actual
  actual=$(cursor_stamp) || return 1
  [[ "$actual" == "$root_cursor" ]] || { printf 'Cursor em %s: %s\n' "$1" "$actual" >&2; return 1; }
}
xdotool mousemove --sync 35 14
await_result check_cursor barra

xdotool key super+F3
await_result popup_visible
await_result popup_y
audio_window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')
xdotool mousemove --sync --window "$audio_window" 35 25
await_result check_cursor popup
# The first available slider gets keyboard focus after the audio backend responds.
# End moves it to 100%; tab to the mic and use Home to verify independence.
audio_output_changed() {
  xdotool key End
  [[ "$(cat "$tmp/sink")" == 1.00 ]]
}
await_result audio_output_changed
[[ "$(cat "$tmp/source")" == 0.35 ]]
xdotool key Tab Tab Home
audio_input_changed() { [[ "$(cat "$tmp/source")" == 0.00 ]]; }
await_result audio_input_changed
[[ "$(cat "$tmp/sink")" == 1.00 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/audio-720p.png"
fi
xdotool key Escape
await_result popup_closed
xdotool key super+F5
await_result popup_visible
calendar_title() { [[ "$(xdotool getwindowname "$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')")" == Calendário ]]; }
await_result calendar_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/calendar-720p.png"
fi
xdotool key Escape
await_result popup_closed
# The power icon is the last module on the right.
xdotool mousemove 1266 14 click 1
await_result popup_visible
session_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Sessão ]]
}
await_result session_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/session-720p.png"
fi
# Navigate from Fechar to Desligar. Cancel first, then explicitly confirm.
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Escape
await_result popup_closed
xdotool key super+F6
await_result session_title
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Shift+Tab Return
await_result test -s "$tmp/power-event"
[[ "$(cat "$tmp/power-event")" == poweroff ]]
await_result popup_closed
# Verify the real Bluetooth module is clickable even with its service disabled.
# No backlight in Xvfb, so bronze on the bar uniquely identifies Bluetooth.
find_bluetooth() {
  bluetooth_x=$(magick import -window root -crop 1280x1+0+3 -depth 8 txt:- |
    awk 'toupper($0) ~ /#BC9859/ {split($1, p, ","); total+=p[1]; count++} END {if (count) print int(total/count); else exit 1}')
}
await_result find_bluetooth
xdotool mousemove "$bluetooth_x" 14 click 1
bluetooth_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Bluetooth ]]
}
await_result bluetooth_title
bluetooth_contained() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x >= 0 && y >= 28 && w > 0 && w <= 370 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result bluetooth_contained
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/bluetooth-off-720p.png"
fi
xdotool key Tab Return
await_result test -f "$tmp/bt-enabled"
await_result bluetooth_contained
xdotool key Escape
await_result popup_closed

fastfetch_output=$(sh "$profile/session.sh" fastfetch --pipe)
[[ "$fastfetch_output" == *Fastfetch* && "$fastfetch_output" == *SYSTEM* ]]
[[ -s "$profile/logo.png" && -s "$XDG_CONFIG_HOME/fastfetch/logo.png" ]]
xdotool key super+F4
fastfetch_visible() { xdotool search --onlyvisible --name '^DarfinOS · Fastfetch$' >/dev/null 2>&1; }
await_result fastfetch_visible
xdotool key super+q
fastfetch_closed() { ! fastfetch_visible; }
await_result fastfetch_closed

# Exercise the real XDG/GTK launch path with two disposable desktop entries.
mkdir -p "$XDG_DATA_HOME/applications"
cat > "$XDG_CONFIG_HOME/mimeapps.list" <<'MIME'
[Default Applications]
x-scheme-handler/http=darfinos-test-browser.desktop;
x-scheme-handler/https=darfinos-test-browser.desktop;
inode/directory=darfinos-test-files.desktop;
MIME
cat > "$XDG_DATA_HOME/applications/darfinos-test-browser.desktop" <<'BROWSER_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test Browser
Exec=touch browser-started
Path=/
NoDisplay=true
MimeType=x-scheme-handler/http;x-scheme-handler/https;
BROWSER_APP
cat > "$XDG_DATA_HOME/applications/darfinos-test-files.desktop" <<'FILES_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test File Manager
Exec=touch files-started
Path=/
NoDisplay=true
MimeType=inode/directory;
FILES_APP
sed -i "s|^Path=/$|Path=$HOME|" "$XDG_DATA_HOME"/applications/*.desktop
xdotool key super+b
await_result test -f "$HOME/browser-started"
sh "$profile/session.sh" files
await_result test -f "$HOME/files-started"
xdotool key super+e
thunar_visible() { xdotool search --onlyvisible --class '^Thunar$' >/dev/null 2>&1; }
await_result thunar_visible
thunar_window=$(xdotool search --onlyvisible --class '^Thunar$' | head -1)
thunar_pid=$(xdotool getwindowpid "$thunar_window")
tr '\0' '\n' <"/proc/$thunar_pid/environ" | grep -Fx 'GTK_THEME=DarfinOS-Notebook'
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/files-720p.png"
fi
i3-msg '[class="^Thunar$"] kill' >/dev/null
bar_mapped

terminal_visible() { xdotool search --onlyvisible --class '^XTerm$' >/dev/null 2>&1; }
xdotool key super+Return
await_result terminal_visible
xdotool key super+shift+0
xdotool key super+0
workspace_focused() {
  i3-msg -t get_workspaces | python -c 'import json, sys; assert any(w["focused"] and w["num"] == int(sys.argv[1]) for w in json.load(sys.stdin))' "$1" 2>/dev/null
}
await_result workspace_focused 10
await_result terminal_visible
xdotool key super+ctrl+Tab
await_result workspace_focused 1
xdotool key super+ctrl+Tab
await_result workspace_focused 10
xdotool key super+shift+q
xdotool key super+1
await_result workspace_focused 1

# Verify task actions and Alt+Tab using separate, ordinary i3 windows.
xterm -T 'Teste A' -name task-a -e sleep 50 &
xterm -T 'Teste B' -name task-b -e sleep 50 &
focused_title() { [[ "$(xdotool getactivewindow getwindowname)" == "$1" ]]; }
task_state() {
  python - "$profile" "$@" <<'STATE'
import sys
sys.path.insert(0, sys.argv[1])
from windows import snapshot
title, key, value = sys.argv[2:]
assert any(w.title == title and bool(getattr(w, key)) == (value == "yes") for w in snapshot())
STATE
}
await_result task_state 'Teste A' hidden no
await_result task_state 'Teste B' hidden no
i3-msg '[instance="^task-a$"] focus' >/dev/null
await_result focused_title 'Teste A'
xdotool keydown Alt_L key Tab
switcher_visible() { xdotool search --onlyvisible --class '^DarfinOSAltTab$' >/dev/null 2>&1; }
await_result switcher_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/alt-tab-720p.png"
fi
xdotool keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab
await_result switcher_visible
xdotool key Escape keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab key Shift+Tab keyup Alt_L
await_result focused_title 'Teste B'
xdotool key super+m
await_result task_state 'Teste B' hidden yes
await_result focused_title 'Teste A'
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating no
await_result focused_title 'Teste B'
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized yes
await_result task_state 'Teste B' floating yes
bar_mapped
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized no
await_result task_state 'Teste B' floating no
xdotool key super+shift+space
await_result task_state 'Teste B' floating yes
xdotool key super+m
await_result task_state 'Teste B' hidden yes
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating yes

# The streamed module exposes only IDs, no titles or shell code from apps.
task_dock_ready() {
  grep -Fq 'session.sh" window-focus ' "$tmp/tasks.log" &&
    grep -Fq 'session.sh" window-list-minimized:' "$tmp/tasks.log"
}
sh "$profile/session.sh" window-dock > "$tmp/tasks.log" &
status_pid=$!
xdotool key super+m
await_result task_dock_ready
i3-msg '[instance="^task-(a|b)$"] kill' >/dev/null
kill "$status_pid"
wait "$status_pid" || :
status_pid=

xdotool key super+F7
settings_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookSettings$' >/dev/null 2>&1; }
await_result settings_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/settings-720p.png"
fi
xdotool key Escape
python - "$profile" <<'PREFERENCES'
import sys
sys.path.insert(0, sys.argv[1])
from settings import DEFAULTS, OVERRIDES, render, write_preferences
data = render(dict(DEFAULTS, inner=12, mouse=False))
write_preferences(data)
assert OVERRIDES.read_text() == data
PREFERENCES
i3 -C -c "$XDG_CONFIG_HOME/i3/config"

# Toggle via the configured keybinding, and verify that a hidden bar can return.
xdotool key super+shift+b
await_result bar_hidden
xdotool key super+shift+b
await_result bar_mapped
[[ "$(xdotool getwindowpid "$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')")" == "$bar_pid" ]]

python - "$profile" <<'WALLPAPER'
import base64
import json
from pathlib import Path
import sys
profile = Path(sys.argv[1])
image = profile / "test wallpaper.png"
image.write_bytes(base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jXioAAAAASUVORK5CYII="))
(profile / "desktop.json").write_text(json.dumps({"wallpaper": str(image)}))
WALLPAPER
python "$profile/desktop.py" desktop-start
xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'

bar_has_height() {
  local window
  window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$') || return 1
  [[ "$window" != *$'\n'* ]] && xwininfo -id "$window" 2>/dev/null | grep -Eq "Height:[[:space:]]+$1$"
}
# X11 can reuse a window ID on restart. Change a visible setting to prove the
# config was actually read again, and ensure a second dock was not created.
sed -i 's/^height = 28px$/height = 32px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 32
sed -i 's/^height = 32px$/height = 28px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 28

# Exercise wheel events on the actual modules with deterministic positions
# independent of the status text, fonts and battery on the test machine.
sed -i -e 's/^modules-left =.*/modules-left = audio brightness/' -e 's/^modules-right =.*/modules-right =/' -e 's/^height = 28px$/height = 29px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 29
printf '0.55\n' > "$tmp/sink"
sleep 0.2
xdotool mousemove 40 14 click 4
await_result grep -Fx 0.60 "$tmp/sink"
xdotool click 5
await_result grep -Fx 0.55 "$tmp/sink"
# The audio prefix, icon and padding take about 70 px in this minimal bar.
xdotool mousemove 100 14 click 4
await_result grep -Fx 65 "$tmp/backlight"
xdotool click 5
await_result grep -Fx 60 "$tmp/backlight"
xdotool click 1
find_brightness_popup() { xdotool search --onlyvisible --name '^Brilho$' >/dev/null 2>&1; }
await_result find_brightness_popup
xdotool key Home
await_result grep -Fx 1 "$tmp/backlight"
xdotool key Escape
await_result popup_closed

pocket_visible() {
  i3-msg -t get_tree | python -c '
import json, sys
def check(node, workspace=""):
    if node["type"] == "workspace":
        workspace = node["name"]
    if "darfinos-pocket" in node.get("marks", []):
        return workspace != "__i3_scratch"
    return any(check(child, workspace) for child in node["nodes"] + node["floating_nodes"])
sys.exit(check(json.load(sys.stdin)) != (sys.argv[1] == "yes"))
' "$1"
}
sh "$profile/session.sh" pocket
await_result pocket_visible yes
sh "$profile/session.sh" pocket
await_result pocket_visible no
sh "$profile/session.sh" pocket
await_result pocket_visible yes

dunst_ready() { [[ "$(dunstctl is-paused 2>/dev/null)" == false ]]; }
await_result dunst_ready
dunstify -a DarfinOS "DarfinOS" "Notificações prontas"
notification_visible() { [[ "$(dunstctl count displayed)" == 1 ]]; }
await_result notification_visible
dunstctl close-all
dunstctl history-pop
await_result notification_visible
dunstctl close-all
dunstctl set-paused true
[[ "$(dunstctl is-paused)" == true ]]
dunstctl set-paused false

# Shared notification center uses the same Dunst state as the bar and shortcuts.
source tests/integration_i3_notebook_notifications.sh

# Background apps remain accessible even when they have no i3 window.
source tests/integration_i3_notebook_tray.sh
echo 'i3 Notebook: X11 720p, Polybar geometry and toggling, cursor image, desktop menu and right-click pass-through, wallpaper, Rofi click, audio and backlight wheel, audio sliders, calendar, session, Fastfetch, XDG launchers, workspace keys, Alt+Tab, media dock, GTK3/GTK4 rendered accents, Qt5/Qt6, themed Dolphin and Thunar, contained Bluetooth popup, window dock, minimize/maximize, graphical preferences, scratchpad and Dunst verified.'
\n'* ]]; then
    printf 'Polybar: múltiplas janelas: %s\n' "$window" > "$tmp/bar-geometry"
    return 1
  fi
  geometry=$(timeout 2 xwininfo -id "$window" 2>/dev/null) || {
    printf 'Polybar: janela %s desapareceu durante consulta\n' "$window" > "$tmp/bar-geometry"
    return 1
  }
  printf 'Altura esperada: %s\n%s\n' "$1" "$geometry" > "$tmp/bar-geometry"
  grep -Eq "Height:[[:space:]]+$1$" <<<"$geometry"
}
# X11 can reuse a window ID on restart. Change a visible setting to prove the
# config was actually read again, and ensure a second dock was not created.
sed -i 's/^height = 28px$/height = 32px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 32
sed -i 's/^height = 32px$/height = 28px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 28

# Exercise wheel events on the actual modules with deterministic positions
# independent of the status text, fonts and battery on the test machine.
sed -i -e 's/^modules-left =.*/modules-left = audio brightness/' -e 's/^modules-right =.*/modules-right =/' -e 's/^height = 28px$/height = 29px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 29
printf '0.55\n' > "$tmp/sink"
sleep 0.2
xdotool mousemove 40 14 click 4
await_result grep -Fx 0.60 "$tmp/sink"
xdotool click 5
await_result grep -Fx 0.55 "$tmp/sink"
# The audio prefix, icon and padding take about 70 px in this minimal bar.
xdotool mousemove 100 14 click 4
await_result grep -Fx 65 "$tmp/backlight"
xdotool click 5
await_result grep -Fx 60 "$tmp/backlight"
xdotool click 1
find_brightness_popup() { xdotool search --onlyvisible --name '^Brilho$' >/dev/null 2>&1; }
await_result find_brightness_popup
xdotool key Home
await_result grep -Fx 1 "$tmp/backlight"
xdotool key Escape
await_result popup_closed

pocket_visible() {
  i3-msg -t get_tree | python -c '
import json, sys
def check(node, workspace=""):
    if node["type"] == "workspace":
        workspace = node["name"]
    if "darfinos-pocket" in node.get("marks", []):
        return workspace != "__i3_scratch"
    return any(check(child, workspace) for child in node["nodes"] + node["floating_nodes"])
sys.exit(check(json.load(sys.stdin)) != (sys.argv[1] == "yes"))
' "$1"
}
sh "$profile/session.sh" pocket
await_result pocket_visible yes
sh "$profile/session.sh" pocket
await_result pocket_visible no
sh "$profile/session.sh" pocket
await_result pocket_visible yes

dunst_ready() { [[ "$(dunstctl is-paused 2>/dev/null)" == false ]]; }
await_result dunst_ready
dunstify -a DarfinOS "DarfinOS" "Notificações prontas"
notification_visible() { [[ "$(dunstctl count displayed)" == 1 ]]; }
await_result notification_visible
dunstctl close-all
dunstctl history-pop
await_result notification_visible
dunstctl close-all
dunstctl set-paused true
[[ "$(dunstctl is-paused)" == true ]]
dunstctl set-paused false

# Shared notification center uses the same Dunst state as the bar and shortcuts.
source tests/integration_i3_notebook_notifications.sh

# Background apps remain accessible even when they have no i3 window.
source tests/integration_i3_notebook_tray.sh
echo 'i3 Notebook: X11 720p, Polybar geometry and toggling, cursor image, desktop menu and right-click pass-through, wallpaper, Rofi click, audio and backlight wheel, audio sliders, calendar, session, Fastfetch, XDG launchers, workspace keys, Alt+Tab, media dock, GTK3/GTK4 rendered accents, Qt5/Qt6, themed Dolphin and Thunar, contained Bluetooth popup, window dock, minimize/maximize, graphical preferences, scratchpad and Dunst verified.'
 >&2 || :
    fi
    if [[ -f "$tmp/x11-condition" ]]; then cat "$tmp/x11-condition" >&2; fi
    if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
      mkdir -p "$DARFINOS_PREVIEW_DIR"
      for log in i3.log xvfb.log polybar.log x11-condition bar-geometry cursor-probe.log; do
        [[ ! -f "$tmp/$log" ]] || cp "$tmp/$log" "$DARFINOS_PREVIEW_DIR/$log"
      done
    fi
    tail -n 80 "$tmp/i3.log" "$tmp/xvfb.log" "$tmp/polybar.log" "$tmp/dolphin.log" "$tmp"/gtk-*.log "$tmp"/qt-*.log >&2 || :
    if [[ -f "$tmp/widgets.hist" ]]; then sort -nr "$tmp/widgets.hist" | head -20 >&2 || :; fi
  fi
  [[ -z "$tray_steam_pid" ]] || kill "$tray_steam_pid" 2>/dev/null || :
  [[ -z "$tray_connect_pid" ]] || kill "$tray_connect_pid" 2>/dev/null || :
  [[ -z "$mpris_pid" ]] || kill "$mpris_pid" 2>/dev/null || :
  [[ -z "$status_pid" ]] || kill "$status_pid" 2>/dev/null || :
  [[ -z "$i3_pid" ]] || kill "$i3_pid" 2>/dev/null || :
  [[ -z "$x_pid" ]] || kill "$x_pid" 2>/dev/null || :
  wait || :
  rm -rf "$tmp"
}
trap cleanup EXIT
await_result() {
  for ((i = 0; i < 50; i++)); do
    if "$@"; then return 0; fi
    sleep 0.1
  done
  printf 'Timed out: %s\n' "$*" >&2
  return 1
}

python scripts/papirus_yellow.py
grep -Fx 'Theme=Papirus-Yellow' "$XDG_CONFIG_HOME/kdeglobals"
grep -Fx 'Theme=Papirus-Yellow' "$HOME/.trinity/share/config/kdeglobals"
python darfinos_control.py style i3-notebook --apply --all-files
profile="$XDG_CONFIG_HOME/darfinos/i3-notebook"
i3 -C -c "$XDG_CONFIG_HOME/i3/config"
rofi -no-config -rasi-validate "$profile/rofi.rasi"

Xvfb -displayfd 3 -screen 0 1280x720x24 -nolisten tcp 3>"$tmp/display" >"$tmp/xvfb.log" 2>&1 &
x_pid=$!
await_result test -s "$tmp/display"
export DISPLAY=":$(cat "$tmp/display")"
i3 -c "$XDG_CONFIG_HOME/i3/config" >"$tmp/i3.log" 2>&1 &
i3_pid=$!
wm_ready() { i3-msg -t get_workspaces >/dev/null 2>&1; }
await_result wm_ready
xrandr --current | grep -F '1280x720'
bar_mapped() { xdotool search --onlyvisible --name '^darfinos-notebook-bar$' >/dev/null 2>&1; }
bar_hidden() { ! bar_mapped; }
await_result bar_mapped
bar_window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')
bar_pid=$(xdotool getwindowpid "$bar_window")
xwininfo -id "$bar_window" > "$tmp/bar-geometry"
grep -Eq 'Absolute upper-left Y:[[:space:]]+0$' "$tmp/bar-geometry"
grep -Eq 'Width:[[:space:]]+1280$' "$tmp/bar-geometry"
grep -Eq 'Height:[[:space:]]+28$' "$tmp/bar-geometry"
xprop -id "$bar_window" _NET_WM_WINDOW_TYPE | grep -Fq _NET_WM_WINDOW_TYPE_DOCK
[[ "$(i3-msg -t get_bar_config notebook | python -c 'import json, sys; print(json.load(sys.stdin)["mode"])')" == invisible ]]
cursor_loaded() { xrdb -query | grep -q 'Xcursor.theme:.*Bibata-NotebookTest'; }
await_result cursor_loaded

# Test both GTK versions installed by the runner and the same Qt style
# through two different Qt ABIs. The tests share the real Notebook environment.
dump_xsettings | grep -F 'Net/ThemeName "DarfinOS-Notebook"'
dump_xsettings | grep -F 'Net/IconThemeName "Papirus-Yellow"'
dump_xsettings | grep -F 'Gtk/FontName "OpenMono 10"'
dump_xsettings | grep -F 'Gtk/ApplicationPreferDarkTheme 1'
dump_xsettings | grep -F 'Gtk/CursorThemeName "Bibata-NotebookTest"'
dump_xsettings | grep -F 'Gtk/CursorThemeSize 32'
sh "$profile/session.sh" themed sh -c '
  test "$XCURSOR_THEME" = Bibata-NotebookTest &&
  test "$XCURSOR_SIZE" = 32 &&
  case "$XCURSOR_PATH" in "$XDG_DATA_HOME/icons:"*) true ;; *) false ;; esac
'
for gtk in 3 4; do
  timeout 20 sh "$profile/session.sh" themed python - "$gtk" <<'GTK_THEME'
import gi
import sys
major = int(sys.argv[1])
gi.require_version("Gtk", f"{major}.0")
gi.require_version("Gdk", f"{major}.0")
from gi.repository import Gdk, Gtk
Gtk.init() if major == 4 else Gtk.init([])
window = Gtk.Window()
assert Gtk.Settings.get_default().get_property("gtk-theme-name") == "DarfinOS-Notebook"
settings = Gtk.Settings.get_default()
assert settings.get_property("gtk-icon-theme-name") == "Papirus-Yellow"
assert settings.get_property("gtk-font-name") == "OpenMono 10", settings.get_property("gtk-font-name")
assert settings.get_property("gtk-cursor-theme-name") == "Bibata-NotebookTest"
assert settings.get_property("gtk-cursor-theme-size") == 32
font = window.get_pango_context().get_font_description()
assert font.get_family() == "OpenMono", font.to_string()
if major == 4:
    icons = Gtk.IconTheme.get_for_display(Gdk.Display.get_default())
    path = icons.lookup_icon("folder", None, 48, 1, Gtk.TextDirection.NONE,
                             Gtk.IconLookupFlags(0)).get_file().get_path()
else:
    icons = Gtk.IconTheme.get_default()
    path = icons.lookup_icon("folder", 48, Gtk.IconLookupFlags(0)).get_filename()
from pathlib import Path
assert Path(path).resolve().name == "folder-yellow.svg", path
if major == 3:
    valid, color = window.get_style_context().lookup_color("theme_selected_bg_color")
    assert valid and tuple(round(component * 255) for component in (color.red, color.green, color.blue)) == (255, 203, 46)
window.destroy()
GTK_THEME
done
for qt in 5 6; do
  timeout 20 sh "$profile/session.sh" themed python - "$qt" <<'QT_THEME'
import importlib
import sys
qt = importlib.import_module(f"PyQt{sys.argv[1]}.QtWidgets")
gui = importlib.import_module(f"PyQt{sys.argv[1]}.QtGui")
app = qt.QApplication(["notebook-theme-probe"])
window = qt.QWidget()
assert app.font().family() == "OpenMono", app.font().toString()
assert app.font().pointSize() == 10, app.font().toString()
assert gui.QIcon.themeName() == "Papirus-Yellow", gui.QIcon.themeName()
assert not gui.QIcon.fromTheme("folder").isNull()
assert app.style().objectName().lower() == "kvantum", app.style().objectName()
palette = app.palette()
assert palette.highlight().color().name() == "#ffcb2e", palette.highlight().color().name()
assert palette.window().color().name() == "#20242b", palette.window().color().name()
QT_THEME
done

# Compare the cursor's actual XFixes pixels in every toolkit, including libadwaita.
xdotool mousemove 640 716
toolkit_cursor=$(python tests/i3_notebook_mouse_fixture.py cursor)
toolkit_cursor_matches() {
  local cursor_x cursor_y actual
  read -r cursor_x cursor_y < <(xwininfo -id "$1" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {print x+w-12, y+h-12}')
  xdotool mousemove "$cursor_x" "$cursor_y"
  actual=$(python tests/i3_notebook_mouse_fixture.py cursor)
  [[ "$actual" == "$toolkit_cursor" ]] || {
    printf 'Cursor em %s: %s (esperado %s)\n' "$2" "$actual" "$toolkit_cursor" >&2
    return 1
  }
}

# Use the actual preview-like widgets, not only a symbolic named color.
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then mkdir -p "$DARFINOS_PREVIEW_DIR"; fi
for gtk in 3 4 adw; do
  sh "$profile/session.sh" themed python tests/i3_notebook_theme_fixture.py "$gtk" >"$tmp/gtk-$gtk.log" 2>&1 &
  status_pid=$!
  gtk_title="Notebook GTK$gtk swatches"
  if [[ "$gtk" == adw ]]; then gtk_title="Notebook Adw swatches"; fi
  gtk_visible() { xdotool search --onlyvisible --name "^$gtk_title$" >/dev/null 2>&1; }
  await_result gtk_visible
  gtk_window=$(xdotool search --onlyvisible --name "^$gtk_title$")
  gold_visible() {
    magick import -window "$1" -depth 8 -format %c histogram:info:- >"$tmp/widgets.hist"
    python tests/i3_notebook_color_fixture.py "$tmp/widgets.hist" "$2" 100
  }
  await_result gold_visible "$gtk_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$gtk_window" "$gtk_title"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$gtk_window" "$DARFINOS_PREVIEW_DIR/gtk-$gtk-gold.png"
  fi
  if grep -F 'Theme parsing error' "$tmp/gtk-$gtk.log"; then exit 1; fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Qt uses the real selection/progress/slider drawing, font and folder icon too.
for qt in 5 6; do
  sh "$profile/session.sh" themed python tests/i3_notebook_qt_fixture.py "$qt" >"$tmp/qt-$qt.log" 2>&1 &
  status_pid=$!
  qt_visible() { xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$" >/dev/null 2>&1; }
  await_result qt_visible
  qt_window=$(xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$")
  await_result gold_visible "$qt_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$qt_window" "Qt$qt"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$qt_window" "$DARFINOS_PREVIEW_DIR/qt-$qt-gold.png"
  fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Reproduce the inherited blue KDE palette without changing it on disk.
cat >"$XDG_CONFIG_HOME/kdeglobals" <<'KDE_BLUE'
[Colors:Selection]
BackgroundNormal=23,99,190
[Colors:View]
BackgroundNormal=31,45,72
KDE_BLUE
cat >"$XDG_CONFIG_HOME/dolphinrc" <<'DOLPHIN_BLUE'
[UiSettings]
ColorScheme=BreezeDark
DOLPHIN_BLUE
[[ "$(sh "$profile/session.sh" themed kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 255,203,46 ]]
touch "$HOME/selected-item.txt"
sh "$profile/session.sh" dolphin --select "$HOME/selected-item.txt" >"$tmp/dolphin.log" 2>&1 &
status_pid=$!
dolphin_visible() { xdotool search --onlyvisible --class '^dolphin$' >/dev/null 2>&1; }
await_result dolphin_visible
dolphin_window=$(xdotool search --onlyvisible --class '^dolphin$' | head -1)
await_result gold_visible "$dolphin_window" 160
[[ "$(kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 23,99,190 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window "$dolphin_window" "$DARFINOS_PREVIEW_DIR/dolphin-gold.png"
fi
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Default wallpaper is applied at login, before any user image is selected.
wallpaper_loaded() { xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'; }
await_result wallpaper_loaded
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  mkdir -p "$DARFINOS_PREVIEW_DIR"
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-720p.png"
fi

# Check the actual Polybar payload, including loaded i3, fonts and launchers.
status_ready() {
  grep -Fq 'session.sh" shortcuts' "$tmp/polybar.log" && grep -Fq 'Área de trab' "$tmp/polybar.log" &&
    grep -Fq '󰕾 55%' "$tmp/polybar.log" && grep -Fq '󰍬 35%' "$tmp/polybar.log"
}
polybar -l info -s -c "$profile/polybar.ini" notebook >"$tmp/polybar.log" 2>&1 &
status_pid=$!
await_result status_ready
for action in apps window-list shortcuts wallpaper; do
  grep -Fq "session.sh\" $action:" "$tmp/polybar.log"
done
for font in 'OpenMono Nerd' PowerlineSymbols; do
  grep -F "Loaded font" "$tmp/i3.log" | grep -Fq "$font"
done
if grep -Eq 'Ignoring unmatched character|Unrecognized tag|Unclosed action' "$tmp/i3.log"; then
  cat "$tmp/i3.log" >&2
  exit 1
fi
! grep -Fq 'media play-pause' "$tmp/polybar.log"
printf 'Playing' > "$tmp/player-state"
python tests/i3_notebook_mpris_fixture.py "$tmp/player-state" "$tmp/media-event" &
mpris_pid=$!
media_playing() { grep -Fq 'media play-pause darfinos.test:} 󰏤' "$tmp/polybar.log"; }
await_result media_playing
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/media-720p.png"
fi
sh "$profile/session.sh" media next darfinos.test
[[ "$(cat "$tmp/media-event")" == Next ]]
sh "$profile/session.sh" media previous darfinos.test
[[ "$(cat "$tmp/media-event")" == Previous ]]
sh "$profile/session.sh" media play-pause darfinos.test
media_paused() { grep -Fq 'media play-pause darfinos.test:} 󰐊' "$tmp/polybar.log"; }
await_result media_paused
[[ "$(cat "$tmp/media-event")" == PlayPause ]]
kill "$mpris_pid"
wait "$mpris_pid" || :
mpris_pid=
media_hidden() {
  local line
  line=$(grep -F '%{l}' "$tmp/polybar.log" | tail -1)
  [[ -n "$line" && "$line" != *'media play-pause'* ]]
}
await_result media_hidden
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Click the Apps label, then close the actual Rofi launcher.
xdotool mousemove 35 14 click 1
rofi_visible() { xdotool search --onlyvisible --class rofi >/dev/null 2>&1; }
await_result rofi_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/rofi-720p.png"
fi
xdotool key Escape
rofi_closed() { ! rofi_visible; }
await_result rofi_closed

popup_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$' >/dev/null 2>&1; }
popup_closed() { ! popup_visible; }
popup_y() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | grep -Eq 'Absolute upper-left Y:[[:space:]]+2[89]$'
}
# A root click opens the desktop menu, with no clipping at the bottom right.
xdotool mousemove 1276 715 click 3
await_result popup_visible
context_menu_position() {
  local window
  window=$(xdotool search --onlyvisible --name '^Área de trabalho$' | tail -1) || return 1
  [[ -n "$window" ]] && xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x > 750 && y > 280 && w > 50 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result context_menu_position
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-menu-720p.png"
fi
xdotool key Escape
await_result popup_closed

# Prove the right-click pass-through with an independent X11 application.
python tests/i3_notebook_mouse_fixture.py "$tmp/app-right-click" &
status_pid=$!
find_test_app() {
  test_app=$(xdotool search --onlyvisible --name '^DarfinOS mouse fixture$' | tail -1)
  [[ -n "$test_app" ]]
}
await_result find_test_app
xdotool mousemove --window "$test_app" 55 60 click 3
await_result test -f "$tmp/app-right-click"
popup_closed
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Compare the real X11 cursor pixels on the root, on the bar and in GTK.
cursor_stamp() { python tests/i3_notebook_mouse_fixture.py cursor; }
xdotool mousemove --sync 450 360
root_cursor=$(cursor_stamp)
printf 'Cursor na área de trabalho: %s\n' "$root_cursor"
check_cursor() {
  local actual
  actual=$(cursor_stamp) || return 1
  [[ "$actual" == "$root_cursor" ]] || { printf 'Cursor em %s: %s\n' "$1" "$actual" >&2; return 1; }
}
xdotool mousemove --sync 35 14
await_result check_cursor barra

xdotool key super+F3
await_result popup_visible
await_result popup_y
audio_window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')
xdotool mousemove --sync --window "$audio_window" 35 25
await_result check_cursor popup
# The first available slider gets keyboard focus after the audio backend responds.
# End moves it to 100%; tab to the mic and use Home to verify independence.
audio_output_changed() {
  xdotool key End
  [[ "$(cat "$tmp/sink")" == 1.00 ]]
}
await_result audio_output_changed
[[ "$(cat "$tmp/source")" == 0.35 ]]
xdotool key Tab Tab Home
audio_input_changed() { [[ "$(cat "$tmp/source")" == 0.00 ]]; }
await_result audio_input_changed
[[ "$(cat "$tmp/sink")" == 1.00 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/audio-720p.png"
fi
xdotool key Escape
await_result popup_closed
xdotool key super+F5
await_result popup_visible
calendar_title() { [[ "$(xdotool getwindowname "$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')")" == Calendário ]]; }
await_result calendar_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/calendar-720p.png"
fi
xdotool key Escape
await_result popup_closed
# The power icon is the last module on the right.
xdotool mousemove 1266 14 click 1
await_result popup_visible
session_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Sessão ]]
}
await_result session_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/session-720p.png"
fi
# Navigate from Fechar to Desligar. Cancel first, then explicitly confirm.
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Escape
await_result popup_closed
xdotool key super+F6
await_result session_title
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Shift+Tab Return
await_result test -s "$tmp/power-event"
[[ "$(cat "$tmp/power-event")" == poweroff ]]
await_result popup_closed
# Verify the real Bluetooth module is clickable even with its service disabled.
# No backlight in Xvfb, so bronze on the bar uniquely identifies Bluetooth.
find_bluetooth() {
  bluetooth_x=$(magick import -window root -crop 1280x1+0+3 -depth 8 txt:- |
    awk 'toupper($0) ~ /#BC9859/ {split($1, p, ","); total+=p[1]; count++} END {if (count) print int(total/count); else exit 1}')
}
await_result find_bluetooth
xdotool mousemove "$bluetooth_x" 14 click 1
bluetooth_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Bluetooth ]]
}
await_result bluetooth_title
bluetooth_contained() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x >= 0 && y >= 28 && w > 0 && w <= 370 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result bluetooth_contained
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/bluetooth-off-720p.png"
fi
xdotool key Tab Return
await_result test -f "$tmp/bt-enabled"
await_result bluetooth_contained
xdotool key Escape
await_result popup_closed

fastfetch_output=$(sh "$profile/session.sh" fastfetch --pipe)
[[ "$fastfetch_output" == *Fastfetch* && "$fastfetch_output" == *SYSTEM* ]]
[[ -s "$profile/logo.png" && -s "$XDG_CONFIG_HOME/fastfetch/logo.png" ]]
xdotool key super+F4
fastfetch_visible() { xdotool search --onlyvisible --name '^DarfinOS · Fastfetch$' >/dev/null 2>&1; }
await_result fastfetch_visible
xdotool key super+q
fastfetch_closed() { ! fastfetch_visible; }
await_result fastfetch_closed

# Exercise the real XDG/GTK launch path with two disposable desktop entries.
mkdir -p "$XDG_DATA_HOME/applications"
cat > "$XDG_CONFIG_HOME/mimeapps.list" <<'MIME'
[Default Applications]
x-scheme-handler/http=darfinos-test-browser.desktop;
x-scheme-handler/https=darfinos-test-browser.desktop;
inode/directory=darfinos-test-files.desktop;
MIME
cat > "$XDG_DATA_HOME/applications/darfinos-test-browser.desktop" <<'BROWSER_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test Browser
Exec=touch browser-started
Path=/
NoDisplay=true
MimeType=x-scheme-handler/http;x-scheme-handler/https;
BROWSER_APP
cat > "$XDG_DATA_HOME/applications/darfinos-test-files.desktop" <<'FILES_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test File Manager
Exec=touch files-started
Path=/
NoDisplay=true
MimeType=inode/directory;
FILES_APP
sed -i "s|^Path=/$|Path=$HOME|" "$XDG_DATA_HOME"/applications/*.desktop
xdotool key super+b
await_result test -f "$HOME/browser-started"
sh "$profile/session.sh" files
await_result test -f "$HOME/files-started"
xdotool key super+e
thunar_visible() { xdotool search --onlyvisible --class '^Thunar$' >/dev/null 2>&1; }
await_result thunar_visible
thunar_window=$(xdotool search --onlyvisible --class '^Thunar$' | head -1)
thunar_pid=$(xdotool getwindowpid "$thunar_window")
tr '\0' '\n' <"/proc/$thunar_pid/environ" | grep -Fx 'GTK_THEME=DarfinOS-Notebook'
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/files-720p.png"
fi
i3-msg '[class="^Thunar$"] kill' >/dev/null
bar_mapped

terminal_visible() { xdotool search --onlyvisible --class '^XTerm$' >/dev/null 2>&1; }
xdotool key super+Return
await_result terminal_visible
xdotool key super+shift+0
xdotool key super+0
workspace_focused() {
  i3-msg -t get_workspaces | python -c 'import json, sys; assert any(w["focused"] and w["num"] == int(sys.argv[1]) for w in json.load(sys.stdin))' "$1" 2>/dev/null
}
await_result workspace_focused 10
await_result terminal_visible
xdotool key super+ctrl+Tab
await_result workspace_focused 1
xdotool key super+ctrl+Tab
await_result workspace_focused 10
xdotool key super+shift+q
xdotool key super+1
await_result workspace_focused 1

# Verify task actions and Alt+Tab using separate, ordinary i3 windows.
xterm -T 'Teste A' -name task-a -e sleep 50 &
xterm -T 'Teste B' -name task-b -e sleep 50 &
focused_title() { [[ "$(xdotool getactivewindow getwindowname)" == "$1" ]]; }
task_state() {
  python - "$profile" "$@" <<'STATE'
import sys
sys.path.insert(0, sys.argv[1])
from windows import snapshot
title, key, value = sys.argv[2:]
assert any(w.title == title and bool(getattr(w, key)) == (value == "yes") for w in snapshot())
STATE
}
await_result task_state 'Teste A' hidden no
await_result task_state 'Teste B' hidden no
i3-msg '[instance="^task-a$"] focus' >/dev/null
await_result focused_title 'Teste A'
xdotool keydown Alt_L key Tab
switcher_visible() { xdotool search --onlyvisible --class '^DarfinOSAltTab$' >/dev/null 2>&1; }
await_result switcher_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/alt-tab-720p.png"
fi
xdotool keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab
await_result switcher_visible
xdotool key Escape keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab key Shift+Tab keyup Alt_L
await_result focused_title 'Teste B'
xdotool key super+m
await_result task_state 'Teste B' hidden yes
await_result focused_title 'Teste A'
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating no
await_result focused_title 'Teste B'
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized yes
await_result task_state 'Teste B' floating yes
bar_mapped
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized no
await_result task_state 'Teste B' floating no
xdotool key super+shift+space
await_result task_state 'Teste B' floating yes
xdotool key super+m
await_result task_state 'Teste B' hidden yes
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating yes

# The streamed module exposes only IDs, no titles or shell code from apps.
task_dock_ready() {
  grep -Fq 'session.sh" window-focus ' "$tmp/tasks.log" &&
    grep -Fq 'session.sh" window-list-minimized:' "$tmp/tasks.log"
}
sh "$profile/session.sh" window-dock > "$tmp/tasks.log" &
status_pid=$!
xdotool key super+m
await_result task_dock_ready
i3-msg '[instance="^task-(a|b)$"] kill' >/dev/null
kill "$status_pid"
wait "$status_pid" || :
status_pid=

xdotool key super+F7
settings_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookSettings$' >/dev/null 2>&1; }
await_result settings_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/settings-720p.png"
fi
xdotool key Escape
python - "$profile" <<'PREFERENCES'
import sys
sys.path.insert(0, sys.argv[1])
from settings import DEFAULTS, OVERRIDES, render, write_preferences
data = render(dict(DEFAULTS, inner=12, mouse=False))
write_preferences(data)
assert OVERRIDES.read_text() == data
PREFERENCES
i3 -C -c "$XDG_CONFIG_HOME/i3/config"

# Toggle via the configured keybinding, and verify that a hidden bar can return.
xdotool key super+shift+b
await_result bar_hidden
xdotool key super+shift+b
await_result bar_mapped
[[ "$(xdotool getwindowpid "$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')")" == "$bar_pid" ]]

python - "$profile" <<'WALLPAPER'
import base64
import json
from pathlib import Path
import sys
profile = Path(sys.argv[1])
image = profile / "test wallpaper.png"
image.write_bytes(base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jXioAAAAASUVORK5CYII="))
(profile / "desktop.json").write_text(json.dumps({"wallpaper": str(image)}))
WALLPAPER
python "$profile/desktop.py" desktop-start
xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'

bar_has_height() {
  local window
  window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$') || return 1
  [[ "$window" != *$'\n'* ]] && xwininfo -id "$window" 2>/dev/null | grep -Eq "Height:[[:space:]]+$1$"
}
# X11 can reuse a window ID on restart. Change a visible setting to prove the
# config was actually read again, and ensure a second dock was not created.
sed -i 's/^height = 28px$/height = 32px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 32
sed -i 's/^height = 32px$/height = 28px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 28

# Exercise wheel events on the actual modules with deterministic positions
# independent of the status text, fonts and battery on the test machine.
sed -i -e 's/^modules-left =.*/modules-left = audio brightness/' -e 's/^modules-right =.*/modules-right =/' -e 's/^height = 28px$/height = 29px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 29
printf '0.55\n' > "$tmp/sink"
sleep 0.2
xdotool mousemove 40 14 click 4
await_result grep -Fx 0.60 "$tmp/sink"
xdotool click 5
await_result grep -Fx 0.55 "$tmp/sink"
# The audio prefix, icon and padding take about 70 px in this minimal bar.
xdotool mousemove 100 14 click 4
await_result grep -Fx 65 "$tmp/backlight"
xdotool click 5
await_result grep -Fx 60 "$tmp/backlight"
xdotool click 1
find_brightness_popup() { xdotool search --onlyvisible --name '^Brilho$' >/dev/null 2>&1; }
await_result find_brightness_popup
xdotool key Home
await_result grep -Fx 1 "$tmp/backlight"
xdotool key Escape
await_result popup_closed

pocket_visible() {
  i3-msg -t get_tree | python -c '
import json, sys
def check(node, workspace=""):
    if node["type"] == "workspace":
        workspace = node["name"]
    if "darfinos-pocket" in node.get("marks", []):
        return workspace != "__i3_scratch"
    return any(check(child, workspace) for child in node["nodes"] + node["floating_nodes"])
sys.exit(check(json.load(sys.stdin)) != (sys.argv[1] == "yes"))
' "$1"
}
sh "$profile/session.sh" pocket
await_result pocket_visible yes
sh "$profile/session.sh" pocket
await_result pocket_visible no
sh "$profile/session.sh" pocket
await_result pocket_visible yes

dunst_ready() { [[ "$(dunstctl is-paused 2>/dev/null)" == false ]]; }
await_result dunst_ready
dunstify -a DarfinOS "DarfinOS" "Notificações prontas"
notification_visible() { [[ "$(dunstctl count displayed)" == 1 ]]; }
await_result notification_visible
dunstctl close-all
dunstctl history-pop
await_result notification_visible
dunstctl close-all
dunstctl set-paused true
[[ "$(dunstctl is-paused)" == true ]]
dunstctl set-paused false

# Shared notification center uses the same Dunst state as the bar and shortcuts.
source tests/integration_i3_notebook_notifications.sh

# Background apps remain accessible even when they have no i3 window.
source tests/integration_i3_notebook_tray.sh
echo 'i3 Notebook: X11 720p, Polybar geometry and toggling, cursor image, desktop menu and right-click pass-through, wallpaper, Rofi click, audio and backlight wheel, audio sliders, calendar, session, Fastfetch, XDG launchers, workspace keys, Alt+Tab, media dock, GTK3/GTK4 rendered accents, Qt5/Qt6, themed Dolphin and Thunar, contained Bluetooth popup, window dock, minimize/maximize, graphical preferences, scratchpad and Dunst verified.'
 >/dev/null 2>&1; }
bar_hidden() { ! bar_mapped; }
await_result bar_mapped
bar_window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')
bar_pid=$(xdotool getwindowpid "$bar_window")
xwininfo -id "$bar_window" > "$tmp/bar-geometry"
grep -Eq 'Absolute upper-left Y:[[:space:]]+0$' "$tmp/bar-geometry"
grep -Eq 'Width:[[:space:]]+1280$' "$tmp/bar-geometry"
grep -Eq 'Height:[[:space:]]+28$' "$tmp/bar-geometry"
xprop -id "$bar_window" _NET_WM_WINDOW_TYPE | grep -Fq _NET_WM_WINDOW_TYPE_DOCK
[[ "$(i3-msg -t get_bar_config notebook | python -c 'import json, sys; print(json.load(sys.stdin)["mode"])')" == invisible ]]
cursor_loaded() { xrdb -query | grep -q 'Xcursor.theme:.*Bibata-NotebookTest'; }
await_result cursor_loaded

# Test both GTK versions installed by the runner and the same Qt style
# through two different Qt ABIs. The tests share the real Notebook environment.
dump_xsettings | grep -F 'Net/ThemeName "DarfinOS-Notebook"'
dump_xsettings | grep -F 'Net/IconThemeName "Papirus-Yellow"'
dump_xsettings | grep -F 'Gtk/FontName "OpenMono 10"'
dump_xsettings | grep -F 'Gtk/ApplicationPreferDarkTheme 1'
dump_xsettings | grep -F 'Gtk/CursorThemeName "Bibata-NotebookTest"'
dump_xsettings | grep -F 'Gtk/CursorThemeSize 32'
sh "$profile/session.sh" themed sh -c '
  test "$XCURSOR_THEME" = Bibata-NotebookTest &&
  test "$XCURSOR_SIZE" = 32 &&
  case "$XCURSOR_PATH" in "$XDG_DATA_HOME/icons:"*) true ;; *) false ;; esac
'
for gtk in 3 4; do
  timeout 20 sh "$profile/session.sh" themed python - "$gtk" <<'GTK_THEME'
import gi
import sys
major = int(sys.argv[1])
gi.require_version("Gtk", f"{major}.0")
gi.require_version("Gdk", f"{major}.0")
from gi.repository import Gdk, Gtk
Gtk.init() if major == 4 else Gtk.init([])
window = Gtk.Window()
assert Gtk.Settings.get_default().get_property("gtk-theme-name") == "DarfinOS-Notebook"
settings = Gtk.Settings.get_default()
assert settings.get_property("gtk-icon-theme-name") == "Papirus-Yellow"
assert settings.get_property("gtk-font-name") == "OpenMono 10", settings.get_property("gtk-font-name")
assert settings.get_property("gtk-cursor-theme-name") == "Bibata-NotebookTest"
assert settings.get_property("gtk-cursor-theme-size") == 32
font = window.get_pango_context().get_font_description()
assert font.get_family() == "OpenMono", font.to_string()
if major == 4:
    icons = Gtk.IconTheme.get_for_display(Gdk.Display.get_default())
    path = icons.lookup_icon("folder", None, 48, 1, Gtk.TextDirection.NONE,
                             Gtk.IconLookupFlags(0)).get_file().get_path()
else:
    icons = Gtk.IconTheme.get_default()
    path = icons.lookup_icon("folder", 48, Gtk.IconLookupFlags(0)).get_filename()
from pathlib import Path
assert Path(path).resolve().name == "folder-yellow.svg", path
if major == 3:
    valid, color = window.get_style_context().lookup_color("theme_selected_bg_color")
    assert valid and tuple(round(component * 255) for component in (color.red, color.green, color.blue)) == (255, 203, 46)
window.destroy()
GTK_THEME
done
for qt in 5 6; do
  timeout 20 sh "$profile/session.sh" themed python - "$qt" <<'QT_THEME'
import importlib
import sys
qt = importlib.import_module(f"PyQt{sys.argv[1]}.QtWidgets")
gui = importlib.import_module(f"PyQt{sys.argv[1]}.QtGui")
app = qt.QApplication(["notebook-theme-probe"])
window = qt.QWidget()
assert app.font().family() == "OpenMono", app.font().toString()
assert app.font().pointSize() == 10, app.font().toString()
assert gui.QIcon.themeName() == "Papirus-Yellow", gui.QIcon.themeName()
assert not gui.QIcon.fromTheme("folder").isNull()
assert app.style().objectName().lower() == "kvantum", app.style().objectName()
palette = app.palette()
assert palette.highlight().color().name() == "#ffcb2e", palette.highlight().color().name()
assert palette.window().color().name() == "#20242b", palette.window().color().name()
QT_THEME
done

# Compare the cursor's actual XFixes pixels in every toolkit, including libadwaita.
xdotool mousemove 640 716
toolkit_cursor=$(python tests/i3_notebook_mouse_fixture.py cursor)
toolkit_cursor_matches() {
  local cursor_x cursor_y actual
  read -r cursor_x cursor_y < <(xwininfo -id "$1" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {print x+w-12, y+h-12}')
  xdotool mousemove "$cursor_x" "$cursor_y"
  actual=$(python tests/i3_notebook_mouse_fixture.py cursor)
  [[ "$actual" == "$toolkit_cursor" ]] || {
    printf 'Cursor em %s: %s (esperado %s)\n' "$2" "$actual" "$toolkit_cursor" >&2
    return 1
  }
}

# Use the actual preview-like widgets, not only a symbolic named color.
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then mkdir -p "$DARFINOS_PREVIEW_DIR"; fi
for gtk in 3 4 adw; do
  sh "$profile/session.sh" themed python tests/i3_notebook_theme_fixture.py "$gtk" >"$tmp/gtk-$gtk.log" 2>&1 &
  status_pid=$!
  gtk_title="Notebook GTK$gtk swatches"
  if [[ "$gtk" == adw ]]; then gtk_title="Notebook Adw swatches"; fi
  gtk_visible() { xdotool search --onlyvisible --name "^$gtk_title$" >/dev/null 2>&1; }
  await_result gtk_visible
  gtk_window=$(xdotool search --onlyvisible --name "^$gtk_title$")
  gold_visible() {
    magick import -window "$1" -depth 8 -format %c histogram:info:- >"$tmp/widgets.hist"
    python tests/i3_notebook_color_fixture.py "$tmp/widgets.hist" "$2" 100
  }
  await_result gold_visible "$gtk_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$gtk_window" "$gtk_title"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$gtk_window" "$DARFINOS_PREVIEW_DIR/gtk-$gtk-gold.png"
  fi
  if grep -F 'Theme parsing error' "$tmp/gtk-$gtk.log"; then exit 1; fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Qt uses the real selection/progress/slider drawing, font and folder icon too.
for qt in 5 6; do
  sh "$profile/session.sh" themed python tests/i3_notebook_qt_fixture.py "$qt" >"$tmp/qt-$qt.log" 2>&1 &
  status_pid=$!
  qt_visible() { xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$" >/dev/null 2>&1; }
  await_result qt_visible
  qt_window=$(xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$")
  await_result gold_visible "$qt_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$qt_window" "Qt$qt"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$qt_window" "$DARFINOS_PREVIEW_DIR/qt-$qt-gold.png"
  fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Reproduce the inherited blue KDE palette without changing it on disk.
cat >"$XDG_CONFIG_HOME/kdeglobals" <<'KDE_BLUE'
[Colors:Selection]
BackgroundNormal=23,99,190
[Colors:View]
BackgroundNormal=31,45,72
KDE_BLUE
cat >"$XDG_CONFIG_HOME/dolphinrc" <<'DOLPHIN_BLUE'
[UiSettings]
ColorScheme=BreezeDark
DOLPHIN_BLUE
[[ "$(sh "$profile/session.sh" themed kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 255,203,46 ]]
touch "$HOME/selected-item.txt"
sh "$profile/session.sh" dolphin --select "$HOME/selected-item.txt" >"$tmp/dolphin.log" 2>&1 &
status_pid=$!
dolphin_visible() { xdotool search --onlyvisible --class '^dolphin$' >/dev/null 2>&1; }
await_result dolphin_visible
dolphin_window=$(xdotool search --onlyvisible --class '^dolphin$' | head -1)
await_result gold_visible "$dolphin_window" 160
[[ "$(kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 23,99,190 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window "$dolphin_window" "$DARFINOS_PREVIEW_DIR/dolphin-gold.png"
fi
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Default wallpaper is applied at login, before any user image is selected.
wallpaper_loaded() { xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'; }
await_result wallpaper_loaded
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  mkdir -p "$DARFINOS_PREVIEW_DIR"
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-720p.png"
fi

# Check the actual Polybar payload, including loaded i3, fonts and launchers.
status_ready() {
  grep -Fq 'session.sh" shortcuts' "$tmp/polybar.log" && grep -Fq 'Área de trab' "$tmp/polybar.log" &&
    grep -Fq '󰕾 55%' "$tmp/polybar.log" && grep -Fq '󰍬 35%' "$tmp/polybar.log"
}
polybar -l info -s -c "$profile/polybar.ini" notebook >"$tmp/polybar.log" 2>&1 &
status_pid=$!
await_result status_ready
for action in apps window-list shortcuts wallpaper; do
  grep -Fq "session.sh\" $action:" "$tmp/polybar.log"
done
for font in 'OpenMono Nerd' PowerlineSymbols; do
  grep -F "Loaded font" "$tmp/i3.log" | grep -Fq "$font"
done
if grep -Eq 'Ignoring unmatched character|Unrecognized tag|Unclosed action' "$tmp/i3.log"; then
  cat "$tmp/i3.log" >&2
  exit 1
fi
! grep -Fq 'media play-pause' "$tmp/polybar.log"
printf 'Playing' > "$tmp/player-state"
python tests/i3_notebook_mpris_fixture.py "$tmp/player-state" "$tmp/media-event" &
mpris_pid=$!
media_playing() { grep -Fq 'media play-pause darfinos.test:} 󰏤' "$tmp/polybar.log"; }
await_result media_playing
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/media-720p.png"
fi
sh "$profile/session.sh" media next darfinos.test
[[ "$(cat "$tmp/media-event")" == Next ]]
sh "$profile/session.sh" media previous darfinos.test
[[ "$(cat "$tmp/media-event")" == Previous ]]
sh "$profile/session.sh" media play-pause darfinos.test
media_paused() { grep -Fq 'media play-pause darfinos.test:} 󰐊' "$tmp/polybar.log"; }
await_result media_paused
[[ "$(cat "$tmp/media-event")" == PlayPause ]]
kill "$mpris_pid"
wait "$mpris_pid" || :
mpris_pid=
media_hidden() {
  local line
  line=$(grep -F '%{l}' "$tmp/polybar.log" | tail -1)
  [[ -n "$line" && "$line" != *'media play-pause'* ]]
}
await_result media_hidden
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Click the Apps label, then close the actual Rofi launcher.
xdotool mousemove 35 14 click 1
rofi_visible() { xdotool search --onlyvisible --class rofi >/dev/null 2>&1; }
await_result rofi_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/rofi-720p.png"
fi
xdotool key Escape
rofi_closed() { ! rofi_visible; }
await_result rofi_closed

popup_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$' >/dev/null 2>&1; }
popup_closed() { ! popup_visible; }
popup_y() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | grep -Eq 'Absolute upper-left Y:[[:space:]]+2[89]$'
}
# A root click opens the desktop menu, with no clipping at the bottom right.
xdotool mousemove 1276 715 click 3
await_result popup_visible
context_menu_position() {
  local window
  window=$(xdotool search --onlyvisible --name '^Área de trabalho$' | tail -1) || return 1
  [[ -n "$window" ]] && xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x > 750 && y > 280 && w > 50 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result context_menu_position
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-menu-720p.png"
fi
xdotool key Escape
await_result popup_closed

# Prove the right-click pass-through with an independent X11 application.
python tests/i3_notebook_mouse_fixture.py "$tmp/app-right-click" &
status_pid=$!
find_test_app() {
  test_app=$(xdotool search --onlyvisible --name '^DarfinOS mouse fixture$' | tail -1)
  [[ -n "$test_app" ]]
}
await_result find_test_app
xdotool mousemove --window "$test_app" 55 60 click 3
await_result test -f "$tmp/app-right-click"
popup_closed
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Compare the real X11 cursor pixels on the root, on the bar and in GTK.
cursor_stamp() { python tests/i3_notebook_mouse_fixture.py cursor; }
xdotool mousemove --sync 450 360
root_cursor=$(cursor_stamp)
printf 'Cursor na área de trabalho: %s\n' "$root_cursor"
check_cursor() {
  local actual
  actual=$(cursor_stamp) || return 1
  [[ "$actual" == "$root_cursor" ]] || { printf 'Cursor em %s: %s\n' "$1" "$actual" >&2; return 1; }
}
xdotool mousemove --sync 35 14
await_result check_cursor barra

xdotool key super+F3
await_result popup_visible
await_result popup_y
audio_window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')
xdotool mousemove --sync --window "$audio_window" 35 25
await_result check_cursor popup
# The first available slider gets keyboard focus after the audio backend responds.
# End moves it to 100%; tab to the mic and use Home to verify independence.
audio_output_changed() {
  xdotool key End
  [[ "$(cat "$tmp/sink")" == 1.00 ]]
}
await_result audio_output_changed
[[ "$(cat "$tmp/source")" == 0.35 ]]
xdotool key Tab Tab Home
audio_input_changed() { [[ "$(cat "$tmp/source")" == 0.00 ]]; }
await_result audio_input_changed
[[ "$(cat "$tmp/sink")" == 1.00 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/audio-720p.png"
fi
xdotool key Escape
await_result popup_closed
xdotool key super+F5
await_result popup_visible
calendar_title() { [[ "$(xdotool getwindowname "$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')")" == Calendário ]]; }
await_result calendar_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/calendar-720p.png"
fi
xdotool key Escape
await_result popup_closed
# The power icon is the last module on the right.
xdotool mousemove 1266 14 click 1
await_result popup_visible
session_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Sessão ]]
}
await_result session_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/session-720p.png"
fi
# Navigate from Fechar to Desligar. Cancel first, then explicitly confirm.
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Escape
await_result popup_closed
xdotool key super+F6
await_result session_title
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Shift+Tab Return
await_result test -s "$tmp/power-event"
[[ "$(cat "$tmp/power-event")" == poweroff ]]
await_result popup_closed
# Verify the real Bluetooth module is clickable even with its service disabled.
# No backlight in Xvfb, so bronze on the bar uniquely identifies Bluetooth.
find_bluetooth() {
  bluetooth_x=$(magick import -window root -crop 1280x1+0+3 -depth 8 txt:- |
    awk 'toupper($0) ~ /#BC9859/ {split($1, p, ","); total+=p[1]; count++} END {if (count) print int(total/count); else exit 1}')
}
await_result find_bluetooth
xdotool mousemove "$bluetooth_x" 14 click 1
bluetooth_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Bluetooth ]]
}
await_result bluetooth_title
bluetooth_contained() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x >= 0 && y >= 28 && w > 0 && w <= 370 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result bluetooth_contained
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/bluetooth-off-720p.png"
fi
xdotool key Tab Return
await_result test -f "$tmp/bt-enabled"
await_result bluetooth_contained
xdotool key Escape
await_result popup_closed

fastfetch_output=$(sh "$profile/session.sh" fastfetch --pipe)
[[ "$fastfetch_output" == *Fastfetch* && "$fastfetch_output" == *SYSTEM* ]]
[[ -s "$profile/logo.png" && -s "$XDG_CONFIG_HOME/fastfetch/logo.png" ]]
xdotool key super+F4
fastfetch_visible() { xdotool search --onlyvisible --name '^DarfinOS · Fastfetch$' >/dev/null 2>&1; }
await_result fastfetch_visible
xdotool key super+q
fastfetch_closed() { ! fastfetch_visible; }
await_result fastfetch_closed

# Exercise the real XDG/GTK launch path with two disposable desktop entries.
mkdir -p "$XDG_DATA_HOME/applications"
cat > "$XDG_CONFIG_HOME/mimeapps.list" <<'MIME'
[Default Applications]
x-scheme-handler/http=darfinos-test-browser.desktop;
x-scheme-handler/https=darfinos-test-browser.desktop;
inode/directory=darfinos-test-files.desktop;
MIME
cat > "$XDG_DATA_HOME/applications/darfinos-test-browser.desktop" <<'BROWSER_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test Browser
Exec=touch browser-started
Path=/
NoDisplay=true
MimeType=x-scheme-handler/http;x-scheme-handler/https;
BROWSER_APP
cat > "$XDG_DATA_HOME/applications/darfinos-test-files.desktop" <<'FILES_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test File Manager
Exec=touch files-started
Path=/
NoDisplay=true
MimeType=inode/directory;
FILES_APP
sed -i "s|^Path=/$|Path=$HOME|" "$XDG_DATA_HOME"/applications/*.desktop
xdotool key super+b
await_result test -f "$HOME/browser-started"
sh "$profile/session.sh" files
await_result test -f "$HOME/files-started"
xdotool key super+e
thunar_visible() { xdotool search --onlyvisible --class '^Thunar$' >/dev/null 2>&1; }
await_result thunar_visible
thunar_window=$(xdotool search --onlyvisible --class '^Thunar$' | head -1)
thunar_pid=$(xdotool getwindowpid "$thunar_window")
tr '\0' '\n' <"/proc/$thunar_pid/environ" | grep -Fx 'GTK_THEME=DarfinOS-Notebook'
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/files-720p.png"
fi
i3-msg '[class="^Thunar$"] kill' >/dev/null
bar_mapped

terminal_visible() { xdotool search --onlyvisible --class '^XTerm$' >/dev/null 2>&1; }
xdotool key super+Return
await_result terminal_visible
xdotool key super+shift+0
xdotool key super+0
workspace_focused() {
  i3-msg -t get_workspaces | python -c 'import json, sys; assert any(w["focused"] and w["num"] == int(sys.argv[1]) for w in json.load(sys.stdin))' "$1" 2>/dev/null
}
await_result workspace_focused 10
await_result terminal_visible
xdotool key super+ctrl+Tab
await_result workspace_focused 1
xdotool key super+ctrl+Tab
await_result workspace_focused 10
xdotool key super+shift+q
xdotool key super+1
await_result workspace_focused 1

# Verify task actions and Alt+Tab using separate, ordinary i3 windows.
xterm -T 'Teste A' -name task-a -e sleep 50 &
xterm -T 'Teste B' -name task-b -e sleep 50 &
focused_title() { [[ "$(xdotool getactivewindow getwindowname)" == "$1" ]]; }
task_state() {
  python - "$profile" "$@" <<'STATE'
import sys
sys.path.insert(0, sys.argv[1])
from windows import snapshot
title, key, value = sys.argv[2:]
assert any(w.title == title and bool(getattr(w, key)) == (value == "yes") for w in snapshot())
STATE
}
await_result task_state 'Teste A' hidden no
await_result task_state 'Teste B' hidden no
i3-msg '[instance="^task-a$"] focus' >/dev/null
await_result focused_title 'Teste A'
xdotool keydown Alt_L key Tab
switcher_visible() { xdotool search --onlyvisible --class '^DarfinOSAltTab$' >/dev/null 2>&1; }
await_result switcher_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/alt-tab-720p.png"
fi
xdotool keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab
await_result switcher_visible
xdotool key Escape keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab key Shift+Tab keyup Alt_L
await_result focused_title 'Teste B'
xdotool key super+m
await_result task_state 'Teste B' hidden yes
await_result focused_title 'Teste A'
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating no
await_result focused_title 'Teste B'
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized yes
await_result task_state 'Teste B' floating yes
bar_mapped
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized no
await_result task_state 'Teste B' floating no
xdotool key super+shift+space
await_result task_state 'Teste B' floating yes
xdotool key super+m
await_result task_state 'Teste B' hidden yes
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating yes

# The streamed module exposes only IDs, no titles or shell code from apps.
task_dock_ready() {
  grep -Fq 'session.sh" window-focus ' "$tmp/tasks.log" &&
    grep -Fq 'session.sh" window-list-minimized:' "$tmp/tasks.log"
}
sh "$profile/session.sh" window-dock > "$tmp/tasks.log" &
status_pid=$!
xdotool key super+m
await_result task_dock_ready
i3-msg '[instance="^task-(a|b)$"] kill' >/dev/null
kill "$status_pid"
wait "$status_pid" || :
status_pid=

xdotool key super+F7
settings_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookSettings$' >/dev/null 2>&1; }
await_result settings_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/settings-720p.png"
fi
xdotool key Escape
python - "$profile" <<'PREFERENCES'
import sys
sys.path.insert(0, sys.argv[1])
from settings import DEFAULTS, OVERRIDES, render, write_preferences
data = render(dict(DEFAULTS, inner=12, mouse=False))
write_preferences(data)
assert OVERRIDES.read_text() == data
PREFERENCES
i3 -C -c "$XDG_CONFIG_HOME/i3/config"

# Toggle via the configured keybinding, and verify that a hidden bar can return.
xdotool key super+shift+b
await_result bar_hidden
xdotool key super+shift+b
await_result bar_mapped
[[ "$(xdotool getwindowpid "$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')")" == "$bar_pid" ]]

python - "$profile" <<'WALLPAPER'
import base64
import json
from pathlib import Path
import sys
profile = Path(sys.argv[1])
image = profile / "test wallpaper.png"
image.write_bytes(base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jXioAAAAASUVORK5CYII="))
(profile / "desktop.json").write_text(json.dumps({"wallpaper": str(image)}))
WALLPAPER
python "$profile/desktop.py" desktop-start
xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'

bar_has_height() {
  local window
  window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$') || return 1
  [[ "$window" != *$'\n'* ]] && xwininfo -id "$window" 2>/dev/null | grep -Eq "Height:[[:space:]]+$1$"
}
# X11 can reuse a window ID on restart. Change a visible setting to prove the
# config was actually read again, and ensure a second dock was not created.
sed -i 's/^height = 28px$/height = 32px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 32
sed -i 's/^height = 32px$/height = 28px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 28

# Exercise wheel events on the actual modules with deterministic positions
# independent of the status text, fonts and battery on the test machine.
sed -i -e 's/^modules-left =.*/modules-left = audio brightness/' -e 's/^modules-right =.*/modules-right =/' -e 's/^height = 28px$/height = 29px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 29
printf '0.55\n' > "$tmp/sink"
sleep 0.2
xdotool mousemove 40 14 click 4
await_result grep -Fx 0.60 "$tmp/sink"
xdotool click 5
await_result grep -Fx 0.55 "$tmp/sink"
# The audio prefix, icon and padding take about 70 px in this minimal bar.
xdotool mousemove 100 14 click 4
await_result grep -Fx 65 "$tmp/backlight"
xdotool click 5
await_result grep -Fx 60 "$tmp/backlight"
xdotool click 1
find_brightness_popup() { xdotool search --onlyvisible --name '^Brilho$' >/dev/null 2>&1; }
await_result find_brightness_popup
xdotool key Home
await_result grep -Fx 1 "$tmp/backlight"
xdotool key Escape
await_result popup_closed

pocket_visible() {
  i3-msg -t get_tree | python -c '
import json, sys
def check(node, workspace=""):
    if node["type"] == "workspace":
        workspace = node["name"]
    if "darfinos-pocket" in node.get("marks", []):
        return workspace != "__i3_scratch"
    return any(check(child, workspace) for child in node["nodes"] + node["floating_nodes"])
sys.exit(check(json.load(sys.stdin)) != (sys.argv[1] == "yes"))
' "$1"
}
sh "$profile/session.sh" pocket
await_result pocket_visible yes
sh "$profile/session.sh" pocket
await_result pocket_visible no
sh "$profile/session.sh" pocket
await_result pocket_visible yes

dunst_ready() { [[ "$(dunstctl is-paused 2>/dev/null)" == false ]]; }
await_result dunst_ready
dunstify -a DarfinOS "DarfinOS" "Notificações prontas"
notification_visible() { [[ "$(dunstctl count displayed)" == 1 ]]; }
await_result notification_visible
dunstctl close-all
dunstctl history-pop
await_result notification_visible
dunstctl close-all
dunstctl set-paused true
[[ "$(dunstctl is-paused)" == true ]]
dunstctl set-paused false

# Shared notification center uses the same Dunst state as the bar and shortcuts.
source tests/integration_i3_notebook_notifications.sh

# Background apps remain accessible even when they have no i3 window.
source tests/integration_i3_notebook_tray.sh
echo 'i3 Notebook: X11 720p, Polybar geometry and toggling, cursor image, desktop menu and right-click pass-through, wallpaper, Rofi click, audio and backlight wheel, audio sliders, calendar, session, Fastfetch, XDG launchers, workspace keys, Alt+Tab, media dock, GTK3/GTK4 rendered accents, Qt5/Qt6, themed Dolphin and Thunar, contained Bluetooth popup, window dock, minimize/maximize, graphical preferences, scratchpad and Dunst verified.'
 >&2 || :
    fi
    if [[ -f "$tmp/x11-condition" ]]; then cat "$tmp/x11-condition" >&2; fi
    if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
      mkdir -p "$DARFINOS_PREVIEW_DIR"
      for log in i3.log xvfb.log polybar.log x11-condition bar-geometry cursor-probe.log; do
        [[ ! -f "$tmp/$log" ]] || cp "$tmp/$log" "$DARFINOS_PREVIEW_DIR/$log"
      done
    fi
    tail -n 80 "$tmp/i3.log" "$tmp/xvfb.log" "$tmp/polybar.log" "$tmp/dolphin.log" "$tmp"/gtk-*.log "$tmp"/qt-*.log >&2 || :
    if [[ -f "$tmp/widgets.hist" ]]; then sort -nr "$tmp/widgets.hist" | head -20 >&2 || :; fi
  fi
  [[ -z "$tray_steam_pid" ]] || kill "$tray_steam_pid" 2>/dev/null || :
  [[ -z "$tray_connect_pid" ]] || kill "$tray_connect_pid" 2>/dev/null || :
  [[ -z "$mpris_pid" ]] || kill "$mpris_pid" 2>/dev/null || :
  [[ -z "$status_pid" ]] || kill "$status_pid" 2>/dev/null || :
  [[ -z "$i3_pid" ]] || kill "$i3_pid" 2>/dev/null || :
  [[ -z "$x_pid" ]] || kill "$x_pid" 2>/dev/null || :
  wait || :
  rm -rf "$tmp"
}
trap cleanup EXIT
await_result() {
  for ((i = 0; i < 50; i++)); do
    if "$@"; then return 0; fi
    sleep 0.1
  done
  printf 'Timed out: %s\n' "$*" >&2
  return 1
}

python scripts/papirus_yellow.py
grep -Fx 'Theme=Papirus-Yellow' "$XDG_CONFIG_HOME/kdeglobals"
grep -Fx 'Theme=Papirus-Yellow' "$HOME/.trinity/share/config/kdeglobals"
python darfinos_control.py style i3-notebook --apply --all-files
profile="$XDG_CONFIG_HOME/darfinos/i3-notebook"
i3 -C -c "$XDG_CONFIG_HOME/i3/config"
rofi -no-config -rasi-validate "$profile/rofi.rasi"

Xvfb -displayfd 3 -screen 0 1280x720x24 -nolisten tcp 3>"$tmp/display" >"$tmp/xvfb.log" 2>&1 &
x_pid=$!
await_result test -s "$tmp/display"
export DISPLAY=":$(cat "$tmp/display")"
i3 -c "$XDG_CONFIG_HOME/i3/config" >"$tmp/i3.log" 2>&1 &
i3_pid=$!
wm_ready() { i3-msg -t get_workspaces >/dev/null 2>&1; }
await_result wm_ready
xrandr --current | grep -F '1280x720'
bar_mapped() { xdotool search --onlyvisible --name '^darfinos-notebook-bar$' >/dev/null 2>&1; }
bar_hidden() { ! bar_mapped; }
await_result bar_mapped
bar_window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')
bar_pid=$(xdotool getwindowpid "$bar_window")
xwininfo -id "$bar_window" > "$tmp/bar-geometry"
grep -Eq 'Absolute upper-left Y:[[:space:]]+0$' "$tmp/bar-geometry"
grep -Eq 'Width:[[:space:]]+1280$' "$tmp/bar-geometry"
grep -Eq 'Height:[[:space:]]+28$' "$tmp/bar-geometry"
xprop -id "$bar_window" _NET_WM_WINDOW_TYPE | grep -Fq _NET_WM_WINDOW_TYPE_DOCK
[[ "$(i3-msg -t get_bar_config notebook | python -c 'import json, sys; print(json.load(sys.stdin)["mode"])')" == invisible ]]
cursor_loaded() { xrdb -query | grep -q 'Xcursor.theme:.*Bibata-NotebookTest'; }
await_result cursor_loaded

# Test both GTK versions installed by the runner and the same Qt style
# through two different Qt ABIs. The tests share the real Notebook environment.
dump_xsettings | grep -F 'Net/ThemeName "DarfinOS-Notebook"'
dump_xsettings | grep -F 'Net/IconThemeName "Papirus-Yellow"'
dump_xsettings | grep -F 'Gtk/FontName "OpenMono 10"'
dump_xsettings | grep -F 'Gtk/ApplicationPreferDarkTheme 1'
dump_xsettings | grep -F 'Gtk/CursorThemeName "Bibata-NotebookTest"'
dump_xsettings | grep -F 'Gtk/CursorThemeSize 32'
sh "$profile/session.sh" themed sh -c '
  test "$XCURSOR_THEME" = Bibata-NotebookTest &&
  test "$XCURSOR_SIZE" = 32 &&
  case "$XCURSOR_PATH" in "$XDG_DATA_HOME/icons:"*) true ;; *) false ;; esac
'
for gtk in 3 4; do
  timeout 20 sh "$profile/session.sh" themed python - "$gtk" <<'GTK_THEME'
import gi
import sys
major = int(sys.argv[1])
gi.require_version("Gtk", f"{major}.0")
gi.require_version("Gdk", f"{major}.0")
from gi.repository import Gdk, Gtk
Gtk.init() if major == 4 else Gtk.init([])
window = Gtk.Window()
assert Gtk.Settings.get_default().get_property("gtk-theme-name") == "DarfinOS-Notebook"
settings = Gtk.Settings.get_default()
assert settings.get_property("gtk-icon-theme-name") == "Papirus-Yellow"
assert settings.get_property("gtk-font-name") == "OpenMono 10", settings.get_property("gtk-font-name")
assert settings.get_property("gtk-cursor-theme-name") == "Bibata-NotebookTest"
assert settings.get_property("gtk-cursor-theme-size") == 32
font = window.get_pango_context().get_font_description()
assert font.get_family() == "OpenMono", font.to_string()
if major == 4:
    icons = Gtk.IconTheme.get_for_display(Gdk.Display.get_default())
    path = icons.lookup_icon("folder", None, 48, 1, Gtk.TextDirection.NONE,
                             Gtk.IconLookupFlags(0)).get_file().get_path()
else:
    icons = Gtk.IconTheme.get_default()
    path = icons.lookup_icon("folder", 48, Gtk.IconLookupFlags(0)).get_filename()
from pathlib import Path
assert Path(path).resolve().name == "folder-yellow.svg", path
if major == 3:
    valid, color = window.get_style_context().lookup_color("theme_selected_bg_color")
    assert valid and tuple(round(component * 255) for component in (color.red, color.green, color.blue)) == (255, 203, 46)
window.destroy()
GTK_THEME
done
for qt in 5 6; do
  timeout 20 sh "$profile/session.sh" themed python - "$qt" <<'QT_THEME'
import importlib
import sys
qt = importlib.import_module(f"PyQt{sys.argv[1]}.QtWidgets")
gui = importlib.import_module(f"PyQt{sys.argv[1]}.QtGui")
app = qt.QApplication(["notebook-theme-probe"])
window = qt.QWidget()
assert app.font().family() == "OpenMono", app.font().toString()
assert app.font().pointSize() == 10, app.font().toString()
assert gui.QIcon.themeName() == "Papirus-Yellow", gui.QIcon.themeName()
assert not gui.QIcon.fromTheme("folder").isNull()
assert app.style().objectName().lower() == "kvantum", app.style().objectName()
palette = app.palette()
assert palette.highlight().color().name() == "#ffcb2e", palette.highlight().color().name()
assert palette.window().color().name() == "#20242b", palette.window().color().name()
QT_THEME
done

# Compare the cursor's actual XFixes pixels in every toolkit, including libadwaita.
xdotool mousemove 640 716
toolkit_cursor=$(python tests/i3_notebook_mouse_fixture.py cursor)
toolkit_cursor_matches() {
  local cursor_x cursor_y actual
  read -r cursor_x cursor_y < <(xwininfo -id "$1" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {print x+w-12, y+h-12}')
  xdotool mousemove "$cursor_x" "$cursor_y"
  actual=$(python tests/i3_notebook_mouse_fixture.py cursor)
  [[ "$actual" == "$toolkit_cursor" ]] || {
    printf 'Cursor em %s: %s (esperado %s)\n' "$2" "$actual" "$toolkit_cursor" >&2
    return 1
  }
}

# Use the actual preview-like widgets, not only a symbolic named color.
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then mkdir -p "$DARFINOS_PREVIEW_DIR"; fi
for gtk in 3 4 adw; do
  sh "$profile/session.sh" themed python tests/i3_notebook_theme_fixture.py "$gtk" >"$tmp/gtk-$gtk.log" 2>&1 &
  status_pid=$!
  gtk_title="Notebook GTK$gtk swatches"
  if [[ "$gtk" == adw ]]; then gtk_title="Notebook Adw swatches"; fi
  gtk_visible() { xdotool search --onlyvisible --name "^$gtk_title$" >/dev/null 2>&1; }
  await_result gtk_visible
  gtk_window=$(xdotool search --onlyvisible --name "^$gtk_title$")
  gold_visible() {
    magick import -window "$1" -depth 8 -format %c histogram:info:- >"$tmp/widgets.hist"
    python tests/i3_notebook_color_fixture.py "$tmp/widgets.hist" "$2" 100
  }
  await_result gold_visible "$gtk_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$gtk_window" "$gtk_title"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$gtk_window" "$DARFINOS_PREVIEW_DIR/gtk-$gtk-gold.png"
  fi
  if grep -F 'Theme parsing error' "$tmp/gtk-$gtk.log"; then exit 1; fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Qt uses the real selection/progress/slider drawing, font and folder icon too.
for qt in 5 6; do
  sh "$profile/session.sh" themed python tests/i3_notebook_qt_fixture.py "$qt" >"$tmp/qt-$qt.log" 2>&1 &
  status_pid=$!
  qt_visible() { xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$" >/dev/null 2>&1; }
  await_result qt_visible
  qt_window=$(xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$")
  await_result gold_visible "$qt_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$qt_window" "Qt$qt"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$qt_window" "$DARFINOS_PREVIEW_DIR/qt-$qt-gold.png"
  fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Reproduce the inherited blue KDE palette without changing it on disk.
cat >"$XDG_CONFIG_HOME/kdeglobals" <<'KDE_BLUE'
[Colors:Selection]
BackgroundNormal=23,99,190
[Colors:View]
BackgroundNormal=31,45,72
KDE_BLUE
cat >"$XDG_CONFIG_HOME/dolphinrc" <<'DOLPHIN_BLUE'
[UiSettings]
ColorScheme=BreezeDark
DOLPHIN_BLUE
[[ "$(sh "$profile/session.sh" themed kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 255,203,46 ]]
touch "$HOME/selected-item.txt"
sh "$profile/session.sh" dolphin --select "$HOME/selected-item.txt" >"$tmp/dolphin.log" 2>&1 &
status_pid=$!
dolphin_visible() { xdotool search --onlyvisible --class '^dolphin$' >/dev/null 2>&1; }
await_result dolphin_visible
dolphin_window=$(xdotool search --onlyvisible --class '^dolphin$' | head -1)
await_result gold_visible "$dolphin_window" 160
[[ "$(kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 23,99,190 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window "$dolphin_window" "$DARFINOS_PREVIEW_DIR/dolphin-gold.png"
fi
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Default wallpaper is applied at login, before any user image is selected.
wallpaper_loaded() { xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'; }
await_result wallpaper_loaded
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  mkdir -p "$DARFINOS_PREVIEW_DIR"
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-720p.png"
fi

# Check the actual Polybar payload, including loaded i3, fonts and launchers.
status_ready() {
  grep -Fq 'session.sh" shortcuts' "$tmp/polybar.log" && grep -Fq 'Área de trab' "$tmp/polybar.log" &&
    grep -Fq '󰕾 55%' "$tmp/polybar.log" && grep -Fq '󰍬 35%' "$tmp/polybar.log"
}
polybar -l info -s -c "$profile/polybar.ini" notebook >"$tmp/polybar.log" 2>&1 &
status_pid=$!
await_result status_ready
for action in apps window-list shortcuts wallpaper; do
  grep -Fq "session.sh\" $action:" "$tmp/polybar.log"
done
for font in 'OpenMono Nerd' PowerlineSymbols; do
  grep -F "Loaded font" "$tmp/i3.log" | grep -Fq "$font"
done
if grep -Eq 'Ignoring unmatched character|Unrecognized tag|Unclosed action' "$tmp/i3.log"; then
  cat "$tmp/i3.log" >&2
  exit 1
fi
! grep -Fq 'media play-pause' "$tmp/polybar.log"
printf 'Playing' > "$tmp/player-state"
python tests/i3_notebook_mpris_fixture.py "$tmp/player-state" "$tmp/media-event" &
mpris_pid=$!
media_playing() { grep -Fq 'media play-pause darfinos.test:} 󰏤' "$tmp/polybar.log"; }
await_result media_playing
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/media-720p.png"
fi
sh "$profile/session.sh" media next darfinos.test
[[ "$(cat "$tmp/media-event")" == Next ]]
sh "$profile/session.sh" media previous darfinos.test
[[ "$(cat "$tmp/media-event")" == Previous ]]
sh "$profile/session.sh" media play-pause darfinos.test
media_paused() { grep -Fq 'media play-pause darfinos.test:} 󰐊' "$tmp/polybar.log"; }
await_result media_paused
[[ "$(cat "$tmp/media-event")" == PlayPause ]]
kill "$mpris_pid"
wait "$mpris_pid" || :
mpris_pid=
media_hidden() {
  local line
  line=$(grep -F '%{l}' "$tmp/polybar.log" | tail -1)
  [[ -n "$line" && "$line" != *'media play-pause'* ]]
}
await_result media_hidden
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Click the Apps label, then close the actual Rofi launcher.
xdotool mousemove 35 14 click 1
rofi_visible() { xdotool search --onlyvisible --class rofi >/dev/null 2>&1; }
await_result rofi_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/rofi-720p.png"
fi
xdotool key Escape
rofi_closed() { ! rofi_visible; }
await_result rofi_closed

popup_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$' >/dev/null 2>&1; }
popup_closed() { ! popup_visible; }
popup_y() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | grep -Eq 'Absolute upper-left Y:[[:space:]]+2[89]$'
}
# A root click opens the desktop menu, with no clipping at the bottom right.
xdotool mousemove 1276 715 click 3
await_result popup_visible
context_menu_position() {
  local window
  window=$(xdotool search --onlyvisible --name '^Área de trabalho$' | tail -1) || return 1
  [[ -n "$window" ]] && xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x > 750 && y > 280 && w > 50 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result context_menu_position
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-menu-720p.png"
fi
xdotool key Escape
await_result popup_closed

# Prove the right-click pass-through with an independent X11 application.
python tests/i3_notebook_mouse_fixture.py "$tmp/app-right-click" &
status_pid=$!
find_test_app() {
  test_app=$(xdotool search --onlyvisible --name '^DarfinOS mouse fixture$' | tail -1)
  [[ -n "$test_app" ]]
}
await_result find_test_app
xdotool mousemove --window "$test_app" 55 60 click 3
await_result test -f "$tmp/app-right-click"
popup_closed
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Compare the real X11 cursor pixels on the root, on the bar and in GTK.
cursor_stamp() { python tests/i3_notebook_mouse_fixture.py cursor; }
xdotool mousemove --sync 450 360
root_cursor=$(cursor_stamp)
printf 'Cursor na área de trabalho: %s\n' "$root_cursor"
check_cursor() {
  local actual
  actual=$(cursor_stamp) || return 1
  [[ "$actual" == "$root_cursor" ]] || { printf 'Cursor em %s: %s\n' "$1" "$actual" >&2; return 1; }
}
xdotool mousemove --sync 35 14
await_result check_cursor barra

xdotool key super+F3
await_result popup_visible
await_result popup_y
audio_window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')
xdotool mousemove --sync --window "$audio_window" 35 25
await_result check_cursor popup
# The first available slider gets keyboard focus after the audio backend responds.
# End moves it to 100%; tab to the mic and use Home to verify independence.
audio_output_changed() {
  xdotool key End
  [[ "$(cat "$tmp/sink")" == 1.00 ]]
}
await_result audio_output_changed
[[ "$(cat "$tmp/source")" == 0.35 ]]
xdotool key Tab Tab Home
audio_input_changed() { [[ "$(cat "$tmp/source")" == 0.00 ]]; }
await_result audio_input_changed
[[ "$(cat "$tmp/sink")" == 1.00 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/audio-720p.png"
fi
xdotool key Escape
await_result popup_closed
xdotool key super+F5
await_result popup_visible
calendar_title() { [[ "$(xdotool getwindowname "$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')")" == Calendário ]]; }
await_result calendar_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/calendar-720p.png"
fi
xdotool key Escape
await_result popup_closed
# The power icon is the last module on the right.
xdotool mousemove 1266 14 click 1
await_result popup_visible
session_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Sessão ]]
}
await_result session_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/session-720p.png"
fi
# Navigate from Fechar to Desligar. Cancel first, then explicitly confirm.
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Escape
await_result popup_closed
xdotool key super+F6
await_result session_title
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Shift+Tab Return
await_result test -s "$tmp/power-event"
[[ "$(cat "$tmp/power-event")" == poweroff ]]
await_result popup_closed
# Verify the real Bluetooth module is clickable even with its service disabled.
# No backlight in Xvfb, so bronze on the bar uniquely identifies Bluetooth.
find_bluetooth() {
  bluetooth_x=$(magick import -window root -crop 1280x1+0+3 -depth 8 txt:- |
    awk 'toupper($0) ~ /#BC9859/ {split($1, p, ","); total+=p[1]; count++} END {if (count) print int(total/count); else exit 1}')
}
await_result find_bluetooth
xdotool mousemove "$bluetooth_x" 14 click 1
bluetooth_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Bluetooth ]]
}
await_result bluetooth_title
bluetooth_contained() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x >= 0 && y >= 28 && w > 0 && w <= 370 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result bluetooth_contained
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/bluetooth-off-720p.png"
fi
xdotool key Tab Return
await_result test -f "$tmp/bt-enabled"
await_result bluetooth_contained
xdotool key Escape
await_result popup_closed

fastfetch_output=$(sh "$profile/session.sh" fastfetch --pipe)
[[ "$fastfetch_output" == *Fastfetch* && "$fastfetch_output" == *SYSTEM* ]]
[[ -s "$profile/logo.png" && -s "$XDG_CONFIG_HOME/fastfetch/logo.png" ]]
xdotool key super+F4
fastfetch_visible() { xdotool search --onlyvisible --name '^DarfinOS · Fastfetch$' >/dev/null 2>&1; }
await_result fastfetch_visible
xdotool key super+q
fastfetch_closed() { ! fastfetch_visible; }
await_result fastfetch_closed

# Exercise the real XDG/GTK launch path with two disposable desktop entries.
mkdir -p "$XDG_DATA_HOME/applications"
cat > "$XDG_CONFIG_HOME/mimeapps.list" <<'MIME'
[Default Applications]
x-scheme-handler/http=darfinos-test-browser.desktop;
x-scheme-handler/https=darfinos-test-browser.desktop;
inode/directory=darfinos-test-files.desktop;
MIME
cat > "$XDG_DATA_HOME/applications/darfinos-test-browser.desktop" <<'BROWSER_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test Browser
Exec=touch browser-started
Path=/
NoDisplay=true
MimeType=x-scheme-handler/http;x-scheme-handler/https;
BROWSER_APP
cat > "$XDG_DATA_HOME/applications/darfinos-test-files.desktop" <<'FILES_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test File Manager
Exec=touch files-started
Path=/
NoDisplay=true
MimeType=inode/directory;
FILES_APP
sed -i "s|^Path=/$|Path=$HOME|" "$XDG_DATA_HOME"/applications/*.desktop
xdotool key super+b
await_result test -f "$HOME/browser-started"
sh "$profile/session.sh" files
await_result test -f "$HOME/files-started"
xdotool key super+e
thunar_visible() { xdotool search --onlyvisible --class '^Thunar$' >/dev/null 2>&1; }
await_result thunar_visible
thunar_window=$(xdotool search --onlyvisible --class '^Thunar$' | head -1)
thunar_pid=$(xdotool getwindowpid "$thunar_window")
tr '\0' '\n' <"/proc/$thunar_pid/environ" | grep -Fx 'GTK_THEME=DarfinOS-Notebook'
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/files-720p.png"
fi
i3-msg '[class="^Thunar$"] kill' >/dev/null
bar_mapped

terminal_visible() { xdotool search --onlyvisible --class '^XTerm$' >/dev/null 2>&1; }
xdotool key super+Return
await_result terminal_visible
xdotool key super+shift+0
xdotool key super+0
workspace_focused() {
  i3-msg -t get_workspaces | python -c 'import json, sys; assert any(w["focused"] and w["num"] == int(sys.argv[1]) for w in json.load(sys.stdin))' "$1" 2>/dev/null
}
await_result workspace_focused 10
await_result terminal_visible
xdotool key super+ctrl+Tab
await_result workspace_focused 1
xdotool key super+ctrl+Tab
await_result workspace_focused 10
xdotool key super+shift+q
xdotool key super+1
await_result workspace_focused 1

# Verify task actions and Alt+Tab using separate, ordinary i3 windows.
xterm -T 'Teste A' -name task-a -e sleep 50 &
xterm -T 'Teste B' -name task-b -e sleep 50 &
focused_title() { [[ "$(xdotool getactivewindow getwindowname)" == "$1" ]]; }
task_state() {
  python - "$profile" "$@" <<'STATE'
import sys
sys.path.insert(0, sys.argv[1])
from windows import snapshot
title, key, value = sys.argv[2:]
assert any(w.title == title and bool(getattr(w, key)) == (value == "yes") for w in snapshot())
STATE
}
await_result task_state 'Teste A' hidden no
await_result task_state 'Teste B' hidden no
i3-msg '[instance="^task-a$"] focus' >/dev/null
await_result focused_title 'Teste A'
xdotool keydown Alt_L key Tab
switcher_visible() { xdotool search --onlyvisible --class '^DarfinOSAltTab$' >/dev/null 2>&1; }
await_result switcher_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/alt-tab-720p.png"
fi
xdotool keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab
await_result switcher_visible
xdotool key Escape keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab key Shift+Tab keyup Alt_L
await_result focused_title 'Teste B'
xdotool key super+m
await_result task_state 'Teste B' hidden yes
await_result focused_title 'Teste A'
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating no
await_result focused_title 'Teste B'
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized yes
await_result task_state 'Teste B' floating yes
bar_mapped
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized no
await_result task_state 'Teste B' floating no
xdotool key super+shift+space
await_result task_state 'Teste B' floating yes
xdotool key super+m
await_result task_state 'Teste B' hidden yes
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating yes

# The streamed module exposes only IDs, no titles or shell code from apps.
task_dock_ready() {
  grep -Fq 'session.sh" window-focus ' "$tmp/tasks.log" &&
    grep -Fq 'session.sh" window-list-minimized:' "$tmp/tasks.log"
}
sh "$profile/session.sh" window-dock > "$tmp/tasks.log" &
status_pid=$!
xdotool key super+m
await_result task_dock_ready
i3-msg '[instance="^task-(a|b)$"] kill' >/dev/null
kill "$status_pid"
wait "$status_pid" || :
status_pid=

xdotool key super+F7
settings_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookSettings$' >/dev/null 2>&1; }
await_result settings_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/settings-720p.png"
fi
xdotool key Escape
python - "$profile" <<'PREFERENCES'
import sys
sys.path.insert(0, sys.argv[1])
from settings import DEFAULTS, OVERRIDES, render, write_preferences
data = render(dict(DEFAULTS, inner=12, mouse=False))
write_preferences(data)
assert OVERRIDES.read_text() == data
PREFERENCES
i3 -C -c "$XDG_CONFIG_HOME/i3/config"

# Toggle via the configured keybinding, and verify that a hidden bar can return.
xdotool key super+shift+b
await_result bar_hidden
xdotool key super+shift+b
await_result bar_mapped
[[ "$(xdotool getwindowpid "$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')")" == "$bar_pid" ]]

python - "$profile" <<'WALLPAPER'
import base64
import json
from pathlib import Path
import sys
profile = Path(sys.argv[1])
image = profile / "test wallpaper.png"
image.write_bytes(base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jXioAAAAASUVORK5CYII="))
(profile / "desktop.json").write_text(json.dumps({"wallpaper": str(image)}))
WALLPAPER
python "$profile/desktop.py" desktop-start
xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'

bar_has_height() {
  local window
  window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$') || return 1
  [[ "$window" != *$'\n'* ]] && xwininfo -id "$window" 2>/dev/null | grep -Eq "Height:[[:space:]]+$1$"
}
# X11 can reuse a window ID on restart. Change a visible setting to prove the
# config was actually read again, and ensure a second dock was not created.
sed -i 's/^height = 28px$/height = 32px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 32
sed -i 's/^height = 32px$/height = 28px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 28

# Exercise wheel events on the actual modules with deterministic positions
# independent of the status text, fonts and battery on the test machine.
sed -i -e 's/^modules-left =.*/modules-left = audio brightness/' -e 's/^modules-right =.*/modules-right =/' -e 's/^height = 28px$/height = 29px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 29
printf '0.55\n' > "$tmp/sink"
sleep 0.2
xdotool mousemove 40 14 click 4
await_result grep -Fx 0.60 "$tmp/sink"
xdotool click 5
await_result grep -Fx 0.55 "$tmp/sink"
# The audio prefix, icon and padding take about 70 px in this minimal bar.
xdotool mousemove 100 14 click 4
await_result grep -Fx 65 "$tmp/backlight"
xdotool click 5
await_result grep -Fx 60 "$tmp/backlight"
xdotool click 1
find_brightness_popup() { xdotool search --onlyvisible --name '^Brilho$' >/dev/null 2>&1; }
await_result find_brightness_popup
xdotool key Home
await_result grep -Fx 1 "$tmp/backlight"
xdotool key Escape
await_result popup_closed

pocket_visible() {
  i3-msg -t get_tree | python -c '
import json, sys
def check(node, workspace=""):
    if node["type"] == "workspace":
        workspace = node["name"]
    if "darfinos-pocket" in node.get("marks", []):
        return workspace != "__i3_scratch"
    return any(check(child, workspace) for child in node["nodes"] + node["floating_nodes"])
sys.exit(check(json.load(sys.stdin)) != (sys.argv[1] == "yes"))
' "$1"
}
sh "$profile/session.sh" pocket
await_result pocket_visible yes
sh "$profile/session.sh" pocket
await_result pocket_visible no
sh "$profile/session.sh" pocket
await_result pocket_visible yes

dunst_ready() { [[ "$(dunstctl is-paused 2>/dev/null)" == false ]]; }
await_result dunst_ready
dunstify -a DarfinOS "DarfinOS" "Notificações prontas"
notification_visible() { [[ "$(dunstctl count displayed)" == 1 ]]; }
await_result notification_visible
dunstctl close-all
dunstctl history-pop
await_result notification_visible
dunstctl close-all
dunstctl set-paused true
[[ "$(dunstctl is-paused)" == true ]]
dunstctl set-paused false

# Shared notification center uses the same Dunst state as the bar and shortcuts.
source tests/integration_i3_notebook_notifications.sh

# Background apps remain accessible even when they have no i3 window.
source tests/integration_i3_notebook_tray.sh
echo 'i3 Notebook: X11 720p, Polybar geometry and toggling, cursor image, desktop menu and right-click pass-through, wallpaper, Rofi click, audio and backlight wheel, audio sliders, calendar, session, Fastfetch, XDG launchers, workspace keys, Alt+Tab, media dock, GTK3/GTK4 rendered accents, Qt5/Qt6, themed Dolphin and Thunar, contained Bluetooth popup, window dock, minimize/maximize, graphical preferences, scratchpad and Dunst verified.'
)
bar_pid=$(xdotool getwindowpid "$bar_window")
xwininfo -id "$bar_window" > "$tmp/bar-geometry"
grep -Eq 'Absolute upper-left Y:[[:space:]]+0$' "$tmp/bar-geometry"
grep -Eq 'Width:[[:space:]]+1280$' "$tmp/bar-geometry"
grep -Eq 'Height:[[:space:]]+28$' "$tmp/bar-geometry"
xprop -id "$bar_window" _NET_WM_WINDOW_TYPE | grep -Fq _NET_WM_WINDOW_TYPE_DOCK
[[ "$(i3-msg -t get_bar_config notebook | python -c 'import json, sys; print(json.load(sys.stdin)["mode"])')" == invisible ]]
cursor_loaded() { xrdb -query | grep -q 'Xcursor.theme:.*Bibata-NotebookTest'; }
await_result cursor_loaded

# Test both GTK versions installed by the runner and the same Qt style
# through two different Qt ABIs. The tests share the real Notebook environment.
dump_xsettings | grep -F 'Net/ThemeName "DarfinOS-Notebook"'
dump_xsettings | grep -F 'Net/IconThemeName "Papirus-Yellow"'
dump_xsettings | grep -F 'Gtk/FontName "OpenMono 10"'
dump_xsettings | grep -F 'Gtk/ApplicationPreferDarkTheme 1'
dump_xsettings | grep -F 'Gtk/CursorThemeName "Bibata-NotebookTest"'
dump_xsettings | grep -F 'Gtk/CursorThemeSize 32'
sh "$profile/session.sh" themed sh -c '
  test "$XCURSOR_THEME" = Bibata-NotebookTest &&
  test "$XCURSOR_SIZE" = 32 &&
  case "$XCURSOR_PATH" in "$XDG_DATA_HOME/icons:"*) true ;; *) false ;; esac
'
for gtk in 3 4; do
  timeout 20 sh "$profile/session.sh" themed python - "$gtk" <<'GTK_THEME'
import gi
import sys
major = int(sys.argv[1])
gi.require_version("Gtk", f"{major}.0")
gi.require_version("Gdk", f"{major}.0")
from gi.repository import Gdk, Gtk
Gtk.init() if major == 4 else Gtk.init([])
window = Gtk.Window()
assert Gtk.Settings.get_default().get_property("gtk-theme-name") == "DarfinOS-Notebook"
settings = Gtk.Settings.get_default()
assert settings.get_property("gtk-icon-theme-name") == "Papirus-Yellow"
assert settings.get_property("gtk-font-name") == "OpenMono 10", settings.get_property("gtk-font-name")
assert settings.get_property("gtk-cursor-theme-name") == "Bibata-NotebookTest"
assert settings.get_property("gtk-cursor-theme-size") == 32
font = window.get_pango_context().get_font_description()
assert font.get_family() == "OpenMono", font.to_string()
if major == 4:
    icons = Gtk.IconTheme.get_for_display(Gdk.Display.get_default())
    path = icons.lookup_icon("folder", None, 48, 1, Gtk.TextDirection.NONE,
                             Gtk.IconLookupFlags(0)).get_file().get_path()
else:
    icons = Gtk.IconTheme.get_default()
    path = icons.lookup_icon("folder", 48, Gtk.IconLookupFlags(0)).get_filename()
from pathlib import Path
assert Path(path).resolve().name == "folder-yellow.svg", path
if major == 3:
    valid, color = window.get_style_context().lookup_color("theme_selected_bg_color")
    assert valid and tuple(round(component * 255) for component in (color.red, color.green, color.blue)) == (255, 203, 46)
window.destroy()
GTK_THEME
done
for qt in 5 6; do
  timeout 20 sh "$profile/session.sh" themed python - "$qt" <<'QT_THEME'
import importlib
import sys
qt = importlib.import_module(f"PyQt{sys.argv[1]}.QtWidgets")
gui = importlib.import_module(f"PyQt{sys.argv[1]}.QtGui")
app = qt.QApplication(["notebook-theme-probe"])
window = qt.QWidget()
assert app.font().family() == "OpenMono", app.font().toString()
assert app.font().pointSize() == 10, app.font().toString()
assert gui.QIcon.themeName() == "Papirus-Yellow", gui.QIcon.themeName()
assert not gui.QIcon.fromTheme("folder").isNull()
assert app.style().objectName().lower() == "kvantum", app.style().objectName()
palette = app.palette()
assert palette.highlight().color().name() == "#ffcb2e", palette.highlight().color().name()
assert palette.window().color().name() == "#20242b", palette.window().color().name()
QT_THEME
done

# Compare the cursor's actual XFixes pixels in every toolkit, including libadwaita.
xdotool mousemove 640 716
toolkit_cursor=$(python tests/i3_notebook_mouse_fixture.py cursor)
toolkit_cursor_matches() {
  local cursor_x cursor_y actual
  read -r cursor_x cursor_y < <(xwininfo -id "$1" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {print x+w-12, y+h-12}')
  xdotool mousemove "$cursor_x" "$cursor_y"
  actual=$(python tests/i3_notebook_mouse_fixture.py cursor)
  [[ "$actual" == "$toolkit_cursor" ]] || {
    printf 'Cursor em %s: %s (esperado %s)\n' "$2" "$actual" "$toolkit_cursor" >&2
    return 1
  }
}

# Use the actual preview-like widgets, not only a symbolic named color.
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then mkdir -p "$DARFINOS_PREVIEW_DIR"; fi
for gtk in 3 4 adw; do
  sh "$profile/session.sh" themed python tests/i3_notebook_theme_fixture.py "$gtk" >"$tmp/gtk-$gtk.log" 2>&1 &
  status_pid=$!
  gtk_title="Notebook GTK$gtk swatches"
  if [[ "$gtk" == adw ]]; then gtk_title="Notebook Adw swatches"; fi
  gtk_visible() { xdotool search --onlyvisible --name "^$gtk_title$" >/dev/null 2>&1; }
  await_result gtk_visible
  gtk_window=$(xdotool search --onlyvisible --name "^$gtk_title$")
  gold_visible() {
    magick import -window "$1" -depth 8 -format %c histogram:info:- >"$tmp/widgets.hist"
    python tests/i3_notebook_color_fixture.py "$tmp/widgets.hist" "$2" 100
  }
  await_result gold_visible "$gtk_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$gtk_window" "$gtk_title"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$gtk_window" "$DARFINOS_PREVIEW_DIR/gtk-$gtk-gold.png"
  fi
  if grep -F 'Theme parsing error' "$tmp/gtk-$gtk.log"; then exit 1; fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Qt uses the real selection/progress/slider drawing, font and folder icon too.
for qt in 5 6; do
  sh "$profile/session.sh" themed python tests/i3_notebook_qt_fixture.py "$qt" >"$tmp/qt-$qt.log" 2>&1 &
  status_pid=$!
  qt_visible() { xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$" >/dev/null 2>&1; }
  await_result qt_visible
  qt_window=$(xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$")
  await_result gold_visible "$qt_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$qt_window" "Qt$qt"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$qt_window" "$DARFINOS_PREVIEW_DIR/qt-$qt-gold.png"
  fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Reproduce the inherited blue KDE palette without changing it on disk.
cat >"$XDG_CONFIG_HOME/kdeglobals" <<'KDE_BLUE'
[Colors:Selection]
BackgroundNormal=23,99,190
[Colors:View]
BackgroundNormal=31,45,72
KDE_BLUE
cat >"$XDG_CONFIG_HOME/dolphinrc" <<'DOLPHIN_BLUE'
[UiSettings]
ColorScheme=BreezeDark
DOLPHIN_BLUE
[[ "$(sh "$profile/session.sh" themed kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 255,203,46 ]]
touch "$HOME/selected-item.txt"
sh "$profile/session.sh" dolphin --select "$HOME/selected-item.txt" >"$tmp/dolphin.log" 2>&1 &
status_pid=$!
dolphin_visible() { xdotool search --onlyvisible --class '^dolphin$' >/dev/null 2>&1; }
await_result dolphin_visible
dolphin_window=$(xdotool search --onlyvisible --class '^dolphin$' | head -1)
await_result gold_visible "$dolphin_window" 160
[[ "$(kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 23,99,190 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window "$dolphin_window" "$DARFINOS_PREVIEW_DIR/dolphin-gold.png"
fi
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Default wallpaper is applied at login, before any user image is selected.
wallpaper_loaded() { xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'; }
await_result wallpaper_loaded
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  mkdir -p "$DARFINOS_PREVIEW_DIR"
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-720p.png"
fi

# Check the actual Polybar payload, including loaded i3, fonts and launchers.
status_ready() {
  grep -Fq 'session.sh" shortcuts' "$tmp/polybar.log" && grep -Fq 'Área de trab' "$tmp/polybar.log" &&
    grep -Fq '󰕾 55%' "$tmp/polybar.log" && grep -Fq '󰍬 35%' "$tmp/polybar.log"
}
polybar -l info -s -c "$profile/polybar.ini" notebook >"$tmp/polybar.log" 2>&1 &
status_pid=$!
await_result status_ready
for action in apps window-list shortcuts wallpaper; do
  grep -Fq "session.sh\" $action:" "$tmp/polybar.log"
done
for font in 'OpenMono Nerd' PowerlineSymbols; do
  grep -F "Loaded font" "$tmp/i3.log" | grep -Fq "$font"
done
if grep -Eq 'Ignoring unmatched character|Unrecognized tag|Unclosed action' "$tmp/i3.log"; then
  cat "$tmp/i3.log" >&2
  exit 1
fi
! grep -Fq 'media play-pause' "$tmp/polybar.log"
printf 'Playing' > "$tmp/player-state"
python tests/i3_notebook_mpris_fixture.py "$tmp/player-state" "$tmp/media-event" &
mpris_pid=$!
media_playing() { grep -Fq 'media play-pause darfinos.test:} 󰏤' "$tmp/polybar.log"; }
await_result media_playing
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/media-720p.png"
fi
sh "$profile/session.sh" media next darfinos.test
[[ "$(cat "$tmp/media-event")" == Next ]]
sh "$profile/session.sh" media previous darfinos.test
[[ "$(cat "$tmp/media-event")" == Previous ]]
sh "$profile/session.sh" media play-pause darfinos.test
media_paused() { grep -Fq 'media play-pause darfinos.test:} 󰐊' "$tmp/polybar.log"; }
await_result media_paused
[[ "$(cat "$tmp/media-event")" == PlayPause ]]
kill "$mpris_pid"
wait "$mpris_pid" || :
mpris_pid=
media_hidden() {
  local line
  line=$(grep -F '%{l}' "$tmp/polybar.log" | tail -1)
  [[ -n "$line" && "$line" != *'media play-pause'* ]]
}
await_result media_hidden
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Click the Apps label, then close the actual Rofi launcher.
xdotool mousemove 35 14 click 1
rofi_visible() { xdotool search --onlyvisible --class rofi >/dev/null 2>&1; }
await_result rofi_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/rofi-720p.png"
fi
xdotool key Escape
rofi_closed() { ! rofi_visible; }
await_result rofi_closed

popup_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$' >/dev/null 2>&1; }
popup_closed() { ! popup_visible; }
popup_y() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | grep -Eq 'Absolute upper-left Y:[[:space:]]+2[89]$'
}
# A root click opens the desktop menu, with no clipping at the bottom right.
xdotool mousemove 1276 715 click 3
await_result popup_visible
context_menu_position() {
  local window
  window=$(xdotool search --onlyvisible --name '^Área de trabalho$' | tail -1) || return 1
  [[ -n "$window" ]] && xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x > 750 && y > 280 && w > 50 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result context_menu_position
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-menu-720p.png"
fi
xdotool key Escape
await_result popup_closed

# Prove the right-click pass-through with an independent X11 application.
python tests/i3_notebook_mouse_fixture.py "$tmp/app-right-click" &
status_pid=$!
find_test_app() {
  test_app=$(xdotool search --onlyvisible --name '^DarfinOS mouse fixture$' | tail -1)
  [[ -n "$test_app" ]]
}
await_result find_test_app
xdotool mousemove --window "$test_app" 55 60 click 3
await_result test -f "$tmp/app-right-click"
popup_closed
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Compare the real X11 cursor pixels on the root, on the bar and in GTK.
cursor_stamp() { python tests/i3_notebook_mouse_fixture.py cursor; }
xdotool mousemove --sync 450 360
root_cursor=$(cursor_stamp)
printf 'Cursor na área de trabalho: %s\n' "$root_cursor"
check_cursor() {
  local actual
  actual=$(cursor_stamp) || return 1
  [[ "$actual" == "$root_cursor" ]] || { printf 'Cursor em %s: %s\n' "$1" "$actual" >&2; return 1; }
}
xdotool mousemove --sync 35 14
await_result check_cursor barra

xdotool key super+F3
await_result popup_visible
await_result popup_y
audio_window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')
xdotool mousemove --sync --window "$audio_window" 35 25
await_result check_cursor popup
# The first available slider gets keyboard focus after the audio backend responds.
# End moves it to 100%; tab to the mic and use Home to verify independence.
audio_output_changed() {
  xdotool key End
  [[ "$(cat "$tmp/sink")" == 1.00 ]]
}
await_result audio_output_changed
[[ "$(cat "$tmp/source")" == 0.35 ]]
xdotool key Tab Tab Home
audio_input_changed() { [[ "$(cat "$tmp/source")" == 0.00 ]]; }
await_result audio_input_changed
[[ "$(cat "$tmp/sink")" == 1.00 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/audio-720p.png"
fi
xdotool key Escape
await_result popup_closed
xdotool key super+F5
await_result popup_visible
calendar_title() { [[ "$(xdotool getwindowname "$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')")" == Calendário ]]; }
await_result calendar_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/calendar-720p.png"
fi
xdotool key Escape
await_result popup_closed
# The power icon is the last module on the right.
xdotool mousemove 1266 14 click 1
await_result popup_visible
session_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Sessão ]]
}
await_result session_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/session-720p.png"
fi
# Navigate from Fechar to Desligar. Cancel first, then explicitly confirm.
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Escape
await_result popup_closed
xdotool key super+F6
await_result session_title
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Shift+Tab Return
await_result test -s "$tmp/power-event"
[[ "$(cat "$tmp/power-event")" == poweroff ]]
await_result popup_closed
# Verify the real Bluetooth module is clickable even with its service disabled.
# No backlight in Xvfb, so bronze on the bar uniquely identifies Bluetooth.
find_bluetooth() {
  bluetooth_x=$(magick import -window root -crop 1280x1+0+3 -depth 8 txt:- |
    awk 'toupper($0) ~ /#BC9859/ {split($1, p, ","); total+=p[1]; count++} END {if (count) print int(total/count); else exit 1}')
}
await_result find_bluetooth
xdotool mousemove "$bluetooth_x" 14 click 1
bluetooth_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Bluetooth ]]
}
await_result bluetooth_title
bluetooth_contained() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x >= 0 && y >= 28 && w > 0 && w <= 370 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result bluetooth_contained
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/bluetooth-off-720p.png"
fi
xdotool key Tab Return
await_result test -f "$tmp/bt-enabled"
await_result bluetooth_contained
xdotool key Escape
await_result popup_closed

fastfetch_output=$(sh "$profile/session.sh" fastfetch --pipe)
[[ "$fastfetch_output" == *Fastfetch* && "$fastfetch_output" == *SYSTEM* ]]
[[ -s "$profile/logo.png" && -s "$XDG_CONFIG_HOME/fastfetch/logo.png" ]]
xdotool key super+F4
fastfetch_visible() { xdotool search --onlyvisible --name '^DarfinOS · Fastfetch$' >/dev/null 2>&1; }
await_result fastfetch_visible
xdotool key super+q
fastfetch_closed() { ! fastfetch_visible; }
await_result fastfetch_closed

# Exercise the real XDG/GTK launch path with two disposable desktop entries.
mkdir -p "$XDG_DATA_HOME/applications"
cat > "$XDG_CONFIG_HOME/mimeapps.list" <<'MIME'
[Default Applications]
x-scheme-handler/http=darfinos-test-browser.desktop;
x-scheme-handler/https=darfinos-test-browser.desktop;
inode/directory=darfinos-test-files.desktop;
MIME
cat > "$XDG_DATA_HOME/applications/darfinos-test-browser.desktop" <<'BROWSER_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test Browser
Exec=touch browser-started
Path=/
NoDisplay=true
MimeType=x-scheme-handler/http;x-scheme-handler/https;
BROWSER_APP
cat > "$XDG_DATA_HOME/applications/darfinos-test-files.desktop" <<'FILES_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test File Manager
Exec=touch files-started
Path=/
NoDisplay=true
MimeType=inode/directory;
FILES_APP
sed -i "s|^Path=/$|Path=$HOME|" "$XDG_DATA_HOME"/applications/*.desktop
xdotool key super+b
await_result test -f "$HOME/browser-started"
sh "$profile/session.sh" files
await_result test -f "$HOME/files-started"
xdotool key super+e
thunar_visible() { xdotool search --onlyvisible --class '^Thunar$' >/dev/null 2>&1; }
await_result thunar_visible
thunar_window=$(xdotool search --onlyvisible --class '^Thunar$' | head -1)
thunar_pid=$(xdotool getwindowpid "$thunar_window")
tr '\0' '\n' <"/proc/$thunar_pid/environ" | grep -Fx 'GTK_THEME=DarfinOS-Notebook'
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/files-720p.png"
fi
i3-msg '[class="^Thunar$"] kill' >/dev/null
bar_mapped

terminal_visible() { xdotool search --onlyvisible --class '^XTerm$' >/dev/null 2>&1; }
xdotool key super+Return
await_result terminal_visible
xdotool key super+shift+0
xdotool key super+0
workspace_focused() {
  i3-msg -t get_workspaces | python -c 'import json, sys; assert any(w["focused"] and w["num"] == int(sys.argv[1]) for w in json.load(sys.stdin))' "$1" 2>/dev/null
}
await_result workspace_focused 10
await_result terminal_visible
xdotool key super+ctrl+Tab
await_result workspace_focused 1
xdotool key super+ctrl+Tab
await_result workspace_focused 10
xdotool key super+shift+q
xdotool key super+1
await_result workspace_focused 1

# Verify task actions and Alt+Tab using separate, ordinary i3 windows.
xterm -T 'Teste A' -name task-a -e sleep 50 &
xterm -T 'Teste B' -name task-b -e sleep 50 &
focused_title() { [[ "$(xdotool getactivewindow getwindowname)" == "$1" ]]; }
task_state() {
  python - "$profile" "$@" <<'STATE'
import sys
sys.path.insert(0, sys.argv[1])
from windows import snapshot
title, key, value = sys.argv[2:]
assert any(w.title == title and bool(getattr(w, key)) == (value == "yes") for w in snapshot())
STATE
}
await_result task_state 'Teste A' hidden no
await_result task_state 'Teste B' hidden no
i3-msg '[instance="^task-a$"] focus' >/dev/null
await_result focused_title 'Teste A'
xdotool keydown Alt_L key Tab
switcher_visible() { xdotool search --onlyvisible --class '^DarfinOSAltTab$' >/dev/null 2>&1; }
await_result switcher_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/alt-tab-720p.png"
fi
xdotool keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab
await_result switcher_visible
xdotool key Escape keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab key Shift+Tab keyup Alt_L
await_result focused_title 'Teste B'
xdotool key super+m
await_result task_state 'Teste B' hidden yes
await_result focused_title 'Teste A'
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating no
await_result focused_title 'Teste B'
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized yes
await_result task_state 'Teste B' floating yes
bar_mapped
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized no
await_result task_state 'Teste B' floating no
xdotool key super+shift+space
await_result task_state 'Teste B' floating yes
xdotool key super+m
await_result task_state 'Teste B' hidden yes
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating yes

# The streamed module exposes only IDs, no titles or shell code from apps.
task_dock_ready() {
  grep -Fq 'session.sh" window-focus ' "$tmp/tasks.log" &&
    grep -Fq 'session.sh" window-list-minimized:' "$tmp/tasks.log"
}
sh "$profile/session.sh" window-dock > "$tmp/tasks.log" &
status_pid=$!
xdotool key super+m
await_result task_dock_ready
i3-msg '[instance="^task-(a|b)$"] kill' >/dev/null
kill "$status_pid"
wait "$status_pid" || :
status_pid=

xdotool key super+F7
settings_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookSettings$' >/dev/null 2>&1; }
await_result settings_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/settings-720p.png"
fi
xdotool key Escape
python - "$profile" <<'PREFERENCES'
import sys
sys.path.insert(0, sys.argv[1])
from settings import DEFAULTS, OVERRIDES, render, write_preferences
data = render(dict(DEFAULTS, inner=12, mouse=False))
write_preferences(data)
assert OVERRIDES.read_text() == data
PREFERENCES
i3 -C -c "$XDG_CONFIG_HOME/i3/config"

# Toggle via the configured keybinding, and verify that a hidden bar can return.
xdotool key super+shift+b
await_result bar_hidden
xdotool key super+shift+b
await_result bar_mapped
[[ "$(xdotool getwindowpid "$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')")" == "$bar_pid" ]]

python - "$profile" <<'WALLPAPER'
import base64
import json
from pathlib import Path
import sys
profile = Path(sys.argv[1])
image = profile / "test wallpaper.png"
image.write_bytes(base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jXioAAAAASUVORK5CYII="))
(profile / "desktop.json").write_text(json.dumps({"wallpaper": str(image)}))
WALLPAPER
python "$profile/desktop.py" desktop-start
xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'

bar_has_height() {
  local window
  window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$') || return 1
  [[ "$window" != *$'\n'* ]] && xwininfo -id "$window" 2>/dev/null | grep -Eq "Height:[[:space:]]+$1$"
}
# X11 can reuse a window ID on restart. Change a visible setting to prove the
# config was actually read again, and ensure a second dock was not created.
sed -i 's/^height = 28px$/height = 32px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 32
sed -i 's/^height = 32px$/height = 28px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 28

# Exercise wheel events on the actual modules with deterministic positions
# independent of the status text, fonts and battery on the test machine.
sed -i -e 's/^modules-left =.*/modules-left = audio brightness/' -e 's/^modules-right =.*/modules-right =/' -e 's/^height = 28px$/height = 29px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 29
printf '0.55\n' > "$tmp/sink"
sleep 0.2
xdotool mousemove 40 14 click 4
await_result grep -Fx 0.60 "$tmp/sink"
xdotool click 5
await_result grep -Fx 0.55 "$tmp/sink"
# The audio prefix, icon and padding take about 70 px in this minimal bar.
xdotool mousemove 100 14 click 4
await_result grep -Fx 65 "$tmp/backlight"
xdotool click 5
await_result grep -Fx 60 "$tmp/backlight"
xdotool click 1
find_brightness_popup() { xdotool search --onlyvisible --name '^Brilho$' >/dev/null 2>&1; }
await_result find_brightness_popup
xdotool key Home
await_result grep -Fx 1 "$tmp/backlight"
xdotool key Escape
await_result popup_closed

pocket_visible() {
  i3-msg -t get_tree | python -c '
import json, sys
def check(node, workspace=""):
    if node["type"] == "workspace":
        workspace = node["name"]
    if "darfinos-pocket" in node.get("marks", []):
        return workspace != "__i3_scratch"
    return any(check(child, workspace) for child in node["nodes"] + node["floating_nodes"])
sys.exit(check(json.load(sys.stdin)) != (sys.argv[1] == "yes"))
' "$1"
}
sh "$profile/session.sh" pocket
await_result pocket_visible yes
sh "$profile/session.sh" pocket
await_result pocket_visible no
sh "$profile/session.sh" pocket
await_result pocket_visible yes

dunst_ready() { [[ "$(dunstctl is-paused 2>/dev/null)" == false ]]; }
await_result dunst_ready
dunstify -a DarfinOS "DarfinOS" "Notificações prontas"
notification_visible() { [[ "$(dunstctl count displayed)" == 1 ]]; }
await_result notification_visible
dunstctl close-all
dunstctl history-pop
await_result notification_visible
dunstctl close-all
dunstctl set-paused true
[[ "$(dunstctl is-paused)" == true ]]
dunstctl set-paused false

# Shared notification center uses the same Dunst state as the bar and shortcuts.
source tests/integration_i3_notebook_notifications.sh

# Background apps remain accessible even when they have no i3 window.
source tests/integration_i3_notebook_tray.sh
echo 'i3 Notebook: X11 720p, Polybar geometry and toggling, cursor image, desktop menu and right-click pass-through, wallpaper, Rofi click, audio and backlight wheel, audio sliders, calendar, session, Fastfetch, XDG launchers, workspace keys, Alt+Tab, media dock, GTK3/GTK4 rendered accents, Qt5/Qt6, themed Dolphin and Thunar, contained Bluetooth popup, window dock, minimize/maximize, graphical preferences, scratchpad and Dunst verified.'
 >&2 || :
    fi
    if [[ -f "$tmp/x11-condition" ]]; then cat "$tmp/x11-condition" >&2; fi
    if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
      mkdir -p "$DARFINOS_PREVIEW_DIR"
      for log in i3.log xvfb.log polybar.log x11-condition bar-geometry cursor-probe.log; do
        [[ ! -f "$tmp/$log" ]] || cp "$tmp/$log" "$DARFINOS_PREVIEW_DIR/$log"
      done
    fi
    tail -n 80 "$tmp/i3.log" "$tmp/xvfb.log" "$tmp/polybar.log" "$tmp/dolphin.log" "$tmp"/gtk-*.log "$tmp"/qt-*.log >&2 || :
    if [[ -f "$tmp/widgets.hist" ]]; then sort -nr "$tmp/widgets.hist" | head -20 >&2 || :; fi
  fi
  [[ -z "$tray_steam_pid" ]] || kill "$tray_steam_pid" 2>/dev/null || :
  [[ -z "$tray_connect_pid" ]] || kill "$tray_connect_pid" 2>/dev/null || :
  [[ -z "$mpris_pid" ]] || kill "$mpris_pid" 2>/dev/null || :
  [[ -z "$status_pid" ]] || kill "$status_pid" 2>/dev/null || :
  [[ -z "$i3_pid" ]] || kill "$i3_pid" 2>/dev/null || :
  [[ -z "$x_pid" ]] || kill "$x_pid" 2>/dev/null || :
  wait || :
  rm -rf "$tmp"
}
trap cleanup EXIT
await_result() {
  for ((i = 0; i < 50; i++)); do
    if "$@"; then return 0; fi
    sleep 0.1
  done
  printf 'Timed out: %s\n' "$*" >&2
  return 1
}

python scripts/papirus_yellow.py
grep -Fx 'Theme=Papirus-Yellow' "$XDG_CONFIG_HOME/kdeglobals"
grep -Fx 'Theme=Papirus-Yellow' "$HOME/.trinity/share/config/kdeglobals"
python darfinos_control.py style i3-notebook --apply --all-files
profile="$XDG_CONFIG_HOME/darfinos/i3-notebook"
i3 -C -c "$XDG_CONFIG_HOME/i3/config"
rofi -no-config -rasi-validate "$profile/rofi.rasi"

Xvfb -displayfd 3 -screen 0 1280x720x24 -nolisten tcp 3>"$tmp/display" >"$tmp/xvfb.log" 2>&1 &
x_pid=$!
await_result test -s "$tmp/display"
export DISPLAY=":$(cat "$tmp/display")"
i3 -c "$XDG_CONFIG_HOME/i3/config" >"$tmp/i3.log" 2>&1 &
i3_pid=$!
wm_ready() { i3-msg -t get_workspaces >/dev/null 2>&1; }
await_result wm_ready
xrandr --current | grep -F '1280x720'
bar_mapped() { xdotool search --onlyvisible --name '^darfinos-notebook-bar$' >/dev/null 2>&1; }
bar_hidden() { ! bar_mapped; }
await_result bar_mapped
bar_window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')
bar_pid=$(xdotool getwindowpid "$bar_window")
xwininfo -id "$bar_window" > "$tmp/bar-geometry"
grep -Eq 'Absolute upper-left Y:[[:space:]]+0$' "$tmp/bar-geometry"
grep -Eq 'Width:[[:space:]]+1280$' "$tmp/bar-geometry"
grep -Eq 'Height:[[:space:]]+28$' "$tmp/bar-geometry"
xprop -id "$bar_window" _NET_WM_WINDOW_TYPE | grep -Fq _NET_WM_WINDOW_TYPE_DOCK
[[ "$(i3-msg -t get_bar_config notebook | python -c 'import json, sys; print(json.load(sys.stdin)["mode"])')" == invisible ]]
cursor_loaded() { xrdb -query | grep -q 'Xcursor.theme:.*Bibata-NotebookTest'; }
await_result cursor_loaded

# Test both GTK versions installed by the runner and the same Qt style
# through two different Qt ABIs. The tests share the real Notebook environment.
dump_xsettings | grep -F 'Net/ThemeName "DarfinOS-Notebook"'
dump_xsettings | grep -F 'Net/IconThemeName "Papirus-Yellow"'
dump_xsettings | grep -F 'Gtk/FontName "OpenMono 10"'
dump_xsettings | grep -F 'Gtk/ApplicationPreferDarkTheme 1'
dump_xsettings | grep -F 'Gtk/CursorThemeName "Bibata-NotebookTest"'
dump_xsettings | grep -F 'Gtk/CursorThemeSize 32'
sh "$profile/session.sh" themed sh -c '
  test "$XCURSOR_THEME" = Bibata-NotebookTest &&
  test "$XCURSOR_SIZE" = 32 &&
  case "$XCURSOR_PATH" in "$XDG_DATA_HOME/icons:"*) true ;; *) false ;; esac
'
for gtk in 3 4; do
  timeout 20 sh "$profile/session.sh" themed python - "$gtk" <<'GTK_THEME'
import gi
import sys
major = int(sys.argv[1])
gi.require_version("Gtk", f"{major}.0")
gi.require_version("Gdk", f"{major}.0")
from gi.repository import Gdk, Gtk
Gtk.init() if major == 4 else Gtk.init([])
window = Gtk.Window()
assert Gtk.Settings.get_default().get_property("gtk-theme-name") == "DarfinOS-Notebook"
settings = Gtk.Settings.get_default()
assert settings.get_property("gtk-icon-theme-name") == "Papirus-Yellow"
assert settings.get_property("gtk-font-name") == "OpenMono 10", settings.get_property("gtk-font-name")
assert settings.get_property("gtk-cursor-theme-name") == "Bibata-NotebookTest"
assert settings.get_property("gtk-cursor-theme-size") == 32
font = window.get_pango_context().get_font_description()
assert font.get_family() == "OpenMono", font.to_string()
if major == 4:
    icons = Gtk.IconTheme.get_for_display(Gdk.Display.get_default())
    path = icons.lookup_icon("folder", None, 48, 1, Gtk.TextDirection.NONE,
                             Gtk.IconLookupFlags(0)).get_file().get_path()
else:
    icons = Gtk.IconTheme.get_default()
    path = icons.lookup_icon("folder", 48, Gtk.IconLookupFlags(0)).get_filename()
from pathlib import Path
assert Path(path).resolve().name == "folder-yellow.svg", path
if major == 3:
    valid, color = window.get_style_context().lookup_color("theme_selected_bg_color")
    assert valid and tuple(round(component * 255) for component in (color.red, color.green, color.blue)) == (255, 203, 46)
window.destroy()
GTK_THEME
done
for qt in 5 6; do
  timeout 20 sh "$profile/session.sh" themed python - "$qt" <<'QT_THEME'
import importlib
import sys
qt = importlib.import_module(f"PyQt{sys.argv[1]}.QtWidgets")
gui = importlib.import_module(f"PyQt{sys.argv[1]}.QtGui")
app = qt.QApplication(["notebook-theme-probe"])
window = qt.QWidget()
assert app.font().family() == "OpenMono", app.font().toString()
assert app.font().pointSize() == 10, app.font().toString()
assert gui.QIcon.themeName() == "Papirus-Yellow", gui.QIcon.themeName()
assert not gui.QIcon.fromTheme("folder").isNull()
assert app.style().objectName().lower() == "kvantum", app.style().objectName()
palette = app.palette()
assert palette.highlight().color().name() == "#ffcb2e", palette.highlight().color().name()
assert palette.window().color().name() == "#20242b", palette.window().color().name()
QT_THEME
done

# Compare the cursor's actual XFixes pixels in every toolkit, including libadwaita.
xdotool mousemove 640 716
toolkit_cursor=$(python tests/i3_notebook_mouse_fixture.py cursor)
toolkit_cursor_matches() {
  local cursor_x cursor_y actual
  read -r cursor_x cursor_y < <(xwininfo -id "$1" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {print x+w-12, y+h-12}')
  xdotool mousemove "$cursor_x" "$cursor_y"
  actual=$(python tests/i3_notebook_mouse_fixture.py cursor)
  [[ "$actual" == "$toolkit_cursor" ]] || {
    printf 'Cursor em %s: %s (esperado %s)\n' "$2" "$actual" "$toolkit_cursor" >&2
    return 1
  }
}

# Use the actual preview-like widgets, not only a symbolic named color.
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then mkdir -p "$DARFINOS_PREVIEW_DIR"; fi
for gtk in 3 4 adw; do
  sh "$profile/session.sh" themed python tests/i3_notebook_theme_fixture.py "$gtk" >"$tmp/gtk-$gtk.log" 2>&1 &
  status_pid=$!
  gtk_title="Notebook GTK$gtk swatches"
  if [[ "$gtk" == adw ]]; then gtk_title="Notebook Adw swatches"; fi
  gtk_visible() { xdotool search --onlyvisible --name "^$gtk_title$" >/dev/null 2>&1; }
  await_result gtk_visible
  gtk_window=$(xdotool search --onlyvisible --name "^$gtk_title$")
  gold_visible() {
    magick import -window "$1" -depth 8 -format %c histogram:info:- >"$tmp/widgets.hist"
    python tests/i3_notebook_color_fixture.py "$tmp/widgets.hist" "$2" 100
  }
  await_result gold_visible "$gtk_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$gtk_window" "$gtk_title"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$gtk_window" "$DARFINOS_PREVIEW_DIR/gtk-$gtk-gold.png"
  fi
  if grep -F 'Theme parsing error' "$tmp/gtk-$gtk.log"; then exit 1; fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Qt uses the real selection/progress/slider drawing, font and folder icon too.
for qt in 5 6; do
  sh "$profile/session.sh" themed python tests/i3_notebook_qt_fixture.py "$qt" >"$tmp/qt-$qt.log" 2>&1 &
  status_pid=$!
  qt_visible() { xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$" >/dev/null 2>&1; }
  await_result qt_visible
  qt_window=$(xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$")
  await_result gold_visible "$qt_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$qt_window" "Qt$qt"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$qt_window" "$DARFINOS_PREVIEW_DIR/qt-$qt-gold.png"
  fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Reproduce the inherited blue KDE palette without changing it on disk.
cat >"$XDG_CONFIG_HOME/kdeglobals" <<'KDE_BLUE'
[Colors:Selection]
BackgroundNormal=23,99,190
[Colors:View]
BackgroundNormal=31,45,72
KDE_BLUE
cat >"$XDG_CONFIG_HOME/dolphinrc" <<'DOLPHIN_BLUE'
[UiSettings]
ColorScheme=BreezeDark
DOLPHIN_BLUE
[[ "$(sh "$profile/session.sh" themed kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 255,203,46 ]]
touch "$HOME/selected-item.txt"
sh "$profile/session.sh" dolphin --select "$HOME/selected-item.txt" >"$tmp/dolphin.log" 2>&1 &
status_pid=$!
dolphin_visible() { xdotool search --onlyvisible --class '^dolphin$' >/dev/null 2>&1; }
await_result dolphin_visible
dolphin_window=$(xdotool search --onlyvisible --class '^dolphin$' | head -1)
await_result gold_visible "$dolphin_window" 160
[[ "$(kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 23,99,190 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window "$dolphin_window" "$DARFINOS_PREVIEW_DIR/dolphin-gold.png"
fi
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Default wallpaper is applied at login, before any user image is selected.
wallpaper_loaded() { xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'; }
await_result wallpaper_loaded
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  mkdir -p "$DARFINOS_PREVIEW_DIR"
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-720p.png"
fi

# Check the actual Polybar payload, including loaded i3, fonts and launchers.
status_ready() {
  grep -Fq 'session.sh" shortcuts' "$tmp/polybar.log" && grep -Fq 'Área de trab' "$tmp/polybar.log" &&
    grep -Fq '󰕾 55%' "$tmp/polybar.log" && grep -Fq '󰍬 35%' "$tmp/polybar.log"
}
polybar -l info -s -c "$profile/polybar.ini" notebook >"$tmp/polybar.log" 2>&1 &
status_pid=$!
await_result status_ready
for action in apps window-list shortcuts wallpaper; do
  grep -Fq "session.sh\" $action:" "$tmp/polybar.log"
done
for font in 'OpenMono Nerd' PowerlineSymbols; do
  grep -F "Loaded font" "$tmp/i3.log" | grep -Fq "$font"
done
if grep -Eq 'Ignoring unmatched character|Unrecognized tag|Unclosed action' "$tmp/i3.log"; then
  cat "$tmp/i3.log" >&2
  exit 1
fi
! grep -Fq 'media play-pause' "$tmp/polybar.log"
printf 'Playing' > "$tmp/player-state"
python tests/i3_notebook_mpris_fixture.py "$tmp/player-state" "$tmp/media-event" &
mpris_pid=$!
media_playing() { grep -Fq 'media play-pause darfinos.test:} 󰏤' "$tmp/polybar.log"; }
await_result media_playing
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/media-720p.png"
fi
sh "$profile/session.sh" media next darfinos.test
[[ "$(cat "$tmp/media-event")" == Next ]]
sh "$profile/session.sh" media previous darfinos.test
[[ "$(cat "$tmp/media-event")" == Previous ]]
sh "$profile/session.sh" media play-pause darfinos.test
media_paused() { grep -Fq 'media play-pause darfinos.test:} 󰐊' "$tmp/polybar.log"; }
await_result media_paused
[[ "$(cat "$tmp/media-event")" == PlayPause ]]
kill "$mpris_pid"
wait "$mpris_pid" || :
mpris_pid=
media_hidden() {
  local line
  line=$(grep -F '%{l}' "$tmp/polybar.log" | tail -1)
  [[ -n "$line" && "$line" != *'media play-pause'* ]]
}
await_result media_hidden
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Click the Apps label, then close the actual Rofi launcher.
xdotool mousemove 35 14 click 1
rofi_visible() { xdotool search --onlyvisible --class rofi >/dev/null 2>&1; }
await_result rofi_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/rofi-720p.png"
fi
xdotool key Escape
rofi_closed() { ! rofi_visible; }
await_result rofi_closed

popup_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$' >/dev/null 2>&1; }
popup_closed() { ! popup_visible; }
popup_y() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | grep -Eq 'Absolute upper-left Y:[[:space:]]+2[89]$'
}
# A root click opens the desktop menu, with no clipping at the bottom right.
xdotool mousemove 1276 715 click 3
await_result popup_visible
context_menu_position() {
  local window
  window=$(xdotool search --onlyvisible --name '^Área de trabalho$' | tail -1) || return 1
  [[ -n "$window" ]] && xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x > 750 && y > 280 && w > 50 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result context_menu_position
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-menu-720p.png"
fi
xdotool key Escape
await_result popup_closed

# Prove the right-click pass-through with an independent X11 application.
python tests/i3_notebook_mouse_fixture.py "$tmp/app-right-click" &
status_pid=$!
find_test_app() {
  test_app=$(xdotool search --onlyvisible --name '^DarfinOS mouse fixture$' | tail -1)
  [[ -n "$test_app" ]]
}
await_result find_test_app
xdotool mousemove --window "$test_app" 55 60 click 3
await_result test -f "$tmp/app-right-click"
popup_closed
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Compare the real X11 cursor pixels on the root, on the bar and in GTK.
cursor_stamp() { python tests/i3_notebook_mouse_fixture.py cursor; }
xdotool mousemove --sync 450 360
root_cursor=$(cursor_stamp)
printf 'Cursor na área de trabalho: %s\n' "$root_cursor"
check_cursor() {
  local actual
  actual=$(cursor_stamp) || return 1
  [[ "$actual" == "$root_cursor" ]] || { printf 'Cursor em %s: %s\n' "$1" "$actual" >&2; return 1; }
}
xdotool mousemove --sync 35 14
await_result check_cursor barra

xdotool key super+F3
await_result popup_visible
await_result popup_y
audio_window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')
xdotool mousemove --sync --window "$audio_window" 35 25
await_result check_cursor popup
# The first available slider gets keyboard focus after the audio backend responds.
# End moves it to 100%; tab to the mic and use Home to verify independence.
audio_output_changed() {
  xdotool key End
  [[ "$(cat "$tmp/sink")" == 1.00 ]]
}
await_result audio_output_changed
[[ "$(cat "$tmp/source")" == 0.35 ]]
xdotool key Tab Tab Home
audio_input_changed() { [[ "$(cat "$tmp/source")" == 0.00 ]]; }
await_result audio_input_changed
[[ "$(cat "$tmp/sink")" == 1.00 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/audio-720p.png"
fi
xdotool key Escape
await_result popup_closed
xdotool key super+F5
await_result popup_visible
calendar_title() { [[ "$(xdotool getwindowname "$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')")" == Calendário ]]; }
await_result calendar_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/calendar-720p.png"
fi
xdotool key Escape
await_result popup_closed
# The power icon is the last module on the right.
xdotool mousemove 1266 14 click 1
await_result popup_visible
session_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Sessão ]]
}
await_result session_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/session-720p.png"
fi
# Navigate from Fechar to Desligar. Cancel first, then explicitly confirm.
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Escape
await_result popup_closed
xdotool key super+F6
await_result session_title
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Shift+Tab Return
await_result test -s "$tmp/power-event"
[[ "$(cat "$tmp/power-event")" == poweroff ]]
await_result popup_closed
# Verify the real Bluetooth module is clickable even with its service disabled.
# No backlight in Xvfb, so bronze on the bar uniquely identifies Bluetooth.
find_bluetooth() {
  bluetooth_x=$(magick import -window root -crop 1280x1+0+3 -depth 8 txt:- |
    awk 'toupper($0) ~ /#BC9859/ {split($1, p, ","); total+=p[1]; count++} END {if (count) print int(total/count); else exit 1}')
}
await_result find_bluetooth
xdotool mousemove "$bluetooth_x" 14 click 1
bluetooth_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Bluetooth ]]
}
await_result bluetooth_title
bluetooth_contained() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x >= 0 && y >= 28 && w > 0 && w <= 370 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result bluetooth_contained
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/bluetooth-off-720p.png"
fi
xdotool key Tab Return
await_result test -f "$tmp/bt-enabled"
await_result bluetooth_contained
xdotool key Escape
await_result popup_closed

fastfetch_output=$(sh "$profile/session.sh" fastfetch --pipe)
[[ "$fastfetch_output" == *Fastfetch* && "$fastfetch_output" == *SYSTEM* ]]
[[ -s "$profile/logo.png" && -s "$XDG_CONFIG_HOME/fastfetch/logo.png" ]]
xdotool key super+F4
fastfetch_visible() { xdotool search --onlyvisible --name '^DarfinOS · Fastfetch$' >/dev/null 2>&1; }
await_result fastfetch_visible
xdotool key super+q
fastfetch_closed() { ! fastfetch_visible; }
await_result fastfetch_closed

# Exercise the real XDG/GTK launch path with two disposable desktop entries.
mkdir -p "$XDG_DATA_HOME/applications"
cat > "$XDG_CONFIG_HOME/mimeapps.list" <<'MIME'
[Default Applications]
x-scheme-handler/http=darfinos-test-browser.desktop;
x-scheme-handler/https=darfinos-test-browser.desktop;
inode/directory=darfinos-test-files.desktop;
MIME
cat > "$XDG_DATA_HOME/applications/darfinos-test-browser.desktop" <<'BROWSER_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test Browser
Exec=touch browser-started
Path=/
NoDisplay=true
MimeType=x-scheme-handler/http;x-scheme-handler/https;
BROWSER_APP
cat > "$XDG_DATA_HOME/applications/darfinos-test-files.desktop" <<'FILES_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test File Manager
Exec=touch files-started
Path=/
NoDisplay=true
MimeType=inode/directory;
FILES_APP
sed -i "s|^Path=/$|Path=$HOME|" "$XDG_DATA_HOME"/applications/*.desktop
xdotool key super+b
await_result test -f "$HOME/browser-started"
sh "$profile/session.sh" files
await_result test -f "$HOME/files-started"
xdotool key super+e
thunar_visible() { xdotool search --onlyvisible --class '^Thunar$' >/dev/null 2>&1; }
await_result thunar_visible
thunar_window=$(xdotool search --onlyvisible --class '^Thunar$' | head -1)
thunar_pid=$(xdotool getwindowpid "$thunar_window")
tr '\0' '\n' <"/proc/$thunar_pid/environ" | grep -Fx 'GTK_THEME=DarfinOS-Notebook'
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/files-720p.png"
fi
i3-msg '[class="^Thunar$"] kill' >/dev/null
bar_mapped

terminal_visible() { xdotool search --onlyvisible --class '^XTerm$' >/dev/null 2>&1; }
xdotool key super+Return
await_result terminal_visible
xdotool key super+shift+0
xdotool key super+0
workspace_focused() {
  i3-msg -t get_workspaces | python -c 'import json, sys; assert any(w["focused"] and w["num"] == int(sys.argv[1]) for w in json.load(sys.stdin))' "$1" 2>/dev/null
}
await_result workspace_focused 10
await_result terminal_visible
xdotool key super+ctrl+Tab
await_result workspace_focused 1
xdotool key super+ctrl+Tab
await_result workspace_focused 10
xdotool key super+shift+q
xdotool key super+1
await_result workspace_focused 1

# Verify task actions and Alt+Tab using separate, ordinary i3 windows.
xterm -T 'Teste A' -name task-a -e sleep 50 &
xterm -T 'Teste B' -name task-b -e sleep 50 &
focused_title() { [[ "$(xdotool getactivewindow getwindowname)" == "$1" ]]; }
task_state() {
  python - "$profile" "$@" <<'STATE'
import sys
sys.path.insert(0, sys.argv[1])
from windows import snapshot
title, key, value = sys.argv[2:]
assert any(w.title == title and bool(getattr(w, key)) == (value == "yes") for w in snapshot())
STATE
}
await_result task_state 'Teste A' hidden no
await_result task_state 'Teste B' hidden no
i3-msg '[instance="^task-a$"] focus' >/dev/null
await_result focused_title 'Teste A'
xdotool keydown Alt_L key Tab
switcher_visible() { xdotool search --onlyvisible --class '^DarfinOSAltTab$' >/dev/null 2>&1; }
await_result switcher_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/alt-tab-720p.png"
fi
xdotool keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab
await_result switcher_visible
xdotool key Escape keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab key Shift+Tab keyup Alt_L
await_result focused_title 'Teste B'
xdotool key super+m
await_result task_state 'Teste B' hidden yes
await_result focused_title 'Teste A'
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating no
await_result focused_title 'Teste B'
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized yes
await_result task_state 'Teste B' floating yes
bar_mapped
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized no
await_result task_state 'Teste B' floating no
xdotool key super+shift+space
await_result task_state 'Teste B' floating yes
xdotool key super+m
await_result task_state 'Teste B' hidden yes
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating yes

# The streamed module exposes only IDs, no titles or shell code from apps.
task_dock_ready() {
  grep -Fq 'session.sh" window-focus ' "$tmp/tasks.log" &&
    grep -Fq 'session.sh" window-list-minimized:' "$tmp/tasks.log"
}
sh "$profile/session.sh" window-dock > "$tmp/tasks.log" &
status_pid=$!
xdotool key super+m
await_result task_dock_ready
i3-msg '[instance="^task-(a|b)$"] kill' >/dev/null
kill "$status_pid"
wait "$status_pid" || :
status_pid=

xdotool key super+F7
settings_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookSettings$' >/dev/null 2>&1; }
await_result settings_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/settings-720p.png"
fi
xdotool key Escape
python - "$profile" <<'PREFERENCES'
import sys
sys.path.insert(0, sys.argv[1])
from settings import DEFAULTS, OVERRIDES, render, write_preferences
data = render(dict(DEFAULTS, inner=12, mouse=False))
write_preferences(data)
assert OVERRIDES.read_text() == data
PREFERENCES
i3 -C -c "$XDG_CONFIG_HOME/i3/config"

# Toggle via the configured keybinding, and verify that a hidden bar can return.
xdotool key super+shift+b
await_result bar_hidden
xdotool key super+shift+b
await_result bar_mapped
[[ "$(xdotool getwindowpid "$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')")" == "$bar_pid" ]]

python - "$profile" <<'WALLPAPER'
import base64
import json
from pathlib import Path
import sys
profile = Path(sys.argv[1])
image = profile / "test wallpaper.png"
image.write_bytes(base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jXioAAAAASUVORK5CYII="))
(profile / "desktop.json").write_text(json.dumps({"wallpaper": str(image)}))
WALLPAPER
python "$profile/desktop.py" desktop-start
xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'

bar_has_height() {
  local window
  window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$') || return 1
  [[ "$window" != *$'\n'* ]] && xwininfo -id "$window" 2>/dev/null | grep -Eq "Height:[[:space:]]+$1$"
}
# X11 can reuse a window ID on restart. Change a visible setting to prove the
# config was actually read again, and ensure a second dock was not created.
sed -i 's/^height = 28px$/height = 32px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 32
sed -i 's/^height = 32px$/height = 28px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 28

# Exercise wheel events on the actual modules with deterministic positions
# independent of the status text, fonts and battery on the test machine.
sed -i -e 's/^modules-left =.*/modules-left = audio brightness/' -e 's/^modules-right =.*/modules-right =/' -e 's/^height = 28px$/height = 29px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 29
printf '0.55\n' > "$tmp/sink"
sleep 0.2
xdotool mousemove 40 14 click 4
await_result grep -Fx 0.60 "$tmp/sink"
xdotool click 5
await_result grep -Fx 0.55 "$tmp/sink"
# The audio prefix, icon and padding take about 70 px in this minimal bar.
xdotool mousemove 100 14 click 4
await_result grep -Fx 65 "$tmp/backlight"
xdotool click 5
await_result grep -Fx 60 "$tmp/backlight"
xdotool click 1
find_brightness_popup() { xdotool search --onlyvisible --name '^Brilho$' >/dev/null 2>&1; }
await_result find_brightness_popup
xdotool key Home
await_result grep -Fx 1 "$tmp/backlight"
xdotool key Escape
await_result popup_closed

pocket_visible() {
  i3-msg -t get_tree | python -c '
import json, sys
def check(node, workspace=""):
    if node["type"] == "workspace":
        workspace = node["name"]
    if "darfinos-pocket" in node.get("marks", []):
        return workspace != "__i3_scratch"
    return any(check(child, workspace) for child in node["nodes"] + node["floating_nodes"])
sys.exit(check(json.load(sys.stdin)) != (sys.argv[1] == "yes"))
' "$1"
}
sh "$profile/session.sh" pocket
await_result pocket_visible yes
sh "$profile/session.sh" pocket
await_result pocket_visible no
sh "$profile/session.sh" pocket
await_result pocket_visible yes

dunst_ready() { [[ "$(dunstctl is-paused 2>/dev/null)" == false ]]; }
await_result dunst_ready
dunstify -a DarfinOS "DarfinOS" "Notificações prontas"
notification_visible() { [[ "$(dunstctl count displayed)" == 1 ]]; }
await_result notification_visible
dunstctl close-all
dunstctl history-pop
await_result notification_visible
dunstctl close-all
dunstctl set-paused true
[[ "$(dunstctl is-paused)" == true ]]
dunstctl set-paused false

# Shared notification center uses the same Dunst state as the bar and shortcuts.
source tests/integration_i3_notebook_notifications.sh

# Background apps remain accessible even when they have no i3 window.
source tests/integration_i3_notebook_tray.sh
echo 'i3 Notebook: X11 720p, Polybar geometry and toggling, cursor image, desktop menu and right-click pass-through, wallpaper, Rofi click, audio and backlight wheel, audio sliders, calendar, session, Fastfetch, XDG launchers, workspace keys, Alt+Tab, media dock, GTK3/GTK4 rendered accents, Qt5/Qt6, themed Dolphin and Thunar, contained Bluetooth popup, window dock, minimize/maximize, graphical preferences, scratchpad and Dunst verified.'
 >/dev/null 2>&1; }
bar_hidden() { ! bar_mapped; }
await_result bar_mapped
bar_window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')
bar_pid=$(xdotool getwindowpid "$bar_window")
xwininfo -id "$bar_window" > "$tmp/bar-geometry"
grep -Eq 'Absolute upper-left Y:[[:space:]]+0$' "$tmp/bar-geometry"
grep -Eq 'Width:[[:space:]]+1280$' "$tmp/bar-geometry"
grep -Eq 'Height:[[:space:]]+28$' "$tmp/bar-geometry"
xprop -id "$bar_window" _NET_WM_WINDOW_TYPE | grep -Fq _NET_WM_WINDOW_TYPE_DOCK
[[ "$(i3-msg -t get_bar_config notebook | python -c 'import json, sys; print(json.load(sys.stdin)["mode"])')" == invisible ]]
cursor_loaded() { xrdb -query | grep -q 'Xcursor.theme:.*Bibata-NotebookTest'; }
await_result cursor_loaded

# Test both GTK versions installed by the runner and the same Qt style
# through two different Qt ABIs. The tests share the real Notebook environment.
dump_xsettings | grep -F 'Net/ThemeName "DarfinOS-Notebook"'
dump_xsettings | grep -F 'Net/IconThemeName "Papirus-Yellow"'
dump_xsettings | grep -F 'Gtk/FontName "OpenMono 10"'
dump_xsettings | grep -F 'Gtk/ApplicationPreferDarkTheme 1'
dump_xsettings | grep -F 'Gtk/CursorThemeName "Bibata-NotebookTest"'
dump_xsettings | grep -F 'Gtk/CursorThemeSize 32'
sh "$profile/session.sh" themed sh -c '
  test "$XCURSOR_THEME" = Bibata-NotebookTest &&
  test "$XCURSOR_SIZE" = 32 &&
  case "$XCURSOR_PATH" in "$XDG_DATA_HOME/icons:"*) true ;; *) false ;; esac
'
for gtk in 3 4; do
  timeout 20 sh "$profile/session.sh" themed python - "$gtk" <<'GTK_THEME'
import gi
import sys
major = int(sys.argv[1])
gi.require_version("Gtk", f"{major}.0")
gi.require_version("Gdk", f"{major}.0")
from gi.repository import Gdk, Gtk
Gtk.init() if major == 4 else Gtk.init([])
window = Gtk.Window()
assert Gtk.Settings.get_default().get_property("gtk-theme-name") == "DarfinOS-Notebook"
settings = Gtk.Settings.get_default()
assert settings.get_property("gtk-icon-theme-name") == "Papirus-Yellow"
assert settings.get_property("gtk-font-name") == "OpenMono 10", settings.get_property("gtk-font-name")
assert settings.get_property("gtk-cursor-theme-name") == "Bibata-NotebookTest"
assert settings.get_property("gtk-cursor-theme-size") == 32
font = window.get_pango_context().get_font_description()
assert font.get_family() == "OpenMono", font.to_string()
if major == 4:
    icons = Gtk.IconTheme.get_for_display(Gdk.Display.get_default())
    path = icons.lookup_icon("folder", None, 48, 1, Gtk.TextDirection.NONE,
                             Gtk.IconLookupFlags(0)).get_file().get_path()
else:
    icons = Gtk.IconTheme.get_default()
    path = icons.lookup_icon("folder", 48, Gtk.IconLookupFlags(0)).get_filename()
from pathlib import Path
assert Path(path).resolve().name == "folder-yellow.svg", path
if major == 3:
    valid, color = window.get_style_context().lookup_color("theme_selected_bg_color")
    assert valid and tuple(round(component * 255) for component in (color.red, color.green, color.blue)) == (255, 203, 46)
window.destroy()
GTK_THEME
done
for qt in 5 6; do
  timeout 20 sh "$profile/session.sh" themed python - "$qt" <<'QT_THEME'
import importlib
import sys
qt = importlib.import_module(f"PyQt{sys.argv[1]}.QtWidgets")
gui = importlib.import_module(f"PyQt{sys.argv[1]}.QtGui")
app = qt.QApplication(["notebook-theme-probe"])
window = qt.QWidget()
assert app.font().family() == "OpenMono", app.font().toString()
assert app.font().pointSize() == 10, app.font().toString()
assert gui.QIcon.themeName() == "Papirus-Yellow", gui.QIcon.themeName()
assert not gui.QIcon.fromTheme("folder").isNull()
assert app.style().objectName().lower() == "kvantum", app.style().objectName()
palette = app.palette()
assert palette.highlight().color().name() == "#ffcb2e", palette.highlight().color().name()
assert palette.window().color().name() == "#20242b", palette.window().color().name()
QT_THEME
done

# Compare the cursor's actual XFixes pixels in every toolkit, including libadwaita.
xdotool mousemove 640 716
toolkit_cursor=$(python tests/i3_notebook_mouse_fixture.py cursor)
toolkit_cursor_matches() {
  local cursor_x cursor_y actual
  read -r cursor_x cursor_y < <(xwininfo -id "$1" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {print x+w-12, y+h-12}')
  xdotool mousemove "$cursor_x" "$cursor_y"
  actual=$(python tests/i3_notebook_mouse_fixture.py cursor)
  [[ "$actual" == "$toolkit_cursor" ]] || {
    printf 'Cursor em %s: %s (esperado %s)\n' "$2" "$actual" "$toolkit_cursor" >&2
    return 1
  }
}

# Use the actual preview-like widgets, not only a symbolic named color.
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then mkdir -p "$DARFINOS_PREVIEW_DIR"; fi
for gtk in 3 4 adw; do
  sh "$profile/session.sh" themed python tests/i3_notebook_theme_fixture.py "$gtk" >"$tmp/gtk-$gtk.log" 2>&1 &
  status_pid=$!
  gtk_title="Notebook GTK$gtk swatches"
  if [[ "$gtk" == adw ]]; then gtk_title="Notebook Adw swatches"; fi
  gtk_visible() { xdotool search --onlyvisible --name "^$gtk_title$" >/dev/null 2>&1; }
  await_result gtk_visible
  gtk_window=$(xdotool search --onlyvisible --name "^$gtk_title$")
  gold_visible() {
    magick import -window "$1" -depth 8 -format %c histogram:info:- >"$tmp/widgets.hist"
    python tests/i3_notebook_color_fixture.py "$tmp/widgets.hist" "$2" 100
  }
  await_result gold_visible "$gtk_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$gtk_window" "$gtk_title"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$gtk_window" "$DARFINOS_PREVIEW_DIR/gtk-$gtk-gold.png"
  fi
  if grep -F 'Theme parsing error' "$tmp/gtk-$gtk.log"; then exit 1; fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Qt uses the real selection/progress/slider drawing, font and folder icon too.
for qt in 5 6; do
  sh "$profile/session.sh" themed python tests/i3_notebook_qt_fixture.py "$qt" >"$tmp/qt-$qt.log" 2>&1 &
  status_pid=$!
  qt_visible() { xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$" >/dev/null 2>&1; }
  await_result qt_visible
  qt_window=$(xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$")
  await_result gold_visible "$qt_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$qt_window" "Qt$qt"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$qt_window" "$DARFINOS_PREVIEW_DIR/qt-$qt-gold.png"
  fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Reproduce the inherited blue KDE palette without changing it on disk.
cat >"$XDG_CONFIG_HOME/kdeglobals" <<'KDE_BLUE'
[Colors:Selection]
BackgroundNormal=23,99,190
[Colors:View]
BackgroundNormal=31,45,72
KDE_BLUE
cat >"$XDG_CONFIG_HOME/dolphinrc" <<'DOLPHIN_BLUE'
[UiSettings]
ColorScheme=BreezeDark
DOLPHIN_BLUE
[[ "$(sh "$profile/session.sh" themed kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 255,203,46 ]]
touch "$HOME/selected-item.txt"
sh "$profile/session.sh" dolphin --select "$HOME/selected-item.txt" >"$tmp/dolphin.log" 2>&1 &
status_pid=$!
dolphin_visible() { xdotool search --onlyvisible --class '^dolphin$' >/dev/null 2>&1; }
await_result dolphin_visible
dolphin_window=$(xdotool search --onlyvisible --class '^dolphin$' | head -1)
await_result gold_visible "$dolphin_window" 160
[[ "$(kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 23,99,190 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window "$dolphin_window" "$DARFINOS_PREVIEW_DIR/dolphin-gold.png"
fi
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Default wallpaper is applied at login, before any user image is selected.
wallpaper_loaded() { xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'; }
await_result wallpaper_loaded
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  mkdir -p "$DARFINOS_PREVIEW_DIR"
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-720p.png"
fi

# Check the actual Polybar payload, including loaded i3, fonts and launchers.
status_ready() {
  grep -Fq 'session.sh" shortcuts' "$tmp/polybar.log" && grep -Fq 'Área de trab' "$tmp/polybar.log" &&
    grep -Fq '󰕾 55%' "$tmp/polybar.log" && grep -Fq '󰍬 35%' "$tmp/polybar.log"
}
polybar -l info -s -c "$profile/polybar.ini" notebook >"$tmp/polybar.log" 2>&1 &
status_pid=$!
await_result status_ready
for action in apps window-list shortcuts wallpaper; do
  grep -Fq "session.sh\" $action:" "$tmp/polybar.log"
done
for font in 'OpenMono Nerd' PowerlineSymbols; do
  grep -F "Loaded font" "$tmp/i3.log" | grep -Fq "$font"
done
if grep -Eq 'Ignoring unmatched character|Unrecognized tag|Unclosed action' "$tmp/i3.log"; then
  cat "$tmp/i3.log" >&2
  exit 1
fi
! grep -Fq 'media play-pause' "$tmp/polybar.log"
printf 'Playing' > "$tmp/player-state"
python tests/i3_notebook_mpris_fixture.py "$tmp/player-state" "$tmp/media-event" &
mpris_pid=$!
media_playing() { grep -Fq 'media play-pause darfinos.test:} 󰏤' "$tmp/polybar.log"; }
await_result media_playing
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/media-720p.png"
fi
sh "$profile/session.sh" media next darfinos.test
[[ "$(cat "$tmp/media-event")" == Next ]]
sh "$profile/session.sh" media previous darfinos.test
[[ "$(cat "$tmp/media-event")" == Previous ]]
sh "$profile/session.sh" media play-pause darfinos.test
media_paused() { grep -Fq 'media play-pause darfinos.test:} 󰐊' "$tmp/polybar.log"; }
await_result media_paused
[[ "$(cat "$tmp/media-event")" == PlayPause ]]
kill "$mpris_pid"
wait "$mpris_pid" || :
mpris_pid=
media_hidden() {
  local line
  line=$(grep -F '%{l}' "$tmp/polybar.log" | tail -1)
  [[ -n "$line" && "$line" != *'media play-pause'* ]]
}
await_result media_hidden
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Click the Apps label, then close the actual Rofi launcher.
xdotool mousemove 35 14 click 1
rofi_visible() { xdotool search --onlyvisible --class rofi >/dev/null 2>&1; }
await_result rofi_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/rofi-720p.png"
fi
xdotool key Escape
rofi_closed() { ! rofi_visible; }
await_result rofi_closed

popup_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$' >/dev/null 2>&1; }
popup_closed() { ! popup_visible; }
popup_y() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | grep -Eq 'Absolute upper-left Y:[[:space:]]+2[89]$'
}
# A root click opens the desktop menu, with no clipping at the bottom right.
xdotool mousemove 1276 715 click 3
await_result popup_visible
context_menu_position() {
  local window
  window=$(xdotool search --onlyvisible --name '^Área de trabalho$' | tail -1) || return 1
  [[ -n "$window" ]] && xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x > 750 && y > 280 && w > 50 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result context_menu_position
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-menu-720p.png"
fi
xdotool key Escape
await_result popup_closed

# Prove the right-click pass-through with an independent X11 application.
python tests/i3_notebook_mouse_fixture.py "$tmp/app-right-click" &
status_pid=$!
find_test_app() {
  test_app=$(xdotool search --onlyvisible --name '^DarfinOS mouse fixture$' | tail -1)
  [[ -n "$test_app" ]]
}
await_result find_test_app
xdotool mousemove --window "$test_app" 55 60 click 3
await_result test -f "$tmp/app-right-click"
popup_closed
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Compare the real X11 cursor pixels on the root, on the bar and in GTK.
cursor_stamp() { python tests/i3_notebook_mouse_fixture.py cursor; }
xdotool mousemove --sync 450 360
root_cursor=$(cursor_stamp)
printf 'Cursor na área de trabalho: %s\n' "$root_cursor"
check_cursor() {
  local actual
  actual=$(cursor_stamp) || return 1
  [[ "$actual" == "$root_cursor" ]] || { printf 'Cursor em %s: %s\n' "$1" "$actual" >&2; return 1; }
}
xdotool mousemove --sync 35 14
await_result check_cursor barra

xdotool key super+F3
await_result popup_visible
await_result popup_y
audio_window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')
xdotool mousemove --sync --window "$audio_window" 35 25
await_result check_cursor popup
# The first available slider gets keyboard focus after the audio backend responds.
# End moves it to 100%; tab to the mic and use Home to verify independence.
audio_output_changed() {
  xdotool key End
  [[ "$(cat "$tmp/sink")" == 1.00 ]]
}
await_result audio_output_changed
[[ "$(cat "$tmp/source")" == 0.35 ]]
xdotool key Tab Tab Home
audio_input_changed() { [[ "$(cat "$tmp/source")" == 0.00 ]]; }
await_result audio_input_changed
[[ "$(cat "$tmp/sink")" == 1.00 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/audio-720p.png"
fi
xdotool key Escape
await_result popup_closed
xdotool key super+F5
await_result popup_visible
calendar_title() { [[ "$(xdotool getwindowname "$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')")" == Calendário ]]; }
await_result calendar_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/calendar-720p.png"
fi
xdotool key Escape
await_result popup_closed
# The power icon is the last module on the right.
xdotool mousemove 1266 14 click 1
await_result popup_visible
session_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Sessão ]]
}
await_result session_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/session-720p.png"
fi
# Navigate from Fechar to Desligar. Cancel first, then explicitly confirm.
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Escape
await_result popup_closed
xdotool key super+F6
await_result session_title
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Shift+Tab Return
await_result test -s "$tmp/power-event"
[[ "$(cat "$tmp/power-event")" == poweroff ]]
await_result popup_closed
# Verify the real Bluetooth module is clickable even with its service disabled.
# No backlight in Xvfb, so bronze on the bar uniquely identifies Bluetooth.
find_bluetooth() {
  bluetooth_x=$(magick import -window root -crop 1280x1+0+3 -depth 8 txt:- |
    awk 'toupper($0) ~ /#BC9859/ {split($1, p, ","); total+=p[1]; count++} END {if (count) print int(total/count); else exit 1}')
}
await_result find_bluetooth
xdotool mousemove "$bluetooth_x" 14 click 1
bluetooth_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Bluetooth ]]
}
await_result bluetooth_title
bluetooth_contained() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x >= 0 && y >= 28 && w > 0 && w <= 370 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result bluetooth_contained
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/bluetooth-off-720p.png"
fi
xdotool key Tab Return
await_result test -f "$tmp/bt-enabled"
await_result bluetooth_contained
xdotool key Escape
await_result popup_closed

fastfetch_output=$(sh "$profile/session.sh" fastfetch --pipe)
[[ "$fastfetch_output" == *Fastfetch* && "$fastfetch_output" == *SYSTEM* ]]
[[ -s "$profile/logo.png" && -s "$XDG_CONFIG_HOME/fastfetch/logo.png" ]]
xdotool key super+F4
fastfetch_visible() { xdotool search --onlyvisible --name '^DarfinOS · Fastfetch$' >/dev/null 2>&1; }
await_result fastfetch_visible
xdotool key super+q
fastfetch_closed() { ! fastfetch_visible; }
await_result fastfetch_closed

# Exercise the real XDG/GTK launch path with two disposable desktop entries.
mkdir -p "$XDG_DATA_HOME/applications"
cat > "$XDG_CONFIG_HOME/mimeapps.list" <<'MIME'
[Default Applications]
x-scheme-handler/http=darfinos-test-browser.desktop;
x-scheme-handler/https=darfinos-test-browser.desktop;
inode/directory=darfinos-test-files.desktop;
MIME
cat > "$XDG_DATA_HOME/applications/darfinos-test-browser.desktop" <<'BROWSER_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test Browser
Exec=touch browser-started
Path=/
NoDisplay=true
MimeType=x-scheme-handler/http;x-scheme-handler/https;
BROWSER_APP
cat > "$XDG_DATA_HOME/applications/darfinos-test-files.desktop" <<'FILES_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test File Manager
Exec=touch files-started
Path=/
NoDisplay=true
MimeType=inode/directory;
FILES_APP
sed -i "s|^Path=/$|Path=$HOME|" "$XDG_DATA_HOME"/applications/*.desktop
xdotool key super+b
await_result test -f "$HOME/browser-started"
sh "$profile/session.sh" files
await_result test -f "$HOME/files-started"
xdotool key super+e
thunar_visible() { xdotool search --onlyvisible --class '^Thunar$' >/dev/null 2>&1; }
await_result thunar_visible
thunar_window=$(xdotool search --onlyvisible --class '^Thunar$' | head -1)
thunar_pid=$(xdotool getwindowpid "$thunar_window")
tr '\0' '\n' <"/proc/$thunar_pid/environ" | grep -Fx 'GTK_THEME=DarfinOS-Notebook'
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/files-720p.png"
fi
i3-msg '[class="^Thunar$"] kill' >/dev/null
bar_mapped

terminal_visible() { xdotool search --onlyvisible --class '^XTerm$' >/dev/null 2>&1; }
xdotool key super+Return
await_result terminal_visible
xdotool key super+shift+0
xdotool key super+0
workspace_focused() {
  i3-msg -t get_workspaces | python -c 'import json, sys; assert any(w["focused"] and w["num"] == int(sys.argv[1]) for w in json.load(sys.stdin))' "$1" 2>/dev/null
}
await_result workspace_focused 10
await_result terminal_visible
xdotool key super+ctrl+Tab
await_result workspace_focused 1
xdotool key super+ctrl+Tab
await_result workspace_focused 10
xdotool key super+shift+q
xdotool key super+1
await_result workspace_focused 1

# Verify task actions and Alt+Tab using separate, ordinary i3 windows.
xterm -T 'Teste A' -name task-a -e sleep 50 &
xterm -T 'Teste B' -name task-b -e sleep 50 &
focused_title() { [[ "$(xdotool getactivewindow getwindowname)" == "$1" ]]; }
task_state() {
  python - "$profile" "$@" <<'STATE'
import sys
sys.path.insert(0, sys.argv[1])
from windows import snapshot
title, key, value = sys.argv[2:]
assert any(w.title == title and bool(getattr(w, key)) == (value == "yes") for w in snapshot())
STATE
}
await_result task_state 'Teste A' hidden no
await_result task_state 'Teste B' hidden no
i3-msg '[instance="^task-a$"] focus' >/dev/null
await_result focused_title 'Teste A'
xdotool keydown Alt_L key Tab
switcher_visible() { xdotool search --onlyvisible --class '^DarfinOSAltTab$' >/dev/null 2>&1; }
await_result switcher_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/alt-tab-720p.png"
fi
xdotool keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab
await_result switcher_visible
xdotool key Escape keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab key Shift+Tab keyup Alt_L
await_result focused_title 'Teste B'
xdotool key super+m
await_result task_state 'Teste B' hidden yes
await_result focused_title 'Teste A'
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating no
await_result focused_title 'Teste B'
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized yes
await_result task_state 'Teste B' floating yes
bar_mapped
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized no
await_result task_state 'Teste B' floating no
xdotool key super+shift+space
await_result task_state 'Teste B' floating yes
xdotool key super+m
await_result task_state 'Teste B' hidden yes
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating yes

# The streamed module exposes only IDs, no titles or shell code from apps.
task_dock_ready() {
  grep -Fq 'session.sh" window-focus ' "$tmp/tasks.log" &&
    grep -Fq 'session.sh" window-list-minimized:' "$tmp/tasks.log"
}
sh "$profile/session.sh" window-dock > "$tmp/tasks.log" &
status_pid=$!
xdotool key super+m
await_result task_dock_ready
i3-msg '[instance="^task-(a|b)$"] kill' >/dev/null
kill "$status_pid"
wait "$status_pid" || :
status_pid=

xdotool key super+F7
settings_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookSettings$' >/dev/null 2>&1; }
await_result settings_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/settings-720p.png"
fi
xdotool key Escape
python - "$profile" <<'PREFERENCES'
import sys
sys.path.insert(0, sys.argv[1])
from settings import DEFAULTS, OVERRIDES, render, write_preferences
data = render(dict(DEFAULTS, inner=12, mouse=False))
write_preferences(data)
assert OVERRIDES.read_text() == data
PREFERENCES
i3 -C -c "$XDG_CONFIG_HOME/i3/config"

# Toggle via the configured keybinding, and verify that a hidden bar can return.
xdotool key super+shift+b
await_result bar_hidden
xdotool key super+shift+b
await_result bar_mapped
[[ "$(xdotool getwindowpid "$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')")" == "$bar_pid" ]]

python - "$profile" <<'WALLPAPER'
import base64
import json
from pathlib import Path
import sys
profile = Path(sys.argv[1])
image = profile / "test wallpaper.png"
image.write_bytes(base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jXioAAAAASUVORK5CYII="))
(profile / "desktop.json").write_text(json.dumps({"wallpaper": str(image)}))
WALLPAPER
python "$profile/desktop.py" desktop-start
xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'

bar_has_height() {
  local window
  window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$') || return 1
  [[ "$window" != *$'\n'* ]] && xwininfo -id "$window" 2>/dev/null | grep -Eq "Height:[[:space:]]+$1$"
}
# X11 can reuse a window ID on restart. Change a visible setting to prove the
# config was actually read again, and ensure a second dock was not created.
sed -i 's/^height = 28px$/height = 32px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 32
sed -i 's/^height = 32px$/height = 28px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 28

# Exercise wheel events on the actual modules with deterministic positions
# independent of the status text, fonts and battery on the test machine.
sed -i -e 's/^modules-left =.*/modules-left = audio brightness/' -e 's/^modules-right =.*/modules-right =/' -e 's/^height = 28px$/height = 29px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 29
printf '0.55\n' > "$tmp/sink"
sleep 0.2
xdotool mousemove 40 14 click 4
await_result grep -Fx 0.60 "$tmp/sink"
xdotool click 5
await_result grep -Fx 0.55 "$tmp/sink"
# The audio prefix, icon and padding take about 70 px in this minimal bar.
xdotool mousemove 100 14 click 4
await_result grep -Fx 65 "$tmp/backlight"
xdotool click 5
await_result grep -Fx 60 "$tmp/backlight"
xdotool click 1
find_brightness_popup() { xdotool search --onlyvisible --name '^Brilho$' >/dev/null 2>&1; }
await_result find_brightness_popup
xdotool key Home
await_result grep -Fx 1 "$tmp/backlight"
xdotool key Escape
await_result popup_closed

pocket_visible() {
  i3-msg -t get_tree | python -c '
import json, sys
def check(node, workspace=""):
    if node["type"] == "workspace":
        workspace = node["name"]
    if "darfinos-pocket" in node.get("marks", []):
        return workspace != "__i3_scratch"
    return any(check(child, workspace) for child in node["nodes"] + node["floating_nodes"])
sys.exit(check(json.load(sys.stdin)) != (sys.argv[1] == "yes"))
' "$1"
}
sh "$profile/session.sh" pocket
await_result pocket_visible yes
sh "$profile/session.sh" pocket
await_result pocket_visible no
sh "$profile/session.sh" pocket
await_result pocket_visible yes

dunst_ready() { [[ "$(dunstctl is-paused 2>/dev/null)" == false ]]; }
await_result dunst_ready
dunstify -a DarfinOS "DarfinOS" "Notificações prontas"
notification_visible() { [[ "$(dunstctl count displayed)" == 1 ]]; }
await_result notification_visible
dunstctl close-all
dunstctl history-pop
await_result notification_visible
dunstctl close-all
dunstctl set-paused true
[[ "$(dunstctl is-paused)" == true ]]
dunstctl set-paused false

# Shared notification center uses the same Dunst state as the bar and shortcuts.
source tests/integration_i3_notebook_notifications.sh

# Background apps remain accessible even when they have no i3 window.
source tests/integration_i3_notebook_tray.sh
echo 'i3 Notebook: X11 720p, Polybar geometry and toggling, cursor image, desktop menu and right-click pass-through, wallpaper, Rofi click, audio and backlight wheel, audio sliders, calendar, session, Fastfetch, XDG launchers, workspace keys, Alt+Tab, media dock, GTK3/GTK4 rendered accents, Qt5/Qt6, themed Dolphin and Thunar, contained Bluetooth popup, window dock, minimize/maximize, graphical preferences, scratchpad and Dunst verified.'
 >&2 || :
    fi
    if [[ -f "$tmp/x11-condition" ]]; then cat "$tmp/x11-condition" >&2; fi
    if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
      mkdir -p "$DARFINOS_PREVIEW_DIR"
      for log in i3.log xvfb.log polybar.log x11-condition bar-geometry cursor-probe.log; do
        [[ ! -f "$tmp/$log" ]] || cp "$tmp/$log" "$DARFINOS_PREVIEW_DIR/$log"
      done
    fi
    tail -n 80 "$tmp/i3.log" "$tmp/xvfb.log" "$tmp/polybar.log" "$tmp/dolphin.log" "$tmp"/gtk-*.log "$tmp"/qt-*.log >&2 || :
    if [[ -f "$tmp/widgets.hist" ]]; then sort -nr "$tmp/widgets.hist" | head -20 >&2 || :; fi
  fi
  [[ -z "$tray_steam_pid" ]] || kill "$tray_steam_pid" 2>/dev/null || :
  [[ -z "$tray_connect_pid" ]] || kill "$tray_connect_pid" 2>/dev/null || :
  [[ -z "$mpris_pid" ]] || kill "$mpris_pid" 2>/dev/null || :
  [[ -z "$status_pid" ]] || kill "$status_pid" 2>/dev/null || :
  [[ -z "$i3_pid" ]] || kill "$i3_pid" 2>/dev/null || :
  [[ -z "$x_pid" ]] || kill "$x_pid" 2>/dev/null || :
  wait || :
  rm -rf "$tmp"
}
trap cleanup EXIT
await_result() {
  for ((i = 0; i < 50; i++)); do
    if "$@"; then return 0; fi
    sleep 0.1
  done
  printf 'Timed out: %s\n' "$*" >&2
  return 1
}

python scripts/papirus_yellow.py
grep -Fx 'Theme=Papirus-Yellow' "$XDG_CONFIG_HOME/kdeglobals"
grep -Fx 'Theme=Papirus-Yellow' "$HOME/.trinity/share/config/kdeglobals"
python darfinos_control.py style i3-notebook --apply --all-files
profile="$XDG_CONFIG_HOME/darfinos/i3-notebook"
i3 -C -c "$XDG_CONFIG_HOME/i3/config"
rofi -no-config -rasi-validate "$profile/rofi.rasi"

Xvfb -displayfd 3 -screen 0 1280x720x24 -nolisten tcp 3>"$tmp/display" >"$tmp/xvfb.log" 2>&1 &
x_pid=$!
await_result test -s "$tmp/display"
export DISPLAY=":$(cat "$tmp/display")"
i3 -c "$XDG_CONFIG_HOME/i3/config" >"$tmp/i3.log" 2>&1 &
i3_pid=$!
wm_ready() { i3-msg -t get_workspaces >/dev/null 2>&1; }
await_result wm_ready
xrandr --current | grep -F '1280x720'
bar_mapped() { xdotool search --onlyvisible --name '^darfinos-notebook-bar$' >/dev/null 2>&1; }
bar_hidden() { ! bar_mapped; }
await_result bar_mapped
bar_window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')
bar_pid=$(xdotool getwindowpid "$bar_window")
xwininfo -id "$bar_window" > "$tmp/bar-geometry"
grep -Eq 'Absolute upper-left Y:[[:space:]]+0$' "$tmp/bar-geometry"
grep -Eq 'Width:[[:space:]]+1280$' "$tmp/bar-geometry"
grep -Eq 'Height:[[:space:]]+28$' "$tmp/bar-geometry"
xprop -id "$bar_window" _NET_WM_WINDOW_TYPE | grep -Fq _NET_WM_WINDOW_TYPE_DOCK
[[ "$(i3-msg -t get_bar_config notebook | python -c 'import json, sys; print(json.load(sys.stdin)["mode"])')" == invisible ]]
cursor_loaded() { xrdb -query | grep -q 'Xcursor.theme:.*Bibata-NotebookTest'; }
await_result cursor_loaded

# Test both GTK versions installed by the runner and the same Qt style
# through two different Qt ABIs. The tests share the real Notebook environment.
dump_xsettings | grep -F 'Net/ThemeName "DarfinOS-Notebook"'
dump_xsettings | grep -F 'Net/IconThemeName "Papirus-Yellow"'
dump_xsettings | grep -F 'Gtk/FontName "OpenMono 10"'
dump_xsettings | grep -F 'Gtk/ApplicationPreferDarkTheme 1'
dump_xsettings | grep -F 'Gtk/CursorThemeName "Bibata-NotebookTest"'
dump_xsettings | grep -F 'Gtk/CursorThemeSize 32'
sh "$profile/session.sh" themed sh -c '
  test "$XCURSOR_THEME" = Bibata-NotebookTest &&
  test "$XCURSOR_SIZE" = 32 &&
  case "$XCURSOR_PATH" in "$XDG_DATA_HOME/icons:"*) true ;; *) false ;; esac
'
for gtk in 3 4; do
  timeout 20 sh "$profile/session.sh" themed python - "$gtk" <<'GTK_THEME'
import gi
import sys
major = int(sys.argv[1])
gi.require_version("Gtk", f"{major}.0")
gi.require_version("Gdk", f"{major}.0")
from gi.repository import Gdk, Gtk
Gtk.init() if major == 4 else Gtk.init([])
window = Gtk.Window()
assert Gtk.Settings.get_default().get_property("gtk-theme-name") == "DarfinOS-Notebook"
settings = Gtk.Settings.get_default()
assert settings.get_property("gtk-icon-theme-name") == "Papirus-Yellow"
assert settings.get_property("gtk-font-name") == "OpenMono 10", settings.get_property("gtk-font-name")
assert settings.get_property("gtk-cursor-theme-name") == "Bibata-NotebookTest"
assert settings.get_property("gtk-cursor-theme-size") == 32
font = window.get_pango_context().get_font_description()
assert font.get_family() == "OpenMono", font.to_string()
if major == 4:
    icons = Gtk.IconTheme.get_for_display(Gdk.Display.get_default())
    path = icons.lookup_icon("folder", None, 48, 1, Gtk.TextDirection.NONE,
                             Gtk.IconLookupFlags(0)).get_file().get_path()
else:
    icons = Gtk.IconTheme.get_default()
    path = icons.lookup_icon("folder", 48, Gtk.IconLookupFlags(0)).get_filename()
from pathlib import Path
assert Path(path).resolve().name == "folder-yellow.svg", path
if major == 3:
    valid, color = window.get_style_context().lookup_color("theme_selected_bg_color")
    assert valid and tuple(round(component * 255) for component in (color.red, color.green, color.blue)) == (255, 203, 46)
window.destroy()
GTK_THEME
done
for qt in 5 6; do
  timeout 20 sh "$profile/session.sh" themed python - "$qt" <<'QT_THEME'
import importlib
import sys
qt = importlib.import_module(f"PyQt{sys.argv[1]}.QtWidgets")
gui = importlib.import_module(f"PyQt{sys.argv[1]}.QtGui")
app = qt.QApplication(["notebook-theme-probe"])
window = qt.QWidget()
assert app.font().family() == "OpenMono", app.font().toString()
assert app.font().pointSize() == 10, app.font().toString()
assert gui.QIcon.themeName() == "Papirus-Yellow", gui.QIcon.themeName()
assert not gui.QIcon.fromTheme("folder").isNull()
assert app.style().objectName().lower() == "kvantum", app.style().objectName()
palette = app.palette()
assert palette.highlight().color().name() == "#ffcb2e", palette.highlight().color().name()
assert palette.window().color().name() == "#20242b", palette.window().color().name()
QT_THEME
done

# Compare the cursor's actual XFixes pixels in every toolkit, including libadwaita.
xdotool mousemove 640 716
toolkit_cursor=$(python tests/i3_notebook_mouse_fixture.py cursor)
toolkit_cursor_matches() {
  local cursor_x cursor_y actual
  read -r cursor_x cursor_y < <(xwininfo -id "$1" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {print x+w-12, y+h-12}')
  xdotool mousemove "$cursor_x" "$cursor_y"
  actual=$(python tests/i3_notebook_mouse_fixture.py cursor)
  [[ "$actual" == "$toolkit_cursor" ]] || {
    printf 'Cursor em %s: %s (esperado %s)\n' "$2" "$actual" "$toolkit_cursor" >&2
    return 1
  }
}

# Use the actual preview-like widgets, not only a symbolic named color.
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then mkdir -p "$DARFINOS_PREVIEW_DIR"; fi
for gtk in 3 4 adw; do
  sh "$profile/session.sh" themed python tests/i3_notebook_theme_fixture.py "$gtk" >"$tmp/gtk-$gtk.log" 2>&1 &
  status_pid=$!
  gtk_title="Notebook GTK$gtk swatches"
  if [[ "$gtk" == adw ]]; then gtk_title="Notebook Adw swatches"; fi
  gtk_visible() { xdotool search --onlyvisible --name "^$gtk_title$" >/dev/null 2>&1; }
  await_result gtk_visible
  gtk_window=$(xdotool search --onlyvisible --name "^$gtk_title$")
  gold_visible() {
    magick import -window "$1" -depth 8 -format %c histogram:info:- >"$tmp/widgets.hist"
    python tests/i3_notebook_color_fixture.py "$tmp/widgets.hist" "$2" 100
  }
  await_result gold_visible "$gtk_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$gtk_window" "$gtk_title"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$gtk_window" "$DARFINOS_PREVIEW_DIR/gtk-$gtk-gold.png"
  fi
  if grep -F 'Theme parsing error' "$tmp/gtk-$gtk.log"; then exit 1; fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Qt uses the real selection/progress/slider drawing, font and folder icon too.
for qt in 5 6; do
  sh "$profile/session.sh" themed python tests/i3_notebook_qt_fixture.py "$qt" >"$tmp/qt-$qt.log" 2>&1 &
  status_pid=$!
  qt_visible() { xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$" >/dev/null 2>&1; }
  await_result qt_visible
  qt_window=$(xdotool search --onlyvisible --name "^Notebook Qt$qt swatches$")
  await_result gold_visible "$qt_window" 1500
  await_x11 "cursor do toolkit" toolkit_cursor_matches "$qt_window" "Qt$qt"
  if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
    magick import -window "$qt_window" "$DARFINOS_PREVIEW_DIR/qt-$qt-gold.png"
  fi
  kill "$status_pid"
  wait "$status_pid" || :
  status_pid=
done

# Reproduce the inherited blue KDE palette without changing it on disk.
cat >"$XDG_CONFIG_HOME/kdeglobals" <<'KDE_BLUE'
[Colors:Selection]
BackgroundNormal=23,99,190
[Colors:View]
BackgroundNormal=31,45,72
KDE_BLUE
cat >"$XDG_CONFIG_HOME/dolphinrc" <<'DOLPHIN_BLUE'
[UiSettings]
ColorScheme=BreezeDark
DOLPHIN_BLUE
[[ "$(sh "$profile/session.sh" themed kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 255,203,46 ]]
touch "$HOME/selected-item.txt"
sh "$profile/session.sh" dolphin --select "$HOME/selected-item.txt" >"$tmp/dolphin.log" 2>&1 &
status_pid=$!
dolphin_visible() { xdotool search --onlyvisible --class '^dolphin$' >/dev/null 2>&1; }
await_result dolphin_visible
dolphin_window=$(xdotool search --onlyvisible --class '^dolphin$' | head -1)
await_result gold_visible "$dolphin_window" 160
[[ "$(kreadconfig6 --file kdeglobals --group Colors:Selection --key BackgroundNormal)" == 23,99,190 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window "$dolphin_window" "$DARFINOS_PREVIEW_DIR/dolphin-gold.png"
fi
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Default wallpaper is applied at login, before any user image is selected.
wallpaper_loaded() { xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'; }
await_result wallpaper_loaded
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  mkdir -p "$DARFINOS_PREVIEW_DIR"
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-720p.png"
fi

# Check the actual Polybar payload, including loaded i3, fonts and launchers.
status_ready() {
  grep -Fq 'session.sh" shortcuts' "$tmp/polybar.log" && grep -Fq 'Área de trab' "$tmp/polybar.log" &&
    grep -Fq '󰕾 55%' "$tmp/polybar.log" && grep -Fq '󰍬 35%' "$tmp/polybar.log"
}
polybar -l info -s -c "$profile/polybar.ini" notebook >"$tmp/polybar.log" 2>&1 &
status_pid=$!
await_result status_ready
for action in apps window-list shortcuts wallpaper; do
  grep -Fq "session.sh\" $action:" "$tmp/polybar.log"
done
for font in 'OpenMono Nerd' PowerlineSymbols; do
  grep -F "Loaded font" "$tmp/i3.log" | grep -Fq "$font"
done
if grep -Eq 'Ignoring unmatched character|Unrecognized tag|Unclosed action' "$tmp/i3.log"; then
  cat "$tmp/i3.log" >&2
  exit 1
fi
! grep -Fq 'media play-pause' "$tmp/polybar.log"
printf 'Playing' > "$tmp/player-state"
python tests/i3_notebook_mpris_fixture.py "$tmp/player-state" "$tmp/media-event" &
mpris_pid=$!
media_playing() { grep -Fq 'media play-pause darfinos.test:} 󰏤' "$tmp/polybar.log"; }
await_result media_playing
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/media-720p.png"
fi
sh "$profile/session.sh" media next darfinos.test
[[ "$(cat "$tmp/media-event")" == Next ]]
sh "$profile/session.sh" media previous darfinos.test
[[ "$(cat "$tmp/media-event")" == Previous ]]
sh "$profile/session.sh" media play-pause darfinos.test
media_paused() { grep -Fq 'media play-pause darfinos.test:} 󰐊' "$tmp/polybar.log"; }
await_result media_paused
[[ "$(cat "$tmp/media-event")" == PlayPause ]]
kill "$mpris_pid"
wait "$mpris_pid" || :
mpris_pid=
media_hidden() {
  local line
  line=$(grep -F '%{l}' "$tmp/polybar.log" | tail -1)
  [[ -n "$line" && "$line" != *'media play-pause'* ]]
}
await_result media_hidden
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Click the Apps label, then close the actual Rofi launcher.
xdotool mousemove 35 14 click 1
rofi_visible() { xdotool search --onlyvisible --class rofi >/dev/null 2>&1; }
await_result rofi_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/rofi-720p.png"
fi
xdotool key Escape
rofi_closed() { ! rofi_visible; }
await_result rofi_closed

popup_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$' >/dev/null 2>&1; }
popup_closed() { ! popup_visible; }
popup_y() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | grep -Eq 'Absolute upper-left Y:[[:space:]]+2[89]$'
}
# A root click opens the desktop menu, with no clipping at the bottom right.
xdotool mousemove 1276 715 click 3
await_result popup_visible
context_menu_position() {
  local window
  window=$(xdotool search --onlyvisible --name '^Área de trabalho$' | tail -1) || return 1
  [[ -n "$window" ]] && xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x > 750 && y > 280 && w > 50 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result context_menu_position
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/desktop-menu-720p.png"
fi
xdotool key Escape
await_result popup_closed

# Prove the right-click pass-through with an independent X11 application.
python tests/i3_notebook_mouse_fixture.py "$tmp/app-right-click" &
status_pid=$!
find_test_app() {
  test_app=$(xdotool search --onlyvisible --name '^DarfinOS mouse fixture$' | tail -1)
  [[ -n "$test_app" ]]
}
await_result find_test_app
xdotool mousemove --window "$test_app" 55 60 click 3
await_result test -f "$tmp/app-right-click"
popup_closed
kill "$status_pid"
wait "$status_pid" || :
status_pid=

# Compare the real X11 cursor pixels on the root, on the bar and in GTK.
cursor_stamp() { python tests/i3_notebook_mouse_fixture.py cursor; }
xdotool mousemove --sync 450 360
root_cursor=$(cursor_stamp)
printf 'Cursor na área de trabalho: %s\n' "$root_cursor"
check_cursor() {
  local actual
  actual=$(cursor_stamp) || return 1
  [[ "$actual" == "$root_cursor" ]] || { printf 'Cursor em %s: %s\n' "$1" "$actual" >&2; return 1; }
}
xdotool mousemove --sync 35 14
await_result check_cursor barra

xdotool key super+F3
await_result popup_visible
await_result popup_y
audio_window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')
xdotool mousemove --sync --window "$audio_window" 35 25
await_result check_cursor popup
# The first available slider gets keyboard focus after the audio backend responds.
# End moves it to 100%; tab to the mic and use Home to verify independence.
audio_output_changed() {
  xdotool key End
  [[ "$(cat "$tmp/sink")" == 1.00 ]]
}
await_result audio_output_changed
[[ "$(cat "$tmp/source")" == 0.35 ]]
xdotool key Tab Tab Home
audio_input_changed() { [[ "$(cat "$tmp/source")" == 0.00 ]]; }
await_result audio_input_changed
[[ "$(cat "$tmp/sink")" == 1.00 ]]
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/audio-720p.png"
fi
xdotool key Escape
await_result popup_closed
xdotool key super+F5
await_result popup_visible
calendar_title() { [[ "$(xdotool getwindowname "$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$')")" == Calendário ]]; }
await_result calendar_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/calendar-720p.png"
fi
xdotool key Escape
await_result popup_closed
# The power icon is the last module on the right.
xdotool mousemove 1266 14 click 1
await_result popup_visible
session_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Sessão ]]
}
await_result session_title
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/session-720p.png"
fi
# Navigate from Fechar to Desligar. Cancel first, then explicitly confirm.
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Escape
await_result popup_closed
xdotool key super+F6
await_result session_title
xdotool key Tab Tab Tab Return
[[ ! -e "$tmp/power-event" ]]
xdotool key Shift+Tab Return
await_result test -s "$tmp/power-event"
[[ "$(cat "$tmp/power-event")" == poweroff ]]
await_result popup_closed
# Verify the real Bluetooth module is clickable even with its service disabled.
# No backlight in Xvfb, so bronze on the bar uniquely identifies Bluetooth.
find_bluetooth() {
  bluetooth_x=$(magick import -window root -crop 1280x1+0+3 -depth 8 txt:- |
    awk 'toupper($0) ~ /#BC9859/ {split($1, p, ","); total+=p[1]; count++} END {if (count) print int(total/count); else exit 1}')
}
await_result find_bluetooth
xdotool mousemove "$bluetooth_x" 14 click 1
bluetooth_title() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  [[ "$(xdotool getwindowname "$window")" == Bluetooth ]]
}
await_result bluetooth_title
bluetooth_contained() {
  local window
  window=$(xdotool search --onlyvisible --class '^DarfinOSNotebookPopup$') || return 1
  xwininfo -id "$window" | awk '
    /Absolute upper-left X:/ {x=$NF}
    /Absolute upper-left Y:/ {y=$NF}
    /Width:/ {w=$NF}
    /Height:/ {h=$NF}
    END {exit !(x >= 0 && y >= 28 && w > 0 && w <= 370 && x+w <= 1280 && h > 0 && y+h <= 720)}
  '
}
await_result bluetooth_contained
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/bluetooth-off-720p.png"
fi
xdotool key Tab Return
await_result test -f "$tmp/bt-enabled"
await_result bluetooth_contained
xdotool key Escape
await_result popup_closed

fastfetch_output=$(sh "$profile/session.sh" fastfetch --pipe)
[[ "$fastfetch_output" == *Fastfetch* && "$fastfetch_output" == *SYSTEM* ]]
[[ -s "$profile/logo.png" && -s "$XDG_CONFIG_HOME/fastfetch/logo.png" ]]
xdotool key super+F4
fastfetch_visible() { xdotool search --onlyvisible --name '^DarfinOS · Fastfetch$' >/dev/null 2>&1; }
await_result fastfetch_visible
xdotool key super+q
fastfetch_closed() { ! fastfetch_visible; }
await_result fastfetch_closed

# Exercise the real XDG/GTK launch path with two disposable desktop entries.
mkdir -p "$XDG_DATA_HOME/applications"
cat > "$XDG_CONFIG_HOME/mimeapps.list" <<'MIME'
[Default Applications]
x-scheme-handler/http=darfinos-test-browser.desktop;
x-scheme-handler/https=darfinos-test-browser.desktop;
inode/directory=darfinos-test-files.desktop;
MIME
cat > "$XDG_DATA_HOME/applications/darfinos-test-browser.desktop" <<'BROWSER_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test Browser
Exec=touch browser-started
Path=/
NoDisplay=true
MimeType=x-scheme-handler/http;x-scheme-handler/https;
BROWSER_APP
cat > "$XDG_DATA_HOME/applications/darfinos-test-files.desktop" <<'FILES_APP'
[Desktop Entry]
Type=Application
Name=DarfinOS Test File Manager
Exec=touch files-started
Path=/
NoDisplay=true
MimeType=inode/directory;
FILES_APP
sed -i "s|^Path=/$|Path=$HOME|" "$XDG_DATA_HOME"/applications/*.desktop
xdotool key super+b
await_result test -f "$HOME/browser-started"
sh "$profile/session.sh" files
await_result test -f "$HOME/files-started"
xdotool key super+e
thunar_visible() { xdotool search --onlyvisible --class '^Thunar$' >/dev/null 2>&1; }
await_result thunar_visible
thunar_window=$(xdotool search --onlyvisible --class '^Thunar$' | head -1)
thunar_pid=$(xdotool getwindowpid "$thunar_window")
tr '\0' '\n' <"/proc/$thunar_pid/environ" | grep -Fx 'GTK_THEME=DarfinOS-Notebook'
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/files-720p.png"
fi
i3-msg '[class="^Thunar$"] kill' >/dev/null
bar_mapped

terminal_visible() { xdotool search --onlyvisible --class '^XTerm$' >/dev/null 2>&1; }
xdotool key super+Return
await_result terminal_visible
xdotool key super+shift+0
xdotool key super+0
workspace_focused() {
  i3-msg -t get_workspaces | python -c 'import json, sys; assert any(w["focused"] and w["num"] == int(sys.argv[1]) for w in json.load(sys.stdin))' "$1" 2>/dev/null
}
await_result workspace_focused 10
await_result terminal_visible
xdotool key super+ctrl+Tab
await_result workspace_focused 1
xdotool key super+ctrl+Tab
await_result workspace_focused 10
xdotool key super+shift+q
xdotool key super+1
await_result workspace_focused 1

# Verify task actions and Alt+Tab using separate, ordinary i3 windows.
xterm -T 'Teste A' -name task-a -e sleep 50 &
xterm -T 'Teste B' -name task-b -e sleep 50 &
focused_title() { [[ "$(xdotool getactivewindow getwindowname)" == "$1" ]]; }
task_state() {
  python - "$profile" "$@" <<'STATE'
import sys
sys.path.insert(0, sys.argv[1])
from windows import snapshot
title, key, value = sys.argv[2:]
assert any(w.title == title and bool(getattr(w, key)) == (value == "yes") for w in snapshot())
STATE
}
await_result task_state 'Teste A' hidden no
await_result task_state 'Teste B' hidden no
i3-msg '[instance="^task-a$"] focus' >/dev/null
await_result focused_title 'Teste A'
xdotool keydown Alt_L key Tab
switcher_visible() { xdotool search --onlyvisible --class '^DarfinOSAltTab$' >/dev/null 2>&1; }
await_result switcher_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/alt-tab-720p.png"
fi
xdotool keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab
await_result switcher_visible
xdotool key Escape keyup Alt_L
await_result focused_title 'Teste B'
xdotool keydown Alt_L key Tab key Shift+Tab keyup Alt_L
await_result focused_title 'Teste B'
xdotool key super+m
await_result task_state 'Teste B' hidden yes
await_result focused_title 'Teste A'
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating no
await_result focused_title 'Teste B'
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized yes
await_result task_state 'Teste B' floating yes
bar_mapped
xdotool key super+ctrl+m
await_result task_state 'Teste B' maximized no
await_result task_state 'Teste B' floating no
xdotool key super+shift+space
await_result task_state 'Teste B' floating yes
xdotool key super+m
await_result task_state 'Teste B' hidden yes
xdotool key super+shift+m
await_result task_state 'Teste B' hidden no
await_result task_state 'Teste B' floating yes

# The streamed module exposes only IDs, no titles or shell code from apps.
task_dock_ready() {
  grep -Fq 'session.sh" window-focus ' "$tmp/tasks.log" &&
    grep -Fq 'session.sh" window-list-minimized:' "$tmp/tasks.log"
}
sh "$profile/session.sh" window-dock > "$tmp/tasks.log" &
status_pid=$!
xdotool key super+m
await_result task_dock_ready
i3-msg '[instance="^task-(a|b)$"] kill' >/dev/null
kill "$status_pid"
wait "$status_pid" || :
status_pid=

xdotool key super+F7
settings_visible() { xdotool search --onlyvisible --class '^DarfinOSNotebookSettings$' >/dev/null 2>&1; }
await_result settings_visible
if [[ -n "${DARFINOS_PREVIEW_DIR:-}" ]]; then
  magick import -window root "$DARFINOS_PREVIEW_DIR/settings-720p.png"
fi
xdotool key Escape
python - "$profile" <<'PREFERENCES'
import sys
sys.path.insert(0, sys.argv[1])
from settings import DEFAULTS, OVERRIDES, render, write_preferences
data = render(dict(DEFAULTS, inner=12, mouse=False))
write_preferences(data)
assert OVERRIDES.read_text() == data
PREFERENCES
i3 -C -c "$XDG_CONFIG_HOME/i3/config"

# Toggle via the configured keybinding, and verify that a hidden bar can return.
xdotool key super+shift+b
await_result bar_hidden
xdotool key super+shift+b
await_result bar_mapped
[[ "$(xdotool getwindowpid "$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$')")" == "$bar_pid" ]]

python - "$profile" <<'WALLPAPER'
import base64
import json
from pathlib import Path
import sys
profile = Path(sys.argv[1])
image = profile / "test wallpaper.png"
image.write_bytes(base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jXioAAAAASUVORK5CYII="))
(profile / "desktop.json").write_text(json.dumps({"wallpaper": str(image)}))
WALLPAPER
python "$profile/desktop.py" desktop-start
xprop -root _XROOTPMAP_ID | grep -q 'pixmap id #'

bar_has_height() {
  local window
  window=$(xdotool search --onlyvisible --name '^darfinos-notebook-bar$') || return 1
  [[ "$window" != *$'\n'* ]] && xwininfo -id "$window" 2>/dev/null | grep -Eq "Height:[[:space:]]+$1$"
}
# X11 can reuse a window ID on restart. Change a visible setting to prove the
# config was actually read again, and ensure a second dock was not created.
sed -i 's/^height = 28px$/height = 32px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 32
sed -i 's/^height = 32px$/height = 28px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 28

# Exercise wheel events on the actual modules with deterministic positions
# independent of the status text, fonts and battery on the test machine.
sed -i -e 's/^modules-left =.*/modules-left = audio brightness/' -e 's/^modules-right =.*/modules-right =/' -e 's/^height = 28px$/height = 29px/' "$profile/polybar.ini"
xdotool key super+shift+c
await_x11 "altura exata da Polybar após reload" bar_has_height 29
printf '0.55\n' > "$tmp/sink"
sleep 0.2
xdotool mousemove 40 14 click 4
await_result grep -Fx 0.60 "$tmp/sink"
xdotool click 5
await_result grep -Fx 0.55 "$tmp/sink"
# The audio prefix, icon and padding take about 70 px in this minimal bar.
xdotool mousemove 100 14 click 4
await_result grep -Fx 65 "$tmp/backlight"
xdotool click 5
await_result grep -Fx 60 "$tmp/backlight"
xdotool click 1
find_brightness_popup() { xdotool search --onlyvisible --name '^Brilho$' >/dev/null 2>&1; }
await_result find_brightness_popup
xdotool key Home
await_result grep -Fx 1 "$tmp/backlight"
xdotool key Escape
await_result popup_closed

pocket_visible() {
  i3-msg -t get_tree | python -c '
import json, sys
def check(node, workspace=""):
    if node["type"] == "workspace":
        workspace = node["name"]
    if "darfinos-pocket" in node.get("marks", []):
        return workspace != "__i3_scratch"
    return any(check(child, workspace) for child in node["nodes"] + node["floating_nodes"])
sys.exit(check(json.load(sys.stdin)) != (sys.argv[1] == "yes"))
' "$1"
}
sh "$profile/session.sh" pocket
await_result pocket_visible yes
sh "$profile/session.sh" pocket
await_result pocket_visible no
sh "$profile/session.sh" pocket
await_result pocket_visible yes

dunst_ready() { [[ "$(dunstctl is-paused 2>/dev/null)" == false ]]; }
await_result dunst_ready
dunstify -a DarfinOS "DarfinOS" "Notificações prontas"
notification_visible() { [[ "$(dunstctl count displayed)" == 1 ]]; }
await_result notification_visible
dunstctl close-all
dunstctl history-pop
await_result notification_visible
dunstctl close-all
dunstctl set-paused true
[[ "$(dunstctl is-paused)" == true ]]
dunstctl set-paused false

# Shared notification center uses the same Dunst state as the bar and shortcuts.
source tests/integration_i3_notebook_notifications.sh

# Background apps remain accessible even when they have no i3 window.
source tests/integration_i3_notebook_tray.sh
echo 'i3 Notebook: X11 720p, Polybar geometry and toggling, cursor image, desktop menu and right-click pass-through, wallpaper, Rofi click, audio and backlight wheel, audio sliders, calendar, session, Fastfetch, XDG launchers, workspace keys, Alt+Tab, media dock, GTK3/GTK4 rendered accents, Qt5/Qt6, themed Dolphin and Thunar, contained Bluetooth popup, window dock, minimize/maximize, graphical preferences, scratchpad and Dunst verified.'
