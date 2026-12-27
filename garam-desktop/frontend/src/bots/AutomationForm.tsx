import {
  type HeldAbout,
  useHeld,
  useHeldAct,
} from "@garam/design/hooks/use-held";
import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { Textarea } from "@garam/design/ui/textarea";
import { type ReactNode, useCallback } from "react";

import {
  type Automation,
  type AutomationAllow,
  type AutomationDraft,
  Every,
  type Participant,
  type Schedule,
} from "../core/hub";
import { useT } from "../i18n";
import { message } from "../lib/message";
import type { Word } from "../messages.en";
import { WEEKDAYS } from "./schedule";
import { UNABLE } from "./unable";
import { usePolled } from "../lib/usePolled";

// The outputs an automation's task can be allowed, in the form's words:
// each the hub's tools that make it.
const OUTPUTS: [string, Word][] = [
  ["chat", "automations.outputChat"],
  ["mail", "automations.outputMail"],
  ["document", "automations.outputDocument"],
  ["todo", "automations.outputTodo"],
];

// Why a request from outside cannot start an automation of a bot, by the
// core's word, where the words are not an errand's.
const NO_WEBHOOK: Record<string, Word | undefined> = {
  signedOut: "automations.unable.signedOut",
  organization: "automations.unable.organization",
  subscription: "automations.unable.subscription",
};

// What starts an automation, in the form's words.
const KINDS: [Fields["every"], Word][] = [
  [Every.EveryMinutes, "automations.everyMinutes"],
  [Every.EveryHours, "automations.everyHours"],
  [Every.EveryDay, "automations.everyDay"],
  [Every.EveryWeek, "automations.everyWeek"],
  ["webhook", "automations.webhook"],
];

const NONE: Partial<Fields> = {};

// Whether two values of a field say the same, ticks in any order.
const same = (a: Fields[keyof Fields], b: Fields[keyof Fields]) =>
  Array.isArray(a) && Array.isArray(b)
    ? JSON.stringify([...a].sort()) === JSON.stringify([...b].sort())
    : a === b;

const SELECT = "h-9 rounded-md border bg-background px-2 text-sm font-normal";

// The form's fields. Those the person changed are held while the form
// is away and until it is saved or given up.
interface Fields {
  bot: string;
  // "webhook" is a request from outside in place of a schedule.
  every: Schedule["every"] | "webhook";
  interval: string;
  at: string;
  days: number[];
  text: string;
  outputs: string[];
  tools: string;
  everyTool: boolean;
}

