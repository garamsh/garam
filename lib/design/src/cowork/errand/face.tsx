import type { ReactNode } from "react";

import { StatusMark } from "../../components/status-mark";
import type { AnsweredLook } from "../../lib/bot-look";
import type { ErrandBotStatus } from "./model";
import type { ErrandT } from "./words";

// How the app draws a bot's face: with the look garam answered, or
// where it answered none, with the one the app has for it.
export type ErrandFaceOf = (
  id: string,
  size: number,
  look?: AnsweredLook | null,
) => ReactNode;

// A bot's face, with its status on it where that is known.
export function ErrandFace({
  id,
  look,
  size,
  status,
  face,
  t,
}: {
  id: string;
  look?: AnsweredLook | null;
  size: number;
  status?: ErrandBotStatus;
  face: ErrandFaceOf;
  t: ErrandT;
}) {
  return (
    <span className="relative shrink-0">
      {face(id, size, look)}
      {status && (
        <StatusMark
          kind="bot"
          status={status}
          face={size}
          label={t(`errand.bot.${status}`)}
          className="absolute -right-0.5 -bottom-0.5"
        />
      )}
    </span>
  );
}
