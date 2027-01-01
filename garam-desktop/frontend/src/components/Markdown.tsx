import { Mentions } from "@garam/design/arrivals/said";
import type { Reference } from "@garam/design/lib/references";
import { Check, Copy } from "lucide-react";
import { Lexer, type Token, type Tokens } from "marked";
import { createContext, type ReactNode, useContext, useState } from "react";

import { useT } from "../i18n";
import { LinkOpener } from "../lib/linkOpener";

// Draws a Cowork reference (ADR-0298) as a chip.
type Chip = (reference: Reference) => ReactNode;

// A body as Markdown. The text is parsed into tokens and each becomes
// an element; a body's HTML is shown as the text it is and never
// becomes markup, so there is nothing to sanitize afterwards. Where chip
// is given, a link to `node:` or `person:` is drawn by it. A page is a
// document of its own, whose headings stand apart from its text by
// size; a message's stay the size of its text. Where mentions is given,
// a mention stands out in the words outside code.
export function Markdown({
  text,
  chip,
  page,
  mentions,
}: {
  text: string;
  chip?: Chip;
  page?: boolean;
  mentions?: boolean;
}) {
  return (
    <Mentioning.Provider value={!!mentions}>
      <div className="flex flex-col gap-2 break-words">
        {blocks(Lexer.lex(text, { gfm: true, breaks: true }), chip, page)}
      </div>
    </Mentioning.Provider>
  );
}

const Mentioning = createContext(false);

function Words({ text }: { text: string }) {
  return useContext(Mentioning) ? <Mentions text={text} /> : text;
}

// A body's words on one line, without the marks Markdown sets.
export function plainText(text: string): string {
  const words = (tokens: Token[]): string =>
    tokens
      .map((token) => {
        if (token.type === "list") {
          return (token as Tokens.List).items
            .map((item) => words(item.tokens))
            .join(" ");
        }
        if (token.type === "heading" || token.type === "paragraph") {
          return `${words(token.tokens ?? [])} `;
        }
        if ("tokens" in token && token.tokens) return words(token.tokens);
        if (token.type === "space" || token.type === "br") return " ";
        return "text" in token ? String(token.text) : token.raw;
      })
      .join("");
  return words(Lexer.lex(text, { gfm: true, breaks: true }))
    .replace(/\s+/g, " ")
    .trim();
}

// The reference a link is, if it is one.
const referenceOf = (link: Tokens.Link): Reference | undefined => {
  const m = /^(node|person):(\S+)$/.exec(link.href.trim());
  if (!m) return undefined;
  const kind = m[1] as Reference["kind"];
  return {
    kind,
    id: m[2],
    name: kind === "person" ? link.text.replace(/^@/, "") : link.text,
  };
};

// Only these reach an href; any other scheme is shown as plain text.
const linkable = (href: string) => /^(https?:|mailto:)/i.test(href.trim());

// A link that leaves the app. The words are whoever wrote the body's, so
// where they are not the address itself, the link says where it goes.
function Outside({
  href,
  text,
  children,
}: {
  href: string;
  text: string;
  children: ReactNode;
}) {
  const open = useContext(LinkOpener);
  const spelled = [text, `mailto:${text}`, `http://${text}`].includes(href);
  return (
    <a
      href={href}
      title={spelled ? undefined : href}
      rel="noopener noreferrer"
      className="underline underline-offset-2"
      onClick={(event) => {
        event.preventDefault();
        open(href.trim());
      }}
    >
      {children}
    </a>
  );
}

function inline(tokens: Token[] | undefined, chip?: Chip): ReactNode[] {
  return (tokens ?? []).map((token, index) => {
    switch (token.type) {
      case "strong":
        return <strong key={index}>{inline(token.tokens, chip)}</strong>;
      case "em":
        return <em key={index}>{inline(token.tokens, chip)}</em>;
      case "del":
        return <del key={index}>{inline(token.tokens, chip)}</del>;
      case "codespan":
        return (
          <code key={index} className="rounded bg-muted px-1 py-0.5 text-xs">
            {(token as Tokens.Codespan).text}
          </code>
        );
      case "br":
        return <br key={index} />;
      case "link": {
        const link = token as Tokens.Link;
        const reference = chip && referenceOf(link);
        if (reference) return <span key={index}>{chip(reference)}</span>;
        return linkable(link.href) ? (
          <Outside key={index} href={link.href} text={link.text}>
            {inline(link.tokens, chip)}
          </Outside>
        ) : (
          <span key={index}>{inline(link.tokens, chip)}</span>
        );
      }
      case "image":
        return <span key={index}>{(token as Tokens.Image).text}</span>;
      case "escape":
      case "text": {
        const text = token as Tokens.Text;
        return text.tokens ? (
          <span key={index}>{inline(text.tokens, chip)}</span>
        ) : (
          <span key={index}>
            <Words text={text.text} />
          </span>
        );
      }
      default:
        // html and anything else: the source text, as text.
        return <span key={index}>{token.raw}</span>;
    }
  });
}

