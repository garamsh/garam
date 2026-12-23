import { MoreHorizontalIcon } from "lucide-react";
import {
  type MouseEvent,
  type ReactNode,
  useLayoutEffect,
  useRef,
  useState,
} from "react";

import { Button } from "../../ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "../../ui/dropdown-menu";
import { safeHref } from "../editor/caret";
import { inlineIn, pageOf } from "../editor/inline";
import { drawLine } from "../editor/safe-html";
import { ago, Face, useT } from "../env/env";
import { wroteFor } from "../errand/wrote-for";
import type { Comment } from "../port/model";
import { useChange } from "../window/unsent";
import { CommentBox } from "./box";
import { useCalled, useCommentEnv } from "./env";
import type { CommentWord } from "./words";

// A comment's words, drawn as a line of a page is: marks, links and
// chips, and nothing else its writer put in it.
function Words({ body, go }: { body: string; go: (page: string) => void }) {
  const at = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    if (at.current) drawLine(at.current, inlineIn(body));
  }, [body]);
  const follow = (e: MouseEvent) => {
    const href = (e.target as HTMLElement).closest("a")?.getAttribute("href");
    if (!href || !safeHref(href)) return;
    e.preventDefault();
    const page = pageOf(href);
    if (page && !e.ctrlKey && !e.metaKey) go(page);
    else open(href, "_blank", "noopener");
  };
  return (
    <div
      ref={at}
      onClick={follow}
      className="break-words whitespace-pre-wrap [&_a]:underline [&_a]:underline-offset-4 [&_code]:rounded [&_code]:bg-muted [&_code]:px-1 [&_code]:font-mono [&_[data-chip]]:font-medium [&_[data-chip]]:text-primary"
    />
  );
}

export function SaidBy({
  comment,
  children,
}: {
  comment: Comment;
  children: ReactNode;
}) {
  const { t } = useT();
  const calledBy = useCalled();
  const called = calledBy(comment.by);
  return (
    <div className="flex gap-3">
      <Face
        id={comment.by.id}
        called={called}
        bot={comment.by.bot}
        look={comment.by.look}
        size={28}
      />
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        {children}
        {comment.for && (
          <p className="text-xs wrap-anywhere text-muted-foreground">
            {wroteFor(t, called, calledBy(comment.for))}
          </p>
        )}
      </div>
    </div>
  );
}

// One comment of a conversation, with what the person may do to it.
export function Said({
  comment,
  own,
  mayDelete,
  go,
  change,
  remove,
}: {
  comment: Comment;
  own: boolean;
  mayDelete: boolean;
  go: (page: string) => void;
  // Each answers why it was not kept, where it was not.
  change: (body: string) => Promise<CommentWord | undefined>;
  remove: () => Promise<CommentWord | undefined>;
}) {
  const { t } = useCommentEnv();
  const { t: say } = useT();
  const called = useCalled()(comment.by);
  const about = `change/${comment.id}`;
  const { changing, begin, end: endChange } = useChange(about);
  const [asking, setAsking] = useState(false);
  const [failed, setFailed] = useState<CommentWord>();
  const trigger = useRef<HTMLButtonElement>(null);
  const end = () => {
    endChange();
    setTimeout(() => trigger.current?.focus());
  };

  if (comment.deleted)
    return <p className="text-muted-foreground">{t("comment.deleted")}</p>;
  return (
    <SaidBy comment={comment}>
      <div className="flex min-h-7 items-center gap-2">
        <span className="min-w-0 flex-1 truncate font-medium">{called}</span>
        <span className="shrink-0 text-xs text-muted-foreground">
          {comment.editedAt !== undefined && `${t("comment.edited")} · `}
          {ago(say, comment.at)}
        </span>
        {(own || mayDelete) && !changing && (
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button
                ref={trigger}
                variant="ghost"
                size="icon-sm"
                aria-label={t("comment.actions", { who: called })}
                className="-mr-2 text-muted-foreground touch:size-11"
              >
                <MoreHorizontalIcon />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-auto min-w-28">
              {own && (
                <DropdownMenuItem onSelect={begin}>
                  {t("comment.edit")}
                </DropdownMenuItem>
              )}
              <DropdownMenuItem
                variant="destructive"
                onSelect={() => setAsking(true)}
              >
                {t("comment.delete")}
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        )}
      </div>
      {changing ? (
        <CommentBox
          about={about}
          initial={inlineIn(comment.body)}
          label={t("comment.edit")}
          sendLabel={t("comment.keep")}
          autoFocus
          cancel={end}
          send={async (body) => {
            const why = await change(body);
            if (!why) end();
            return why;
          }}
        />
      ) : (
        <Words body={comment.body} go={go} />
      )}
      {asking && (
        <div className="flex items-center gap-2">
          <span className="flex-1 text-muted-foreground">
            {t("comment.deleteSure")}
          </span>
          <Button
            variant="ghost"
            size="sm"
            onClick={() => setAsking(false)}
            className="touch:h-11"
          >
            {t("comment.cancel")}
          </Button>
          <Button
            autoFocus
            variant="destructive"
            size="sm"
            onClick={() => {
              setAsking(false);
              void remove().then(setFailed);
            }}
            className="touch:h-11"
          >
            {t("comment.delete")}
          </Button>
        </div>
      )}
      {failed && (
        <p role="alert" className="text-xs text-destructive">
          {t(failed)}
        </p>
      )}
    </SaidBy>
  );
}
