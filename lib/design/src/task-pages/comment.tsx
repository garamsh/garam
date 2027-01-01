import { EllipsisIcon } from "lucide-react";
import { useState } from "react";

import { Said } from "../arrivals/said";
import { Button } from "../ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "../ui/dropdown-menu";
import { Textarea } from "../ui/textarea";
import { Confirm } from "./confirm";
import { caretAtEnd, composing } from "./edit";
import { useEnv } from "./env";
import type { Comment } from "./model";

// One comment, with what the reader may do to it: its writer changes
// and deletes it, and whoever asked for the task deletes it.
export function CommentRow({
  comment,
  edit,
  remove,
  changed,
}: {
  comment: Comment;
  edit: (body: string) => Promise<void>;
  remove: () => Promise<void>;
  changed: () => void;
}) {
  const { t, when, why, words: drawn } = useEnv();
  // The words being rewritten, absent where they are not.
  const [body, setBody] = useState<string>();
  const [asking, setAsking] = useState(false);
  const [dropping, setDropping] = useState(false);
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState<string>();
  const run = async (call: () => Promise<void>, done?: () => void) => {
    setBusy(true);
    setFailed(undefined);
    try {
      await call();
      done?.();
      changed();
    } catch (error) {
      setFailed(why(error));
    } finally {
      setBusy(false);
    }
  };
  const words = body?.trim();
  const close = () => {
    setBody(undefined);
    setFailed(undefined);
  };
  // What is on its way may still be saved, so it is not cancelled, and
  // what was changed is asked about before it is dropped.
  const cancel = () => {
    if (busy) return;
    if (words === comment.body) close();
    else setDropping(true);
  };
  const save = () => {
    if (!words || busy) return;
    if (words === comment.body) return setBody(undefined);
    void run(
      () => edit(words),
      () => setBody(undefined),
    );
  };
  const menu = (comment.mine || comment.deletable) && body === undefined && (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          variant="ghost"
          size="icon-xs"
          className="text-muted-foreground"
          aria-label={t("taskPages.comment.more")}
          disabled={busy}
        >
          <EllipsisIcon aria-hidden />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        {comment.mine && (
          <DropdownMenuItem onSelect={() => setBody(comment.body)}>
            {t("taskPages.comment.edit")}
          </DropdownMenuItem>
        )}
        {comment.deletable && (
          <DropdownMenuItem
            variant="destructive"
            onSelect={() => setAsking(true)}
          >
            {t("taskPages.delete")}
          </DropdownMenuItem>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  );
  return (
    <>
      <Said
        from={comment.by}
        time={when(comment.at)}
        text={comment.body}
        action={menu}
      >
        {body === undefined ? (
          drawn && <div className="wrap-anywhere">{drawn(comment.body)}</div>
        ) : (
          <div className="flex flex-col gap-2">
            <Textarea
              aria-label={t("taskPages.comment.editing")}
              autoFocus
              onFocus={caretAtEnd}
              value={body}
              readOnly={busy}
              className="rounded-row px-3 text-sm leading-6"
              onChange={(event) => setBody(event.target.value)}
              onKeyDown={(event) => {
                if (event.key !== "Escape" || composing(event)) return;
                event.preventDefault();
                cancel();
              }}
            />
            <div className="flex justify-end gap-2">
              <Button
                variant="ghost"
                size="sm"
                disabled={busy}
                onClick={cancel}
              >
                {t("taskPages.cancel")}
              </Button>
              <Button
                size="sm"
                disabled={!words || busy}
                aria-busy={busy}
                onClick={save}
              >
                {t("taskPages.save")}
              </Button>
            </div>
          </div>
        )}
      </Said>
      {failed && (
        <p role="alert" className="pl-9 text-sm text-danger">
          {failed}
        </p>
      )}
      <Confirm
        open={dropping}
        close={() => setDropping(false)}
        title={t("taskPages.discard.ask")}
        about={t("taskPages.discard.about")}
        no={t("taskPages.discard.keep")}
        yes={t("taskPages.discard.yes")}
        run={close}
      />
      <Confirm
        open={asking}
        close={() => setAsking(false)}
        title={t("taskPages.comment.delete.ask")}
        about={t("taskPages.comment.delete.about")}
        no={t("taskPages.cancel")}
        yes={t("taskPages.delete")}
        run={() => void run(remove)}
      />
    </>
  );
}
