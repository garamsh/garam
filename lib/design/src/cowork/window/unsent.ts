import { useEffect, useState } from "react";

import type { TaskPort } from "../port/port";

// Where an app keeps what is not sent yet on this device.
export type UnsentStore = Pick<
  TaskPort,
  "readReply" | "keepReply" | "dropReply"
>;

// What was being written in a window that closed, by what it was written
// about. An empty one was sent or emptied here, so what the store held
// of it before is not read again.
const unsent = new Map<string, string>();

// The text of a box in a small window: closed and opened again, the
// window holds what was being written in it. `about` names what the box
// is for, so each has its own. With a store it outlives the app too.
export function useUnsent(
  about: string,
  store?: UnsentStore,
): [string, (text: string) => void] {
  const [, redraw] = useState(0);
  useEffect(() => {
    if (!store || unsent.has(about)) return;
    void store.readReply(about).then((text) => {
      if (!text || unsent.has(about)) return;
      unsent.set(about, text);
      redraw((n) => n + 1);
    });
  }, [about, store]);
  return [
    unsent.get(about) ?? "",
    (text) => {
      unsent.set(about, text);
      if (text) void store?.keepReply(about, text);
      else void store?.dropReply(about);
      redraw((n) => n + 1);
    },
  ];
}
