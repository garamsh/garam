import { useEffect, useState } from "react";

import { useT } from "../i18n";
import type { Word } from "../messages.en";
import { message } from "../lib/message";
import type { Core } from "../core/place";
import { Gap, IsolationState } from "./workspaceKind";

type Isolation = Awaited<ReturnType<Core["botIsolation"]>>;
type Mixed = Awaited<ReturnType<Core["botMixed"]>>;

const STATE_WORDS: Record<string, Word> = {
  [IsolationState.IsolationIsolated]: "isolation.isolated",
  [IsolationState.IsolationAsIs]: "isolation.asIs",
  [IsolationState.IsolationUnknown]: "isolation.unknown",
};

const GAP_WORDS: Record<string, Word> = {
  [Gap.GapSharedKernel]: "isolation.sharedKernel",
  [Gap.GapShellReadsLogin]: "isolation.shellReadsLogin",
  [Gap.GapDeveloperMode]: "isolation.developerMode",
  [Gap.GapUnknown]: "isolation.developerModeUnknown",
};

// How far a bot's workspace is held apart from the PC's others, and the
// notice that it has handled several organizations' material. Both are
// shown and neither refuses anything.
export function BotIsolationStatus({
  core,
  bot,
}: {
  core: Pick<Core, "botIsolation" | "botMixed">;
  bot: string;
}) {
  const t = useT();
  const [isolation, setIsolation] = useState<Isolation>();
  const [mixed, setMixed] = useState<Mixed>();
  const [failure, setFailure] = useState<string>();
  const [mixedFailure, setMixedFailure] = useState<string>();

  useEffect(() => {
    let live = true;
    setIsolation(undefined);
    setMixed(undefined);
    setFailure(undefined);
    setMixedFailure(undefined);
    core.botIsolation(bot).then(
      (one) => live && setIsolation(one),
      (error: unknown) => live && setFailure(message(error)),
    );
    core.botMixed(bot).then(
      (one) => live && setMixed(one),
      (error: unknown) => live && setMixedFailure(message(error)),
    );
    return () => {
      live = false;
    };
  }, [core, bot]);

  if (failure !== undefined) {
    return (
      <p role="alert" className="text-xs text-danger">
        {t("isolation.unreadable", { reason: failure })}
      </p>
    );
  }
  if (isolation === undefined) return null;
  return (
    <section
      aria-label={t("isolation.label")}
      className="flex flex-col gap-1 rounded-xl border bg-card px-4 py-3 text-sm"
    >
      <span className="font-semibold">{t("isolation.label")}</span>
      <span>{t(STATE_WORDS[isolation.state])}</span>
      {(isolation.isolation.gaps ?? []).map((gap) => (
        <span key={gap} className="text-xs text-muted-foreground">
          {t(GAP_WORDS[gap])}
        </span>
      ))}
      {mixedFailure !== undefined && (
        <p role="alert" className="text-xs text-danger">
          {t("isolation.mixedUnreadable", { reason: mixedFailure })}
        </p>
      )}
      {mixed?.mixed && (
        <p role="status" className="text-xs text-muted-foreground">
          {t("isolation.mixed", { count: String(mixed.count) })}
        </p>
      )}
    </section>
  );
}
