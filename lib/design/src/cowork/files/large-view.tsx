import { Maximize2Icon } from "lucide-react";
import type { ReactNode } from "react";

import { Button } from "../../ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
  DialogTrigger,
} from "../../ui/dialog";
import { FLAT_SHADE } from "../env/design";
import { useT } from "../env/env";
import { Shut } from "../page/shut";

// A file drawn as large as the window allows. Escape and ✕ close it, and
// the focus goes back to the button that opened it.
export function LargeView({
  name,
  children,
}: {
  name: string;
  children: ReactNode;
}) {
  const { t } = useT();
  return (
    <Dialog>
      <DialogTrigger asChild>
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label={t("file.open", { name })}
          title={t("file.open", { name })}
          className="touch:size-11"
        >
          <Maximize2Icon />
        </Button>
      </DialogTrigger>
      <DialogContent
        showCloseButton={false}
        overlayClassName={FLAT_SHADE}
        className="max-h-[90vh] grid-cols-1 overflow-auto sm:max-w-5xl"
      >
        <DialogTitle className="truncate pr-10">{name}</DialogTitle>
        <DialogDescription className="sr-only">{name}</DialogDescription>
        <div className="min-w-0">{children}</div>
        <Shut />
      </DialogContent>
    </Dialog>
  );
}
