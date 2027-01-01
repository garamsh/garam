import { type SkillsEnv, useRead } from "@garam/design/skills/env";
import type {
  Skill,
  SeatSkillsPort,
  SkillDetail,
  SkillsPort,
} from "@garam/design/skills/port";
import { useCallback, useContext, useMemo } from "react";

import { useFormat, useT } from "../i18n";
import { LinkOpener } from "../lib/linkOpener";
import { codeOf, message } from "../lib/message";
import type { SkillCalls } from "../core/skillAdmin";
import { answeredInTime } from "../core/tasks";

type Listed = Awaited<ReturnType<SkillCalls["list"]>>;

const listed = (
  skill: Listed["items"] extends (infer T)[] | null ? T : never,
) => ({ ...skill, target: skill.target ?? undefined }) as Skill;

const membersOf = (calls: SkillCalls) => async (org: string) =>
  (await answeredInTime(calls.members(org))).map((member) => ({
    id: member.id,
    name: member.name || (member.id.split("/").pop() ?? member.id),
  }));

// The desktop's answers to the skills' screens, each read given its
// time.
export function skillsPort(calls: SkillCalls, account: string): SkillsPort {
  return {
    skills: async (org) => {
      const list = await answeredInTime(calls.list(account, org));
      return { mayApply: list.mayApply, items: (list.items ?? []).map(listed) };
    },
    skill: async (org, id) => {
      const skill = await answeredInTime(calls.skill(account, org, id));
      return {
        ...listed(skill),
        draft: skill.draft ?? undefined,
        versions: skill.versions ?? undefined,
      } as SkillDetail;
    },
    version: (org, skill, version) =>
      answeredInTime(calls.version(account, org, skill, version)),
    create: async (org, title) => ({
      id: await calls.create(account, org, title),
    }),
    apply: (org, skill, of) => calls.apply(account, org, skill, of),
    change: (org, skill, change) => calls.change(account, org, skill, change),
    remove: (org, skill) => calls.remove(account, org, skill),
    teams: async (org) =>
      (await answeredInTime(calls.teams(org))).map((team) => ({
        id: team.grn,
        name: team.name,
      })),
    members: membersOf(calls),
  };
}

// The same, for the owner of a seat's bot.
export function seatSkillsPort(
  calls: SkillCalls,
  account: string,
): SeatSkillsPort {
  return {
    waiting: async (org, seat) =>
      ((await answeredInTime(calls.waiting(account, org, seat))) ?? []).map(
        (one) => ({ ...one, accepted: one.accepted ?? undefined }),
      ),
    accept: (org, seat, of) =>
      calls.accept(account, org, seat, of.skill, of.version),
    members: membersOf(calls),
  };
}

// The words of the skills' screens, in the app's catalogue.
export function useSkillsEnv(): SkillsEnv {
  const t = useT();
  const format = useFormat();
  const openLink = useContext(LinkOpener);
  return useMemo(
    () => ({
      t: (word, values) => t(word, values),
      why: (error) => message(error, t),
      stale: (error) =>
        ["organization.skill_changed", "skill.changed"].includes(
          codeOf(error)?.code ?? "",
        ),
      open: openLink,
      when: (at) =>
        format.dateTime(at, { dateStyle: "medium", timeStyle: "short" }),
    }),
    [t, format, openLink],
  );
}

// What the organization's server answers of its skills to account: what
// it answers no list to is offered no screen of them, so data is absent
// while it is first read, on a server without them and where the read
// failed. An organization come back to has what it last answered while it
// is read again.
export function useSkills(
  calls: SkillCalls | undefined,
  account: string | undefined,
  org: string | undefined,
) {
  const load = useCallback(
    async () =>
      calls && account && org
        ? await skillsPort(calls, account).skills(org)
        : undefined,
    [calls, account, org],
  );
  const read = useRead(
    load,
    undefined,
    org ? { org, screen: "organization skills", id: account } : undefined,
  );
  return {
    ...read,
    reading: !!calls && !!account && !!org && !read.data && !read.failure,
  };
}
