import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { EditorView } from "@codemirror/view";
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
  type NewSuggestion,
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
  // Without a checkpoint vector, a place stands as the hub answered it.
  documentSuggestionSet: async (id: string) => ({
    snapshot: undefined,
    suggestions: await (
      over.documentSuggestions ?? stubHub.documentSuggestions
    )(id),
  }),
  ...over,
});

const open = async (core: HubCore, link?: DocumentLink) => {
  render(<Documents core={core} link={link} />);
  fireEvent.click(await screen.findByRole("button", { name: "Plan" }));
  await screen.findByRole("heading", { name: "Plan" });
};

const view = (name: string) =>
  fireEvent.click(screen.getByRole("button", { name }));

// The editor of the document being edited live, found from its text.
const editorOf = async () => {
  const content = await screen.findByLabelText("Content");
  const found = EditorView.findFromDOM(
    content.closest(".cm-editor") as HTMLElement,
  );
  if (!found) throw new Error("no editor");
  return found;
};

const typed = (at: EditorView, from: number, insert: string, to = from) =>
  at.dispatch({
    changes: { from, to, insert },
    userEvent: "input.type",
  });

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
  expect(editing.querySelectorAll('[data-slot="bot-avatar"]')).toHaveLength(2);
});

test("edits live: what is typed is pushed and what a bot types shows as it is typed", async () => {
  const hub = liveHub("Ship it now.");
  await open(hubOf(), hub.link);
  view("Edit");

  const editor = await editorOf();
  await waitFor(() => expect(editor.state.doc.toString()).toBe("Ship it now."));
  typed(editor, 12, " Today.");
  await waitFor(() =>
    expect(hub.held.getText("content").toString()).toBe("Ship it now. Today."),
  );

  hub.bot((t) => t.insert(0, "# "));
  await waitFor(() =>
    expect(editor.state.doc.toString()).toBe("# Ship it now. Today."),
  );

  view("Read");
  await waitFor(() => expect(hub.link.leave).toHaveBeenCalledWith("s1"));
});

test("typing goes on where it was while another editor types elsewhere", async () => {
  const hub = liveHub("Ship it now.");
  await open(hubOf(), hub.link);
  view("Edit");

  const editor = await editorOf();
  await waitFor(() => expect(editor.state.doc.toString()).toBe("Ship it now."));
  editor.dispatch({ selection: { anchor: 8, head: 11 } });
  typed(editor, 11, "!");
  hub.bot((t) => t.insert(0, "# "));
  hub.bot((t) => t.insert(t.length, " Done."));
  typed(editor, 14, "?");

  await waitFor(() =>
    expect(editor.state.doc.toString()).toBe("# Ship it now!?. Done."),
  );
  expect(editor.state.selection.main.from).toBe(10);
  expect(editor.state.selection.main.to).toBe(13);
  await waitFor(() =>
    expect(hub.held.getText("content").toString()).toBe(
      "# Ship it now!?. Done.",
    ),
  );
});

