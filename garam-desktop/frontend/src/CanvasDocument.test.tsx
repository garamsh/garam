import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { useEffect, useState } from "react";
import { afterEach, expect, test, vi } from "vitest";
import * as Y from "yjs";

import { Documents } from "./Documents";
import type { DocumentLink, DocumentUpdated } from "./documentSync";
import {
  DocumentFormat,
  DocumentLevel,
  type HubCore,
  type HubDocument,
  Kind,
} from "./hub";
import { stubHub } from "./stubHub";

afterEach(cleanup);

// Excalidraw draws on a real canvas, which jsdom has none of: this
// stands in for it. It shows the ids of its scene, gives the editor the
// API it updates the scene through, and draws or reports what a test
// asks for.
type Element = { id: string; version: number; isDeleted: boolean };
let scene: Element[] = [];
let report:
  | ((
      elements: Element[],
      state?: { newElement: object | null; multiElement?: object | null },
    ) => void)
  | undefined;
vi.mock("@excalidraw/excalidraw", () => ({
  Excalidraw: ({
    initialData,
    viewModeEnabled,
    excalidrawAPI,
    onChange,
    UIOptions,
  }: {
    initialData: { elements: Element[] };
    viewModeEnabled: boolean;
    excalidrawAPI?: (api: unknown) => void;
    onChange?: (
      elements: Element[],
      state?: { newElement: object | null; multiElement?: object | null },
    ) => void;
    UIOptions: { tools: { image: boolean } };
  }) => {
    const [shown, setShown] = useState(initialData.elements);
    scene = shown;
    report = onChange;
    // Excalidraw gives its API once, as it mounts.
    useEffect(() => {
      excalidrawAPI?.({
        getSceneElements: () => scene,
        updateScene: ({ elements }: { elements: Element[] }) =>
          setShown(elements),
      });
    }, []);
    return (
      <div
        data-testid="board"
        data-view={String(viewModeEnabled)}
        data-images={String(UIOptions.tools.image)}
      >
        {shown.map((e) => e.id).join(",")}
      </div>
    );
  },
}));

const line = (id: string, over: object = {}) =>
  JSON.stringify({
    id,
    type: "rectangle",
    version: 1,
    isDeleted: false,
    ...over,
  });
const el = (id: string, over: object = {}) => JSON.parse(line(id, over));
const canvas = (...lines: string[]) =>
  ["garam-canvas 1", '# {"id":"p1","name":"Cover"}', ...lines].join("\n");

const doc = (content: string): HubDocument => ({
  id: "c1",
  title: "Logo",
  description: "",
  format: DocumentFormat.FormatCanvas,
  folder: "",
  author: "owner",
  editor: "ada",
  version: 3,
  createdAt: "2026-12-12T10:00:00Z",
  changedAt: "2026-12-12T10:00:00Z",
  content,
});

const hubOf = (
  document: HubDocument,
  over: Partial<HubCore> = {},
): HubCore => ({
  ...stubHub,
  participants: async () => [
    {
      id: "owner",
      kind: Kind.KindPerson,
      name: "Sam",
      role: "",
      soul: "",
      look: "",
    },
  ],
  documents: async () => {
    const { content: _, ...summary } = document;
    return [summary];
  },
  document: async () => document,
  documentHtml: async () => "",
  documentAccess: async () => DocumentLevel.LevelEdit,
  ...over,
});

const base64 = (bytes: Uint8Array) => btoa(String.fromCharCode(...bytes));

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
      document: "c1",
      session: "bot",
      update: base64(Y.encodeStateAsUpdate(held, before)),
    });
  };
  return { held, link, bot, text: () => held.getText("content").toString() };
}

const open = async (core: HubCore, link?: DocumentLink) => {
  render(<Documents core={core} link={link} />);
  fireEvent.click(await screen.findByRole("button", { name: "Logo" }));
  await screen.findByRole("heading", { name: "Logo" });
};

