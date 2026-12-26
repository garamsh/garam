"""The mouse and the keyboard of the person: xdotool's on a screen of
X11, and on one of Wayland devices of the VM's own kernel, which the
compositor takes for real ones."""

import fcntl
import glob
import os
import struct
import subprocess
import time


class X11:
    outside = 30, 30
    keys_in_a_drag = True

    def _do(self, *args):
        return subprocess.run(["xdotool", *map(str, args)], check=True, capture_output=True, text=True).stdout

    def corner(self):
        """The screen's point at which the window's own part begins."""
        window = self._do("search", "--onlyvisible", "--name", "^garam$").split()[0]
        said = self._do("mousemove", "--window", window, 0, 0, "getmouselocation", "--shell")
        return tuple(int(line.split("=")[1]) for line in said.splitlines()[:2])

    def to(self, x, y):
        self._do("mousemove", x, y)

    def down(self):
        self._do("mousedown", 1)

    def up(self):
        self._do("mouseup", 1)

    def key(self, keys):
        self._do("key", keys)

    def letter(self, letter):
        self._do("type", "--delay", 0, "--", letter)


# linux/input-event-codes.h
EV_SYN, EV_KEY, EV_ABS = 0, 1, 3
BTN_LEFT = 0x110
SHIFT = 42
CODES = {"Escape": 1, "BackSpace": 14, "Tab": 15, "Return": 28, "ctrl": 29, "shift": SHIFT, "alt": 56, "space": 57, "super": 125}
CODES |= {"F11": 87, "Home": 102, "Up": 103, "Left": 105, "Right": 106, "End": 107, "Down": 108, "Delete": 111}
for first, row in (2, "1234567890-="), (16, "qwertyuiop[]"), (30, "asdfghjkl;'`"), (43, "\\zxcvbnm,./"):
    CODES |= {letter: first + i for i, letter in enumerate(row)}
SHIFTED = dict(zip('!@#$%^&*()_+{}:"~|<>?', "1234567890-=[];'`\\,./"))


class Device:
    """One device of /dev/uinput, there as long as this is."""

    def __init__(self, name, keys, size=None):
        self.file = os.open("/dev/uinput", os.O_WRONLY)
        ask = lambda number, value: fcntl.ioctl(self.file, 0x40045500 + number, value)
        ask(100, EV_KEY)
        for code in keys:
            ask(101, code)
        if size:
            ask(100, EV_ABS)
            for axis, length in enumerate(size):
                ask(103, axis)
                # struct uinput_abs_setup
                fcntl.ioctl(self.file, 0x401C5504, struct.pack("Hxx6i", axis, 0, 0, length - 1, 0, 0, 0))
        # struct uinput_setup
        fcntl.ioctl(self.file, 0x405C5503, struct.pack("4H80sI", 3, 1, 1, 1, name, 0))
        fcntl.ioctl(self.file, 0x5501)

    def say(self, *events):
        for kind, code, value in (*events, (EV_SYN, 0, 0)):
            os.write(self.file, struct.pack("llHHi", 0, 0, kind, code, value))


class Wayland:
    """No compositor says where a window is, so the window has to begin
    where the screen does."""

    def __init__(self):
        with open(next(mode for mode in glob.glob("/sys/class/drm/card*-*/modes") if open(mode).read())) as f:
            self.size = tuple(map(int, f.readline().strip().split("x")))
        self.mouse = Device(b"test mouse", [BTN_LEFT], self.size)
        self.keyboard = Device(b"test keyboard", CODES.values())
        # The compositor takes new devices up.
        time.sleep(2)
        # labwc has it there by its settings (session.sh), and tells a
        # window no key during a drag. Under cosmic-comp it fills the
        # screen, and nothing is outside.
        self.outside = self.size[0] - 30, self.size[1] - 30
        self.keys_in_a_drag = subprocess.run(["pgrep", "-x", "cosmic-comp"], capture_output=True).returncode == 0
        if self.keys_in_a_drag:
            self.outside = None
            self.key("super+F11")
            time.sleep(1)

    def corner(self):
        return 0, 0

    def to(self, x, y):
        self.mouse.say((EV_ABS, 0, x), (EV_ABS, 1, y))

    def down(self):
        self.mouse.say((EV_KEY, BTN_LEFT, 1))

    def up(self):
        self.mouse.say((EV_KEY, BTN_LEFT, 0))

    def key(self, keys):
        codes = [CODES[key] for key in keys.split("+")]
        for code in codes:
            self.keyboard.say((EV_KEY, code, 1))
        for code in reversed(codes):
            self.keyboard.say((EV_KEY, code, 0))

    def letter(self, letter):
        if letter == " ":
            return self.key("space")
        plain = SHIFTED.get(letter, letter.lower())
        self.key(plain if plain == letter else "shift+" + plain)


def hands():
    return Wayland() if os.environ.get("WAYLAND_DISPLAY") else X11()
