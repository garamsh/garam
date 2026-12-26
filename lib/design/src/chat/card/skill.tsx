import {
  BookOpenIcon,
  FileIcon,
  GlobeIcon,
  type LucideIcon,
  UserIcon,
  UsersIcon,
} from "lucide-react";
import { useId, useState } from "react";

import { Bare } from "../../skills/bare";
import { factOf, type PartProps } from "./port";
import { cardBox, CardRow, CardTile, TargetButton } from "./row";

// The sources garam knows to be a member's own or an organization's. A
// skill from any other is said to be unchecked.
const WRITTEN_HERE = ["org", "own", "file"];

export function SkillPart({ card, port, busy, press }: PartProps) {
  const id = useId();
  const [open, setOpen] = useState<string>();
  const [texts, setTexts] = useState<Record<string, string>>({});
  const [failed, setFailed] = useState<string>();
  const read = port.read;
  const toggle = (pick: string) => {
    setFailed(undefined);
    if (open === pick) return setOpen(undefined);
    setOpen(pick);
    if (!read || texts[pick] !== undefined) return;
    read(card, pick).then(
      (text) => setTexts((was) => ({ ...was, [pick]: text })),
      (error: unknown) => setFailed(port.why(error)),
    );
  };
  return (
    <ul className={cardBox}>
      {card.choices.map((choice) => {
        const name = factOf(card, "name", choice.const);
        if (!name) return null;
        const of = `${id}${choice.const}`;
        const source = factOf(card, "source", choice.const) ?? "";
        const unchecked = !WRITTEN_HERE.includes(source);
        return (
          <CardRow
            key={choice.const}
            mark={
              <CardTile>
                <BookOpenIcon />
              </CardTile>
            }
            name={name}
            nameId={`${of}name`}
            tag={
              <SourceTag
                source={source}
                organization={factOf(card, "affiliation", choice.const)}
                say={port.say}
              />
            }
            summary={factOf(card, "summary", choice.const)}
            clip
            below={
              <>
                {(unchecked || read) && (
                  <p className="flex flex-wrap items-center gap-x-2 text-caption text-muted-foreground">
                    {unchecked && <span>{port.say("card.unchecked")}</span>}
                    {read && (
                      <button
                        type="button"
                        aria-expanded={open === choice.const}
                        aria-describedby={`${of}name`}
                        className="rounded-sm underline underline-offset-2 outline-none focus-visible:ring-3 focus-visible:ring-ring/50 max-md:min-h-10"
                        onClick={() => toggle(choice.const)}
                      >
                        {port.say(
                          open === choice.const
                            ? "card.read.close"
                            : "card.read",
                        )}
                      </button>
                    )}
                  </p>
                )}
                {open === choice.const && texts[choice.const] !== undefined && (
                  <div className="mt-2 max-h-80 overflow-y-auto">
                    <Bare
                      label={port.say("card.read.text")}
                      after={texts[choice.const]}
                      read
                    />
                  </div>
                )}
                {open === choice.const && failed && (
                  <p role="alert" className="text-xs text-destructive">
                    {failed}
                  </p>
                )}
              </>
            }
            button={
              <TargetButton
                id={of}
                target={`${of}name`}
                label={port.say("card.add")}
                disabled={busy}
                press={() => press({ action: "accept", pick: choice.const })}
              />
            }
          />
        );
      })}
    </ul>
  );
}

const TAGS = {
  public: [GlobeIcon, "card.source.public"],
  github: [GlobeIcon, "card.source.github"],
  file: [FileIcon, "card.source.file"],
  own: [UserIcon, "card.source.own"],
} as const;

function SourceTag({
  source,
  organization,
  say,
}: {
  source: string;
  organization?: string;
  say: PartProps["port"]["say"];
}) {
  let Icon: LucideIcon = UsersIcon;
  let label = source === "org" ? organization : undefined;
  if (source in TAGS) {
    const [icon, word] = TAGS[source as keyof typeof TAGS];
    Icon = icon;
    label = say(word);
  }
  if (!label) return null;
  return (
    <span className="inline-flex items-center gap-1.25 text-caption leading-5.25 font-medium text-muted-foreground">
      <Icon aria-hidden className="size-3" />
      <bdi>{label}</bdi>
    </span>
  );
}
