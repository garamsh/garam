import type { FilePort } from "@garam/design/cowork/files/port";
import {
  discard,
  dropAll,
  holdsAny,
  noteAll,
  keepAll,
  type Stranded,
  stranded,
} from "@garam/design/cowork/page/use-page";
import type { Page } from "@garam/design/cowork/port/model";
import { forgetUnsent } from "@garam/design/cowork/window/unsent";
import {
  forgetHanded,
  onHand,
  takeHanded,
} from "@garam/design/hooks/use-handed";
import { forgetHeld } from "@garam/design/hooks/use-held";

import { type CoworkCore, NodeType } from "../core/coworkCore";
import { coworkPort, type Port } from "./coworkPort";
import { coworkDrafts } from "./coworkDrafts";
import type { Core } from "../core/place";

export type Place =
  | { at: "home" }
  | { at: "files" }
  | { at: "page"; id: string }
  // A copy of a personal page another person shared.
  | { at: "shared"; share: string }
  | { at: "trash" };

// What a space's Cowork keeps while its screen is down: the port, which
// holds what was written and not yet kept, the place shown, opened
// again as the screen comes back, and the node last opened from
// outside.
export interface Kept {
  // Whose it is, empty for the person's own space, which is this PC's
  // and no account's.
  account: string;
  port: Port;
  // One for the space's life: the uploads under way are kept by it.
  files?: FilePort;
  place: Place;
  opened?: CoworkOpening;
  // The person as the space names them, and the titles its lines name
  // pages by.
  viewer: string;
  pages: Record<string, Page>;
}

const kept = new WeakMap<CoworkCore, Map<string, Kept>>();
// The name the place shown in a space goes to the next window under.
const placeOf = (key: string) => `cowork.place ${key}`;
const keptOn = (core: CoworkCore) => {
  let spaces = kept.get(core);
  if (!spaces) kept.set(core, (spaces = new Map()));
  return spaces;
};

// What `account` left in `space`: an organization's is one account's
// and no other's.
export const keptFor = (
  core: CoworkCore,
  space: string,
  account: string,
): Kept => {
  const spaces = keptOn(core);
  const key = space === "" ? "" : `${account}\n${space}`;
  const found = spaces.get(key);
  if (found) return found;
  const made: Kept = {
    account: space === "" ? "" : account,
    port: coworkPort(
      core.coworkSpace(space),
      space,
      () => made.viewer,
      (id) => made.pages[id]?.title ?? "",
      space === "" ? "" : account,
    ),
    files: core.files?.(space),
    place: takeHanded<Place>(placeOf(key)) ?? { at: "home" },
    viewer: "",
    pages: {},
  };
  spaces.set(key, made);
  if (core.writings)
    made.port.drafts = coworkDrafts(core.writings, space, made.account);
  onHand(placeOf(key), () => made.place);
  return made;
};

// The port the shared screens read a space through: the one its Cowork
// screen keeps.
export const portFor = (core: CoworkCore, space: string, account: string) =>
  keptFor(core, space, space === "" ? "" : account).port;

// How long to wait to be told who is signed in.
const ACCOUNT_WAIT = 3000;

// Who is signed in as the core says now, undefined where it cannot say.
export const accountNow = (core: Pick<Core, "me">) =>
  Promise.race([
    core.me().then(
      (person) => person.id,
      () => undefined,
    ),
    new Promise<undefined>((done) => setTimeout(done, ACCOUNT_WAIT)),
  ]);

// Writes what the person's own space holds unkept, and says whether all
// of it is kept now.
export const keepOwnCowork = async (core: CoworkCore) => {
  const own = keptOn(core).get("");
  return own ? keepAll(own.port) : true;
};

// Whether an organization's Cowork holds writing that is not kept.
export const organizationsHold = (core: CoworkCore) =>
  [...keptOn(core).values()].some(
    (one) => one.account !== "" && holdsAny(one.port),
  );

// Whether anything Cowork holds, of anyone, is not kept.
export const coworkHolds = (core: CoworkCore) =>
  [...keptOn(core).values()].some((one) => holdsAny(one.port));

// Writes what Cowork still holds unkept of `account`, and of the
// person's own space unless only the organizations' are asked for, and
// says whether all of it is kept. Another account's is never written
// under this one; while nobody can say who is signed in, what an
// organization's holds counts as unkept.
export const keepCowork = async (
  core: CoworkCore,
  account: string | undefined,
  organizationsOnly = false,
) =>
  (
    await Promise.all(
      [...keptOn(core).values()].map((one) => {
        if (one.account === "") return organizationsOnly || keepAll(one.port);
        if (account === undefined) return !holdsAny(one.port);
        return one.account !== account || keepAll(one.port);
      }),
    )
  ).every(Boolean);

// Has the store of unsaved writing take what `keepCowork` could not
// write, and says whether it holds all of it: the next run of the app
// shows it again. While nobody can say who is signed in, each
// organization's is taken for the account its store is of.
export const noteCowork = async (
  core: CoworkCore,
  account: string | undefined,
) =>
  (
    await Promise.all(
      [...keptOn(core).values()]
        .filter(
          (one) =>
            one.account === "" ||
            account === undefined ||
            one.account === account,
        )
        .map((one) => !holdsAny(one.port) || noteAll(one.port)),
    )
  ).every(Boolean);

// Writing that no later try will keep, for the person to copy.
export interface Written extends Stranded {
  key: string;
  discard: () => void;
}

export const strandedCowork = (
  core: CoworkCore,
  account: string | undefined,
  organizationsOnly = false,
): Written[] =>
  [...keptOn(core)].flatMap(([key, one]) =>
    (one.account === "" ? !organizationsOnly : one.account === account)
      ? stranded(one.port).map((found) => ({
          ...found,
          key: `${key}\n${found.id}`,
          discard: () => discard(one.port, found.id),
        }))
      : [],
  );

// Forgets what the organizations' Cowork holds: nobody is signed in to
// write it.
export const dropCowork = (core: CoworkCore) => {
  // What was typed and not sent is held by the shared screens and kept
  // on this PC by the core. One the core could not forget is shown to
  // nobody else: it is kept by the account that wrote it.
  forgetUnsent();
  forgetHeld();
  forgetHanded();
  void core.tasks?.forgetUnsent().catch(() => undefined);
  for (const [key, one] of keptOn(core))
    if (one.account !== "") {
      dropAll(one.port);
      keptOn(core).delete(key);
    }
};

export type CoworkOpening =
  | { id: string; comment?: string }
  // A copy of a personal page another person shared.
  | { share: string }
  // Files to keep under no folder.
  | { upload: File[] }
  | {
      ask:
        | "home"
        | "trash"
        | "page"
        | "top"
        | "folder"
        | "skills"
        | NodeType.NodeChatRoom
        | NodeType.NodeSchedule
        | NodeType.NodeCanvas;
    };
