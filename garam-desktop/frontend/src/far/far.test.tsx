import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  renderHook,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import type * as app from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type { RemoteFarCalls } from "../core/remote";
import { FarConversation } from "./FarConversation";
import { FarPlace } from "./FarFace";
import { FarLost } from "./FarLost";
import { farID, isolated, useFars } from "./useFars";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

const bot = {
  ID: "haru",
  Name: "Haru",
  Chat: "c1",
  Look: "",
  Unread: 0,
} as app.RemoteFarBot;

const of = (On: boolean) => ({
  id: farID("pc1", bot.ID),
  pc: { ID: "pc1", Name: "Study PC", On } as app.RemoteFarPC,
  bot,
});

const chat = (over: Partial<app.RemoteFarChat>): app.RemoteFarChat =>
  ({
    Items: [],
    Older: false,
    Working: false,
    Doing: "",
    Wrote: [],
    ...over,
  }) as app.RemoteFarChat;

const calls = (held: app.RemoteFarChat) =>
  ({
    open: vi.fn(async () => held),
    held: vi.fn(async () => held),
    write: vi.fn(async () => {}),
    takeBack: vi.fn(async () => {}),
    answer: vi.fn(async () => {}),
    read: vi.fn(async () => {}),
    show: vi.fn(async () => {}),
    onChange: () => () => {},
  }) as unknown as RemoteFarCalls;

// A sentence with a name in it is in more than one element.
const said = (text: string) => (_: string, element: Element | null) =>
  ["SPAN", "P"].includes(element?.tagName ?? "") &&
  element?.textContent === text;

const word = (State: string) =>
  ({
    ID: "w1",
    Card: "",
    Pick: "",
    Text: "shop names only",
    State,
    Reason: "",
    At: 1,
  }) as app.RemoteFarWrote;

test("holds what is said to a PC that is off, and takes it back", async () => {
  const far = calls(chat({ Wrote: [word("waiting")] }));
  render(
    <FarConversation calls={far} of={of(false)} draft="" setDraft={() => {}} />,
  );

  expect(
    await screen.findByText(said("Sends when Study PC is on")),
  ).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Undo" }));
  expect(far.takeBack).toHaveBeenCalledWith("pc1", "w1");
});

test("shows nothing of what was taken back, and attaches nothing", async () => {
  const far = calls(chat({ Wrote: [word("taken_back")] }));
  render(
    <FarConversation calls={far} of={of(true)} draft="" setDraft={() => {}} />,
  );

  await waitFor(() => expect(far.open).toHaveBeenCalled());
  expect(screen.queryByText("shop names only")).toBeNull();
  expect(screen.queryByRole("button", { name: /attach/i })).toBeNull();
});

test("says what is written to the bot of that chat", async () => {
  const far = calls(chat({}));
  render(
    <FarConversation
      calls={far}
      of={of(true)}
      draft="hello"
      setDraft={() => {}}
    />,
  );

  fireEvent.submit(screen.getByRole("textbox").closest("form")!);
  await waitFor(() =>
    expect(far.write).toHaveBeenCalledWith("pc1", "c1", "haru", "hello"),
  );
});

test("answers a card only where this PC may", async () => {
  const card = (Here: boolean) =>
    chat({
      Items: [
        {
          ID: "m1",
          Place: 1,
          Mine: false,
          At: 1,
          Text: "May I?",
          Cut: false,
          Files: 0,
          Kept: false,
          Quoted: "",
          Card: {
            ID: "k1",
            Title: "",
            Text: "Send the file?",
            Facts: [],
            Buttons: [{ Const: "yes", Title: "Allow", Note: "" }],
            Digest: "d",
            Open: true,
            Here,
            Pick: "",
          },
        } as unknown as app.RemoteFarItem,
      ],
    });
  const there = calls(card(false));
  render(
    <FarConversation
      calls={there}
      of={of(true)}
      draft=""
      setDraft={() => {}}
    />,
  );
  expect(
    await screen.findByText(said("Answer this on Study PC")),
  ).toBeDefined();
  expect(screen.queryByRole("button", { name: "Allow" })).toBeNull();
  cleanup();

  const here = calls(card(true));
  render(
    <FarConversation calls={here} of={of(true)} draft="" setDraft={() => {}} />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "Allow" }));
  expect(here.answer).toHaveBeenCalledWith("pc1", "k1", "d", "yes");
});

test("says where a send that waits is allowed, beside its message's card", async () => {
  const held = chat({
    Items: [
      {
        ID: "m1",
        Place: 1,
        Mine: false,
        At: 1,
        Text: "I asked.",
        Cut: false,
        Files: 0,
        Kept: false,
        Quoted: "",
        Card: {
          ID: "k1",
          Title: "",
          Text: "Which one?",
          Facts: [],
          Buttons: [{ Const: "yes", Title: "Allow", Note: "" }],
          Digest: "d",
          Open: true,
          Here: true,
          Pick: "",
        },
        SendWaits: true,
      } as unknown as app.RemoteFarItem,
    ],
  });
  render(
    <FarConversation
      calls={calls(held)}
      of={of(true)}
      draft=""
      setDraft={() => {}}
    />,
  );
  expect(await screen.findByText(said("Allow this on Study PC"))).toBeDefined();
  expect(screen.getByText("Which one?")).toBeDefined();
  expect(screen.getByRole("button", { name: "Allow" })).toBeDefined();
});

// The core says "" of a bot at no work.
test("names the PC of a bot that is at no work", () => {
  render(<FarPlace of={of(true)} doing="" />);
  expect(screen.getByText("Study PC")).toBeDefined();
});

