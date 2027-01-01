import { TIME_OF_DAY, TimeField } from "@garam/design/components/time-field";
import { useHeld, useHeldAct } from "@garam/design/hooks/use-held";
import { cn } from "@garam/design/lib/class-names";
import { SettingsSwitch } from "@garam/design/settings/frame";
import { Button } from "@garam/design/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import { Input } from "@garam/design/ui/input";
import { Textarea } from "@garam/design/ui/textarea";
import { EllipsisIcon, Trash2Icon, TriangleAlertIcon } from "lucide-react";
import { type ReactNode, useCallback } from "react";

import { HubAvatar } from "../components/HubAvatar";
import {
  type Automation,
  type AutomationDraft,
  type AutomationRow,
  Every,
  type HubCore,
  type Participant,
  RequestBarrier,
  type Schedule,
} from "../core/hub";
import { useFormat, useT } from "../i18n";
import { topicParticle } from "../lib/josa";
import { message } from "../lib/message";
import { usePolled } from "../lib/usePolled";
import type { Word } from "../messages.en";
import { Allow, type Allowed } from "./AutomationAllow";
import { KIND_ICONS } from "./AutomationList";
import { type GitHubFields, GitHubWhen } from "./GitHubWhen";
import { Line, Page, Pick, Said } from "./AutomationPage";
import {
  failureWords,
  type StartedBy,
  STARTS,
  WEEKDAYS,
  shortWeekday,
  whenWords,
} from "./automationRows";

// Why a request from outside cannot start an automation of a bot:
// beside the bot in the list, and below the form either as a sentence's
// middle (why) or as it is (line). Typed by the core's own list, so a
// reason added there does not build without its words.
type Told = { beside: Word } & ({ why: Word } | { line: Word });

const same = (word: Word): Told => ({ beside: word, line: word });

const REQUEST_BARRIERS: Record<
  Exclude<RequestBarrier, RequestBarrier.$zero>,
  Told
> = {
  [RequestBarrier.BarrierSignedOut]: {
    beside: "automations.unable.signedOut",
    line: "automations.unableSignedOut",
  },
  [RequestBarrier.BarrierOrganization]: {
    beside: "automations.unable.organization",
    why: "automations.unableWhy.organization",
  },
  [RequestBarrier.BarrierUnisolated]: {
    beside: "automations.unable.unisolated",
    why: "automations.unableWhy.unisolated",
  },
  [RequestBarrier.BarrierDeveloperMode]: {
    beside: "automations.unable.developerMode",
    why: "automations.unableWhy.developerMode",
  },
  [RequestBarrier.BarrierSubscription]: {
    beside: "automations.unable.subscription",
    why: "automations.unableWhy.subscription",
  },
  [RequestBarrier.BarrierChecking]: same("automations.unable.checking"),
  [RequestBarrier.BarrierEngineNotConfined]: same("automations.unable.engine"),
  [RequestBarrier.BarrierDaemonOlder]: same("assign.unable.older"),
  [RequestBarrier.BarrierPaused]: same("assign.unable.paused"),
  [RequestBarrier.BarrierWorkspace]: same("assign.unable.workspace"),
  [RequestBarrier.BarrierKeyGiven]: same("assign.unable.keyGiven"),
  [RequestBarrier.BarrierKeyLimit]: same("assign.unable.keyLimit"),
  [RequestBarrier.BarrierEngineUnanswered]: same("assign.unable.unanswered"),
  [RequestBarrier.BarrierEngineManaged]: same("assign.unable.managed"),
  [RequestBarrier.BarrierPlanNotPersonal]: same("assign.unable.plan"),
  [RequestBarrier.BarrierSignInNeeded]: same("assign.unable.signIn"),
};

// The daemon may give a reason the core does not list.
const toldOf = (barrier: string): Told =>
  (REQUEST_BARRIERS as Record<string, Told | undefined>)[barrier] ??
  same("assign.unable.other");

