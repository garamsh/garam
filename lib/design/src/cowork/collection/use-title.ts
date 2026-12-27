import { useEffect, useRef, useState } from "react";

import { composing } from "../editor/composing";
import { SAVE_PAUSE, SAVE_WITHIN } from "../page/save-rhythm";
import type { Page } from "../port/model";

// A page's title written among others. What is typed stays here and is
// kept as one change when the person stops or leaves, or has typed on
// for long, never in the middle of a character, and a title read again meanwhile does not take
// its place.
export function useTitle(
  item: Page,
  // Keeps the title; a promise says when the port has, or has not.
  setTitle: (id: string, title: string) => void | Promise<void>,
) {
  // What was typed and is shown: while it is `held` nothing takes its
  // place, and after that the first title read that is not the one it
  // was sent over does.
  const [draft, setDraft] = useState<{
    text: string;
    over: string;
    held: boolean;
  } | null>(null);
  if (draft && !draft.held && item.title !== draft.over) setDraft(null);

  const now = useRef({ item, setTitle, focused: false });
  useEffect(() => {
    now.current.item = item;
    now.current.setTitle = setTitle;
  });
  // The words not sent yet.
  const typed = useRef<string | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);

  // When the words not sent yet began to be typed.
  const since = useRef<number>(undefined);

  const [keep] = useState(() => () => {
    clearTimeout(timer.current);
    since.current = undefined;
    const text = typed.current;
    const { item, setTitle } = now.current;
    typed.current = null;
    if (text === null || text === item.title) return;
    setDraft((d) => d && { ...d, over: item.title });
    void Promise.resolve(setTitle(item.id, text)).catch(() => {
      if (typed.current !== null) return;
      // Sent again on leaving; refused there too, the title shown is
      // the one the port has.
      if (now.current.focused) typed.current = text;
      else setDraft(null);
    });
  });
  const [wait] = useState(() => () => {
    clearTimeout(timer.current);
    since.current ??= Date.now();
    const stopped = () => composing.after(since, keep);
    const left = since.current + SAVE_WITHIN - Date.now();
    timer.current = setTimeout(
      stopped,
      Math.max(0, Math.min(SAVE_PAUSE, left)),
    );
  });
  useEffect(() => {
    const hidden = () => {
      if (document.visibilityState === "hidden") keep();
    };
    addEventListener("pagehide", keep);
    document.addEventListener("visibilitychange", hidden);
    return () => {
      removeEventListener("pagehide", keep);
      document.removeEventListener("visibilitychange", hidden);
      keep();
    };
  }, [keep]);

  return {
    title: draft?.text ?? item.title,
    write: (text: string) => {
      now.current.focused = true;
      typed.current = text;
      setDraft({ text, over: item.title, held: true });
      wait();
    },
    leave: () => {
      now.current.focused = false;
      keep();
      setDraft((d) => d && { ...d, held: false });
    },
  };
}
