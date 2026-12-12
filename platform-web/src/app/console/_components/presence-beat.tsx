"use client";

import { useEffect, useState } from "react";

import { reportPresence } from "@/features/orgs/actions";
import { useTranslator } from "@/lib/messages/locale-context";
import { cn } from "@garam/design/lib/utils";

/** How often the caller's status is reported: half of what a report holds. */
const BEAT_MS = 45_000;

/**
 * Reports that the caller is here while an organization is open, and
 * shows their own dot on the rail (ADR-0278): online while the tab is
 * visible, away while it is hidden. Nothing says offline when the tab
 * closes; a report holds 90 seconds, so silence ages into offline by
 * itself.
 */
export function PresenceBeat({ org }: { org: string }) {
  const t = useTranslator();
  const [status, setStatus] = useState<"online" | "away">("online");
  useEffect(() => {
    const beat = () => {
      const now = document.visibilityState === "hidden" ? "away" : "online";
      setStatus(now);
      void reportPresence(org, now);
    };
    beat();
    const timer = window.setInterval(beat, BEAT_MS);
    document.addEventListener("visibilitychange", beat);
    return () => {
      window.clearInterval(timer);
      document.removeEventListener("visibilitychange", beat);
    };
  }, [org]);
  return (
    <span
      role="img"
      aria-label={t(`people.presence.${status}`)}
      title={t(`people.presence.${status}`)}
      data-presence={status}
      className={cn(
        "absolute right-0 bottom-0 size-3 rounded-full border-2 border-sidebar",
        status === "online" ? "bg-ok" : "bg-warn",
      )}
    />
  );
}
