import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { LeftFolders } from "./LeftFolders";

afterEach(cleanup);

const old = { bot: "reviewer", uid: "uid-1" };
const leftFolderSize = async () => 3 * 1024 * 1024;

test("shows nothing where nothing is left", async () => {
  const leftFolders = vi.fn(async () => []);
  const { container } = render(
    <LeftFolders
      core={{
        leftFolderSize,
        leftFolders,
        removeLeftFolders: async () => ({
          trashUnavailable: false,
          mounted: false,
        }),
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
  const removeLeftFolders = vi.fn(async () => ({
    trashUnavailable: false,
    mounted: false,
  }));
  render(
    <LeftFolders core={{ leftFolders, leftFolderSize, removeLeftFolders }} />,
  );
  await screen.findByText("3.0 MB");
  // Said where the button is, before it is pressed.
  screen.getByText("Its logins and keys are deleted for good.");

  fireEvent.click(screen.getByRole("button", { name: "Move to trash" }));

  await waitFor(() => expect(screen.queryByText("reviewer")).toBeNull());
  expect(removeLeftFolders).toHaveBeenCalledWith("uid-1", false);
});

test("removes for good only once confirmed for want of a trash", async () => {
  const removeLeftFolders = vi.fn(async (_: string, permanent: boolean) => ({
    trashUnavailable: !permanent,
    mounted: false,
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
  const toTrash = () =>
    fireEvent.click(screen.getByRole("button", { name: "Move to trash" }));

  toTrash();
  fireEvent.click(await screen.findByRole("button", { name: "Cancel" }));

  expect(screen.queryByRole("alertdialog")).toBeNull();
  expect(removeLeftFolders).not.toHaveBeenCalledWith("uid-1", true);

  toTrash();
  fireEvent.click(
    await screen.findByRole("button", { name: "Delete for good" }),
  );

  await waitFor(() =>
    expect(removeLeftFolders).toHaveBeenLastCalledWith("uid-1", true),
  );
});

test("says so where a disk is mounted in the folders", async () => {
  render(
    <LeftFolders
      core={{
        leftFolders: async () => [old],
        leftFolderSize,
        removeLeftFolders: async () => ({
          trashUnavailable: false,
          mounted: true,
        }),
      }}
    />,
  );
  await screen.findByText("reviewer");

  fireEvent.click(screen.getByRole("button", { name: "Move to trash" }));

  await screen.findByText(/Unmount the disk/);
});

test("names a bot before its folders are measured", async () => {
  render(
    <LeftFolders
      core={{
        leftFolders: async () => [old],
        leftFolderSize: () => new Promise<number>(() => {}),
        removeLeftFolders: async () => ({
          trashUnavailable: false,
          mounted: false,
        }),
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
        removeLeftFolders: async () => ({
          trashUnavailable: false,
          mounted: false,
        }),
      }}
    />,
  );

  await screen.findByText(
    "Couldn’t read the folders of deleted bots. Check the garam bot service.",
  );
});

test("names a bot with a second work folder, with nothing to remove", async () => {
  const leftFolderSize = vi.fn(async () => 0);
  render(
    <LeftFolders
      core={{
        leftFolders: async () => [{ bot: "reviewer", uid: "", kept: true }],
        leftFolderSize,
        removeLeftFolders: async () => ({
          trashUnavailable: false,
          mounted: false,
        }),
      }}
    />,
  );

  await screen.findByText("Bots with a second work folder");
  screen.getByText("reviewer");
  expect(screen.queryByText("Folders of deleted bots")).toBeNull();
  expect(screen.queryByRole("button")).toBeNull();
  expect(leftFolderSize).not.toHaveBeenCalled();
});
