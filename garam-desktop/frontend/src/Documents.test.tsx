import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { FRAME_POLICY, frameDocument } from "./DocumentFrame";
import { Documents } from "./Documents";
import {
  DocumentFormat,
  type DocumentSummary,
  type HubCore,
  type HubDocument,
  Kind,
  type Participant,
} from "./hub";
import { stubHub } from "./stubHub";
import { stubOrganization } from "./stubOrganization";
import { stubRegisteredBots } from "./stubRegisteredBots";

afterEach(cleanup);

const who = (id: string, kind: Participant["kind"], name: string) => ({
  id,
  kind,
  name,
  role: "",
  look: "",
});

const summary = (over: Partial<DocumentSummary>): DocumentSummary => ({
  id: "d1",
  title: "Plan",
  description: "What we do next",
  format: DocumentFormat.FormatMarkdown,
  folder: "",
  author: "ada",
  editor: "ada",
  version: 3,
  createdAt: "2026-12-11T10:00:00Z",
  changedAt: "2026-12-11T10:00:00Z",
  ...over,
});

// What a bot may write to reach the page: script, a handler, a call of
// the core and a link out.
const HOSTILE =
  '<p>kept</p><script>window.ran = true</script><img src="x" onerror="window.ran = true">' +
  '<a href="https://evil.example" target="_top">out</a><form action="https://evil.example"><button>go</button></form>';

const hubOf = (
  documents: HubDocument[],
  over: Partial<HubCore> = {},
): HubCore => ({
  ...stubHub,
  ...stubOrganization,
  ...stubRegisteredBots,
  participants: async () => [
    who("owner", Kind.KindPerson, "Sam"),
    who("ada", Kind.KindBot, "Ada"),
  ],
  documents: async () => documents.map(({ content: _, ...summary }) => summary),
  document: async (id) => {
    const found = documents.find((document) => document.id === id);
    if (!found) throw new Error("no such document");
    return found;
  },
  documentHtml: async (id) =>
    documents.find((document) => document.id === id)!.content,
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
  ...over,
});

// Opens the document's ⋯ menu and picks one of its items.
async function pick(name: string) {
  fireEvent.keyDown(await screen.findByRole("button", { name: "More" }), {
    key: "Enter",
  });
  fireEvent.click(await screen.findByRole("menuitem", { name }));
}

test("lists the documents in a tree, a folder's inside it, and says nothing of the format", async () => {
  render(
    <Documents
      core={hubOf([
        { ...summary({}), content: "# Plan" },
        {
          ...summary({
            id: "d2",
            title: "Notes",
            format: DocumentFormat.FormatText,
            folder: "f1",
          }),
          content: "plain",
        },
      ])}
    />,
  );

  const tree = await screen.findByRole("navigation", { name: "Documents" });
  await within(tree).findByRole("button", { name: "Plan" });
  const rows = within(tree)
    .getAllByRole("button")
    .map((row) => row.textContent);
  // A folder says who it is shared with, a document nothing but its name.
  expect(rows).toEqual(["SpecsOnly you", "Notes", "Plan"]);
  expect(tree.textContent).not.toMatch(/Markdown|Text|HTML|\.md|\.txt/);

  fireEvent.click(within(tree).getByRole("button", { name: /^Specs/ }));
  expect(within(tree).queryByRole("button", { name: "Notes" })).toBeNull();
  fireEvent.click(within(tree).getByRole("button", { name: /^Specs/ }));
  await within(tree).findByRole("button", { name: "Notes" });
});

test("shows text as text, in the page and in no frame", async () => {
  const { container } = render(
    <Documents
      core={hubOf([
        {
          ...summary({ format: DocumentFormat.FormatText }),
          content: "<b>not bold</b>\nline",
        },
      ])}
    />,
  );

  fireEvent.click(await screen.findByRole("button", { name: "Plan" }));

  const text = await screen.findByText(/not bold/);
  expect(text.tagName).toBe("PRE");
  expect(text.textContent).toBe("<b>not bold</b>\nline");
  expect(container.querySelector("b")).toBeNull();
  expect(container.querySelector("iframe")).toBeNull();
});

test.each([DocumentFormat.FormatMarkdown, DocumentFormat.FormatHTML])(
  "shows %s in a frame sandboxed of everything, under a policy that loads nothing",
  async (format) => {
    window.ran = undefined;
    const { container } = render(
      <Documents
        core={hubOf([{ ...summary({ format }), content: HOSTILE }])}
      />,
    );

    fireEvent.click(await screen.findByRole("button", { name: "Plan" }));

    const frame = (await screen.findByTitle("Plan")) as HTMLIFrameElement;
    expect(frame.tagName).toBe("IFRAME");
    // Present and empty: no script, no same origin, so no reach into the
    // page or the core's methods, no form, no popup and no navigation of
    // the page.
    expect(frame.getAttribute("sandbox")).toBe("");
    expect(frame.getAttribute("referrerpolicy")).toBe("no-referrer");
    expect(frame.getAttribute("src")).toBeNull();
    expect(frame.getAttribute("srcdoc")).toBe(frameDocument(HOSTILE));
    // What the core answered is in the frame's own document and nowhere
    // in the page's.
    expect(container.querySelector("script")).toBeNull();
    expect(container.querySelector("img")).toBeNull();
    expect(container.querySelector("form")).toBeNull();
    expect(container.querySelector('a[href^="https:"]')).toBeNull();
    expect(container.textContent).not.toContain("kept");
    expect(window.ran).toBeUndefined();
  },
);