// What a bot no message can wake says in place of saving.
const BARRIERS: Record<string, Word | undefined> = {
  registered: "waking.registeredWhy",
  notIsolated: "waking.notIsolatedWhy",
};

const REPEATS: [Schedule["every"], Word][] = [
  [Every.EveryMinutes, "automations.everyMinutes"],
  [Every.EveryHours, "automations.everyHours"],
  [Every.EveryDay, "automations.everyDay"],
  [Every.EveryWeek, "automations.everyWeek"],
];

// The time a new automation starts at until another is chosen.
const AT = "09:00";

// The form's fields. Those the person changed are held while the form
// is away and until it is saved or given up.
export interface Fields extends Allowed, GitHubFields {
  bot: string;
  kind: StartedBy;
  on: boolean;
  every: Schedule["every"];
  interval: string;
  at: string;
  weekdays: number[];
  text: string;
}

function firstFields(row: AutomationRow | undefined, bot: string): Fields {
  const spec = row?.automation?.spec;
  const github = spec?.github;
  return {
    bot: row?.bot || bot,
    kind:
      row?.kind === "message"
        ? "message"
        : github
          ? "github"
          : spec?.webhook
            ? "request"
            : "time",
    on: row?.kind === "message" ? row.state !== "off" : (spec?.on ?? true),
    every: spec?.schedule?.every ?? Every.EveryDay,
    interval: spec?.schedule?.interval ? String(spec.schedule.interval) : "",
    at: spec?.schedule?.at || AT,
    weekdays: spec?.schedule?.days ?? [],
    text: row?.automation?.instruction ?? "",
    outputs: spec?.allow.outputs ?? [],
    tools: spec?.allow.tools ?? [],
    everyTool: spec?.allow.all ?? false,
    repository: github?.repository ?? "",
    pullRequest: github?.pullRequest ?? 0,
    ref: github?.ref ?? "",
    checks: github?.checks ?? false,
    days: github?.days || 7,
  };
}

const NONE: Partial<Fields> = {};

type Core = Pick<
  HubCore,
  | "createAutomation"
  | "changeAutomation"
  | "automationUnusable"
  | "automationTools"
  | "gitHubRepositories"
  | "gitHubPullRequests"
  | "botWaking"
  | "setBotWaking"
>;

