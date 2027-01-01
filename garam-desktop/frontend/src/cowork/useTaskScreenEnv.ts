import type { CoworkEnv } from "@garam/design/cowork/env/env";
import type { Word as CoworkWord } from "@garam/design/cowork/env/words";
import { useEffect, useMemo, useRef, useState } from "react";

import { portFor } from "./coworkKept";
import { drawnPerson } from "./drawnPerson";
import type { CoworkCore } from "../core/coworkCore";
import { answeredInTime } from "../core/tasks";
import { useLanguage, useT } from "../i18n";
import type { Word } from "../messages.en";
import { useCommentEnv } from "./useCommentEnv";

// The person's own space is theirs: the core names its owner.
export const OWNER = "owner";

// What the shared task parts ask of a screen that is not a space's
// Cowork: the Inbox and a chat.
export function useTaskScreenEnv({
  core,
  space,
  account,
  openCowork,
  openLink,
}: {
  core: CoworkCore;
  space: string;
  // Who is signed in; an organization's unsent words are kept by them.
  account?: string;
  openCowork?: (space: string, page: string, comment?: string) => void;
  openLink: (url: string) => void;
}): CoworkEnv {
  const t = useT();
  const { spoken } = useLanguage();
  const person = space ? account : OWNER;
  const cowork = useMemo(() => core.coworkSpace(space), [core, space]);
  const [people, setPeople] = useState<
    { id: string; name: string; bot: boolean; you?: boolean }[]
  >([]);
  useEffect(() => {
    let current = true;
    // Names fall back to the ones a task carries, and one not read is
    // read again as the person comes back.
    const read = () =>
      void cowork.taskPeople().then(
        (all) => {
          if (!current) return;
          removeEventListener("focus", read);
          setPeople(all);
        },
        () => undefined,
      );
    addEventListener("focus", read);
    read();
    return () => {
      current = false;
      removeEventListener("focus", read);
    };
  }, [cowork]);
  const pages = portFor(core, space, account ?? "");
  // What the person has written to a bot and not sent, kept by this PC.
  const calls = core.tasks;
  const tasks = useMemo(
    () =>
      calls && {
        port: {
          readReply: (key: string) => answeredInTime(calls.reply(space, key)),
          keepReply: (key: string, text: string) =>
            answeredInTime(calls.keepReply(space, key, text)),
          dropReply: (key: string) =>
            answeredInTime(calls.dropReply(space, key)),
        },
      },
    [calls, space],
  );
  const openComment = useRef<(page: string, comment: string) => void>(() => {});
  openComment.current = (page, comment) => openCowork?.(space, page, comment);
  const comments = useCommentEnv(core, space, openComment, pages.roleOn!);
  return {
    openExternal: (url) => {
      if (/^(https?|mailto):/i.test(url)) openLink(url);
    },
    t: (word: CoworkWord, vars) => t(`cowork.ui.${word}` as Word, vars),
    lang: spoken,
    viewer: space === "" ? OWNER : (people.find((one) => one.you)?.id ?? ""),
    signedIn: person ? { person, org: space } : undefined,
    tasks,
    comments,
    people: people.map(drawnPerson),
    // They are read whole or not at all, and the person is among them.
    everyMember: space !== "" && people.some((one) => one.you),
    teams: [],
  };
}
