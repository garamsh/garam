import { afterEach, describe, expect, it, vi } from "vitest";

afterEach(() => {
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
  vi.resetModules();
});

describe("GET /releases", () => {
  it("answers 503 while the storage is unset", async () => {
    vi.stubEnv("GARAM_RELEASES_URL", "");
    const { GET } = await import("../route");
    const response = await GET();
    expect(response.status).toBe(503);
  });

  it("adds each file's address", async () => {
    vi.stubEnv("GARAM_RELEASES_URL", "https://dl.example.test");
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        Response.json({
          releases: [
            {
              version: "0.1.0",
              prerelease: false,
              date: "2026-12-12T00:00:00Z",
              files: [
                {
                  name: "garam.deb",
                  product: "garam",
                  kind: "deb",
                  size: 1,
                  sha256: "c".repeat(64),
                  signature: "garam.deb.sig",
                },
              ],
            },
          ],
        }),
      ),
    );
    const { GET } = await import("../route");
    const body = await (await GET()).json();
    expect(body.releases[0].files[0].url).toBe(
      "https://dl.example.test/0.1.0/garam.deb",
    );
    expect(body.releases[0].files[0].signatureUrl).toBe(
      "https://dl.example.test/0.1.0/garam.deb.sig",
    );
  });
});
