import { FileTextIcon } from "lucide-react";
import type { RefObject } from "react";

import {
  AddButton,
  AssigneeSelect,
  ButtonLines,
  TEXT,
  TITLE,
  useDraft,
} from "../task-pages/draft";
import { useEnv } from "../task-pages/env";
import type { Unshared } from "../task-pages/model";
import { Button } from "../ui/button";
import { Input } from "../ui/input";
import { Textarea } from "../ui/textarea";
import { Beside } from "./beside";
import type { PageTaskPort } from "./port";

/**
 * A task written beside the line of a page it is about, and linking that
 * page. What was written stays while the window is closed, until the
 * task is made or given up, so keep it mounted for its page.
 */
export function MakeTask({
  port,
  page,
  at,
  open,
  close,
  made,
}: {
  port: PageTaskPort;
  page: { link: string; title: string };
  at: RefObject<Element | null>;
  open: boolean;
  close: () => void;
  // Told the task's ID and the pages to ask about sharing.
  made: (task: string, unshared: readonly Unshared[]) => void;
}) {
  const { t } = useEnv();
  const draft = useDraft({
    port,
    open,
    links: [page],
    made: (task, unshared) => {
      made(task, unshared);
      close();
    },
  });
  const { written, write, enter } = draft;

  return (
    <Beside at={at} open={open} close={close} name={t("taskPages.new")}>
      <div className="flex flex-col gap-2.5">
        <Input
          autoFocus
          value={written.title}
          maxLength={TITLE}
          aria-label={t("taskPages.draft.title")}
          placeholder={t("taskPages.draft.title")}
          className="h-10 rounded-row px-3 text-sm dark:bg-transparent"
          onChange={(event) => write({ title: event.target.value })}
          onKeyDown={(event) => enter(event, false)}
        />
        <AssigneeSelect draft={draft} />
        <Textarea
          value={written.text}
          maxLength={TEXT}
          aria-label={t("taskPages.draft.text")}
          placeholder={t("taskPages.draft.text")}
          className="h-20 rounded-row px-3 py-2 text-sm leading-6 dark:bg-transparent"
          onChange={(event) => write({ text: event.target.value })}
          onKeyDown={(event) => enter(event, true)}
        />
      </div>
      <p className="mt-3 flex h-10 items-center gap-2 border-y text-sm">
        <FileTextIcon
          aria-hidden
          className="size-4 shrink-0 text-muted-foreground"
        />
        <span className="truncate">{page.title}</span>
      </p>
      <ButtonLines draft={draft} />
      {draft.failed && (
        <p role="alert" className="mt-3 text-sm text-danger">
          {draft.failed}
        </p>
      )}
      <div className="mt-4 flex items-center gap-2">
        <AddButton draft={draft} />
        <Button
          variant="outline"
          className="ml-auto h-9 rounded-row px-4 text-sm font-choice"
          onClick={() => {
            draft.clear();
            close();
          }}
        >
          {t("taskPages.cancel")}
        </Button>
        <Button
          className="h-9 rounded-row px-4 text-sm font-choice"
          disabled={!draft.ready}
          aria-busy={draft.sending}
          onClick={() => void draft.create()}
        >
          {t("taskPages.create")}
        </Button>
      </div>
    </Beside>
  );
}
