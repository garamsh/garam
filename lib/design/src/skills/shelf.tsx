import { GlobeIcon, GraduationCapIcon, SearchIcon } from "lucide-react";
import { type ReactNode, useCallback, useState } from "react";

import { Rows } from "../components/rows-loading";
import { Button } from "../ui/button";
import { Input } from "../ui/input";
import { useEnv } from "./env";
import { STATES } from "./in-use";
import type { OrgShelf, OwnSkill, PublicSkill } from "./library-port";
import type { Skill } from "./port";
import { SkillRow } from "./skill-row";
import { useTargetWords } from "./target";

function Heading({ title, count }: { title: string; count?: number }) {
  return (
    <h2 className="flex gap-1.5 pb-1.5 text-name font-bold">
      {title}
      {count !== undefined && (
        <span className="font-normal text-muted-foreground tabular-nums">
          {count}
        </span>
      )}
    </h2>
  );
}

function Section({
  title,
  count,
  children,
}: {
  title: string;
  count: number;
  children: ReactNode;
}) {
  return (
    <section aria-label={title} className="mt-6">
      <Heading title={title} count={count} />
      <ul className="-mx-3">{children}</ul>
    </section>
  );
}

// Where nothing is given yet, which is what there is to do.
function Nobody() {
  const { t } = useEnv();
  return <span className="text-brand">{t("shelf.nobody")}</span>;
}

// Which of the person's own bots a skill goes to, by name. Empty while
// the bots are read.
function useMineWords(bots: { id: string; name: string }[] | undefined) {
  const { t } = useEnv();
  return (skill: OwnSkill): ReactNode => {
    if (skill.bots === "all") return t("shelf.allMine");
    if (!skill.bots.length) return <Nobody />;
    if (!bots) return "";
    const named = bots
      .filter((bot) => skill.bots.includes(bot.id))
      .map((bot) => bot.name);
    return named.length ? named.join(", ") : <Nobody />;
  };
}

// One organization's skills: those it holds, and those of the person's
// own bots that it no longer answers among them.
function OrgSection({
  org,
  referred,
  openOwn,
  openOrg,
}: {
  org: OrgShelf;
  referred: OwnSkill[];
  openOwn: (id: string) => void;
  openOrg: (org: string, skill: string) => void;
}) {
  const { t } = useEnv();
  const { words } = useTargetWords(org.teams, org.teams === undefined);
  const place = (skill: Skill) => {
    if (!skill.on && skill.version !== undefined) return t("shelf.off");
    if (skill.version === undefined) return <Nobody />;
    return skill.target?.all
      ? t("shelf.wholeOrg", { org: org.name })
      : words(skill.target);
  };
  const own = new Map(referred.map((one) => [one.origin.skill, one]));
  const held = new Set(org.skills.map((skill) => skill.id));
  const gone = referred.filter((one) => !held.has(one.origin.skill ?? ""));
  return (
    <Section
      title={t("shelf.org", { org: org.name })}
      count={org.skills.length + gone.length}
    >
      {org.skills.map((skill) => {
        const mine = own.get(skill.id);
        return (
          <SkillRow
            key={skill.id}
            icon={<GraduationCapIcon />}
            name={skill.name || t("skills.unreadable")}
            summary={skill.summary}
            open={() => (mine ? openOwn(mine.id) : openOrg(org.id, skill.id))}
            end={place(skill)}
          />
        );
      })}
      {gone.map((one) => (
        <SkillRow
          key={one.id}
          icon={<GraduationCapIcon />}
          name={one.state ? t("library.org.skill") : one.name}
          summary={one.state ? t(STATES[one.state]) : one.summary}
          open={() => openOwn(one.id)}
        />
      ))}
    </Section>
  );
}

// Every skill the person has to do with, on one screen: their own, each
// organization's, and the public list, each with where it is given.
export function SkillShelf({
  mine,
  bots,
  orgs,
  open,
  added,
  openOwn,
  openOrg,
  openPublic,
  give,
}: {
  // Each is absent until it is read.
  mine: OwnSkill[] | undefined;
  bots: { id: string; name: string }[] | undefined;
  orgs: OrgShelf[] | undefined;
  open: PublicSkill[] | undefined;
  // Whether a public skill is the person's already.
  added?: (skill: PublicSkill) => boolean;
  openOwn: (id: string) => void;
  openOrg: (org: string, skill: string) => void;
  openPublic: (id: string) => void;
  give: (skill: PublicSkill) => void;
}) {
  const { t } = useEnv();
  const [search, setSearch] = useState("");
  const mineWords = useMineWords(bots);
  const referred = useCallback(
    (org: string) =>
      (mine ?? []).filter(
        (one) => one.origin.kind === "org" && one.origin.orgID === org,
      ),
    [mine],
  );
  const written = (mine ?? []).filter((one) => one.origin.kind !== "org");
  const words = search.trim().toLocaleLowerCase();
  const found = (open ?? []).filter((one) =>
    `${one.name}\n${one.summary}`.toLocaleLowerCase().includes(words),
  );
  const isAdded = added ?? ((skill) => !!skill.added);
  if (!mine && !orgs && !open)
    return <Rows label={t("skills.reading")} avatar={false} />;
  return (
    <>
      {!!written.length && (
        <Section title={t("shelf.mine")} count={written.length}>
          {written.map((skill) => (
            <SkillRow
              key={skill.id}
              icon={<GraduationCapIcon />}
              name={skill.name}
              summary={skill.summary}
              mark={skill.newer && t("library.newer")}
              open={() => openOwn(skill.id)}
              end={mineWords(skill)}
            />
          ))}
        </Section>
      )}
      {(orgs ?? [])
        .filter((org) => org.skills.length || referred(org.id).length)
        .map((org) => (
          <OrgSection
            key={org.id}
            org={org}
            referred={referred(org.id)}
            openOwn={openOwn}
            openOrg={openOrg}
          />
        ))}
      {!!open?.length && (
        <section aria-label={t("shelf.public")} className="mt-6">
          <Heading title={t("shelf.public")} />
          <div className="relative">
            <SearchIcon
              aria-hidden
              className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground"
            />
            <Input
              value={search}
              aria-label={t("library.search")}
              placeholder={t("shelf.search")}
              onChange={(event) => setSearch(event.target.value)}
              className="h-11 rounded-xl border-0 bg-muted pl-10 text-name md:text-name"
            />
          </div>
          <ul className="-mx-3 pt-1">
            {found.map((skill) => (
              <SkillRow
                key={skill.id}
                icon={<GlobeIcon />}
                name={skill.name}
                summary={skill.summary}
                open={() => openPublic(skill.id)}
                action={
                  isAdded(skill) ? (
                    <span className="text-sm text-muted-foreground">
                      {t("library.added")}
                    </span>
                  ) : (
                    <Button
                      variant="secondary"
                      onClick={() => give(skill)}
                      className="h-8 rounded-row px-3 font-semibold"
                    >
                      {t("shelf.give")}
                    </Button>
                  )
                }
              />
            ))}
          </ul>
          {!found.length && (
            <p className="py-3 text-sm text-muted-foreground">
              {t("library.noMatch")}
            </p>
          )}
        </section>
      )}
    </>
  );
}
