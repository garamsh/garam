import { Button } from "@garam/design/ui/button";
import { DialogClose } from "@garam/design/ui/dialog";
import { SheetClose } from "@garam/design/ui/sheet";
import { XIcon } from "lucide-react";

import { useT } from "./i18n";

// The ✕ of a dialog or a side sheet, named in the screen's language.
export function Shut({ sheet = false }: { sheet?: boolean }) {
  const { t } = useT();
  const Close = sheet ? SheetClose : DialogClose;
  return (
    <Close asChild>
      <Button
        variant="ghost"
        size="icon-sm"
        aria-label={t("close")}
        title={t("close")}
        className={
          sheet
            ? "absolute top-3 right-3 touch:size-11"
            : "absolute top-2 right-2 touch:size-11"
        }
      >
        <XIcon />
      </Button>
    </Close>
  );
}
