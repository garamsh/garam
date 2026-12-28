import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import type * as app from "../../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type { RemoteFarCalls } from "../../core/remote";
import { FarConversation } from "./FarConversation";
import { FarPlace } from "./FarFace";
import { farID } from "./useFars";

afterEach(cleanup);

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
    onChange: () => () => {},
  }) as unknown as RemoteFarCalls;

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

  expect(await screen.findByText("Sends when Study PC is on")).toBeDefined();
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
  expect(await screen.findByText("Answer this on Study PC")).toBeDefined();
  expect(screen.queryByRole("button", { name: "Allow" })).toBeNull();
  cleanup();

  const here = calls(card(true));
  render(
    <FarConversation calls={here} of={of(true)} draft="" setDraft={() => {}} />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "Allow" }));
  expect(here.answer).toHaveBeenCalledWith("pc1", "k1", "d", "yes");
});

// The core says "" of a bot at no work.
test("names the PC of a bot that is at no work", () => {
  render(<FarPlace of={of(true)} doing="" />);
  expect(screen.getByText("Study PC")).toBeDefined();
});
