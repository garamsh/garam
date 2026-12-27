import type { AnsweredLook } from "../lib/bot-look";
import { useCallback, useEffect, useMemo, useState } from "react";

import type { BotStatus } from "../components/status-mark";
import { useHeldRead } from "../hooks/use-held";
import { useEnv } from "./env";
import type { Team, TeamAct, TeamsPort } from "./port";
import { readMembers, teamTree } from "./tree";

// Who a team may hold, as the screens draw them.
export interface Person {
  id: string;
  name: string;
  bot: boolean;
  // A person's role in the organization, none for a bot.
  role?: string;
  you?: boolean;
  // Who registered a bot a person runs.
  owner?: string;
  // The look garam answered with a bot, which goes before the app's own.
  look?: AnsweredLook | null;
  // Only a bot is ever at work.
  status?: BotStatus;
  // What the status's mark is called, where the app says why it stands.
  statusLabel?: string;
  // The line they say of what they do.
  about?: string;
  // What the person is on, of the tasks the viewer may read.
  doing?: string;
}

interface Read {
  org: string;
  teams: Team[];
  people: Person[];
  botsUnread: boolean;
  peopleUnread: boolean;
  presence: Awaited<ReturnType<TeamsPort["presence"]>>;
  doing: ReadonlyMap<string, string>;
  abouts: ReadonlyMap<string, string>;
}

// What the screen draws of its reads, held for when it is come back to.
interface Drawn {
  data: Read;
  members: ReadonlyMap<string, string[] | null>;
  denied: ReadonlySet<string>;
}

const STATUSES = ["online", "away", "offline", "working"] as const;

// An organization's teams and who they hold, read once and again when
// something here changes them. Each team's members are a read of their
// own, which fills in as it answers.
export function useTeams(port: TeamsPort, org: string) {
  const { why } = useEnv();
  const [kept, hold, drop] = useHeldRead<Drawn>({ org, screen: "teams" });
  const [data, setData] = useState(kept?.data);
  const [failure, setFailure] = useState<string>();
  const [members, setMembers] = useState<ReadonlyMap<string, string[] | null>>(
    () => kept?.members ?? new Map(),
  );
  const [asked, setAsked] = useState(0);
  const [denied, setDenied] = useState<ReadonlySet<string>>(
    () => kept?.denied ?? new Set(),
  );

  // biome-ignore lint/correctness/useExhaustiveDependencies: rereads
  useEffect(() => {
    let current = true;
    const stale = () => !current;
    // What is not the teams themselves leaves them drawn where it did
    // not answer: a face with no name or no mark.
    const or = <T>(work: Promise<T>, none: T) => work.catch(() => none);
    Promise.all([
      port.teams(org),
      or(port.members(org), undefined),
      or(port.teamBots(org), null),
      or(port.presence(org), []),
      port.doing ? or(port.doing(org), undefined) : undefined,
      port.botsPartly ? or(port.botsPartly(org), true) : false,
    ]).then(
      ([teams, people, bots, presence, doing, partly]) => {
        if (!current) return;
        setData((before) => ({
          org,
          teams,
          presence,
          doing: doing ?? new Map(),
          abouts: before?.abouts ?? new Map(),
          botsUnread: !bots || partly,
          peopleUnread: !people,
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
              owner: one.owner,
              look: one.look,
              bot: true,
            })),
          ],
        }));
        setFailure(undefined);
        // Read apart, so that no screen waits for them; a line not read
        // leaves the role in its place.
        const ids = [...(people ?? []), ...(bots ?? [])].map(({ id }) => id);
        if (port.abouts && ids.length)
          void port.abouts(org, ids).then(
            (abouts) => current && setData((now) => now && { ...now, abouts }),
            () => undefined,
          );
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
        if (port.denied)
          port
            .denied(
              org,
              teams.map(({ id }) => id),
            )
            .then(
              (found) => current && setDenied(found),
              // Not knowing leaves each change to the platform.
              () => current && setDenied(new Set()),
            );
        void readMembers(
          teams,
          (team) => port.teamMembers(org, team),
          (team, found) => setMembers((now) => new Map(now).set(team, found)),
          stale,
        );
      },
      (error) => {
        if (!current) return;
        drop();
        setFailure(why(error));
      },
    );
    return () => {
      current = false;
    };
  }, [port, org, asked, why, drop]);

  useEffect(() => {
    if (data?.org === org && !failure) hold({ data, members, denied });
  }, [org, data, members, denied, failure, hold]);

  const refresh = useCallback(() => setAsked((n) => n + 1), []);

  const people = useMemo(() => {
    const reported = new Map(data?.presence.map((p) => [p.who, p]));
    return new Map(
      (data?.people ?? []).map((one): [string, Person] => [
        one.id,
        {
          ...one,
          about: data?.abouts.get(one.id),
          status: STATUSES.find((s) => s === reported.get(one.id)?.status),
          statusLabel: reported.get(one.id)?.label,
          doing: data?.doing.get(one.id) || reported.get(one.id)?.doing,
        },
      ]),
    );
  }, [data]);
  const tree = useMemo(() => teamTree(data?.teams ?? []), [data]);
  // Whether the account is known not to have `act`, on a team or, for a
  // new one, on the organization.
  const may = useCallback(
    (act: TeamAct, team?: Team) =>
      !denied.has(act === "create" || !team ? act : `${act}:${team.id}`),
    [denied],
  );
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
    peopleUnread: !!data?.peopleUnread,
    may,
    failure,
    refresh,
  };
}

export type Teamwork = ReturnType<typeof useTeams>;
