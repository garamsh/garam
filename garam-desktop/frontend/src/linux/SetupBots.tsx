import { BotAvatar } from "@garam/design/components/bot-avatar";
import { BOT_CHARACTERS } from "@garam/design/lib/bot-look";
import { Banner } from "@garam/design/components/banner";
import { Button } from "@garam/design/ui/button";

import type { LinuxPort } from "../core/linux";
import { useT } from "../i18n";
import { Bar } from "./Bar";
import { press, useStatus } from "./useLinux";
import { roomOf, sizeOf, useStuck, useWhy } from "./words";

// Stands where the first bot is named, until bots can run on this Mac.
export function SetupBots({ port }: { port: LinuxPort }) {
  const t = useT();
  const why = useWhy();
  const stuck = useStuck();
  const { status, refresh } = useStatus(port);
  if (!status) return null;
  if (status.reason === "otherKey")
    return <SignInShut port={port} asked={refresh} />;
  if (status.state === "removing")
    return status.stuck ? (
      <div className="flex flex-col items-center gap-4 p-10 text-center">
        <p role="alert" className="max-w-md text-sm break-keep text-danger">
          {stuck(status.left ?? [])}
        </p>
        <Button onClick={() => press(port.removeAll(), refresh)}>
          {t("linux.again")}
        </Button>
      </div>
    ) : (
      <p role="status" className="p-10 text-center text-muted-foreground">
        {t("linux.wiping")}
      </p>
    );
  // It is tried again by itself, and the person has nothing to press.
  if (status.reason === "notEnded")
    return (
      <p
        role="alert"
        className="mx-auto max-w-md p-10 text-center text-sm text-balance break-keep text-danger"
      >
        {why(status)}
      </p>
    );
  // It starts by itself once there is room, and the person has nothing
  // to press.
  if (status.state === "full")
    return (
      <div className="flex flex-col gap-6 px-4 pt-8 md:px-10 md:pt-7.5">
        <h1 className="screen-title">{t("menu.mybots")}</h1>
        <SpaceNotice port={port} />
      </div>
    );
  const failed = status.state === "failed";
  const idle = status.state === "notReady";
  const setUp = () => press(port.setUp(), refresh);
  return (
    <div className="flex min-h-[min(34rem,80vh)] flex-col items-center justify-center gap-4 px-4 text-center">
      <BotAvatar look={BOT_CHARACTERS[0]!.look} size={150} />
      <h1 className="screen-title">
        {t(failed ? "linux.failed" : idle ? "linux.title" : "linux.doing")}
      </h1>
      <div className="flex min-h-32 w-full flex-col items-center gap-4">
        {idle && (
          <>
            {/* Nothing is said of a size that is not known. */}
            {status.download > 0 && (
              <p className="max-w-md text-sm text-balance break-keep text-muted-foreground">
                {t("linux.body", { size: sizeOf(status.download) })}{" "}
                {t("linux.bodyRoom", { need: roomOf(status.need) })}
              </p>
            )}
            <Button size="lg" className="px-4" onClick={setUp}>
              {t("linux.start")}
            </Button>
          </>
        )}
        {status.state === "downloading" && (
          <div className="flex w-80 flex-col items-center gap-3">
            <Bar
              label={t("linux.doing")}
              got={status.got}
              total={status.total}
            />
            {status.total > 0 && (
              <p
                role="status"
                className="text-sm text-muted-foreground tabular-nums"
              >
                {t("linux.got", {
                  done: sizeOf(status.got),
                  all: sizeOf(status.total),
                })}
              </p>
            )}
            <Button
              variant="ghost"
              onClick={() => press(port.cancel(), refresh)}
            >
              {t("linux.stop")}
            </Button>
          </div>
        )}
        {(status.state === "starting" || status.state === "ready") && (
          <p role="status" className="text-sm text-muted-foreground">
            {t("linux.starting")}
          </p>
        )}
        {failed && (
          <>
            <p
              role="alert"
              className="max-w-md text-sm text-balance break-keep text-danger"
            >
              {why(status)}
            </p>
            <Button size="lg" className="px-4" onClick={setUp}>
              {t("linux.again")}
            </Button>
          </>
        )}
      </div>
    </div>
  );
}

// Stands where the bots are listed, while their sign-ins cannot be
// opened.
export function SignInShut({
  port,
  asked,
}: {
  port: LinuxPort;
  asked: () => void;
}) {
  const t = useT();
  return (
    <div className="flex flex-col items-start gap-4 px-4 pt-8 md:px-10 md:pt-7.5">
      <div className="flex max-w-prose flex-col gap-2">
        <h1 className="screen-title">{t("linux.shutTitle")}</h1>
        <p className="text-sm break-keep text-pretty text-muted-foreground">
          {t("linux.shutBody")}
        </p>
      </div>
      <Button onClick={() => press(port.signInAnew(), asked)}>
        {t("linux.shutSign")}
      </Button>
    </div>
  );
}

// Stands above the bots of other PCs, until bots can run on this Mac too.
// It is set up where it stands.
export function HereBanner({ port }: { port: LinuxPort }) {
  const t = useT();
  const why = useWhy();
  const stuck = useStuck();
  const { status, refresh } = useStatus(port);
  if (!status) return null;
  const button = (label: string, asked: () => Promise<unknown>) => (
    <Button onClick={() => press(asked(), refresh)}>{label}</Button>
  );
  const banner = (
    tone: "info" | "danger",
    title: string,
    body?: string,
    action?: React.ReactNode,
  ) => (
    <Banner
      tone={tone}
      title={title}
      action={action}
      className="items-center text-sm"
    >
      {body}
    </Banner>
  );
  const again = button(t("linux.again"), () => port.setUp());
  if (status.reason === "otherKey")
    return banner(
      "danger",
      t("linux.shutTitle"),
      t("linux.shutBody"),
      button(t("linux.shutSign"), () => port.signInAnew()),
    );
  if (status.state === "removing")
    return status.stuck
      ? banner(
          "danger",
          stuck(status.left ?? []),
          undefined,
          button(t("linux.again"), () => port.removeAll()),
        )
      : banner("info", t("linux.wiping"));
  // It is tried again by itself, and the person has nothing to press.
  if (status.reason === "notEnded") return banner("danger", why(status));
  if (status.state === "failed")
    return banner("danger", t("linux.failed"), why(status), again);
  if (status.state === "notReady")
    return banner(
      "info",
      t("linux.here"),
      // Nothing is said of a size that is not known.
      status.download > 0
        ? t("linux.hereAbout", { size: sizeOf(status.download) })
        : t("linux.only"),
      button(t("linux.start"), () => port.setUp()),
    );
  if (status.state === "downloading")
    return banner(
      "info",
      t("linux.doing"),
      status.total > 0
        ? t("linux.got", {
            done: sizeOf(status.got),
            all: sizeOf(status.total),
          })
        : undefined,
      button(t("linux.stop"), () => port.cancel()),
    );
  return banner("info", t("linux.doing"), t("linux.starting"));
}

// Says above the bots of this Mac that its disk has too little free
// room for them, and how much more is to be freed.
export function SpaceNotice({ port }: { port: LinuxPort }) {
  const t = useT();
  const { status } = useStatus(port);
  const full = status?.state === "full" || status?.short === "held";
  if (!status || (!full && !status.short)) return null;
  return (
    <Banner
      tone={full ? "danger" : "warn"}
      title={t(full ? "linux.full" : "linux.low")}
      className="text-sm"
    >
      {t(full ? "linux.fullAbout" : "linux.lowAbout", {
        more: roomOf(status.more),
      })}
    </Banner>
  );
}
