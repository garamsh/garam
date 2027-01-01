import type { ReactNode } from "react";

import { Button } from "../../ui/button";
import { ErrandFace, type ErrandFaceOf } from "./face";
import { particles } from "./josa";
import type { Errand, ErrandBotStatus, ErrandState } from "./model";
import type { ErrandT } from "./words";

// The bot's name stands apart in the sentence, wherever the language
// puts it.
const HERE = "\u0000";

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
// decision 9). Its owner starts a stopped one again, and one whose bot
// they paused with the bot.
export function ErrandLine({
  errand,
  mine,
  status,
  why,
  restart,
  paused,
  busy,
  signIn,
  face,
  t,
}: {
  errand: Errand;
  // Whether the reader is the errand's owner.
  mine: boolean;
  // The bot's status, where the reader knows it.
  status?: ErrandBotStatus;
  // Why a waiting one does not start, or a stopped one stopped, where
  // the reader's PC says it.
  why?: ReactNode;
  // Given to the owner alone, for one that is stopped or whose bot is.
  restart?: () => void;
  // Its owner paused the bot, which restart starts.
  paused?: boolean;
  busy?: boolean;
  // Given to the owner alone, for a bot that waits for a sign-in.
  signIn?: { label: string; open: () => void };
  face: ErrandFaceOf;
  t: ErrandT;
}) {
  const known = STATES.includes(errand.state) ? errand.state : "given";
  const said = known === "waiting" || known === "stopped" ? why : undefined;
  // One that is held does not start as its bot comes on.
  const state = known === "waiting" && said ? "given" : known;
  const { name } = errand.bot;
  const [before, after] = t(`errand.${mine ? "state" : "others"}.${state}`, {
    name: HERE,
    ga: particles(name).ga,
    owner: errand.owner.name,
  }).split(HERE);
  return (
    <div className="flex min-w-0 items-center gap-2 text-sm text-muted-foreground">
      <ErrandFace
        id={errand.bot.id}
        look={errand.bot.look}
        size={24}
        status={status}
        face={face}
        t={t}
      />
      <span className="min-w-0 wrap-anywhere">
        {before}
        {after !== undefined && (
          <>
            <span className="font-semibold text-foreground">{name}</span>
            {after}
          </>
        )}
        {said && <span className="block text-xs empty:hidden">{said}</span>}
      </span>
      {mine && said && signIn && (
        <Button
          variant="outline"
          size="sm"
          onClick={signIn.open}
          className="shrink-0 touch:min-h-11"
        >
          {signIn.label}
        </Button>
      )}
      {mine && restart && (
        <Button
          variant="outline"
          size="sm"
          disabled={busy}
          onClick={restart}
          className="shrink-0 touch:min-h-11"
        >
          {t(paused ? "errand.resume" : "errand.restart")}
        </Button>
      )}
    </div>
  );
}
