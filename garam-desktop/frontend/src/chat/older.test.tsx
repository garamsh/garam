import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { forgetHeld } from "@garam/design/hooks/use-held";
import { afterEach, expect, test, vi } from "vitest";

import { Conversation } from "./Conversation";
import {
  type Entry,
  type HubCore,
  Kind,
  OWNER,
  type Participant,
} from "../core/hub";
import { stubHub } from "../testing/stubHub";

afterEach(() => {
  cleanup();
  forgetHeld();
});

const ada = {
  id: "grn:garam:bot:org:ada",
  kind: Kind.KindBot,
  name: "Ada",
  role: "",
} as Participant;

const said = (id: string, body: string, minute: number): Entry =>
  ({
    id,
    sender: OWNER,
    recipient: ada.id,
    body,
    repliedTo: "",
    sentAt: `2027-01-02T10:0${minute}:00Z`,
  }) as Entry;

const chat = (core: HubCore, cluster: boolean) => (
  <Conversation
    core={core}
    other={ada}
    cluster={cluster}
    draft=""
    setDraft={() => {}}
    sent={() => {}}
  />
);

const pages = (failing = 0) => {
  let left = failing;
  const earlierChat = vi.fn(async (_: string, token: string) => {
    if (token === "") return { messages: [said("3", "third", 3)], next: "t2" };
    if (left-- > 0) throw new Error("away");
    return token === "t2"
      ? { messages: [said("2", "second", 2)], next: "t1" }
      : { messages: [said("1", "first", 1)], next: "" };
  });
  const core: HubCore = {
    ...stubHub,
    conversation: async () => [said("3", "third", 3)],
    earlierChat,
  };
  return { core, earlierChat };
};

const bodies = () =>
  screen
    .getAllByRole("listitem")
    .map((item) => item.textContent ?? "")
    .flatMap((text) => text.match(/first|second|third/) ?? []);

const earlier = () => screen.queryByRole("button", { name: "Show earlier" });

test("reads older messages above a cluster bot's latest page", async () => {
  const { core } = pages();
  render(chat(core, true));

  fireEvent.click(await screen.findByRole("button", { name: "Show earlier" }));
  await waitFor(() => expect(bodies()).toEqual(["second", "third"]));
  await waitFor(() => expect(earlier()).toHaveProperty("disabled", false));
  fireEvent.click(earlier()!);

  await waitFor(() => expect(bodies()).toEqual(["first", "second", "third"]));
  expect(earlier()).toBeNull();
});

test("keeps the view on what it showed as older messages come", async () => {
  const { core } = pages();
  render(chat(core, true));
  await screen.findByRole("button", { name: "Show earlier" });
  const pane = screen.getAllByRole("list")[0].closest(".overflow-y-auto")!;
  // A pane as tall as its messages, each a hundred pixels.
  Object.defineProperty(pane, "scrollHeight", {
    get: () => pane.querySelectorAll("li").length * 100,
  });
  pane.scrollTop = 40;

  fireEvent.scroll(pane);

  await waitFor(() => expect(bodies()).toEqual(["second", "third"]));
  expect(pane.scrollTop).toBe(140);
});

test("asks again on a press after a read that failed", async () => {
  const { core } = pages(1);
  render(chat(core, true));

  fireEvent.click(await screen.findByRole("button", { name: "Show earlier" }));
  await screen.findByRole("alert");
  fireEvent.click(screen.getByRole("button", { name: "Try again" }));

  await waitFor(() => expect(bodies()).toEqual(["second", "third"]));
});

test("reads nothing older for a bot of this PC", async () => {
  const { core, earlierChat } = pages();
  render(chat(core, false));

  await screen.findByText("third");

  expect(earlier()).toBeNull();
  expect(earlierChat).not.toHaveBeenCalled();
});
