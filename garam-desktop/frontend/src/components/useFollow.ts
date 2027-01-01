import { useCallback, useEffect, useRef, useState } from "react";

// Keeps a chat at its latest message for a reader who is there, and says
// that something new was said to one who reads above. latest names the
// message at the chat's foot, absent before there is one, and theirs
// whether the other side said it. The view is at the end within slack
// pixels of it.
export function useFollow(
  latest: string | undefined,
  theirs: boolean,
  slack: number,
) {
  const pane = useRef<HTMLDivElement>(null);
  const end = useRef<HTMLDivElement>(null);
  const atEnd = useRef(true);
  // Where the last scroll to the end left the view.
  const placed = useRef<number>(undefined);
  const seen = useRef<string>(undefined);
  const [unseen, setUnseen] = useState(false);

  const toEnd = useCallback(() => {
    end.current?.scrollIntoView?.({ block: "end" });
    placed.current = pane.current?.scrollTop || undefined;
  }, []);
  // Goes to the end whatever was being read, as on what the reader sends.
  const follow = useCallback(() => {
    atEnd.current = true;
    setUnseen(false);
    toEnd();
  }, [toEnd]);
  const onScroll = useCallback(() => {
    const at = pane.current;
    if (!at) return;
    const here = at.scrollHeight - at.scrollTop - at.clientHeight < slack;
    // The view's scroll event comes after what grew the content since,
    // which leaves a view short of the end that nothing moved.
    if (!here && at.scrollTop === placed.current) return;
    atEnd.current = here;
    if (here) setUnseen(false);
  }, [slack]);

  useEffect(() => {
    if (latest === undefined || seen.current === latest) return;
    const first = seen.current === undefined;
    seen.current = latest;
    if (first || atEnd.current) toEnd();
    else if (theirs) setUnseen(true);
  }, [latest, theirs, toEnd]);

  return { pane, end, atEnd, toEnd, follow, onScroll, unseen };
}
