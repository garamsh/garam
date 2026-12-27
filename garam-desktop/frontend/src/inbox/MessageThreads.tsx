import { NoticeList } from "@garam/design/inbox/notice-list";
import type { RowAction } from "@garam/design/inbox/row";

import { sentWhen } from "../lib/sentWhen";
import { RowsLoading } from "../components/Loading";
import { useFormat, useT } from "../i18n";
import { Avatar, Row } from "./InboxRow";
import { folded } from "./InboxThread";
import { firstLine, type Thread } from "./inboxNotices";
import type { useSenders } from "./useSenders";

// The messages, one row for each counterpart.
export function MessageThreads({
  threads,
  failure,
  box,
  selected,
  open,
  actions,
  from,
  isBot,
}: {
  threads: Thread[] | undefined;
  failure: string | undefined;
  box: string;
  selected: string | undefined;
  open: (thread: Thread, pointer: boolean) => void;
  actions: (thread: Thread) => RowAction[];
  from: ReturnType<typeof useSenders>["from"];
  isBot: (id: string) => boolean;
}) {
  const t = useT();
  const format = useFormat();
  return (
    <NoticeList
      label={t("inbox.messages")}
      loading={!failure && <RowsLoading />}
      empty={t("inbox.noMessages")}
      rows={
        threads
          ? threads.map((one) => {
              const last = one.mails[one.mails.length - 1];
              const received = [...one.mails]
                .reverse()
                .find((mail) => mail.sender !== box);
              const who = from(one.with, last.id, received?.standing);
              return {
                key: one.with,
                row: (
                  <Row
                    current={selected === `thread:${one.with}`}
                    open={(pointer) => open(one, pointer)}
                    actions={actions(one)}
                    avatar={
                      <Avatar
                        id={one.with}
                        bot={isBot(one.with)}
                        name={who.sender ?? who.organization ?? "?"}
                      />
                    }
                    // One from outside, or from a sender
                    // the server could not tell, opens
                    // before it is read.
                    title={
                      folded(last.standing)
                        ? t("inbox.showMessage")
                        : firstLine(last.body)
                    }
                    {...who}
                    standing={received?.standing}
                    sentAt={last.sentAt}
                    when={sentWhen(last.sentAt, new Date(), format)}
                    dot={one.unread > 0 ? t("inbox.unread") : undefined}
                  />
                ),
              };
            })
          : undefined
      }
    />
  );
}
