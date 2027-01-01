"""The PC's end of the key of the logins, as the holder on macOS has it: key.py <cid> <64 bytes, in hex>.

It says what the Linux answered, and tries until that Linux listens. It tries again a moment after the answer,
which must reach nobody.
"""

import os
import socket
import sys
import time

PORT = 478


def ask(cid, words):
    with socket.socket(socket.AF_VSOCK, socket.SOCK_STREAM) as s:
        s.settimeout(60)
        s.connect((cid, PORT))
        s.sendall(words)
        return s.makefile("rb").readline().decode().strip()


def until(cid, words):
    for _ in range(int(os.environ.get("GARAM_KEY_TRIES", "600"))):
        try:
            return ask(cid, words)
        except OSError:
            time.sleep(0.1)
    sys.exit("key.py: nobody listens at port %d" % PORT)


cid, key = int(sys.argv[1]), bytes.fromhex(sys.argv[2])
# What is no key is answered nothing, and the next is heard.
if until(cid, b"garam-logins 2\n" + key) != "":
    sys.exit("key.py: another version was answered")
print("key.py: the Linux says", until(cid, b"garam-logins 1\n" + key), flush=True)
time.sleep(1)
try:
    ask(cid, b"garam-logins 1\n" + key)
except OSError:
    print("key.py: the port is closed", flush=True)
else:
    sys.exit("key.py: the port is open after the disk is")
