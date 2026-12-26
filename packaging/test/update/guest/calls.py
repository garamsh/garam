"""The engine's stand-in at the hub's tool: one call after another.

calls.py <mcp config> <n> has the app make n documents, named call-1 to
call-<n>, and writes what each call got to calls.txt.
"""

import json
import sys
import time
import urllib.error
import urllib.request

with open(sys.argv[1]) as f:
    server = json.load(f)["mcpServers"]["hub"]


def make(i):
    given = {"title": f"call-{i}", "format": "txt", "content": f"The document of call {i}."}
    params = {"name": "create_document", "arguments": given}
    body = json.dumps({"jsonrpc": "2.0", "id": i, "method": "tools/call", "params": params}).encode()
    headers = {"Content-Type": "application/json", "Accept": "application/json, text/event-stream"}
    headers["Mcp-Protocol-Version"] = "2025-06-18"
    try:
        with urllib.request.urlopen(urllib.request.Request(server["url"], body, headers), timeout=600) as answer:
            said = answer.read().decode()
    except urllib.error.HTTPError as error:
        return f"{error!r} {error.read()[:200]!r}"
    except OSError as error:
        return repr(error)
    for line in said.splitlines():
        if line.startswith("data:"):
            said = line[5:]
    got = json.loads(said)
    if "error" in got or got["result"].get("isError"):
        return said[:300]
    return "ok"


for i in range(1, int(sys.argv[2]) + 1):
    got = make(i)
    with open("calls.txt", "a") as f:
        f.write(f"call-{i} {got}\n")
    with open("lines.txt", "a") as f:
        f.write(f"call-{i}\n")
    time.sleep(0.5)
