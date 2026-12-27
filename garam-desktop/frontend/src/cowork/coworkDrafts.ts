import type { DraftStore } from "@garam/design/cowork/port/port";

import { CoworkUnsentService } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as document from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import { answeredInTime } from "../core/tasks";

// What the page asks of the core about unsaved writing: the core seals
// it with the Cowork's other files (ADR-0455).
export type WritingCalls = Pick<
  typeof CoworkUnsentService,
  | "KeepWriting"
  | "DropWriting"
  | "Writings"
  | "WritingPages"
  | "DiscardWriting"
  | "WritingAccess"
>;

export const writingCalls: WritingCalls = CoworkUnsentService;

// The shared screens' draft store of a space, read as `account`, which
// is empty for the person's own space.
export const coworkDrafts = (
  calls: WritingCalls,
  space: string,
  account: string,
): DraftStore => ({
  keep: async (writing) => {
    const kept = await answeredInTime(
      calls.KeepWriting(space, account, writing as document.Writing),
    );
    return kept === "kept" || kept === "full" ? kept : "off";
  },
  drop: async (id) => {
    await answeredInTime(calls.DropWriting(space, account, id));
  },
  take: async (page) =>
    ((await answeredInTime(calls.Writings(space, account, page))) ?? []).map(
      ({ id, page, version, draft }) => ({ id, page, version, draft }),
    ),
  pages: async () =>
    (await answeredInTime(calls.WritingPages(space, account))) ?? [],
  discard: async (page) => {
    await answeredInTime(calls.DiscardWriting(space, account, page));
  },
  access: async (page, writes) => {
    await answeredInTime(calls.WritingAccess(space, account, page, writes));
  },
});
