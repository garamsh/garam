"""What the engine's stand-in does with a secret of a site, in its sandbox.

visit.py <seconds> asks the site once a second, each time on a new
connection. It reads the CAs it trusts once, as it starts, as most
programs do. How each visit went goes to visits.txt.
"""

import json
import ssl
import sys
import time
import urllib.error
import urllib.request

opener = urllib.request.build_opener(urllib.request.HTTPSHandler(context=ssl.create_default_context()))


def visit():
    try:
        opener.open("https://api.anthropic.com/", timeout=10)
        return "ok"
    except urllib.error.HTTPError:
        # The stand-in has no page, and says so itself.
        return "ok"
    except OSError as error:
        return "not trusted" if "CERTIFICATE_VERIFY_FAILED" in str(error) else f"refused: {error}"


for _ in range(int(sys.argv[1])):
    with open("visits.txt", "a") as f:
        f.write(visit() + "\n")
    with open("lines.txt", "a") as f:
        f.write("visit\n")
    time.sleep(1)
print(json.dumps({"type": "result", "subtype": "success", "is_error": False, "result": "visited"}), flush=True)
