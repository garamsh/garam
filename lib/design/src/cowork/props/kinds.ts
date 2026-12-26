import type { Kind, Span, Value } from "../port/model";

// The kinds a property may be made of. A relation is the server's own
// (a meeting's room), and no sheet defines one.
export const KINDS: Kind[] = [
  "text",
  "status",
  "person",
  "people",
  "date",
  "select",
  "number",
  "checkbox",
];

export const isSpan = (v: Value | undefined): v is Span =>
  typeof v === "object" && v !== null && "start" in v;

export const peopleOf = (v: Value | undefined): string[] =>
  Array.isArray(v) ? v : typeof v === "string" && v ? [v] : [];

// The kind a property's name suggests, so adding one asks for a name
// alone; the kind can be changed before it is made.
export function kindFromName(name: string): Kind {
  const n = name.toLowerCase();
  const has = (...words: string[]) => words.some((w) => n.includes(w));
  if (has("상태", "진행", "status", "state")) return "status";
  if (
    has("담당", "사람", "참석", "작성자", "assignee", "owner", "person", "who")
  )
    return "person";
  if (has("날짜", "마감", "기한", "일정", "언제", "date", "due", "when", "day"))
    return "date";
  if (has("완료", "체크", "확인", "done", "check")) return "checkbox";
  if (
    has(
      "수",
      "금액",
      "점수",
      "개수",
      "number",
      "count",
      "price",
      "points",
      "cost",
    )
  )
    return "number";
  if (has("분류", "종류", "태그", "구분", "tag", "type", "category", "kind"))
    return "select";
  return "text";
}

// The first and last day (`YYYY-MM-DD`) a date value covers.
export const spanDays = (v: Value | undefined): [string, string] | null =>
  isSpan(v) ? [v.start.slice(0, 10), (v.end ?? v.start).slice(0, 10)] : null;

// A day as `YYYY-MM-DD`, in the viewer's own calendar.
export const isoDay = (d: Date) =>
  `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(
    d.getDate(),
  ).padStart(2, "0")}`;

// Whether a property says anything on a page: an unticked box does, an
// empty list does not.
export const hasValue = (value: Value | undefined) =>
  value !== undefined &&
  value !== null &&
  value !== "" &&
  !(Array.isArray(value) && value.length === 0);
