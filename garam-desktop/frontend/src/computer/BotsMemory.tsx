import { SettingsRow } from "@garam/design/settings/frame";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@garam/design/ui/select";
import { useState } from "react";

import { useT } from "../i18n";
import { message } from "../lib/message";
import { type Core, type DaemonStatus } from "../core/place";

type Read = DaemonStatus["status"];

const GIB = 2 ** 30;
// The numbers offered, in GiB, beside the PC's own and the one that
// holds.
const OFFERED = [1, 2, 3, 4, 6, 8, 12, 16, 24, 32, 48, 64, 96, 128, 192, 256];

// Settings › This computer › Daemon: the limit of the memory all bots
// use together (garam ADR-0469 decision 11), or that this PC lets garam
// limit nothing, and why (decision 14). A daemon that says neither has
// no row.
export function BotsMemory({
  memory,
  providers,
  core,
  read,
}: {
  memory: Read["botsMemory"];
  providers: NonNullable<Read["providers"]>;
  core: Pick<Core, "daemonStatus" | "setBotsMemory">;
  read: (status: DaemonStatus) => void;
}) {
  const t = useT();
  const [working, setWorking] = useState(false);
  const [failure, setFailure] = useState<string>();
  const unlimited = providers.find((one) => one.unlimited);
  if (!memory && !unlimited) return null;

  // The daemon takes 0 for the PC's own number, which then stays the
  // PC's where its memory changes.
  const set = async (bytes: number) => {
    setWorking(true);
    setFailure(undefined);
    try {
      await core.setBotsMemory(bytes === memory?.defaultBytes ? 0 : bytes);
      read(await core.daemonStatus());
    } catch (error) {
      setFailure(message(error, t));
    } finally {
      setWorking(false);
    }
  };

  const offered = memory
    ? [
        ...new Set([
          ...OFFERED.map((n) => n * GIB),
          memory.defaultBytes,
          memory.limitBytes,
        ]),
      ]
        .filter((n) => n >= memory.minBytes && n <= memory.maxBytes)
        .sort((a, b) => a - b)
    : [];
  const size = (bytes: number) =>
    t("advanced.botsMemorySize", {
      size: String(Math.round((bytes / GIB) * 10) / 10),
    });

  return (
    <SettingsRow
      id="bots-memory"
      title={t("advanced.botsMemory")}
      detail={
        <>
          {memory && <p>{t("advanced.botsMemoryDetail")}</p>}
          {unlimited && <p role="status">{why(unlimited, t)}</p>}
          {failure && (
            <p role="alert" className="text-danger">
              {t("advanced.botsMemoryFailed", { reason: failure })}
            </p>
          )}
        </>
      }
      wrap
    >
      {memory && (
        <Select
          value={String(memory.limitBytes)}
          disabled={working}
          onValueChange={(value) => void set(Number(value))}
        >
          <SelectTrigger className="w-40" aria-label={t("advanced.botsMemory")}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent position="popper">
            {offered.map((n) => (
              <SelectItem key={n} value={String(n)}>
                {n === memory.defaultBytes
                  ? t("advanced.botsMemoryDefault", { size: size(n) })
                  : size(n)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      )}
    </SettingsRow>
  );
}

// Why this PC does not let garam limit what bots use. A reason of a
// newer daemon is said in its own words.
function why(
  { unlimited, unlimitedReason }: NonNullable<Read["providers"]>[number],
  t: ReturnType<typeof useT>,
): string {
  switch (unlimitedReason) {
    case "noRunnerUnit":
      return t("advanced.unlimitedNoRunnerUnit");
    case "notDelegated":
      return t("advanced.unlimitedNotDelegated");
    case "noMemoryController":
      return t("advanced.unlimitedNoMemoryController");
    case "notInBotsSlice":
      return t("advanced.unlimitedNotInBotsSlice");
    case "refused":
      return t("advanced.unlimitedRefused");
    default:
      return t("advanced.unlimitedOther", { reason: unlimited ?? "" });
  }
}
