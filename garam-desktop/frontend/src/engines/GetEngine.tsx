import { Button } from "@garam/design/ui/button";
import {
  type ReactNode,
  useCallback,
  useEffect,
  useRef,
  useState,
} from "react";

import { SIGN_IN } from "../components/signIn";
import type { Core, Engine, EngineFetch } from "../core/place";
import { useT } from "../i18n";
import { usePolled } from "../lib/usePolled";
import { Bar } from "../linux/Bar";
import { sizeOf } from "../linux/words";
import type { Word } from "../messages.en";

export type FetchPort = Pick<
  Core,
  "engineFetches" | "fetchEngine" | "stopFetchingEngine" | "openLink"
>;

// How often the place is asked how far a fetch is.
const EVERY_MS = 1000;

// A failure without words of its own here reads as one not known.
const WHY: Record<string, Word> = {
  network: "getEngine.offline",
  refused: "getEngine.refused",
  noSpace: "getEngine.room",
  unverified: "getEngine.unverified",
};

// The row of an engine that the bots of a Mac lack, which garam fetches
// from its maker when the person presses (ADR-0502). It shows nothing
// until the place says how the fetch stands.
export function GetEngine({
  port,
  engine,
  onInstalled,
  onFetching,
  after,
  cancel,
  frame = (row) => row,
}: {
  port: FetchPort;
  engine: Pick<Engine, "id" | "name">;
  // Called once the engine is there, even where it was on the first
  // answer: this row comes only where something said it was lacked.
  // Called again at the next answer if it rejects.
  onInstalled?: () => unknown;
  // Told when a fetch of this engine starts and ends.
  onFetching?: (id: string, fetching: boolean) => void;
  // What takes the row's place once the engine is there: what is said
  // and the button. Without it the row goes away.
  after?: { word: Word; label: string; press: () => void };
  // Takes the row away while nothing is being fetched.
  cancel?: () => void;
  // What the row stands in.
  frame?: (row: ReactNode) => ReactNode;
}) {
  const t = useT();
  const read = useCallback(() => port.engineFetches(), [port]);
  const { data, refresh } = usePolled<EngineFetch[]>(read, EVERY_MS);
  const fetch = data?.find((one) => one.harness === engine.id);
  const [asking, setAsking] = useState(false);
  // The press that the place did not take.
  const [unasked, setUnasked] = useState(false);
  const told = useRef(false);
  useEffect(() => {
    const there = data?.find((one) => one.harness === engine.id)?.installed;
    if (there === false) told.current = false;
    if (!there || told.current) return;
    told.current = true;
    void (async () => onInstalled?.())().catch((error: unknown) => {
      console.error("read what an engine changed", error);
      told.current = false;
    });
  }, [data, engine.id, onInstalled]);

  const running = !!fetch && !fetch.installed && fetch.fetching;
  useEffect(() => {
    onFetching?.(engine.id, running);
  }, [engine.id, running, onFetching]);

  const cancelButton = cancel && (
    <Button variant="ghost" className={SIGN_IN} onClick={cancel}>
      {t("getEngine.cancel")}
    </Button>
  );
  if (!data || (fetch?.installed && !after)) return null;
  // A place of an earlier release has none that it can fetch.
  if (!fetch)
    return frame(
      <div
        role="group"
        aria-label={engine.name}
        className="flex min-h-15 w-full items-center gap-4 px-5 py-3 text-left"
      >
        <div className="flex min-w-0 flex-1 flex-col gap-0.5">
          <h2 className="text-base font-title">{engine.name}</h2>
          <p
            role="status"
            className="text-sm break-keep text-pretty text-muted-foreground"
          >
            {t("getEngine.update")}
          </p>
        </div>
        {cancelButton}
      </div>,
    );
  const press = (asked: Promise<unknown>) => {
    setAsking(true);
    setUnasked(false);
    asked
      .catch((error: unknown) => {
        console.error("fetch an engine", error);
        setUnasked(true);
      })
      .finally(() => {
        setAsking(false);
        refresh();
      });
  };
  const done = fetch.installed;
  const getting = !done && fetch.fetching;
  const installing = getting && fetch.size > 0 && fetch.done >= fetch.size;
  const failure = done
    ? ""
    : unasked
      ? "unasked"
      : getting
        ? ""
        : fetch.failure;
  const maker = fetch.maker || engine.name;
  const size = sizeOf(fetch.size);
  const says = done
    ? after && t(after.word)
    : failure
      ? t(WHY[failure] ?? "getEngine.failed", { engine: engine.name })
      : installing
        ? t("getEngine.installing")
        : getting
          ? t("getEngine.got", { done: sizeOf(fetch.done), all: size })
          : t(engine.id === "codex" ? "getEngine.codex" : "getEngine.from", {
              maker,
              size,
            });
  return frame(
    <div
      role="group"
      aria-label={engine.name}
      className="flex min-h-15 w-full flex-col justify-center gap-2.5 px-5 py-3 text-left"
    >
      <div className="flex items-center gap-4">
        <div className="flex min-w-0 flex-1 flex-col gap-0.5">
          <h2 className="text-base font-title">{engine.name}</h2>
          <p
            role={failure ? "alert" : "status"}
            className={`text-sm break-keep text-pretty tabular-nums ${failure ? "text-destructive" : "text-muted-foreground"}`}
          >
            {says}
          </p>
        </div>
        {done ? (
          after && (
            <Button className={SIGN_IN} onClick={after.press}>
              {after.label}
            </Button>
          )
        ) : installing ? null : getting ? (
          <Button
            variant="ghost"
            className={`${SIGN_IN} -mr-4`}
            disabled={asking}
            onClick={() => press(port.stopFetchingEngine(engine.id))}
          >
            {t("getEngine.stop")}
          </Button>
        ) : (
          <div className="flex items-center gap-1">
            {cancelButton}
            <Button
              className={SIGN_IN}
              disabled={asking}
              onClick={() => press(port.fetchEngine(engine.id))}
            >
              {t(failure ? "getEngine.again" : "getEngine.get")}
            </Button>
          </div>
        )}
      </div>
      {!done && (
        <p className="-mt-1.5 flex flex-wrap gap-x-3 text-xs text-muted-foreground">
          <span className="inline-flex min-h-6 items-center">
            {[fetch.maker, fetch.license].filter(Boolean).join(" · ")}
          </span>
          {fetch.terms && (
            <button
              type="button"
              className="inline-flex min-h-6 items-center rounded-sm underline underline-offset-2 outline-none hover:text-foreground focus-visible:ring-3 focus-visible:ring-ring/50"
              onClick={() => port.openLink(fetch.terms)}
            >
              {t("getEngine.terms")}
            </button>
          )}
        </p>
      )}
      {getting && !installing && (
        <Bar
          label={t("getEngine.getting", { engine: engine.name })}
          got={fetch.done}
          total={fetch.size}
        />
      )}
    </div>,
  );
}
