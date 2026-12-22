import { Button } from "../../ui/button";
import { ErrandFace, type ErrandFaceOf } from "./face";
import type { Errand, ErrandBotStatus } from "./model";
import type { ErrandT } from "./words";

// What stands of an errand, under its task: the bot's face and a line
// saying where it is. A stopped one is started again by its owner.
export function ErrandLine({
  errand,
  status,
  restart,
  busy,
  face,
  t,
}: {
  errand: Errand;
  // The bot's status, where the reader knows it.
  status?: ErrandBotStatus;
  // Given to the owner alone.
  restart?: () => void;
  busy?: boolean;
  face: ErrandFaceOf;
  t: ErrandT;
}) {
  return (
    <div className="flex min-w-0 items-center gap-2.5 text-sm text-muted-foreground">
      <ErrandFace
        id={errand.bot.id}
        size={24}
        status={status}
        face={face}
        t={t}
      />
      <span className="min-w-0 wrap-anywhere">
        {t(`errand.state.${errand.state}`, { name: errand.bot.name })}
      </span>
      {errand.state === "stopped" && restart && (
        <Button
          variant="outline"
          size="sm"
          disabled={busy}
          onClick={restart}
          className="shrink-0 touch:min-h-11"
        >
          {t("errand.restart")}
        </Button>
      )}
    </div>
  );
}
