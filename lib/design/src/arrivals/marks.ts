// What the reader may mark a line with, and when a row put off comes
// back.
import {
  CheckIcon,
  ClockIcon,
  MailIcon,
  SunriseIcon,
  Undo2Icon,
} from "lucide-react";

import type { RowAction } from "../inbox/row";
import { type Group, open, putOff } from "./group";
import type { InboxRow } from "./model";
import type { Marks } from "./port";
import type { Word } from "./words";

const MORNING = 9;

/** Nine tomorrow morning, or nine next Monday, on the reader's clock. */
export function laterTime(when: "tomorrow" | "nextWeek", now = new Date()) {
  const days = when === "tomorrow" ? 1 : (8 - now.getDay()) % 7 || 7;
  return new Date(
    now.getFullYear(),
    now.getMonth(),
    now.getDate() + days,
    MORNING,
  ).toISOString();
}

// The menu of one line. A line with an open question is not put away.
export function marksOf(
  group: Group,
  done: boolean,
  t: (word: Word) => string,
  mark: (rows: readonly InboxRow[], marks: Marks) => void,
): RowAction[] {
  const action = (
    word: Word,
    icon: RowAction["icon"],
    marks: () => Marks,
  ): RowAction => ({
    key: word,
    label: t(word),
    icon,
    run: () => mark(group.rows, marks()),
  });
  const unread = action("arrivals.menu.unread", MailIcon, () => ({
    read: false,
  }));
  if (done)
    return group.rows.some((row) => row.done)
      ? [
          action("arrivals.menu.undone", Undo2Icon, () => ({ done: false })),
          unread,
        ]
      : [unread];
  return [
    ...(group.rows.some(open)
      ? []
      : [
          action("arrivals.menu.done", CheckIcon, () => ({
            done: true,
            read: true,
          })),
        ]),
    ...(group.rows.some(putOff)
      ? [action("arrivals.menu.now", SunriseIcon, () => ({ later: "" }))]
      : [
          action("arrivals.menu.tomorrow", ClockIcon, () => ({
            later: laterTime("tomorrow"),
          })),
          action("arrivals.menu.nextWeek", ClockIcon, () => ({
            later: laterTime("nextWeek"),
          })),
        ]),
    unread,
  ];
}
