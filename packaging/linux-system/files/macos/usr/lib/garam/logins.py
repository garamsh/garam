#!/usr/bin/python3 -I
"""Opens the disk of the logins with the key the PC gives once in a start (ADR-0477 decisions 38 and 39).

The initial RAM disk runs this in the system it opened, before any account or bot is there. The holder on the
PC connects to vsock port 478, says HELLO and the key, and is answered in one line: "opened", "unreadable" where
the key is not that of the disk or the disk holds no logins, and "failed" for anything else, which says nothing
of the disk. The port is closed after that. The key is in this process's memory and in the pipe to cryptsetup, and in the
kernel for as long as the disk is open.

A disk whose last block says that it is new, which the holder wrote as it made it, is made ready for the key,
and garam-data makes its file system. Any other disk that the key does not open is left as it is.
"""

import ast
import glob
import os
import socket
import subprocess
import sys

PORT = 478
HELLO = b"garam-logins 1\n"
KEY = 64
NAME = "garam-logins"
OPENED = "/dev/mapper/" + NAME
# How long the PC may take to connect, and to say its key.
WAIT, SAY = 60, 5
# What garam-data reads in the last block of a disk that never held data.
MARK, BLOCK = b"garam-data: making", 4096

# The form of the disk, which is held to it before it is opened: a header of another is not the holder's or
# this system's, and one that uses no cipher is opened by any key.
CIPHER, SIZE = "aes-xts-plain64", 64
# Where LUKS2 may have the second copy of its header, and what the two begin with.
FIRST, SECOND = b"LUKS\xba\xbe", b"SKUL\xba\xbe"
SECONDS = [1 << n for n in range(14, 23)]
# What cryptsetup says of a key that fits no slot. Its other codes say nothing of the key.
NO_KEY = 2

# Neither udev nor a folder for cryptsetup's locks is there yet, and nobody else opens a disk.
CRYPTSETUP = ["/usr/sbin/cryptsetup", "--batch-mode", "--disable-locks"]
QUIET = {"PATH": "/usr/sbin:/usr/bin", "DM_DISABLE_UDEV": "1"}


class Unreadable(Exception):
    """The key is not that of the disk, or the disk holds no logins."""


class Failed(Exception):
    """What says nothing of the disk or the key."""


def cryptsetup(*words, key=b""):
    """The code cryptsetup ends with and what it says, given the key on its standard input."""
    done = subprocess.run([*CRYPTSETUP, *words], input=key, env=QUIET, stdout=subprocess.PIPE)
    return done.returncode, done.stdout


def disk():
    """The disk the holder named so."""
    for serial in glob.glob("/sys/block/vd*/serial"):
        with open(serial) as f:
            if f.read().strip() == NAME:
                return "/dev/" + serial.split("/")[3]
    raise Failed("there is no disk " + NAME)


def new(path):
    """Whether the disk's last block says that it never held data."""
    with open(path, "rb") as f:
        # What was written through the opened disk is not in what was read of this one before.
        os.posix_fadvise(f.fileno(), 0, 0, os.POSIX_FADV_DONTNEED)
        f.seek(-BLOCK, os.SEEK_END)
        return f.read(BLOCK).rstrip(b"\0") == MARK


def headless(path):
    """Whether the disk was read and has neither copy of a LUKS header."""
    with open(path, "rb") as f:
        start = f.read(SECONDS[-1] + len(SECOND))
    return not start.startswith(FIRST) and not any(start.startswith(SECOND, at) for at in SECONDS)


def formed(path):
    """Holds the disk's header to the form README.md fixes."""
    code, said = cryptsetup("luksDump", "--type=luks2", "--dump-json-metadata", path)
    if code != 0:
        if headless(path):
            raise Unreadable("the disk of the logins has no header")
        raise Failed("the header of the logins' disk was not read: %d" % code)
    try:
        # The system's Python has no json. A header of the form is written in it as in Python, and one that
        # holds a true, a false or a null is none of the form.
        head = ast.literal_eval(said.decode().strip())
        (slot,), (part,) = head["keyslots"].values(), head["segments"].values()
        ours = (
            (slot["type"], slot["key_size"]) == ("luks2", SIZE)
            and (slot["area"]["encryption"], slot["area"]["key_size"]) == (CIPHER, SIZE)
            and (part["type"], part["encryption"]) == ("crypt", CIPHER)
            and "integrity" not in part
            and not head["config"].get("requirements")
        )
    except (ValueError, SyntaxError, KeyError, TypeError, AttributeError):
        ours = False
    if not ours:
        raise Failed("the disk of the logins is in another form than this system makes")


def open_with(key):
    path = disk()
    made = new(path)
    if made:
        # The key is random and as long as the cipher's own, so nothing is won by making a guess slow. The
        # cipher's key stays for the life of the disk, and is drawn only once the kernel's randomness is ready.
        code, _ = cryptsetup("luksFormat", "--type=luks2", "--cipher=" + CIPHER, "--key-size=%d" % (SIZE * 8), "--use-random",
                             "--sector-size=4096", "--pbkdf=pbkdf2", "--pbkdf-force-iterations=1000", "--key-file=-", path, key=key)
        if code != 0:
            raise Failed("the disk of the logins was not made: %d" % code)
    formed(path)
    code, _ = cryptsetup("open", "--type=luks2", "--key-file=-", path, NAME, key=key)
    if code == NO_KEY:
        raise Unreadable("the key does not open the disk of the logins")
    if code != 0:
        raise Failed("the disk of the logins was not opened: %d" % code)
    if made:
        # The last block of the disk is that of what is in it: one write says it there, for garam-data,
        # and takes it from the disk itself.
        with open(OPENED, "r+b") as f:
            f.seek(-BLOCK, os.SEEK_END)
            f.write(MARK.ljust(BLOCK, b"\0"))
            f.flush()
            os.fsync(f.fileno())
        if new(path):
            raise Failed("the disk of the logins still says that it is new")


def answer(key):
    """What the PC is told, and why where the disk is not open."""
    try:
        open_with(key)
    except Unreadable as e:
        return b"unreadable\n", str(e)
    except (Failed, OSError) as e:
        return b"failed\n", str(e)
    return b"opened\n", None


def said(stream):
    """The key of a holder, or None for whoever says something else."""
    got = b""
    while len(got) < len(HELLO) + KEY:
        more = stream.recv(len(HELLO) + KEY - len(got))
        if not more:
            return None
        got += more
    return got[len(HELLO):] if got.startswith(HELLO) else None


def main():
    with socket.socket(socket.AF_VSOCK, socket.SOCK_STREAM) as port:
        port.bind((socket.VMADDR_CID_ANY, PORT))
        port.listen(1)
        port.settimeout(WAIT)
        while True:
            stream, (cid, _) = port.accept()
            with stream:
                stream.settimeout(SAY)
                try:
                    key = said(stream) if cid == socket.VMADDR_CID_HOST else None
                except OSError:
                    key = None
                if key is None:
                    continue
                word, why = answer(key)
                stream.sendall(word)
                return why


if __name__ == "__main__":
    try:
        sys.exit(main())
    except OSError as e:
        sys.exit("the PC gave no key: %s" % e)
