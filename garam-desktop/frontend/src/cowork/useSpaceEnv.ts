import type { CoworkEnv } from "@garam/design/cowork/env/env";
import type { Word as CoworkWord } from "@garam/design/cowork/env/words";
import type { FilePort } from "@garam/design/cowork/files/port";
import type { Page } from "@garam/design/cowork/port/model";
import { useRef, useState } from "react";

import type { UnreadComments } from "../core/comments";
import type { CoworkCore, PageSharing } from "../core/coworkCore";
import { useLanguage, useT } from "../i18n";
import type { Word } from "../messages.en";
import type { Port } from "./coworkPort";
import { drawnPerson } from "./drawnPerson";
import { useCommentEnv } from "./useCommentEnv";
import { usePageTasks } from "./usePageTasks";

// The person's own space is theirs: the core names its owner.
export const OWNER = "owner";

// What the shared screens are given of the space they draw, and what
// the open page's list of comments left out.
export function useSpaceEnv({
  core,
  space,
  owner,
  port,
  files,
  viewer,
  people,
  sharing,
  pages,
  go,
  openLink,
  spaceName,
  openTask,
}: {
  core: CoworkCore;
  // The organization's id, empty for the person's own space.
  space: string;
  owner: string;
  port: Port;
  files?: FilePort;
  // The person as the space names them.
  viewer: string;
  people?: Awaited<ReturnType<ReturnType<CoworkCore["coworkSpace"]>["people"]>>;
  // Who the open page may be shared with.
  sharing?: PageSharing;
  pages: Record<string, Page>;
  go: (page: string, comment?: string) => void;
  openLink: (url: string) => void;
  spaceName: string;
  openTask?: (org: string, task: string) => void;
}) {
  const t = useT();
  const { spoken } = useLanguage();
  // Whom a page may name: the space's people and bots, and those the
  // open page may be shared with.
  const named = new Map(
    (people ?? []).map((one) => [one.id, drawnPerson(one)]),
  );
  for (const r of sharing?.recipients ?? [])
    if (!named.has(r.id))
      named.set(r.id, {
        id: r.id,
        name: r.org ? `${r.name} (${r.org})` : r.name,
        bot: r.bot,
      });
  const { tasks, window: taskWindow } = usePageTasks({
    core,
    space,
    spaceName,
    pages: port,
    titleOf: (id) => pages[id]?.title,
    open: openTask,
  });
  const openComment = useRef<(page: string, comment: string) => void>(() => {});
  openComment.current = go;
  // What the open page's list of comments left out.
  const [unread, setUnread] = useState<UnreadComments & { page: string }>();
  const unreadComments = useRef<(page: string, unread: UnreadComments) => void>(
    () => {},
  );
  unreadComments.current = (page, left) => setUnread({ page, ...left });
  const comments = useCommentEnv(
    core,
    space,
    openComment,
    port.roleOn!,
    unreadComments,
  );
  const env: CoworkEnv = {
    // Only what a browser or a mail program takes leaves the app.
    openExternal: (url) => {
      if (/^(https?|mailto):/i.test(url)) openLink(url);
    },
    t: (word: CoworkWord, vars) => {
      // A page of one's own that nobody is shared with reaches no
      // "everyone": there is only its owner.
      if (space === "" && word === "share.everyone") return t("cowork.onlyYou");
      if (space === "" && word === "share.everyonePlus")
        return t("cowork.youAnd", vars);
      return t(`cowork.ui.${word}` as Word, vars);
    },
    lang: spoken,
    viewer,
    // What is typed and not sent is kept by these two.
    signedIn: { person: owner || OWNER, org: space },
    pageTasks: tasks,
    comments,
    files: files,
    people: [...named.values()],
    // They are read whole or not at all, and the person is among them.
    everyMember: space !== "" && (people ?? []).some((one) => one.you),
    teams: [],
    find: port,
    titleOf: (id) => pages[id]?.title,
    omit: ["canvas"],
    // A copy of a personal page is shared to comment or edit alone; an
    // organization's page takes all four roles.
    ...(space === "" && { shareRoles: ["comment", "edit"] }),
  };
  return { env, unread, taskWindow };
}
