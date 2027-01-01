import type { Status } from "../core/linux";
import { useT } from "../i18n";
import type { Word } from "../messages.en";

// A no-break space, so that a figure and its unit stay on one line.
const NBSP = "\u00a0";

// A size as macOS counts it: whole megabytes, and gigabytes to one place.
export function sizeOf(bytes: number): string {
  if (bytes < 1e9) return `${Math.round(bytes / 1e6)}${NBSP}MB`;
  return `${(bytes / 1e9).toFixed(1)}${NBSP}GB`;
}

// Room that is to be had, which is never said smaller than it is.
export function roomOf(bytes: number): string {
  if (bytes < 1e9) return `${Math.ceil(bytes / 1e6)}${NBSP}MB`;
  return `${(Math.ceil(bytes / 1e8) / 10).toFixed(1)}${NBSP}GB`;
}

const WHY: Record<string, Word> = {
  offline: "linux.offline",
  space: "linux.room",
  unverified: "linux.unverified",
  appTooOld: "linux.appTooOld",
  notEnded: "linux.notEnded",
};

// What the person is to do about a set-up that failed.
export function useWhy(): (status: Status) => string {
  const t = useT();
  return ({ reason, more }) =>
    t(WHY[reason] ?? "linux.notStarted", { more: roomOf(more) });
}

// What a removal that left something says, naming three bots at most.
export function useStuck(): (left: string[]) => string {
  const t = useT();
  return (left) => {
    if (!left.length) return t("linux.stuck");
    const first = left.slice(0, 3).join(", ");
    const names =
      left.length > 3
        ? t("linux.andMore", { names: first, count: left.length - 3 })
        : first;
    return t("linux.stuckBots", { names });
  };
}
