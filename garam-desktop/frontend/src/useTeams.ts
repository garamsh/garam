import type { BotStatus } from "@garam/design/components/status-mark";
import { Stage } from "../bindings/github.com/garamsh/garam/lib/cowork";
import { useCallback, useEffect, useMemo, useState } from "react";

import { message } from "./message";
import type { Core } from "./place";
import { answeredInTime } from "./tasks";
import { type Presence, readMembers, type Team, teamTree } from "./teams";
import { useT } from "./i18n";

// Who a team may hold, as the screens draw them.
export interface Person {
  id: string;
  name: string;
  bot: boolean;
  // A person's role in the organization, none for a bot.
  role?: string;
  you?: boolean;
  // Only a bot is ever at work.
  status?: BotStatus;
  // What the person is on, of the tasks the viewer may read.
  doing?: string;
}

interface Read {
  teams: Team[];
  people: Person[];
  botsUnread: boolean;
  presence: Presence[];
  doing: ReadonlyMap<string, string>;
}

const STATUSES = ["online", "away", "offline", "working"] as const;

// An organization's teams and who they hold, read once and again when
// something here changes them. Each team's members are a read of their
// own, which fills in as it answers.
export function useTeams(core: Core, org: string) {
  const t = useT();
  const [data, setData] = useState<Read>();
  const [failure, setFailure] = useState<string>();
  const [members, setMembers] = useState<ReadonlyMap<string, string[] | null>>(
    new Map(),
  );
  const [asked, setAsked] = useState(0);

  // biome-ignore lint/correctness/useExhaustiveDependencies: rereads
  useEffect(() => {
    let current = true;
    const stale = () => !current;
    // What is not the teams themselves leaves them drawn where it did
    // not answer: a face with no name or no mark.
    const or = <T>(work: Promise<T>, none: T) =>
      answeredInTime(work).catch(() => none);
    Promise.all([
      answeredInTime(core.teams(org)),
      answeredInTime(core.members(org)),
      or(core.teamBots(org), null),
      or(core.presence(org), []),
      core.tasks ? or(core.tasks.inbox(), undefined) : undefined,
    ]).then(
      ([teams, people, bots, presence, inbox]) => {
        if (!current) return;
        // The inbox holds the tasks that name the viewer, so this says
        // what a person is on of those alone.
        const doing = new Map<string, string>();
        for (const task of inbox?.tasks ?? []) {
          if (task.org !== org || task.stage !== Stage.StageDoing) continue;
          if (!task.assignee.bot && !doing.has(task.assignee.id))
            doing.set(task.assignee.id, task.title);
        }
        setData({
          teams,
          presence,
          doing,
          botsUnread: !bots,
          people: [
            ...(people ?? []).map((one) => ({
              id: one.id,
              name: one.name,
              role: one.role,
              you: one.you,
              bot: false,
            })),
            ...(bots ?? []).map((one) => ({
              id: one.id,
              name: one.name,
              bot: true,
            })),
          ],
        });
        setFailure(undefined);
        // A team gone since is forgotten; one read before keeps its
        // members until it answers again.
        setMembers(
          (now) =>
            new Map(
              teams.flatMap(({ id }) => {
                const found = now.get(id);
                return found ? [[id, found]] : [];
              }),
            ),
        );
        void readMembers(
          teams,
          (team) => core.teamMembers(org, team),
          (team, found) => setMembers((now) => new Map(now).set(team, found)),
          stale,
        );
      },
      (error) => current && setFailure(message(error, t)),
    );
    return () => {
      current = false;
    };
  }, [core, org, asked, t]);

  const refresh = useCallback(() => setAsked((n) => n + 1), []);

  const people = useMemo(() => {
    const status = new Map(data?.presence.map((p) => [p.who, p.status]));
    return new Map(
      (data?.people ?? []).map((one): [string, Person] => [
        one.id,
        {
          ...one,
          status: STATUSES.find((s) => s === status.get(one.id)),
          doing: data?.doing.get(one.id),
        },
      ]),
    );
  }, [data]);
  const tree = useMemo(() => teamTree(data?.teams ?? []), [data]);
  // Someone a team holds whom no list names goes by the end of their
  // name.
  const person = useCallback(
    (id: string): Person =>
      people.get(id) ?? {
        id,
        name: id.split(/[/:]/).pop() || id,
        bot: /(^|\/)bot\//.test(id),
      },
    [people],
  );

  return {
    teams: data?.teams,
    tree,
    people,
    person,
    members,
    botsUnread: !!data?.botsUnread,
    failure,
    refresh,
  };
}

export type Teamwork = ReturnType<typeof useTeams>;
