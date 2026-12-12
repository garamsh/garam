import { Check, Copy } from "lucide-react";
import { Lexer, type Token, type Tokens } from "marked";
import { type ReactNode, useState } from "react";

import { useT } from "./i18n";

// A body as Markdown. The text is parsed into tokens and each becomes
// an element; a body's HTML is shown as the text it is and never
// becomes markup, so there is nothing to sanitize afterwards.
export function Markdown({ text }: { text: string }) {
  return (
    <div className="flex flex-col gap-2 break-words">
      {blocks(Lexer.lex(text, { gfm: true, breaks: true }))}
    </div>
  );
}

// Only these reach an href; any other scheme is shown as plain text.
const linkable = (href: string) => /^(https?:|mailto:)/i.test(href.trim());

function inline(tokens: Token[] | undefined): ReactNode[] {
  return (tokens ?? []).map((token, index) => {
    switch (token.type) {
      case "strong":
        return <strong key={index}>{inline(token.tokens)}</strong>;
      case "em":
        return <em key={index}>{inline(token.tokens)}</em>;
      case "del":
        return <del key={index}>{inline(token.tokens)}</del>;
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
        return linkable(link.href) ? (
          <a
            key={index}
            href={link.href}
            target="_blank"
            rel="noopener noreferrer"
            className="underline underline-offset-2"
          >
            {inline(link.tokens)}
          </a>
        ) : (
          <span key={index}>{inline(link.tokens)}</span>
        );
      }
      case "image":
        return <span key={index}>{(token as Tokens.Image).text}</span>;
      case "escape":
      case "text": {
        const text = token as Tokens.Text;
        return text.tokens ? (
          <span key={index}>{inline(text.tokens)}</span>
        ) : (
          <span key={index}>{text.text}</span>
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

const headings = [
  "text-base font-semibold",
  "text-base font-semibold",
  "text-sm font-semibold",
  "text-sm font-semibold",
  "text-sm font-medium",
  "text-sm font-medium",
];

function blocks(tokens: Token[]): ReactNode[] {
  return tokens.flatMap((token, index): ReactNode[] => {
    switch (token.type) {
      case "space":
        return [];
      case "heading": {
        const heading = token as Tokens.Heading;
        const Tag = `h${heading.depth}` as "h1";
        return [
          <Tag key={index} className={headings[heading.depth - 1]}>
            {inline(heading.tokens)}
          </Tag>,
        ];
      }
      case "paragraph":
        return [
          <p key={index}>{inline((token as Tokens.Paragraph).tokens)}</p>,
        ];
      case "text": {
        const text = token as Tokens.Text;
        return [<p key={index}>{inline(text.tokens ?? [token])}</p>];
      }
      case "code":
        return [<Code key={index} text={(token as Tokens.Code).text} />];
      case "blockquote":
        return [
          <blockquote
            key={index}
            className="flex flex-col gap-2 border-l-2 pl-3 text-muted-foreground"
          >
            {blocks((token as Tokens.Blockquote).tokens)}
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
            {list.items.map((item, at) => (
              <li key={at}>
                {item.task && (
                  <input
                    type="checkbox"
                    checked={item.checked}
                    disabled
                    className="mr-1.5"
                  />
                )}
                {blocks(item.tokens)}
              </li>
            ))}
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
                      {inline(cell.tokens)}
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
                        {inline(cell.tokens)}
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
