import { Toast } from "@garam/design/ui/toast";
import { CircleAlertIcon, InfoIcon } from "lucide-react";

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

// A problem stays until it is closed; news leaves by itself.
const NEWS_MS = 8_000;

export function Notices({ notices }: { notices: Notice[] }) {
  const t = useT();
  return notices.map((notice) => (
    <Toast
      key={notice.key}
      alert={notice.tone === "problem"}
      duration={notice.tone === "problem" ? undefined : NEWS_MS}
      icon={
        notice.tone === "problem" ? (
          <CircleAlertIcon aria-hidden className="text-danger" />
        ) : (
          <InfoIcon aria-hidden />
        )
      }
      title={notice.text}
      close={notice.dismiss}
    >
      {notice.detail && (
        <details className="mt-px text-xs text-muted-foreground">
          <summary className="cursor-pointer">{t("notice.details")}</summary>
          <p className="break-words">{withoutSecrets(notice.detail)}</p>
        </details>
      )}
    </Toast>
  ));
}
