import {
  SettingsButton,
  SettingsFailure,
  SettingsGroup,
  SettingsRow,
  SettingsSection,
} from "@garam/design/settings/frame";
import { useCallback, useContext, useState } from "react";

import { useDaemonRead } from "../lib/useDaemonRead";
import { useT } from "../i18n";
import { HELP, HelpLink } from "../lib/help";
import { message } from "../lib/message";
import { type Names, useNames } from "../lib/names";
import {
  type Core,
  type DaemonStatus,
  ListingState,
  StartOutcome,
} from "../core/place";
import { BotsMemory } from "./BotsMemory";
import { usePlatform } from "../lib/platform";
import { LinuxRows } from "../linux/LinuxRows";
import { EarlierModeRow } from "./EarlierMode";
import { PlaceStateContext, whyNot } from "./PlaceState";

const START_READS = 6;
const START_READ_GAP = 1000;

// Settings › This computer › Daemon: what the PC's daemon says of
// itself, and a way to start it where it is down.
export function DaemonSection({
  core,
  started,
}: {
  core: Pick<
    Core,
    | "daemonStatus"
    | "startService"
    | "setBotsMemory"
    | "earlierMode"
    | "endEarlierMode"
    | "turnIsolationOffAll"
    | "previewIsolationOff"
    | "readBot"
    | "automationRows"
    | "listBots"
    | "participants"
    | "linux"
  >;
  // Told as a service started here first answers, for what else on the
  // screen read it in vain.
  started?: () => void;
}) {
  const t = useT();
  const place = useContext(PlaceStateContext);
  // Bots in a separate space are served by what lies there, which this
  // computer neither starts nor switches (ADR-0477).
  const { botsApart } = usePlatform();
  const names = useNames(core);
  // Absent until the core answers.
  const [status, setStatus] = useState<DaemonStatus>();
  const [failure, setFailure] = useState<string>();
  const [starting, setStarting] = useState(false);
  const [startFailure, setStartFailure] = useState<string>();

  const read = useCallback(() => {
    setFailure(undefined);
    return core.daemonStatus().then(
      (answer) => {
        setStatus(answer);
        return answer.state !== ListingState.ListingDown;
      },
      (error: unknown) => {
        setFailure(message(error, t));
        return false;
      },
    );
  }, [core, t]);
  const readAsShown = useCallback(read, [read, place]);
  useDaemonRead(readAsShown);

  // A started unit takes a moment to open its socket, so after a start
  // that worked the daemon is read until it answers or the wait ends.
  const start = async () => {
    setStarting(true);
    setStartFailure(undefined);
    try {
      const answer = await core.startService();
      // The line shown already says the service did not start, so a
      // failed start gives it the detail alone.
      const why =
        answer.outcome === StartOutcome.StartFailed
          ? answer.detail
          : whyNot(answer, t);
      if (why) {
        setStartFailure(why);
        return;
      }
      for (let at = 0; at < START_READS; at++) {
        if (at > 0) await new Promise((r) => setTimeout(r, START_READ_GAP));
        const answer = await core.daemonStatus();
        setStatus(answer);
        if (answer.state !== ListingState.ListingDown) {
          started?.();
          return;
        }
      }
    } catch (error) {
      setStartFailure(message(error, t));
    } finally {
      setStarting(false);
    }
  };

  return (
    <SettingsSection title={t("advanced.daemon")}>
      <SettingsGroup>
        {botsApart && core.linux && <LinuxRows port={core.linux} />}
        <SettingsRow
          id="daemon"
          title={
            <div className="flex flex-col gap-1">
              {failure !== undefined ? (
                <p role="alert" className="text-xs text-danger">
                  {t("advanced.daemonDown", { reason: failure })}
                </p>
              ) : status === undefined ? (
                <p role="status" className="text-muted-foreground">
                  {t("advanced.daemonReading")}
                </p>
              ) : (
                <Answer status={status} names={names} />
              )}
              {starting && (
                <p role="status" className="text-muted-foreground">
                  {t("advanced.daemonStarting")}
                </p>
              )}
            </div>
          }
        >
          <div className="flex gap-2">
            {!botsApart &&
              status?.state === ListingState.ListingDown &&
              !starting && (
                <SettingsButton variant="default" onClick={() => void start()}>
                  {t("advanced.daemonStart")}
                </SettingsButton>
              )}
            <SettingsButton onClick={read}>
              {t("advanced.daemonRefresh")}
            </SettingsButton>
          </div>
        </SettingsRow>
        {status?.state === ListingState.ListingRead && (
          <BotsMemory
            memory={status.status.botsMemory}
            providers={status.status.providers ?? []}
            core={core}
            read={setStatus}
          />
        )}
        <EarlierModeRow core={core} />
      </SettingsGroup>
      {startFailure && (
        <SettingsFailure>
          {t("advanced.daemonStartFailed", { reason: startFailure })}{" "}
          <HelpLink place={HELP.contact} />
        </SettingsFailure>
      )}
    </SettingsSection>
  );
}

function Answer({ status, names }: { status: DaemonStatus; names: Names }) {
  const t = useT();
  switch (status.state) {
    case ListingState.ListingRead: {
      const providers = status.status.providers ?? [];
      const behind = status.status.behind ?? [];
      return (
        <div className="flex flex-col gap-1 text-sm">
          <p role="status">
            {t("advanced.daemonVersion", { version: status.status.version })}
          </p>
          {behind.length > 0 && (
            <p>
              {t("advanced.daemonBehind", {
                names: behind.map(names).join(", "),
              })}
            </p>
          )}
          {(status.status.unisolated?.length ?? 0) > 0 && (
            <p>
              {t("advanced.daemonUnisolated", {
                names: (status.status.unisolated ?? []).map(names).join(", "),
              })}
            </p>
          )}
          {providers.length > 0 && (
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
