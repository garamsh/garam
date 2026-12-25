import { Toast } from "@garam/design/ui/toast";
import { useState } from "react";

import { PackageReason } from "./hub";
import type { PreparedUpdate, Update } from "./hub";
import { useFormat, useT } from "./i18n";
import type { Word } from "./messages.en";
import type { Core } from "./place";
import { useUpdates } from "./updates";
import type { WentBack } from "./updates";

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

// Says of a version that lies on this PC when it was signed, and why not
// to wait where the release does.
export function useReady() {
  const t = useT();
  const format = useFormat();
  return ({ date, urgent, turnedOn }: PreparedUpdate) =>
    [
      urgent && t("update.urgent", { why: urgent }),
      turnedOn
        ? t("update.turnedOn")
        : t("update.signed", {
            date: format.date(date, { dateStyle: "medium" }),
          }),
    ]
      .filter(Boolean)
      .join(" ");
}

// Tells the person a newer version is out, once the check finds one and,
// where the app brings it itself, once it lies on this PC whole. It says
// nothing when the check is off, fails or finds none; Settings › This PC
// › Advanced is where those are read.
// Where a version did not start here, that is what it says.
export function UpdateNotice({ core }: { core: Pick<Core, "openLink"> }) {
  const { wentBack } = useUpdates();
  return (
    <>
      {wentBack && <WentBackNotice back={wentBack} />}
      <NewerNotice core={core} />
    </>
  );
}

function WentBackNotice({ back }: { back: WentBack }) {
  const t = useT();
  const { tryAgain, wentBackClosed, closeWentBack } = useUpdates();
  if (wentBackClosed) return null;
  return (
    <Toast
      card
      title={t("update.wentBack", { version: back.from })}
      text={
        back.failed
          ? t("update.failed", { reason: back.failed })
          : back.again
            ? t("update.turnedOn")
            : undefined
      }
      mark={back.again ? "again" : "back"}
      action={
        back.again ? undefined : { label: t("update.tryAgain"), run: tryAgain }
      }
      close={closeWentBack}
    />
  );
}

function NewerNotice({ core }: { core: Pick<Core, "openLink"> }) {
  const { checked, prepared, wentBack } = useUpdates();
  if (checked?.state !== "found" || !checked.update.available) return null;
  const { update } = checked;
  if (!prepared && update.latest === wentBack?.from) return null;
  if (!prepared)
    return <PackageNotice core={core} update={update} latest={update.latest} />;
  if (prepared.state !== "done" || !prepared.update.version) return null;
  const reason = packageWhy(prepared.update);
  return reason ? (
    <PackageNotice
      core={core}
      update={update}
      latest={prepared.update.version}
      reason={reason}
    />
  ) : (
    <ReadyNotice update={prepared.update} />
  );
}

function PackageNotice({
  core,
  update: { downloadUrl, viaSystem },
  latest,
  reason,
}: {
  core: Pick<Core, "openLink">;
  update: Update;
  latest: string;
  reason?: Word;
}) {
  const t = useT();
  const [dismissed, setDismissed] = useState<string>();
  if (dismissed === latest) return null;
  const how = t(viaSystem ? "update.system" : "update.install");
  return (
    <Toast
      card
      title={t("update.available", { latest })}
      text={reason ? `${t(reason)} ${how}` : how}
      action={
        viaSystem
          ? undefined
          : {
              label: t("update.download"),
              run: () => void core.openLink(downloadUrl),
            }
      }
      close={() => setDismissed(latest)}
    />
  );
}

function ReadyNotice({ update }: { update: PreparedUpdate }) {
  const t = useT();
  const { turnOn, turnOnFailed } = useUpdates();
  const says = useReady()(update);
  const [dismissed, setDismissed] = useState<string>();
  // One that was turned on waits for the next start, and says so once.
  const [pressed, setPressed] = useState(false);
  if (dismissed === update.version || (update.turnedOn && !pressed))
    return null;
  return (
    <Toast
      card
      title={t("update.available", { latest: update.version })}
      text={turnOnFailed ? t("update.failed", { reason: turnOnFailed }) : says}
      mark={update.turnedOn ? "on" : "ready"}
      action={
        update.turnedOn
          ? undefined
          : {
              label: t("update.turnOn"),
              run: () => {
                setPressed(true);
                turnOn();
              },
            }
      }
      close={() => setDismissed(update.version)}
    />
  );
}