function Code({ text }: { text: string }) {
  const t = useT();
  const [copied, setCopied] = useState(false);
  return (
    <div className="relative">
      <pre className="overflow-x-auto rounded-md border bg-muted p-3 pr-10 text-xs">
        <code>{text}</code>
      </pre>
      <button
        type="button"
        aria-label={t("markdown.copyCode")}
        className="absolute top-1.5 right-1.5 rounded p-1 text-muted-foreground hover:text-foreground"
        onClick={() => {
          // A copy that throws at once and one that is refused later
          // both leave the icon as it was.
          void new Promise<void>((resolve) => {
            resolve(navigator.clipboard?.writeText(text));
          }).then(
            () => {
              setCopied(true);
              setTimeout(() => setCopied(false), 1500);
            },
            () => setCopied(false),
          );
        }}
      >
        {copied ? <Check size={14} /> : <Copy size={14} />}
      </button>
    </div>
  );
}

// A page's headings are told apart by size, a step lighter than the
// screen's own title (the UI review's choice S9·3).
const pageHeadings = [
  "mt-4 text-[1.4375rem] leading-snug font-[550] tracking-tight",
  "mt-3 text-lg leading-snug font-[550]",
  "mt-2 text-base font-semibold",
  "mt-1 text-sm font-semibold",
  "text-sm font-medium",
  "text-sm font-medium",
];

const headings = [
  "text-base font-semibold",
  "text-base font-semibold",
  "text-sm font-semibold",
  "text-sm font-semibold",
  "text-sm font-medium",
  "text-sm font-medium",
];

function blocks(tokens: Token[], chip?: Chip, page?: boolean): ReactNode[] {
  return tokens.flatMap((token, index): ReactNode[] => {
    switch (token.type) {
      case "space":
        return [];
      case "heading": {
        const heading = token as Tokens.Heading;
        const Tag = `h${heading.depth}` as "h1";
        return [
          <Tag
            key={index}
            className={(page ? pageHeadings : headings)[heading.depth - 1]}
          >
            {inline(heading.tokens, chip)}
          </Tag>,
        ];
      }
      case "paragraph":
        return [
          <p key={index}>{inline((token as Tokens.Paragraph).tokens, chip)}</p>,
        ];
      case "text": {
        const text = token as Tokens.Text;
        return [<p key={index}>{inline(text.tokens ?? [token], chip)}</p>];
      }
      case "code":
        return [<Code key={index} text={(token as Tokens.Code).text} />];
      case "blockquote":
        return [
          <blockquote
            key={index}
            className="flex flex-col gap-2 border-l-2 pl-3 text-muted-foreground"
          >
            {blocks((token as Tokens.Blockquote).tokens, chip, page)}
          </blockquote>,
        ];
      case "hr":
        return [<hr key={index} />];
      case "list": {
        const list = token as Tokens.List;
        const Tag = list.ordered ? "ol" : "ul";
        return [
          <Tag
            key={index}
            start={list.ordered && list.start !== "" ? list.start : undefined}
            className={`flex flex-col gap-1 pl-5 ${list.ordered ? "list-decimal" : "list-disc"}`}
          >
            {list.items.map((item, at) =>
              // A task's box stands where the bullet would, on the
              // line of its text.
              item.task ? (
                <li key={at} className="-ml-5 flex list-none gap-2">
                  <input
                    type="checkbox"
                    checked={item.checked}
                    disabled
                    className="mt-[0.3em] size-3.5 shrink-0"
                  />
                  <div className="flex min-w-0 flex-col gap-1">
                    {blocks(item.tokens, chip, page)}
                  </div>
                </li>
              ) : (
                <li key={at}>{blocks(item.tokens, chip, page)}</li>
              ),
            )}
          </Tag>,
        ];
      }
      case "table": {
        const table = token as Tokens.Table;
        return [
          <div key={index} className="overflow-x-auto">
            <table className="border-collapse text-xs">
              <thead>
                <tr>
                  {table.header.map((cell, at) => (
                    <th
                      key={at}
                      className="border px-2 py-1 text-left font-medium"
                      style={{ textAlign: table.align[at] ?? undefined }}
                    >
                      {inline(cell.tokens, chip)}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {table.rows.map((row, at) => (
                  <tr key={at}>
                    {row.map((cell, to) => (
                      <td
                        key={to}
                        className="border px-2 py-1"
                        style={{ textAlign: table.align[to] ?? undefined }}
                      >
                        {inline(cell.tokens, chip)}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>,
        ];
      }
      default:
        // html and anything else: the source text, as text.
        return [<p key={index}>{token.raw}</p>];
    }
  });
}
