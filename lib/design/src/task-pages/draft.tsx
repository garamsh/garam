import { PlusIcon, XIcon } from "lucide-react";
import { type KeyboardEvent, type ReactNode, useEffect, useState } from "react";

import { Face } from "../arrivals/face";
import { Button } from "../ui/button";
import { Input } from "../ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "../ui/select";
import { useEnv } from "./env";
import type { Draft, Sender, Unshared } from "./model";
import type { TaskPort } from "./port";

// The platform's limits of a task and of a question's buttons.
export const TITLE = 100;
export const TEXT = 8000;
const BUTTONS = 6;
const LABEL = 40;

export interface Written {
  id: string;
  title: string;
  text: string;
  assignee: string;
  due?: string;
  links: { link: string; title: string }[];
  buttons: string[];
  personal: boolean;
}

const blank = (links: Written["links"]): Written => ({
  id: crypto.randomUUID(),
  title: "",
  text: "",
  assignee: "",
  links,
  buttons: [],
  personal: false,
});

// Nothing is written in the window yet.
export const untouched = (written: Written) =>
  !written.title &&
  !written.text &&
  !written.assignee &&
  written.due === undefined &&
  !written.links.length &&
  !written.buttons.length;

// A task being written: what is in the window, who it may go to, and the
// making of it. What was written is kept while the window is closed.
export function useDraft({
  port,
  open,
  links = [],
  made,
}: {
  port: Pick<TaskPort, "people" | "create">;
  open: boolean;
  // What a task of this window links from the start.
  links?: Written["links"];
  // Told the task's ID and the pages its assignee cannot read.
  made: (task: string, unshared: readonly Unshared[]) => void;
}) {
  const { why } = useEnv();
  const [written, setWritten] = useState(() => blank(links));
  // Who was read, and for which side of the window.
  const [known, setKnown] = useState<{
    personal: Written["personal"];
    all: readonly Sender[];
  }>();
  const [sending, setSending] = useState(false);
  const [failed, setFailed] = useState<string>();
  const write = (part: Partial<Written>) =>
    setWritten((was) => ({ ...was, ...part }));

  useEffect(() => {
    if (!open) return;
    let gone = false;
    const personal = written.personal;
    port.people(personal).then(
      (all) => !gone && setKnown({ personal, all }),
      (error: unknown) => !gone && setFailed(why(error)),
    );
    return () => {
      gone = true;
    };
  }, [open, port, why, written.personal]);

  const people = known?.personal === written.personal ? known.all : [];
  const assignee =
    people.find((one) => one.id === written.assignee) ?? people[0];
  const ready = !!written.title.trim() && !sending;

  const clear = () => {
    setWritten(blank(links));
    setFailed(undefined);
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
      personal: written.personal || undefined,
    };
    try {
      const unshared = await port.create(draft);
      clear();
      made(draft.id, unshared);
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

  return {
    written,
    write,
    setWritten,
    people,
    assignee,
    sending,
    failed,
    ready,
    clear,
    create,
    enter,
  };
}

export type Writing = ReturnType<typeof useDraft>;

export function AssigneeSelect({ draft }: { draft: Writing }) {
  const { t } = useEnv();
  return (
    <Select
      value={draft.assignee?.id ?? ""}
      onValueChange={(id) => draft.write({ assignee: id })}
    >
      <SelectTrigger
        aria-label={t("taskPages.draft.assignee")}
        className="w-full rounded-row pl-3 data-[size=default]:h-10"
      >
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        {draft.people.map((one) => (
          <SelectItem key={one.id} value={one.id}>
            <Face sender={one} size={24} />
            {one.name}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

// The answer buttons being written, one line each.
export function ButtonLines({ draft }: { draft: Writing }) {
  const { t } = useEnv();
  const { buttons } = draft.written;
  return buttons.map((label, place) => (
    <Removable
      key={place}
      remove={() =>
        draft.write({ buttons: buttons.filter((_, at) => at !== place) })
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
          draft.write({
            buttons: buttons.map((was, at) =>
              at === place ? event.target.value : was,
            ),
          })
        }
        onKeyDown={(event) => draft.enter(event, false)}
      />
    </Removable>
  ));
}

export function AddButton({ draft }: { draft: Writing }) {
  const { t } = useEnv();
  return (
    <Chip
      icon={<PlusIcon aria-hidden />}
      disabled={draft.written.buttons.length >= BUTTONS}
      onClick={() => draft.write({ buttons: [...draft.written.buttons, ""] })}
    >
      {t("taskPages.draft.addButton")}
    </Chip>
  );
}

export function Chip({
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
export function Removable({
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
