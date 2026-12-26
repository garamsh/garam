"""Drags on a page of the app's window as a person does, with the mouse,
and reads what the page then holds.

The mouse is xdotool's, so the window is one of X11.
"""

import functools
import subprocess
import time

import pc

Atspi, GLib = pc.atspi()
WRITTEN = ["one alpha", "two bravo charlie", "three delta echo", "Heading words", "first item", "second item", "buy milk"]
KINDS = ("Text", "Heading 1", "Bulleted list", "To-do")


def x(*args):
    return subprocess.run(["xdotool", *map(str, args)], check=True, capture_output=True, text=True).stdout


def entries():
    return [node for node, role, name in pc.shown() if role == "entry" and name in KINDS]


def read(node):
    return Atspi.Text.get_text(node, 0, -1)


def lines():
    """The page's lines, once they stay as they are."""
    was, now = None, [read(node) for node in entries()]
    while was != now:
        time.sleep(0.4)
        was, now = now, [read(node) for node in entries()]
    return now


@functools.cache
def corner():
    """The screen's point at which the window's own part begins."""
    window = x("search", "--onlyvisible", "--name", "^garam$").split()[0]
    said = x("mousemove", "--window", window, 0, 0, "getmouselocation", "--shell")
    return tuple(int(line.split("=")[1]) for line in said.splitlines()[:2])


def on_screen(box):
    """A box of the window, as the screen counts."""
    left, top = corner()
    return box.x + left, box.y + top, box.width, box.height


def line(words):
    return next(node for node in entries() if words in read(node))


def box(words):
    return on_screen(Atspi.Component.get_extents(line(words), Atspi.CoordType.WINDOW))


def at(words, i=0):
    """Where the letter i past the start of the words begins."""
    node = line(words)
    i += read(node).index(words)
    last = i == len(read(node))
    left, top, width, height = on_screen(Atspi.Text.get_character_extents(node, i - last, Atspi.CoordType.WINDOW))
    return left + (width - 1 if last else 1), top + height // 2


