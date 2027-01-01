import { Button } from "@garam/design/ui/button";
import { useEffect, useState } from "react";

import type { Core } from "../core/place";
import { useT } from "../i18n";

// Opens org's data in the console, where an owner alone is let to it. A
// role that is not read is no owner's.
export function CompanyData({
  core,
  org,
  open,
}: {
  core: Pick<Core, "organizationRole">;
  org: string;
  open: (org: string) => void;
}) {
  const t = useT();
  const [owned, setOwned] = useState<string>();
  useEffect(() => {
    let current = true;
    core.organizationRole(org).then(
      (role) => current && setOwned(role === "owner" ? org : undefined),
      () => current && setOwned(undefined),
    );
    return () => {
      current = false;
    };
  }, [core, org]);
  if (owned !== org) return null;
  return (
    <Button
      variant="outline"
      className="h-9 rounded-row border-foreground/16 px-3 text-sm touch:min-h-11"
      onClick={() => open(org)}
    >
      {t("inbox.companyData")}
    </Button>
  );
}
