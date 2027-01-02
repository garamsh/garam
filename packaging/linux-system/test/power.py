#!/usr/bin/python3
"""Presses the power button of the machine boot.sh started, as the holder of a Mac does to turn it off.

    power.py <QMP socket> <console>

The button is pressed once the guest has said GARAM-TEST PASS, and again every 5 s, as the holder does.
It ends well where the machine ends, and quits the machine, and fails, where it still runs after LIMIT.
"""

import json
import select
import socket
import sys
import time

LIMIT, AGAIN = 240, 5


def main(path, console):
    qmp = socket.socket(socket.AF_UNIX)
    for _ in range(600):
        try:
            qmp.connect(path)
            break
        except OSError:
            time.sleep(0.1)
    else:
        sys.exit("power.py: QEMU does not listen")

    def say(command):
        try:
            qmp.sendall(json.dumps({"execute": command}).encode() + b"\n")
        except OSError:
            pass

    say("qmp_capabilities")
    first = pressed = None
    while True:
        # What QEMU says is read and left; the end of it is the end of the machine.
        if select.select([qmp], [], [], 1)[0]:
            try:
                if not qmp.recv(4096):
                    return
            except OSError:
                return
        now = time.monotonic()
        if first is None:
            try:
                with open(console, "rb") as f:
                    if not any(line.startswith(b"GARAM-TEST PASS") for line in f):
                        continue
            except FileNotFoundError:
                continue
            first = now
        if now - first > LIMIT:
            say("quit")
            # QEMU leaves a command unread whose sender is gone, so this
            # waits for QEMU's own end of it.
            try:
                while qmp.recv(4096):
                    pass
            except OSError:
                pass
            sys.exit("power.py: the machine did not turn off within %d s of its power button" % LIMIT)
        if pressed is None or now - pressed >= AGAIN:
            say("system_powerdown")
            pressed = now


if __name__ == "__main__":
    main(*sys.argv[1:])
