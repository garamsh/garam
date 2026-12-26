import { escapeHtml, safeHref } from "./caret";

// The words of one line, between the Markdown the server keeps and the
// inline HTML the editor writes in. Both directions are strings alone,
// so a port may use them where there is no DOM.

const escapeAttribute = (value: string) =>
  escapeHtml(value).replace(/"/g, "&quot;");

const ENTITIES: Record<string, string> = {
  nbsp: " ",
  lt: "<",
  gt: ">",
  quot: '"',
  "#39": "'",
  apos: "'",
  amp: "&",
};
// Each entity is read once, so words that spell one stay as they are.
const unescape = (text: string) =>
  text.replace(
    /&(nbsp|lt|gt|quot|#39|apos|amp);/g,
    (_, name: string) => ENTITIES[name],
  );

// A page's own address on the screens, and the page an address names.
export const pageHref = (id: string) => `#/p/${encodeURIComponent(id)}`;
export function pageOf(href: string): string | undefined {
  const id = /^#\/p\/(.+)$/.exec(href)?.[1];
  if (id === undefined) return undefined;
  try {
    return decodeURIComponent(id);
  } catch {
    return undefined;
  }
}

// A page or a person named in a line (ADR-0298), drawn as one piece
// that the caret goes around.
export const pageChip = (id: string, text: string) =>
  `<a href="${escapeAttribute(pageHref(id))}" data-chip="node" contenteditable="false">${escapeHtml(text)}</a>`;
export const personChip = (id: string, text: string) =>
  `<span data-chip="person" data-id="${escapeAttribute(id)}" contenteditable="false">${escapeHtml(text)}</span>`;

// Code first, since nothing in it is a mark; then a link, whose text
// and address may each hold one pair of brackets; then the marks.
const SPAN =
  /`([^`]+)`|\[((?:[^[\]]|\[[^[\]]*\])+)\]\(((?:[^()\s]|\([^()\s]*\))+)\)|\*\*([^]+?)\*\*|~~([^]+?)~~|(?<!\w)_([^]+?)_(?!\w)/;

const words = (text: string) => escapeHtml(text).replace(/ *\n/g, "<br>");

// A part of a line's Markdown as it is drawn: words, a chip in the
// place of a reference, or an element around further parts. `at` is
// where it starts in the Markdown.
type Part =
  | { kind: "words"; at: number; text: string }
  | { kind: "chip"; at: number; end: number; text: string; html: string }
  | { kind: "element"; open: string; close: string; parts: Part[] };

const element = (tag: string, parts: Part[], attributes = ""): Part => ({
  kind: "element",
  open: `<${tag}${attributes}>`,
  close: `</${tag}>`,
  parts,
});

function linkIn(all: string, text: string, to: string, at: number): Part {
  const reference = /^(node|person):(.+)$/.exec(to);
  if (reference)
    return {
      kind: "chip",
      at,
      end: at + all.length,
      text,
      html:
        reference[1] === "node"
          ? pageChip(reference[2], text)
          : personChip(reference[2], text),
    };
  // What an attribute may hold is written differently by browsers, so
  // the characters they differ on never get that far.
  const href = to.replace(/["<>]/g, encodeURIComponent);
  return safeHref(href)
    ? element(
        "a",
        partsIn(text, at + 1, false),
        ` href="${escapeAttribute(href)}"`,
      )
    : { kind: "words", at, text: all };
}

function partsIn(markdown: string, from = 0, links = true): Part[] {
  const out: Part[] = [];
  let at = from;
  let rest = markdown;
  while (rest) {
    const m = SPAN.exec(rest);
    if (!m) break;
    const [all, code, text, to, bold, struck, italic] = m;
    if (m.index) out.push({ kind: "words", at, text: rest.slice(0, m.index) });
    at += m.index;
    rest = rest.slice(m.index + all.length);
    if (code !== undefined)
      out.push(element("code", [{ kind: "words", at: at + 1, text: code }]));
    else if (text !== undefined)
      out.push(
        links ? linkIn(all, text, to, at) : { kind: "words", at, text: all },
      );
    else if (bold !== undefined)
      out.push(element("b", partsIn(bold, at + 2, links)));
    else if (struck !== undefined)
      out.push(element("s", partsIn(struck, at + 2, links)));
    else out.push(element("i", partsIn(italic, at + 1, links)));
    at += all.length;
  }
  if (rest) out.push({ kind: "words", at, text: rest });
  return out;
}

const draw = (parts: Part[]): string =>
  parts
    .map((p) =>
      p.kind === "words"
        ? words(p.text)
        : p.kind === "chip"
          ? p.html
          : p.open + draw(p.parts) + p.close,
    )
    .join("");

export const inlineIn = (markdown: string): string => draw(partsIn(markdown));

// The characters a line is drawn with, and where each run of them stands
// in its Markdown. A chip is one piece: any of its characters stands for
// the whole reference, from `at` to `end`.
export interface Run {
  text: string;
  at: number;
  end?: number;
}

export function runsIn(markdown: string): Run[] {
  const flat = (parts: Part[]): Run[] =>
    parts.flatMap((p) => {
      if (p.kind === "element") return flat(p.parts);
      if (p.kind === "chip") return [{ text: p.text, at: p.at, end: p.end }];
      // A break is drawn as no character, with the spaces before it.
      return [...p.text.matchAll(/(?:(?! *\n)[^])+/g)].map((m) => ({
        text: m[0],
        at: p.at + m.index,
      }));
    });
  return flat(partsIn(markdown));
}

const MARKS: Record<string, string> = {
  b: "**",
  strong: "**",
  i: "_",
  em: "_",
  s: "~~",
  strike: "~~",
  del: "~~",
  code: "`",
};

