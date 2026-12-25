import { useHeldScroll } from "@garam/design/hooks/use-held";

import { OrgRequests } from "./OrgRequests";
import type { Core } from "./place";

// What is left of the organization's administration outside Settings:
// the bots members applied to register, until the Teams screen takes
// them.
export function OrgAdmin({ core, org }: { core: Core; org: string }) {
  const scrolled = useHeldScroll({ org, screen: "admin", id: "requests" });
  return (
    <div
      ref={scrolled}
      className="flex min-w-0 flex-1 flex-col gap-4 overflow-y-auto p-6"
    >
      <OrgRequests core={core} org={org} />
    </div>
  );
}
