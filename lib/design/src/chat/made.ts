import { splitReferences } from "../lib/references";

// What a chat's bot made in it, as far as its messages say: the pages
// its words link and the files it attached.
export type Made =
  | { kind: "page"; id: string; name: string; at: string }
  // A file is the one at `index` of the message's.
  | {
      kind: "file";
      name: string;
      at: string;
      message: string;
      index: number;
    };

export interface Said {
  id: string;
  sender: string;
  sentAt: string;
  text: string;
  files?: readonly { name: string }[] | null;
}

/**
 * What `maker` made in `messages`, which run oldest first: the newest
 * message's first, its pages before its files, and a page linked more
 * than once standing where it last was.
 */
export function madeIn(messages: readonly Said[], maker: string): Made[] {
  const made = new Map<string, Made>();
  const add = (key: string, one: Made) => {
    if (!made.has(key)) made.set(key, one);
  };
  for (let at = messages.length - 1; at >= 0; at--) {
    const message = messages[at];
    if (message.sender !== maker) continue;
    for (const part of splitReferences(message.text)) {
      if (typeof part === "string" || part.kind !== "node") continue;
      add(part.id, {
        kind: "page",
        id: part.id,
        name: part.name,
        at: message.sentAt,
      });
    }
    message.files?.forEach((file, index) =>
      add(`${message.id}/${index}`, {
        kind: "file",
        name: file.name,
        at: message.sentAt,
        message: message.id,
        index,
      }),
    );
  }
  return [...made.values()];
}