test("the frame's own document holds the policy before anything else", () => {
  const shown = frameDocument("<p>kept</p>");
  const head = new DOMParser().parseFromString(shown, "text/html").head;
  const first = head.querySelector("meta[http-equiv]")!;

  expect(first.getAttribute("http-equiv")).toBe("Content-Security-Policy");
  expect(first.getAttribute("content")).toBe(FRAME_POLICY);
  expect(head.querySelector("meta[http-equiv] ~ *")).not.toBeNull();
  expect(shown.indexOf(FRAME_POLICY)).toBeLessThan(shown.indexOf("<p>kept"));
  expect(FRAME_POLICY.split("; ")).toEqual([
    "default-src 'none'",
    "img-src data:",
    "style-src 'unsafe-inline'",
    "base-uri 'none'",
    "form-action 'none'",
  ]);
});

test("the owner writes a new document in the folder that is open", async () => {
  const createDocument = vi.fn(async () => ({
    ...summary({ id: "d9", title: "Brief", author: "owner" }),
    content: "",
  }));
  const core = hubOf([], { createDocument });
  const view = render(<Documents core={core} />);

  fireEvent.click(await screen.findByRole("button", { name: /^Specs/ }));
  view.rerender(<Documents core={core} ask={{ what: "document" }} />);
  const save = screen.getByRole("button", { name: "Save" });
  expect((save as HTMLButtonElement).disabled).toBe(true);
  fireEvent.change(screen.getByLabelText("Title"), {
    target: { value: "Brief" },
  });
  fireEvent.change(screen.getByLabelText("Description"), {
    target: { value: "for Ada" },
  });
  fireEvent.change(screen.getByLabelText("Format"), {
    target: { value: "html" },
  });
  fireEvent.click(save);

  await waitFor(() =>
    expect(createDocument).toHaveBeenCalledWith({
      title: "Brief",
      description: "for Ada",
      format: DocumentFormat.FormatHTML,
      content: "",
      folder: "f1",
      version: 0,
    }),
  );
});

test("the owner changes a document's details and moves it, and reads why a change is refused", async () => {
  const changeDocument = vi
    .fn()
    .mockRejectedValueOnce(new Error("a document needs a title"))
    .mockResolvedValueOnce({ ...summary({ title: "Plan v2" }), content: "x" });
  const moveDocument = vi.fn(async () => summary({ folder: "f1" }));
  render(
    <Documents
      core={hubOf([{ ...summary({}), content: "# Plan" }], {
        changeDocument,
        moveDocument,
      })}
    />,
  );

  fireEvent.click(await screen.findByRole("button", { name: "Plan" }));
  await pick("Details");
  const title = await screen.findByLabelText("Title");
  expect((title as HTMLInputElement).value).toBe("Plan");
  fireEvent.change(title, { target: { value: "Plan v2" } });
  fireEvent.change(screen.getByLabelText("Folder"), {
    target: { value: "f1" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Save" }));

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t save the document: a document needs a title",
  );
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await screen.findByRole("button", { name: "More" });
  expect(changeDocument).toHaveBeenLastCalledWith("d1", {
    title: "Plan v2",
    description: "What we do next",
    format: DocumentFormat.FormatMarkdown,
    content: "# Plan",
    folder: "f1",
    version: 3,
  });
  expect(moveDocument).toHaveBeenCalledWith("d1", "f1");
});

test("the owner removes a document after saying so", async () => {
  const removeDocument = vi.fn(async () => {});
  render(
    <Documents
      core={hubOf([{ ...summary({}), content: "# Plan" }], { removeDocument })}
    />,
  );

  fireEvent.click(await screen.findByRole("button", { name: "Plan" }));
  await pick("Remove");
  const ask = await screen.findByRole("alertdialog");
  expect(removeDocument).not.toHaveBeenCalled();
  fireEvent.click(within(ask).getByRole("button", { name: "Remove" }));

  await waitFor(() => expect(removeDocument).toHaveBeenCalledWith("d1"));
  await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
});

declare global {
  interface Window {
    ran?: boolean;
  }
}

test("searches every document by title and says when none matches", async () => {
  render(
    <Documents
      core={hubOf([
        { ...summary({}), content: "" },
        { ...summary({ id: "d2", title: "Notes" }), content: "" },
      ])}
    />,
  );
  const search = await screen.findByLabelText("Search all documents");

  fireEvent.change(search, { target: { value: "pla" } });
  expect(screen.queryByRole("button", { name: "Notes" })).toBeNull();
  expect(screen.getByRole("button", { name: "Plan" })).toBeDefined();

  fireEvent.change(search, { target: { value: "zzz" } });
  expect(screen.getByText("No document matches")).toBeDefined();
});