// The form of a new automation, or of a change to one: its bot,
// schedule and instruction, and what the task a firing gives may call,
// nothing where nothing is ticked or named. A change keeps whether it is
// on, which the list turns, and the condition a message meets to wake
// it, which its file holds; an automation from before allows every tool
// until that is unticked.
export function AutomationForm({
  about,
  bots,
  editing,
  save,
  cancel,
  unusable,
  webhook,
}: {
  // What the form is held by.
  about: HeldAbout;
  bots: Participant[];
  editing?: Automation;
  save: (draft: AutomationDraft) => Promise<unknown>;
  cancel: () => void;
  // The core's word for why no request can start an automation of a bot,
  // empty where one can.
  unusable: (bot: string) => Promise<string>;
  // The address and secret of a saved one a request starts.
  webhook?: ReactNode;
}) {
  const t = useT();
  const spec = editing?.spec;
  const first: Fields = {
    bot: spec?.bot ?? bots[0]?.id ?? "",
    every: spec?.webhook
      ? "webhook"
      : (spec?.schedule?.every ?? Every.EveryDay),
    interval: spec?.schedule?.interval ? String(spec.schedule.interval) : "",
    at: spec?.schedule?.at || "09:00",
    days: spec?.schedule?.days ?? [],
    text: editing?.instruction ?? "",
    outputs: spec?.allow.outputs ?? [],
    tools: (spec?.allow.tools ?? []).join(", "),
    everyTool: spec?.allow.all ?? false,
  };
  const [edits, setEdits, drop] = useHeld<Partial<Fields>>(about, NONE);
  // A field left alone says what was just read.
  const fields = { ...first, ...edits };
  const { every, interval, at, days, text, outputs, tools, everyTool } = fields;
  // A bot no longer there is not kept chosen.
  const bot =
    fields.bot === first.bot || bots.some((one) => one.id === fields.bot)
      ? fields.bot
      : first.bot;
  const change = <K extends keyof Fields>(
    field: K,
    next: Fields[K] | ((was: Fields[K]) => Fields[K]),
  ) =>
    setEdits((was) => {
      const { [field]: held, ...rest } = was;
      const value =
        typeof next === "function"
          ? (next as (was: Fields[K]) => Fields[K])(
              (held ?? first[field]) as Fields[K],
            )
          : next;
      // One put back as it is read is no longer changed.
      return same(value, first[field]) ? rest : { ...rest, [field]: value };
    });
  const [{ busy = false, failure }, act] = useHeldAct({
    ...about,
    id: `${about.id}/save`,
  });

  const outside = every === "webhook";
  const read = useCallback(
    async () => ({ bot, why: outside && bot ? await unusable(bot) : "" }),
    [bot, outside, unusable],
  );
  const { data: asked } = usePolled(read);
  // What was read of another bot says nothing of this one.
  const why = outside && asked?.bot === bot ? asked.why : "";
  // One that a request already starts is changed all the same.
  const kept = !!spec?.webhook && spec.bot === bot;
  const byInterval = every === "minutes" || every === "hours";
  const whole = /^[1-9]\d*$/.test(interval);
  const complete =
    bot !== "" &&
    text.trim() !== "" &&
    (outside
      ? kept || (asked?.bot === bot && asked.why === "")
      : byInterval
        ? whole
        : at !== "" && (every === "daily" || days.length > 0));

  const submit = (event: React.FormEvent) => {
    event.preventDefault();
    if (!complete) return;
    const schedule: Schedule | null =
      every === "webhook"
        ? null
        : every === "minutes" || every === "hours"
          ? { every, interval: Number(interval), at: "", days: null }
          : { every, interval: 0, at, days: every === "weekly" ? days : null };
    // A request from outside is allowed outputs alone.
    const allow: AutomationAllow = {
      tools: outside
        ? []
        : tools
            .split(",")
            .map((one) => one.trim())
            .filter((one) => one !== ""),
      outputs,
      all: !outside && everyTool,
    };
    act(
      () =>
        save({
          spec: {
            bot,
            schedule,
            ...(outside && { webhook: true }),
            on: spec?.on ?? true,
            when: spec?.when ?? { scope: "org", senders: null, contains: null },
            allow,
          },
          instruction: text,
        }).then(drop),
      (error) => t("automations.saveFailed", { reason: message(error, t) }),
    );
  };

  return (
    <form onSubmit={submit} className="flex flex-col gap-4 pt-2">
      <h1 className="screen-title">
        {editing ? t("automations.formChange") : t("automations.new")}
      </h1>
      {/* Nothing changes under a save on its way. */}
      <fieldset disabled={busy} className="flex flex-col gap-4">
        <label className="flex flex-col gap-1.5 text-sm font-medium">
          {t("automations.bot")}
          <select
            value={bot}
            onChange={(event) => change("bot", event.target.value)}
            className={SELECT}
          >
            {bots.map(({ id, name }) => (
              <option key={id} value={id}>
                {name}
              </option>
            ))}
          </select>
        </label>
        <label className="flex flex-col gap-1.5 text-sm font-medium">
          {t("automations.repeats")}
          <select
            value={every}
            onChange={(event) =>
              change("every", event.target.value as Fields["every"])
            }
            className={SELECT}
          >
            {KINDS.map(([kind, words]) => (
              <option key={kind} value={kind}>
                {t(words)}
              </option>
            ))}
          </select>
        </label>
        {why && (
          <p role="status" className="-mt-2.5 text-xs text-muted-foreground">
            {t(NO_WEBHOOK[why] ?? UNABLE[why] ?? "assign.unable.other")}
          </p>
        )}
        {outside ? null : byInterval ? (
          <label className="flex flex-col gap-1.5 text-sm font-medium">
            {every === "minutes"
              ? t("automations.minutesBetween")
              : t("automations.hoursBetween")}
            <Input
              type="number"
              min={1}
              step={1}
              value={interval}
              onChange={(event) => change("interval", event.target.value)}
              className="font-normal"
            />
          </label>
        ) : (
          <label className="flex flex-col gap-1.5 text-sm font-medium">
            {t("automations.at")}
            <Input
              type="time"
              value={at}
              onChange={(event) => change("at", event.target.value)}
              className="font-normal"
            />
          </label>
        )}
        {every === "weekly" && (
          <fieldset className="flex flex-col gap-1.5">
            <legend className="text-sm font-medium">
              {t("automations.on")}
            </legend>
            <div className="flex flex-wrap gap-x-4 gap-y-2">
              {WEEKDAYS.map(([day, name]) => (
                <label key={day} className="flex items-center gap-2 text-sm">
                  <input
                    type="checkbox"
                    checked={days.includes(day)}
                    onChange={(event) =>
                      change("days", (now) =>
                        event.target.checked
                          ? [...now, day]
                          : now.filter((one) => one !== day),
                      )
                    }
                    className="size-4 accent-primary"
                  />
                  {t(name)}
                </label>
              ))}
            </div>
          </fieldset>
        )}
        <label className="flex flex-col gap-1.5 text-sm font-medium">
          {t("automations.text")}
          <Textarea
            value={text}
            onChange={(event) => change("text", event.target.value)}
            placeholder={t("automations.textHint")}
            className="min-h-24 font-normal"
          />
        </label>
        <fieldset className="flex flex-col gap-1.5">
          <legend className="text-sm font-medium">
            {t("automations.allows")}
          </legend>
          <p className="text-xs text-muted-foreground">
            {outside
              ? t("automations.webhookAllows")
              : t("automations.allowsHint")}
          </p>
          {!outside && spec?.allow.all && (
            <label className="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={everyTool}
                onChange={(event) => change("everyTool", event.target.checked)}
                className="size-4 accent-primary"
              />
              {t("automations.everyTool")}
            </label>
          )}
          {(outside || !everyTool) && (
            <>
              <div className="flex flex-wrap gap-x-4 gap-y-2">
                {OUTPUTS.map(([output, words]) => (
                  <label
                    key={output}
                    className="flex items-center gap-2 text-sm"
                  >
                    <input
                      type="checkbox"
                      checked={outputs.includes(output)}
                      onChange={(event) =>
                        change("outputs", (now) =>
                          event.target.checked
                            ? [...now, output]
                            : now.filter((one) => one !== output),
                        )
                      }
                      className="size-4 accent-primary"
                    />
                    {t(words)}
                  </label>
                ))}
              </div>
              {!outside && (
                <label className="flex flex-col gap-1.5 text-sm font-medium">
                  {t("automations.tools")}
                  <Input
                    value={tools}
                    onChange={(event) => change("tools", event.target.value)}
                    placeholder={t("automations.toolsHint")}
                    className="font-normal"
                  />
                </label>
              )}
            </>
          )}
        </fieldset>
        {outside && webhook}
        {failure && (
          <p role="alert" className="text-xs text-danger">
            {failure}
          </p>
        )}
        <div className="flex justify-end gap-2">
          <Button
            type="button"
            variant="outline"
            onClick={() => {
              drop();
              cancel();
            }}
          >
            {t("automations.cancel")}
          </Button>
          <Button type="submit" disabled={!complete}>
            {busy
              ? t("automations.saving")
              : editing
                ? t("automations.save")
                : t("automations.create")}
          </Button>
        </div>
      </fieldset>
    </form>
  );
}
