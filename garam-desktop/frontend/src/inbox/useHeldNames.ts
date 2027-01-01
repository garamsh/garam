import { useEffect, useState } from "react";

import type { CoworkCore } from "../core/coworkCore";
import { OWNER, type Participant } from "../core/hub";
import { answeredInTime } from "../core/tasks";
import type { Registration } from "../core/registeredBots";
import { useT } from "../i18n";
import { mentionedIn } from "./mentions";
import type {
  HeldComment,
  HeldTask,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/bottool";

// How long after an organization did not answer it is read again,
// twice as long each time up to the longest.
const MEMBERS_AGAIN_MS = 2_000;
const MEMBERS_LONGEST_MS = 60_000;

// The names of the members of the organizations whose bots have a task
// or a comment held, by their ID, and which of those one is for are no
// longer
// members. Read until each is named: one that has left, only as often
// as the longest wait.
function useMembers(
  cowork: CoworkCore | undefined,
  registered: Registration[] | undefined,
  // Each bot with something held and whom it is for or mentions.
  held: { bot: string; organization: boolean; to: string[] }[],
) {
  const [names, setNames] = useState<ReadonlyMap<string, string>>(new Map());
  const [gone, setGone] = useState<ReadonlySet<string>>(new Set<string>());
  // Each organization and whom a task of its bot is for, as one string
  // so that the same ones polled again start no read.
  const wanted = JSON.stringify(
    held
      .filter((one) => one.organization)
      .flatMap((one) => {
        const org = registered?.find((of) => of.bot === one.bot)?.organization;
        return org ? one.to.map((to) => [org, to]) : [];
      })
      .sort(),
  );
  useEffect(() => {
    const pairs = JSON.parse(wanted) as [string, string][];
    if (!cowork || pairs.length === 0) return;
    let current = true;
    let next: ReturnType<typeof setTimeout>;
    let backoff = MEMBERS_AGAIN_MS;
    const read = async () => {
      let unanswered = false;
      const left = new Map<string, boolean>();
      await Promise.all(
        [...new Set(pairs.map(([org]) => org))].map((org) =>
          answeredInTime(cowork.coworkSpace(org).taskPeople()).then(
            (all) => {
              if (!current) return;
              const here = new Set(all.map((p) => p.id));
              for (const [of, to] of pairs)
                if (of === org) left.set(to, !here.has(to));
              setNames(
                (was) =>
                  new Map([...was, ...all.map((p) => [p.id, p.name] as const)]),
              );
            },
            () => {
              unanswered = true;
            },
          ),
        ),
      );
      if (!current) return;
      setGone((was) => {
        const now = new Set(was);
        for (const [to, out] of left)
          if (out) now.add(to);
          else now.delete(to);
        return now;
      });
      if (unanswered) {
        next = setTimeout(() => void read(), backoff);
        backoff = Math.min(backoff * 2, MEMBERS_LONGEST_MS);
      } else if ([...left.values()].some(Boolean))
        next = setTimeout(() => void read(), MEMBERS_LONGEST_MS);
    };
    void read();
    return () => {
      current = false;
      clearTimeout(next);
    };
  }, [cowork, wanted]);
  return { names, gone };
}

// Everyone a held comment names: those it brings in, and those its
// words mention who are in the conversation already.
const namedIn = (one: HeldComment) => [
  ...new Set([...(one.mentions ?? []), ...mentionedIn(one.body)]),
];

// What the screen calls those that something held names, and whether a
// held comment can be approved.
export function useHeldNames({
  cowork,
  registered,
  participants,
  heldTasks,
  heldComments,
}: {
  cowork: CoworkCore | undefined;
  registered: Registration[] | undefined;
  participants: readonly Participant[] | undefined;
  heldTasks: readonly HeldTask[] | undefined;
  heldComments: readonly HeldComment[] | undefined;
}) {
  const t = useT();
  const members = useMembers(cowork, registered, [
    ...(heldTasks ?? []).map((one) => ({ ...one, to: [one.to] })),
    ...(heldComments ?? []).map((one) => ({
      ...one,
      to: namedIn(one),
    })),
  ]);
  // Whom something held is for or mentions: a member of the bot's
  // organization, absent until read, or a participant on this PC.
  const nameHeld = (organization: boolean, id: string) =>
    organization
      ? members.names.get(id)
      : id === OWNER
        ? t("inbox.you")
        : participants?.find((one) => one.id === id)?.name;
  const hasLeft = (organization: boolean, id: string) =>
    organization && members.gone.has(id);
  // What stands for one with no name here.
  const noName = (organization: boolean, id: string) =>
    t(hasLeft(organization, id) ? "heldTask.left" : "heldTask.unnamed");
  const toName = (one: HeldTask) => nameHeld(one.organization, one.to);
  // Whom a held comment mentions, and why it can't be approved: one of
  // them has left, or is not named.
  const mentioned = (one: HeldComment) =>
    (one.mentions ?? [])
      .map(
        (id) => nameHeld(one.organization, id) ?? noName(one.organization, id),
      )
      .join(", ");
  const unmentionable = (one: HeldComment) => {
    const all = namedIn(one);
    if (all.some((id) => hasLeft(one.organization, id)))
      return t("heldComment.leftNote");
    if (all.some((id) => !nameHeld(one.organization, id)))
      return t("heldComment.unnamedNote");
    return undefined;
  };
  // The space of a held comment's page: empty for the person's own.
  const spaceOf = (one: HeldComment) =>
    one.organization
      ? registered?.find((of) => of.bot === one.bot)?.organization
      : "";
  return {
    nameHeld,
    hasLeft,
    noName,
    toName,
    mentioned,
    unmentionable,
    spaceOf,
  };
}
