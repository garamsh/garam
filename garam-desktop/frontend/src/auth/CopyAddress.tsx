import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import { useT } from "../i18n";

// Copies a sign-in page's address, for where no browser opened. The
// address is written nowhere else.
export function CopyAddress({ url }: { url: string }) {
  const t = useT();
  const [copied, setCopied] = useState<string>();
  return (
    <Button
      type="button"
      variant="ghost"
      size="sm"
      onClick={() =>
        void navigator.clipboard?.writeText(url).then(
          () => setCopied(url),
          () => setCopied(undefined),
        )
      }
    >
      {copied === url ? t("signIn.addressCopied") : t("signIn.copyAddress")}
    </Button>
  );
}
