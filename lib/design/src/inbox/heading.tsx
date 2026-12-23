import type { KeyboardEvent, ReactNode } from "react";

import { InboxHeading, inboxSegment, inboxSegments } from "../components/inbox";

export interface InboxTab<Key extends string> {
  key: Key;
  label: string;
  // How many wait there, as it is written; absent for none.
  count?: string;
}

// The id of one list's tab, which labels the panel that shows it.
export const inboxTabId = (panel: string, key: string) => `${panel}-${key}`;

// The Inbox's name and the switch between its lists.
export function InboxTabs<Key extends string>({
  title,
  label,
  tabs,
  shown,
  show,
  panel,
  lead,
  children,
}: {
  title: string;
  // What the switch is called.
  label: string;
  tabs: readonly InboxTab<Key>[];
  shown: Key;
  show: (key: Key) => void;
  // The id of the element holding the shown list: the app draws it as
  // a tabpanel labelled by `inboxTabId(panel, shown)`.
  panel?: string;
  // What stands before the name, such as a way to the app's menu.
  lead?: ReactNode;
  children?: ReactNode;
}) {
  // Left and Right choose the neighbouring list, Home and End the first
  // and the last.
  const walk = (event: KeyboardEvent<HTMLDivElement>) => {
    const at = tabs.findIndex((one) => one.key === shown);
    const next = {
      ArrowLeft: (at - 1 + tabs.length) % tabs.length,
      ArrowRight: (at + 1) % tabs.length,
      Home: 0,
      End: tabs.length - 1,
    }[event.key];
    if (next === undefined) return;
    event.preventDefault();
    show(tabs[next].key);
    event.currentTarget
      .querySelectorAll<HTMLElement>('[role="tab"]')
      [next]?.focus();
  };
  return (
    <InboxHeading title={title} lead={lead}>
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
              id={panel && inboxTabId(panel, one.key)}
              aria-controls={panel}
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
