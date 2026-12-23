import { useCallback, useEffect, useMemo, useState } from "react";

import type { BotStatus } from "../components/status-mark";
import { useEnv } from "./env";
import type { Team, TeamsPort } from "./port";
import { readMembers, teamTree } from "./tree";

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
  presence: { who: string; status: string }[];
  doing: ReadonlyMap<string, string>;
}

const STATUSES = ["online", "away", "offline", "working"] as const;

// An organization's teams and who they hold, read once and again when
// something here changes them. Each team's members are a read of their
// own, which fills in as it answers.
export function useTeams(port: TeamsPort, org: string) {
  const { why } = useEnv();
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
    const or = <T>(work: Promise<T>, none: T) => work.catch(() => none);
    Promise.all([
      port.teams(org),
      port.members(org),
      or(port.teamBots(org), null),
      or(port.presence(org), []),
      port.doing ? or(port.doing(org), undefined) : undefined,
    ]).then(
      ([teams, people, bots, presence, doing]) => {
        if (!current) return;
        setData({
          teams,
          presence,
          doing: doing ?? new Map(),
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
          (team) => port.teamMembers(org, team),
          (team, found) => setMembers((now) => new Map(now).set(team, found)),
          stale,
        );
      },
      (error) => current && setFailure(why(error)),
    );
    return () => {
      current = false;
    };
  }, [port, org, asked, why]);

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