// The form of a new automation, or of a change to one or to a bot's new
// messages: its bot, when it starts, what it does and what that may
// call. Nothing is allowed where nothing is ticked.
export function Editor({
  core,
  bots,
  row,
  bot: fixed,
  back,
  saved,
  remove,
  webhook,
}: {
  core: Core;
  bots: Participant[];
  // Absent for a new one.
  row?: AutomationRow;
  // The bot a new one is for until another is chosen.
  bot?: string;
  back: () => void;
  // What was saved, absent for a bot's new messages.
  saved: (one?: Automation, draft?: AutomationDraft) => void;
  remove: () => void;
  // The address and secret of a saved one a request starts.
  webhook?: ReactNode;
}) {
  const t = useT();
  const format = useFormat();
  const id = row?.automation?.id ?? (row ? `message:${row.bot}` : "new");
  const about = {
    org: "",
    screen: "automationForm",
    id: `${fixed ?? ""}/${id}`,
  };
  const first = firstFields(row, fixed ?? bots[0]?.id ?? "");
  const [edits, setEdits, drop] = useHeld<Partial<Fields>>(about, NONE);
  // A field left alone says what was just read.
  const fields = { ...first, ...edits };
  const { kind, every, interval, at, weekdays, text } = fields;
  // A bot no longer there is not kept chosen.
  const bot =
    fields.bot === first.bot || bots.some((one) => one.id === fields.bot)
      ? fields.bot
      : first.bot;
  const change = (next: Partial<Fields>) =>
    setEdits((was) => ({ ...was, ...next }));
  const [{ busy = false, failure }, act] = useHeldAct({
    ...about,
    id: `${about.id}/save`,
  });
  const name = bots.find((one) => one.id === bot)?.name ?? "";
  const messages = kind === "message";

  const ids = bots.map((one) => one.id).join("\n");
  const readUnusable = useCallback(async () => {
    if (kind !== "request") return {};
    const all = await Promise.all(
      ids
        .split("\n")
        .filter((one) => one !== "")
        .map(async (one) => [one, await core.automationUnusable(one)] as const),
    );
    return Object.fromEntries(all) as Record<string, string>;
  }, [core, ids, kind]);
  const unusable = usePolled(readUnusable).data;
  // One that a request already starts is changed all the same.
  const keptBot = row?.automation?.spec.webhook ? row.bot : undefined;
  const why = kind === "request" && bot !== keptBot ? unusable?.[bot] : "";
  const told = why ? toldOf(why) : undefined;

  const readWaking = useCallback(
    async () => ({
      bot,
      barrier: messages && bot ? (await core.botWaking(bot)).barrier : "",
    }),
    [core, bot, messages],
  );
  const waking = usePolled(readWaking).data;
  const barrier = waking?.bot === bot ? BARRIERS[waking.barrier] : undefined;

  const byInterval = every === Every.EveryMinutes || every === Every.EveryHours;
  const starts = {
    time: byInterval
      ? /^[1-9]\d*$/.test(interval)
      : TIME_OF_DAY.test(at) &&
        (every === Every.EveryDay || weekdays.length > 0),
    github:
      fields.repository !== "" && (fields.pullRequest > 0 || fields.ref !== ""),
    request: bot === keptBot || unusable?.[bot] === "",
    message: waking?.bot === bot && waking.barrier === "",
  };
  const complete =
    bot !== "" && (messages || text.trim() !== "") && starts[kind];

  const submit = (event: React.FormEvent) => {
    event.preventDefault();
    if (!complete || busy) return;
    if (messages) {
      act(
        () =>
          core.setBotWaking(bot, row ? fields.on : true).then(() => {
            drop();
            saved();
          }),
        (error) => t("automations.saveFailed", { reason: message(error, t) }),
      );
      return;
    }
    const outside = kind === "request";
    const spec = row?.automation?.spec;
    const draft: AutomationDraft = {
      spec: {
        bot,
        schedule:
          kind !== "time"
            ? null
            : byInterval
              ? { every, interval: Number(interval), at: "", days: null }
              : {
                  every,
                  interval: 0,
                  at,
                  days: every === Every.EveryWeek ? weekdays : null,
                },
        ...(outside && { webhook: true }),
        ...(kind === "github" && {
          github: {
            repository: fields.repository,
            ...(fields.ref
              ? { ref: fields.ref }
              : { pullRequest: fields.pullRequest }),
            checks: fields.checks || fields.ref !== "",
            days: fields.days,
          },
        }),
        on: fields.on,
        when: spec?.when ?? { scope: "org", senders: null, contains: null },
        // A request from outside is allowed outputs alone.
        allow: {
          tools: outside ? [] : fields.tools,
          outputs: fields.outputs,
          all: !outside && fields.everyTool,
        },
      },
      instruction: text,
    };
    act(
      () =>
        (row?.automation
          ? core.changeAutomation(row.automation.id, draft)
          : core.createAutomation(draft)
        ).then((one) => {
          drop();
          saved(one, draft);
        }),
      (error) => t("automations.saveFailed", { reason: message(error, t) }),
    );
  };

  const title = row
    ? t("automations.titleOf", {
        name,
        what: whenWords(t, format, row),
      })
    : t("automations.new");
  const status = row?.automation?.status;
  const held =
    status?.held &&
    t(
      status.unchecked
        ? "automations.unchecked"
        : status.restart
          ? "automations.restart"
          : status.checkKey
            ? "automations.checkKey"
            : "automations.held",
    );
  const notice = status?.error ? (
    <p
      role="alert"
      className="flex items-center gap-3 rounded-lg bg-danger/8 px-4 py-3 text-sm"
    >
      <TriangleAlertIcon aria-hidden className="size-4 shrink-0 text-danger" />
      {failureWords(t, status.error)}
    </p>
  ) : (
    held && (
      <p className="flex items-center gap-3 rounded-lg bg-muted px-4 py-3 text-sm">
        <TriangleAlertIcon
          aria-hidden
          className="size-4 shrink-0 text-muted-foreground"
        />
        {held}
      </p>
    )
  );

  return (
    <form onSubmit={submit} className="contents">
      <Page
        title={title}
        back={back}
        notice={notice}
        actions={
          <>
            {row && (
              <>
                <span className="text-sm">
                  {t(
                    fields.on
                      ? "automations.state.on"
                      : "automations.state.off",
                  )}
                </span>
                <SettingsSwitch
                  label={t(
                    fields.on ? "automations.turnOff" : "automations.turnOn",
                  )}
                  checked={fields.on}
                  disabled={busy}
                  onChange={(on) => change({ on })}
                />
              </>
            )}
            {row?.automation && (
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-lg"
                    aria-label={t("automations.more", { name: title })}
                  >
                    <EllipsisIcon />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  <DropdownMenuItem variant="destructive" onSelect={remove}>
                    <Trash2Icon aria-hidden />
                    {t("automations.remove")}
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            )}
            <Button
              type="button"
              variant="outline"
              size="lg"
              className="px-4"
              onClick={() => {
                drop();
                back();
              }}
            >
              {t("automations.cancel")}
            </Button>
            <Button
              type="submit"
              size="lg"
              className="px-4"
              disabled={!complete || busy}
            >
              {busy
                ? t("automations.saving")
                : row || messages
                  ? t("automations.save")
                  : t("automations.create")}
            </Button>
          </>
        }
      >
        {row?.kind === "message" ? (
          // A bot's new messages are that bot's, and start nothing
          // else.
          <>
            <Line label={t("automations.bot")}>
              <span className="flex h-9 items-center gap-2 self-start rounded-lg bg-muted px-3">
                <HubAvatar id={bot} size={24} />
                {name}
              </span>
            </Line>
            <Line label={t("automations.when")}>
              <span className="flex min-h-9 items-center gap-2">
                <KIND_ICONS.message aria-hidden className="size-4" />
                {t("automations.kind.message")}
              </span>
            </Line>
          </>
        ) : (
          <>
            <Line label={t("automations.bot")}>
              <Pick
                label={t("automations.bot")}
                value={bot}
                disabled={busy}
                options={bots.map((one) => ({
                  value: one.id,
                  label: one.name,
                  mark: <HubAvatar id={one.id} size={24} />,
                  why:
                    kind === "request" && one.id !== keptBot
                      ? unusable?.[one.id] && t(toldOf(unusable[one.id]).beside)
                      : undefined,
                }))}
                onChange={(next) =>
                  // What was picked from one bot's connector is not
                  // another's.
                  change({
                    bot: next,
                    repository: "",
                    pullRequest: 0,
                    ref: "",
                    tools: [],
                  })
                }
              />
            </Line>
            <Line label={t("automations.when")}>
              <div
                role="radiogroup"
                aria-label={t("automations.when")}
                className="flex flex-wrap gap-2"
              >
                {STARTS.map(([start, word]) => {
                  const Icon = KIND_ICONS[start];
                  // An automation cannot become a bot's new messages.
                  const barred =
                    busy ||
                    (!!row && start === "message") ||
                    (start === "request" &&
                      bot !== keptBot &&
                      !!unusable?.[bot]);
                  return (
                    <label
                      key={start}
                      className={cn(
                        "flex h-9 cursor-pointer items-center gap-3 rounded-lg border px-3",
                        kind === start && "border-foreground",
                        barred && "cursor-default opacity-50",
                      )}
                    >
                      <input
                        type="radio"
                        name="starts"
                        className="size-4 accent-primary"
                        checked={kind === start}
                        disabled={barred && kind !== start}
                        onChange={() => change({ kind: start })}
                      />
                      <Icon aria-hidden className="size-4" />
                      {t(word)}
                    </label>
                  );
                })}
              </div>
              {kind === "time" && (
                <div className="flex flex-wrap items-center gap-2">
                  <span className="mr-2 text-muted-foreground">
                    {t("automations.repeats")}
                  </span>
                  <Pick
                    label={t("automations.repeats")}
                    value={every}
                    className="w-52"
                    options={REPEATS.map(([value, word]) => ({
                      value,
                      label: t(word),
                    }))}
                    onChange={(next) =>
                      change({ every: next as Schedule["every"] })
                    }
                  />
                  {every === Every.EveryWeek &&
                    WEEKDAYS.map(([day, word]) => (
                      <Button
                        key={day}
                        type="button"
                        variant={weekdays.includes(day) ? "default" : "outline"}
                        size="icon-lg"
                        aria-label={t(word)}
                        aria-pressed={weekdays.includes(day)}
                        onClick={() =>
                          change({
                            weekdays: weekdays.includes(day)
                              ? weekdays.filter((one) => one !== day)
                              : [...weekdays, day],
                          })
                        }
                      >
                        {shortWeekday(format, day)}
                      </Button>
                    ))}
                  <label className="ml-4 flex items-center gap-4">
                    <span className="text-muted-foreground">
                      {byInterval
                        ? every === Every.EveryMinutes
                          ? t("automations.minutesBetween")
                          : t("automations.hoursBetween")
                        : t("automations.at")}
                    </span>
                    <span className="flex">
                      {byInterval ? (
                        <Input
                          type="number"
                          min={1}
                          step={1}
                          value={interval}
                          onChange={(event) =>
                            change({ interval: event.target.value })
                          }
                          className="h-9 w-28"
                        />
                      ) : (
                        <TimeField
                          aria-label={t("automations.at")}
                          value={at}
                          change={(at) => change({ at })}
                        />
                      )}
                    </span>
                  </label>
                </div>
              )}
              {kind === "github" && (
                <GitHubWhen
                  core={core}
                  bot={bot}
                  value={fields}
                  onChange={change}
                />
              )}
              {told && (
                <p role="status">
                  {"line" in told
                    ? t(told.line)
                    : t("automations.unableBot", {
                        name,
                        topic: topicParticle(name),
                        why: t(told.why),
                      })}
                </p>
              )}
              {kind === "request" &&
                (webhook ?? (
                  <p className="text-muted-foreground">
                    {t("automations.requestMade")}
                  </p>
                ))}
            </Line>
          </>
        )}
        {messages && (
          <Line label={t("automations.sender")}>
            <Said>{t("automations.senderValue")}</Said>
          </Line>
        )}
        <Line label={t("automations.job")}>
          {messages ? (
            <Said>{t("automations.jobMessage")}</Said>
          ) : (
            <Textarea
              aria-label={t("automations.job")}
              value={text}
              disabled={busy}
              onChange={(event) => change({ text: event.target.value })}
              placeholder={t("automations.textHint")}
              className="min-h-24 max-w-156 px-3"
            />
          )}
        </Line>
        <Line label={t("automations.allow")}>
          {messages ? (
            <Said>{t("automations.asBot")}</Said>
          ) : (
            <Allow
              core={core}
              bot={bot}
              value={fields}
              outside={kind === "request"}
              offerEveryTool={!!row?.automation?.spec.allow.all}
              onChange={change}
            />
          )}
        </Line>
        {(failure || barrier) && (
          <p role="alert" className="px-5 py-3 text-sm text-danger">
            {failure ?? t(barrier!)}
          </p>
        )}
      </Page>
    </form>
  );
}
