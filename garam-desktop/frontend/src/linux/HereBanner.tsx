import { Banner } from "@garam/design/components/banner";
import { Button } from "@garam/design/ui/button";

import type { LinuxPort } from "../core/linux";
import { useT } from "../i18n";
import { press, useStatus } from "./useLinux";
import { sizeOf, useStuck, useWhy } from "./words";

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
