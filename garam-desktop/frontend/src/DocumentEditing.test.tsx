import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import * as Y from "yjs";

import { Documents } from "./Documents";
import type { DocumentLink, DocumentUpdated } from "./documentSync";
import {
  type DraftCopy,
  type DocumentVersion,
  DocumentFormat,
  DocumentLevel,
  type HubCore,
  type HubDocument,
  Kind,
  ReviewState,
  type Suggestion,
  VersionKind,
} from "./hub";
import { stubHub } from "./stubHub";

afterEach(cleanup);

const who = (id: string, kind: Kind, name: string) => ({
  id,
  kind,
  name,
  role: "",
  soul: "",
  look: "",
});

const doc: HubDocument = {
  id: "d1",
  title: "Plan",
  description: "",
  format: DocumentFormat.FormatMarkdown,
  folder: "",
  author: "owner",
  editor: "ada",
  version: 3,
  createdAt: "2026-12-11T10:00:00Z",
  changedAt: "2026-12-11T10:00:00Z",
  content: "Ship it now.",
};

const hubOf = (over: Partial<HubCore> = {}): HubCore => ({
  ...stubHub,
  participants: async () => [
    who("owner", Kind.KindPerson, "Sam"),
    who("ada", Kind.KindBot, "Ada"),
    who("bo", Kind.KindPerson, "Bo"),
  ],
  documents: async () => [doc],
  document: async () => doc,
  documentHtml: async () => "<p>Ship it now.</p>",
  ...over,
});

const open = async (core: HubCore, link?: DocumentLink) => {
  render(<Documents core={core} link={link} />);
  fireEvent.click(await screen.findByRole("button", { name: "Plan" }));
  await screen.findByRole("heading", { name: "Plan" });
};

const view = (name: string) =>
  fireEvent.click(screen.getByRole("button", { name }));

const base64 = (bytes: Uint8Array) => btoa(String.fromCharCode(...bytes));

// A hub of one document that merges what each session pushes and tells
// the page's own session what others pushed.
function liveHub(text: string) {
  const held = new Y.Doc();
  held.getText("content").insert(0, text);
  let see: ((u: DocumentUpdated) => void) | undefined;
  const link: DocumentLink = {
    join: async (id) => ({
      id: "s1",
      document: id,
      state: base64(Y.encodeStateAsUpdate(held)),
      version: 3,
      level: DocumentLevel.LevelEdit,
    }),
    push: async (_, update) => {
      Y.applyUpdate(
        held,
        Uint8Array.from(atob(update), (c) => c.charCodeAt(0)),
      );
    },
    leave: vi.fn(async () => {}),
    updates: (fn) => {
      see = fn;
      return () => {
        see = undefined;
      };
    },
  };
  const bot = (change: (t: Y.Text) => void) => {
    const before = Y.encodeStateVector(held);
    change(held.getText("content"));
    see?.({
      document: "d1",
      session: "bot",
      update: base64(Y.encodeStateAsUpdate(held, before)),
    });
  };
  return { held, link, bot };
}

test("shows the access in a few words and who is editing, people and bots alike", async () => {
  await open(
    hubOf({
      documentAccess: async () => DocumentLevel.LevelSuggest,
      documentEditors: async () => [
        { participant: "ada", since: "2026-12-12T10:00:00Z" },
        { participant: "bo", since: "2026-12-12T10:00:00Z" },
      ],
    }),
  );

  await screen.findByText("Access: Suggest only");
  const editing = await screen.findByLabelText("Editing now");
  expect(editing.textContent).toBe("Editing: Ada, Bo");
});

test("edits live: what is typed is pushed and what a bot types shows as it is typed", async () => {
  const hub = liveHub("Ship it now.");
  await open(hubOf(), hub.link);
  view("Edit");

  const area = (await screen.findByLabelText("Content")) as HTMLTextAreaElement;
  await waitFor(() => expect(area.value).toBe("Ship it now."));
  fireEvent.change(area, { target: { value: "Ship it now. Today." } });
  await waitFor(() =>
    expect(hub.held.getText("content").toString()).toBe("Ship it now. Today."),
  );

  hub.bot((t) => t.insert(0, "# "));
  await waitFor(() => expect(area.value).toBe("# Ship it now. Today."));

  view("Read");
  await waitFor(() => expect(hub.link.leave).toHaveBeenCalledWith("s1"));
});

test("a session the hub ended is told, and joined again", async () => {
  const hub = liveHub("x");
  const push = vi
    .fn()
    .mockRejectedValueOnce(new Error("the session ended"))
    .mockResolvedValue(undefined);
  await open(hubOf(), { ...hub.link, push });
  view("Edit");

  const area = (await screen.findByLabelText("Content")) as HTMLTextAreaElement;
  await waitFor(() => expect(area.value).toBe("x"));
  fireEvent.change(area, { target: { value: "xy" } });
  expect((await screen.findByRole("alert")).textContent).toBe(
    "Lost the document: the session ended",
  );
  fireEvent.click(screen.getByRole("button", { name: "Join again" }));
  await waitFor(() => expect(screen.queryByRole("alert")).toBeNull());
});

