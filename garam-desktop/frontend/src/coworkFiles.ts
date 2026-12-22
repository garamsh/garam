import type {
  FilePort,
  FileRefusal,
  Upload,
} from "@garam/design/cowork/files/port";

import {
  CoworkFileService,
  CoworkPageService,
} from "../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type { CoworkUpload } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import { refused } from "./coworkPort";

// The shared screens' door to a space's files (ADR-0387 decision 5),
// over the core: its bound calls, and the addresses of its own port for
// the bytes.

const call = <T>(work: Promise<T>) => work.catch(refused);

const upload = (made: CoworkUpload): Upload => ({
  id: made.id,
  size: made.size,
  partSize: made.partSize,
  parts: made.parts ?? [],
});

// What the port refused a part with, said in its answer.
const refusal = async (answer: Response): Promise<FileRefusal> => {
  const said = await answer.json().catch(() => ({}));
  return Object.assign(new Error(`not sent: ${answer.status}`), {
    ...said,
    status: answer.status,
  });
};

export const filePort = (space: string): FilePort => {
  // The uploads not finished, kept while the app runs.
  const replies = new Map<string, string>();
  return {
    keepReply: async (key, id) => void replies.set(key, id),
    readReply: async (key) => replies.get(key) ?? "",
    dropReply: async (key) => void replies.delete(key),
    about: (page) => call(CoworkFileService.About(space, page)),
    readAddress: (page) => call(CoworkFileService.ReadAddress(space, page)),
    viewAddress: (page) => call(CoworkFileService.ViewAddress(space, page)),
    download: (page) => call(CoworkFileService.Download(space, page)),
    room: () => call(CoworkFileService.Room(space)),
    listChildren: async (parent) =>
      ((await call(CoworkPageService.Pages(space, false))) ?? [])
        .filter((page) => page.parent === parent)
        .map((page) => page.id),
    movePage: async (page, parent, after) => {
      await call(CoworkPageService.Move(space, page, parent, after));
    },
    startUpload: async ({ name, size, target }) =>
      upload(
        await call(
          CoworkFileService.Start(space, {
            name,
            size,
            parent: "",
            page: "",
            version: 0,
            ...target,
          }),
        ),
      ),
    putPart: async (id, part, bytes, signal) => {
      const address = await call(
        CoworkFileService.PartAddress(space, id, part),
      );
      const answer = await fetch(address, {
        method: "PUT",
        headers: { "Content-Type": "application/octet-stream" },
        body: bytes,
        signal,
      });
      if (!answer.ok) throw await refusal(answer);
    },
    getUpload: async (id) =>
      upload(await call(CoworkFileService.Get(space, id))),
    finishUpload: (id) => call(CoworkFileService.Finish(space, id)),
    cancelUpload: (id) => call(CoworkFileService.Cancel(space, id)),
  };
};
