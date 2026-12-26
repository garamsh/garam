import { Button } from "../../ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "../../ui/dialog";
import { FLAT_SHADE } from "../env/design";
import { useT } from "../env/env";

// Asked where a page is left with an edit the port would not keep: to
// stay with it, or to go and find it again when the page is next opened.
export function LeaveDialog({
  leaving,
}: {
  leaving: { stay: () => void; go: () => void } | null;
}) {
  const { t } = useT();
  return (
    <Dialog open={!!leaving} onOpenChange={(o) => !o && leaving?.stay()}>
      <DialogContent overlayClassName={FLAT_SHADE} showCloseButton={false}>
        <DialogHeader>
          <DialogTitle>{t("leave.title")}</DialogTitle>
          <DialogDescription>{t("leave.about")}</DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button
            variant="ghost"
            className="touch:h-11"
            onClick={() => leaving?.go()}
          >
            {t("leave.go")}
          </Button>
          <Button className="touch:h-11" onClick={() => leaving?.stay()}>
            {t("leave.stay")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
