import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { mount } from "../../../testing/cowork";
import { fileOf, memoryFiles } from "../../../testing/files";
import { FileLine } from "../file-line";

const getDocument = vi.fn();
vi.mock("pdfjs-dist/legacy/build/pdf.mjs", () => ({
  getDocument: (params: unknown) => getDocument(params),
  GlobalWorkerOptions: {},
}));

// Which drawn elements the test says are in sight.
let watched: { el: Element; see: (on: boolean) => void }[] = [];

beforeEach(() => {
  watched = [];
  vi.stubGlobal(
    "IntersectionObserver",
    class {
      constructor(private tell: IntersectionObserverCallback) {}
      observe(el: Element) {
        watched.push({
          el,
          see: (on) =>
            this.tell(
              [{ isIntersecting: on } as IntersectionObserverEntry],
              this as unknown as IntersectionObserver,
            ),
        });
      }
      disconnect() {}
    },
  );
});
afterEach(() => vi.unstubAllGlobals());

const pageOf = (annotations: object[] = []) => ({
  getViewport: ({ scale }: { scale: number }) => ({
    width: 300 * scale,
    height: 200 * scale,
    convertToViewportPoint: (x: number, y: number) => [x, y],
  }),
  render: () => ({ promise: Promise.resolve(), cancel() {} }),
  getAnnotations: async () => annotations,
});

const opening = (doc: object) => {
  const destroy = vi.fn(async () => {});
  getDocument.mockReturnValue({ promise: Promise.resolve(doc), destroy });
  return destroy;
};

const shown = (openExternal?: (url: string) => void) => {
  const { port } = memoryFiles();
  const file = fileOf({ name: "a.pdf", type: "application/pdf" });
  return mount(<FileLine file={file} port={port} />, { openExternal });
};

const pages = () => screen.queryAllByRole("img", { name: /file\.pdfPage/ });

describe("a PDF", () => {
  it("is opened with nothing of it run, and read a part at a time", async () => {
    opening({ numPages: 1, getPage: async () => pageOf() });
    shown();
    await screen.findByRole("region", { name: "a.pdf" });
    expect(getDocument).toHaveBeenLastCalledWith({
      url: "https://files.test/f1",
      enableXfa: false,
      useWasm: false,
      useSystemFonts: false,
      cMapUrl: "/pdfjs/cmaps/",
      standardFontDataUrl: "/pdfjs/standard_fonts/",
      wasmUrl: "/pdfjs/wasm/",
      rangeChunkSize: 4194304,
      disableAutoFetch: true,
      disableStream: true,
    });
  });

  it("draws the pages in sight alone, and lets them go", async () => {
    const getPage = vi.fn(async () => pageOf());
    opening({ numPages: 500, getPage });
    const view = shown();
    await screen.findByRole("region", { name: "a.pdf" });
    expect(pages()).toEqual([]);
    expect(getPage).toHaveBeenCalledTimes(1);

    // The region is drawn before the effect that watches its pages runs.
    await waitFor(() => expect(watched[2]).toBeDefined());
    await act(async () => watched[2].see(true));
    expect(pages()).toHaveLength(1);
    expect(getPage).toHaveBeenLastCalledWith(3);

    await act(async () => watched[2].see(false));
    expect(pages()).toEqual([]);
    view.unmount();
  });

  it("follows a web or mail link, outside the app, and no other", async () => {
    const link = (url: string) => ({
      subtype: "Link",
      url,
      rect: [0, 0, 30, 20],
    });
    opening({
      numPages: 1,
      getPage: async () =>
        pageOf([
          link("https://a.test/"),
          link("mailto:a@a.test"),
          link("ftp://a.test/"),
          link("javascript:alert(1)"),
          { subtype: "Link", rect: [0, 0, 1, 1] },
        ]),
    });
    const open = vi.fn();
    shown(open);
    await screen.findByRole("region", { name: "a.pdf" });
    await waitFor(() => expect(watched[0]).toBeDefined());
    await act(async () => watched[0].see(true));
    await waitFor(() => expect(screen.getAllByRole("link")).toHaveLength(2));
    const [web] = screen.getAllByRole("link");
    expect(web).toHaveAttribute("target", "_blank");
    expect(web).toHaveAttribute("rel", "noopener noreferrer");
    act(() => web.click());
    expect(open).toHaveBeenCalledWith("https://a.test/");
  });

  it("is left to be downloaded where it asks for a password", async () => {
    getDocument.mockImplementation(() => ({
      promise: Promise.reject(
        Object.assign(new Error("No password given"), {
          name: "PasswordException",
        }),
      ),
      destroy: async () => {},
    }));
    shown();
    await waitFor(() =>
      expect(screen.queryByRole("button", { name: /file\.open/ })).toBeNull(),
    );
    expect(screen.queryByRole("region", { name: "a.pdf" })).toBeNull();
    expect(
      screen.getByRole("button", { name: /file\.download/ }),
    ).toBeVisible();
  });
});

describe("a PDF's preview in a page", () => {
  it("says which of its pages is in the middle of its box", async () => {
    opening({ numPages: 8, getPage: async () => pageOf() });
    const { port } = memoryFiles();
    const file = fileOf({ name: "a.pdf", type: "application/pdf" });
    mount(<FileLine file={file} port={port} preview />);
    const region = await screen.findByRole("region", { name: "a.pdf" });
    const caption = document.querySelector("figcaption")!;
    await waitFor(() =>
      expect(caption).toHaveTextContent("file.pageAt n=1 count=8"),
    );
    // Sheets 100 high in a box 200 high, scrolled to the third.
    [...region.children].forEach((sheet, i) => {
      Object.defineProperty(sheet, "offsetTop", { value: i * 100 });
      Object.defineProperty(sheet, "offsetHeight", { value: 100 });
    });
    Object.defineProperty(region, "offsetTop", { value: 0 });
    Object.defineProperty(region, "clientHeight", { value: 200 });
    region.scrollTop = 250;
    fireEvent.scroll(region);
    expect(caption).toHaveTextContent("file.pageAt n=4 count=8");
  });
});
