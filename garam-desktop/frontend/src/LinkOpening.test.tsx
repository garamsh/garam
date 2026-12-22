import {
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, expect, test, vi } from "vitest";

import { stubLocalStorage } from "@garam/design/testing/storage";

import {
  Kind as MessageKind,
  State,
} from "../bindings/github.com/garamsh/garam/garam-desktop/internal/message";
import { App } from "./App";
import { Chat } from "./Chat";
import { MEMORY, NodeType } from "./cowork";
import { Cowork } from "./Cowork";
import { Kind, TaskState } from "./hub";
import { Inbox } from "./Inbox";
import { LinkOpener } from "./linkOpener";
import { toMenu } from "./shellTesting";
import { stubCore } from "./stubCore";
import { coworkNode, fakeCowork } from "./stubCowork";
import { stubHub } from "./stubHub";
import { stubOrganization } from "./stubOrganization";
import { stubRegisteredBots } from "./stubRegisteredBots";

stubLocalStorage();

afterEach(() => {
  cleanup();
  localStorage.clear();
});

const body =
  "Read [our bank](https://elsewhere.example/a), https://garam.sh/b and [write](mailto:sam@garam.sh).";

// Clicks each link of `body` and checks what leaves the app, and that a
// link whose words are not its address says where it goes.
const follows = async (opened: ReturnType<typeof vi.fn>) => {
  const named = await screen.findByRole("link", { name: "our bank" });
  const spelled = screen.getByRole("link", { name: "https://garam.sh/b" });
  expect(named.getAttribute("title")).toBe("https://elsewhere.example/a");
  expect(spelled.getAttribute("title")).toBeNull();
  for (const link of [
    named,
    spelled,
    screen.getByRole("link", { name: "write" }),
  ])
    expect(fireEvent.click(link)).toBe(false);
  expect(opened.mock.calls).toEqual([
    ["https://elsewhere.example/a"],
    ["https://garam.sh/b"],
    ["mailto:sam@garam.sh"],
  ]);
};

const within_ = (opened: (url: string) => void, screenShown: ReactNode) =>
  render(
    <LinkOpener.Provider value={opened}>{screenShown}</LinkOpener.Provider>,
  );

const who = (id: string, kind: Kind, name: string) => ({
  id,
  kind,
  name,
  role: "",
  look: "",
});

const sent = {
  id: "1",
  kind: MessageKind.KindChat,
  sender: "ada",
  recipient: "owner",
  group: "",
  body,
  repliedTo: "",
  sentAt: "2026-12-11T10:00:00Z",
  state: State.StateSent,
};

const hub = {
  ...stubHub,
  ...stubOrganization,
  ...stubRegisteredBots,
  participants: async () => [
    who("ada", Kind.KindBot, "Ada"),
    who("owner", Kind.KindPerson, "Sam"),
  ],
};

test("a link a bot sends in a chat opens outside the app", async () => {
  const opened = vi.fn();
  within_(
    opened,
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={stubCore({
        ...hub,
        conversations: async () => [
          { with: "ada", unread: 0, last: { ...sent, task: TaskState.$zero } },
        ],
        conversation: async () => [{ ...sent, task: TaskState.$zero }],
      })}
    />,
  );

  await follows(opened);
});

test("a link in a mail opens outside the app", async () => {
  const opened = vi.fn();
  within_(
    opened,
    <Inbox
      core={stubCore({
        ...hub,
        exchanged: async () => [
          { ...sent, kind: MessageKind.KindMail, read: true },
        ],
      })}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: /our bank/ }));

  await follows(opened);
});

test("a link in a room's meeting notes opens outside the app", async () => {
  const space = fakeCowork(
    [coworkNode("Lounge", NodeType.NodeChatRoom)],
    "server",
  );
  await space.startMeeting("n-Lounge", { name: "Sync", body });
  const opened = vi.fn();
  within_(
    opened,
    <Cowork
      openLink={() => {}}
      core={stubCore({ coworkSpace: () => space })}
      space="acme"
      account="grn:user:sam"
      title="Acme"
    />,
  );
  fireEvent.click(
    await within(await screen.findByRole("tree")).findByRole("treeitem", {
      name: /^Lounge/,
    }),
  );

  await follows(opened);
});

test("a link in a bot's memory opens outside the app", async () => {
  const space = fakeCowork(
    [
      coworkNode(MEMORY, NodeType.NodeDrawer),
      coworkNode(`${MEMORY}/Kept`, NodeType.NodePage, { body }),
    ],
    "pc",
  );
  const openLink = vi.fn();
  render(<App core={stubCore({ coworkSpace: () => space, openLink })} />);
  await screen.findByRole("button", { name: "Account" });
  toMenu("Cowork");
  fireEvent.click(await screen.findByRole("button", { name: "Bot memory" }));
  fireEvent.click(
    within(await screen.findByRole("list", { name: "Bot memory" })).getByRole(
      "button",
    ),
  );

  await follows(openLink);
});