def move(start, end, steps=14):
    for step in range(1, steps + 1):
        x("mousemove", *(a + (b - a) * step // steps for a, b in zip(start, end)))
        time.sleep(0.04)


def drag(start, end, key=None):
    """Takes up what is at start, and lets it go at end. A key is pressed before that."""
    x("mousemove", *start)
    time.sleep(0.4)
    x("mousedown", 1)
    time.sleep(0.3)
    move(start, end)
    time.sleep(0.5)
    if key:
        x("key", key)
        time.sleep(0.4)
    x("mouseup", 1)
    time.sleep(1)


def handle(words):
    """The handle in the page's margin, which shows once the mouse is on the line."""
    left, top, _, height = box(words)
    x("mousemove", left + 5, top + height // 2)
    time.sleep(0.3)
    return box("one alpha")[0] - 20, top + height // 2


def edge(words, below=False):
    left, top, _, height = box(words)
    return left + 150, top + (height - 4 if below else 4)


def words(has, start, end):
    """Selects those letters, and answers where the mouse takes them up."""
    a, b = at(has, start), at(has, end)
    x("mousemove", *a)
    time.sleep(0.2)
    x("mousedown", 1)
    move(a, b, 8)
    x("mouseup", 1)
    time.sleep(0.6)
    return (a[0] + b[0]) // 2, a[1]


def types(text):
    for letter in text:
        x("key", "Return") if letter == "\n" else x("type", "--delay", 0, "--", letter)
        time.sleep(0.06)


def holds(what, want):
    got = lines()
    if got != want:
        pc.fail(what, f"the page holds {got}, not {want}")
    pc.say(what)


def back(what, want):
    x("key", "ctrl+z")
    time.sleep(0.6)
    holds(f"{what}, and one Ctrl+Z takes it back alone", want)


def after(gone, instead):
    """The lines as written, with some of them others."""
    return [instead.get(text, text) for text in gone]


def pages():
    """The pages in the menu and where each is on the screen, from the top."""
    # WebKitGTK calls a tree's items sections at times.
    items = [(node, name) for node, role, name in pc.shown() if role in ("tree item", "section") and name != "Pages"]
    place = lambda node: on_screen(Atspi.Component.get_extents(node, Atspi.CoordType.WINDOW))
    return {name.split("\n")[0].split(" Page inside")[0]: place(node) for node, name in items}


def goes(page, near, below):
    """Drags a page in the menu to before or after another."""
    at = pages()
    (left, top, _, height), (_, there, _, _) = at[page], at[near]
    drag((left + 80, top + height // 2), (left + 80, there + (height - 3 if below else 3)))
    order = list(pages())
    if order.index(page) - order.index(near) != (1 if below else -1):
        pc.fail(f"{page} goes {'below' if below else 'above'} {near} in the menu", str(order))
    pc.say("a page goes", "down" if below else "up", "in the menu")


def write():
    pc.press("My documents")
    for title in "Other", "Drags":
        pc.press("New page")
        pc.until(20, "the page is new", lambda: "Untitled" in pages())
        time.sleep(1)
        # A new page's title has the keyboard.
        types(title)
        pc.until(20, f"the menu has the page {title}", lambda: title in pages())
    left, top, _, height = box("")
    x("mousemove", left + 30, top + height // 2, "click", 1)
    time.sleep(0.5)
    # An Enter on an empty item of a list ends the list.
    for text in ("one alpha\n", "two bravo charlie\n", "three delta echo\n", "# Heading words\n", "- first item\n", "second item\n\n", "[] buy milk"):
        types(text)
        time.sleep(0.4)
    holds("the page is written", WRITTEN)


def main():
    write()
    outside = (30, 30)

    goes("Drags", "Other", below=False)
    goes("Drags", "Other", below=True)

    drag(handle("second item"), edge("one alpha"))
    up = [WRITTEN[5], *WRITTEN[:5], WRITTEN[6]]
    holds("a line goes up by its handle", up)
    # The words written before the drag stay.
    back("a line goes up", WRITTEN)
    drag(handle("one alpha"), edge("second item", below=True))
    holds("a line goes down by its handle", [*WRITTEN[1:6], WRITTEN[0], WRITTEN[6]])
    back("a line goes down", WRITTEN)

    for what, has, start, end, to, want in (
        ("words go along their line", "two bravo charlie", 4, 10, ("two bravo charlie", 17), {"two bravo charlie": "two charliebravo "}),
        ("words go into another line", "two bravo charlie", 4, 10, ("three delta echo", 6), {"two bravo charlie": "two charlie", "three delta echo": "three bravo delta echo"}),
        ("words go into a heading", "three delta echo", 6, 12, ("Heading words", 8), {"three delta echo": "three echo", "Heading words": "Heading delta words"}),
        ("words go from a list to a to-do", "first item", 0, 6, ("buy milk", 4), {"first item": "item", "buy milk": "buy first milk"}),
        ("a whole line's words go into another", "one alpha", 0, 9, ("second item", 7), {"one alpha": "", "second item": "second one alphaitem"}),
    ):
        drag(words(has, start, end), at(*to))
        holds(what, after(WRITTEN, want))
        back(what, WRITTEN)

    drag(handle("second item"), edge("one alpha"), key="Escape")
    holds("Escape gives a line's drag up", WRITTEN)
    drag(words("two bravo charlie", 4, 10), at("three delta echo", 6), key="Escape")
    holds("Escape gives a drag of words up", WRITTEN)
    drag(words("two bravo charlie", 4, 10), outside)
    holds("words let go outside the window stay", WRITTEN)
    drag(handle("second item"), outside)
    holds("a line let go outside the window stays", WRITTEN)
    drag(words("two bravo charlie", 4, 10), at("three delta echo", 6))
    holds("words dragged after that go alone", after(WRITTEN, {"two bravo charlie": "two charlie", "three delta echo": "three bravo delta echo"}))
    back("words dragged after that", WRITTEN)

    x("mousemove", *at("buy milk", 8), "click", 1)
    time.sleep(0.5)
    types("!")
    time.sleep(1)
    x("key", "ctrl+z")
    time.sleep(0.6)
    if lines() == [*WRITTEN[:6], "buy milk!"]:
        pc.fail("Ctrl+Z takes back writing", str(lines()))
    pc.say("Ctrl+Z takes back writing")
    x("key", "ctrl+shift+z")
    time.sleep(0.6)
    holds("Ctrl+Shift+Z writes it again", [*WRITTEN[:6], "buy milk!"])


if __name__ == "__main__":
    main()