test("a session the hub ended is told, and joined again", async () => {
  const hub = liveHub("x");
  const push = vi
    .fn()
    .mockRejectedValueOnce(new Error("the session ended"))
    .mockResolvedValue(undefined);
  await open(hubOf(), { ...hub.link, push });
  view("Edit");

  const editor = await editorOf();
  await waitFor(() => expect(editor.state.doc.toString()).toBe("x"));
  typed(editor, 1, "y");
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

test("suggestions stand inside the document, to accept or refuse there", async () => {
  const hub = liveHub("Ship it now.");
  const decide = vi.fn(async () => suggestion({}));
  await open(
    hubOf({
      documentSuggestions: async () => [
        suggestion({}),
        suggestion({ id: "s2", old: "Ship", new: "Send", place: null }),
        suggestion({ id: "s3", old: "zzz", place: { start: 0, end: 4 } }),
        suggestion({ id: "s4", state: ReviewState.StateRefused }),
      ],
      decideDocumentSuggestion: decide,
    }),
    hub.link,
  );
  view("Edit");

  const editor = await editorOf();
  const accept = await screen.findByRole("button", {
    name: "Accept the suggestion from Ada",
  });
  expect(screen.getAllByRole("button", { name: /^Accept/ })).toHaveLength(1);
  expect(editor.dom.querySelector("ins")?.textContent).toBe("later");
  expect(editor.dom.querySelector(".line-through")?.textContent).toBe("now");

  fireEvent.click(accept);
  await waitFor(() => expect(decide).toHaveBeenCalledWith("s1", true));
  // A decision starts the session again, and the editor with it.
  fireEvent.click(
    await screen.findByRole("button", {
      name: "Refuse the suggestion from Ada",
    }),
  );
  await waitFor(() => expect(decide).toHaveBeenCalledWith("s1", false));
});

// Waits for the page to read the suggestions once more, which it does
// as it goes.
const readAgain = async (read: { mock: { calls: unknown[] } }) => {
  const reads = read.mock.calls.length;
  await waitFor(() => expect(read.mock.calls.length).toBeGreaterThan(reads), {
    timeout: 5000,
  });
};

test("a replacement follows the text a concurrent edit moved, and is hidden where the text no longer matches", async () => {
  const hub = liveHub("Ship it now.");
  let place = { start: 8, end: 11 };
  const read = vi.fn(async () => [suggestion({ place })]);
  await open(hubOf({ documentSuggestions: read }), hub.link);
  view("Edit");

  const editor = await editorOf();
  await screen.findByRole("button", { name: "Accept the suggestion from Ada" });
  const marked = () => editor.dom.querySelector(".line-through")?.textContent;
  expect(marked()).toBe("now");

  // An edit that has not reached the hub: the place is still the old one.
  hub.bot((t) => t.insert(0, "# "));
  await waitFor(() =>
    expect(editor.state.doc.toString()).toBe("# Ship it now."),
  );
  await readAgain(read);
  expect(marked()).toBe("now");

  // The hub has it now, and its place has moved with it.
  place = { start: 10, end: 13 };
  await readAgain(read);
  await readAgain(read);
  expect(marked()).toBe("now");

  // A place that holds other text is not drawn.
  place = { start: 0, end: 3 };
  await screen.findByText(
    "1 suggestion is not shown here. See Suggestions.",
    {},
    { timeout: 5000 },
  );
  expect(marked()).toBeUndefined();
  expect(screen.queryByRole("button", { name: /^Accept/ })).toBeNull();
}, 20000);

test("an insertion stands in the text, to accept or refuse there", async () => {
  const hub = liveHub("Ship it now.");
  const decide = vi.fn(async () => suggestion({}));
  await open(
    hubOf({
      documentSuggestions: async () => [
        suggestion({ old: "", new: " really", place: { start: 7, end: 7 } }),
      ],
      decideDocumentSuggestion: decide,
    }),
    hub.link,
  );
  view("Edit");

  const editor = await editorOf();
  const accept = await screen.findByRole("button", {
    name: "Accept the suggestion from Ada",
  });
  expect(editor.dom.querySelector("ins")?.textContent).toBe(" really");
  expect(editor.dom.querySelector(".line-through")).toBeNull();
  expect(screen.queryByText(/not shown here/)).toBeNull();
  fireEvent.click(accept);
  await waitFor(() => expect(decide).toHaveBeenCalledWith("s1", true));
});

test("an insertion is placed through the edits the hub had not seen", async () => {
  const hub = liveHub("Ship it now.");
  const checkpoint = new Uint8Array(Y.encodeSnapshot(Y.snapshot(hub.held)));
  // The page holds an edit the checkpoint did not: the place the hub
  // answered is in the text before it.
  hub.held.getText("content").insert(0, "# ");
  await open(
    hubOf({
      documentSuggestionSet: async () => ({
        snapshot: checkpoint,
        suggestions: [
          suggestion({ old: "", new: " really", place: { start: 7, end: 7 } }),
        ],
      }),
    }),
    hub.link,
  );
  view("Edit");

  const editor = await editorOf();
  await screen.findByRole("button", { name: "Accept the suggestion from Ada" });
  expect(editor.state.doc.toString()).toBe("# Ship it now.");
  expect(editor.dom.querySelector(".cm-line")?.textContent).toMatch(
    /^# Ship it really.* now\.$/,
  );
});

test("a suggestion whose place was deleted, or that another covers, is told as not shown", async () => {
  const hub = liveHub("Ship it now.");
  await open(
    hubOf({
      documentSuggestions: async () => [
        suggestion({}),
        suggestion({ id: "s2", new: "then" }),
        suggestion({
          id: "s3",
          old: "Ship",
          new: "Send",
          place: { start: 0, end: 4 },
        }),
      ],
    }),
    hub.link,
  );
  view("Edit");

  const editor = await editorOf();
  await screen.findByText("1 suggestion is not shown here. See Suggestions.");
  hub.bot((t) => t.delete(0, 4));
  await screen.findByText("2 suggestions are not shown here. See Suggestions.");
  expect(editor.dom.querySelectorAll("ins")).toHaveLength(1);
});

test("a suggestion that cannot be decided says so", async () => {
  const hub = liveHub("Ship it now.");
  await open(
    hubOf({
      documentSuggestions: async () => [suggestion({})],
      decideDocumentSuggestion: async () => {
        throw new Error("gone");
      },
    }),
    hub.link,
  );
  view("Edit");
  fireEvent.click(
    await screen.findByRole("button", {
      name: "Accept the suggestion from Ada",
    }),
  );
  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t accept the suggestion: gone",
  );
});

test("a send that failed part way is tried again without repeating what went", async () => {
  const suggestDocumentChange = vi
    .fn(async (_: NewSuggestion) => ({}) as Suggestion)
    .mockResolvedValueOnce({} as Suggestion)
    .mockRejectedValueOnce(new Error("offline"));
  const long = { ...doc, content: "one\ntwo\nthree\nfour\nfive\nsix\n" };
  await open(
    hubOf({
      document: async () => long,
      documentAccess: async () => DocumentLevel.LevelSuggest,
      suggestDocumentChange,
    }),
  );
  view("Edit");
  fireEvent.change(await screen.findByLabelText("Content"), {
    target: { value: "ONE\ntwo\nthree\nfour\nfive\nSIX\n" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Suggest" }));
  await screen.findByRole("alert");
  fireEvent.click(screen.getByRole("button", { name: "Suggest" }));
  await waitFor(() => expect(suggestDocumentChange).toHaveBeenCalledTimes(3));
  expect(suggestDocumentChange.mock.calls.map(([s]) => s.new)).toEqual([
    "ONE",
    "SIX",
    "SIX",
  ]);
});

test("the access follows the folder's permissions while the document is open", async () => {
  const levels = [DocumentLevel.LevelEdit, DocumentLevel.LevelSuggest];
  const documentAccess = vi.fn(
    async () => levels[Math.min(documentAccess.mock.calls.length - 1, 1)],
  );
  await open(hubOf({ documentAccess }));
  await screen.findByText("Access: Edit directly");
  await screen.findByText("Access: Suggest only", {}, { timeout: 5000 });
}, 10000);

test("a suggestion made over several places is sent as one for each", async () => {
  const suggestDocumentChange = vi.fn(
    async (_: NewSuggestion) => ({}) as Suggestion,
  );
  const long = { ...doc, content: "one\ntwo\nthree\nfour\nfive\nsix\n" };
  await open(
    hubOf({
      document: async () => long,
      documentAccess: async () => DocumentLevel.LevelSuggest,
      suggestDocumentChange,
    }),
  );
  view("Edit");
  fireEvent.change(await screen.findByLabelText("Content"), {
    target: { value: "ONE\ntwo\nthree\nfour\nfive\nSIX\n" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Suggest" }));
  await waitFor(() => expect(suggestDocumentChange).toHaveBeenCalledTimes(2));
  expect(suggestDocumentChange.mock.calls.map(([s]) => [s.new, s.at])).toEqual([
    ["ONE", { start: 0, end: 3 }],
    ["SIX", { start: 24, end: 27 }],
  ]);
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
  expect(diff.querySelector("ins")?.className).toContain("underline");
  fireEvent.click(screen.getByRole("button", { name: "Apply" }));
  await waitFor(() =>
    expect(decideDocumentCopy).toHaveBeenCalledWith("c1", true),
  );
});

test("a copy's difference folds the unchanged lines away until asked", async () => {
  const lines = Array.from({ length: 12 }, (_, i) => `line ${i}\n`).join("");
  await open(
    hubOf({
      documentCopies: async () => [copy()],
      documentCopy: async () => ({
        ...copy(),
        merges: true,
        diff: [
          { op: "equal", text: lines },
          { op: "delete", text: "old\n" },
          { op: "insert", text: "new\n" },
          { op: "equal", text: lines },
        ],
      }),
    }),
  );
  view("Copies");
  fireEvent.click(await screen.findByRole("button", { name: /Ada/ }));

  const diff = await screen.findByLabelText("Difference");
  expect(diff.textContent).not.toContain("line 5");
  expect(diff.textContent).toContain("line 11");
  expect(
    screen.getAllByRole("button", { name: "10 unchanged lines" }),
  ).toHaveLength(2);
  fireEvent.click(
    screen.getAllByRole("button", { name: "10 unchanged lines" })[0],
  );
  expect(diff.textContent).toContain("line 5");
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
  expect(rows[1].querySelector('[data-slot="bot-avatar"]')).toBeTruthy();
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
