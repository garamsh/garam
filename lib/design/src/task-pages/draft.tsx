import { PlusIcon } from "lucide-react";
import { type KeyboardEvent, useEffect, useState } from "react";

import { Face } from "../arrivals/face";
import {
  AddedChip,
  Chip,
  chipClass,
  GIVES,
} from "../components/compose-window";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "../ui/select";
import { cn } from "../lib/class-names";
import { useEnv } from "./env";
import type { Assignable, Draft, Unshared } from "./model";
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

// What a window opened from somewhere holds from the start.
export type Start = Partial<Pick<Written, "title" | "text">>;

const blank = (links: Written["links"], start?: Start): Written => ({
  id: crypto.randomUUID(),
  title: start?.title?.slice(0, TITLE) ?? "",
  text: start?.text?.slice(0, TEXT) ?? "",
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
  start,
  prefer,
  made,
}: {
  port: Pick<TaskPort, "people" | "create">;
  open: boolean;
  // What a task of this window links from the start.
  links?: Written["links"];
  start?: Start;
  // Whom it is for until another is picked: the first of them who may
  // be given it, or else the reader.
  prefer?: readonly string[];
  // Told the task's ID and the pages its assignee cannot read.
  made: (task: string, unshared: readonly Unshared[]) => void;
}) {
  const { why } = useEnv();
  const [written, setWritten] = useState(() => blank(links, start));
  // Who was read, and for which side of the window.
  const [known, setKnown] = useState<{
    personal: Written["personal"];
    all: readonly Assignable[];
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
  // Until another is chosen, the first preferred who may be given it,
  // or else the reader. One who is gone from the list is chosen no
  // longer, and no one else takes their place.
  const assignee = written.assignee
    ? people.find((one) => one.id === written.assignee)
    : (prefer
        ?.map((id) => people.find((one) => one.id === id))
        .find((one) => one !== undefined) ?? people.find((one) => one.you));
  const ready = !!written.title.trim() && !!assignee && !sending;

  const clear = () => {
    setWritten(blank(links, start));
    setFailed(undefined);
  };

  const create = async () => {
    if (!ready || !assignee) return;
    setSending(true);
    setFailed(undefined);
    const labels = written.buttons.map((label) => label.trim()).filter(Boolean);
    const draft: Draft = {
      id: written.id,
      title: written.title.trim(),
      text: written.text.trim() || undefined,
      assignee: assignee.id,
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
  const { t, leftOut } = useEnv();
  return (
    <Select
      value={draft.assignee?.id ?? ""}
      onValueChange={(id) => draft.write({ assignee: id })}
    >
      <SelectTrigger
        aria-label={t("taskPages.draft.assignee")}
        className={cn(chipClass(!!draft.assignee), GIVES)}
      >
        <SelectValue placeholder={t("taskPages.draft.assignee")}>
          {draft.assignee && (
            <>
              <Face sender={draft.assignee} size={24} />
              <span className="truncate">{draft.assignee.name}</span>
            </>
          )}
        </SelectValue>
      </SelectTrigger>
      <SelectContent>
        {draft.people.map((one) => (
          <SelectItem key={one.id} value={one.id}>
            <Face sender={one} size={24} />
            {one.name}
          </SelectItem>
        ))}
        {leftOut && !draft.written.personal && (
          <p className="max-w-64 px-2 py-1 text-xs text-muted-foreground">
            {leftOut}
          </p>
        )}
      </SelectContent>
    </Select>
  );
}

// A box as wide as what is written in it, where a Korean letter takes
// twice the room of a Latin one.
const widthOf = (label: string) => {
  const cells = [...label].reduce(
    (all, one) => all + (one.charCodeAt(0) > 0x2e7f ? 2 : 1),
    0,
  );
  return `${Math.max(9, cells + 1)}ch`;
};

// The answer buttons being written, one chip each.
export function ButtonLines({ draft }: { draft: Writing }) {
  const { t } = useEnv();
  const { buttons } = draft.written;
  return buttons.map((label, place) => (
    <AddedChip
      key={place}
      removeLabel={t("taskPages.draft.remove")}
      remove={() =>
        draft.write({ buttons: buttons.filter((_, at) => at !== place) })
      }
    >
      <input
        autoFocus
        value={label}
        maxLength={LABEL}
        aria-label={t("taskPages.draft.button")}
        placeholder={t("taskPages.draft.button")}
        className="max-w-full min-w-0 bg-transparent outline-none placeholder:text-muted-foreground"
        style={{ width: widthOf(label) }}
        onChange={(event) =>
          draft.write({
            buttons: buttons.map((was, at) =>
              at === place ? event.target.value : was,
            ),
          })
        }
        onKeyDown={(event) => draft.enter(event, false)}
      />
    </AddedChip>
  ));
}

export function AddButton({ draft }: { draft: Writing }) {
  const { t } = useEnv();
  return (
    <Chip
      aria-label={t("taskPages.draft.addButton")}
      disabled={draft.written.buttons.length >= BUTTONS}
      onClick={() => draft.write({ buttons: [...draft.written.buttons, ""] })}
    >
      <PlusIcon aria-hidden />
      {t("taskPages.draft.addButtonChip")}
    </Chip>
  );
}
