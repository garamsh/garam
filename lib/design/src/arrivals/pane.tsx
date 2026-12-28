import { InboxDetailHead } from "../components/inbox";
import { Button } from "../ui/button";
import { useEnv } from "./env";
import { Face } from "./face";
import type { InboxRow } from "./model";
import type { Answering, InboxPort } from "./port";
import { senderOf, titleOf } from "./words-of";
import { AnswerArea } from "./answer";
import { SpaceBadge } from "./badge";
import { Documents } from "./documents";
import { type Group, headOf } from "./group";
import { RowFace } from "./list";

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
  const { t, when, open, headActions } = useEnv();
  const head = headOf(group);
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
        time={several ? undefined : when(head.at)}
        affiliation={
          head.space && <SpaceBadge space={head.space} team={head.from?.team} />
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
          <h2 className="mb-1.5 text-xl leading-7.5 font-title wrap-anywhere">
            {titleOf(t, head)}
          </h2>
          {(!several || head.ask) && head.line && (
            <p className="text-read whitespace-pre-wrap wrap-anywhere">
              <Mentions text={head.line} />
            </p>
          )}
          {said.map((row) => (
            <Said key={row.id} row={row} />
          ))}
          <AnswerArea
            key={head.id}
            row={head}
            port={answering}
            answered={answered}
          />
          <Documents key={`links-${head.id}`} row={head} port={port} />
        </div>
      </div>
    </>
  );
}

function Said({ row }: { row: InboxRow }) {
  const { when } = useEnv();
  return (
    <div className="grid grid-cols-[1.5rem_minmax(0,1fr)] gap-x-3 py-2 text-sm leading-6">
      {row.from && <Face sender={row.from} size={24} />}
      <p className="col-start-2 row-start-1 flex leading-6 font-title">
        <span className="min-w-0 truncate">{row.from?.name}</span>
        <time className="ml-auto pl-2 text-xs font-normal text-muted-foreground">
          {when(row.at)}
        </time>
      </p>
      <p className="col-start-2 leading-6 wrap-anywhere">
        <Mentions text={row.line ?? ""} />
      </p>
    </div>
  );
}

// A mention stands out in what was said.
function Mentions({ text }: { text: string }) {
  return text.split(/(@[^\s,.]+)/).map((part, place) =>
    place % 2 ? (
      <span key={place} className="font-choice text-brand">
        {part}
      </span>
    ) : (
      part
    ),
  );
}
