import { type ReactNode, useId, useState } from "react";

import { cn } from "../lib/class-names";
import { Button } from "../ui/button";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "../ui/dialog";
import { Input } from "../ui/input";
import { Actions } from "./actions";
import { CheckLine, type CheckState, CodePanel } from "./code-panel";
import { EffectMark } from "./effect";
import { useEnv } from "./env";
import { Unread } from "./unread";
import { Trial, type TrialOutcome, type TrialQuestion } from "./trial";
import {
  type CheckOutcome,
  contextKeys,
  type EditorNames,
  type PolicyDraft,
  whereOptions,
  whoOptions,
  withConditions,
} from "./model";
import type { Effect } from "./port";
import { Conditions, Targets } from "./targets";
import { useDraft } from "./use-draft";

// The policy service's word for what each effect writes.
export const KIND_OF = { allow: "permit", block: "guardrail" } as const;

export interface RuleDraft {
  name: string;
  effect: Effect;
  text: string;
}

function Row({ title, children }: { title: string; children: ReactNode }) {
  const id = useId();
  return (
    <div
      role="group"
      aria-labelledby={id}
      className="flex min-w-0 flex-col gap-2 px-5 py-4 md:flex-row md:items-start md:gap-5"
    >
      <span id={id} className="shrink-0 pt-1.5 text-muted-foreground md:w-32">
        {title}
      </span>
      <div className="min-w-0 flex-1">{children}</div>
    </div>
  );
}

