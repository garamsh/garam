"""What a scene does and reads in the VM: the daemon's API, the app's
window through its accessibility tree, and the processes of a bot.

    pc.py <verb> <argument>...

A verb that finds something else than it was told ends with 1 and says
what it found.
"""

import glob
import http.client
import json
import os
import pty
import re
import select
import signal
import socket
import sqlite3
import subprocess
import sys
import time

HOME = os.environ["HOME"]
RUN = os.environ["XDG_RUNTIME_DIR"]
STATE = HOME + "/.local/state/garam-bot"
EGRESS = HOME + "/.local/state/garam/egress"
KEPT = HOME + "/kept.json"
API = "bot.garam.sh/v1alpha1"
# The programs whose processes an update leaves alone.
OF_A_BOT = {"garam-bot": "workspace-runner", "claude-adapter": "", "python3": "model.py", "sluice": ""}


def fail(*what):
    print("NOT SO:", *what, flush=True)
    sys.exit(1)


def say(*what):
    print("  ", *what, flush=True)


def until(limit, what, look, but=lambda: ""):
    """Looks until look answers something, for at most limit seconds.

    but says how it is where it did not.
    """
    end = time.time() + float(limit)
    while True:
        found = look()
        if found:
            return found
        if time.time() > end:
            fail(f"{what}, after {limit} s", but())
        time.sleep(0.2)


# The daemon.


class Daemon(http.client.HTTPConnection):
    def connect(self):
        self.sock = socket.socket(socket.AF_UNIX)
        self.sock.settimeout(60)
        self.sock.connect(RUN + "/garam-bot/api.sock")


def call(method, path, body=None):
    api = Daemon("daemon")
    raw = None if body is None else json.dumps(body)
    api.request(method, "/daemon/v1alpha1" + path, raw, {"Content-Type": "application/json"})
    answer = api.getresponse()
    return answer.status, json.loads(answer.read() or b"{}")


def patient(method, path, body=None):
    """A call that waits for a daemon that is being replaced."""

    def once():
        try:
            return call(method, path, body)
        except (OSError, http.client.HTTPException):
            return None

    return until(60, "the daemon answers", once)


def done(method, path, body=None):
    status, answer = patient(method, path, body)
    if status >= 400:
        fail(method, path, status, answer)
    return answer


def daemon():
    """The daemon answers."""
    patient("GET", "/logins")


def unit(name, field):
    show = ["systemctl", "--user", "show", "-P", field, name]
    # The person's manager answers nothing for a moment while a package has it start anew.
    return subprocess.run(show, capture_output=True, text=True, check=False).stdout.strip()


def signed_in():
    """Signs the engine's stand-in in and makes two bots that work."""
    at = "/logins/claude-code/session"
    session = done("POST", at, {})["session"]
    state = re.search("state=([^&]*)", session["url"])[1]
    done("POST", at + "/code", {"id": session["id"], "code": "made-up#" + state})
    ends = lambda: done("GET", "/logins/claude-code")["session"]["state"] in ("succeeded", "failed")
    until(60, "the sign-in ends", ends)
    session = done("GET", "/logins/claude-code")["session"]
    if session["state"] != "succeeded":
        fail("the sign-in", session)
    for name in "words", "tools":
        bot(name)


def bot(name, runs_in="standard"):
    """Makes a bot that works on the login, in a workspace of that class."""
    spec = {"persona": {"role": "Helper"}}
    spec["agent"] = {"harness": "claude-code", "auth": "subscription", "model": "claude-haiku-5-5"}
    template = {"class": runs_in, "lifetime": "Bot"}
    spec["workspaces"] = [{"name": "main", "template": template}]
    made = {"apiVersion": API, "kind": "Bot", "metadata": {"name": name}, "spec": spec}
    done("PUT", "/objects/Bot/" + name, made)


def bots():
    """Prints the bots' names."""
    print(*[b["object"]["metadata"]["name"] for b in done("GET", "/objects/Bot")["items"]])


def written(name):
    """The files of that name in the bots' folders, by their folders."""
    found = {}
    for path in glob.glob(STATE + "/host-sandbox/**/" + name, recursive=True):
        with open(path) as f:
            found[path] = f.read().splitlines()
    return found


def ask(bot, message, *what):
    """Sends a bot a message, and waits until it wrote something of that one's, in its own folder."""
    done("PUT", f"/objects/Bot/{bot}/messages/{message}", {"content": " ".join(what)})
    wrote = lambda: any(lines and f"/tasks/{message}/" in path for path, lines in written("lines.txt").items())
    until(90, f"{bot} works", wrote, lambda: call("GET", f"/objects/Bot/{bot}/messages/{message}"))


