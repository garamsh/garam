import { FileTextIcon } from "lucide-react";
import {
  type KeyboardEvent,
  type ReactNode,
  useEffect,
  useId,
  useState,
} from "react";
import { createPortal } from "react-dom";

import { type Trigger, triggerAt } from "../../lib/references";
import { cn } from "../../lib/class-names";
import { Face, useEnv } from "../env/env";
import type { Named } from "../port/port";
import { caretOffset, caretRect, clean, rangeOf } from "./caret";
import { composing } from "./composing";
import { pageChip, personChip } from "./inline";
import { drawLine } from "./safe-html";

// How many are offered at once.
const OFFERED = 6;

interface Typed extends Trigger {
  line: string;
  rect: DOMRect;
}

// A line's text as its caret counts it, with nothing in it that a chip
// could open the menu by.
const typedText = (el: HTMLElement) => {
  const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
  let out = "";
  while (walker.nextNode()) {
    const text = walker.currentNode.textContent ?? "";
    out += walker.currentNode.parentElement?.closest("[data-chip]")
      ? "]".repeat(text.length)
      : text;
  }
  return out;
};

const chipOf = (kind: Trigger["kind"], found: Named, untitled: string) => {
  // What would end a link's text or its line.
  const name = found.name.replace(/[[\]\s]+/g, " ").trim() || untitled;
  return kind === "#"
    ? pageChip(found.id, name)
    : personChip(found.id, `@${name}`);
};

// The pages # offers and the people and bots @ does, where the caret is,
// narrowed as the person types: Up and Down choose, Enter or Tab puts
// the one chosen in the line as a chip, Escape leaves the words.
export function useReferences({
  lineOf,
  put,
}: {
  lineOf: (id: string) => HTMLElement | null;
  // Keeps a line with a chip put in it, and where its caret goes.
  put: (id: string, html: string, caret: number) => void;
}): {
  // Looks at the line after each keystroke in it.
  follow: (id: string, el: HTMLElement) => void;
  // Whether the key was the menu's.
  onKey: (event: KeyboardEvent) => boolean;
  close: () => void;
  menu: ReactNode;
} {
  const { t, find } = useEnv();
  const listId = useId();
  const [typed, setTyped] = useState<Typed | null>(null);
  const [found, setFound] = useState<{ key: string; names: Named[] }>();
  const [active, setActive] = useState({ key: "", at: 0 });
  // Where the menu was closed by Escape.
  const [shut, setShut] = useState<{ line: string; start: number }>();

  const kind = typed?.kind;
  const query = typed?.query ?? "";
  const key = `${kind}${query}`;
  useEffect(() => {
    const ask = kind === "#" ? find?.findPages : find?.findPeople;
    if (!kind || !ask) return;
    let current = true;
    ask.call(find, query).then(
      (names) => {
        if (current) setFound({ key, names: names.slice(0, OFFERED) });
      },
      () => {
        if (current) setFound({ key, names: [] });
      },
    );
    return () => {
      current = false;
    };
  }, [find, kind, query, key]);

  // While the next ones are looked for, the ones of the same kind stay.
  const names = kind && found?.key[0] === kind ? found.names : [];
  const at = active.key === key ? Math.min(active.at, names.length - 1) : 0;

  const close = () => setTyped(null);
  const follow = (line: string, el: HTMLElement) => {
    const trigger = triggerAt(typedText(el), caretOffset(el));
    const rect = trigger && caretRect();
    if (
      !trigger ||
      !rect ||
      !(trigger.kind === "#" ? find?.findPages : find?.findPeople)
    )
      return close();
    if (shut?.line === line && shut.start === trigger.start) return;
    setShut(undefined);
    setTyped({ ...trigger, line, rect });
  };
  const choose = (name: Named) => {
    const el = typed && lineOf(typed.line);
    // The menu has not heard of the character being composed, and
    // follows it as it ends.
    const caret = el ? caretOffset(el) : 0;
    const to = composing.finish() ? caret : 0;
    close();
    if (!el) return;
    const { start } = typed;
    const range = rangeOf(
      el,
      start,
      Math.max(to, start + 1 + typed.query.length),
    );
    range.deleteContents();
    const holder = document.createElement("span");
    drawLine(holder, chipOf(typed.kind, name, t("untitled")));
    const chip = holder.firstChild!;
    const length = chip.textContent?.length ?? 0;
    range.insertNode(chip);
    const after = typedText(el)[start + length];
    if (!after || !/\s/.test(after)) (chip as Element).after(" ");
    // The word the chip took the place of leaves an empty text behind.
    el.normalize();
    put(typed.line, clean(el.innerHTML), start + length + 1);
  };

  const onKey = (e: KeyboardEvent): boolean => {
    if (!typed || !names.length) return false;
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      const step = e.key === "ArrowDown" ? 1 : names.length - 1;
      setActive({ key, at: (at + step) % names.length });
    } else if (e.key === "Enter" || e.key === "Tab") {
      choose(names[at]);
    } else if (e.key === "Escape") {
      setShut({ line: typed.line, start: typed.start });
      close();
    } else return false;
    e.preventDefault();
    return true;
  };

  const below = typed && typed.rect.bottom + 240 < window.innerHeight;
  const menu =
    typed && names.length > 0
      ? createPortal(
          <ul
            role="listbox"
            aria-label={t(typed.kind === "#" ? "linkTo" : "mention")}
            style={{
              left: Math.min(typed.rect.left, window.innerWidth - 296),
              top: below ? typed.rect.bottom + 6 : undefined,
              bottom: below
                ? undefined
                : window.innerHeight - typed.rect.top + 6,
            }}
            // The line keeps the focus, and so the caret.
            onMouseDown={(e) => e.preventDefault()}
            className="fixed z-50 w-72 rounded-lg bg-popover p-1 text-sm text-popover-foreground shadow-lg ring-1 ring-foreground/10"
          >
            {names.map((name, i) => (
              <li
                key={name.id}
                id={`${listId}-${i}`}
                role="option"
                aria-selected={i === at}
                onClick={() => choose(name)}
                className={cn(
                  "flex h-8 cursor-pointer items-center gap-2 rounded-md px-2 touch:h-11",
                  i === at
                    ? "bg-accent text-accent-foreground"
                    : "hover:bg-muted",
                )}
              >
                {typed.kind === "#" ? (
                  <FileTextIcon className="size-4 shrink-0 text-muted-foreground" />
                ) : (
                  <Face id={name.id} />
                )}
                <span className="min-w-0 flex-1 truncate">
                  {name.name || t("untitled")}
                </span>
                {name.where && (
                  <span className="max-w-[45%] truncate text-xs text-muted-foreground">
                    {name.where}
                  </span>
                )}
              </li>
            ))}
          </ul>,
          document.body,
        )
      : null;
  return { follow, onKey, close, menu };
}
