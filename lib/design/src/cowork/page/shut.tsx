import { XIcon } from "lucide-react";

import { Button } from "../../ui/button";
import { DialogClose } from "../../ui/dialog";
import { SheetClose } from "../../ui/sheet";
import { useT } from "../env/env";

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
