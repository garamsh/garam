import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { Textarea } from "@garam/design/ui/textarea";
import { useState } from "react";

import {
  type Automation,
  type AutomationAllow,
  type AutomationDraft,
  Every,
  type Participant,
  type Schedule,
} from "./hub";
import { useT } from "./i18n";
import { message } from "./message";
import type { Word } from "./messages.en";
import { WEEKDAYS } from "./schedule";

// The outputs an automation's task can be allowed, in the form's words:
// each the hub's tools that make it.
const OUTPUTS: [string, Word][] = [
  ["chat", "automations.outputChat"],
  ["mail", "automations.outputMail"],
  ["document", "automations.outputDocument"],
  ["todo", "automations.outputTodo"],
];

// The schedule's kinds, in the form's words.
const KINDS: [Schedule["every"], Word][] = [
  [Every.EveryMinutes, "automations.everyMinutes"],
  [Every.EveryHours, "automations.everyHours"],
  [Every.EveryDay, "automations.everyDay"],
  [Every.EveryWeek, "automations.everyWeek"],
];

const SELECT = "h-9 rounded-md border bg-background px-2 text-sm font-normal";

// The form of a new automation, or of a change to one: its bot,
// schedule and instruction, and what the task a firing gives may call,
// nothing where nothing is ticked or named. A change keeps whether it is
// on, which the list turns, and the condition a message meets to wake
// it, which its file holds; an automation from before allows every tool
// until that is unticked.
export function AutomationForm({
  bots,
  editing,
  save,
  cancel,
}: {
  bots: Participant[];
  editing?: Automation;
  save: (draft: AutomationDraft) => Promise<unknown>;
  cancel: () => void;
}) {
  const t = useT();
  const spec = editing?.spec;
  const [bot, setBot] = useState(spec?.bot ?? bots[0]?.id ?? "");
  const [every, setEvery] = useState<Schedule["every"]>(
    spec?.schedule?.every ?? Every.EveryDay,
  );
  const [interval, setCount] = useState(
    spec?.schedule?.interval ? String(spec.schedule.interval) : "",
  );
  const [at, setAt] = useState(spec?.schedule?.at || "09:00");
  const [days, setDays] = useState<number[]>(spec?.schedule?.days ?? []);
  const [text, setText] = useState(editing?.instruction ?? "");
  const [outputs, setOutputs] = useState<string[]>(spec?.allow.outputs ?? []);
  const [tools, setTools] = useState((spec?.allow.tools ?? []).join(", "));
  const [everyTool, setEveryTool] = useState(spec?.allow.all ?? false);
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();

  const byInterval = every === "minutes" || every === "hours";
  const whole = /^[1-9]\d*$/.test(interval);
  const complete =
    bot !== "" &&
    text.trim() !== "" &&
    (byInterval ? whole : at !== "" && (every === "daily" || days.length > 0));

  const submit = (event: React.FormEvent) => {
    event.preventDefault();
    if (!complete) return;
    setBusy(true);
    setFailure(undefined);
    const schedule: Schedule = byInterval
      ? { every, interval: Number(interval), at: "", days: null }
      : { every, interval: 0, at, days: every === "weekly" ? days : null };
    const allow: AutomationAllow = {
      tools: tools
        .split(",")
        .map((one) => one.trim())
        .filter((one) => one !== ""),
      outputs,
      all: everyTool,
    };
    save({
      spec: {
        bot,
        schedule,
        on: spec?.on ?? true,
        when: spec?.when ?? { scope: "org", senders: null, contains: null },
        allow,
      },
      instruction: text,
    }).catch((error) => {
      setFailure(t("automations.saveFailed", { reason: message(error) }));
      setBusy(false);
    });
  };

  return (
    <form onSubmit={submit} className="flex flex-col gap-4 pt-2">
      <h1 className="text-2xl font-bold tracking-tight">
        {editing ? t("automations.formChange") : t("automations.new")}
      </h1>
      {/* Nothing changes under a save on its way. */}
      <fieldset disabled={busy} className="flex flex-col gap-4">
        <label className="flex flex-col gap-1.5 text-sm font-medium">
          {t("automations.bot")}
          <select
            value={bot}
            onChange={(event) => setBot(event.target.value)}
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
              setEvery(event.target.value as Schedule["every"])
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
        {byInterval ? (
          <label className="flex flex-col gap-1.5 text-sm font-medium">
            {every === "minutes"
              ? t("automations.minutesBetween")
              : t("automations.hoursBetween")}
            <Input
              type="number"
              min={1}
              step={1}
              value={interval}
              onChange={(event) => setCount(event.target.value)}
              className="font-normal"
            />
          </label>
        ) : (
          <label className="flex flex-col gap-1.5 text-sm font-medium">
            {t("automations.at")}
            <Input
              type="time"
              value={at}
              onChange={(event) => setAt(event.target.value)}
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
                      setDays((now) =>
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
            onChange={(event) => setText(event.target.value)}
            placeholder={t("automations.textHint")}
            className="min-h-24 font-normal"
          />
        </label>
        <fieldset className="flex flex-col gap-1.5">
          <legend className="text-sm font-medium">
            {t("automations.allows")}
          </legend>
          <p className="text-xs text-muted-foreground">
            {t("automations.allowsHint")}
          </p>
          {spec?.allow.all && (
            <label className="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={everyTool}
                onChange={(event) => setEveryTool(event.target.checked)}
                className="size-4 accent-primary"
              />
              {t("automations.everyTool")}
            </label>
          )}
          {!everyTool && (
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
                        setOutputs((now) =>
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
              <label className="flex flex-col gap-1.5 text-sm font-medium">
                {t("automations.tools")}
                <Input
                  value={tools}
                  onChange={(event) => setTools(event.target.value)}
                  placeholder={t("automations.toolsHint")}
                  className="font-normal"
                />
              </label>
            </>
          )}
        </fieldset>
        {failure && (
          <p role="alert" className="text-xs text-danger">
            {failure}
          </p>
        )}
        <div className="flex justify-end gap-2">
          <Button type="button" variant="outline" onClick={cancel}>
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
