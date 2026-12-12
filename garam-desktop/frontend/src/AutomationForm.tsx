import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { Textarea } from "@garam/design/ui/textarea";
import { useState } from "react";

import {
  type Automation,
  type AutomationDraft,
  Every,
  type Participant,
  type Schedule,
} from "./hub";
import { useT } from "./i18n";
import { message } from "./message";
import type { Word } from "./messages.en";
import { WEEKDAYS } from "./schedule";

// The schedule's kinds, in the form's words.
const KINDS: [Schedule["every"], Word][] = [
  [Every.EveryMinutes, "automations.everyMinutes"],
  [Every.EveryHours, "automations.everyHours"],
  [Every.EveryDay, "automations.everyDay"],
  [Every.EveryWeek, "automations.everyWeek"],
];

const SELECT = "h-9 rounded-md border bg-background px-2 text-sm font-normal";

// The form of a new automation, or of a change to one. A change keeps
// whether it is on, which the list turns.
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
  const [bot, setBot] = useState(editing?.bot ?? bots[0]?.id ?? "");
  const [every, setEvery] = useState<Schedule["every"]>(
    editing?.schedule.every ?? Every.EveryDay,
  );
  const [interval, setCount] = useState(
    editing?.schedule.interval ? String(editing.schedule.interval) : "",
  );
  const [at, setAt] = useState(editing?.schedule.at || "09:00");
  const [days, setDays] = useState<number[]>(editing?.schedule.days ?? []);
  const [text, setText] = useState(editing?.text ?? "");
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
    save({ bot, schedule, text, on: editing?.on ?? true }).catch((error) => {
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
