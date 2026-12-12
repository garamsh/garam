import { Button } from "@garam/design/ui/button";
import { useCallback, useEffect, useState } from "react";

import { useT } from "./i18n";
import { message } from "./message";
import { type Core, type DaemonStatus, ListingState } from "./place";
import { whyNot } from "./PlaceState";

// Settings › This PC › Advanced › Daemon: what the PC's daemon says of
// itself, and a way to start it where it is down.
export function DaemonSection({
  core,
}: {
  core: Pick<Core, "daemonStatus" | "startService">;
}) {
  const t = useT();
  // Absent until the core answers.
  const [status, setStatus] = useState<DaemonStatus>();
  const [failure, setFailure] = useState<string>();
  const [starting, setStarting] = useState(false);
  const [startFailure, setStartFailure] = useState<string>();

  const read = useCallback(() => {
    setFailure(undefined);
    core.daemonStatus().then(setStatus, (error: unknown) =>
      setFailure(message(error)),
    );
  }, [core]);
  useEffect(read, [read]);

  const start = () => {
    setStarting(true);
    setStartFailure(undefined);
    core
      .startService()
      .then(
        (answer) => {
          const why = whyNot(answer);
          if (why) setStartFailure(why);
          else read();
        },
        (error: unknown) => setStartFailure(message(error)),
      )
      .finally(() => setStarting(false));
  };

  return (
    <section
      aria-label={t("advanced.daemon")}
      className="flex flex-col items-start gap-2"
    >
      <h2 className="text-sm font-semibold">{t("advanced.daemon")}</h2>
      {failure !== undefined ? (
        <p role="alert" className="text-xs text-danger">
          {t("advanced.daemonDown", { reason: failure })}
        </p>
      ) : status === undefined ? (
        <p role="status" className="text-sm text-muted-foreground">
          {t("advanced.daemonReading")}
        </p>
      ) : (
        <Answer status={status} />
      )}
      {status?.state === ListingState.ListingDown && (
        <Button disabled={starting} onClick={start}>
          {starting ? t("advanced.daemonStarting") : t("advanced.daemonStart")}
        </Button>
      )}
      {startFailure && (
        <p role="alert" className="text-xs text-danger">
          {t("advanced.daemonStartFailed", { reason: startFailure })}
        </p>
      )}
      <Button variant="outline" onClick={read}>
        {t("advanced.daemonRefresh")}
      </Button>
    </section>
  );
}

function Answer({ status }: { status: DaemonStatus }) {
  const t = useT();
  switch (status.state) {
    case ListingState.ListingRead: {
      const providers = status.status.providers ?? [];
      return (
        <div className="flex flex-col gap-1 text-sm">
          <p role="status">
            {t("advanced.daemonVersion", { version: status.status.version })}
          </p>
          {providers.length === 0 ? (
            <p className="text-muted-foreground">{t("advanced.noProviders")}</p>
          ) : (
            <ul>
              {providers.map((one) => (
                <li key={one.name}>
                  {one.ready
                    ? t("advanced.providerReady", { name: one.name })
                    : t("advanced.providerNotReady", {
                        name: one.name,
                        reason: one.message ?? "",
                      })}
                </li>
              ))}
            </ul>
          )}
        </div>
      );
    }
    case ListingState.ListingDown:
      return (
        <p role="alert" className="text-xs text-danger">
          {t("advanced.daemonDown", { reason: status.detail })}
        </p>
      );
    case ListingState.ListingNotAdmitted:
      return (
        <p role="alert" className="text-xs text-danger">
          {t("advanced.daemonNotAdmitted", { user: status.user })}
        </p>
      );
    case ListingState.ListingUnsupported:
      return (
        <p role="alert" className="text-xs text-danger">
          {status.daemonOlder
            ? t("advanced.daemonOlder")
            : t("advanced.daemonNewer")}
        </p>
      );
    default:
      // Go's zero value, which the core never answers.
      return status.state satisfies ListingState.$zero;
  }
}
