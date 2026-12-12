import { HttpResponse, http } from "msw";
import { describe, expect, it, vi } from "vitest";

import {
  changeDocument,
  createDocument,
  createDocumentFolder,
  deleteDocument,
  deleteDocumentFolder,
  importDocuments,
  moveOwnDocuments,
  shareDocument,
} from "@/features/orgs/api/document-writes";
import { API_URL } from "@/testing/mocks/handlers";
import { server } from "@/testing/setup";

vi.mock("next/cache", () => ({ revalidatePath: () => {} }));
vi.mock("next/navigation", () => ({
  redirect: (url: string) => {
    throw new Error(`NEXT_REDIRECT:${url}`);
  },
}));
vi.mock("@/lib/locale-server", () => ({ readLocale: async () => "en" }));

const IDLE = { status: "idle" } as const;

function form(fields: Record<string, string>): FormData {
  const data = new FormData();
  for (const [key, value] of Object.entries(fields)) data.set(key, value);
  return data;
}

/** Answers a route and keeps what was sent to it. */
function accept(method: "post" | "patch", path: string) {
  const sent: unknown[] = [];
  server.use(
    http[method](`${API_URL}/orgs/acme${path}`, async ({ request }) => {
      sent.push(await request.json());
      return HttpResponse.json({}, { status: method === "post" ? 201 : 200 });
    }),
  );
  return sent;
}

describe("the document writes", () => {
  it("moves the caller's documents into the folder named", async () => {
    const sent = accept("post", "/documents/mine");
    const state = await moveOwnDocuments(
      IDLE,
      form({ org: "acme", folder: "f1" }),
    );

    expect(state.status).toBe("done");
    expect(sent).toEqual([{ folder: "f1" }]);
  });

  it("moves them to the top where no folder is named", async () => {
    const sent = accept("post", "/documents/mine");
    const state = await moveOwnDocuments(
      IDLE,
      form({ org: "acme", folder: "" }),
    );

    expect(state.status).toBe("done");
    expect(sent).toEqual([{}]);
  });

  it("says a move the platform refused", async () => {
    server.use(
      http.post(`${API_URL}/orgs/acme/documents/mine`, () =>
        HttpResponse.json(
          { kind: "not_found", message: "no folder" },
          { status: 404 },
        ),
      ),
    );
    const state = await moveOwnDocuments(
      IDLE,
      form({ org: "acme", folder: "x" }),
    );

    expect(state.status).toBe("error");
  });

  it("makes a folder with its name trimmed, and refuses a blank one before asking", async () => {
    const sent = accept("post", "/document-folders");
    expect(
      (
        await createDocumentFolder(
          IDLE,
          form({ org: "acme", name: "  garam " }),
        )
      ).status,
    ).toBe("done");
    expect(sent).toEqual([{ name: "garam" }]);
    expect(
      (await createDocumentFolder(IDLE, form({ org: "acme", name: "  " })))
        .status,
    ).toBe("error");
    expect(sent).toHaveLength(1);
  });

  it("writes a document, changes one over the version it was drawn from, and shares one", async () => {
    const created = accept("post", "/documents");
    await createDocument(
      IDLE,
      form({
        org: "acme",
        title: "Notes",
        format: "md",
        folder: "",
        content: "x",
      }),
    );
    expect(created[0]).toMatchObject({
      title: "Notes",
      format: "md",
      content: "x",
    });

    const changed = accept("patch", "/documents/d1");
    await changeDocument(
      IDLE,
      form({
        org: "acme",
        id: "d1",
        version: "3",
        title: "Notes",
        description: "",
        content: "y",
      }),
    );
    expect(changed[0]).toMatchObject({ version: 3, content: "y" });

    const shared = accept("patch", "/documents/d1");
    await shareDocument(IDLE, form({ org: "acme", id: "d1", access: "view" }));
    expect(shared[0]).toMatchObject({ access: "view" });
  });

  it("deletes a document and shows the list", async () => {
    const hit: string[] = [];
    server.use(
      http.delete(`${API_URL}/orgs/acme/documents/d1`, ({ request }) => {
        hit.push(new URL(request.url).pathname);
        return new HttpResponse(null, { status: 204 });
      }),
    );

    await expect(
      deleteDocument(IDLE, form({ org: "acme", id: "d1" })),
    ).rejects.toThrow("NEXT_REDIRECT:/console/orgs/acme/documents");
    expect(hit).toEqual(["/orgs/acme/documents/d1"]);
  });

  it("says a deletion the platform refused, and stays", async () => {
    server.use(
      http.delete(`${API_URL}/orgs/acme/documents/d1`, () =>
        HttpResponse.json(
          { kind: "permission_denied", message: "no" },
          { status: 403 },
        ),
      ),
    );

    const state = await deleteDocument(IDLE, form({ org: "acme", id: "d1" }));
    expect(state.status).toBe("error");
  });

  it("deletes a folder and shows the list", async () => {
    const hit: string[] = [];
    server.use(
      http.delete(`${API_URL}/orgs/acme/document-folders/f1`, ({ request }) => {
        hit.push(new URL(request.url).pathname);
        return HttpResponse.json({ released: 2 });
      }),
    );

    await expect(
      deleteDocumentFolder(IDLE, form({ org: "acme", id: "f1" })),
    ).rejects.toThrow("NEXT_REDIRECT:/console/orgs/acme/documents");
    expect(hit).toEqual(["/orgs/acme/document-folders/f1"]);
  });

  it("brings the chosen documents into the open folder, all in one write", async () => {
    const sent = accept("post", "/documents/import");
    const documents = [
      { title: "one", format: "md", content: "a" },
      { title: "two", format: "canvas", content: "garam-canvas 1\n" },
    ];
    const state = await importDocuments(
      IDLE,
      form({ org: "acme", folder: "f1", documents: JSON.stringify(documents) }),
    );

    expect(state.status).toBe("done");
    expect(sent).toEqual([
      { documents: documents.map((d) => ({ ...d, folder: "f1" })) },
    ]);
  });

  it("brings them to the top where no folder is open", async () => {
    const sent = accept("post", "/documents/import");
    await importDocuments(
      IDLE,
      form({
        org: "acme",
        folder: "",
        documents: JSON.stringify([
          { title: "one", format: "txt", content: "" },
        ]),
      }),
    );

    expect(sent).toEqual([
      { documents: [{ title: "one", format: "txt", content: "" }] },
    ]);
  });

  it("refuses what is no list of documents, and sends nothing", async () => {
    const sent = accept("post", "/documents/import");
    for (const documents of [
      "not json",
      "[]",
      '[{"title":"","format":"md","content":""}]',
      '[{"title":"x","format":"exe","content":""}]',
    ]) {
      const state = await importDocuments(
        IDLE,
        form({ org: "acme", documents }),
      );
      expect(state.status, documents).toBe("error");
    }
    expect(sent).toEqual([]);
  });
});
