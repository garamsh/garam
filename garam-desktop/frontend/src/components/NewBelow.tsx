import { Button } from "@garam/design/ui/button";
import { ArrowDownIcon } from "lucide-react";

import { useT } from "../i18n";

// Says that something new was said below what is being read, and goes
// there.
export function NewBelow({ go }: { go: () => void }) {
  const t = useT();
  return (
    <Button
      type="button"
      variant="outline"
      size="sm"
      className="self-center"
      onClick={go}
    >
      <ArrowDownIcon aria-hidden />
      {t("conversation.newBelow")}
    </Button>
  );
}
