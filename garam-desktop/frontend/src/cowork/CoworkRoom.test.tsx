import { linkTo, mentionOf } from "@garam/design/lib/references";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import { Cowork } from "./Cowork";
import { type CoworkSpace, NodeType } from "../core/coworkCore";
import { coworkNode, fakeCowork } from "../testing/stubCowork";

afterEach(() => {
  cleanup();
  localStorage.clear();
});

const people = [
  { id: "grn:root/iam/user/sauce", name: "Sauce", bot: false },
  { id: "grn:acme/iam/user/mina", name: "Mina Park", bot: false },
  { id: "grn:acme/iam/bot/b1", name: "Scribe", bot: true },
];

const sample = () =>
  fakeCowork(
    [
      coworkNode("Team", NodeType.NodeDrawer),
      coworkNode("Team/Launch room", NodeType.NodeChatRoom),
      coworkNode("Team/Launch plan", NodeType.NodePage, { body: "Plan." }),
    ],
    "server",
    [],
    people,
  );

const show = (space: CoworkSpace) =>
  render(
    <Cowork
      openLink={() => {}}
      core={{ coworkSpace: () => space }}
      space="acme"
      account="grn:user:sam"
      title="Acme"
    />,
  );

const openRoom = async () => {
  const tree = within(await screen.findByRole("tree"));
  fireEvent.keyDown(await tree.findByRole("treeitem", { name: /^Team/ }), {
    key: "ArrowRight",
  });
  fireEvent.click(await tree.findByRole("treeitem", { name: /^Launch room/ }));
  return screen.findByRole("region", { name: "Launch room" });
};

test("people and bots talk in one room, with page links and mentions drawn as chips", async () => {
  const space = sample();
  const room = space.nodes.find((n) => n.name === "Launch room");
  const plan = space.nodes.find((n) => n.name === "Launch plan");
  if (!room || !plan) throw new Error("no room");
  await space.setRoomMembers(room.id, [people[1].id, people[2].id]);
  space.rooms.get(room.id)?.messages.push({
    id: "m-0",
    sender: people[2].id,
    body: `Drafted ${linkTo(plan.name, plan.id)} for ${mentionOf("Mina Park", people[1].id)}`,
    sentAt: "2026-12-15T10:01:00Z",
  });
  show(space);
  const region = within(await openRoom());
  expect(await region.findByText("Scribe")).toBeTruthy();
  expect(region.getByText("bot")).toBeTruthy();
  expect(region.getByRole("button", { name: "# Launch plan" })).toBeTruthy();
  expect(region.getByText("@Mina Park")).toBeTruthy();

  const box = region.getByRole("combobox", { name: "Message #Launch room" });
  fireEvent.change(box, { target: { value: "See #Lau" } });
  const pages = within(
    region.getByRole("listbox", { name: "Link a page (#)" }),
  );
  fireEvent.click(pages.getByRole("option", { name: /Launch plan/ }));
  const link = `See ${linkTo(plan.name, plan.id)} `;
  expect((box as HTMLTextAreaElement).value).toBe(link);
  fireEvent.change(box, { target: { value: `${link}@Scr` } });
  const named = within(region.getByRole("listbox", { name: "Mention (@)" }));
  fireEvent.click(named.getByRole("option", { name: /Scribe/ }));
  fireEvent.keyDown(box, { key: "Enter" });

  await waitFor(() =>
    expect(space.rooms.get(room.id)?.messages.at(-1)?.body).toBe(
      `${link}${mentionOf("Scribe", people[2].id)} `,
    ),
  );
  // Whoever posts joins the room.
  expect(space.rooms.get(room.id)?.members).toContain(people[0].id);
});

test("a bot in the room is drawn with the look garam answers", async () => {
  const space = fakeCowork(
    [
      coworkNode("Team", NodeType.NodeDrawer),
      coworkNode("Team/Launch room", NodeType.NodeChatRoom),
    ],
    "server",
    [],
    [people[0], { ...people[2], look: { color: "lime", head: "hardhat" } }],
  );
  const room = space.nodes.find((n) => n.name === "Launch room");
  if (!room) throw new Error("no room");
  await space.setRoomMembers(room.id, [people[2].id]);
  show(space);
  const region = await openRoom();
  const members = () =>
    [
      ...within(region)
        .getByRole("button", { name: "Who is in the room" })
        .querySelectorAll("img"),
    ]
      .map((image) => image.src)
      .join(" ");

  await waitFor(() => expect(members()).toContain("body-lime"));
  expect(members()).toContain("head-hardhat");
});

test("a meeting started in the room keeps its notes in its page, and its action items become to-dos", async () => {
  const space = sample();
  show(space);
  await openRoom();
  const panel = () =>
    within(screen.getByRole("complementary", { name: "Meeting" }));
  fireEvent.click(
    await panel().findByRole("button", { name: "Start a meeting" }),
  );
  const dialog = within(await screen.findByRole("dialog"));
  fireEvent.change(dialog.getByRole("textbox", { name: "Meeting page" }), {
    target: { value: "Launch sync" },
  });
  fireEvent.change(dialog.getByRole("combobox", { name: "Takes the notes" }), {
    target: { value: people[2].id },
  });
  fireEvent.click(dialog.getByRole("button", { name: "Start" }));

  expect(await screen.findByText(/Meeting on now: Launch sync/)).toBeTruthy();
  expect(await panel().findByText("@Scribe")).toBeTruthy();
  expect(
    panel().getByText(
      "A bot signed in with a subscription is not woken when a meeting starts.",
    ),
  ).toBeTruthy();
  expect(await panel().findByRole("heading", { name: "Agenda" })).toBeTruthy();
  const page = space.nodes.find((n) => n.name === "Launch sync");
  expect(page?.parent).toBe("Team");

  fireEvent.change(panel().getByRole("textbox", { name: "Action item" }), {
    target: { value: "Write the release note" },
  });
  fireEvent.click(panel().getByRole("button", { name: "Add to-do" }));
  await waitFor(() =>
    expect(
      space.nodes.find((n) => n.name === "Write the release note")?.type,
    ).toBe(NodeType.NodeTodo),
  );
  const todo = space.nodes.find((n) => n.name === "Write the release note");
  await waitFor(() =>
    expect(space.nodes.find((n) => n.name === "Launch sync")?.body).toContain(
      `- [ ] ${linkTo("Write the release note", todo?.id ?? "")}`,
    ),
  );
  // The notes draw the link as a chip, and the to-do lists the page.
  expect(
    await panel().findByRole("button", { name: "# Write the release note" }),
  ).toBeTruthy();

  fireEvent.click(panel().getByRole("button", { name: "End meeting" }));
  expect(
    await panel().findByRole("button", { name: "Start a meeting" }),
  ).toBeTruthy();
  expect(panel().getByText("Launch sync")).toBeTruthy();
  expect(screen.queryByText(/Meeting on now/)).toBeNull();
});

test("a message of somebody who left is said to be a former member's", async () => {
  const space = sample();
  const room = space.nodes.find((n) => n.name === "Launch room")!;
  await space.setRoomMembers(room.id, [people[1].id]);
  space.rooms.get(room.id)?.messages.push({
    id: "m-0",
    sender: "grn:root/iam/user/u-left",
    body: "See you",
    sentAt: "2026-12-15T10:01:00Z",
  });
  show(space);

  const region = within(await openRoom());

  expect(await region.findByText("Former member")).toBeTruthy();
  expect(region.queryByText("u-left")).toBeNull();
});
