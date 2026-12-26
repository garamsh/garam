import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { expectTouchSized, mount } from "../../../testing/cowork";
import { fileOf, memoryFiles } from "../../../testing/files";
import { FileLine } from "../file-line";
import { RENDERERS, type Renderer } from "../registry";

const drawing = (
  types: string[],
  load: Renderer["load"] = async () =>
    function Drawn({ file }) {
      return <p>contents of {file.name}</p>;
    },
): Renderer => ({ types, reads: 1000, runs: "inPage", load });

const file = (over = {}) =>
  fileOf({ name: "a.thing", type: "x/thing", size: 100, ...over });

const download = (name = "a.thing") =>
  screen.getByRole("button", { name: `file.download name=${name}` });
const openButton = () => screen.queryByRole("button", { name: /^file\.open/ });

afterEach(() => vi.restoreAllMocks());

// What a file looks like where nothing draws it.
const expectDownloadLook = async () => {
  await waitFor(() => expect(openButton()).toBeNull());
  expect(screen.getByText("a.thing")).toBeVisible();
  expect(screen.getByText("100 B")).toBeVisible();
  expect(download()).toBeVisible();
  expect(screen.queryByText(/contents of a/)).toBeNull();
};

describe("a file's line", () => {
  it("draws what the registry says for its type, and no type of its own", async () => {
    const { port } = memoryFiles();
    mount(<FileLine file={file()} port={port} />, {
      renderers: [drawing(["x/thing"])],
    });
    expect(await screen.findByText("contents of a.thing")).toBeVisible();
  });

  it("opens large over a shade that leaves the page sharp", async () => {
    const { port } = memoryFiles();
    mount(<FileLine file={file()} port={port} />, {
      renderers: [drawing(["x/thing"])],
    });
    await userEvent.click(openButton()!);

    expect(document.querySelector('[data-slot="dialog-overlay"]')).toHaveClass(
      "flat-shade",
    );
  });

  it("draws nothing of a picture where the table has no entry for one", async () => {
    const { port } = memoryFiles();
    mount(<FileLine file={file({ type: "image/png" })} port={port} />, {
      renderers: RENDERERS.filter((r) => !r.types.includes("image/png")),
    });
    await expectDownloadLook();
    expect(screen.queryByRole("img", { name: "a.thing" })).toBeNull();
  });

  it.each([
    ["of an unknown type", file(), [drawing(["x/other"])]],
    ["too large", file({ size: 100 }), [{ ...drawing(["x/thing"]), reads: 9 }]],
    [
      "whose renderer does not load",
      file(),
      [drawing(["x/thing"], () => Promise.reject(new Error("no chunk")))],
    ],
    [
      "whose renderer throws",
      file(),
      [
        drawing(["x/thing"], async () => () => {
          throw new Error("bad bytes");
        }),
      ],
    ],
  ])("leaves a file %s to be downloaded", async (_, shown, renderers) => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    const { port } = memoryFiles();
    mount(<FileLine file={shown} port={port} />, { renderers });
    await expectDownloadLook();
  });

  it("keeps one file's fault from the file beside it", async () => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    const { port } = memoryFiles();
    mount(
      <>
        <FileLine
          file={file({ page: "bad", name: "b.bad", type: "x/bad" })}
          port={port}
        />
        <FileLine file={file()} port={port} />
      </>,
      {
        renderers: [
          drawing(["x/bad"], async () => () => {
            throw new Error("bad bytes");
          }),
          drawing(["x/thing"]),
        ],
      },
    );
    expect(await screen.findByText("contents of a.thing")).toBeVisible();
    expect(download("b.bad")).toBeVisible();
  });

  it("downloads through the port, and says where that failed", async () => {
    const { port } = memoryFiles();
    port.download = vi.fn(async () => {
      throw new Error("no");
    });
    mount(<FileLine file={file()} port={port} />);
    await userEvent.click(download());
    expect(port.download).toHaveBeenCalledWith("f1");
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "file.notDownloaded",
    );
  });

  it("opens large and closes again by the keyboard alone", async () => {
    const user = userEvent.setup();
    const { port } = memoryFiles();
    const { container } = mount(<FileLine file={file()} port={port} />, {
      renderers: [drawing(["x/thing"])],
    });
    await screen.findByText("contents of a.thing");
    expectTouchSized(container);
    await user.tab();
    expect(openButton()).toHaveFocus();
    await user.keyboard("{Enter}");
    const dialog = screen.getByRole("dialog", { name: "a.thing" });
    expect(
      await within(dialog).findByText("contents of a.thing"),
    ).toBeVisible();
    expectTouchSized(dialog);
    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(openButton()).toHaveFocus();
  });
});
