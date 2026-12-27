"use client";

import {
  type ComponentProps,
  type KeyboardEvent,
  type ReactNode,
  useId,
  useLayoutEffect,
  useRef,
  useState,
} from "react";

import { linkTo, mentionOf, putReference, triggerAt } from "../lib/references";
import { cn } from "../lib/class-names";

/** A page `#` offers: its name, where it is, and its type's icon. */
export interface ReferencePage {
  id: string;
  name: string;
  where?: string;
  icon?: ReactNode;
}

/** Someone `@` offers: a person or a bot. */
export interface ReferencePerson {
  id: string;
  name: string;
  bot?: boolean;
}

/** The words the picker shows, in the app's language. */
export interface ReferenceLabels {
  linkPage: string;
  mention: string;
  bot: string;
}

// How many choices the picker offers at once.
const OFFERED = 6;

interface Choice {
  key: string;
  markup: string;
  name: string;
  detail?: string;
  icon: ReactNode;
}

const initial = (name: string) => (name.trim()[0] ?? "?").toUpperCase();

/**
 * Every Cowork editor and composer (ADR-0298): a textarea in which `#`
 * opens a picker of pages and `@` one of people and bots, and the one
 * chosen is written as its markdown reference. `# ` at the start of a
 * line stays a heading. Arrows move in the picker, Enter or Tab puts
 * the choice, Escape closes it; otherwise keys reach onKeyDown.
 */
export function ReferenceTextarea({
  value,
  onChange,
  pages,
  people,
  labels,
  placement = "below",
  containerClassName,
  className,
  onKeyDown,
  onBlur,
  ...props
}: {
  value: string;
  onChange: (value: string) => void;
  pages: ReferencePage[];
  people: ReferencePerson[];
  labels: ReferenceLabels;
  // Where the picker opens: below the text, or above it in a composer at
  // the foot of a screen.
  placement?: "above" | "below";
  containerClassName?: string;
} & Omit<ComponentProps<"textarea">, "value" | "onChange">) {
  const box = useRef<HTMLTextAreaElement>(null);
  const listId = useId();
  const [caret, setCaret] = useState<number>();
  // The caret to set once the text with a reference put in is drawn.
  const [moveTo, setMoveTo] = useState<number>();
  // The trigger Escape closed, by where it stands.
  const [dismissed, setDismissed] = useState<number>();
  const [active, setActive] = useState({ key: "", at: 0 });

  useLayoutEffect(() => {
    if (moveTo === undefined || !box.current) return;
    box.current.focus();
    box.current.setSelectionRange(moveTo, moveTo);
    setMoveTo(undefined);
  }, [moveTo]);

  const typed = caret === undefined ? undefined : triggerAt(value, caret);
  const trigger = typed && typed.start !== dismissed ? typed : undefined;
  const query = trigger?.query.toLowerCase() ?? "";
  const choices: Choice[] = !trigger
    ? []
    : trigger.kind === "#"
      ? pages
          .filter((p) => p.name.toLowerCase().includes(query))
          .slice(0, OFFERED)
          .map((p) => ({
            key: p.id,
            markup: linkTo(p.name, p.id),
            name: p.name,
            detail: p.where,
            icon: p.icon,
          }))
      : people
          .filter((p) => p.name && p.name.toLowerCase().includes(query))
          .slice(0, OFFERED)
          .map((p) => ({
            key: p.id,
            markup: mentionOf(p.name, p.id),
            name: p.name,
            detail: p.bot ? labels.bot : undefined,
            icon: (
              <span
                aria-hidden
                className={cn(
                  "flex size-6 shrink-0 items-center justify-center rounded-full text-xs font-semibold",
                  p.bot ? "bg-primary/10 text-primary" : "bg-muted",
                )}
              >
                {initial(p.name)}
              </span>
            ),
          }));
  const shownKey = `${trigger?.start}:${trigger?.kind}:${query}`;
  const at =
    active.key === shownKey ? Math.min(active.at, choices.length - 1) : 0;
  const title = trigger?.kind === "#" ? labels.linkPage : labels.mention;

  const choose = (choice: Choice) => {
    if (!trigger || caret === undefined) return;
    const put = putReference(value, trigger, caret, choice.markup);
    onChange(put.text);
    setCaret(put.caret);
    setMoveTo(put.caret);
  };
  const keyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (choices.length > 0 && !e.nativeEvent.isComposing) {
      const step =
        e.key === "ArrowDown" ? 1 : e.key === "ArrowUp" ? -1 : undefined;
      if (step !== undefined) {
        e.preventDefault();
        setActive({
          key: shownKey,
          at: (at + step + choices.length) % choices.length,
        });
        return;
      }
      if (e.key === "Enter" || e.key === "Tab") {
        e.preventDefault();
        choose(choices[at]);
        return;
      }
      if (e.key === "Escape") {
        e.preventDefault();
        setDismissed(trigger?.start);
        return;
      }
    }
    onKeyDown?.(e);
  };
  const caretOf = (el: HTMLTextAreaElement) =>
    setCaret(
      el.selectionStart === el.selectionEnd ? el.selectionStart : undefined,
    );

  return (
    <div className={cn("relative", containerClassName)}>
      <textarea
        ref={box}
        value={value}
        role="combobox"
        aria-autocomplete="list"
        aria-expanded={choices.length > 0}
        aria-controls={choices.length > 0 ? listId : undefined}
        aria-activedescendant={
          choices.length > 0 ? `${listId}-${at}` : undefined
        }
        onChange={(e) => {
          onChange(e.target.value);
          caretOf(e.target);
        }}
        onSelect={(e) => caretOf(e.currentTarget)}
        onKeyDown={keyDown}
        onBlur={(e) => {
          setCaret(undefined);
          onBlur?.(e);
        }}
        className={className}
        {...props}
      />
      {choices.length > 0 && (
        <div
          className={cn(
            "absolute left-0 z-50 w-80 max-w-full rounded-xl border bg-popover p-2 text-popover-foreground shadow-lg",
            placement === "above" ? "bottom-full mb-2" : "top-full mt-1",
          )}
        >
          <p className="px-2 pb-1 text-xs font-semibold text-muted-foreground uppercase">
            {title}
          </p>
          <ul id={listId} role="listbox" aria-label={title}>
            {choices.map((choice, i) => (
              <li
                key={choice.key}
                id={`${listId}-${i}`}
                role="option"
                aria-selected={i === at}
                // The textarea keeps the focus, and so the caret.
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => choose(choice)}
                className={cn(
                  "flex cursor-pointer items-center gap-2 rounded px-2 py-1.5 text-sm",
                  i === at ? "bg-muted" : "hover:bg-muted/60",
                )}
              >
                {choice.icon}
                <span className="min-w-0 flex-1 truncate font-semibold">
                  {choice.name}
                </span>
                {choice.detail && (
                  <span className="truncate text-xs text-muted-foreground">
                    {choice.detail}
                  </span>
                )}
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}
