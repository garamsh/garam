import { Banner } from "@garam/design/components/banner";

import type { LinuxPort } from "../core/linux";
import { useT } from "../i18n";
import { useStatus } from "./useLinux";
import { roomOf } from "./words";

// Says above the bots of this Mac that its disk has too little free room
// for them, and how much more is to be freed.
export function SpaceNotice({ port }: { port: LinuxPort }) {
  const t = useT();
  const { status } = useStatus(port);
  const full = status?.state === "full" || !!status?.held;
  if (!status || (!full && !status.low)) return null;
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
