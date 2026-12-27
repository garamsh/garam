import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import {
  forgetHanded,
  handsFull,
  onHand,
  onHandedChange,
  pack,
  putHanded,
  restore,
  snapshot,
  takeHanded,
  unpack,
  useBusyHands,
  useHanded,
} from "../use-handed";
import { forgetHeld, HeldFor, useHeld, useHeldAct } from "../use-held";

afterEach(() => {
  cleanup();
  forgetHeld();
  forgetHanded();
  vi.restoreAllMocks();
});

// To the window that takes this one's place, whose memory is its own.
async function next() {
  const text = await pack(snapshot());
  cleanup();
  forgetHeld();
  forgetHanded();
  restore(unpack(text));
}

function Page({ id = "a" }: { id?: string }) {
  const [text, setText] = useHanded(`note ${id}`, "");
  const [draft, setDraft] = useHeld({ org: "", screen: "chat" }, "");
  return (
    <>
      <input
        aria-label="note"
        value={text}
        onChange={(e) => setText(e.target.value)}
      />
      <input
        aria-label="draft"
        value={draft}
        onChange={(e) => setDraft(e.target.value)}
      />
    </>
  );
}

const shown = () =>
  render(
    <HeldFor account="ada">
      <Page />
    </HeldFor>,
  );
const type = (label: string, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
const reads = (label: string) =>
  screen.getByLabelText<HTMLInputElement>(label).value;

test("the next window opens on what was typed in this one, held or not", async () => {
  shown();
  type("note", "half a wo");
  type("draft", "hello, b");
  await next();
  const { unmount } = shown();
  expect(reads("note")).toBe("half a wo");
  expect(reads("draft")).toBe("hello, b");
  unmount();
  shown();
  expect(reads("note")).toBe("");
});

test("what no screen has shown yet goes on to the window after that", async () => {
  shown();
  type("note", "x");
  await next();
  await next();
  shown();
  expect(reads("note")).toBe("x");
});

test("each kind of value comes out as it went in", async () => {
  const file = new File(["안녕\0"], "a.txt", {
    type: "text/plain",
    lastModified: 5,
  });
  const value = {
    set: new Set(["a"]),
    map: new Map([["k", { deep: [1, null, undefined] }]]),
    date: new Date(7),
    tagged: { "~": "set", other: 1 },
    none: undefined,
  };
  const off = [onHand("v", () => value), onHand("f", () => [file])];
  await next();
  off.forEach((one) => one());
  expect(takeHanded("v")).toEqual(value);
  const [got] = takeHanded<File[]>("f")!;
  expect([got.name, got.type, got.lastModified]).toEqual([
    "a.txt",
    "text/plain",
    5,
  ]);
  expect(new TextDecoder().decode(await got.arrayBuffer())).toBe("안녕\0");
  expect(takeHanded("v")).toBeUndefined();
});

test("a part that cannot go along is left out, and its words are not logged", async () => {
  const said = vi.spyOn(console, "error").mockImplementation(() => {});
  const off = [
    onHand("bad id", () => ({ secret: "words", run: () => {} })),
    onHand("good", () => 1),
  ];
  const text = await pack(snapshot());
  off.forEach((one) => one());
  expect(JSON.stringify(said.mock.calls)).not.toContain("words");
  const shot = unpack(text);
  expect(shot.get("good")).toBe(1);
  expect(shot.has("bad id")).toBe(false);
});

test("what another version wrote is read as far as it can be", () => {
  vi.spyOn(console, "error").mockImplementation(() => {});
  expect(unpack("{").size).toBe(0);
  expect(unpack('{"a":1}').size).toBe(0);
  const shot = unpack('[["a",{"~":"later"}],["b",2],3]');
  expect([...shot]).toEqual([["b", 2]]);
  restore(new Map([["held", { values: "odd" }]]));
});

test("a dialog, an act on its way and a sign-in fill the hands", async () => {
  expect(handsFull()).toBe(false);
  const dialog = document.createElement("div");
  dialog.setAttribute("role", "dialog");
  dialog.dataset.state = "open";
  document.body.append(dialog);
  expect(handsFull()).toBe(true);
  dialog.remove();

  function SignsIn({ is }: { is: boolean }) {
    useBusyHands(is);
    return null;
  }
  const { rerender } = render(<SignsIn is />);
  expect(handsFull()).toBe(true);
  rerender(<SignsIn is={false} />);
  expect(handsFull()).toBe(false);

  let sent = () => {};
  function Sends() {
    const [, act] = useHeldAct({ org: "", screen: "send" });
    return (
      <button
        onClick={() =>
          act(
            () => new Promise<void>((done) => (sent = done)),
            () => "",
          )
        }
      >
        send
      </button>
    );
  }
  render(
    <HeldFor account="ada">
      <Sends />
    </HeldFor>,
  );
  fireEvent.click(screen.getByText("send"));
  expect(handsFull()).toBe(true);
  await next();
  expect(handsFull()).toBe(false);
  sent();
});

test("tells what the person changes and nothing put from outside", () => {
  const heard = vi.fn();
  const off = onHandedChange(heard);
  render(<Page />);
  const note = () => screen.getByLabelText<HTMLInputElement>("note");

  fireEvent.change(note(), { target: { value: "typed" } });
  expect(heard.mock.calls).toEqual([["note a", "typed"]]);

  heard.mockClear();
  act(() => putHanded("note a", "from outside"));
  expect(note().value).toBe("from outside");
  expect(heard).not.toHaveBeenCalled();

  // The person's change back to what they had typed is theirs.
  fireEvent.change(note(), { target: { value: "typed" } });
  expect(heard.mock.calls).toEqual([["note a", "typed"]]);
  off();
});

test("gives a part not up yet what was put for it, and tells nothing", () => {
  const heard = vi.fn();
  const off = onHandedChange(heard);
  putHanded("note a", "waiting");

  render(<Page />);

  expect(screen.getByLabelText<HTMLInputElement>("note").value).toBe("waiting");
  expect(heard).not.toHaveBeenCalled();
  off();
});
