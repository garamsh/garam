import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";

import { mount } from "../../../testing/cowork";
import { fileOf, memoryFiles, refusal } from "../../../testing/files";
import { FilePage } from "../file-page";

// The page as its screen holds it: "move" is a change of it from outside.
function Screen({ from }: { from: number }) {
  const [version, setVersion] = useState(from);
  return (
    <>
      <button onClick={() => setVersion(version + 1)}>move</button>
      <FilePage page="f1" version={version} readOnly={false} />
    </>
  );
}

const move = () =>
  userEvent.click(screen.getByRole("button", { name: "move" }));

describe("a page that holds a file", () => {
  it("puts a new file over the version a new title left", async () => {
    const { port, pages } = memoryFiles();
    const start = vi.spyOn(port, "startUpload");
    pages.set("f1", fileOf({ version: 1 }));
    const view = mount(<Screen from={1} />, { files: port, renderers: [] });
    await screen.findByText("plan.pdf");

    // A new title moves the version and leaves the file.
    pages.set("f1", fileOf({ version: 2 }));
    const asked = vi.spyOn(port, "about");
    await move();
    await waitFor(() => expect(asked).toHaveBeenCalled());
    await userEvent.upload(
      view.container.querySelector<HTMLInputElement>("input[type=file]")!,
      new File(["n"], "n.pdf"),
    );

    await waitFor(() =>
      expect(start).toHaveBeenCalledWith(
        expect.objectContaining({ target: { page: "f1", version: 2 } }),
      ),
    );
  });

  it("shows the file the page went back to", async () => {
    const { port, pages } = memoryFiles();
    pages.set("f1", fileOf({ name: "new.pdf", version: 2 }));
    mount(<Screen from={2} />, { files: port, renderers: [] });
    await screen.findByText("new.pdf");

    pages.set("f1", fileOf({ name: "old.pdf", version: 3 }));
    await move();

    expect(await screen.findByText("old.pdf")).toBeVisible();
    expect(screen.queryByText("new.pdf")).toBeNull();
  });

  const show = (files: ReturnType<typeof memoryFiles>["port"]) =>
    mount(<FilePage page="f1" version={1} readOnly={false} />, {
      files,
      renderers: [],
    });

  it("says that there is no file", async () => {
    show(memoryFiles().port);
    expect(await screen.findByText("file.none")).toBeVisible();
  });

  it("says that the file was not read, and reads it when asked again", async () => {
    const { port, pages } = memoryFiles();
    pages.set("f1", fileOf());
    const about = vi
      .spyOn(port, "about")
      .mockRejectedValueOnce(refusal("internal", { status: 500 }));
    show(port);
    expect(await screen.findByRole("alert")).toHaveTextContent("file.notRead");

    await userEvent.click(screen.getByRole("button", { name: "file.retry" }));
    expect(await screen.findByText("plan.pdf")).toBeVisible();
    expect(about).toHaveBeenCalledTimes(2);
  });

  it("asks for no new file where none can be kept", async () => {
    const { port, pages } = memoryFiles();
    pages.set("f1", fileOf());
    const room = vi.spyOn(port, "room").mockResolvedValue({
      usable: false,
      fileLimit: 0,
      left: 0,
      returning: 0,
    });
    const view = show(port);
    await screen.findByText("plan.pdf");
    await waitFor(() => expect(room).toHaveBeenCalled());
    await waitFor(() =>
      expect(view.container.querySelector("input[type=file]")).toBeNull(),
    );
    expect(screen.queryByRole("button", { name: "file.replace" })).toBeNull();
  });

  it.each([
    ["is not there", { status: 404 }],
    ["may not be read", { status: 403, code: "cowork.no_access" }],
  ])("does not say there is no file where it %s", async (_, more) => {
    const { port } = memoryFiles();
    port.about = async () => {
      throw refusal("x", more);
    };
    show(port);
    expect(await screen.findByRole("alert")).toHaveTextContent("file.notRead");
    expect(screen.queryByText("file.none")).toBeNull();
  });
});
