import { useCallback, useEffect, useState } from "react";

import { Button } from "../../ui/button";
import { plain } from "../editor/blocks";
import { inlineIn } from "../editor/inline";
import { ago, useT } from "../env/env";
import type { Comment, Thread } from "../port/model";
import { CommentBox } from "./box";
import { LeftReply, Unreached, useWrittenIn } from "./conversation";
import { useCalled, useCommentEnv, whyNot } from "./env";
import { SaidBy } from "./said";
import { wholeList } from "./use-comments";
import type { CommentWord } from "./words";

function Row({ thread, open }: { thread: Thread; open: () => void }) {
  const { t } = useCommentEnv();
  const { t: say } = useT();
  const { first, place, count } = thread;
  const called = useCalled()(first.by);
  return (
    <li>
      <button
        type="button"
        onClick={open}
        className="-mx-2 w-[calc(100%+1rem)] rounded-lg p-2 text-left hover:bg-muted touch:min-h-11"
      >
        <SaidBy comment={first}>
          <span className="flex items-baseline gap-2">
            <span className="min-w-0 flex-1 truncate font-medium">
              {called}
            </span>
            <span className="shrink-0 text-xs text-muted-foreground">
              {thread.unshared && `${t("comment.unshared")} · `}
              {count > 1 && `${t("comment.count", { n: count })} · `}
              {ago(say, thread.lastAt)}
            </span>
          </span>
          {place && (
            <span className="truncate border-l-2 pl-2 text-xs text-muted-foreground">
              {place.quote}
            </span>
          )}
          <span className="line-clamp-2 break-words">
            {first.deleted
              ? t("comment.deleted")
              : plain(inlineIn(first.body).replace(/<br>/g, " "))}
          </span>
        </SaidBy>
      </button>
    </li>
  );
}

function Group({
  label,
  threads,
  open,
}: {
  label?: string;
  threads: Thread[];
  open: (thread: Thread) => void;
}) {
  if (!threads.length) return null;
  return (
    <section aria-label={label} className="flex flex-col gap-1">
      {label && <h3 className="text-xs text-muted-foreground">{label}</h3>}
      <ul className="flex flex-col gap-1">
        {threads.map((x) => (
          <Row key={x.id} thread={x} open={() => open(x)} />
        ))}
      </ul>
    </section>
  );
}

// Every conversation of the page: the open ones in the order of their
// words, those about the page as a whole, those whose words are gone and
// the resolved ones, with a box to say something about the page.
export function CommentsList({
  page,
  threads,
  failed,
  revision,
  mayComment,
  open,
  changed,
}: {
  page: string;
  // The open ones, once they are read.
  threads?: Thread[];
  failed: boolean;
  revision?: number;
  mayComment: boolean;
  open: (thread: Thread) => void;
  changed: () => void;
}) {
  const { t, port } = useCommentEnv();
  const { t: say } = useT();
  const [read, setResolved] = useState<Thread[]>();
  const resolved = read ?? [];
  const { ids: writtenIn } = useWrittenIn(page);
  const [sent, setSent] = useState<Comment>();
  const [unread, setUnread] = useState(false);

  const load = useCallback(async () => {
    try {
      const list = await wholeList(port, page, { resolved: true });
      setResolved(list.threads);
      setUnread(false);
    } catch {
      setUnread(true);
    }
  }, [port, page]);
  useEffect(() => {
    const wait = setTimeout(() => void load());
    return () => clearTimeout(wait);
  }, [load, revision]);

  const begin = async (body: string): Promise<CommentWord | undefined> => {
    try {
      setSent(await port.addComment(page, { body }));
      return undefined;
    } catch (error) {
      return whyNot(error);
    } finally {
      changed();
    }
  };
  const onWords = (threads ?? [])
    .filter((x) => x.place?.start !== undefined)
    .toSorted((a, b) => a.place!.start! - b.place!.start!);
  const onPage = (threads ?? []).filter((x) => !x.place);
  const gone = (threads ?? []).filter(
    (x) => x.place && x.place.start === undefined,
  );

  // Those a reply was left in that are there no more, once it is known
  // which are.
  const left =
    threads && read && !failed && !unread
      ? writtenIn.filter(
          (id) => ![...threads, ...read].some((x) => x.id === id),
        )
      : [];

  return (
    <>
      <h2 className="text-muted-foreground">{t("comment.all")}</h2>
      {(failed || unread) && (
        <div role="alert" className="flex items-center gap-2">
          <span className="flex-1 text-muted-foreground">
            {t("comment.unread")}
          </span>
          <Button
            variant="outline"
            size="sm"
            onClick={() => {
              changed();
              void load();
            }}
            className="touch:h-11"
          >
            {say("fault.again")}
          </Button>
        </div>
      )}
      {threads && !threads.length && !resolved.length && !unread && (
        <p className="text-muted-foreground">{t("comment.none")}</p>
      )}
      <Group threads={onWords} open={open} />
      <Group label={t("comment.onPage")} threads={onPage} open={open} />
      <Group label={t("comment.gone")} threads={gone} open={open} />
      <Group label={t("comment.resolvedOnes")} threads={resolved} open={open} />
      {left.map((id) => (
        <LeftReply key={id} id={id} page={page} />
      ))}
      {sent && <Unreached comment={sent} />}
      {mayComment && (
        <CommentBox
          about={`page/${page}`}
          store={port}
          label={t("comment.write")}
          sendLabel={t("comment.send")}
          send={begin}
        />
      )}
    </>
  );
}