test("where it may only suggest, a change is sent as a suggestion over the version read", async () => {
  const suggestDocumentChange = vi.fn(async () => ({}) as Suggestion);
  await open(
    hubOf({
      documentAccess: async () => DocumentLevel.LevelSuggest,
      suggestDocumentChange,
    }),
  );
  view("Edit");

  const area = (await screen.findByLabelText("Content")) as HTMLTextAreaElement;
  expect(area.value).toBe("Ship it now.");
  const send = screen.getByRole("button", { name: "Suggest" });
  expect((send as HTMLButtonElement).disabled).toBe(true);
  fireEvent.change(area, { target: { value: "Ship it later." } });
  fireEvent.change(screen.getByLabelText("Note"), {
    target: { value: "not today" },
  });
  fireEvent.click(send);

  await waitFor(() =>
    expect(suggestDocumentChange).toHaveBeenCalledWith({
      document: "d1",
      version: 3,
      old: "",
      new: "later",
      at: { start: 8, end: 11 },
      note: "not today",
    }),
  );
  await screen.findByRole("list", { name: "Suggestions" });
});

const suggestion = (over: Partial<Suggestion>): Suggestion => ({
  id: "s1",
  document: "d1",
  author: "ada",
  version: 3,
  old: "now",
  new: "later",
  at: { start: 8, end: 11 },
  note: "not today",
  state: ReviewState.StateOpen,
  place: { start: 8, end: 11 },
  createdAt: "2026-12-12T10:00:00Z",
  ...over,
});

test("accepts or refuses each suggestion, and cannot accept one that no longer merges", async () => {
  const decide = vi.fn(async () => suggestion({}));
  await open(
    hubOf({
      documentSuggestions: async () => [
        suggestion({}),
        suggestion({ id: "s2", old: "Ship", new: "Send", place: null }),
        suggestion({ id: "s3", state: ReviewState.StateRefused }),
      ],
      decideDocumentSuggestion: decide,
    }),
  );
  view("Suggestions 2");

  const list = await screen.findByRole("list", { name: "Suggestions" });
  const [first, stale, decided] = within(list).getAllByRole("listitem");
  expect(first.textContent).toContain("Ada");
  expect(first.textContent).toContain("not today");
  expect(within(stale).getByText("Out of date")).toBeTruthy();
  expect(
    (within(stale).getByRole("button", { name: "Accept" }) as HTMLButtonElement)
      .disabled,
  ).toBe(true);
  expect(within(decided).queryByRole("button")).toBeNull();

  fireEvent.click(within(first).getByRole("button", { name: "Accept" }));
  await waitFor(() => expect(decide).toHaveBeenCalledWith("s1", true));
  fireEvent.click(within(stale).getByRole("button", { name: "Refuse" }));
  await waitFor(() => expect(decide).toHaveBeenCalledWith("s2", false));
});

const copy = (over: Partial<DraftCopy> = {}): DraftCopy => ({
  id: "c1",
  document: "d1",
  author: "ada",
  version: 3,
  note: "rewrite",
  state: ReviewState.StateOpen,
  createdAt: "2026-12-12T10:00:00Z",
  changedAt: "2026-12-12T10:00:00Z",
  ...over,
});

