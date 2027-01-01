import { type FocusEvent, type KeyboardEvent } from "react";

import { type HeldAbout, useHeldAct } from "../hooks/use-held";

import { Button } from "../ui/button";
import { Input } from "../ui/input";
import { Textarea } from "../ui/textarea";
import { useEnv } from "./env";
import type { TaskDetail } from "./model";

// A task's title and words as they are being rewritten, over the task
// as it was when the writing began.
export interface Writing {
  over: TaskDetail;
  title: string;
  text: string;
}

export const begin = (task: TaskDetail): Writing => ({
  over: task,
  title: task.title,
  text: task.text ?? "",
});

// What was rewritten, each absent where it was not.
export function rewritten({ over, title, text }: Writing) {
  return {
    ...(title.trim() !== over.title && { title: title.trim() }),
    ...(text.trim() !== (over.text ?? "").trim() && { text: text.trim() }),
  };
}

export const isRewritten = (writing: Writing) =>
  Object.keys(rewritten(writing)).length > 0;

// Whether a key is the input method's, as the Escape that drops a
// half-built syllable is.
export const composing = (event: KeyboardEvent) =>
  event.nativeEvent.isComposing || event.keyCode === 229;

// A box opened on words already written takes the caret after them.
export const caretAtEnd = ({
  currentTarget: box,
}: FocusEvent<HTMLInputElement | HTMLTextAreaElement>) =>
  box.setSelectionRange(box.value.length, box.value.length);

// The title and the words in boxes. What did not go stays in them.
export function EditWords({
  about,
  writing,
  write,
  save,
  saved,
  cancel,
}: {
  // What the saving is held under, so a page come back to knows of it.
  about: HeldAbout;
  writing: Writing;
  write: (next: Writing) => void;
  save: (writing: Writing) => Promise<void>;
  saved: () => void;
  cancel: () => void;
}) {
  const { t, why } = useEnv();
  const [acting, act, forget] = useHeldAct(about);
  const sending = !!acting.busy;
  const ready = !sending && isRewritten(writing) && writing.title.trim() !== "";
  const submit = () => {
    if (ready) act(() => save(writing).then(saved), why);
  };
  // What is on its way may still be saved, so it is not cancelled.
  const stop = () => {
    if (sending) return;
    forget();
    cancel();
  };
  return (
    <form
      className="mb-4 flex flex-col gap-2"
      onSubmit={(event) => {
        event.preventDefault();
        submit();
      }}
      onKeyDown={(event) => {
        if (event.key !== "Escape" || composing(event)) return;
        event.preventDefault();
        stop();
      }}
    >
      <Input
        aria-label={t("taskPages.draft.title")}
        autoFocus
        onFocus={caretAtEnd}
        value={writing.title}
        readOnly={sending}
        className="h-11 rounded-row px-3 text-2xl leading-10 font-title md:text-2xl"
        onChange={(event) => write({ ...writing, title: event.target.value })}
      />
      <Textarea
        aria-label={t("taskPages.draft.text")}
        placeholder={t("taskPages.draft.text")}
        value={writing.text}
        readOnly={sending}
        className="min-h-32 rounded-row px-3 text-read leading-7"
        onChange={(event) => write({ ...writing, text: event.target.value })}
      />
      {acting.failure && (
        <p role="alert" className="text-sm text-danger">
          {acting.failure}
        </p>
      )}
      <div className="flex justify-end gap-2">
        <Button
          type="button"
          variant="ghost"
          className="h-9 rounded-row px-3 text-sm"
          disabled={sending}
          onClick={stop}
        >
          {t("taskPages.cancel")}
        </Button>
        <Button
          type="submit"
          className="h-9 rounded-row px-3 text-sm"
          disabled={!ready}
          aria-busy={sending}
        >
          {t("taskPages.save")}
        </Button>
      </div>
    </form>
  );
}
