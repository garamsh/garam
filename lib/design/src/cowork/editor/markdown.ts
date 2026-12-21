import { escapeHtml, safeHref } from "./caret";
import type { Block, BlockType } from "../port/model";
import { block } from "./blocks";

// A page's body as the server keeps it: one Markdown text (garam-server
// ADR 0356 decision 8, a Y.Text). The editor's lines are a view of that
// text, and these two functions are the whole of the mapping. Who wrote
// a line has no place in it: that mark is the prototype's alone.

const INLINE_OUT: [RegExp, string][] = [
  [/<b>|<strong>/g, "**"],
  [/<\/b>|<\/strong>/g, "**"],
  [/<i>|<em>/g, "_"],
  [/<\/i>|<\/em>/g, "_"],
  [/<s>|<strike>/g, "~~"],
  [/<\/s>|<\/strike>/g, "~~"],
  [/<code>/g, "`"],
  [/<\/code>/g, "`"],
  [/<br\s*\/?>/g, ""],
  [/&nbsp;/g, " "],
  [/&lt;/g, "<"],
  [/&gt;/g, ">"],
  [/&amp;/g, "&"],
];

const inlineOut = (html: string) =>
  INLINE_OUT.reduce(
    (text, [pattern, mark]) => text.replace(pattern, mark),
    html.replace(/<a href="([^"]*)"[^>]*>(.*?)<\/a>/g, "[$2]($1)"),
  ).replace(/<[^>]+>/g, "");

const inlineIn = (text: string) =>
  escapeHtml(text)
    .replace(/\*\*(.+?)\*\*/g, "<b>$1</b>")
    .replace(/~~(.+?)~~/g, "<s>$1</s>")
    .replace(/`(.+?)`/g, "<code>$1</code>")
    .replace(/\[(.+?)\]\(([^)\s]+)\)/g, (all, text: string, href: string) =>
      safeHref(href) ? `<a href="${href}">${text}</a>` : all,
    )
    .replace(/(^|[^\w])_(.+?)_(?!\w)/g, "$1<i>$2</i>");

export function toMarkdown(
  blocks: Block[],
  title: (id: string) => string,
): string {
  let n = 0;
  return blocks
    .map((b) => {
      n = b.type === "number" ? n + 1 : 0;
      const text = inlineOut(b.text);
      switch (b.type) {
        case "h1":
          return `# ${text}`;
        case "h2":
          return `## ${text}`;
        case "h3":
          return `### ${text}`;
        case "bullet":
          return `- ${text}`;
        case "number":
          return `${n}. ${text}`;
        case "todo":
          return `- [${b.checked ? "x" : " "}] ${text}`;
        case "quote":
          return `> ${text}`;
        case "divider":
          return "---";
        case "page":
          return `[${title(b.ref ?? "")}](node:${b.ref})`;
        case "bot":
          return `<!-- bot ${b.bot?.who}: ${b.bot?.ask} -->`;
        case "canvas":
          return `<!-- canvas ${b.strokes?.length ?? 0} strokes -->`;
        case "table":
          return (b.rows ?? [])
            .flatMap((r, i) => [
              `| ${r.join(" | ")} |`,
              ...(i === 0 ? [`|${r.map(() => " --- |").join("")}`] : []),
            ])
            .join("\n");
        case "file":
          return `[${b.file?.name ?? ""}](file:${b.id})`;
        default:
          return text;
      }
    })
    .join("\n");
}

const LINE: [RegExp, BlockType, ((m: RegExpMatchArray) => Partial<Block>)?][] =
  [
    [/^###\s(.*)$/, "h3"],
    [/^##\s(.*)$/, "h2"],
    [/^#\s(.*)$/, "h1"],
    [/^-\s\[( |x)\]\s(.*)$/, "todo", (m) => ({ checked: m[1] === "x" })],
    [/^[-*]\s(.*)$/, "bullet"],
    [/^\d+[.)]\s(.*)$/, "number"],
    [/^>\s(.*)$/, "quote"],
  ];

export function fromMarkdown(md: string, by: string): Block[] {
  const lines = md.replace(/\r/g, "").split("\n");
  const out: Block[] = [];
  for (const line of lines) {
    if (/^---+$/.test(line.trim())) {
      out.push(block("divider", by));
      continue;
    }
    const link = line.match(/^\[(.*)\]\(node:([^)]+)\)$/);
    if (link) {
      out.push(block("page", by, "", { ref: link[2] }));
      continue;
    }
    if (/^<!-- bot .*-->$/.test(line)) continue;
    let made: Block | undefined;
    for (const [pattern, type, extra] of LINE) {
      const m = line.match(pattern);
      if (m) {
        made = block(type, by, inlineIn(m[m.length - 1]), extra?.(m) ?? {});
        break;
      }
    }
    out.push(made ?? block("p", by, inlineIn(line)));
  }
  return out.length ? out : [block("p", by)];
}