const TOKEN =
  /<(\/?)([a-z][\w-]*)((?:"[^"]*"|'[^']*'|[^"'>])*)>|<!--[^]*?-->|[^<]+|</gi;

const attribute = (attributes: string, name: string) => {
  const m = new RegExp(`\\s${name}="([^"]*)"`, "i").exec(attributes);
  return m ? unescape(m[1]) : undefined;
};

// The address of a link as Markdown holds it, or nothing for one that
// may not be followed.
function destination(tag: string, attributes: string): string | undefined {
  if (tag === "span") {
    const id = attribute(attributes, "data-id");
    return attribute(attributes, "data-chip") === "person" && id
      ? `person:${id}`
      : undefined;
  }
  const href = attribute(attributes, "href") ?? "";
  if (!safeHref(href)) return undefined;
  const page = pageOf(href);
  const to = page === undefined ? href : `node:${page}`;
  // Brackets that do not pair would end the address early.
  return /^(?:[^()\s]|\([^()\s]*\))+$/.test(to)
    ? to
    : to.replace(/[()\s]/g, (c) =>
        c === "(" ? "%28" : c === ")" ? "%29" : "%20",
      );
}

// A link of no words is none, and brackets in its words that do not
// pair would end them early.
const link = (text: string, to: string) =>
  text.trim() === ""
    ? text
    : `[${/^(?:[^[\]]|\[[^[\]]*\])+$/.test(text) ? text : text.replace(/[[\]]/g, "")}](${to})`;

// A line's words as Markdown, a line break in them as a newline.
export function inlineOut(html: string): string {
  let out = "";
  // What each open element ends with.
  const open: { tag: string; end: string; to?: string; at: number }[] = [];
  for (const m of html.matchAll(TOKEN)) {
    const [all, close, name, attributes] = m;
    if (name === undefined) {
      if (!all.startsWith("<!--")) out += unescape(all);
      continue;
    }
    const tag = name.toLowerCase();
    if (tag === "br") {
      out += "\n";
    } else if (close) {
      const at = open.findLastIndex((o) => o.tag === tag);
      if (at < 0) continue;
      const { end, to, at: from } = open.splice(at, 1)[0];
      out = to ? out.slice(0, from) + link(out.slice(from), to) : out + end;
    } else if (MARKS[tag]) {
      out += MARKS[tag];
      open.push({ tag, end: MARKS[tag], at: out.length });
    } else {
      const to =
        tag === "a" || tag === "span"
          ? destination(tag, attributes)
          : undefined;
      // A browser may set a line of its own apart as a block.
      if ((tag === "div" || tag === "p") && out && !out.endsWith("\n"))
        out += "\n";
      if (!attributes.endsWith("/"))
        open.push({ tag, end: "", to, at: out.length });
    }
  }
  // The last break holds the caret's place and is none of the words.
  return out.replace(/\n$/, "");
}
