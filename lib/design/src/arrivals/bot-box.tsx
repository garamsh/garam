import { useCallback, useEffect, useState } from "react";

import {
  InboxDetailHead,
  InboxGroupHeading,
  InboxRule,
} from "../components/inbox";
import { Rows } from "../components/rows-loading";
import { OrgUnread } from "../inbox/org-filter";
import { InboxListRow } from "../inbox/row";
import { SpaceBadge } from "./badge";
import { useEnv } from "./env";
import { Face } from "./face";
import type { Message, Recipient } from "./port";
import { Line } from "./thread";

// The messages one bot exchanged with one other, oldest first.
export interface BoxThread {
  id: string;
  with: Recipient;
  at: string;
  // The latest message on one line.
  title: string;
  // Whether the bot has yet to read one of them.
  unread: boolean;
  messages: readonly Message[];
}

// A bot's Inbox as its owner reads it. It takes no mark and sends
// nothing: what is unread stays the bot's to read.
export interface BoxPort {
  read(): Promise<readonly BoxThread[]>;
  subscribe?(changed: () => void): () => void;
}

/** The tab of a bot's page that shows what it was written. */
export function BotBox({ port, bot }: { port: BoxPort; bot: string }) {
  const { t, when, why } = useEnv();
  const [threads, setThreads] = useState<readonly BoxThread[]>();
  const [failed, setFailed] = useState<string>();
  const [chosen, setChosen] = useState<string>();
  const again = useCallback(
    () =>
      port.read().then(
        (next) => {
          setThreads(next);
          setFailed(undefined);
        },
        (error: unknown) => setFailed(why(error)),
      ),
    [port, why],
  );
  useEffect(() => {
    void again();
    return port.subscribe?.(() => void again());
  }, [port, again]);

  const latest = [...(threads ?? [])].sort((a, b) => b.at.localeCompare(a.at));
  const groups = [
    { word: "arrivals.box.unread" as const, unread: true },
    { word: "arrivals.box.earlier" as const, unread: false },
  ]
    .map((group) => ({
      ...group,
      threads: latest.filter((one) => one.unread === group.unread),
    }))
    .filter((group) => group.threads.length > 0);
  const current =
    latest.find((one) => one.id === chosen) ?? groups[0]?.threads[0];

  return (
    <div className="@container">
      {failed && (
        <OrgUnread
          line={failed}
          retry={t("arrivals.retry")}
          onRetry={() => void again()}
        />
      )}
      {!threads && !failed && <Rows label={t("arrivals.loading")} rows={4} />}
      {threads && !current && (
        <p className="text-sm text-muted-foreground">
          {t("arrivals.box.empty")}
        </p>
      )}
      {current && (
        <div className="grid min-h-140 grid-cols-1 rounded-[10px] border @3xl:grid-cols-[25rem_minmax(0,1fr)]">
          <div className="min-w-0 px-4 pt-2.5 pb-4 max-@3xl:border-b @3xl:border-r">
            {groups.map((group, place) => (
              <section key={group.word} aria-label={t(group.word)}>
                {place > 0 && <InboxRule />}
                <InboxGroupHeading
                  label={t(group.word)}
                  count={group.threads.length}
                />
                {group.threads.map((one) => (
                  <InboxListRow
                    key={one.id}
                    id={one.id}
                    current={one.id === current.id}
                    open={() => setChosen(one.id)}
                    more=""
                    className="min-h-15.5"
                    avatar={<Face sender={one.with} />}
                    title={one.title}
                    time={when(one.at)}
                    sender={one.with.name}
                    affiliation={
                      one.with.space && <SpaceBadge space={one.with.space} />
                    }
                  />
                ))}
              </section>
            ))}
          </div>
          <div className="flex min-w-0 flex-col">
            <InboxDetailHead
              avatar={<Face sender={current.with} />}
              name={current.with.name}
              time={when(current.at)}
              affiliation={
                current.with.space && <SpaceBadge space={current.with.space} />
              }
            />
            <div className="px-8 py-7">
              <div className="max-w-170">
                {current.messages.map((message) => (
                  <Line key={message.id} message={message} />
                ))}
                <p className="mt-5.5 border-t pt-4 text-sm text-muted-foreground">
                  {t("arrivals.box.readOnly", { name: bot })}
                </p>
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
