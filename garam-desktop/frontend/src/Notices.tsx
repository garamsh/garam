import { Button } from "@garam/design/ui/button";
import { cn } from "@garam/design/lib/utils";
import { useState } from "react";

import { useT } from "./i18n";

// A problem of the whole app, or news of it. text says in the person's
// words what did not work and what to do; detail holds the error as it
// was returned and any internal ID.
export interface Notice {
  key: string;
  tone: "problem" | "news";
  text: string;
  detail?: string;
  dismiss: () => void;
}

// An error's text comes from whatever failed, so what looks like a
// secret in it is not shown.
export function withoutSecrets(text: string): string {
  return text
    .replace(/eyJ[\w-]+(\.[\w-]+)+/g, "…")
    .replace(/\b(Bearer|DPoP|Basic)\s+[\w.~+/=-]{8,}/gi, "$1 …")
    .replace(
      /\b((?:access_|refresh_|id_|device_)?(?:token|code|secret|key|password|verifier|assertion))=[^&\s"']+/gi,
      "$1=…",
    )
    .replace(/(\/\/)[^/\s@]+@/g, "$1…@");
}

// The line above every screen. It shows one notice, with the others
// behind a count.
export function Notices({ notices }: { notices: Notice[] }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  if (notices.length === 0) return null;
  const rest = notices.length - 1;
  return (
    <div className="flex flex-col gap-2 rounded-md border px-4 py-2 text-sm">
      {(open ? notices : notices.slice(0, 1)).map((notice, index) => (
        <div
          key={notice.key}
          role={notice.tone === "problem" ? "alert" : "status"}
          className="flex items-start gap-2"
        >
          <div className="min-w-0 flex-1">
            <p className={cn(notice.tone === "problem" && "text-danger")}>
              {notice.text}
            </p>
            {notice.detail && (
              <details className="text-xs text-muted-foreground">
                <summary className="cursor-pointer">
                  {t("notice.details")}
                </summary>
                <p className="break-words">{withoutSecrets(notice.detail)}</p>
              </details>
            )}
          </div>
          {index === 0 && rest > 0 && (
            <Button
              size="sm"
              variant="ghost"
              aria-expanded={open}
              onClick={() => setOpen(!open)}
            >
              {open ? t("notice.less") : t("notice.more", { count: rest })}
            </Button>
          )}
          <Button size="sm" variant="ghost" onClick={notice.dismiss}>
            {t("shell.accessNoticeDismiss")}
          </Button>
        </div>
      ))}
    </div>
  );
}
