import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import { useFormat, useT } from "./i18n";
import type { Mail } from "./hub";
import { Markdown } from "./Markdown";
import type { Names } from "./names";

// An inbox's mail, newest first, one of them opened at a time.
export function MailList({
  label,
  mails,
  names,
  opened,
  actions,
}: {
  label: string;
  mails: Mail[];
  names: Names;
  // Told of each mail as it is opened.
  opened?: (mail: Mail) => void;
  // What can be done with the opened mail.
  actions?: (mail: Mail) => React.ReactNode;
}) {
  const format = useFormat();
  const t = useT();
  const [open, setOpen] = useState<string>();
  return (
    <ul aria-label={label} className="divide-y rounded-xl border bg-card">
      {[...mails].reverse().map((mail) => (
        <li key={mail.id}>
          <button
            type="button"
            aria-expanded={open === mail.id}
            onClick={() => {
              if (open === mail.id) return setOpen(undefined);
              setOpen(mail.id);
              opened?.(mail);
            }}
            className="flex w-full flex-col gap-0.5 px-4 py-3 text-left hover:bg-muted/50"
          >
            <span className="flex items-baseline gap-2 text-sm">
              <span
                className={`min-w-0 truncate ${mail.read ? "" : "font-semibold"}`}
              >
                {names(mail.sender)}
              </span>
              {!mail.read && (
                <span className="text-xs font-semibold text-primary">
                  {t("mail.unread")}
                </span>
              )}
              <time
                dateTime={mail.sentAt}
                className="ml-auto shrink-0 text-xs text-muted-foreground"
              >
                {format.dateTime(mail.sentAt)}
              </time>
            </span>
            {open !== mail.id && (
              <span className="truncate text-xs text-muted-foreground">
                {mail.body}
              </span>
            )}
          </button>
          {open === mail.id && (
            <div className="flex flex-col items-start gap-3 px-4 pb-3">
              <div className="text-sm">
                <Markdown text={mail.body} />
              </div>
              {actions?.(mail)}
            </div>
          )}
        </li>
      ))}
    </ul>
  );
}

// What a reply button turns into: the form that answers the mail.
export function Reply({ children }: { children: React.ReactNode }) {
  const t = useT();
  const [replying, setReplying] = useState(false);
  if (replying) return <div className="w-full">{children}</div>;
  return (
    <Button variant="outline" size="sm" onClick={() => setReplying(true)}>
      {t("mail.reply")}
    </Button>
  );
}
