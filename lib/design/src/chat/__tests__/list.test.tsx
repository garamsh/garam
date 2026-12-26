import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";

import {
  ChatList,
  type ChatListPort,
  type ChatListWords,
  type ListedChat,
} from "../list";

afterEach(cleanup);

const words: ChatListWords = {
  list: "Chat list",
  chats: "Chats",
  archived: "Archived",
  favorites: "Favorites",
  starred: "Starred",
  unread: (count) => `${count} unread`,
  more: (name) => `Manage ${name}`,
  rename: "Rename",
  archive: "Archive",
  unarchive: "Unarchive",
  select: "Select",
  remove: "Delete",
  picked: (count) => `${count} picked`,
  cancel: "Cancel",
  name: "Name",
  save: "Save",
  deleteTitle: (name) => `Delete ${name}?`,
  deleteTitleMany: (count) => `Delete ${count}?`,
  deleting: "Deleting",
  ok: "OK",
  orgFilter: "Organization",
  orgAll: "Every organization",
  orgAllShort: "All",
};

const chat = (id: string, over: Partial<ListedChat> = {}): ListedChat => ({
  id,
  name: id,
  face: null,
  unread: 0,
  under: () => null,
  own: id,
  ...over,
});

const port = (over: Partial<ChatListPort<ListedChat>> = {}) => ({
  rename: async () => {},
  archive: async () => {},
  remove: async () => ({ left: [] }),
  removeLine: () => "Gone for good.",
  ...over,
});

const draw = (
  chats: ListedChat[],
  props: Partial<Parameters<typeof ChatList<ListedChat>>[0]> = {},
) => (
  <ChatList
    chats={chats}
    port={port()}
    words={words}
    row={(_, { current, children, className }) => (
      <button
        type="button"
        aria-current={current || undefined}
        className={className}
      >
        {children}
      </button>
    )}
    {...props}
  />
);

const press = (name: string) =>
  userEvent.click(screen.getByRole("button", { name }));

test("asks again about the chats that did not go, then says it closed", async () => {
  const onDeleteClosed = vi.fn();
  const [ada, bo] = [chat("Ada"), chat("Bo")];
  const answers = [{ left: [bo], failure: "Not deleted." }, { left: [] }];
  render(
    draw([ada, bo], {
      port: port({ remove: async () => answers.shift()! }),
      onDeleteClosed,
    }),
  );
  await press("Manage Ada");
  await userEvent.click(screen.getByRole("menuitem", { name: "Select" }));
  await userEvent.click(screen.getByRole("checkbox", { name: "Bo" }));
  await press("Delete");

  await press("Delete");
  expect(screen.getByRole("alert")).toHaveTextContent("Not deleted.");
  expect(screen.getByText("Delete Bo?")).toBeInTheDocument();
  expect(onDeleteClosed).not.toHaveBeenCalled();

  await press("Delete");

  expect(screen.queryByRole("alertdialog")).toBeNull();
  expect(onDeleteClosed).toHaveBeenCalledOnce();
});

test("lists every organization again for a chat opened outside the chosen one", async () => {
  const chats = [
    chat("Ada", { org: { id: "a", name: "Acme" } }),
    chat("Bo", { org: { id: "b", name: "Bolt" } }),
  ];
  const shown = render(draw(chats));
  await userEvent.click(
    screen.getByRole("button", { name: "Every organization" }),
  );
  await userEvent.click(screen.getByRole("menuitemradio", { name: "Acme" }));
  expect(screen.queryByText("Bo")).toBeNull();

  shown.rerender(draw(chats, { open: "Bo", openOrg: "b" }));

  expect(screen.getByText("Ada")).toBeInTheDocument();
  expect(screen.getByText("Bo")).toBeInTheDocument();
});

test("draws nothing where there is nothing to list and it may hide", () => {
  const { container } = render(draw([], { hideEmpty: true }));

  expect(container).toBeEmptyDOMElement();
});
