import { CheckIcon } from "lucide-react";

import { cn } from "../../lib/utils";
import { PersonChip, useEnv, useT } from "../env/env";
import type { PropDef, Span, Value } from "../port/model";
import { isSpan, peopleOf } from "./kinds";

export const STATUS_DOT: Record<string, string> = {
  planned: "bg-muted-foreground/40",
  doing: "bg-sky-500",
  waiting: "bg-amber-500",
  review: "bg-violet-500",
  done: "bg-emerald-500",
};

const OPTION_TONES = [
  "bg-sky-500/12 text-sky-700 dark:text-sky-300",
  "bg-violet-500/12 text-violet-700 dark:text-violet-300",
  "bg-emerald-500/12 text-emerald-700 dark:text-emerald-300",
  "bg-amber-500/14 text-amber-800 dark:text-amber-300",
  "bg-rose-500/12 text-rose-700 dark:text-rose-300",
];

export const optionTone = (def: PropDef, id: string) =>
  OPTION_TONES[
    Math.max(0, def.options?.findIndex((o) => o.id === id) ?? 0) %
      OPTION_TONES.length
  ];

export function useDayFormat() {
  const { lang } = useT();
  const one = (iso: string) => {
    const [y, m, d] = iso.slice(0, 10).split("-").map(Number);
    const time = iso.length > 10 ? iso.slice(11, 16) : "";
    const day = new Intl.DateTimeFormat(lang === "ko" ? "ko-KR" : "en-US", {
      month: "short",
      day: "numeric",
      weekday: "short",
    }).format(new Date(y, m - 1, d));
    return time ? `${day} ${time}` : day;
  };
  return (span: Span) => {
    if (!span.end || span.end === span.start) return one(span.start);
    const sameDay = span.start.slice(0, 10) === span.end.slice(0, 10);
    return sameDay && span.end.length > 10
      ? `${one(span.start)}–${span.end.slice(11, 16)}`
      : `${one(span.start)} → ${one(span.end)}`;
  };
}

// A value as it reads, without its editor.
export function ValueText({ def, value }: { def: PropDef; value: Value }) {
  const { t, titleOf } = useEnv();
  const dayText = useDayFormat();
  if (value === null || value === undefined || value === "") return null;
  switch (def.kind) {
    case "status":
      return (
        <span className="inline-flex items-center gap-1.5">
          <span
            className={cn("size-2 rounded-full", STATUS_DOT[String(value)])}
          />
          {t(`status.${value}` as "status.done")}
        </span>
      );
    case "person":
      return <PersonChip id={String(value)} />;
    case "people":
      return peopleOf(value).length ? (
        <span className="inline-flex flex-wrap items-center gap-x-2">
          {peopleOf(value).map((id) => (
            <PersonChip key={id} id={id} />
          ))}
        </span>
      ) : null;
    case "relation":
      return <span>{titleOf?.(String(value)) || t("untitled")}</span>;
    case "unknown":
      return (
        <span className="text-muted-foreground">
          {typeof value === "object" ? t("kind.unknown") : String(value)}
        </span>
      );
    case "date":
      return isSpan(value) ? <span>{dayText(value)}</span> : null;
    case "checkbox":
      return value ? <CheckIcon className="size-4" /> : null;
    case "select": {
      const option = def.options?.find((o) => o.id === value);
      return option ? (
        <span
          className={cn(
            "rounded px-1.5 py-px text-[0.8125rem]",
            optionTone(def, option.id),
          )}
        >
          {option.name}
        </span>
      ) : null;
    }
    default:
      return <span>{String(value)}</span>;
  }
}
