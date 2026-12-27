import { useBusyHands } from "@garam/design/hooks/use-handed";
import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { useCallback, useEffect, useRef, useState } from "react";

import { useT } from "../i18n";
import { message } from "../lib/message";
import type { Core, ScreenTarget } from "../core/place";
import { usePolled } from "../lib/usePolled";

type ScreenCore = Pick<
  Core,
  | "screenTargets"
  | "takeOver"
  | "handBack"
  | "screenInput"
  | "clearProfile"
  | "watchScreen"
>;

// The screen of a bot's targets on this PC: watch it, take it over and
// hand it back, and clear the profile the bot signs in with. The frames
// come from the daemon at this PC and go nowhere else.
export function BotScreen({ core, bot }: { core: ScreenCore; bot: string }) {
  const t = useT();
  const read = useCallback(() => core.screenTargets(bot), [core, bot]);
  const { data, failure, refresh } = usePolled(read);
  // A bot with no screen has no part for one.
  if (!failure && !data?.length) return null;
  return (
    <section aria-label={t("screen.tab")} className="border-b pb-2">
      <h3 className="px-4 pt-3 text-sm font-semibold">{t("screen.tab")}</h3>
      <div className="flex flex-col gap-3 px-4 pt-2 pb-2">
        {failure && (
          <p role="alert" className="text-xs text-danger">
            {t("screen.readFailed", { reason: failure })}
          </p>
        )}
        {data?.map((target) => (
          <Target
            key={target.target}
            core={core}
            bot={bot}
            target={target}
            changed={refresh}
          />
        ))}
      </div>
    </section>
  );
}

function Target({
  core,
  bot,
  target,
  changed,
}: {
  core: ScreenCore;
  bot: string;
  target: ScreenTarget;
  changed: () => void;
}) {
  const t = useT();
  const name = target.target;
  const [frame, setFrame] = useState<string>();
  const [watching, setWatching] = useState(false);
  const [failure, setFailure] = useState<string>();
  const [cleared, setCleared] = useState(false);
  // Asked before the profile is emptied: it signs the bot out everywhere.
  const [confirming, setConfirming] = useState(false);
  // What is typed is a password: the field shows none of it.
  const [hidden, setHidden] = useState(false);
  const [text, setText] = useState("");
  useBusyHands(text !== "");
  const stop = useRef<() => void>(undefined);

  const unwatch = useCallback(() => {
    stop.current?.();
    stop.current = undefined;
    setWatching(false);
  }, []);
  // A watch ends with the page that opened it.
  useEffect(() => unwatch, [unwatch]);

  const fail = (error: unknown) => setFailure(message(error, t));
  const act = (call: Promise<void>, then?: () => void) => {
    setFailure(undefined);
    setCleared(false);
    call.then(() => {
      then?.();
      changed();
    }, fail);
  };
  const watch = () => {
    setFailure(undefined);
    core
      .watchScreen(
        bot,
        name,
        setFrame,
        // The stream ended on its own: the bot's browser stopped, or the
        // daemon did.
        (detail) => {
          stop.current = undefined;
          setWatching(false);
          if (detail)
            setFailure(t("screen.watchEnded", { reason: message(detail, t) }));
        },
      )
      .then((off) => {
        stop.current = off;
        setWatching(true);
      }, fail);
  };
  const click = (event: React.MouseEvent<HTMLImageElement>) => {
    if (!target.held) return;
    const image = event.currentTarget;
    const box = image.getBoundingClientRect();
    // The frame is the page's pixels; the image is drawn at its own size.
    const x = Math.round(
      ((event.clientX - box.left) * image.naturalWidth) / box.width,
    );
    const y = Math.round(
      ((event.clientY - box.top) * image.naturalHeight) / box.height,
    );
    act(core.screenInput(bot, name, { type: "click", x, y }));
  };
  const send = () => {
    if (!text) return;
    act(core.screenInput(bot, name, { type: "text", text }), () => setText(""));
  };

  return (
    <section
      aria-label={t("screen.target", { target: name })}
      className="flex flex-col gap-2 rounded-xl border bg-card p-3 text-sm"
    >
      <div className="flex items-center justify-between gap-2">
        <span className="font-semibold">{name}</span>
        <span className="text-xs text-muted-foreground">
          {target.held
            ? t("screen.held")
            : t(`screen.state.${target.state}` as "screen.state.ready")}
        </span>
      </div>
      {frame && (
        <img
          src={frame}
          alt={t("screen.frame", { target: name })}
          onClick={click}
          className={`w-full rounded-md border ${target.held ? "cursor-pointer" : ""}`}
        />
      )}
      <div className="flex flex-wrap gap-2">
        <Button
          size="sm"
          variant="outline"
          onClick={watching ? unwatch : watch}
        >
          {watching ? t("screen.stopWatching") : t("screen.watch")}
        </Button>
        {target.held ? (
          <Button
            size="sm"
            variant="outline"
            onClick={() => act(core.handBack(bot, name))}
          >
            {t("screen.handBack")}
          </Button>
        ) : (
          <Button
            size="sm"
            variant="outline"
            onClick={() => act(core.takeOver(bot, name))}
          >
            {t("screen.takeOver")}
          </Button>
        )}
        <Button size="sm" variant="outline" onClick={() => setConfirming(true)}>
          {t("screen.clearProfile")}
        </Button>
      </div>
      {confirming && (
        <div
          role="alertdialog"
          aria-label={t("screen.clearProfile")}
          className="flex flex-wrap items-center gap-2 text-xs"
        >
          <span>{t("screen.confirmClear", { target: name })}</span>
          <Button
            size="sm"
            variant="destructive"
            onClick={() => {
              setConfirming(false);
              act(core.clearProfile(bot, name), () => setCleared(true));
            }}
          >
            {t("screen.confirmClearYes")}
          </Button>
          <Button
            size="sm"
            variant="outline"
            onClick={() => setConfirming(false)}
          >
            {t("screen.confirmClearNo")}
          </Button>
        </div>
      )}
      {target.held && (
        <form
          className="flex gap-2"
          onSubmit={(event) => {
            event.preventDefault();
            send();
          }}
        >
          <Input
            aria-label={t("screen.text")}
            type={hidden ? "password" : "text"}
            autoComplete="off"
            value={text}
            onChange={(event) => setText(event.target.value)}
          />
          <Button size="sm" type="submit" disabled={!text}>
            {t("screen.send")}
          </Button>
          <label className="flex items-center gap-1 text-xs">
            <input
              type="checkbox"
              checked={hidden}
              onChange={(event) => setHidden(event.target.checked)}
            />
            {t("screen.hideInput")}
          </label>
        </form>
      )}
      <p className="text-xs text-muted-foreground">
        {target.held ? t("screen.signInHint") : t("screen.takeOverHint")}
      </p>
      {cleared && (
        <p role="status" className="text-xs text-muted-foreground">
          {t("screen.cleared")}
        </p>
      )}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
    </section>
  );
}
