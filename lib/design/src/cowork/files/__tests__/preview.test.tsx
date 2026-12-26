import { fireEvent, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it } from "vitest";

import { expectTouchSized, mount } from "../../../testing/cowork";
import { fileOf, memoryFiles } from "../../../testing/files";
import { FileLine } from "../file-line";
import { type FileViewProps, type Renderer } from "../registry";

const Drawn = ({ file, framed, at }: FileViewProps) => (
  <button type="button" className="touch:size-11" onClick={() => at?.(3, 8)}>
    {framed ? "framed" : "plain"} {file.name}
  </button>
);
const renderers: Renderer[] = [
  {
    types: ["x/picture"],
    reads: 1000,
    runs: "inPage",
    preview: "h-49",
    load: async () => Drawn,
  },
  { types: ["x/thing"], reads: 1000, runs: "inPage", load: async () => Drawn },
];

const shown = (type: string, preview = true) => {
  const { port } = memoryFiles();
  const file = fileOf({ name: "a.thing", type, size: 100 });
  return mount(<FileLine file={file} port={port} preview={preview} />, {
    renderers,
  });
};
const caption = () => document.querySelector("figcaption")!;
const contents = () => screen.queryByText(/a\.thing$/, { selector: "button" });
const press = (name: RegExp) =>
  userEvent.click(screen.getByRole("button", { name }));

beforeEach(() => localStorage.clear());

describe("a picture or a PDF in a page", () => {
  it("is drawn over its name and its size", async () => {
    const { container } = shown("x/picture");
    const drawn = await screen.findByText("framed a.thing");
    expect(
      drawn.compareDocumentPosition(caption()) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(caption()).toHaveTextContent("a.thing100 B");
    expectTouchSized(container);
  });

  it("says the page in sight of how many, where its renderer says", async () => {
    shown("x/picture");
    fireEvent.click(await screen.findByText("framed a.thing"));
    expect(caption()).toHaveTextContent("file.pageAt n=3 count=8");
  });

  it("is folded to its line by this person, and stays so here", async () => {
    const first = shown("x/picture");
    await screen.findByText("framed a.thing");
    await press(/^file\.fold/);
    expect(contents()).toBeNull();
    expect(caption()).toHaveTextContent("a.thing100 B");
    first.unmount();

    shown("x/picture");
    await screen.findByRole("button", { name: /^file\.unfold/ });
    expect(contents()).toBeNull();
    await press(/^file\.unfold/);
    expect(await screen.findByText("framed a.thing")).toBeVisible();
  });

  it.each([
    ["another kind of file", "x/thing", true],
    ["a file's own page", "x/picture", false],
  ])("is no preview for %s", async (_, type, preview) => {
    shown(type, preview);
    const drawn = await screen.findByText("plain a.thing");
    expect(
      drawn.compareDocumentPosition(caption()) &
        Node.DOCUMENT_POSITION_PRECEDING,
    ).toBeTruthy();
    expect(screen.queryByRole("button", { name: /^file\.fold/ })).toBeNull();
  });
});
