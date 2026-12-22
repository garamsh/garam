import type { FileAbout, FilePort, Upload } from "../cowork/files/port";

export const fileOf = (over: Partial<FileAbout> = {}): FileAbout => ({
  page: "f1",
  name: "plan.pdf",
  type: "application/pdf",
  size: 2048,
  version: 1,
  ...over,
});

export const refusal = (code: string, more: object = {}) =>
  Object.assign(new Error(code), { status: 409, code }, more);

// The files of an app, kept in memory. `over` replaces calls, and each
// call of a part is noted in `sent` as upload:part.
export function memoryFiles(partSize = 4) {
  const replies = new Map<string, string>();
  const uploads = new Map<string, Upload & { name: string }>();
  const pages = new Map<string, FileAbout>();
  const made = new Map<string, FileAbout>();
  const sent: string[] = [];
  // The pages under each parent, in their order.
  const rows = new Map<string, string[]>();
  const parents = new Map<string, string>();
  const row = (parent: string) => {
    let pagesOf = rows.get(parent);
    if (!pagesOf) rows.set(parent, (pagesOf = []));
    return pagesOf;
  };
  let count = 0;
  const found = (id: string) => {
    const upload = uploads.get(id);
    if (!upload) throw refusal("cowork.upload_unknown", { status: 404 });
    return upload;
  };
  const port: FilePort = {
    readReply: async (key) => replies.get(key) ?? "",
    keepReply: async (key, text) => void replies.set(key, text),
    dropReply: async (key) => void replies.delete(key),
    about: async (page) => pages.get(page) ?? null,
    readAddress: async (page) => `https://files.test/${page}`,
    download: async () => {},
    listChildren: async (parent) => [...row(parent)],
    movePage: async (page, parent, after) => {
      const pagesOf = row(parent);
      pagesOf.splice(pagesOf.indexOf(page), 1);
      pagesOf.splice(after ? pagesOf.indexOf(after) + 1 : 0, 0, page);
    },
    room: async () => ({
      usable: true,
      fileLimit: 1 << 20,
      left: 1 << 20,
      returning: 0,
    }),
    startUpload: async ({ name, size, target }) => {
      const id = `u${++count}`;
      if ("parent" in target) parents.set(id, target.parent);
      const upload = { id, name, size, partSize, parts: [] };
      uploads.set(id, upload);
      return { ...upload, parts: [] };
    },
    putPart: async (id, part) => {
      sent.push(`${id}:${part}`);
      found(id).parts.push(part);
    },
    getUpload: async (id) => {
      const upload = found(id);
      return { ...upload, parts: [...upload.parts] };
    },
    finishUpload: async (id) => {
      const before = made.get(id);
      if (before) return before;
      const { name, size } = found(id);
      const file = fileOf({
        page: `page-${id}`,
        name,
        size,
        type: "application/octet-stream",
      });
      made.set(id, file);
      const parent = parents.get(id);
      if (parent !== undefined) row(parent).push(file.page);
      pages.set(file.page, file);
      uploads.delete(id);
      return file;
    },
    cancelUpload: async (id) => {
      found(id);
      uploads.delete(id);
    },
  };
  return { port, replies, uploads, pages, sent, row };
}

// A call that waits until the test lets it go.
export function held() {
  let release!: () => void;
  let fail!: (e: unknown) => void;
  const promise = new Promise<void>((done, refused) => {
    release = () => done();
    fail = refused;
  });
  return { promise, release, fail };
}
