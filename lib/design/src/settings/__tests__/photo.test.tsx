import { fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  afterEach,
  beforeEach,
  describe,
  expect,
  it,
  onTestFinished,
  vi,
} from "vitest";

import { SettingsProvider } from "../env";
import { PHOTO_SIDE } from "../photo-crop";
import { cut, moved, WHOLE, zoomed } from "../photo-frame";
import { type ProfileAccount, ProfileSettings } from "../profile";

const t = (word: string) => word;
const wide = { width: 400, height: 200 };

const drawImage = vi.fn();
const bitmap = { width: 400, height: 200, close: vi.fn() };

beforeEach(() => {
  vi.stubGlobal(
    "createImageBitmap",
    vi.fn(async () => bitmap),
  );
  let made = 0;
  URL.createObjectURL = () => `blob:picture${++made}`;
  URL.revokeObjectURL = () => {};
  vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue({
    fillRect: () => {},
    drawImage,
  } as unknown as CanvasRenderingContext2D);
  vi.spyOn(HTMLCanvasElement.prototype, "toBlob").mockImplementation(function (
    this: HTMLCanvasElement,
    done,
    type,
  ) {
    done(new Blob([`${this.width}x${this.height}`], { type }));
  });
});
afterEach(() => {
  vi.restoreAllMocks();
  drawImage.mockClear();
});

function show(photo?: Extract<ProfileAccount, { signedIn: true }>["photo"]) {
  return render(
    <SettingsProvider env={{ t }}>
      <ProfileSettings
        account={{ signedIn: true, name: "Sam", signOut: () => {}, photo }}
      />
    </SettingsProvider>,
  );
}

const port = (url?: string) => ({
  url,
  save: vi.fn(async (_square: Blob) => {}),
  remove: vi.fn(async () => {}),
});

function choose(type = "image/png", size = 10) {
  const file = new File([new Uint8Array(size)], "a", { type });
  fireEvent.change(screen.getByTestId("photo-file"), {
    target: { files: [file] },
  });
}

describe("the frame", () => {
  it("never leaves a gap inside the circle", () => {
    expect(moved(wide, WHOLE, 9, 9)).toEqual({ zoom: 1, x: 0.5, y: 0 });
    const close = moved(wide, zoomed(wide, WHOLE, 2), 9, 9);
    expect(zoomed(wide, close, 0)).toEqual({ zoom: 1, x: 0.5, y: 0 });
  });

  it("cuts the square under the circle", () => {
    expect(cut(wide, WHOLE)).toEqual({ left: 100, top: 0, side: 200 });
    expect(cut(wide, moved(wide, WHOLE, 9, 0))).toEqual({
      left: 0,
      top: 0,
      side: 200,
    });
  });
});

describe("the picture", () => {
  it("is not offered where the app keeps none", () => {
    show();
    expect(screen.queryByRole("button", { name: "prefs.photo" })).toBeNull();
    expect(screen.queryByTestId("photo-file")).toBeNull();
  });

  it.each(["wide", "phone"])(
    "can be taken away where the app takes no new one, on a %s screen",
    async (screens) => {
      const was = window.matchMedia;
      onTestFinished(() => void vi.stubGlobal("matchMedia", was));
      vi.stubGlobal("matchMedia", () => ({
        matches: screens === "phone",
        addEventListener: () => {},
        removeEventListener: () => {},
      }));
      const { save: _, ...photo } = port("/photo");
      show(photo);
      expect(screen.queryByTestId("photo-file")).toBeNull();

      await userEvent.click(
        screen.getByRole("button", { name: "prefs.photo" }),
      );
      expect(screen.queryByText("prefs.photoChange")).toBeNull();
      await userEvent.click(screen.getByText("prefs.photoRemove"));

      expect(photo.remove).toHaveBeenCalledOnce();
      // Nothing is left to press.
      expect(screen.queryByRole("button", { name: "prefs.photo" })).toBeNull();
    },
  );

  it("sends only the framed square", async () => {
    const photo = port();
    show(photo);
    choose();
    await userEvent.click(
      await screen.findByRole("button", { name: "prefs.save" }),
    );
    const sent = photo.save.mock.calls[0]?.[0];
    expect(sent?.type).toBe("image/jpeg");
    expect(await sent?.text()).toBe(`${PHOTO_SIDE}x${PHOTO_SIDE}`);
    expect(drawImage.mock.calls[0]?.slice(1, 5)).toEqual([100, 0, 200, 200]);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("keeps the window and offers again where saving fails", async () => {
    const photo = port();
    photo.save.mockRejectedValueOnce(new Error("no"));
    show(photo);
    choose();
    await userEvent.click(
      await screen.findByRole("button", { name: "prefs.save" }),
    );
    expect(screen.getByRole("alert").textContent).toBe("prefs.photoSaveFailed");
    await userEvent.click(screen.getByRole("button", { name: "prefs.retry" }));
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("says a file cannot be opened by its kind, size or contents", async () => {
    show(port());
    for (const [type, size] of [
      ["image/heic", 10],
      ["image/png", 10 * 1024 * 1024 + 1],
    ] as const) {
      choose(type, size);
      expect((await screen.findByRole("alert")).textContent).toContain(
        "prefs.photoBad",
      );
      await userEvent.click(
        screen.getByRole("button", { name: "prefs.cancel" }),
      );
    }
    expect(createImageBitmap).not.toHaveBeenCalled();
    vi.mocked(createImageBitmap).mockRejectedValueOnce(new Error("torn"));
    choose();
    expect((await screen.findByRole("alert")).textContent).toContain(
      "prefs.photoBad",
    );
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("is brought back where taking it away fails", async () => {
    const photo = port("/me.jpg");
    photo.remove.mockRejectedValueOnce(new Error("no"));
    const { container } = show(photo);
    await userEvent.click(screen.getByRole("button", { name: "prefs.photo" }));
    await userEvent.click(
      screen.getByRole("menuitem", { name: "prefs.photoRemove" }),
    );
    expect((await screen.findByRole("alert")).textContent).toContain(
      "prefs.photoRemoveFailed",
    );
    expect(container.querySelector("img")?.getAttribute("src")).toBe("/me.jpg");
  });
});
