import { CalendarIcon } from "lucide-react";

import { Chip } from "../components/compose-window";
import { DateField } from "../ui/date-field";
import { useEnv } from "./env";

// The day of a due date in this PC's time: one written with a time is
// of the day it falls on here.
const dayOf = (due: string) => {
  if (due.length <= 10) return due;
  const at = new Date(due);
  const two = (n: number) => String(n).padStart(2, "0");
  return `${at.getFullYear()}-${two(at.getMonth() + 1)}-${two(at.getDate())}`;
};

/** The day a task is due, picked from a month. */
export function DueField({
  value,
  onChange,
  disabled,
}: {
  // Empty where none is set.
  value: string;
  onChange: (day: string) => void;
  disabled?: boolean;
}) {
  const { t, language, due } = useEnv();
  return (
    <DateField
      value={dayOf(value)}
      onChange={onChange}
      language={language}
      words={{
        none: t("taskPages.draft.noDue"),
        prevMonth: t("taskPages.draft.prevMonth"),
        nextMonth: t("taskPages.draft.nextMonth"),
        clear: t("taskPages.draft.clearDue"),
      }}
      trigger={
        value ? (
          <button
            type="button"
            disabled={disabled}
            className="flex items-center gap-1.75"
          >
            <CalendarIcon
              aria-hidden
              className="size-4 text-muted-foreground"
            />
            {due(value)}
          </button>
        ) : (
          <Chip disabled={disabled}>
            <CalendarIcon aria-hidden />
            {t("taskPages.draft.due")}
          </Chip>
        )
      }
    />
  );
}
