import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { expect, test, vi } from "vitest";

import { LeftFolders } from "./LeftFolders";

const old = { bot: "reviewer", uid: "uid-1" };
const leftFolderSize = async () => 3 * 1024 * 1024;

test("shows nothing where nothing is left", async () => {
  const leftFolders = vi.fn(async () => []);
  const { container } = render(
    <LeftFolders
      core={{
        leftFolderSize,
        leftFolders,
        removeLeftFolders: async () => ({ trashUnavailable: false }),
      }}
    />,
  );

  await waitFor(() => expect(leftFolders).toHaveBeenCalled());

  expect(container.textContent).toBe("");
});

test("moves a deleted bot's folders to the trash", async () => {
  const leftFolders = vi
    .fn()
    .mockResolvedValueOnce([old])
    .mockResolvedValue([]);
  const removeLeftFolders = vi.fn(async () => ({ trashUnavailable: false }));
  render(
    <LeftFolders core={{ leftFolders, leftFolderSize, removeLeftFolders }} />,
  );
  await screen.findByText("3.0 MB");

  fireEvent.click(screen.getByRole("button", { name: "Move to trash" }));

  await waitFor(() => expect(screen.queryByText("reviewer")).toBeNull());
  expect(removeLeftFolders).toHaveBeenCalledWith("uid-1", false);
});

test("removes for good only where asked again for want of a trash", async () => {
  const removeLeftFolders = vi.fn(async (_: string, permanent: boolean) => ({
    trashUnavailable: !permanent,
  }));
  render(
    <LeftFolders
      core={{
        leftFolders: async () => [old],
        leftFolderSize,
        removeLeftFolders,
      }}
    />,
  );
  await screen.findByText("reviewer");
  fireEvent.click(screen.getByRole("button", { name: "Move to trash" }));

  fireEvent.click(
    await screen.findByRole("button", { name: "Delete for good" }),
  );

  await waitFor(() =>
    expect(removeLeftFolders).toHaveBeenLastCalledWith("uid-1", true),
  );
});

test("names a bot before its folders are measured", async () => {
  render(
    <LeftFolders
      core={{
        leftFolders: async () => [old],
        leftFolderSize: () => new Promise<number>(() => {}),
        removeLeftFolders: async () => ({ trashUnavailable: false }),
      }}
    />,
  );

  await screen.findByText("reviewer");
  expect(screen.getByRole("button", { name: "Move to trash" })).toBeDefined();
});

test("says so where the folders cannot be read", async () => {
  render(
    <LeftFolders
      core={{
        leftFolders: async () => {
          throw new Error("POST /daemon/v1alpha1/folders: 503");
        },
        leftFolderSize,
        removeLeftFolders: async () => ({ trashUnavailable: false }),
      }}
    />,
  );

  await screen.findByText(
    "Couldn’t read the folders of deleted bots. Check the garam bot service.",
  );
});
