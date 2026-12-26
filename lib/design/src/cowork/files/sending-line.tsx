import { UploadIcon } from "lucide-react";

import { Button } from "../../ui/button";
import { useT, type T } from "../env/env";
import { sizeOf } from "./size";
import type { Sending, Uploads } from "./upload";

function why(t: T, s: Sending): string[] {
  if (s.state === "cancelFailed") return [t("file.notCancelled")];
  const refusal = s.refusal;
  switch (refusal?.code) {
    case "cowork.files_unconfigured":
      return [t("noFiles")];
    case "cowork.file_size":
      return [t("file.tooLarge", { limit: sizeOf(refusal.limit ?? 0) })];
    case "cowork.uploads":
      return [t("file.tooMany")];
    case "cowork.uploads_room":
      return [t("file.reserved")];
    case "cowork.files_full":
      return [
        t("file.full", { left: sizeOf(refusal.left ?? 0) }),
        ...(refusal.returning ? [t("file.returning")] : []),
      ];
  }
  return [t(refusal?.status === 403 ? "file.denied" : "file.notSent")];
}

// A file on its way: how far it is, the room left, and what can be done.
export function SendingLine({ s, uploads }: { s: Sending; uploads: Uploads }) {
  const { t } = useT();
  if (s.state === "done") return null;
  const failed = s.state === "failed" || s.state === "cancelFailed";
  const named = { name: s.name };
  return (
    <div
      role="group"
      aria-label={t("file.sending", named)}
      className="my-1 flex flex-col gap-1 rounded-lg border border-border p-2 text-sm"
    >
      <div className="flex min-w-0 items-center gap-2">
        <UploadIcon
          aria-hidden
          className="size-4 shrink-0 text-muted-foreground"
        />
        <span className="truncate">{s.name}</span>
        {/* A failed line gives the room to the name. */}
        {!failed && (
          <span className="shrink-0 text-xs text-muted-foreground">
            {t("file.progress", {
              sent: sizeOf(s.sent),
              size: sizeOf(s.size),
            })}
          </span>
        )}
        <span className="ml-auto flex shrink-0 gap-1">
          {s.state === "failed" && (
            <Button
              variant="outline"
              size="sm"
              onClick={() => uploads.retry(s.key)}
              className="touch:h-11"
            >
              {t("file.retry")}
            </Button>
          )}
          <Button
            variant="ghost"
            size="sm"
            disabled={s.state === "finishing" || s.state === "cancelling"}
            onClick={() => uploads.cancel(s.key)}
            className="touch:h-11"
          >
            {t("file.cancel")}
          </Button>
        </span>
      </div>
      {!failed && (
        <div
          role="progressbar"
          aria-label={t("file.sending", named)}
          aria-valuenow={s.sent}
          aria-valuemin={0}
          aria-valuemax={s.size}
          className="h-1 overflow-hidden rounded-full bg-muted"
        >
          <div
            className="h-full bg-primary"
            style={{ width: `${s.size ? (s.sent / s.size) * 100 : 0}%` }}
          />
        </div>
      )}
      {failed && (
        <p role="alert" className="text-xs text-destructive">
          {why(t, s).join(" ")}
        </p>
      )}
      {!failed && s.room !== undefined && (
        <p className="text-xs text-muted-foreground">
          {t("file.left", { left: sizeOf(s.room) })}
        </p>
      )}
    </div>
  );
}
