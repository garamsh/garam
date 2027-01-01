import { createContext, type ReactNode, useContext } from "react";

import { BotAvatar } from "../../components/bot-avatar";
import {
  type AnsweredLook,
  type BotLook,
  lookOfAnswer,
} from "../../lib/bot-look";
import { cn } from "../../lib/class-names";
import type { Marks } from "../editor/format-bubble";
import type { FilePort } from "../files/port";
import type { Renderer } from "../files/registry";
import type { CommentWord } from "../comments/words";
import { DEFAULT_DESIGN, type Design } from "./design";
import type { BlockType, Role } from "../port/model";
import type { CommentPort, CoworkPort, TaskPort } from "../port/port";
import type { PageTaskPort } from "../../page-tasks/port";
import type { TaskWord } from "../task/words";
import type { Word } from "./words";

export type Lang = "ko" | "en";

export type T = (word: Word, vars?: Record<string, string | number>) => string;

// Who a page may name: a person or a bot, in the name the app shows.
export interface Person {
  id: string;
  name: string;
  bot: boolean;
  look?: BotLook;
}

// A group a page may be shared with, as one rule.
export interface Team {
  id: string;
  name: string;
  members: string[];
}

// An app's tasks (ADR-0377): what they are read and written through, and
// their words, which an app without them does not hold.
export interface TaskEnv {
  port: TaskPort & Pick<CoworkPort, "getPage" | "listPages">;
  t: (word: TaskWord, vars?: Record<string, string | number>) => string;
}

// The tasks of the core as a page shows and makes them (ADR-0475
// decision 14). Their lines are drawn inside TaskPagesProvider.
export interface PageTaskEnv {
  port: PageTaskPort;
  // A page's title, asked for a page line the app holds nothing of.
  getPage: CoworkPort["getPage"];
  // Opens the task's screen.
  open: (task: string) => void;
  // Opens the window a task is written in, holding what is given.
  // `made` is told the ID of the task made in it.
  make: (
    from: { title: string; text: string; origin: string },
    made: (task: string) => void,
  ) => void;
  words: { make: string; new: string; shut: string };
}

// An app's comments (ADR-0379), given as its tasks are.
export interface CommentEnv {
  // `roleOn` tells whether the page of a task takes the person's reply.
  port: CommentPort & Pick<CoworkPort, "roleOn">;
  t: (word: CommentWord, vars?: Record<string, string | number>) => string;
}

// What a screen asks of the app that mounts it (ADR-0370 decision 3):
// its words, its language, who the person is and whom a page may name.
interface ScreenEnv {
  t: T;
  lang: Lang;
  // The person's own ID.
  viewer: string;
  people: Person[];
  // `people` holds every member of the organization, so a person not
  // among them has left it.
  everyMember?: boolean;
  // Who a page may name and is never offered.
  others?: Person[];
  // What a bot among neither is called, given where every bot of the
  // organization was read.
  formerBot?: string;
  teams: Team[];
  design?: Design;
  // The app's port, for what @ and # offer; without it they are letters.
  find?: Pick<CoworkPort, "findPages" | "findPeople">;
  // The marks and the link offered over chosen words. An app that has no
  // words for them leaves it out, and they are not offered there.
  marks?: Marks;
  // The title of a page a property names.
  titleOf?: (id: string) => string | undefined;
  // The kinds of line the app cannot keep. Every kind is offered unless
  // it is named here, so an app must name each one it cannot save: a
  // line it leaves out is written, shown as saved and lost. The menu
  // does not offer them.
  omit?: BlockType[];
  // The app's files (ADR-0387); without them a dropped or pasted file is
  // not taken.
  files?: FilePort;
  // What draws a file by its type; the package's own where unset.
  renderers?: readonly Renderer[];
  // The roles a grant may hold, where the app keeps fewer than four.
  shareRoles?: readonly Role[];
  // Opens an address outside the app, where the app cannot open a tab
  // of its own: a link to a page then opens here whatever keys are
  // held. Without it an address opens in a new tab.
  openExternal?: (url: string) => void;
  // Absent where a page makes and draws no task.
  pageTasks?: PageTaskEnv;
}

// The account that is signed in and the organization shown, which is
// empty for a person's own Cowork: what is written and not sent is kept
// by the two. `viewer` may be the same for two accounts.
export interface SignedIn {
  person: string;
  org: string;
}

