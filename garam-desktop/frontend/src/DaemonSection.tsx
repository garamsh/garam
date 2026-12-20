import { Button } from "@garam/design/ui/button";
import { useCallback, useContext, useEffect, useState } from "react";

import { useT } from "./i18n";
import { message } from "./message";
import { type Core, type DaemonStatus, ListingState } from "./place";
import { DeveloperMode } from "./DeveloperMode";
import { PlaceStateContext, whyNot } from "./PlaceState";

const START_READS = 6;
const START_READ_GAP = 1000;

// Settings › This PC › Advanced › Daemon: what the PC's daemon says of
// itself, and a way to start it where it is down.
export function DaemonSection({
  core,
}: {
  core: Pick<Core, "daemonStatus" | "startService" | "setDeveloperMode">;
}) {
  const t = useT();
  const place = useContext(PlaceStateContext);
  // Absent until the core answers.
  const [status, setStatus] = useState<DaemonStatus>();
  const [failure, setFailure] = useState<string>();
  const [starting, setStarting] = useState(false);
  const [startFailure, setStartFailure] = useState<string>();

  const read = useCallback(() => {
    setFailure(undefined);
    core
      .daemonStatus()
      .then(setStatus, (error: unknown) => setFailure(message(error, t)));
  }, [core, t]);
  useEffect(read, [read, place]);

  // A started unit takes a moment to open its socket, so after a start
  // that worked the daemon is read until it answers or the wait ends.
  const start = async () => {
    setStarting(true);
    setStartFailure(undefined);
    try {
      const why = whyNot(await core.startService(), t);
      if (why) {
        setStartFailure(why);
        return;
      }
      for (let at = 0; at < START_READS; at++) {
        if (at > 0) await new Promise((r) => setTimeout(r, START_READ_GAP));
        const answer = await core.daemonStatus();
        setStatus(answer);
        if (answer.state !== ListingState.ListingDown) return;
      }
    } catch (error) {
      setStartFailure(message(error, t));
    } finally {
      setStarting(false);
    }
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
      {status?.state === ListingState.ListingRead && (
        <DeveloperMode
          known={status.status.developerModeKnown}
          on={status.status.developerMode}
          core={core}
          read={setStatus}
        />
      )}
      {status?.state === ListingState.ListingDown && !starting && (
        <Button disabled={starting} onClick={() => void start()}>
          {t("advanced.daemonStart")}
        </Button>
      )}
      {starting && (
        <p role="status" className="text-sm text-muted-foreground">
          {t("advanced.daemonStarting")}
        </p>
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
                    : !one.message
                      ? t("advanced.providerNotReadyBare", { name: one.name })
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
          {t("error.place.unreachable")}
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
