import {
  type KeyboardEvent,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from "react";

import { Button } from "../../ui/button";
import { placeCaret } from "../editor/caret";
import { Editable } from "../editor/editable";
import { inlineOut } from "../editor/inline";
import { useReferences } from "../editor/reference-menu";
import type { ReplyStore } from "../port/port";
import { doneSending, takeToSend, useSending } from "../window/sending";
import { useUnsent } from "../window/unsent";
import { useCommentEnv } from "./env";
import type { CommentWord } from "./words";

// The most a comment holds (ADR-0379 decision 1).
const MAX_BYTES = 8192;
const bytesOf = (text: string) => new TextEncoder().encode(text).length;

// The box a comment is written in, a line of the editor's own: @ offers
// people and bots there and # pages, as in the page. Enter sends, and
// Shift and Enter starts a line. What it holds stays until it is sent.
export function CommentBox({
  about,
  store,
  initial,
  label,
  sendLabel,
  autoFocus,
  send,
  cancel,
  holds,
  tall,
}: {
  // What it is written about, by which it is found again.
  about: string;
  store?: ReplyStore;
  // The HTML of what it changes, where it is not written anew.
  initial?: string;
  label: string;
  sendLabel: string;
  autoFocus?: boolean;
  // Sends the comment's Markdown and answers why it was not kept, where
  // it was not. The words then stay.
  send: (body: string) => Promise<CommentWord | undefined>;
  cancel?: () => void;
  // Told as the box begins to hold words, and as it holds none again.
  holds?: (words: boolean) => void;
  // The box that stands at the foot of a task beside a list.
  tall?: boolean;
}) {
  const { t } = useCommentEnv();
  const {
    text: html,
    setText: setHtml,
    sent,
    unkept,
    unread,
  } = useUnsent(about, store, initial);
  // By what it is about: a window closed and opened again meanwhile
  // sends it no second time.
  const sending = useSending().has(about);
  const [failed, setFailed] = useState<CommentWord>();
  const line = useRef<HTMLDivElement>(null);

  const [focusFirst] = useState(autoFocus);
  useLayoutEffect(() => {
    if (focusFirst && line.current) placeCaret(line.current, "end");
  }, [focusFirst]);

  const references = useReferences({
    lineOf: () => line.current,
    put: (_, next, caret) => {
      setHtml(next);
      if (line.current) placeCaret(line.current, caret);
    },
  });

  const body = inlineOut(html).trim();
  const has = body !== "";
  const had = useRef(false);
  useEffect(() => {
    if (had.current === has) return;
    had.current = has;
    holds?.(has);
  }, [has, holds]);
  const long = bytesOf(body) > MAX_BYTES;
  const go = async () => {
    if (!body || long || !takeToSend(about)) return;
    setFailed(undefined);
    const why = await send(body);
    doneSending(about);
    setFailed(why);
    // What was written on while it was sent is not sent yet, and a change
    // that was kept is ended by whoever began it.
    if (!why) sent(html);
  };
  const keys = (e: KeyboardEvent) => {
    if (e.nativeEvent.isComposing || e.keyCode === 229) return;
    if (references.onKey(e)) return;
    if (e.key !== "Enter" || e.shiftKey) return;
    e.preventDefault();
    void go();
  };
  const why = long
    ? "comment.tooLong"
    : (failed ??
      (unread
        ? "comment.unsentUnread"
        : unkept
          ? "comment.unkept"
          : undefined));

  return (
    <div
      data-list-open={references.menu ? "" : undefined}
      onBlur={references.close}
      className="flex flex-col gap-2"
    >
      <div
        className={`flex items-center border border-input focus-within:border-ring focus-within:ring-3 focus-within:ring-ring/50 ${tall ? "min-h-12 rounded-xl px-4 py-3" : "min-h-9 rounded-md px-3 py-1.5 touch:min-h-11 dark:bg-input/30"}`}
      >
        <Editable
          ref={line}
          html={html}
          label={label}
          placeholder={label}
          onChange={(next) => {
            setHtml(next);
            if (line.current) references.follow("box", line.current);
          }}
          onKeyDown={keys}
          className="data-[empty=true]:before:content-[attr(data-placeholder)]"
        />
      </div>
      {references.menu}
      {why && (
        <p role="alert" className="text-xs text-destructive">
          {t(why)}
        </p>
      )}
      {(body || cancel) && (
        <div className="flex justify-end gap-2">
          {cancel && (
            <Button
              variant="ghost"
              size="sm"
              disabled={sending}
              onClick={cancel}
              className="touch:h-11"
            >
              {t("comment.cancel")}
            </Button>
          )}
          <Button
            size="sm"
            disabled={!body || long || sending}
            onClick={() => void go()}
            className="touch:h-11"
          >
            {sendLabel}
          </Button>
        </div>
      )}
    </div>
  );
}