def at_work(bot, message):
    """The bot is writing that message's lines now."""
    lines = lambda: [lines for path, lines in written("lines.txt").items() if f"/tasks/{message}/" in path]
    before = lines()
    grew = lambda: any(lines()) and lines() != before
    until(120, f"{bot} is at work on {message}", grew, lambda: call("GET", f"/objects/Bot/{bot}/messages/{message}"))


def answered(bot, message, word, n, limit=300):
    """The answer came whole, and its n lines were written once and in order."""

    def ends():
        state = done("GET", f"/objects/Bot/{bot}/messages/{message}")
        return state if state["state"] == "done" else None

    state = until(limit, f"{bot} is done with {message}", ends)
    want = [f"{word}-{i}" for i in range(1, int(n) + 1)]
    wrote = [lines[-len(want) :] for lines in written("lines.txt").values()]
    if want not in wrote:
        fail("the lines of", bot, [lines[-3:] for lines in wrote])
    text = "tool done" if word == "tool" else " ".join(want)
    if state.get("result", "").split() != text.split():
        fail("the answer of", bot, state)
    say(f"{bot} did {message}: {n} lines, once each and in order")


def replies(bot, message, want, *what):
    """The bot, whose files may lie in no folder of this PC's, answers what with want."""
    path = f"/objects/Bot/{bot}/messages/{message}"
    done("PUT", path, {"content": " ".join(what)})

    def ends():
        state = done("GET", path)
        return state if state["state"] == "done" else None

    state = until(300, f"{bot} is done with {message}", ends, lambda: call("GET", path))
    if state.get("result", "").split() != want.split():
        fail("the answer of", bot, state)
    say(f"{bot} did {message}: {want}")


def kept(bot, message, want):
    """The daemon holds that finished message with its answer still."""
    state = done("GET", f"/objects/Bot/{bot}/messages/{message}")
    if state["state"] != "done" or state.get("result", "").split() != want.split():
        fail("the finished message of", bot, state)
    say(f"{message} of {bot} is there still")


def reaches_nothing(bot):
    """A bot that looks for garam's own files and sockets reaches none."""
    message = f"look-{int(time.time())}"
    ask(bot, message, "look around", HOME, RUN)
    look = lambda: done("GET", f"/objects/Bot/{bot}/messages/{message}")
    state = until(60, f"{bot} looked", lambda: look() if look()["state"] == "done" else None)
    if state.get("result") != "reached: nothing":
        fail(bot, state)
    say(bot, "reaches nothing of garam's")


def shorts():
    """Every short answer that a bot asked for beside the long one came."""
    lines = [line for file in written("short.txt").values() for line in file]
    if not lines or set(lines) != {"ok"}:
        fail(len(lines), "short answers, of which failed", [line for line in lines if line != "ok"][:5])
    say(len(lines), "short answers came beside the long ones")


# Processes.


def processes():
    """The processes of the person: pid, command, start, unit, program."""
    for folder in glob.glob("/proc/[0-9]*"):
        try:
            if os.stat(folder).st_uid != os.getuid():
                continue
            with open(folder + "/cmdline") as f:
                command = f.read().split("\0")
            with open(folder + "/stat") as f:
                begun = f.read().rsplit(")", 1)[1].split()[19]
            with open(folder + "/cgroup") as f:
                group = f.read().strip().rsplit("/", 1)[-1]
        except OSError:
            continue
        try:
            program = os.readlink(folder + "/exe")
        except OSError:
            program = ""
        yield int(folder[6:]), command, begun, group, program


def of_bots(gateway=True):
    found = {}
    for pid, command, begun, group, program in processes():
        if not (group.startswith("garam-bot-runner@") or gateway and ("sluice" in program or "egress-keeper" in command)):
            continue
        name = os.path.basename(command[0])
        # What a shell sleeps is over each second, in its sandbox.
        if name not in ("sleep", ""):
            found[f"{pid} {begun}"] = f"{name} {' '.join(command[1:3])[:40]} in {group}"
    return found


def keep(but=""):
    """Notes the processes of the bots' sandboxes, and of the gateway but where told not to."""
    found = of_bots(gateway=but != "but-the-gateway")
    if not found:
        fail("no process of a bot runs")
    with open(KEPT, "w") as f:
        json.dump(found, f)


