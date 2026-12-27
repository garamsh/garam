import { useUploads } from "@garam/design/cowork/files/upload";
import { useCallback, useEffect, useRef, useState } from "react";

import type { CoworkCore } from "../core/coworkCore";
import { useT } from "../i18n";
import { message } from "../lib/message";
import { useRead } from "../lib/useRead";
import type { Kept } from "./coworkKept";

// The pages of a space as last read, read again after what is written
// to them, and what became of a write.
export function useSpacePages(
  own: Kept,
  cowork: ReturnType<CoworkCore["coworkSpace"]>,
  setFailure: (failure?: string) => void,
) {
  const t = useT();
  const port = own.port;
  const [pages, setPages] = useState(own.pages);
  own.pages = pages;
  // Whether the pages were read, here or before the screen was left.
  const [read, setRead] = useState(() => Object.keys(own.pages).length > 0);
  const tree = useRead(cowork.tree);
  const pins = useRead(cowork.pins);
  // Whether the space keeps folders: nothing that makes one is drawn
  // until it is known to.
  const [folders, setFolders] = useState(false);
  // The reads of the tree sent so far: an earlier one that answers late
  // would put a page back where it was.
  const loads = useRef(0);
  const load = useCallback(() => {
    const sent = ++loads.current;
    port.all().then(
      (list) => {
        if (sent !== loads.current) return;
        setPages(Object.fromEntries(list.map((p) => [p.id, p])));
        setRead(true);
        setFolders(port.folders());
      },
      (error: unknown) => {
        if (sent !== loads.current) return;
        setFolders(false);
        setFailure(t("cowork.readFailed", { reason: message(error, t) }));
      },
    );
  }, [port]);
  const changed = () => {
    load();
    tree.refresh();
    pins.refresh();
  };
  useEffect(load, [load]);
  // A file sent into a folder is a new page, and the folder may not be
  // the one open. The pages are read once, when nothing is on its way
  // any more: a finished file keeps its line until the order of its
  // batch is mended.
  const sending = useUploads(own.files).some(
    (s) => s.folder && s.state !== "failed" && s.state !== "cancelFailed",
  );
  const sent = useRef(sending);
  useEffect(() => {
    if (sent.current && !sending) changed();
    sent.current = sending;
  });
  // The person's own Cowork says when a bot or another screen writes
  // it.
  useEffect(
    () =>
      cowork.storage === "pc" ? cowork.pages.watch("", changed) : undefined,
    [cowork, load],
  );

  const write = (work: Promise<unknown>) => {
    setFailure(undefined);
    return work.then(changed, (error: unknown) =>
      setFailure(t("cowork.writeFailed", { reason: message(error, t) })),
    );
  };
  return { pages, read, folders, tree, pins, changed, write };
}
