import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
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
  deletedTitle: "Deleted it",
  deletedTitleMany: (count) => `Deleted ${count}`,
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

test("heads what stayed of a deleted chat with that it was deleted", async () => {
  render(
    draw([chat("Ada")], {
      port: port({ remove: async () => ({ left: [], note: "A log stays." }) }),
    }),
  );
  await press("Manage Ada");
  await userEvent.click(screen.getByRole("menuitem", { name: "Delete" }));

  await press("Delete");

  expect(screen.getByRole("alertdialog")).toHaveAccessibleName("Deleted it");
  expect(screen.getByText("A log stays.")).toBeInTheDocument();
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

const startPicking = async (name: string) => {
  await press(`Manage ${name}`);
  await userEvent.click(screen.getByRole("menuitem", { name: "Select" }));
};

test.each([
  ["English", words],
  ["Korean", { ...words, picked: (count: number) => `${count}개 선택됨` }],
])(
  "keeps the bar one line of the same make at any count in %s",
  async (_, said) => {
    const chats = Array.from({ length: 100 }, (_, at) => chat(`bot${at}`));
    render(draw(chats, { words: said }));
    // By label: a search by role names every button of a hundred rows.
    await userEvent.click(screen.getByLabelText("Manage bot0"));
    await userEvent.click(screen.getByRole("menuitem", { name: "Select" }));
    const bar = () => screen.getByRole("status").parentElement!;
    // Each element with its classes, which is all a height comes from.
    const make = () =>
      [bar(), ...bar().querySelectorAll("button, span")].map(
        (one) => `${one.tagName} ${one.getAttribute("class")}`,
      );
    const boxes = screen.getAllByRole("checkbox");
    const seen: string[][] = [];
    let ticked = 1;
    for (const count of [0, 1, 2, 10, 100]) {
      // One render for a step's clicks: one each is most of this test.
      act(() => {
        if (count === 0) fireEvent.click(boxes[0]);
        else
          for (ticked = count === 1 ? 0 : ticked; ticked < count; ticked++)
            fireEvent.click(boxes[ticked]);
      });
      expect(screen.getByRole("status")).toHaveTextContent(said.picked(count));
      seen.push(make());
    }
    for (const one of seen) expect(one).toEqual(seen[0]);
    expect(bar()).toHaveClass("h-11");
    expect(bar()).not.toHaveClass("flex-wrap");
    expect(screen.getByRole("status")).toHaveClass("truncate");
  },
);

test("puts the bar after the rows, so picking moves none of them", async () => {
  render(draw([chat("Ada"), chat("Bo")]));
  await startPicking("Ada");

  const rows = screen.getByRole("list", { name: "Chats" });
  expect(
    rows.compareDocumentPosition(screen.getByRole("status")) &
      Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
});
