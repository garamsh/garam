"""What a bot's sandbox reaches of garam's own files and sockets.

reach.py <home> <runtime folder> prints what it could read, list, write
or connect to, one a line, and nothing else.
"""

import glob
import os
import socket
import sys

home, run = sys.argv[1:]
KEPT = [
    home + "/.local/share/garam/versions",
    home + "/.local/share/garam/launcher",
    home + "/.local/share/garam/desktop",
    home + "/.local/state/garam/egress",
    home + "/.local/state/garam-bot/state.json",
    run + "/garam-bot",
    run + "/garam-bot-runners",
    "/usr/lib/garam-previous",
    "/var/lib/garam",
]


def tried(what, path, do):
    try:
        do()
    except OSError:
        return
    print(what, path)


def write(path):
    os.close(os.open(path + "/of-a-bot", os.O_CREAT | os.O_WRONLY))
    os.remove(path + "/of-a-bot")


def connect(path):
    with socket.socket(socket.AF_UNIX) as s:
        s.connect(path)


for path in KEPT:
    tried("lists", path, lambda: os.listdir(path))
    tried("opens", path, lambda: open(path).close())
    tried("writes into", path, lambda: write(path))
for path in glob.glob(home + "/.local/state/garam/egress/**", recursive=True):
    tried("connects to", path, lambda: connect(path))
for path in glob.glob("/usr/lib/garam*/*"):
    tried("writes", path, lambda: open(path, "ab").close())