// A rule, made or edited by its choices or its code (ADR-0438). The
// effect is chosen when the rule is made and only shown afterwards.
export function RuleEditor({
  names,
  check,
  ask,
  rule,
  next,
  renamable = false,
  mayAllow = true,
  mayBlock = true,
  error,
  saving,
  onSave,
  onCancel,
}: {
  names: EditorNames;
  check: (kind: string, draft: PolicyDraft) => Promise<CheckOutcome>;
  // Asks what the text written so far would decide.
  ask: (
    effect: Effect,
    text: string,
    question: TrialQuestion,
  ) => Promise<TrialOutcome>;
  // The rule edited; absent where one is made.
  rule?: RuleDraft;
  // The number the version saved will take.
  next?: number;
  // Whether the app can rename the rule edited.
  renamable?: boolean;
  mayAllow?: boolean;
  mayBlock?: boolean;
  // What a save was refused with.
  error?: string;
  saving?: boolean;
  onSave: (draft: RuleDraft) => void;
  onCancel: () => void;
}) {
  const { t } = useEnv();
  const [name, setName] = useState(rule?.name ?? "");
  const [effect, setEffect] = useState<Effect>(
    rule?.effect ?? (mayAllow ? "allow" : "block"),
  );
  const [mode, setMode] = useState<"choose" | "code">("choose");
  const [asked, setAsked] = useState(false);
  const [testing, setTesting] = useState(false);
  const draft = useDraft({
    initialText: rule?.text ?? "",
    org: names.org.grn,
    kind: KIND_OF[effect],
    check,
  });
  const { text, report, picking, refused, unchecked, shown } = draft;
  const current = report?.text === text;
  const problems = picking ? refused : (report?.problems ?? []);
  const waiting = picking
    ? picking.emptied.size === 0 && refused.length === 0
    : text.trim() !== "" && !current;
  const state: CheckState = unchecked
    ? "unchecked"
    : problems.length > 0
      ? "faulty"
      : waiting
        ? "checking"
        : current
          ? "fine"
          : "idle";
  const missing = (picking?.emptied.size ?? 0) > 0;
  const naming = rule === undefined || renamable;
  const nameless = naming && name.trim() === "";

  const save = () => {
    if (missing || nameless) {
      setAsked(true);
      return;
    }
    onSave({ name: name.trim(), effect, text });
  };

  const choice = (value: Effect, hint: "allow" | "block") => (
    <label
      className={cn(
        "flex min-h-11 cursor-pointer items-center gap-3 rounded-md border px-4 py-2",
        effect === value && "border-foreground",
      )}
    >
      <input
        type="radio"
        name="effect"
        className="size-4 accent-primary"
        checked={effect === value}
        onChange={() => {
          // The choices are written again for the effect chosen.
          if (shown && text !== "") draft.pick(shown);
          setEffect(value);
        }}
      />
      <EffectMark effect={value} />
      <span className="text-muted-foreground">
        {t(`rules.effect.${hint}.hint`)}
      </span>
    </label>
  );

  const segment = (value: "choose" | "code") => (
    <button
      type="button"
      aria-pressed={mode === value}
      onClick={() => setMode(value)}
      className={cn(
        "min-h-8 cursor-pointer rounded-md px-4 text-sm outline-none focus-visible:ring-2 focus-visible:ring-ring",
        mode === value ? "bg-accent font-semibold" : "text-muted-foreground",
      )}
    >
      {t(`rules.mode.${value}`)}
    </button>
  );

  const title = rule
    ? t("rules.edit.title", { name: rule.name })
    : t("rules.new.title");
  return (
    <section aria-label={title} className="flex flex-col gap-4">
      <header className="flex min-h-11 flex-wrap items-center gap-2">
        <h1 className="screen-title mr-auto">{title}</h1>
        <div className="flex rounded-lg border p-0.5">
          {segment("choose")}
          {segment("code")}
        </div>
        <Button
          type="button"
          variant="outline"
          size="lg"
          disabled={text.trim() === "" || problems.length > 0 || missing}
          onClick={() => setTesting(true)}
        >
          {t("rules.try.button")}
        </Button>
        <Button type="button" variant="outline" size="lg" onClick={onCancel}>
          {t("rules.cancel")}
        </Button>
        <Button
          type="button"
          size="lg"
          disabled={saving || !(draft.savable || missing || nameless)}
          onClick={save}
        >
          {saving
            ? t("rules.saving")
            : next === undefined
              ? t("rules.save")
              : t("rules.save.version", { version: String(next) })}
        </Button>
      </header>
      <Unread names={names} />
      <div className="divide-y rounded-xl border bg-card">
        <Row title={t("rules.edit.name")}>
          {!naming ? (
            <p className="pt-1.5">{rule?.name}</p>
          ) : (
            <>
              <Input
                aria-label={t("rules.edit.name")}
                value={name}
                maxLength={100}
                onChange={(event) => setName(event.target.value)}
                aria-invalid={asked && nameless}
                className="h-10 max-w-160"
              />
              {asked && nameless && (
                <p role="alert" className="pt-1 text-sm text-danger">
                  {t("rules.pickOne")}
                </p>
              )}
            </>
          )}
        </Row>
        <Row title={t("rules.edit.effect")}>
          {rule ? (
            <p className="pt-1.5">
              <EffectMark effect={rule.effect} />
            </p>
          ) : (
            <div className="flex flex-wrap gap-2">
              {mayAllow && choice("allow", "allow")}
              {mayBlock && choice("block", "block")}
            </div>
          )}
        </Row>
      </div>
      {mode === "choose" && shown && (
        <div className="divide-y rounded-xl border bg-card">
          <Row title={t("rules.who")}>
            <Targets
              part="who"
              title={t("rules.who")}
              options={whoOptions(names)}
              names={names}
              picking={shown}
              asked={asked}
              onPick={draft.pick}
            />
          </Row>
          <Row
            title={t(
              effect === "block" ? "rules.actions.block" : "rules.actions",
            )}
          >
            <Actions
              actions={names.actions}
              picking={shown}
              asked={asked}
              onPick={draft.pick}
            />
          </Row>
          <Row title={t("rules.where")}>
            <Targets
              part="where"
              title={t("rules.where")}
              options={whereOptions(names)}
              names={names}
              picking={shown}
              asked={asked}
              onPick={draft.pick}
            />
          </Row>
          <Row title={t("rules.when")}>
            <Conditions
              when={shown.choices.when}
              keys={contextKeys(shown.choices.actions)}
              onChange={(when) => draft.pick(withConditions(shown, when))}
            />
          </Row>
        </div>
      )}
      {mode === "choose" && !shown && (
        <p className="rounded-xl border bg-card px-5 py-4 text-muted-foreground">
          {t(
            !current
              ? "rules.reading"
              : problems.length > 0
                ? "rules.faultyNoChoices"
                : "rules.codeOnly",
          )}
        </p>
      )}
      {mode === "code" && (
        <CodePanel
          text={text}
          onChange={draft.type}
          onFormat={draft.format}
          problems={problems}
          error={error}
        />
      )}
      {error && mode === "choose" && (
        <p role="alert" className="text-sm text-danger">
          {error}
        </p>
      )}
      <CheckLine state={state} problems={problems} />
      <Dialog open={testing} onOpenChange={setTesting}>
        <DialogContent className="max-h-[90vh] overflow-auto sm:max-w-4xl">
          <DialogHeader>
            <DialogTitle>{t("rules.try.title")}</DialogTitle>
          </DialogHeader>
          <Trial
            text={text}
            names={names}
            initial={shown?.choices}
            ask={(question) => ask(effect, text, question)}
          />
        </DialogContent>
      </Dialog>
    </section>
  );
}
