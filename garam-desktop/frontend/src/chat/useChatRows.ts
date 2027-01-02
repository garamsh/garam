import { type ChatState } from "./chatManage";
import { useCallback, useMemo, useRef } from "react";

import { useT } from "../i18n";
import { type ChatRow } from "./ChatList";
import type { Whose } from "./ChatWhose";
import { whyAway } from "../bots/placedState";
import { type ChatBot, Kind, type Participant, type Sent } from "../core/hub";
import { botChats, ORG_REFRESH_MS } from "../core/orgChats";
import { useOrgPresence } from "../orgs/orgPresence";
import { ListingState } from "../core/place";
import { atWorkInChats, stateOf } from "../bots/state";
import { usePolled } from "../lib/usePolled";
import { type ChatCore } from "./Chat";

const STATUSES = ["online", "away", "offline", "working"] as const;

// The chats in the order they show and what each one's row says.
export function useChatRows({
  core,
  asked,
  all,
  bots,
  onCluster,
  open,
  organizations,
  listing,
  last,
  unread,
  placedChats,
  states,
  deleted,
}: {
  core: ChatCore;
  asked: string;
  // Every participant the hub holds, absent until it answers.
  all?: Participant[];
  bots?: Participant[];
  onCluster: ReadonlyMap<string, ChatBot & { organization: string }>;
  open?: Participant;
  organizations: readonly { id: string; name: string }[];
  listing: ReturnType<
    typeof usePolled<Awaited<ReturnType<ChatCore["listBots"]>>>
  >;
  last: ReadonlyMap<string, Sent>;
  unread: ReadonlyMap<string, number>;
  placedChats: ReturnType<typeof botChats>;
  states: ReadonlyMap<string, ChatState>;
  deleted: ReadonlySet<string>;
}) {
  const t = useT();
  // When each chat was last said, the latest first: this PC's and the
  // organizations' in one order.
  const recent = useMemo(() => {
    const at = [...last].map(
      ([id, sent]) => [id, sent.sentAt as string] as const,
    );
    for (const one of placedChats)
      if (one.lastId) at.push([one.with, one.lastAt as string]);
    return new Map(at.sort((a, b) => Date.parse(b[1]) - Date.parse(a[1])));
  }, [last, placedChats]);
  // An archived chat counts for nothing until a message brings it back.
  const allUnread = useMemo(
    () =>
      new Map(
        [
          ...unread,
          ...placedChats.map((one) => [one.with, one.unread] as const),
        ].filter(([id]) => !states.get(id)?.archived),
      ),
    [unread, placedChats, states],
  );
  const presence = useOrgPresence(core, asked, ORG_REFRESH_MS);
  // The bots deleted whose chats stay: this PC's the place no longer
  // lists, and a cluster's as garam says it. A bot with no chat is left
  // alone, as one just made is listed only at the next read.
  const goneBots = useMemo(() => {
    const here = new Set(listing.data?.bots?.map((bot) => bot.name));
    const listed =
      !listing.failure && listing.data?.state === ListingState.ListingRead;
    return new Set([
      ...(listed
        ? (all ?? [])
            .filter(
              (one) =>
                one.kind === "bot" && !here.has(one.id) && recent.has(one.id),
            )
            .map((one) => one.id)
        : []),
      ...placedChats.filter((one) => one.gone).map((one) => one.with),
    ]);
  }, [all, listing.data, listing.failure, placedChats, recent]);
  // A chat is shown under the name the person gave it, or its bot's.
  const asShown = useCallback(
    (one: Participant): Participant => {
      const name = states.get(one.id)?.name;
      return name ? { ...one, name } : one;
    },
    [states],
  );
  const [chats, archived] = useMemo(() => {
    const had = [...recent.keys()]
      .filter((id) => !deleted.has(id))
      .map((id): Participant | undefined => {
        const one = bots?.find((each) => each.id === id);
        const state = states.get(id);
        // No organization lists a deleted bot, whose chat stays.
        if (one || !state?.gone) return one;
        return {
          id,
          kind: Kind.KindBot,
          name: state.withName || t("chat.gone"),
          role: "",
          look: "",
        };
      })
      .filter((one) => one !== undefined);
    const every =
      open && !had.some((one) => one.id === open.id) ? [open, ...had] : had;
    return [
      every.filter((one) => !states.get(one.id)?.archived).map(asShown),
      every.filter((one) => states.get(one.id)?.archived).map(asShown),
    ];
  }, [recent, bots, open, states, deleted, asShown, t]);
  // Whether the last read of the place says which bots work.
  const placeRead =
    !listing.failure && listing.data?.state === ListingState.ListingRead;
  // Whose each cluster's bot was last known to be, kept while its
  // organization is asked again or does not answer.
  const whose = useRef(new Map<string, Whose>());
  const rows = useMemo(() => {
    const chatOf = new Map(placedChats.map((one) => [one.with, one] as const));
    const here = new Map(
      (listing.data?.bots ?? []).map((one) => [one.name, one] as const),
    );
    const every = bots ?? [];
    const inChats = atWorkInChats(listing.data?.chatBots ?? {});
    // The open chat has its row while its bot's organization is silent.
    const shownToo =
      open && !every.some((one) => one.id === open.id) ? [open] : [];
    return new Map(
      [...every, ...shownToo, ...chats, ...archived].map(
        (one): [string, ChatRow] => {
          const about = {
            own:
              every.find((each) => each.id === one.id)?.name ??
              states.get(one.id)?.withName,
            named: states.get(one.id)?.name,
            gone: goneBots.has(one.id),
          };
          const at = recent.get(one.id);
          const placed = onCluster.get(one.id);
          if (placed) {
            const chat = chatOf.get(one.id);
            // A bot an organization that was read says nothing of is
            // off.
            const standing = presence.get(placed.organization);
            const said = standing?.get(one.id);
            const was = whose.current.get(one.id);
            const known: Whose = {
              org:
                organizations.find((o) => o.id === placed.organization) ??
                was?.org,
              teams: chat ? (chat.teams ?? []) : (was?.teams ?? []),
              moreTeams: chat ? chat.moreTeams : was?.moreTeams,
            };
            whose.current.set(one.id, known);
            return [
              one.id,
              {
                ...about,
                ...known,
                at,
                status:
                  standing &&
                  (STATUSES.find((s) => s === standing.get(one.id)?.status) ??
                    "offline"),
                statusLabel: said && whyAway(t, said),
              },
            ];
          }
          const bot = here.get(one.id);
          let kind = bot && placeRead ? stateOf(bot, t, String).kind : "";
          // It is at work where a further chat of its is.
          if (kind === "ready" && inChats.has(one.id)) kind = "working";
          return [
            one.id,
            {
              ...about,
              at,
              status:
                !kind || kind === "unreported"
                  ? undefined
                  : // A bot that pauses after its task still works on it.
                    kind === "working" || kind === "pausing"
                    ? "working"
                    : kind === "ready"
                      ? "online"
                      : "offline",
            },
          ];
        },
      ),
    );
  }, [
    bots,
    recent,
    onCluster,
    placedChats,
    presence,
    organizations,
    listing.data,
    placeRead,
    t,
    open,
    chats,
    archived,
    states,
    goneBots,
  ]);
  return {
    allUnread,
    goneBots,
    asShown,
    chats,
    archived,
    placeRead,
    rows,
    recent,
  };
}
