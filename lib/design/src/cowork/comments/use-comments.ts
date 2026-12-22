import { useCallback, useEffect, useRef, useState } from "react";

import { useEnv } from "../env/env";
import type { Comment, CommentList, Page, Thread } from "../port/model";
import type { CommentPort } from "../port/port";

// How long the list waits once the page has moved on: someone typing
// makes a version after another.
const REST = 400;

// Every page of a list as one.
export async function wholeList(
  port: CommentPort,
  page: string,
  options: { thread?: string; resolved?: boolean },
): Promise<CommentList> {
  const list = await port.listComments(page, options);
  let after = list.next;
  while (after) {
    const more = await port.listComments(page, { ...options, after });
    list.threads = [...list.threads, ...more.threads];
    list.comments = [...list.comments, ...more.comments];
    after = more.next;
  }
  return list;
}

export interface OpenThreads {
  page: string;
  threads: Thread[];
  // The page's latest comments, which name the conversation each is in.
  comments: Comment[];
  version: number;
  revision: number;
}

// The open conversations of a page: read when it opens, and again when
// its version or the revision of its comments is another, when something
// was said here and when the person comes back to the app.
export function useComments(page: Page) {
  const port = useEnv().comments?.port;
  const [read, setRead] = useState<OpenThreads>();
  const [failed, setFailed] = useState<string>();
  const turn = useRef(0);
  const { id, version } = page;
  const revision = page.commentsState?.revision;

  // The page shown now: a call made on another one may end after it.
  const shown = useRef<string>(undefined);
  const reread = useCallback(async () => {
    if (!port || shown.current !== id) return;
    const mine = ++turn.current;
    try {
      const list = await wholeList(port, id, {});
      // An answer that comes after a later one's says less.
      if (mine !== turn.current) return;
      setRead({ page: id, ...list });
      setFailed(undefined);
    } catch {
      if (mine === turn.current) setFailed(id);
    }
  }, [port, id]);

  useEffect(() => {
    const again = () => void reread();
    const wait = setTimeout(again, shown.current === id ? REST : 0);
    shown.current = id;
    addEventListener("focus", again);
    return () => {
      clearTimeout(wait);
      removeEventListener("focus", again);
    };
  }, [reread, id, version, revision]);

  return {
    read: read?.page === id ? read : undefined,
    failed: failed === id,
    reread,
  };
}
