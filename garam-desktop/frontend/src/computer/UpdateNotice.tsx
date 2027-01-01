import { Toast } from "@garam/design/ui/toast";
import { useState } from "react";

import { PackageReason } from "../core/hub";
import type { PreparedUpdate, Update } from "../core/hub";
import { useFormat, useT } from "../i18n";
import { message } from "../lib/message";
import { usePlatform } from "../lib/platform";
import type { Word } from "../messages.en";
import type { Core } from "../core/place";
import { useUpdates } from "./updates";
import type { Prepared, WentBackNow } from "./updates";
import { useStored } from "../lib/stored";
import { useVersionChange } from "./VersionChange";

// Why this PC takes a version with the package though the app brings its
// own.
const why: Record<Exclude<PackageReason, PackageReason.$zero>, Word> = {
  [PackageReason.PackageNone]: "update.packageNone",
  [PackageReason.PackageSystem]: "update.packageSystem",
  [PackageReason.PackageKey]: "update.packageKey",
  [PackageReason.PackageRuns]: "update.packageRuns",
  [PackageReason.PackageStart]: "update.packageStart",
};

export const packageWhy = (update: PreparedUpdate): Word | undefined =>
  update.package === PackageReason.$zero ? undefined : why[update.package];

// What becomes of the bots' work as that version is installed.
const workOf = ({ cutsWork }: Pick<PreparedUpdate, "cutsWork">): Word =>
  cutsWork ? "update.cuts" : "update.goesOn";

// Says of a version that lies on this PC what a press does, or when it
// was signed for Settings, and why not to wait where the release does.
export function useReady(of: "work" | "date") {
  const t = useT();
  const format = useFormat();
  return ({ date, urgent, turnedOn, asksPassword, cutsWork }: PreparedUpdate) =>
    [
      urgent && t("update.urgent", { why: urgent }),
      turnedOn
        ? t("update.turnedOn")
        : of === "date"
          ? t("update.signed", {
              date: format.date(date, { dateStyle: "medium" }),
            })
          : t(workOf({ cutsWork })),
      asksPassword && t("update.asksPassword"),
    ]
      .filter(Boolean)
      .join(" ");
}

// Whether an administrator's password is asked for that version.
export const asksPasswordFor = (
  prepared: Prepared | undefined,
  version: string,
) =>
  prepared?.state === "done" &&
  prepared.update.version === version &&
  prepared.update.asksPassword;

// How a version comes that the app does not bring.
export const packageHow = ({ managed, viaSystem }: Update): Word =>
  managed ? "update.managed" : viaSystem ? "update.system" : "update.install";

// What a change of the version says while it goes on, undefined before a
// press.
export const useChanging = () => {
  const t = useT();
  const { changing } = useVersionChange();
  switch (changing.at) {
    case "none":
      return (
        changing.failed &&
        t("update.failed", { reason: changing.failed.reason })
      );
    case "installing":
      return t("update.installing");
    case "preparing":
      return t("update.finishing");
    case "waiting":
      return t("update.waiting");
    case "over":
      return undefined;
  }
};

// Tells the person a newer version is out, once the check finds one and,
// where the app brings it itself, once it lies on this PC whole. It says
// nothing when the check is off, fails or finds none; Settings › This PC
// › Advanced is where those are read.
// Where a version did not start here, that is what it says. A change
// that a press began is told of in place of the app's.
export function UpdateNotice({ core }: { core: Pick<Core, "openLink"> }) {
  const { app, daemon, prepared } = useUpdates();
  const { changing, missed } = useVersionChange();
  const { botsApart } = usePlatform();
  const goes = changing.at !== "none" || changing.failed;
  // A later one is offered in place of the one that did not start.
  const ready = prepared?.state === "done" && prepared.update.version;
  const later = !!ready && ready !== app.back?.from;
  return (
    <>
      {!botsApart && (
        <WentBackNotice
          of={daemon}
          title="update.daemonWentBack"
          again="update.daemonAgain"
        />
      )}
      {goes ? (
        <ChangeNotice />
      ) : (
        <>
          {!later && (
            <WentBackNotice
              of={app}
              title="update.wentBack"
              again="update.turnedOn"
            />
          )}
          {missed && !app.back && <MissedNotice version={missed} />}
          <NewerNotice core={core} />
        </>
      )}
    </>
  );
}