test("asks the other PCs as it opens and on the timer, never on a change", async () => {
  vi.useFakeTimers();
  let changed = () => {};
  // What that PC answers to being asked is a change.
  const show = vi.fn(async () => changed());
  const fars = vi.fn(async () => []);
  const remoteFar = {
    show,
    fars,
    lost: vi.fn(async () => []),
    onChange: (then: () => void) => {
      changed = then;
      return () => {};
    },
  } as unknown as RemoteFarCalls;
  const remote = {
    offered: async () => true,
    status: async () => ({ on: true }),
  } as never;
  const Page = () => {
    useFars({ remote, remoteFar });
    return null;
  };
  render(<Page />);
  const pass = (ms: number) =>
    act(async () => {
      await vi.advanceTimersByTimeAsync(ms);
    });
  await pass(1_000);
  await pass(1_000);
  act(() => changed());
  await pass(1_000);
  expect(show).toHaveBeenCalledTimes(1);
  expect(fars.mock.calls.length).toBeGreaterThan(1);
  await pass(30_000);
  expect(show).toHaveBeenCalledTimes(2);
});

test("shows what was not delivered, to be copied or deleted", () => {
  const forgetLost = vi.fn(async () => {});
  render(
    <FarLost
      calls={{ forgetLost } as unknown as RemoteFarCalls}
      words={[
        {
          ID: "w9",
          PC: "pc1",
          Name: "Study PC",
          Text: "for a bot that goes",
          At: 9e18,
        },
      ]}
    />,
  );

  expect(screen.getByText("for a bot that goes")).toBeDefined();
  expect(screen.getByText("Study PC").tagName).toBe("BDI");
  expect(screen.getByRole("button", { name: "Copy" })).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Delete" }));
  expect(forgetLost).toHaveBeenCalledWith("w9");
});

// A line for what stays on that PC carries no time (Section 10).
test("dates no line that stands for what stays on that PC", async () => {
  const item = (ID: string, At: number, Kept: boolean) =>
    ({
      ID,
      Place: 1,
      Mine: true,
      At,
      Text: ID,
      Cut: false,
      Files: 0,
      Kept,
      Quoted: "",
    }) as unknown as app.RemoteFarItem;
  const day = Date.UTC(2026, 2, 5, 12);
  const draw = (Items: app.RemoteFarItem[]) =>
    render(
      <FarConversation
        calls={calls(chat({ Items }))}
        of={of(true)}
        draft=""
        setDraft={() => {}}
      />,
    );
  for (const items of [
    [item("kept", 0, true)],
    [item("kept", 0, true), item("said", day, false)],
    [item("said", day, false), item("kept", 0, true)],
  ]) {
    draw(items);
    await screen.findByText(said("Something here is read on Study PC only"));
    expect(screen.queryByText("January 1")).toBeNull();
    expect(screen.queryAllByText("March 5")).toHaveLength(items.length - 1);
    cleanup();
  }
});

test("counts one file as one", async () => {
  const item = (ID: string, Files: number) =>
    ({
      ID,
      Place: Files,
      Mine: true,
      At: 0,
      Text: ID,
      Cut: false,
      Files,
      Kept: false,
      Quoted: "",
    }) as unknown as app.RemoteFarItem;
  render(
    <FarConversation
      calls={calls(chat({ Items: [item("a", 1), item("b", 2)] }))}
      of={of(true)}
      draft=""
      setDraft={() => {}}
    />,
  );

  await screen.findByText(said("1 file, on Study PC"));
  expect(screen.getByText(said("2 files, on Study PC"))).toBeDefined();
});

test("draws a message of a time no date reaches", async () => {
  const far = calls(chat({ Wrote: [{ ...word("received"), At: 9e18 }] }));
  render(
    <FarConversation calls={far} of={of(true)} draft="" setDraft={() => {}} />,
  );

  expect(await screen.findByText("shop names only")).toBeDefined();
});

test("sets apart a name that turns the direction of a text", () => {
  expect(isolated("Haru")).toBe("Haru");
  expect(isolated("\u202eHaru\u2069")).toBe("\u2068Haru\u2069");
});

test("asks nothing of the other PCs where remote use is not offered", async () => {
  const show = vi.fn(async () => {});
  const fars = vi.fn(async () => []);
  const remoteFar = {
    show,
    fars,
    lost: vi.fn(async () => []),
    onChange: () => () => {},
  } as unknown as RemoteFarCalls;
  const offered = vi.fn(async () => false);
  const remote = { offered, status: async () => ({ on: false }) } as never;
  let held: ReturnType<typeof useFars> | undefined;
  const Page = () => {
    held = useFars({ remote, remoteFar });
    return null;
  };
  render(<Page />);
  await act(async () => {});

  expect(offered).toHaveBeenCalled();
  expect(show).not.toHaveBeenCalled();
  expect(fars).not.toHaveBeenCalled();
  expect(held?.pcs).toEqual([]);
  expect(held?.calls).toBeUndefined();
});

test("a PC with remote use off has no other PC to wait for, whatever garam has yet to say", async () => {
  const unanswered = () => new Promise<boolean>(() => {});
  const pcsWith = async (on: boolean) => {
    const remote = {
      offered: unanswered,
      status: async () => ({ on }),
    } as never;
    const remoteFar = {} as RemoteFarCalls;
    const hook = renderHook(() => useFars({ remote, remoteFar }));
    await act(async () => {});
    return hook.result.current.pcs;
  };

  expect(await pcsWith(false)).toEqual([]);
  expect(await pcsWith(true)).toBeUndefined();
});
