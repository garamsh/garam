"""Says one command to qemu's monitor on a unix socket."""

import socket
import sys

said = b""
with socket.socket(socket.AF_UNIX) as s:
    s.settimeout(5)
    s.connect(sys.argv[1])

    def until_prompt():
        got = b""
        while not got.endswith(b"(qemu) "):
            more = s.recv(65536)
            if not more:
                break
            got += more
        return got

    until_prompt()
    s.sendall(sys.argv[2].encode() + b"\n")
    if sys.argv[2] != "quit":
        until_prompt()