function ChangeNotice() {
  const t = useT();
  const { changing, change, stay } = useVersionChange();
  const says = useChanging();
  const [closed, setClosed] = useState<string>();
  const { prepared } = useUpdates();
  const version =
    changing.at === "none" ? changing.failed!.version : changing.version;
  // Each step is told of anew.
  if (closed === says) return null;
  return (
    <Toast
      card
      title={t("update.available", { latest: version })}
      text={says}
      mark={changing.at}
      action={
        changing.at === "waiting"
          ? { label: t("update.later"), run: stay }
          : changing.at === "none"
            ? {
                label: t("update.tryAgain"),
                run: () => change(version, asksPasswordFor(prepared, version)),
              }
            : undefined
      }
      close={() => setClosed(says)}
    />
  );
}

function WentBackNotice({
  of: { back, tryAgain, closed, close },
  title,
  again,
}: {
  of: WentBackNow;
  title: Word;
  again: Word;
}) {
  const t = useT();
  if (!back || closed) return null;
  return (
    <Toast
      card
      title={t(title, { version: back.from })}
      text={
        back.failed
          ? t("update.failed", { reason: message(back.failed, t) })
          : back.again
            ? t(again)
            : undefined
      }
      mark={back.again ? "again" : "back"}
      action={
        back.again ? undefined : { label: t("update.tryAgain"), run: tryAgain }
      }
      close={close}
    />
  );
}

// A press led to another version than the one pressed.
function MissedNotice({ version }: { version: string }) {
  const t = useT();
  const [closed, setClosed] = useState(false);
  if (closed) return null;
  return (
    <Toast
      card
      title={t("update.missed", { version })}
      close={() => setClosed(true)}
    />
  );
}

function NewerNotice({ core }: { core: Pick<Core, "openLink"> }) {
  const { checked, prepared, app } = useUpdates();
  if (checked?.state !== "found" || !checked.update.available) return null;
  const { update } = checked;
  if (!prepared && update.latest === app.back?.from) return null;
  if (!prepared)
    return <PackageNotice core={core} update={update} latest={update.latest} />;
  if (prepared.state === "failed")
    return <UnpreparedNotice latest={update.latest} why={prepared.reason} />;
  if (prepared.state !== "done" || !prepared.update.version) return null;
  const reason = packageWhy(prepared.update);
  return reason ? (
    <PackageNotice
      core={core}
      update={update}
      latest={prepared.update.version}
      reason={reason}
      work={workOf(prepared.update)}
    />
  ) : (
    <ReadyNotice
      core={core}
      update={prepared.update}
      downloads={update.downloadUrl}
    />
  );
}

// A version the app could not bring is told of once, in this run or
// another; Settings goes on saying so.
function UnpreparedNotice({ latest, why }: { latest: string; why: string }) {
  const t = useT();
  const [told, setTold] = useStored("unprepared-closed", (stored) =>
    typeof stored === "string" ? stored : "",
  );
  if (told === latest) return null;
  return (
    <Toast
      card
      title={t("update.available", { latest })}
      text={t("update.failed", { reason: message(why, t) })}
      close={() => setTold(() => latest)}
    />
  );
}

function PackageNotice({
  core,
  update,
  latest,
  reason,
  work,
}: {
  core: Pick<Core, "openLink">;
  update: Update;
  latest: string;
  reason?: Word;
  // What becomes of the bots' work, left out where it is not known.
  work?: Word;
}) {
  const t = useT();
  const [dismissed, setDismissed] = useState<string>();
  if (dismissed === latest) return null;
  const how = packageHow(update);
  return (
    <Toast
      card
      title={t("update.available", { latest })}
      text={[reason, how, how === "update.install" && work]
        .filter((word) => !!word)
        .map((word) => t(word))
        .join(" ")}
      action={
        how === "update.install"
          ? {
              label: t("update.download"),
              run: () => void core.openLink(update.downloadUrl),
            }
          : undefined
      }
      close={() => setDismissed(latest)}
    />
  );
}

function ReadyNotice({
  core,
  update,
  downloads,
}: {
  core: Pick<Core, "openLink">;
  update: PreparedUpdate;
  // The page that offers each version under its own heading.
  downloads: string;
}) {
  const t = useT();
  const { change } = useVersionChange();
  const says = useReady("work")(update);
  const [dismissed, setDismissed] = useState<string>();
  if (dismissed === update.version) return null;
  return (
    <Toast
      title={t("update.available", { latest: update.version })}
      text={says}
      action={{
        label: t("update.turnOn"),
        run: () => change(update.version, update.asksPassword),
      }}
      card
      also={
        downloads
          ? {
              label: t("update.changes"),
              run: () =>
                void core.openLink(`${downloads}#release-${update.version}`),
            }
          : undefined
      }
      close={() => setDismissed(update.version)}
    />
  );
}
