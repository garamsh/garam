import type { ReactNode } from "react";

import type { FinishedTask } from "../core/place";

type Link = NonNullable<FinishedTask["links"]>[number];

interface Span {
  from: number;
  to: number;
  link: Link;
}

const WORD = /[\p{L}\p{N}]/u;

// find is where words stand whole in text, outside every taken span,
// ignoring case: "PR #40" does not stand in "PR #409".
function find(text: string, words: string, taken: Span[]) {
  const hay = text.toLowerCase();
  const needle = words.toLowerCase();
  for (
    let from = hay.indexOf(needle);
    needle && from >= 0;
    from = hay.indexOf(needle, from + 1)
  ) {
    const to = from + needle.length;
    const inside =
      (WORD.test(needle[0]!) && WORD.test(hay[from - 1] ?? "")) ||
      (WORD.test(needle.at(-1)!) && WORD.test(hay[to] ?? ""));
    if (!inside && taken.every((s) => to <= s.from || from >= s.to)) {
      return { from, to };
    }
  }
  return undefined;
}

// The words of a finished task, said once: a link whose title or
// address stands in the summary makes those words the link, and any
// other follows the summary.
export function TaskSummary({
  summary,
  links,
  openLink,
}: {
  summary: string;
  links?: FinishedTask["links"];
  openLink: (url: string) => void;
}) {
  const spans: Span[] = [];
  const after: Link[] = [];
  for (const link of links ?? []) {
    const at =
      find(summary, link.title || link.url, spans) ??
      find(summary, link.url, spans);
    if (at) spans.push({ ...at, link });
    else after.push(link);
  }
  const anchor = (link: Link, words: string, className = "") => (
    <a
      key={link.url}
      href={link.url}
      onClick={(event) => {
        event.preventDefault();
        openLink(link.url);
      }}
      className={`font-semibold underline-offset-4 hover:underline ${className}`}
    >
      {words}
    </a>
  );
  const parts: ReactNode[] = [];
  let done = 0;
  for (const { from, to, link } of spans.sort((a, b) => a.from - b.from)) {
    parts.push(
      summary.slice(done, from),
      anchor(link, summary.slice(from, to)),
    );
    done = to;
  }
  parts.push(summary.slice(done));
  return (
    <>
      {parts}
      {after.map((link) => anchor(link, link.title || link.url, "ml-2"))}
    </>
  );
}