test("the owner makes a canvas with a first page", async () => {
  const createDocument = vi.fn(async (draft) => ({
    ...doc(draft.content),
    id: "c9",
  }));
  render(<Documents core={hubOf(doc(canvas()), { createDocument })} />);

  fireEvent.click(await screen.findByRole("button", { name: "New document" }));
  fireEvent.change(screen.getByLabelText("Title"), {
    target: { value: "Logo" },
  });
  fireEvent.change(screen.getByLabelText("Format"), {
    target: { value: "canvas" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Save" }));

  await waitFor(() => expect(createDocument).toHaveBeenCalledTimes(1));
  const made = createDocument.mock.calls[0][0];
  expect(made.format).toBe(DocumentFormat.FormatCanvas);
  expect(made.content.split("\n")[0]).toBe("garam-canvas 1");
  expect(made.content.split("\n")[1]).toMatch(
    /^# \{"id":".+","name":"Page 1"\}$/,
  );
});

test("a canvas reads as a board of its pages, with no image tool", async () => {
  const hub = liveHub(canvas(line("e1"), line("e2")));
  await open(hubOf(doc(canvas(line("e1"), line("e2")))), hub.link);

  const board = await screen.findByTestId("board", {}, { timeout: 5000 });
  expect(board.getAttribute("data-view")).toBe("true");
  expect(board.textContent).toBe("e1,e2");
  expect(screen.getByRole("tab", { name: "Cover" })).toBeTruthy();
  expect(screen.queryByText(/garam-canvas/)).toBeNull();

  fireEvent.click(screen.getByRole("button", { name: "Edit" }));
  await waitFor(() =>
    expect(screen.getByTestId("board").getAttribute("data-view")).toBe("false"),
  );
  expect(screen.getByTestId("board").getAttribute("data-images")).toBe("false");
});

test("what is drawn is sent as the lines it changes, and what a bot draws appears", async () => {
  const hub = liveHub(canvas(line("e1")));
  await open(hubOf(doc(canvas(line("e1")))), hub.link);
  fireEvent.click(screen.getByRole("button", { name: "Edit" }));
  await waitFor(() =>
    expect(screen.getByTestId("board").textContent).toBe("e1"),
  );

  report!([el("e1"), el("e2")]);
  await waitFor(() => expect(hub.text()).toBe(canvas(line("e1"), line("e2"))));
  expect(hub.text().split("\n")).toHaveLength(4);

  hub.bot((t) => t.insert(t.length, "\n" + line("e3")));
  await waitFor(() =>
    expect(screen.getByTestId("board").textContent).toBe("e1,e2,e3"),
  );

  // A report of the scene as it already is sends nothing.
  const before = hub.text();
  report!(scene.map((e) => ({ ...e })));
  expect(hub.text()).toBe(before);

  // An element deleted on the board is a line less.
  report!([el("e1")]);
  await waitFor(() => expect(hub.text()).toBe(canvas(line("e1"))));
});

test("a page is added, and the pages stop at what the hub keeps", async () => {
  const hub = liveHub(canvas());
  await open(hubOf(doc(canvas())), hub.link);
  fireEvent.click(screen.getByRole("button", { name: "Edit" }));
  fireEvent.click(await screen.findByRole("button", { name: "Add page" }));

  await waitFor(() => expect(hub.text().split("\n")).toHaveLength(3));
  expect(hub.text().split("\n")[2]).toMatch(/"name":"Page 2"/);
  expect(screen.getAllByRole("tab")).toHaveLength(2);
  for (let i = 0; i < 30; i++)
    fireEvent.click(screen.getByRole("button", { name: "Add page" }));
  await waitFor(() => expect(screen.getAllByRole("tab")).toHaveLength(32));
  expect(
    (screen.getByRole("button", { name: "Add page" }) as HTMLButtonElement)
      .disabled,
  ).toBe(true);
});

test("a drawing the hub would refuse is told and not sent, and the board goes back", async () => {
  const hub = liveHub(canvas(line("e1")));
  await open(hubOf(doc(canvas(line("e1")))), hub.link);
  fireEvent.click(screen.getByRole("button", { name: "Edit" }));
  await waitFor(() =>
    expect(screen.getByTestId("board").textContent).toBe("e1"),
  );

  const stroke = {
    id: "e2",
    version: 1,
    isDeleted: false,
    points: "x".repeat(17 << 10),
  };
  report!([el("e1"), stroke]);

  expect((await screen.findByRole("alert")).textContent).toBe(
    "One drawing is over 16 KiB: draw it in smaller strokes.",
  );
  expect(hub.text()).toBe(canvas(line("e1")));
});

test("text that does not read as a canvas is shown as it is, and a read of it is no board", async () => {
  const hub = liveHub("my notes\nnot a canvas");
  await open(hubOf(doc("my notes\nnot a canvas")), hub.link);

  expect((await screen.findByRole("alert")).textContent).toBe(
    "This canvas can’t be read.",
  );
  expect(screen.getByText(/my notes/)).toBeTruthy();
  expect(screen.queryByTestId("board")).toBeNull();
  expect(screen.queryByRole("button", { name: "Add page" })).toBeNull();
});

test("text that stops reading as a canvas is never written over, and the board returns when it reads again", async () => {
  const hub = liveHub(canvas(line("e1")));
  await open(hubOf(doc(canvas(line("e1")))), hub.link);
  fireEvent.click(screen.getByRole("button", { name: "Edit" }));
  await waitFor(() =>
    expect(screen.getByTestId("board").textContent).toBe("e1"),
  );

  hub.bot((t) => t.insert(0, "x"));
  expect((await screen.findByRole("alert")).textContent).toBe(
    "This canvas can’t be read.",
  );
  expect(screen.queryByTestId("board")).toBeNull();
  expect(hub.text()).toBe("x" + canvas(line("e1")));

  hub.bot((t) => t.delete(0, 1));
  await waitFor(() =>
    expect(screen.getByTestId("board").textContent).toBe("e1"),
  );
});

test("a read cannot change the canvas", async () => {
  const hub = liveHub(canvas(line("e1")));
  await open(hubOf(doc(canvas(line("e1")))), hub.link);
  await screen.findByTestId("board", {}, { timeout: 5000 });

  expect(screen.queryByRole("button", { name: "Add page" })).toBeNull();
  expect(screen.getByTestId("board").getAttribute("data-view")).toBe("true");
  expect(hub.text()).toBe(canvas(line("e1")));
});

test("a stroke is judged once it is done, not while the pen is down", async () => {
  const hub = liveHub(canvas(line("e1")));
  await open(hubOf(doc(canvas(line("e1")))), hub.link);
  fireEvent.click(screen.getByRole("button", { name: "Edit" }));
  await waitFor(() =>
    expect(screen.getByTestId("board").textContent).toBe("e1"),
  );

  const big = {
    id: "e2",
    version: 1,
    isDeleted: false,
    text: "x".repeat(9 << 10),
  };
  report!([el("e1"), big], { newElement: big });
  expect(screen.queryByRole("alert")).toBeNull();
  expect(hub.text()).toBe(canvas(line("e1")));

  const small = el("e2", { version: 2 });
  report!([el("e1"), small], { newElement: null });
  await waitFor(() =>
    expect(hub.text()).toBe(canvas(line("e1"), line("e2", { version: 2 }))),
  );
  expect(screen.queryByRole("alert")).toBeNull();

  report!([el("e1"), big], { newElement: null });
  expect(await screen.findByRole("alert")).toBeTruthy();
});

test("a line still being drawn is not sent until it is done", async () => {
  const hub = liveHub(canvas(line("e1")));
  await open(hubOf(doc(canvas(line("e1")))), hub.link);
  fireEvent.click(screen.getByRole("button", { name: "Edit" }));
  await waitFor(() =>
    expect(screen.getByTestId("board").textContent).toBe("e1"),
  );

  report!([el("e1"), el("e2")], { newElement: null, multiElement: el("e2") });
  expect(hub.text()).toBe(canvas(line("e1")));
  report!([el("e1"), el("e2")], { newElement: null, multiElement: null });
  await waitFor(() => expect(hub.text()).toBe(canvas(line("e1"), line("e2"))));
});
