import { StatusFace } from "../components/status-mark";
import { Avatar, AvatarFallback } from "../ui/avatar";

import { BotAvatar } from "../components/bot-avatar";
import { parseBotLook } from "../lib/bot-look";
import { useEnv, useT } from "./env";
import type { Person, Teamwork } from "./use-teams";

// A member or a bot with the mark of what they last reported; none
// where they reported nothing.
export function Face({ person, size }: { person: Person; size: 24 | 32 | 40 }) {
  const { t, looks, seed } = useEnv();
  const drawn = person.bot && seed ? seed(person) : person.id;
  const face = person.bot ? (
    <span className="overflow-hidden rounded-full bg-muted">
      <BotAvatar
        botId={drawn}
        look={parseBotLook(looks.get(person.id) ?? "", drawn)}
        size={size}
      />
    </span>
  ) : (
    <Avatar size={size === 24 ? "sm" : size === 32 ? "default" : "lg"}>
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
      label={person.status ? t(`team.status.${person.status}`) : ""}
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
  size = 32,
}: {
  work: Teamwork;
  members: string[];
  most: number;
  size?: 24 | 32 | 40;
}) {
  const t = useT();
  return (
    <span className="flex min-w-0 items-center gap-2">
      {members.slice(0, most).map((id) => (
        <span key={id} title={work.person(id).name}>
          <Face person={work.person(id)} size={size} />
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
