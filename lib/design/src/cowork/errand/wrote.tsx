import { ErrandFace, type ErrandFaceOf } from "./face";
import { particles } from "./josa";
import type { ErrandBotStatus, ErrandPerson } from "./model";
import type { ErrandT } from "./words";

// The bot's name stands apart in the sentence, wherever the language
// puts it.
const HERE = "\u0000";

// Under what an errand's bot wrote: that it wrote it for the assignee.
// Everybody who reads the task reads this.
export function ErrandWrote({
  bot,
  owner,
  at,
  status,
  face,
  t,
}: {
  // As the record of the errand has them.
  bot: ErrandPerson;
  owner: ErrandPerson;
  // When, as the app writes times.
  at?: string;
  status?: ErrandBotStatus;
  face: ErrandFaceOf;
  t: ErrandT;
}) {
  const [before, after = ""] = t("errand.wrote", {
    bot: HERE,
    ga: particles(bot.name).ga,
    owner: owner.name,
    eul: particles(owner.name).eul,
  }).split(HERE);
  return (
    <p className="flex min-w-0 items-center gap-2.5 text-sm text-muted-foreground">
      <ErrandFace
        id={bot.id}
        look={bot.look}
        size={24}
        status={status}
        face={face}
        t={t}
      />
      <span className="min-w-0 flex-1 wrap-anywhere">
        {before}
        <span className="font-semibold text-foreground">{bot.name}</span>
        {after}
      </span>
      {at && <time className="shrink-0 text-xs">{at}</time>}
    </p>
  );
}
