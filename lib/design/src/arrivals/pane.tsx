import { useState } from "react";

import { InboxDetailHead } from "../components/inbox";
import { Button } from "../ui/button";
import { useEnv } from "./env";
import type { InboxRow } from "./model";
import type { Answering, InboxPort } from "./port";
import { newsOf, senderOf, titleOf } from "./words-of";
import { AnswerArea } from "./answer";
import { Affiliation } from "./badge";
import { Documents } from "./documents";
import { type Group, headOf } from "./group";
import { RowFace } from "./list";
import { Mentions, Said } from "./said";
import { Thread } from "./thread";

const headButton =
  "h-9 rounded-row border-foreground/16 px-3 text-sm touch:min-h-11";

// What is opened from a line, in one fixed order: who, what, what was
// said, the answer and the links. A part a row has nothing for is left
// out and the order stays.
export function InboxPane({
  group,
  port,
  answering,
  answered,
}: {
  group: Group;
  port: InboxPort;
  answering: Answering;
  answered: () => void;
}) {
  const { t, when, open, headActions, answer, body } = useEnv();
  // Counts what was sent here, for the exchange to be read again.
  const [sent, setSent] = useState(0);
  // What the reader has written in the exchange, as last read.
  const [written, setWritten] = useState<{ id: string; text: string }[]>();
  const head = headOf(group);
  const own = body?.(head, answered);
  const exchange = head.kind === "mail" && port.thread;
  const several = group.rows.length > 1;
  const name = senderOf(t, head, group.rows) ?? head.space?.name ?? "";
  // News of one link is read as what each said, in the order it came.
  const said = several
    ? group.rows.filter((row) => row !== head || !row.ask)
    : [];
  return (
    <>
      <InboxDetailHead
        avatar={<RowFace row={head} />}
        name={name}
        time={several && !exchange ? undefined : when(head.at)}
        affiliation={
          <span className="flex min-w-0 items-center gap-2">
            <Affiliation
              from={head.from}
              space={head.space}
              team={head.from?.team}
            />
          </span>
        }
      >
        {headActions?.(head)}
        {head.opens && (
          <Button
            variant="outline"
            className={headButton}
            onClick={() => open(head)}
          >
            {t(`arrivals.open.${head.opens}`)}
          </Button>
        )}
      </InboxDetailHead>
      <div className="min-h-0 flex-1 overflow-y-auto px-8 py-9">
        <div className="flex max-w-170 flex-col">
          {own ? (
            own
          ) : exchange ? (
            <>
              <Thread
                row={head}
                load={exchange}
                earlier={port.earlier}
                subscribe={port.subscribe}
                read={sent}
                shows={(messages) =>
                  setWritten(messages.filter((one) => one.mine))
                }
              />
              {/* It covers the padding under it too, where a long
                  exchange would show through. */}
              <div className="sticky bottom-0 bg-background pb-2 empty:hidden after:absolute after:inset-x-0 after:top-full after:h-9 after:bg-background">
                <AnswerArea
                  key={group.key}
                  about={group.key}
                  written={written}
                  row={head}
                  port={answering}
                  answered={() => {
                    setSent((was) => was + 1);
                    answered();
                  }}
                />
                {head.from?.bot && head.reply === "mail" && (
                  <p className="mt-2 text-sm text-muted-foreground">
                    {t("arrivals.new.botReadsLater", {
                      name: head.from.name,
                    })}
                  </p>
                )}
              </div>
            </>
          ) : (
            <>
              <h2 className="mb-1.5 text-xl leading-7.5 font-title wrap-anywhere">
                {titleOf(t, head)}
              </h2>
              {(!several || head.ask) && head.line && !head.ask?.text && (
                <p className="text-read whitespace-pre-wrap wrap-anywhere">
                  <Mentions text={head.line} />
                </p>
              )}
              {said.map((row) => (
                <Said
                  key={row.id}
                  from={row.from}
                  time={when(row.at)}
                  // News with no words of its own says what came.
                  text={newsOf(t, row)}
                  quiet={!row.line}
                />
              ))}
              {answer?.(head, answered) ?? (
                <AnswerArea
                  key={head.id}
                  row={head}
                  port={answering}
                  answered={answered}
                />
              )}
            </>
          )}
          {!own && <Links key={`links-${head.id}`} row={head} port={port} />}
        </div>
      </div>
    </>
  );
}

function Links({ row, port }: { row: InboxRow; port: InboxPort }) {
  const { t, why, openLink } = useEnv();
  return (
    <Documents
      of={`${row.id} ${row.link}`}
      load={() => port.documents(row)}
      open={openLink}
      why={why}
      words={{
        loading: t("arrivals.doc.loading"),
        retry: t("arrivals.retry"),
        hidden: t("arrivals.doc.hidden"),
        hiddenMany: (n) => t("arrivals.doc.hiddenMany", { n: String(n) }),
      }}
    />
  );
}
