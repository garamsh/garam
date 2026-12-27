import {
  handsFull,
  pack,
  restore,
  type Snapshot,
  snapshot,
} from "@garam/design/hooks/use-handed";
import {
  createContext,
  type ReactNode,
  useContext,
  useEffect,
  useRef,
  useState,
} from "react";
import { flushSync } from "react-dom";

import { stranded, writeAll } from "./CloseGuard";
import type { Written } from "../cowork/coworkKept";
import { stillOf } from "./still";
import { useT } from "../i18n";
import { message } from "../lib/message";
import type { Core } from "../core/place";
import { UnsavedDialog } from "./UnsavedDialog";

// Where a change of the app to another version stands. Nothing of the
// screen changes until it is "over": the page is then a picture of
// itself, and the new version opens in its place.
export type Changing =
  | { at: "none"; failed?: { version: string; reason: string } }
  // An administrator is asked for their password, and the package is
  // installed.
  | { at: "installing"; version: string }
  // The bots' calls in hand are finished.
  | { at: "preparing"; version: string }
  // Something the person has open has to end first.
  | { at: "waiting"; version: string }
  | { at: "over"; version: string; lost?: string };

type Change = {
  changing: Changing;
  // What a person's press calls. `asksPassword` is as the version's
  // PreparedUpdate says.
  change: (version: string, asksPassword?: boolean) => void;
  // Goes on with this version; the pressed one runs from the next start.
  stay: () => void;
  // A version that was pressed and is not the one that runs, or "".
  missed: string;
};

const NONE: Change = {
  changing: { at: "none" },
  change: () => {},
  stay: () => {},
  missed: "",
};
const ChangeContext = createContext<Change>(NONE);
export const useVersionChange = () => useContext(ChangeContext);

// How often it is looked whether what was in hand has ended.
const LOOK_MS = 200;

// Changes the app to another version in the same place of the screen
// (desktop-update.md §The button). `children` are the app's page, which
// is taken down as the change is over: from then on it neither calls the
// core nor writes to the storage the new version reads.
export function VersionChange({
  core,
  missed = "",
  children,
}: {
  core: Core;
  missed?: string;
  children: ReactNode;
}) {
  const t = useT();
  const [changing, setChanging] = useState<Changing>({ at: "none" });
  const [asking, setAsking] = useState<Written[]>();
  const [copying, setCopying] = useState(false);
  useEffect(() => core.onDataCopying(setCopying), [core]);
  const answer = useRef<(said: "lose" | "stay") => void>(undefined);
  // The change that goes on, which `stay` ends.
  const going = useRef<object>(undefined);
  // The change begun last, settled once it did all it does.
  const last = useRef<Promise<void>>(undefined);
  const [still, setStill] = useState<ReturnType<typeof stillOf>>();
  // It goes in after the page, whose styles it then has.
  useEffect(() => {
    still?.show();
    return () => still?.end();
  }, [still]);

  // Writes what the page holds, and asks where it cannot: "lose" is the
  // person's word to go on without that, and "stay" not to.
  const settle = async (): Promise<"kept" | "lose" | "stay"> => {
    if (await writeAll(core)) return "kept";
    const left = await stranded(core);
    const said = await new Promise<"lose" | "stay">((done) => {
      answer.current = done;
      setAsking(left);
    });
    setAsking(undefined);
    return said;
  };
  const discarded = async () => {
    if (await writeAll(core)) answer.current?.("lose");
    else setAsking(await stranded(core));
  };

  const stay = () => {
    if (!going.current) return;
    going.current = undefined;
    setChanging({ at: "none" });
    void core.stayOnVersion();
  };

  const run = async (
    version: string,
    asksPassword: boolean,
    one: object,
    before: Promise<void> | undefined,
  ) => {
    const goes = () => going.current === one;
    if (asksPassword) {
      setChanging({ at: "installing", version });
      await core.installUpdate(version);
    }
    setChanging({ at: "preparing", version });
    let said = await settle();
    if (said === "stay") return stay();
    let prepared = false;
    // The bots work on while the page waits: prepareChange ends their
    // calls, and is called again as the page is ready again.
    const takeBack = async () => {
      if (!prepared) return;
      prepared = false;
      await core.stayOnVersion();
    };
    let given: Snapshot;
    for (;;) {
      if (!goes()) return;
      if (handsFull()) {
        setChanging({ at: "waiting", version });
        await takeBack();
        await new Promise((next) => setTimeout(next, LOOK_MS));
        continue;
      }
      if (!prepared) {
        setChanging({ at: "preparing", version });
        // What it stopped, it gives back before this one stops it.
        await before;
        if (!goes()) return;
        await core.prepareChange(version);
        prepared = true;
        // The person stayed meanwhile, which may have come first.
        if (!goes()) await takeBack();
        continue;
      }
      // Nothing is typed between the two.
      given = snapshot();
      const picture = stillOf(document.body);
      flushSync(() => {
        setStill(picture);
        setChanging({ at: "over", version });
      });
      if ((await writeAll(core)) || said === "lose") break;
      // What was typed at the last cannot be kept: the page comes back.
      restore(given);
      flushSync(() => {
        setStill(undefined);
        setChanging({ at: "preparing", version });
      });
      await takeBack();
      said = await settle();
      if (said === "stay") return stay();
    }
    try {
      await core.changeVersion(version, await pack(given));
    } catch (error) {
      setChanging({ at: "over", version, lost: message(error, t) });
    }
  };

  const change = (version: string, asksPassword = false) => {
    if (going.current) return;
    const one = {};
    going.current = one;
    last.current = run(version, asksPassword, one, last.current).catch(
      (error: unknown) => {
        if (going.current !== one) return;
        going.current = undefined;
        setChanging({
          at: "none",
          failed: { version, reason: message(error, t) },
        });
        void core.stayOnVersion();
      },
    );
  };

  return (
    <ChangeContext.Provider value={{ changing, change, stay, missed }}>
      {changing.at === "over" ? (
        <p
          role="status"
          className="fixed right-4 bottom-4 z-70 max-w-90 rounded-toast border bg-popover p-4 text-sm text-popover-foreground shadow-toast"
        >
          {changing.lost ??
            (copying
              ? t("update.copying")
              : t("update.changing", { version: changing.version }))}
        </p>
      ) : (
        children
      )}
      <UnsavedDialog
        open={!!asking}
        about="update.unsaved.about"
        goLabel="update.unsaved.go"
        written={asking ?? []}
        copy={core.copy}
        stay={() => answer.current?.("stay")}
        go={() => answer.current?.("lose")}
        discarded={() => void discarded()}
      />
    </ChangeContext.Provider>
  );
}
