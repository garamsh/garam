import { Button } from "../../ui/button";
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "../../ui/dialog";
import { FLAT_SHADE } from "../env/design";
import { useT } from "../env/env";

// Asked before the template above a page is written over: the one kept
// there is not one the history can be counted on to give back.
export function ReplaceTemplateDialog({
  name,
  keep,
  replace,
}: {
  // The template that would go; null where nothing is asked.
  name: string | null;
  keep: () => void;
  replace: () => void;
}) {
  const { t } = useT();
  return (
    <Dialog open={name !== null} onOpenChange={(o) => !o && keep()}>
      <DialogContent
        overlayClassName={FLAT_SHADE}
        showCloseButton={false}
        aria-describedby={undefined}
      >
        <DialogHeader>
          <DialogTitle>
            {t("template.replace", { name: name ?? "" })}
          </DialogTitle>
        </DialogHeader>
        <DialogFooter>
          <Button variant="ghost" className="touch:h-11" onClick={keep}>
            {t("template.keep")}
          </Button>
          <Button className="touch:h-11" onClick={replace}>
            {t("template.replaceYes")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
