"use client";

import { MessagesSquare, X } from "lucide-react";
import { usePathname } from "next/navigation";
import { useEffect, useId, useState } from "react";

import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { useTranslator } from "@/lib/messages/locale-context";

import { ChatSections } from "./chat-rows";
import { IntentLink } from "./intent-link";
import { orgHref, parseConsolePath } from "./navigation";
import { useOrgShell } from "./org-shell";

/**
 * The floating Chats (ADR-0276, mockup 8 decision 8): a button at the
 * bottom right that is folded at first, with the unread count over all
 * the caller's conversations, and opens a searchable list of the chats
 * the layout read. A chat is entered on the Chat page, where the dock is
 * not drawn since that page lists them itself. It is drawn on every
 * other page of an organization whose chat the caller may read, and
 * folds again when a link of it is followed.
 */
export function ChatDock() {
  const t = useTranslator();
  const pathname = usePathname();
  const location = parseConsolePath(pathname);
  const shell = useOrgShell();
  // Folded again on every navigation: what was opened or typed belongs to
  // the page it was on, so it is kept with that pathname and read back
  // only there.
  const [state, setState] = useState({ at: "", open: false, query: "" });
  const here = state.at === pathname;
  const open = here && state.open;
  const query = here ? state.query : "";
  const setOpen = (next: boolean) =>
    setState({ at: pathname, open: next, query: here ? state.query : "" });
  const setQuery = (next: string) =>
    setState({ at: pathname, open: true, query: next });
  const panel = useId();

  useEffect(() => {
    if (!open) return;
    const fold = (event: KeyboardEvent) => {
      if (event.key === "Escape") setOpen(false);
    };
    document.addEventListener("keydown", fold);
    return () => document.removeEventListener("keydown", fold);
    // `setOpen` only closes over what `open` already names.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, pathname]);

  if (
    location.kind !== "org" ||
    location.section.segment === "chat" ||
    !shell?.chats
  ) {
    return null;
  }
  const { rows, unread } = shell.chats;
  const needle = query.trim().toLowerCase();
  const shown = needle
    ? rows.filter((row) => row.name.toLowerCase().includes(needle))
    : rows;

  return (
    <div className="fixed right-4 bottom-4 z-40 flex flex-col items-end gap-2">
      {open && (
        <section
          id={panel}
          aria-label={t("chat.dock")}
          className="flex max-h-[min(32rem,70svh)] w-80 flex-col gap-3 overflow-y-auto rounded-xl border bg-popover p-3 text-popover-foreground shadow-lg"
        >
          <Input
            type="search"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            aria-label={t("chat.search")}
            placeholder={t("chat.search")}
          />
          <ChatSections
            org={location.org}
            rows={shown}
            onNavigate={() => setOpen(false)}
          />
          {shown.length === 0 && (
            <p className="px-3 text-sm text-muted-foreground">
              {rows.length === 0 ? t("chat.empty") : t("chat.noMatch")}
            </p>
          )}
          {rows.length > 0 && (
            <IntentLink
              href={orgHref(location.org, "chat")}
              onClick={() => setOpen(false)}
              className="px-3 text-sm underline"
            >
              {t("chat.allChats")}
            </IntentLink>
          )}
        </section>
      )}
      <Button
        type="button"
        aria-expanded={open}
        aria-controls={open ? panel : undefined}
        onClick={() => setOpen(!open)}
        className="h-10 gap-2 rounded-full px-4 shadow-lg"
      >
        {open ? <X aria-hidden /> : <MessagesSquare aria-hidden />}
        {t("chat.dock")}
        {unread > 0 && (
          <span
            aria-label={t("chat.unread", { count: unread })}
            className="inline-flex min-w-5 items-center justify-center rounded-full bg-primary-foreground px-1.5 text-xs font-medium text-primary tabular-nums"
          >
            {unread}
          </span>
        )}
      </Button>
    </div>
  );
}
