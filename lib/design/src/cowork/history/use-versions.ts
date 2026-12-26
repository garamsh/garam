import { useCallback, useEffect, useState } from "react";

import type { Page, Version } from "../port/model";
import type { CoworkPort } from "../port/port";
import type { HistoryActions } from "./history";

// A page's versions through the port, listed again whenever the person
// changes them from the history, and while it is open as the page
// keeps changing. A restore or a take-back answers with the page it
// left, which goes to `adopt` so the screen shows it and the next
// keystroke is written over its version.
export function useVersions(
  port: CoworkPort,
  id: string,
  open: boolean,
  notify: (text: string) => void,
  adopt: (page: Page) => void,
) {
  const [versions, setVersions] = useState<Version[]>([]);
  const [fault, setFault] = useState<Error | null>(null);

  const load = useCallback(async () => {
    try {
      setVersions(await port.listVersions(id));
    } catch (e) {
      setFault(e instanceof Error ? e : new Error(String(e)));
    }
  }, [port, id]);

  useEffect(() => {
    if (!open) return;
    let current = true;
    port.listVersions(id).then(
      (list) => {
        if (!current) return;
        setVersions(list);
        setFault(null);
      },
      (e: unknown) => {
        if (current) setFault(e instanceof Error ? e : new Error(String(e)));
      },
    );
    return () => {
      current = false;
    };
  }, [open, port, id]);

  // A change the port refuses is shown as the fault and nothing else,
  // and the list is read again, so the history shows what the server
  // holds. It answers whether the change was kept.
  const keep = useCallback(
    async (change: () => Promise<Page | void>) => {
      setFault(null);
      let done = false;
      try {
        const page = await change();
        if (page) adopt(page);
        done = true;
      } catch (e) {
        setFault(e instanceof Error ? e : new Error(String(e)));
      }
      await load();
      return done;
    },
    [load, adopt],
  );

  const actions: HistoryActions = {
    name: (at, name) => void keep(() => port.nameVersion(id, at, name)),
    restore: (at, options) => keep(() => port.revertPage(id, at, options)),
    takeBack: (who, since) => keep(() => port.takeBackChanges(id, who, since)),
    notify,
  };
  return { versions, fault, actions };
}
