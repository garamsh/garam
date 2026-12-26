"""What the engine's stand-in does with an API key, in its sandbox.

model.py <words> asks the model for one answer of that many words, and
beside it for a short one every second until the long one ends. Each
word goes to lines.txt and each short answer to short.txt.
"""

import json
import os
import sys
import threading
import time
import urllib.error
import urllib.request

lock = threading.Lock()
over = threading.Event()


def note(name, text):
    with lock, open(name, "a") as f:
        f.write(text + "\n")


def ask(words):
    said = [{"role": "user", "content": f"say {words}"}]
    body = {"model": "claude-haiku-5-5", "max_tokens": 1000, "stream": True, "messages": said}
    headers = {"Content-Type": "application/json", "anthropic-version": "2023-06-01"}
    headers["Authorization"] = "Bearer " + os.environ["ANTHROPIC_AUTH_TOKEN"]
    url = os.environ["ANTHROPIC_BASE_URL"] + "/v1/messages"
    request = urllib.request.Request(url, json.dumps(body).encode(), headers)
    with urllib.request.urlopen(request, timeout=600) as answer:
        for line in answer:
            if line.startswith(b"data:"):
                event = json.loads(line[5:])
                if event["type"] == "content_block_delta":
                    yield event["delta"]["text"].strip()


def why(error):
    body = error.read()[:200] if isinstance(error, urllib.error.HTTPError) else b""
    return f"{error!r} {body.decode(errors='replace')}"


def short():
    while not over.is_set():
        try:
            note("short.txt", "ok" if list(ask(1)) == ["word-1"] else "cut")
        except OSError as error:
            note("short.txt", why(error))
        time.sleep(1)


beside = threading.Thread(target=short)
beside.start()
words = []
try:
    for word in ask(int(sys.argv[1])):
        words.append(word)
        note("lines.txt", word)
        text = {"type": "text", "text": word}
        print(json.dumps({"type": "assistant", "message": {"content": [text]}}), flush=True)
except OSError as error:
    note("short.txt", "the long answer: " + why(error))
over.set()
beside.join()
result = {"type": "result", "subtype": "success", "is_error": False, "result": " ".join(words)}
print(json.dumps(result), flush=True)
