import {
  SettingsButton,
  SettingsRow,
  SettingsSwitch,
} from "@garam/design/settings/frame";
import { useCallback } from "react";

import type { LinuxPort, Status } from "../core/linux";
import { useFormat, useT } from "../i18n";
import { usePolled } from "../lib/usePolled";
import { Bar } from "./Bar";
import { SizeRow } from "./SizeRow";
import { press, useStatus } from "./useLinux";
import { roomOf, sizeOf, useWhy } from "./words";

// The rows of the separate space in Settings, under the bot service.
export function LinuxRows({ port }: { port: LinuxPort }) {
  const { status, refresh } = useStatus(port);
  // While all of it is removed, the removal's own row says so alone.
  if (!status || status.state === "removing") return null;
  return (
    <>
      <SpaceRow port={port} status={status} asked={refresh} />
      {status.state !== "notReady" && <SizeRow port={port} />}
      {(status.state === "ready" || status.state === "full") && (
        <KeepRow port={port} />
      )}
      <OldRows port={port} />
    </>
  );
}

function SpaceRow({
  port,
  status,
  asked,
}: {
  port: LinuxPort;
  status: Status;
  asked: () => void;
}) {
  const t = useT();
  const why = useWhy();
  const read = useCallback(() => port.holds(), [port]);
  const { data: holds } = usePolled(read);
  const setUp = () => press(port.setUp(), asked);
  const shut = status.reason === "otherKey";
  const failed = status.state === "failed";
  let detail;
  if (shut) detail = <p role="alert">{t("linux.shutTitle")}</p>;
  else if (failed)
    detail = (
      <p role="alert" className="text-danger">
        {why(status)}
      </p>
    );
  else if (status.state === "full" || status.short) {
    const full = status.state === "full" || status.short === "held";
    const more = roomOf(status.more);
    detail = (
      <p
        role={full ? "alert" : "status"}
        className={full ? "text-danger" : "text-foreground"}
      >
        {t(full ? "linux.full" : "linux.low")}.{" "}
        {t(full ? "linux.fullAbout" : "linux.lowAbout", { more })}
      </p>
    );
  } else if (status.state === "notReady")
    detail =
      status.download > 0
        ? t("linux.rowGet", { size: sizeOf(status.download) })
        : undefined;
  else if (status.state === "starting")
    detail = <p role="status">{t("linux.starting")}</p>;
  else if (status.state === "downloading")
    detail = (
      <div className="mt-1 flex max-w-80 flex-col gap-1.5">
        <Bar label={t("linux.doing")} got={status.got} total={status.total} />
        {status.total > 0 && (
          <p role="status" className="tabular-nums">
            {t("linux.got", {
              done: sizeOf(status.got),
              all: sizeOf(status.total),
            })}
          </p>
        )}
      </div>
    );
  else if (holds)
    detail = t("linux.rowReady", {
      size: sizeOf(holds.work + holds.logins + holds.system),
    });
  return (
    <SettingsRow title={t("linux.row")} detail={detail} wrap>
      {shut ? (
        <SettingsButton onClick={() => press(port.signInAnew(), asked)}>
          {t("linux.shutSign")}
        </SettingsButton>
      ) : status.reason === "notEnded" ? null : failed ? (
        <SettingsButton onClick={setUp}>{t("linux.again")}</SettingsButton>
      ) : status.state === "notReady" ? (
        <SettingsButton variant="default" onClick={setUp}>
          {t("linux.start")}
        </SettingsButton>
      ) : status.state === "downloading" ? (
        <SettingsButton onClick={() => press(port.cancel(), asked)}>
          {t("linux.stop")}
        </SettingsButton>
      ) : null}
    </SettingsRow>
  );
}

function KeepRow({ port }: { port: LinuxPort }) {
  const t = useT();
  const read = useCallback(() => port.login(), [port]);
  const { data: login, refresh } = usePolled(read);
  if (!login) return null;
  const on = login !== "off";
  const blocked = login === "blocked";
  return (
    <SettingsRow
      title={t("linux.keep")}
      detail={
        blocked ? (
          <p role="alert" className="text-danger">
            {t("linux.keepBlocked")}
          </p>
        ) : (
          t("linux.keepAbout")
        )
      }
      wrap
    >
      {blocked && (
        <SettingsButton onClick={() => press(port.openLoginSettings())}>
          {t("linux.keepOpen")}
        </SettingsButton>
      )}
      <SettingsSwitch
        label={t("linux.keep")}
        checked={on}
        onChange={(next) => press(port.setLogin(next), refresh)}
      />
    </SettingsRow>
  );
}

function OldRows({ port }: { port: LinuxPort }) {
  const t = useT();
  const format = useFormat();
  const read = useCallback(() => port.oldLogins(), [port]);
  const { data, refresh } = usePolled(read);
  return data?.map((old) => (
    <SettingsRow
      key={old.name}
      title={t("linux.old")}
      detail={t("linux.oldAbout", {
        date: format.date(old.at, { dateStyle: "medium" }),
        size: sizeOf(old.bytes),
      })}
    >
      <SettingsButton
        onClick={() => press(port.removeOldLogins(old.name), refresh)}
      >
        {t("linux.oldRemove")}
      </SettingsButton>
    </SettingsRow>
  ));
}