// An app with tasks or comments says who is signed in, and says
// undefined while it does not know: nothing unsent is kept or shown
// then. One without either draws and offers none of it.
export type CoworkEnv = ScreenEnv &
  (
    | { tasks?: undefined; comments?: undefined; signedIn?: SignedIn }
    | {
        tasks?: TaskEnv;
        comments?: CommentEnv;
        signedIn: SignedIn | undefined;
      }
  );

const EnvContext = createContext<CoworkEnv | null>(null);

export function CoworkProvider({
  env,
  children,
}: {
  env: CoworkEnv;
  children: ReactNode;
}) {
  return <EnvContext.Provider value={env}>{children}</EnvContext.Provider>;
}

export function useEnv(): CoworkEnv {
  const env = useContext(EnvContext);
  if (!env) throw new Error("a Cowork screen outside CoworkProvider");
  return env;
}

export const useT = () => {
  const { t, lang } = useEnv();
  return { t, lang };
};

export const useDesign = () => useEnv().design ?? DEFAULT_DESIGN;

// An account's GRN, which a page keeps after the person left.
const PERSON = /^grn:[^/]+\/iam\/user\//;
const BOT = /^grn:[^/]+\/iam\/bot\//;

// The name of a person, a bot or a team. A person who left and a bot
// that was removed are said as that; any other ID nobody knows shows as
// it is.
export function useName() {
  const { teams, everyMember, formerBot, t } = useEnv();
  const person = usePerson();
  return (id: string) =>
    person(id)?.name ??
    teams.find((x) => x.id === id)?.name ??
    (everyMember && PERSON.test(id)
      ? t("formerMember")
      : ((BOT.test(id) ? formerBot : undefined) ?? id));
}

export function usePerson() {
  const { people, others } = useEnv();
  return (id: string) =>
    people.find((p) => p.id === id) ?? others?.find((p) => p.id === id);
}

// A person's colour, so a person reads as a colleague beside a bot's
// face and not as a grey placeholder. Each pair clears 4.5:1.
const TINTS = [
  "bg-sky-500/15 text-sky-800 dark:text-sky-200",
  "bg-emerald-500/15 text-emerald-800 dark:text-emerald-200",
  "bg-amber-500/20 text-amber-900 dark:text-amber-200",
  "bg-rose-500/15 text-rose-800 dark:text-rose-200",
  "bg-indigo-500/15 text-indigo-800 dark:text-indigo-200",
];
const tint = (id: string) =>
  TINTS[[...id].reduce((n, c) => n + c.charCodeAt(0), 0) % TINTS.length];

// A person's face: a bot's own look, a person's initial.
export function Face({
  id,
  called,
  bot,
  look,
  size = 18,
}: {
  id: string;
  // The name of someone who may not be among the app's people.
  called?: string;
  // Whether they are a bot, where the app may not have them among its
  // people, and the look garam answered with it, which goes before the
  // app's own.
  bot?: boolean;
  look?: AnsweredLook | null;
  size?: number;
}) {
  const name = useName();
  const who = usePerson()(id);
  if (who?.bot || bot)
    return (
      <BotAvatar
        botId={id}
        look={look ? lookOfAnswer(look, id) : who?.look}
        size={size}
        className="shrink-0"
      />
    );
  return (
    <span
      aria-hidden
      style={{ minWidth: size, height: size, fontSize: size * 0.55 }}
      className={cn(
        "inline-flex aspect-square shrink-0 items-center justify-center rounded-full px-0.5 leading-none font-semibold",
        tint(id),
      )}
    >
      {(called ?? name(id)).slice(0, 1)}
    </span>
  );
}

export function PersonChip({ id }: { id: string }) {
  const name = useName();
  return (
    <span className="inline-flex items-center gap-1.5">
      <Face id={id} />
      {name(id)}
    </span>
  );
}

// How long ago, in the words of the language.
export const ago = (t: T, at: number) => {
  const minutes = Math.floor((Date.now() - at) / 60000);
  if (minutes < 1) return t("justNow");
  if (minutes < 60) return t("minutesAgo", { n: minutes });
  if (minutes < 60 * 24) return t("hoursAgo", { n: Math.floor(minutes / 60) });
  return t("daysAgo", { n: Math.floor(minutes / 1440) });
};
