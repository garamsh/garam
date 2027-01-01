import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { Button } from "@garam/design/ui/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@garam/design/ui/select";
import { SettingsRow } from "@garam/design/settings/frame";
import { useCallback, useState } from "react";

import type { LinuxPort } from "../core/linux";
import { useT } from "../i18n";
import { usePolled } from "../lib/usePolled";

const GIB = 1024 ** 3;

// The sizes are whole powers of 1024, and are named as disks are sold.
const named = (bytes: number) => `${Math.round(bytes / GIB)} GB`;

// How large the disk the bots work on may grow, which the person can
// raise.
export function SizeRow({ port }: { port: LinuxPort }) {
  const t = useT();
  const read = useCallback(() => port.disk(), [port]);
  const { data: disk, refresh } = usePolled(read, 2000);
  const [asked, setAsked] = useState<number>();
  const [pressed, setPressed] = useState(false);
  const [failed, setFailed] = useState(false);
  if (!disk || !disk.size) return null;
  const growing = pressed || disk.growing;
  const choices = disk.choices ?? [];
  const grow = async (size: number) => {
    setAsked(undefined);
    setFailed(false);
    setPressed(true);
    try {
      await port.grow(size);
    } catch (error) {
      console.error("garam's Linux", error);
      setFailed(true);
    } finally {
      refresh();
      setPressed(false);
    }
  };
  return (
    <SettingsRow
      title={t("linux.max")}
      detail={
        growing ? (
          <p role="status">{t("linux.growing")}</p>
        ) : failed ? (
          <p role="alert" className="text-danger">
            {t("linux.growFailed")}
          </p>
        ) : (
          t(choices.length ? "linux.maxAbout" : "linux.maxNone")
        )
      }
      wrap
    >
      {choices.length ? (
        <Select
          value={String(disk.size)}
          disabled={growing}
          onValueChange={(value) => setAsked(Number(value))}
        >
          <SelectTrigger className="w-40" aria-label={t("linux.max")}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent position="popper">
            {[disk.size, ...choices].map((size) => (
              <SelectItem key={size} value={String(size)}>
                {named(size)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      ) : (
        <span className="text-sm tabular-nums">{named(disk.size)}</span>
      )}
      {asked && (
        <AlertDialog open onOpenChange={() => setAsked(undefined)}>
          <AlertDialogContent className="gap-3 p-6 data-[size=default]:max-w-lg data-[size=default]:sm:max-w-lg">
            <AlertDialogTitle className="text-xl font-bold">
              {t("linux.maxAsk", { size: named(asked) })}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {t("linux.maxWarn", { now: named(disk.size) })}
            </AlertDialogDescription>
            <div className="flex justify-end gap-2">
              <AlertDialogCancel>{t("linux.cancel")}</AlertDialogCancel>
              <Button onClick={() => void grow(asked)}>
                {t("linux.maxGrow")}
              </Button>
            </div>
          </AlertDialogContent>
        </AlertDialog>
      )}
    </SettingsRow>
  );
}
