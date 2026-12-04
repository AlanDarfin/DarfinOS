"""Helper for the disposable X11 integration test."""
import ctypes
from ctypes.util import find_library
import hashlib
from pathlib import Path
import sys


def cursor_hash():
    class CursorImage(ctypes.Structure):
        _fields_ = [("x", ctypes.c_short), ("y", ctypes.c_short),
                    ("width", ctypes.c_ushort), ("height", ctypes.c_ushort),
                    ("xhot", ctypes.c_ushort), ("yhot", ctypes.c_ushort),
                    ("serial", ctypes.c_ulong), ("pixels", ctypes.POINTER(ctypes.c_ulong))]

    x11 = ctypes.CDLL(find_library("X11"))
    x11.XOpenDisplay.argtypes = [ctypes.c_char_p]
    x11.XOpenDisplay.restype = ctypes.c_void_p
    x11.XCloseDisplay.argtypes = [ctypes.c_void_p]
    x11.XFree.argtypes = [ctypes.c_void_p]
    fixes = ctypes.CDLL(find_library("Xfixes"))
    fixes.XFixesGetCursorImage.argtypes = [ctypes.c_void_p]
    fixes.XFixesGetCursorImage.restype = ctypes.POINTER(CursorImage)
    conn = x11.XOpenDisplay(None)
    if not conn:
        print("cursor: XOpenDisplay indisponível", file=sys.stderr)
        return 1
    image = None
    try:
        image = fixes.XFixesGetCursorImage(conn)
        stamp = cursor_stamp(image)
        if stamp is None:
            return 1
        print(stamp)
        return 0
    finally:
        if image:
            x11.XFree(image)
        x11.XCloseDisplay(conn)

def cursor_stamp(image):
    """A null image or pixel buffer is not a successful cursor sample."""
    if not image:
        print("cursor: XFixesGetCursorImage retornou NULL", file=sys.stderr)
        return None
    data = image.contents
    if not data.pixels or not data.width or not data.height:
        print("cursor: imagem sem pixels ou dimensões válidas", file=sys.stderr)
        return None
    pixels = ctypes.string_at(data.pixels, data.width * data.height * ctypes.sizeof(ctypes.c_ulong))
    return f"{data.width}x{data.height}+{data.xhot}+{data.yhot} {hashlib.sha256(pixels).hexdigest()}"


def app(path):
    import gi
    gi.require_version("Gtk", "3.0")
    gi.require_version("Gdk", "3.0")
    from gi.repository import Gdk, Gtk
    window = Gtk.Window(title="DarfinOS mouse fixture")
    window.set_default_size(240, 200)
    window.add_events(Gdk.EventMask.BUTTON_PRESS_MASK)

    def button(_, event):
        if event.button == 3:
            Path(path).touch()
        return True

    window.connect("button-press-event", button)
    window.connect("destroy", Gtk.main_quit)
    window.show_all()
    Gtk.main()
    return 0


if __name__ == "__main__":
    sys.exit(cursor_hash() if sys.argv[1] == "cursor" else app(sys.argv[1]))
