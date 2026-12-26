"""Writes what an app hands root's helper: the signed list of a
release's packages and this PC's package.

    handed.py [--key <secret key>] [--changed] <folder of the release>
"""

import argparse
import base64
import glob
import json
import os
import subprocess
import sys
import tempfile

take = argparse.ArgumentParser()
take.add_argument("--key")
take.add_argument("--changed", action="store_true")
take.add_argument("folder")
args = take.parse_args()


def read(path):
    with open(path, "rb") as f:
        return f.read()


listed = read(args.folder + "/packages.json")
signatures = read(args.folder + "/packages.json.sig")
if args.key:
    with tempfile.TemporaryDirectory() as home:
        gpg = ["gpg", "--batch", "--quiet", "--homedir", home]
        subprocess.run([*gpg, "--import", args.key], check=True)
        signatures = subprocess.run([*gpg, "--detach-sign"], input=listed, capture_output=True, check=True).stdout
form = subprocess.run(["/usr/lib/garam/garam-install", "format"], capture_output=True, text=True, check=True).stdout
ends = {"deb": "*.deb", "rpm": "*.rpm", "arch": "*.zst", "archlinux": "*.zst"}[form.strip()]
(package,) = glob.glob(os.path.join(args.folder, ends))
held = bytearray(read(package))
if args.changed:
    held[len(held) // 2] ^= 1
said = {"statement": base64.b64encode(listed).decode(), "signatures": base64.b64encode(signatures).decode()}
sys.stdout.buffer.write(json.dumps(said).encode() + b"\n" + held)
