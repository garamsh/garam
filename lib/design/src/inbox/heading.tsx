import type { KeyboardEvent, ReactNode } from "react";

import { InboxHeading, inboxSegment, inboxSegments } from "../components/inbox";

export interface InboxTab<Key extends string> {
  key: Key;
  label: string;
  // How many wait there, as it is written; absent for none.
  count?: string;
}

// The Inbox's name and the switch between its lists.
export function InboxTabs<Key extends string>({
  title,
  label,
  tabs,
  shown,
  show,
  children,
}: {
  title: string;
  // What the switch is called.
  label: string;
  tabs: readonly InboxTab<Key>[];
  shown: Key;
  show: (key: Key) => void;
  children?: ReactNode;
}) {
  // Left and Right choose the neighbouring list.
  const walk = (event: KeyboardEvent<HTMLDivElement>) => {
    const step = { ArrowLeft: -1, ArrowRight: 1 }[event.key];
    if (!step) return;
    event.preventDefault();
    const at = tabs.findIndex((one) => one.key === shown);
    const next = (at + step + tabs.length) % tabs.length;
    show(tabs[next].key);
    event.currentTarget
      .querySelectorAll<HTMLElement>('[role="tab"]')
      [next]?.focus();
  };
  return (
    <InboxHeading title={title}>
      {children}
      {tabs.length > 0 && (
        <div
          role="tablist"
          aria-label={label}
          className={inboxSegments}
          onKeyDown={walk}
        >
          {tabs.map((one) => (
            <button
              key={one.key}
              type="button"
              role="tab"
              aria-selected={shown === one.key}
              tabIndex={shown === one.key ? 0 : -1}
              onClick={() => show(one.key)}
              className={inboxSegment}
            >
              {one.label}
              {one.count && <span>{one.count}</span>}
            </button>
          ))}
        </div>
      )}
    </InboxHeading>
  );
}