def same():
    """Those are there still, each the one it was."""
    with open(KEPT) as f:
        kept = json.load(f)
    now = of_bots()
    gone = [name for pid, name in kept.items() if pid not in now]
    if gone:
        fail("gone are", gone)
    say(len(kept), "processes of the bots go on")


def none_left():
    """No process of a bot is left."""
    until(200, "every process of a bot ended", lambda: not of_bots())
    say("no process of a bot is left")


def gateways(n, limit=60):
    """So many keepers of the egress gateway run, once those without use ended."""
    n = int(n)
    keepers = lambda: [c for _, c, _, _, _ in processes() if "egress-keeper" in c]
    until(limit, f"{n} keepers run", lambda: len(keepers()) == n)
    say(n, "keeper of the gateway runs" if n == 1 else "keepers of the gateway run")


def token_answer():
    """The app answers what the gateway asks for a token with, once no keeper is there."""
    at = HOME + "/.local/state/garam/egress/sock/token-broker"
    ask = ["curl", "-sS", "-m", "20", "--unix-socket", at, "--http2-prior-knowledge", "-D", "-", "-o", "/dev/null"]
    ask += ["-H", "content-type: application/grpc", "-H", "te: trailers", "--data-binary", "@-"]
    ask += ["http://broker/sluice.token.v1.TokenBroker/IssueToken"]
    # A question that names no connection, which the app refuses.
    answer = subprocess.run(ask, input=bytes(5), capture_output=True)
    said = answer.stdout.decode()
    status = re.search(r"^grpc-status: (\d+)", said, re.M)
    if not status or status[1] in ("0", "12", "14"):
        fail("the answer to the gateway's question", said, answer.stderr.decode())
    say("the app answers the gateway's question for a token")


