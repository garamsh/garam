import { afterEach, expect, test, vi } from "vitest";

import {
  CoworkFileService,
  CoworkPageService,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import { filePort } from "./coworkFiles";

vi.mock(
  "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app",
  () => ({
    CoworkFileService: {
      Start: vi.fn(),
      PartAddress: vi.fn(),
    },
    CoworkPageService: { Children: vi.fn() },
  }),
);

afterEach(() => vi.unstubAllGlobals());

test("a part goes to the address the core mints for it", async () => {
  vi.mocked(CoworkFileService.PartAddress).mockResolvedValue("http://x/a");
  const sent = vi.fn(async () => new Response(null, { status: 204 }));
  vi.stubGlobal("fetch", sent);
  const bytes = new Blob(["abc"]);
  const signal = new AbortController().signal;

  await filePort("s").putPart("u", 2, bytes, signal);

  expect(CoworkFileService.PartAddress).toHaveBeenCalledWith("s", "u", 2);
  expect(sent).toHaveBeenCalledWith(
    "http://x/a",
    expect.objectContaining({ method: "PUT", body: bytes, signal }),
  );
});

test("a refused part rejects with what the port said", async () => {
  vi.mocked(CoworkFileService.PartAddress).mockResolvedValue("http://x/a");
  const said = { status: 409, code: "cowork.files_full", left: 5 };
  vi.stubGlobal("fetch", async () => Response.json(said, { status: 409 }));

  const refused = filePort("s").putPart(
    "u",
    0,
    new Blob(),
    new AbortController().signal,
  );

  await expect(refused).rejects.toMatchObject(said);
});

test("a refused call carries its code and the numbers it says", async () => {
  vi.mocked(CoworkFileService.Start).mockRejectedValue(
    new Error("full", {
      cause: {
        status: 409,
        code: "cowork.files_full",
        params: { left: "12", returning: "34" },
      },
    }),
  );

  const refused = filePort("s").startUpload({
    name: "a.pdf",
    size: 100,
    target: { parent: "" },
  });

  await expect(refused).rejects.toMatchObject({
    status: 409,
    code: "cowork.files_full",
    left: 12,
    returning: 34,
  });
});

test("the key of an upload not finished is kept until dropped", async () => {
  const port = filePort("s");
  expect(await port.readReply("k")).toBe("");

  await port.keepReply("k", "u1");
  expect(await port.readReply("k")).toBe("u1");

  await port.dropReply("k");
  expect(await port.readReply("k")).toBe("");
});

test("a folder's pages are read from the space, in their order", async () => {
  vi.mocked(CoworkPageService.Children).mockResolvedValue([
    { id: "b", parent: "d" },
    { id: "a", parent: "d" },
  ] as never);

  expect(await filePort("s").listChildren("d")).toEqual(["b", "a"]);
  expect(CoworkPageService.Children).toHaveBeenCalledWith("s", "d");
});
