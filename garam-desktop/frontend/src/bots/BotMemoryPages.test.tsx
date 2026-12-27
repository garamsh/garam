import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import { BotMemoryPages } from "./BotMemoryPages";
import { NodeType } from "../core/coworkCore";
import { coworkNode, fakeCowork } from "../testing/stubCowork";

afterEach(cleanup);

const show = (bot: string) =>
  render(
    <BotMemoryPages
      bot={bot}
      cowork={fakeCowork([
        coworkNode(".memory", NodeType.NodeDrawer),
        coworkNode(".memory/loa", NodeType.NodeDrawer),
        coworkNode(".memory/loa/style", NodeType.NodePage, {
          body: "Short sentences.",
        }),
        coworkNode(".memory/kim", NodeType.NodeDrawer),
        coworkNode(".memory/kim/secret", NodeType.NodePage),
      ])}
    />,
  );

test("lists a bot's own memory pages, and opens one to read", async () => {
  show("loa");

  const page = await screen.findByRole("button", { name: "style" });
  expect(screen.queryByRole("button", { name: "secret" })).toBeNull();
  fireEvent.click(page);
  expect(await screen.findByText("Short sentences.")).toBeTruthy();
  fireEvent.click(page);
  expect(screen.queryByText("Short sentences.")).toBeNull();
});

test("says a bot that has not reached its memory has no page", async () => {
  show("new");

  expect(await screen.findByText("This bot has no memory page")).toBeTruthy();
});

test("draws no list while the memory is being read", () => {
  const cowork = fakeCowork([]);
  cowork.tree = () => new Promise(() => {});
  render(<BotMemoryPages bot="loa" cowork={cowork} />);

  expect(screen.queryByRole("list")).toBeNull();
});
