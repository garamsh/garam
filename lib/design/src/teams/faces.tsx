import { StatusFace } from "../components/status-mark";
import { Avatar, AvatarFallback } from "../ui/avatar";

import { BotAvatar } from "../components/bot-avatar";
import { lookOfAnswer, parseBotLook } from "../lib/bot-look";
import { useEnv, useT } from "./env";
import type { Person, Teamwork } from "./use-teams";

// The faces the mockups draw, in pixels: of a team's lead, of the faces
// a team is shown by, and of a row of members.
export const LEAD_FACE = 24;
export const TEAM_FACE = 30;
export const ROW_FACE = 34;
// Of a row of a block.
export const BLOCK_FACE = 32;

type FaceSize =
  typeof LEAD_FACE | typeof TEAM_FACE | typeof BLOCK_FACE | typeof ROW_FACE;

const PERSON_FACE: Record<FaceSize, string> = {
  24: "size-6",
  30: "size-7.5",
  32: "size-8",
  34: "size-8.5",
};

// A member or a bot with the mark of what they last reported; none
// where they reported nothing.
export function Face({ person, size }: { person: Person; size: FaceSize }) {
  const { t, looks, seed } = useEnv();
  const drawn = person.bot && seed ? seed(person) : person.id;
  const face = person.bot ? (
    <span className="flex overflow-hidden rounded-full bg-muted">
      <BotAvatar
        botId={drawn}
        look={
          person.look
            ? lookOfAnswer(person.look, drawn)
            : parseBotLook(looks.get(person.id) ?? "", drawn)
        }
        size={size}
      />
    </span>
  ) : (
    <Avatar className={PERSON_FACE[size]}>
      <AvatarFallback>{[...person.name][0]}</AvatarFallback>
    </Avatar>
  );
  return (
    <StatusFace
      {...(person.bot
        ? { kind: "bot", status: person.status }
        : {
            kind: "person",
            status: person.status === "working" ? undefined : person.status,
          })}
      size={size}
      label={
        person.status
          ? (person.statusLabel ?? t(`team.status.${person.status}`))
          : ""
      }
    >
      {face}
    </StatusFace>
  );
}

// The first few faces of a team and how many more there are.
export function Faces({
  work,
  members,
  most,
}: {
  work: Teamwork;
  members: string[];
  most: number;
}) {
  const t = useT();
  return (
    <span className="flex min-w-0 items-center gap-3">
      {members.slice(0, most).map((id) => (
        <span key={id} className="flex" title={work.person(id).name}>
          <Face person={work.person(id)} size={TEAM_FACE} />
          <span className="sr-only">{work.person(id).name}</span>
        </span>
      ))}
      {members.length > most && (
        <span className="text-xs whitespace-nowrap text-muted-foreground">
          {t("team.more", { count: String(members.length - most) })}
        </span>
      )}
      {members.length === 0 && (
        <span className="text-xs text-muted-foreground">{t("team.empty")}</span>
      )}
    </span>
  );
}
