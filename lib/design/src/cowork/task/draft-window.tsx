import { ChevronDownIcon, XIcon } from "lucide-react";
import { useState } from "react";

import { Button } from "../../ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "../../ui/dropdown-menu";
import { Input } from "../../ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "../../ui/select";
import { Textarea } from "../../ui/textarea";
import { PersonChip, useEnv } from "../env/env";
import {
  BUTTON_KINDS,
  type ButtonKind,
  type TaskButton,
  type TaskDraft,
} from "../port/model";
import type { Refusal } from "../port/port";
import { type Opener, SmallWindow } from "../window/small-window";
import { MAX_BUTTONS, problemOf } from "./draft";
import { useTaskEnv } from "./env";

// A new task as it is written: a title, whom it is for, one box of text
// and the buttons of an answer. With a button the text is the question
// the task asks, and with none it is the task's body.
export function DraftWindow({
  draft,
  opener,
  keep,
  discard,
  send,
  sending,
  failed,
  unkept,
  close,
}: {
  draft: TaskDraft;
  opener: Opener;
  keep: (draft: TaskDraft) => void;
  discard: () => void;
  send: (draft: TaskDraft) => Promise<void>;
  // Whether it is on its way, from this window or one before it.
  sending: boolean;
  // Why it was not sent when it was last tried, from either too.
  failed?: Refusal;
  // Whether this device could not keep it.
  unkept: boolean;
  close: () => void;
}) {
  const { t } = useTaskEnv();
  const { people, viewer } = useEnv();
  // What is missing is said once the person asks to send it, and what
  // is too much at once.
  const [asked, setAsked] = useState(false);
  const problem = problemOf(draft, viewer);
  const told =
    problem &&
    (asked || !["empty", "questionEmpty", "labelEmpty"].includes(problem))
      ? problem
      : undefined;

  const { buttons } = draft;
  const set = (change: Partial<TaskDraft>) => keep({ ...draft, ...change });
  const setButton = (at: number, change: Partial<TaskButton>) =>
    set({
      buttons: buttons.map((b, i) => (i === at ? { ...b, ...change } : b)),
    });
  const go = () => {
    setAsked(true);
    if (problem || sending) return;
    void send(draft);
  };

  return (
    <SmallWindow label={t("task.new")} opener={opener} close={close}>
      <div className="flex items-center text-muted-foreground">
        <span className="flex-1">{t("task.new")}</span>
        <Button
          variant="ghost"
          size="sm"
          disabled={sending}
          onClick={discard}
          className="-mr-2 touch:h-11"
        >
          {t("task.discard")}
        </Button>
      </div>
      <Input
        autoFocus
        value={draft.title}
        readOnly={sending}
        placeholder={t("task.title")}
        aria-label={t("task.title")}
        onChange={(e) => set({ title: e.target.value })}
        className="font-semibold touch:h-11"
      />
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button
            variant="ghost"
            disabled={sending}
            title={t("task.assignee")}
            className="-ml-2 self-start touch:h-11"
          >
            <span className="sr-only">{t("task.assignee")}</span>
            <PersonChip id={draft.assignee} />
            <ChevronDownIcon className="text-muted-foreground" />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start" className="w-auto min-w-44">
          {people.map((p) => (
            <DropdownMenuItem
              key={p.id}
              onSelect={() => set({ assignee: p.id })}
            >
              <PersonChip id={p.id} />
            </DropdownMenuItem>
          ))}
        </DropdownMenuContent>
      </DropdownMenu>
      <Textarea
        value={draft.text}
        readOnly={sending}
        placeholder={t("task.text")}
        aria-label={t("task.text")}
        onChange={(e) => set({ text: e.target.value })}
        className="resize-none"
      />
      {buttons.length > 0 && (
        <div className="flex flex-col gap-2">
          <p className="text-xs text-muted-foreground">{t("task.buttons")}</p>
          {buttons.map((b, i) => (
            // A button has no name of its own but its place.
            <div key={i} className="flex items-center gap-2">
              <Input
                value={b.label}
                readOnly={sending}
                aria-label={t("task.button", { n: i + 1 })}
                placeholder={t("task.button", { n: i + 1 })}
                onChange={(e) => setButton(i, { label: e.target.value })}
                className="flex-1 touch:h-11"
              />
              <Select
                value={b.kind}
                disabled={sending}
                onValueChange={(kind: ButtonKind) => setButton(i, { kind })}
              >
                <SelectTrigger
                  aria-label={t("task.buttonKind", { n: i + 1 })}
                  className="w-24 touch:h-11!"
                >
                  <SelectValue />
                </SelectTrigger>
                <SelectContent position="popper">
                  {BUTTON_KINDS.map((kind) => (
                    <SelectItem key={kind} value={kind}>
                      {t(`button.${kind}`)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <Button
                variant="ghost"
                size="icon-sm"
                disabled={sending}
                aria-label={t("task.removeButton", { n: i + 1 })}
                onClick={() =>
                  set({ buttons: buttons.filter((_, at) => at !== i) })
                }
                className="text-muted-foreground touch:size-11"
              >
                <XIcon />
              </Button>
            </div>
          ))}
        </div>
      )}
      {buttons.length < MAX_BUTTONS ? (
        <Button
          variant="ghost"
          size="sm"
          disabled={sending}
          onClick={() =>
            set({ buttons: [...buttons, { label: "", kind: "default" }] })
          }
          className="-ml-2 self-start text-muted-foreground touch:h-11"
        >
          {t("task.addButton")}
        </Button>
      ) : (
        <p className="text-xs text-muted-foreground">
          {t("task.problem.buttonsMany")}
        </p>
      )}
      {told && (
        <p role="alert" className="text-xs text-destructive">
          {t(`task.problem.${told}`)}
        </p>
      )}
      {failed && !told && (
        <p role="alert" className="text-xs text-destructive">
          {/* The task may have been made all the same. */}
          {t(failed === "offline" ? "task.unsure" : `task.failed.${failed}`)}
        </p>
      )}
      {sending && (
        <p role="status" className="text-xs text-muted-foreground">
          {t("task.sending")}
        </p>
      )}
      {unkept && (
        <p role="status" className="text-xs text-muted-foreground">
          {t("task.unkept")}
        </p>
      )}
      <Button
        // A task is someone's: with nobody picked there is none to send.
        disabled={sending || !draft.assignee}
        aria-disabled={problem ? true : undefined}
        onClick={go}
        className="w-full bg-foreground text-background hover:bg-foreground/85 touch:h-11"
      >
        {t("task.send")}
      </Button>
    </SmallWindow>
  );
}
