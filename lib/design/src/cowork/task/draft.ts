import type { NewTask, TaskDraft } from "../port/model";

// The limits of ADR-0377 decision 4, which lib/cowork's Question.Check
// holds a question to.
export const MAX_TITLE = 100;
export const MAX_QUESTION = 200;
export const MAX_BUTTONS = 6;
export const MAX_LABEL = 40;
export const MAX_ANSWER = 2000;

// A text's length as garam counts it: in characters, and not in the
// UTF-16 units a string's own length has.
export const lengthOf = (text: string) => [...text].length;

export const cut = (text: string, most: number) =>
  [...text].slice(0, most).join("");

// Why a draft cannot be sent.
export type Problem =
  | "empty"
  | "titleLong"
  | "askSelf"
  | "questionEmpty"
  | "questionLong"
  | "buttonsMany"
  | "labelEmpty"
  | "labelLong"
  | "labelTwice"
  | "primaryTwice";

// The first thing that keeps the draft from being sent by `maker`, or
// nothing. With a button its text is a question, and without one the
// task's body.
export function problemOf(
  draft: Pick<TaskDraft, "title" | "text" | "buttons" | "assignee">,
  maker: string,
): Problem | undefined {
  const { title, text, buttons, assignee } = draft;
  if (!title.trim() && !text.trim()) return "empty";
  if (lengthOf(title) > MAX_TITLE) return "titleLong";
  if (!buttons.length) return undefined;
  if (assignee === maker) return "askSelf";
  if (!text.trim()) return "questionEmpty";
  if (lengthOf(text) > MAX_QUESTION) return "questionLong";
  if (buttons.length > MAX_BUTTONS) return "buttonsMany";
  const labels = buttons.map((b) => b.label.trim());
  if (labels.includes("")) return "labelEmpty";
  if (labels.some((l) => lengthOf(l) > MAX_LABEL)) return "labelLong";
  if (new Set(labels).size < labels.length) return "labelTwice";
  if (buttons.filter((b) => b.kind === "primary").length > 1)
    return "primaryTwice";
  return undefined;
}

// The task a draft is sent as, under the page it was written on.
export const taskOf = (draft: TaskDraft): NewTask => ({
  title: draft.title.trim(),
  assignee: draft.assignee,
  parent: draft.page,
  ...(draft.origin && { origin: draft.origin }),
  ...(draft.buttons.length
    ? {
        ask: {
          text: draft.text.trim(),
          buttons: draft.buttons.map((b) => ({
            ...b,
            label: b.label.trim(),
          })),
        },
      }
    : draft.text.trim() && { body: draft.text }),
});
