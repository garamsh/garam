import type { Page } from "@garam/design/cowork/port/model";
import { useCallback, useEffect, useRef, useState } from "react";

import type { CoworkSpace, PageSharing } from "../core/coworkCore";
import { PAGE_SHARED } from "../core/tasks";
import { useRead } from "../lib/useRead";

// What the platform and this PC say of the open page beside its body:
// its node, who it is shared with and whether this PC shares it.
export function usePageSharing(
  cowork: CoworkSpace,
  id: string,
  pages: Record<string, Page>,
  page: { version?: number; parent: string | null } | null | undefined,
  // Puts the sharing where the screens' Share reads who may be added.
  shared: (sharing: PageSharing | undefined) => void,
  // How many shares the page holds, which its own record follows.
  shares: number,
) {
  // The node view of the page, which the desktop's own parts read; an
  // untitled page has none.
  const version = page?.version;
  const readNode = useCallback(
    () => cowork.node(id).catch(() => undefined),
    // A later version is read again.
    [cowork, id, version],
  );
  const nodeRead = useRead(readNode);
  const node = nodeRead.data;
  // Why the page's sharing could not be read, kept for the account it
  // names to be signed in to.
  const [unshown, setUnshown] = useState<unknown>();
  // The pages this one is under, which its sharing is said of: what was
  // read under others is read again.
  // Where it is, the tree says: a move made there leaves the open page's
  // own parent as it was.
  const lies = pages[id] ? pages[id].parent : page?.parent;
  const under: string[] = [];
  for (let at = lies; at; at = pages[at]?.parent) under.push(at);
  const place = under.join("/");
  const readSharing = useCallback(
    () =>
      cowork.sharing(id).then(
        (read) => {
          setUnshown(undefined);
          return { place, read };
        },
        (error: unknown) => {
          setUnshown(() => error);
          throw error;
        },
      ),
    [cowork, id, place],
  );
  const [earlier, setEarlier] = useState(false);
  // Counts the recoveries, each of which reads the comments anew.
  const [recovered, setRecovered] = useState(0);
  const sharingRead = useRead(readSharing);
  // What the last write answered.
  const [written, setWritten] = useState<typeof sharingRead.data>();
  useEffect(() => setWritten(undefined), [place]);
  const sharing = [written, sharingRead.data].find(
    (last) => last?.place === place,
  )?.read;
  // A write sent before a move answers of where the page was: its
  // sharing is read again.
  const placeNow = useRef(place);
  placeNow.current = place;
  const wrote = (read: PageSharing | undefined) => {
    if (placeNow.current !== place) sharingRead.refresh();
    else setWritten(read && { place, read });
  };
  useEffect(() => shared(sharing), [sharing]);
  // Shared from a task's window, which is not this screen's own write.
  const { refresh } = sharingRead;
  useEffect(() => {
    const again = () => {
      setWritten(undefined);
      refresh();
    };
    addEventListener(PAGE_SHARED, again);
    return () => removeEventListener(PAGE_SHARED, again);
  }, [refresh]);

  // Whether this PC shares the page, which its own record says: the
  // sharing read from the platform is not there signed out or offline.
  const [record, setRecord] = useState<{ id: string; shared: boolean }>();
  useEffect(() => {
    let current = true;
    cowork.shared?.(id).then(
      (shared) => current && setRecord({ id, shared }),
      () => current && setRecord(undefined),
    );
    return () => {
      current = false;
    };
  }, [cowork, id, version, sharing, shares, unshown, recovered]);
  // Reads the sharing and the comments anew, after a recovery.
  const reread = () => {
    setUnshown(undefined);
    setWritten(undefined);
    sharingRead.refresh();
    setRecovered((n) => n + 1);
  };
  return {
    version,
    node,
    nodeRead,
    sharingRead,
    sharing,
    wrote,
    unshown,
    record,
    earlier,
    setEarlier,
    recovered,
    reread,
  };
}
