import { afterEach, describe, expect, it, vi } from "vitest";

const files = [
  {
    name: "garam_0.1.0_amd64.deb",
    product: "garam",
    kind: "deb",
    size: 1048576,
    sha256: "a".repeat(64),
    signature: "garam_0.1.0_amd64.deb.sig",
  },
];
const index = {
  releases: [
    {
      version: "0.1.0",
      prerelease: false,
      date: "2026-12-12T00:00:00Z",
      files,
    },
  ],
};

async function load(releasesUrl: string | undefined) {
  vi.resetModules();
  vi.stubEnv("GARAM_RELEASES_URL", releasesUrl ?? "");
  return (await import("../api/list-releases")).listReleases;
}

afterEach(() => {
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
});

describe("listReleases", () => {
  it("is unconfigured without a storage address", async () => {
    const list = await load(undefined);
    expect(await list()).toEqual({ state: "unconfigured" });
  });

  it("reads index.json under the storage address", async () => {
    const fetchMock = vi.fn(async () => Response.json(index));
    vi.stubGlobal("fetch", fetchMock);
    const list = await load("https://dl.example.test/");
    const listing = await list();
    expect((fetchMock.mock.calls as unknown[][])[0]?.[0]).toBe(
      "https://dl.example.test/index.json",
    );
    expect(listing.state).toBe("ready");
  });

  it("refuses an index that is not the manifest shape", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => Response.json({ releases: [{ version: "x" }] })),
    );
    const list = await load("https://dl.example.test");
    expect(await list()).toEqual({ state: "unreachable" });
  });

  it("refuses a file name that climbs out of the release", async () => {
    const bad = structuredClone(index);
    bad.releases[0]!.files[0]!.name = "../evil.deb";
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => Response.json(bad)),
    );
    const list = await load("https://dl.example.test");
    expect(await list()).toEqual({ state: "unreachable" });
  });

  it("is unreachable when the storage fails or errors", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response("", { status: 500 })),
    );
    const list = await load("https://dl.example.test");
    expect(await list()).toEqual({ state: "unreachable" });
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => {
        throw new Error("down");
      }),
    );
    expect(await list()).toEqual({ state: "unreachable" });
  });
});
