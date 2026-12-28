// Made-up records for the Inbox screen tests.
import type { InboxRead, InboxRow } from "./model";

export function row(over: Partial<InboxRow> = {}): InboxRow {
  return {
    id: "r",
    at: "2026-12-28T14:00:00Z",
    kind: "event",
    link: "link",
    what: "mention",
    title: "Title",
    turn: false,
    reply: "none",
    preview: "read",
    read: true,
    done: false,
    ...over,
  };
}

export const sender = (name: string, bot = false) => ({ id: name, name, bot });

export const read = (over: Partial<InboxRead> = {}): InboxRead => ({
  rows: [],
  working: [],
  orgs: [],
  yours: 0,
  unread: [],
  ...over,
});
