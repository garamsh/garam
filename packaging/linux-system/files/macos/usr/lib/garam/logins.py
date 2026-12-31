#!/usr/bin/python3 -I
"""Opens the disk of the logins with the key the PC gives once in a start (ADR-0477 decisions 38 and 39).

The initial RAM disk runs this in the system it opened, before any account or bot is there. The holder on the
PC connects to vsock port 478, says HELLO and the key, and is answered "opened" or "unreadable" in one line.
The port is closed after that. The key is in this process's memory and in the pipe to cryptsetup, and in the
kernel for as long as the disk is open.

A disk whose last block says that it is new, which the holder wrote as it made it, is made ready for the key,
and garam-data makes its file system. Any other disk that the key does not open is left as it is.
"""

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

# Neither udev nor a folder for cryptsetup's locks is there yet, and nobody else opens a disk.
CRYPTSETUP = ["/usr/sbin/cryptsetup", "--batch-mode", "--disable-locks"]
QUIET = {"PATH": "/usr/sbin:/usr/bin", "DM_DISABLE_UDEV": "1"}


def run(*command, key=None):
    """Whether command did what it is for. It is given the key on its standard input."""
    return subprocess.run(command, input=key or b"", env=QUIET, stdout=subprocess.DEVNULL).returncode == 0


def disk():
    """The disk the holder named so."""
    for serial in glob.glob("/sys/block/vd*/serial"):
        with open(serial) as f:
            if f.read().strip() == NAME:
                return "/dev/" + serial.split("/")[3]
    sys.exit("there is no disk " + NAME)


def new(path):
    """Whether the disk's last block says that it never held data."""
    with open(path, "rb") as f:
        # What was written through the opened disk is not in what was read of this one before.
        os.posix_fadvise(f.fileno(), 0, 0, os.POSIX_FADV_DONTNEED)
        f.seek(-BLOCK, os.SEEK_END)
        return f.read(BLOCK).rstrip(b"\0") == MARK


def open_with(key):
    path = disk()
    made = new(path)
    if made:
        # The key is random and as long as the cipher's own, so nothing is won by making a guess slow.
        if not run(*CRYPTSETUP, "luksFormat", "--type=luks2", "--cipher=aes-xts-plain64", "--key-size=512",
                   "--sector-size=4096", "--pbkdf=pbkdf2", "--pbkdf-force-iterations=1000", "--key-file=-", path, key=key):
            return False
    if not run(*CRYPTSETUP, "open", "--type=luks2", "--key-file=-", path, NAME, key=key):
        return False
    if made:
        # The last block of the disk is that of what is in it: one write says it there, for garam-data,
        # and takes it from the disk itself.
        with open(OPENED, "r+b") as f:
            f.seek(-BLOCK, os.SEEK_END)
            f.write(MARK.ljust(BLOCK, b"\0"))
            f.flush()
            os.fsync(f.fileno())
        if new(path):
            sys.exit("the disk of the logins still says that it is new")
    return True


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
                opened = open_with(key)
                stream.sendall(b"opened\n" if opened else b"unreadable\n")
                return opened


if __name__ == "__main__":
    try:
        if not main():
            sys.exit("the key does not open the disk of the logins")
    except OSError as e:
        sys.exit("the PC gave no key: %s" % e)
