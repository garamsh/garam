import { CalendarIcon, PaperclipIcon, PlusIcon, XIcon } from "lucide-react";
import {
  type KeyboardEvent,
  type ReactNode,
  useEffect,
  useRef,
  useState,
} from "react";

import { Face } from "../arrivals/face";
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
import { useEnv } from "./env";
import type { Draft, Sender } from "./model";
import type { TaskPort } from "./port";

// The platform's limits of a task and of a question's buttons.
const TITLE = 100;
const TEXT = 8000;
const BUTTONS = 6;
const LABEL = 40;

interface Written {
  id: string;
  title: string;
  text: string;
  assignee: string;
  due?: string;
  links: { link: string; title: string }[];
  buttons: string[];
}

const blank = (): Written => ({
  id: crypto.randomUUID(),
  title: "",
  text: "",
  assignee: "",
  links: [],
  buttons: [],
});

/**
 * The small window a task is written in, under the head it hangs from.
 * Nothing behind it is dimmed, and a press elsewhere closes it; what was
 * written stays until it is made or given up.
 */
export function NewTask({
  port,
  open,
  close,
  made,
  children,
}: {
  port: TaskPort;
  open: boolean;
  close: () => void;
  made: () => void;
  // The head the window hangs under.
  children: ReactNode;
}) {
  const { t, why, language, pickDocument } = useEnv();
  const [written, setWritten] = useState(blank);
  const [people, setPeople] = useState<readonly Sender[]>([]);
  const [sending, setSending] = useState(false);
  const [failed, setFailed] = useState<string>();
  // Where the focus was, to give it back.
  const opener = useRef<HTMLElement | null>(null);
  const write = (part: Partial<Written>) =>
    setWritten((was) => ({ ...was, ...part }));

  useEffect(() => {
    if (!open) return;
    opener.current = document.activeElement as HTMLElement | null;
    let gone = false;
    port.people().then(
      (all) => !gone && setPeople(all),
      (error: unknown) => !gone && setFailed(why(error)),
    );
    return () => {
      gone = true;
    };
  }, [open, port, why]);

  const assignee =
    people.find((one) => one.id === written.assignee) ?? people[0];
  const ready = !!written.title.trim() && !sending;

  const giveUp = () => {
    setWritten(blank());
    setFailed(undefined);
    close();
  };

  const create = async () => {
    if (!ready) return;
    setSending(true);
    setFailed(undefined);
    const labels = written.buttons.map((label) => label.trim()).filter(Boolean);
    const draft: Draft = {
      id: written.id,
      title: written.title.trim(),
      text: written.text.trim() || undefined,
      assignee: assignee?.id,
      due: written.due,
      links: written.links.map((one) => one.link),
      buttons: labels.map((label, place) => ({
        label,
        kind: place === 0 ? "primary" : "default",
      })),
    };
    try {
      await port.create(draft);
      made();
      giveUp();
    } catch (error) {
      // The same ID goes again, so a lost answer makes no second task.
      setFailed(why(error));
    } finally {
      setSending(false);
    }
  };

  // Enter in a line makes the task; in the text it takes the modifier.
  const enter = (event: KeyboardEvent, modified: boolean) => {
    if (event.key !== "Enter" || event.nativeEvent.isComposing) return;
    if (modified && !event.ctrlKey && !event.metaKey) return;
    event.preventDefault();
    void create();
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
        <Label name={t("taskPages.draft.assignee")}>
          <Select
            value={assignee?.id ?? ""}
            onValueChange={(id) => write({ assignee: id })}
          >
            <SelectTrigger
              aria-label={t("taskPages.draft.assignee")}
              className="w-full rounded-row pl-3 data-[size=default]:h-10"
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {people.map((one) => (
                <SelectItem key={one.id} value={one.id}>
                  <Face sender={one} size={24} />
                  {one.name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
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
        {written.buttons.map((label, place) => (
          <Removable
            key={place}
            remove={() =>
              write({
                buttons: written.buttons.filter((_, at) => at !== place),
              })
            }
          >
            <Input
              autoFocus
              value={label}
              maxLength={LABEL}
              aria-label={t("taskPages.draft.button")}
              placeholder={t("taskPages.draft.button")}
              className="h-9 flex-1 rounded-row px-3 text-sm"
              onChange={(event) =>
                write({
                  buttons: written.buttons.map((was, at) =>
                    at === place ? event.target.value : was,
                  ),
                })
              }
              onKeyDown={(event) => enter(event, false)}
            />
          </Removable>
        ))}
        <div className="mt-3 flex flex-wrap gap-2">
          {pickDocument && (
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
          <Chip
            icon={<PlusIcon aria-hidden />}
            disabled={written.buttons.length >= BUTTONS}
            onClick={() => write({ buttons: [...written.buttons, ""] })}
          >
            {t("taskPages.draft.addButton")}
          </Chip>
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

function Chip({
  icon,
  children,
  ...props
}: {
  icon: ReactNode;
  children: ReactNode;
  disabled?: boolean;
  onClick: () => void;
}) {
  return (
    <Button
      variant="outline"
      className="h-8 rounded-row px-3 text-sm font-normal text-muted-foreground"
      {...props}
    >
      {icon}
      {children}
    </Button>
  );
}

// Something added to the task, with a way to take it off again.
function Removable({
  remove,
  children,
}: {
  remove: () => void;
  children: ReactNode;
}) {
  const { t } = useEnv();
  return (
    <div className="mt-2 flex items-center gap-2">
      {children}
      <Button
        variant="ghost"
        size="icon-sm"
        className="text-muted-foreground"
        aria-label={t("taskPages.draft.remove")}
        onClick={remove}
      >
        <XIcon aria-hidden />
      </Button>
    </div>
  );
}
