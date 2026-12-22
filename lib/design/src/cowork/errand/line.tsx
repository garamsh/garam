import { Button } from "../../ui/button";
import { ErrandFace, type ErrandFaceOf } from "./face";
import { particles } from "./josa";
import type { Errand, ErrandBotStatus, ErrandState } from "./model";
import type { ErrandT } from "./words";

// A newer server's state is told as no more than that the bot has it.
const STATES: ErrandState[] = [
  "waiting",
  "working",
  "asking",
  "stopped",
  "given",
];

// What stands of an errand, under its task: the bot's face and a line
// saying where it is, which names its owner to anybody else (ADR-0398
// decision 9). A stopped one is started again by its owner.
export function ErrandLine({
  errand,
  mine,
  status,
  restart,
  busy,
  face,
  t,
}: {
  errand: Errand;
  // Whether the reader is the errand's owner.
  mine: boolean;
  // The bot's status, where the reader knows it.
  status?: ErrandBotStatus;
  // Given to the owner alone.
  restart?: () => void;
  busy?: boolean;
  face: ErrandFaceOf;
  t: ErrandT;
}) {
  const state = STATES.includes(errand.state) ? errand.state : "given";
  const { name } = errand.bot;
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
        {t(`errand.${mine ? "state" : "others"}.${state}`, {
          name,
          ga: particles(name).ga,
          owner: errand.owner.name,
        })}
      </span>
      {state === "stopped" && mine && restart && (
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
