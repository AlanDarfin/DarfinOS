import ctypes
import importlib.util
from pathlib import Path
import unittest

spec = importlib.util.spec_from_file_location("mouse_fixture", Path(__file__).with_name("i3_notebook_mouse_fixture.py"))
fixture = importlib.util.module_from_spec(spec)
spec.loader.exec_module(fixture)

class CursorProbeTests(unittest.TestCase):
    def test_null_image_is_not_a_sample(self):
        self.assertIsNone(fixture.cursor_stamp(None))

    def test_empty_pixels_are_not_a_sample(self):
        class Image(ctypes.Structure):
            _fields_ = [("width", ctypes.c_ushort), ("height", ctypes.c_ushort),
                        ("xhot", ctypes.c_ushort), ("yhot", ctypes.c_ushort),
                        ("pixels", ctypes.POINTER(ctypes.c_ulong))]
        image = Image(32, 32, 0, 0, None)
        self.assertIsNone(fixture.cursor_stamp(ctypes.pointer(image)))

    def test_valid_pixel_hash(self):
        class Image(ctypes.Structure):
            _fields_ = [("width", ctypes.c_ushort), ("height", ctypes.c_ushort),
                        ("xhot", ctypes.c_ushort), ("yhot", ctypes.c_ushort),
                        ("pixels", ctypes.POINTER(ctypes.c_ulong))]
        pixels = (ctypes.c_ulong * 1)(0xff112233)
        image = Image(1, 1, 0, 0, pixels)
        stamp = fixture.cursor_stamp(ctypes.pointer(image))
        self.assertRegex(stamp, r"^1x1\+0\+0 [a-f0-9]{64}$")