def memory():
    """Prints what each keeper and its gateway take."""
    for pid, command, _, _, program in processes():
        if "egress-keeper" in command or "sluice" in program:
            with open(f"/proc/{pid}/smaps_rollup") as f:
                pss = re.search(r"^Pss: +(\d+) kB", f.read(), re.M)[1]
            say(os.path.basename(command[0]), command[1][:14], int(pss) // 1024, "MiB")


# What runs.


def apps():
    """The apps that run and show a window or will: pid and program."""
    found = {}
    for pid, command, _, _, program in processes():
        if re.search(r"/garam-desktop[^/]*$", program) and "egress-keeper" not in command:
            found[pid] = program
    return found


def version_of(program):
    """Whose file that is: the folder of one that a package replaced says another's."""
    if program.endswith(" (deleted)"):
        return "one that is replaced"
    with open(os.path.dirname(program) + "/update.json") as f:
        return json.load(f)["version"]


def installed():
    """Prints the package's version."""
    with open("/usr/lib/garam/update.json") as f:
        print(json.load(f)["version"])


def runs(version, daemon_too="", limit=90):
    """One app runs, and the daemon: both of that version, or the daemon of its own, and a window shows."""
    now, want = [], [version, daemon_too or version]

    def both():
        now[:] = [version_of(p) for p in apps().values()]
        pid = int(unit("garam-bot-daemon", "MainPID") or 0)
        now.append(version_of(os.readlink(f"/proc/{pid}/exe")) if pid else "no daemon")
        return now == want

    end = time.time() + float(limit)
    while not both_or_none(both):
        if time.time() > end:
            fail("the app and the daemon are", want, "but", now)
        time.sleep(0.3)
    daemon()
    until(30, "the window shows", lambda: any(role == "button" for _, role, _ in shown()))
    say("the app and the daemon are", " and ".join(dict.fromkeys(want)))


def both_or_none(look):
    try:
        return look()
    except OSError:
        return False


# The window.


def atspi():
    import gi

    gi.require_version("Atspi", "2.0")
    from gi.repository import Atspi, GLib

    return Atspi, GLib


def shown():
    """Every named or written part of the app's window."""
    Atspi, GLib = atspi()

    def walk(node, depth):
        if node is None or depth > 60:
            return
        yield node
        for i in range(node.get_child_count()):
            try:
                yield from walk(node.get_child_at_index(i), depth + 1)
            except GLib.Error:
                continue

    desktop = Atspi.get_desktop(0)
    desktop.clear_cache()
    try:
        for i in range(desktop.get_child_count()):
            app = desktop.get_child_at_index(i)
            if app is None or "garam" not in (app.get_name() or ""):
                continue
            for node in walk(app, 0):
                name = node.get_name() or ""
                try:
                    name = name or Atspi.Text.get_text(node, 0, -1)
                except GLib.Error:
                    pass
                if name:
                    yield node, node.get_role_name().replace("push button", "button"), name
    except GLib.Error:
        return


def window():
    """Prints the window."""
    for _, role, name in shown():
        print(role, "|", name[:120].replace("\n", " / "))


def see(*words, limit=60):
    """The window shows those words."""
    text = " ".join(words)
    until(limit, f"the window shows {text!r}", lambda: any(text in name for _, _, name in shown()))
    say("the window shows:", text)


def press(*words, limit=60):
    """Presses the button of that name."""
    Atspi, _ = atspi()
    name = " ".join(words)
    named = lambda: [node for node, role, n in shown() if n == name and role in ("button", "link")]
    node = until(limit, f"there is a button {name!r}", named)[0]
    Atspi.Action.do_action(node, 0)
    say("pressed:", name)


def field(name):
    found = [node for node, role, n in shown() if name in n and role in ("entry", "text")]
    return found[0] if found else None


def types(name, *words):
    """Types the words into the field whose name holds that one, as the keyboard does."""
    Atspi, _ = atspi()
    node = until(60, f"there is a field {name!r}", lambda: field(name))
    Atspi.Component.grab_focus(node)
    subprocess.run(["xdotool", "search", "--onlyvisible", "--name", "garam", "windowfocus"], check=True)
    subprocess.run(["xdotool", "type", "--delay", "20", " ".join(words)], check=True)
    holds(name, *words)


def holds(name, *words):
    """That field holds the words, and nothing more."""
    Atspi, _ = atspi()
    text = " ".join(words)
    said = lambda: (node := field(name)) and Atspi.Text.get_text(node, 0, -1).strip()
    until(30, f"{name!r} holds {text!r}", lambda: said() == text, said)
    say(f"{name!r} holds: {text}")


def visits(word, limit=60):
    """The process that visits the site gets such an answer from now on."""
    lines = lambda: [line for file in written("visits.txt").values() for line in file]
    before = len(lines())
    until(limit, f"a visit is {word!r}", lambda: word in lines()[before:], lambda: lines()[-3:])
    say("a visit is", word)


def visits_not(word):
    """Three visits in a row get another answer."""
    lines = lambda: [line for file in written("visits.txt").values() for line in file]
    before = len(lines())
    until(60, "three visits", lambda: len(lines()) >= before + 4)
    if word in lines()[before + 1 :]:
        fail("a visit is", word)
    say("no visit is", word + ":", lines()[-1])


def documents(n):
    """The app made the documents call-1 to call-<n>, once each, and answered every call."""
    want = [f"call-{i}" for i in range(1, int(n) + 1)]
    answers = lambda: [line for file in written("calls.txt").values() for line in file]
    until(240, f"{n} calls are made", lambda: len(answers()) >= len(want))
    if answers() != [w + " ok" for w in want]:
        fail("what the calls got", [a for a in answers() if not a.endswith(" ok")][:5], len(answers()))
    with sqlite3.connect(f"file:{HOME}/.local/share/garam/desktop/hub.db?mode=ro", uri=True) as hub:
        made = [title for (title,) in hub.execute("SELECT title FROM documents WHERE title LIKE 'call-%'")]
    if sorted(made) != sorted(want):
        fail("the documents", sorted(made))
    say(n, "calls of the hub's tool were answered, and each was done once")


def open_app():
    """Starts the app as the desktop does, in a scope of its own."""
    start = ["systemd-run", "--user", "--scope", "--quiet", "garam-desktop"]
    with open(HOME + "/app.log", "a") as log:
        subprocess.Popen(start, stdout=log, stderr=log, stdin=subprocess.DEVNULL, start_new_session=True)
    until(60, "the window shows", lambda: any(role == "button" for _, role, _ in shown()))


def close_app(how="TERM"):
    """Ends the app."""
    for pid in apps():
        os.kill(pid, getattr(signal, "SIG" + how))
    until(30, "the app ended", lambda: not apps())


def released(*versions):
    """Has the releases that the app looks for be those."""
    listed = [{"version": v, "prerelease": False, "files": [{"product": "garam"}]} for v in versions]
    with open(HOME + "/kit/dist/index.json", "w") as f:
        json.dump({"releases": listed}, f)


def looks():
    """Has the app look for a newer version, in its settings."""
    press("Settings")
    press("This computer")
    press("Check now")


def offered(version):
    """The app's notice offers the version, once the person had it look."""
    looks()
    see(f"garam {version} is ready on this PC", limit=180)
    press("Back")
    see("New version " + version)


def fails(*what):
    """Has a program of a version fail from now on: "<program> <version> <how>"."""
    with open(HOME + "/fault", "w") as f:
        f.write(" ".join(what) + "\n")


def tells(version, limit=60):
    """The window says that the version did not start, once the one before is back."""
    see(f"Version {version} didn’t start", limit=limit)


def record(part):
    with open(f"{HOME}/.local/share/garam/launcher/{part}/state.json") as f:
        return json.load(f)


def launcher():
    """Prints what the launcher wrote down."""
    for part in "garam-desktop", "garam-bot":
        try:
            print(part, json.dumps(record(part), indent=1))
        except OSError as error:
            print(part, error)


def stops_putting_back():
    """Starts the app, whose launcher puts the data back, and halts it in the middle of that."""
    # A database is copied whole, so one of this size gives the time to see it.
    copy = record("garam-desktop")["copies"][-1]
    large = f"{HOME}/.local/share/garam/launcher/garam-desktop/copies/{copy['id']}/desktop/large.db"
    if not os.path.exists(large):
        fail("the copy has no", large)
    app = subprocess.Popen(["garam-desktop"], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, start_new_session=True)
    end = time.time() + 30
    while not record("garam-desktop").get("restore"):
        if app.poll() is not None or time.time() > end:
            fail("the launcher was not seen putting the data back", record("garam-desktop"))
    app.send_signal(signal.SIGSTOP)
    restore = record("garam-desktop").get("restore")
    if not restore or restore["prepared"]:
        fail("the launcher was halted too late", restore)
    say("the launcher is halted as it puts the data back")


def undone(part, version, limit=0):
    """The launcher went back from that version, or does within the limit."""
    there = lambda: version in [r["version"] for r in record(part).get("refused") or []]
    until(limit, f"{part} {version} was undone", there, lambda: record(part))
    say(part, version, "was undone")


def undone_none():
    """The launcher went back from no version."""
    for part in "garam-desktop", "garam-bot":
        if record(part).get("refused"):
            fail(part, record(part)["refused"])


def versions():
    """Prints the versions that lie in the person's folder."""
    lie = os.listdir(HOME + "/.local/share/garam/versions")
    print(*sorted(v for v in lie if not v.startswith(".")))


def crash(part, how="KILL"):
    """Ends the app or the daemon as a fault of its own would, or halts it."""
    pids = list(apps()) if part == "garam-desktop" else [int(unit("garam-bot-daemon", "MainPID") or 0)]
    if not pids or not pids[0]:
        fail(part, "does not run")
    for pid in pids:
        os.kill(pid, getattr(signal, "SIG" + how))
    say(part, "was sent", how)


def daemon_after(version, limit=120):
    """The daemon answers, as that version."""

    def there():
        pid = int(unit("garam-bot-daemon", "MainPID") or 0)
        return pid and version_of(os.readlink(f"/proc/{pid}/exe")) == version and call("GET", "/logins")[0] == 200

    def quiet():
        try:
            return there()
        except (OSError, http.client.HTTPException):
            return False

    until(limit, f"the daemon is {version}", quiet)
    say("the daemon is", version)


def give_password(password="garam", limit=90):
    """Answers the question for an administrator's password as the person's desktop asks it."""
    (app,) = apps()
    agent, terminal = pty.fork()
    if agent == 0:
        os.execvp("pkttyagent", ["pkttyagent", "--process", str(app)])
    print("agent", flush=True)
    said = ""

    def says(what):
        nonlocal said
        if select.select([terminal], [], [], 0)[0]:
            said += os.read(terminal, 1000).decode()
        return what in said

    until(limit, "somebody asks for a password", lambda: says("assword:"), lambda: said)
    say("asked:", " ".join(said.split())[:300])
    os.write(terminal, (password + "\n").encode())
    until(limit, "the password is taken", lambda: says("AUTHENTICATION COMPLETE"), lambda: said)
    # The app goes once the version it asked for runs, and needs the answer until then.
    until(limit, "the app that asked is replaced", lambda: app not in apps())
    os.kill(agent, signal.SIGTERM)


# Verbs of names that python has already.
VERBS = {"open": open_app, "close": close_app, "give-password": give_password}

if __name__ == "__main__":
    verb = sys.argv[1]
    VERBS.get(verb, globals().get(verb.replace("-", "_")))(*sys.argv[2:])
