import { useCallback, useEffect, useRef, useState } from "react";

import { OrgBadge } from "../components/inbox";
import { Markdown } from "../components/markdown";
import { Rows } from "../components/rows-loading";
import { OrgUnread } from "../inbox/org-filter";
import { Button } from "../ui/button";
import { useEnv } from "./env";
import { Face } from "./face";
import type { InboxRow } from "./model";
import type { InboxPort, Message } from "./port";

/**
 * The messages exchanged with the one a mail row is from, in the order
 * they were sent. `read` tells them again after something was sent.
 */
export function Thread({
  row,
  load,
  earlier,
  subscribe,
  read,
  shows,
}: {
  row: InboxRow;
  load: NonNullable<InboxPort["thread"]>;
  earlier?: InboxPort["earlier"];
  subscribe: InboxPort["subscribe"];
  read: number;
  // Told the messages each time they are read.
  shows?: (messages: readonly Message[]) => void;
}) {
  const { t, why } = useEnv();
  const [messages, setMessages] = useState<readonly Message[]>();
  const [failed, setFailed] = useState<string>();
  const [reading, setReading] = useState(false);
  // The latest row, so that a list read again does not start over.
  const at = useRef(row);
  useEffect(() => {
    at.current = row;
  });
  const tell = useRef(shows);
  useEffect(() => {
    tell.current = shows;
  });
  const end = useRef<HTMLDivElement>(null);
  const again = useCallback(
    () =>
      load(at.current).then(
        (next) => {
          setMessages(next);
          tell.current?.(next);
          setFailed(undefined);
        },
        (error: unknown) => setFailed(why(error)),
      ),
    [load, why],
  );

  const before = () => {
    setReading(true);
    void earlier!
      .read(at.current)
      .then(again, (error: unknown) => setFailed(why(error)))
      .finally(() => setReading(false));
  };

  useEffect(() => {
    void again();
  }, [again, row.id, read]);
  useEffect(() => subscribe?.(() => void again()), [subscribe, again]);

  // A long exchange is opened at its end.
  const shown = messages !== undefined;
  useEffect(() => {
    if (shown) end.current?.scrollIntoView?.({ block: "end" });
  }, [shown]);

  return (
    <>
      {failed && (
        <OrgUnread
          line={failed}
          retry={t("arrivals.retry")}
          onRetry={() => void again()}
        />
      )}
      {!messages && !failed && <Rows label={t("arrivals.loading")} rows={3} />}
      {messages && earlier?.has(row) && (
        <div className="flex justify-center py-1">
          <Button
            variant="outline"
            size="sm"
            disabled={reading}
            aria-busy={reading}
            onClick={before}
          >
            {t("arrivals.thread.earlier")}
          </Button>
        </div>
      )}
      {messages?.map((message) => (
        <Line key={message.id} message={message} />
      ))}
      <div ref={end} />
    </>
  );
}

export function Line({ message }: { message: Message }) {
  const { t, when, outside } = useEnv();
  const text = message.plain ? (
    <p className="whitespace-pre-wrap">{message.text}</p>
  ) : (
    <Markdown
      text={message.text}
      copyLabel={t("arrivals.thread.copy")}
      open={outside}
    />
  );
  return (
    <div className="grid grid-cols-[1.5rem_minmax(0,1fr)] gap-x-3 py-2 text-sm leading-6">
      <Face sender={message.from} size={24} />
      <p className="col-start-2 row-start-1 flex leading-6 font-title">
        <span className="min-w-0 truncate">{message.from.name}</span>
        {message.mark && (
          <span className="ml-2 shrink-0 text-xs text-warn">
            {message.mark}
          </span>
        )}
        <time className="ml-auto pl-2 text-xs font-normal text-muted-foreground">
          {when(message.at)}
        </time>
      </p>
      <div className="col-start-2 min-w-0 wrap-anywhere">
        {message.folded ? (
          <details>
            <summary className="cursor-pointer text-muted-foreground">
              {t("arrivals.thread.show")}
            </summary>
            {text}
          </details>
        ) : (
          text
        )}
        {!!message.organizations?.length && (
          <p className="flex flex-wrap gap-2 pt-1 text-xs">
            {message.organizations.map((name) => (
              <OrgBadge key={name} name={name} />
            ))}
          </p>
        )}
      </div>
    </div>
  );
}
