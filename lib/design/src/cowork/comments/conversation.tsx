import { useCallback, useEffect, useRef, useState } from "react";

import { Button } from "../../ui/button";
import { plain } from "../editor/blocks";
import { ago, useEnv, useName, useT } from "../env/env";
import type { Comment, Thread } from "../port/model";
import { LeftWords } from "../window/left-words";
import { useUnsent } from "../window/unsent";
import { CommentBox } from "./box";
import { useCalled, useCommentEnv, whyNot } from "./env";
import { Said } from "./said";
import { wholeList } from "./use-comments";
import type { CommentWord } from "./words";

// Whom a comment mentions, by the name it calls them.
const mentionedIn = (body: string) =>
  new Map(
    [...body.matchAll(/\[@([^\]]*)\]\(person:([^)\s]+)\)/g)].map((m) => [
      m[2],
      m[1],
    ]),
  );

// Names whoever a comment just sent mentions that may not read the page,
// so that its writer knows they were not told.
export function Unreached({ comment }: { comment: Comment }) {
  const { t } = useCommentEnv();
  const name = useName();
  if (!comment.unreached?.length) return null;
  const mentioned = mentionedIn(comment.body);
  return (
    <p role="status" className="text-xs text-muted-foreground">
      {t("comment.unreached", {
        who: comment.unreached
          .map((id) => mentioned.get(id) ?? name(id))
          .join(", "),
      })}
    </p>
  );
}

// The conversations of a page a reply is being written in, kept as what
// is written is: the list finds by them what was left in one that is
// deleted. One to a line, so that two kept apart are both there when they
// are brought together.
export function useWrittenIn(page: string) {
  const { port } = useCommentEnv();
  const { text, setText } = useUnsent(`replies/${page}`, port);
  const ids = [...new Set(text.split("\n").filter(Boolean))];
  return {
    ids,
    mark: (id: string, written: boolean) => {
      if (ids.includes(id) === written) return;
      const next = written ? [...ids, id] : ids.filter((x) => x !== id);
      setText(next.join("\n"));
    },
  };
}

// The reply that was being written in a conversation that takes none.
export function LeftReply({ id, page }: { id: string; page: string }) {
  const { t, port } = useCommentEnv();
  const { text, setText } = useUnsent(`reply/${id}`, port);
  const { mark } = useWrittenIn(page);
  return (
    <LeftWords
      text={plain(text.replace(/<br>/g, "\n"))}
      label={t("comment.unsent")}
      copy={t("comment.copy")}
      discard={t("comment.discard")}
      drop={() => {
        setText("");
        mark(id, false);
      }}
    />
  );
}

// Everything said in one conversation, and the box to answer in it.
export function Conversation({
  page,
  id,
  known,
  revision,
  told,
  mayComment,
  mayManage,
  go,
  changed,
  makeTask,
}: {
  page: string;
  id: string;
  // What the list holds of it, shown while the rest is read.
  known?: Thread;
  // The revision of the page's comments: another one reads it again.
  revision?: number;
  // What was just said to begin it.
  told?: Comment;
  mayComment: boolean;
  mayManage: boolean;
  go: (page: string) => void;
  // Something was said, changed or resolved here.
  changed: () => void;
  // Absent where no task can be made of it.
  makeTask?: (first: Comment) => void;
}) {
  const { t, port } = useCommentEnv();
  const { t: say } = useT();
  const { viewer } = useEnv();
  const called = useCalled();
  const [read, setRead] = useState<{ thread?: Thread; comments: Comment[] }>();
  const [failed, setFailed] = useState<CommentWord>();
  const [sent, setSent] = useState(told);
  const [busy, setBusy] = useState(false);
  const turn = useRef(0);
  const { mark } = useWrittenIn(page);

  const load = useCallback(async () => {
    const mine = ++turn.current;
    try {
      const list = await wholeList(port, page, { thread: id });
      if (mine !== turn.current) return;
      setRead({ thread: list.threads[0], comments: list.comments });
      setFailed(undefined);
    } catch (error) {
      if (mine !== turn.current) return;
      const none =
        error instanceof Error && "status" in error && error.status === 404;
      if (none) setRead({ comments: [] });
      setFailed(none ? undefined : "comment.unread");
    }
  }, [port, page, id]);
  useEffect(() => {
    const wait = setTimeout(() => void load());
    return () => clearTimeout(wait);
  }, [load, revision]);

  // Keeps one change and reads the conversation as it left it.
  const keep = async (
    work: () => Promise<Comment | void>,
  ): Promise<CommentWord | undefined> => {
    try {
      const comment = await work();
      setSent(comment ?? undefined);
      return undefined;
    } catch (error) {
      return whyNot(error);
    } finally {
      changed();
      await load();
    }
  };

  const thread = read ? read.thread : known;
  const comments = read?.comments ?? (known ? [known.first] : []);
  if (read && !thread)
    return (
      <>
        <p className="text-muted-foreground">{t("comment.notFound")}</p>
        <LeftReply id={id} page={page} />
      </>
    );
  const first = thread?.first;
  const count = thread?.count ?? comments.length;
  const resolved = first?.resolved;
  const resolve = async () => {
    if (busy) return;
    setBusy(true);
    setFailed(await keep(() => port.resolveThread(page, id, !resolved)));
    setBusy(false);
  };

  return (
    <>
      <div className="flex items-center text-muted-foreground">
        <span className="flex-1">
          {t(count === 1 ? "comment.countOne" : "comment.count", { n: count })}
          {thread?.unshared && `, ${t("comment.unshared")}`}
        </span>
        {makeTask && first && !first.deleted && (
          <Button
            variant="ghost"
            size="sm"
            onClick={() => makeTask(first)}
            className="touch:h-11"
          >
            {t("comment.makeTask")}
          </Button>
        )}
        {mayComment && first && (
          <Button
            variant="ghost"
            size="sm"
            disabled={busy}
            onClick={() => void resolve()}
            className="-mr-2 touch:h-11"
          >
            {t(resolved ? "comment.reopen" : "comment.resolve")}
          </Button>
        )}
      </div>
      {thread?.place && thread.place.start === undefined && (
        <p className="line-clamp-3 border-l-2 pl-3 break-words whitespace-pre-wrap text-muted-foreground">
          {thread.place.quote}
        </p>
      )}
      {comments.map((c) => (
        <Said
          key={c.id}
          comment={c}
          own={mayComment && c.by.id === viewer}
          mayDelete={mayManage || (mayComment && c.by.id === viewer)}
          go={go}
          change={(body) => keep(() => port.changeComment(page, c.id, body))}
          remove={() => keep(() => port.deleteComment(page, c.id))}
        />
      ))}
      {sent && <Unreached comment={sent} />}
      {failed && (
        <p role="alert" className="text-xs text-destructive">
          {t(failed)}
        </p>
      )}
      {resolved ? (
        <>
          <p className="text-xs text-muted-foreground">
            {t("comment.resolvedBy", {
              who: called(resolved.by),
              when: ago(say, resolved.at),
            })}
          </p>
          <LeftReply id={id} page={page} />
        </>
      ) : (
        mayComment &&
        thread && (
          <CommentBox
            about={`reply/${id}`}
            store={port}
            label={t("comment.reply")}
            sendLabel={t("comment.send")}
            autoFocus
            holds={(words) => mark(id, words)}
            send={(body) =>
              keep(() => port.addComment(page, { body, thread: id }))
            }
          />
        )
      )}
    </>
  );
}
