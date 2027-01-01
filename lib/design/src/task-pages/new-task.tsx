import { CalendarIcon, PaperclipIcon } from "lucide-react";
import { type ReactNode, useEffect, useRef } from "react";

import { Button } from "../ui/button";
import { DateField } from "../ui/date-field";
import { Input } from "../ui/input";
import { Popover, PopoverAnchor, PopoverContent } from "../ui/popover";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "../ui/select";
import { Textarea } from "../ui/textarea";
import {
  AddButton,
  AssigneeSelect,
  ButtonLines,
  Chip,
  Removable,
  TEXT,
  TITLE,
  untouched,
  useDraft,
} from "./draft";
import { useEnv } from "./env";
import type { Unshared } from "./model";
import type { TaskPort } from "./port";

/**
 * The small window a task is written in, under the head it hangs from.
 * Nothing behind it is dimmed, and a press elsewhere closes it; what was
 * written stays until it is made or given up.
 */
export function NewTask({
  port,
  open,
  personal,
  close,
  made,
  children,
}: {
  port: TaskPort;
  open: boolean;
  // The list shows the reader's own tasks alone.
  personal?: boolean;
  close: () => void;
  made: (task: string, unshared: readonly Unshared[]) => void;
  // The head the window hangs under.
  children: ReactNode;
}) {
  const { t, language, pickDocument } = useEnv();
  // Where the focus was, to give it back.
  const opener = useRef<HTMLElement | null>(null);
  const draft = useDraft({
    port,
    open,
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

  useEffect(() => {
    if (open) opener.current = document.activeElement as HTMLElement | null;
  }, [open]);

  const giveUp = () => {
    draft.clear();
    close();
  };

  return (
    <Popover open={open} onOpenChange={(next) => !next && close()}>
      <PopoverAnchor asChild>
        <div>{children}</div>
      </PopoverAnchor>
      <PopoverContent
        align="end"
        // Clear of the head, as far down as the list's tabs.
        sideOffset={20}
        aria-label={t("taskPages.new")}
        className="max-h-(--radix-popover-content-available-height) w-140 max-w-[calc(100vw-2rem)] overflow-y-auto px-6 pt-5 pb-6"
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          opener.current?.focus();
        }}
      >
        <h2 className="text-lg font-title">{t("taskPages.new")}</h2>
        <Label name={t("taskPages.draft.title")}>
          <Input
            autoFocus
            value={written.title}
            maxLength={TITLE}
            aria-label={t("taskPages.draft.title")}
            className="dark:bg-transparent h-10 rounded-row px-3 text-sm"
            onChange={(event) => write({ title: event.target.value })}
            onKeyDown={(event) => enter(event, false)}
          />
        </Label>
        {port.beside !== undefined && (
          <Label name={t("taskPages.kind")}>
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
                className="w-full rounded-row pl-3 data-[size=default]:h-10"
              >
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="org">{port.beside}</SelectItem>
                <SelectItem value="personal">
                  {t("taskPages.personal")}
                </SelectItem>
              </SelectContent>
            </Select>
          </Label>
        )}
        <Label name={t("taskPages.draft.assignee")}>
          <AssigneeSelect draft={draft} />
        </Label>
        <Label name={t("taskPages.draft.text")}>
          <Textarea
            value={written.text}
            maxLength={TEXT}
            aria-label={t("taskPages.draft.text")}
            className="h-30 rounded-row px-3 py-2 text-sm leading-6 dark:bg-transparent"
            onChange={(event) => write({ text: event.target.value })}
            onKeyDown={(event) => enter(event, true)}
          />
        </Label>
        {written.links.map((one) => (
          <Removable
            key={one.link}
            remove={() =>
              write({
                links: written.links.filter((kept) => kept !== one),
              })
            }
          >
            <span className="min-w-0 flex-1 truncate text-sm">{one.title}</span>
          </Removable>
        ))}
        {written.due !== undefined && (
          <Removable remove={() => write({ due: undefined })}>
            <DateField
              value={written.due}
              onChange={(day) => write({ due: day || undefined })}
              language={language}
              words={{
                none: t("taskPages.draft.noDue"),
                prevMonth: t("taskPages.draft.prevMonth"),
                nextMonth: t("taskPages.draft.nextMonth"),
                clear: t("taskPages.draft.clearDue"),
              }}
              className="flex-1"
            />
          </Removable>
        )}
        <ButtonLines draft={draft} />
        <div className="mt-3 flex flex-wrap gap-2">
          {pickDocument && !written.personal && (
            <Chip
              icon={<PaperclipIcon aria-hidden />}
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
              {t("taskPages.link")}
            </Chip>
          )}
          <Chip
            icon={<CalendarIcon aria-hidden />}
            onClick={() => write({ due: written.due ?? "" })}
          >
            {t("taskPages.draft.due")}
          </Chip>
          <AddButton draft={draft} />
        </div>
        {failed && (
          <p role="alert" className="mt-3 text-sm text-danger">
            {failed}
          </p>
        )}
        <div className="mt-6 flex justify-end gap-2">
          <Button
            variant="outline"
            className="h-9 rounded-row px-4 text-sm"
            onClick={giveUp}
          >
            {t("taskPages.cancel")}
          </Button>
          <Button
            className="h-9 rounded-row px-4 text-sm font-semibold"
            disabled={!ready}
            aria-busy={sending}
            onClick={() => void create()}
          >
            {t("taskPages.create")}
          </Button>
        </div>
      </PopoverContent>
    </Popover>
  );
}

function Label({ name, children }: { name: string; children: ReactNode }) {
  return (
    <div className="mt-4 flex flex-col gap-1">
      <span aria-hidden className="text-sm font-choice">
        {name}
      </span>
      {children}
    </div>
  );
}