test("writes a draft copy, reads its difference and applies it", async () => {
  const writeDocumentCopy = vi.fn(async () => copy());
  const decideDocumentCopy = vi.fn(async () => copy());
  await open(
    hubOf({
      documentCopies: async () => [copy()],
      documentCopy: async () => ({
        ...copy(),
        merges: true,
        diff: [
          { op: "equal", text: "Ship it " },
          { op: "delete", text: "now" },
          { op: "insert", text: "in March" },
        ],
      }),
      writeDocumentCopy,
      decideDocumentCopy,
    }),
  );
  view("Copies");

  fireEvent.click(await screen.findByRole("button", { name: "New copy" }));
  fireEvent.change(await screen.findByLabelText("Copy"), {
    target: { value: "A whole new plan." },
  });
  fireEvent.change(screen.getByLabelText("Note"), {
    target: { value: "redo" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Save copy" }));
  await waitFor(() =>
    expect(writeDocumentCopy).toHaveBeenCalledWith({
      id: "",
      document: "d1",
      version: 3,
      content: "A whole new plan.",
      note: "redo",
    }),
  );

  const diff = await screen.findByLabelText("Difference");
  expect(diff.querySelector("del")?.textContent).toBe("now");
  expect(diff.querySelector("ins")?.textContent).toBe("in March");
  fireEvent.click(screen.getByRole("button", { name: "Apply" }));
  await waitFor(() =>
    expect(decideDocumentCopy).toHaveBeenCalledWith("c1", true),
  );
});

test("a copy that no longer merges is left, not applied", async () => {
  const decideDocumentCopy = vi.fn(async () => copy());
  await open(
    hubOf({
      documentCopies: async () => [copy()],
      documentCopy: async () => ({ ...copy(), merges: false, diff: [] }),
      decideDocumentCopy,
    }),
  );
  view("Copies");
  fireEvent.click(await screen.findByRole("button", { name: /Ada/ }));

  await screen.findByText("The document changed since this copy was made.");
  expect(
    (screen.getByRole("button", { name: "Apply" }) as HTMLButtonElement)
      .disabled,
  ).toBe(true);
  fireEvent.click(screen.getByRole("button", { name: "Leave" }));
  await waitFor(() =>
    expect(decideDocumentCopy).toHaveBeenCalledWith("c1", false),
  );
});

const version = (over: Partial<DocumentVersion>): DocumentVersion => ({
  number: 1,
  kind: VersionKind.KindCreate,
  author: "owner",
  authorKind: "person",
  at: "2026-12-11T10:00:00Z",
  title: "Plan",
  description: "",
  format: DocumentFormat.FormatMarkdown,
  ...over,
});

test("the history tells who made each version and undoes any but the first", async () => {
  const undo = vi.fn(async () => doc);
  await open(
    hubOf({
      documentHistory: async () => [
        version({ number: 4, kind: VersionKind.KindUndo, undoes: 2 }),
        version({
          number: 3,
          kind: VersionKind.KindSuggestion,
          author: "owner",
          from: "ada",
        }),
        version({
          number: 2,
          kind: VersionKind.KindEdit,
          author: "ada",
          authorKind: "bot",
        }),
        version({}),
      ],
      undoDocumentVersion: undo,
    }),
  );
  view("History");

  const list = await screen.findByRole("list", { name: "History" });
  const rows = within(list).getAllByRole("listitem");
  expect(rows[1].textContent).toContain("Suggestion accepted from Ada");
  expect(rows[2].textContent).toContain("Ada");
  expect(rows[2].textContent).toContain("bot");
  expect(rows[3].textContent).toContain("person");
  expect(within(rows[0]).queryByRole("button")).toBeNull();
  expect(within(rows[3]).queryByRole("button")).toBeNull();
  expect(
    (
      within(rows[2]).getByRole("button", {
        name: "Undone",
      }) as HTMLButtonElement
    ).disabled,
  ).toBe(true);
  fireEvent.click(within(rows[1]).getByRole("button", { name: "Undo" }));
  await waitFor(() => expect(undo).toHaveBeenCalledWith("d1", 3));
});

test("sets what each participant may do in a folder, and takes a rule away", async () => {
  const setDocumentRule = vi.fn(async () => {});
  render(
    <Documents
      core={hubOf({
        setDocumentRule,
        documentFolders: async () => ({
          folders: [
            {
              id: "f1",
              name: "Specs",
              parent: "",
              creator: "owner",
              createdAt: "2026-12-11T10:00:00Z",
              rules: [
                {
                  folder: "f1",
                  participant: "bo",
                  level: DocumentLevel.LevelSuggest,
                },
              ],
            },
          ],
          top: [],
        }),
      })}
    />,
  );

  fireEvent.click(await screen.findByRole("button", { name: "Specs" }));
  const ada = await screen.findByLabelText("Access of Ada");
  expect((ada as HTMLSelectElement).value).toBe("");
  expect(
    (screen.getByLabelText("Access of Bo") as HTMLSelectElement).value,
  ).toBe("suggest");
  expect(screen.queryByLabelText("Access of Sam")).toBeNull();

  fireEvent.change(ada, { target: { value: "edit" } });
  await waitFor(() =>
    expect(setDocumentRule).toHaveBeenCalledWith({
      folder: "f1",
      participant: "ada",
      level: "edit",
    }),
  );
  fireEvent.change(screen.getByLabelText("Access of Bo"), {
    target: { value: "" },
  });
  await waitFor(() =>
    expect(setDocumentRule).toHaveBeenLastCalledWith({
      folder: "f1",
      participant: "bo",
      level: "",
    }),
  );
});

test("makes a folder inside the one that is open", async () => {
  const createDocumentFolder = vi.fn(async (name: string, parent: string) => ({
    id: "f2",
    name,
    parent,
    creator: "owner",
    createdAt: "2026-12-12T10:00:00Z",
    rules: [],
  }));
  render(
    <Documents
      core={hubOf({
        createDocumentFolder,
        documentFolders: async () => ({
          folders: [
            {
              id: "f1",
              name: "Specs",
              parent: "",
              creator: "owner",
              createdAt: "2026-12-11T10:00:00Z",
              rules: [],
            },
          ],
          top: [],
        }),
      })}
    />,
  );

  fireEvent.click(await screen.findByRole("button", { name: "Specs" }));
  fireEvent.click(screen.getByRole("button", { name: "New folder" }));
  fireEvent.change(screen.getByLabelText("Folder name"), {
    target: { value: "Drafts" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Make" }));

  await waitFor(() =>
    expect(createDocumentFolder).toHaveBeenCalledWith("Drafts", "f1"),
  );
});
