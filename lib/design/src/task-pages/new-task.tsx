import { CalendarIcon, FileTextIcon, PaperclipIcon } from "lucide-react";
import { useEffect } from "react";

import {
  AddedChip,
  Attached,
  Chip,
  chipClass,
  ChipRow,
  ComposeText,
  ComposeTitle,
  ComposeWindow,
} from "../components/compose-window";
import { OrgBadge } from "../components/inbox";
import { DateField } from "../ui/date-field";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "../ui/select";
import {
  AddButton,
  AssigneeSelect,
  ButtonLines,
  TEXT,
  TITLE,
  untouched,
  useDraft,
  type Written,
} from "./draft";
import { useEnv } from "./env";
import type { Unshared } from "./model";
import type { TaskPort } from "./port";

/**
 * The window a task is written in. What was written stays while it is
 * closed, until the task is made or given up, so keep it mounted.
 */
export function NewTask({
  port,
  open,
  personal,
  links,
  close,
  made,
}: {
  port: Pick<TaskPort, "people" | "create" | "beside">;
  open: boolean;
  // The list shows the reader's own tasks alone.
  personal?: boolean;
  // What a task of this window links from the start.
  links?: Written["links"];
  close: () => void;
  made: (task: string, unshared: readonly Unshared[]) => void;
}) {
  const { t, language, due, pickDocument } = useEnv();
  const draft = useDraft({
    port,
    open,
    links,
    made: (task, unshared) => {
      made(task, unshared);
      close();
    },
  });
  const { written, write, setWritten, sending, failed, ready } = draft;
  const { create, enter } = draft;

  // A window with nothing written starts as the list is narrowed.
  useEffect(() => {
    if (open)
      setWritten((was) =>
        untouched(was) ? { ...was, personal: !!personal } : was,
      );
  }, [open, personal, setWritten]);

  if (!open) return null;

  const dueField = (
    <DateField
      value={written.due ?? ""}
      onChange={(day) => write({ due: day || undefined })}
      language={language}
      words={{
        none: t("taskPages.draft.noDue"),
        prevMonth: t("taskPages.draft.prevMonth"),
        nextMonth: t("taskPages.draft.nextMonth"),
        clear: t("taskPages.draft.clearDue"),
      }}
      trigger={
        written.due ? (
          <button type="button" className="flex items-center gap-1.75">
            <CalendarIcon
              aria-hidden
              className="size-4 text-muted-foreground"
            />
            {due(written.due)}
          </button>
        ) : (
          <Chip>
            <CalendarIcon aria-hidden />
            {t("taskPages.draft.due")}
          </Chip>
        )
      }
    />
  );

  return (
    <ComposeWindow
      label={t("taskPages.new")}
      close={close}
      cancel={{
        label: t("taskPages.cancel"),
        run: () => {
          draft.clear();
          close();
        },
      }}
      submit={{
        label: t("taskPages.create"),
        run: () => void create(),
        disabled: !ready,
        busy: sending,
      }}
    >
      <ComposeTitle
        value={written.title}
        maxLength={TITLE}
        aria-label={t("taskPages.draft.title")}
        placeholder={t("taskPages.draft.title")}
        onChange={(event) => write({ title: event.target.value })}
        onKeyDown={(event) => enter(event, false)}
      />
      <ComposeText
        value={written.text}
        maxLength={TEXT}
        aria-label={t("taskPages.draft.text")}
        placeholder={t("taskPages.draft.text")}
        onChange={(event) => write({ text: event.target.value })}
        onKeyDown={(event) => enter(event, true)}
      />
      {(written.links.length > 0 || written.buttons.length > 0) && (
        <Attached>
          {written.links.map((one) => (
            <AddedChip
              key={one.link}
              filled
              removeLabel={t("taskPages.draft.remove")}
              remove={() =>
                write({
                  links: written.links.filter((kept) => kept !== one),
                })
              }
            >
              <FileTextIcon aria-hidden />
              <span className="truncate">{one.title}</span>
            </AddedChip>
          ))}
          <ButtonLines draft={draft} />
        </Attached>
      )}
      <ChipRow>
        {port.beside !== undefined && (
          <Select
            value={written.personal ? "personal" : "org"}
            onValueChange={(kind) =>
              // Whom it went to and what it linked are the other's.
              write({
                personal: kind === "personal",
                assignee: "",
                links: [],
              })
            }
          >
            <SelectTrigger
              aria-label={t("taskPages.kind")}
              className={chipClass(true)}
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="org">
                <span className="flex [&>span]:min-w-0 [&>span]:text-foreground">
                  <OrgBadge name={port.beside} />
                </span>
              </SelectItem>
              <SelectItem value="personal">
                {t("taskPages.personal")}
              </SelectItem>
            </SelectContent>
          </Select>
        )}
        <AssigneeSelect draft={draft} />
        {written.due ? (
          <AddedChip
            removeLabel={t("taskPages.draft.clearDue")}
            remove={() => write({ due: undefined })}
          >
            {dueField}
          </AddedChip>
        ) : (
          dueField
        )}
        {pickDocument && !written.personal && (
          <Chip
            onClick={() => {
              void pickDocument().then((picked) => {
                if (picked)
                  setWritten((was) => ({
                    ...was,
                    links: [
                      ...was.links.filter((one) => one.link !== picked.link),
                      picked,
                    ],
                  }));
              });
            }}
          >
            <PaperclipIcon aria-hidden />
            {t("taskPages.draft.link")}
          </Chip>
        )}
        <AddButton draft={draft} />
      </ChipRow>
      {failed && (
        <p role="alert" className="px-6 pb-3 text-sm text-danger">
          {failed}
        </p>
      )}
    </ComposeWindow>
  );
}
