import { X } from "lucide-react";
import { type ReactNode, useId, useState } from "react";

import { Badge } from "../ui/badge";
import { Button } from "../ui/button";
import { Input } from "../ui/input";
import { useEnv } from "./env";
import { Unread } from "./unread";
import {
  CONTEXT_KEYS,
  actionGroup,
  orderActions,
  THROUGH_A_BOT,
  type Choices,
  type EditorNames,
  type Problem,
} from "./model";
import type { Word } from "./words";

export interface TrialQuestion {
  subject: { type: string; grn: string };
  // One to MOST catalogue names, all on the one resource.
  actions: string[];
  resource: { type: string; grn: string };
  context?: Record<string, string>;
}

export type Decision = "allow" | "deny" | "unknown";

// What one permission of a question is answered.
export interface TrialAnswer {
  action: string;
  // Context keys the question left out; with any, no decision.
  needs: string[];
  now?: Decision;
  applied?: Decision;
  // For a bot a user owns, where acting for that user decides something
  // else than acting on its own, which `now` and `applied` are.
  forOwner?: { now: Decision; applied: Decision };
  // The rules `now` rests on, none for a denial no rule made. Absent
  // where the caller may not be told them.
  rules?: { id: string; name: string }[];
}

// What one trial answers.
export type TrialOutcome =
  | { status: "ok"; problems: Problem[]; results: TrialAnswer[] }
  // Past the minute's bound.
  | { status: "busy" }
  // Nothing the caller may ask about, there or not.
  | { status: "nothing" }
  | { status: "failed" };

// The most permissions one question asks.
const MOST = 20;

interface Choice {
  type: string;
  grn: string;
  name: string;
  group: Word;
}

function choices(
  type: string,
  group: Word,
  all: EditorNames["members"],
): Choice[] {
  return all.map(({ grn, name }) => ({ type, group, grn, name }));
}

function Select({
  label,
  value,
  options,
  onChange,
}: {
  label: string;
  value: string;
  options: readonly { value: string; name: string; group?: string }[];
  onChange: (value: string) => void;
}) {
  const id = useId();
  const groups = [...new Set(options.map((option) => option.group))];
  const items = (group?: string) =>
    options
      .filter((option) => option.group === group)
      .map((option) => (
        <option key={option.value} value={option.value}>
          {option.name}
        </option>
      ));
  return (
    <div className="flex flex-col gap-1.5">
      <label htmlFor={id} className="text-sm text-muted-foreground">
        {label}
      </label>
      <select
        id={id}
        value={value}
        onChange={(event) => onChange(event.target.value)}
        className="h-10 w-full min-w-0 rounded-md border bg-background px-2"
      >
        {groups.map((group) =>
          group === undefined ? (
            items(group)
          ) : (
            <optgroup key={group} label={group}>
              {items(group)}
            </optgroup>
          ),
        )}
      </select>
    </div>
  );
}

function DecisionMark({ decision }: { decision: Decision }) {
  const { t } = useEnv();
  return (
    <span
      className={
        decision === "allow"
          ? "font-medium text-[color-mix(in_oklab,var(--ok)_70%,var(--foreground))] dark:text-ok"
          : decision === "deny"
            ? "font-medium text-danger"
            : "text-muted-foreground"
      }
    >
      {t(decision === "deny" ? "rules.block" : `rules.try.${decision}`)}
    </span>
  );
}

function Permissions({
  chosen,
  offered,
  onChange,
}: {
  chosen: readonly string[];
  offered: readonly string[];
  onChange: (actions: string[]) => void;
}) {
  const { t, label } = useEnv();
  const id = useId();
  const rest = offered.filter((name) => !chosen.includes(name));
  const groups = [...new Set(rest.map((name) => actionGroup(name)))];
  return (
    <div role="group" aria-labelledby={id} className="flex flex-col gap-1.5">
      <span id={id} className="text-sm text-muted-foreground">
        {t("rules.try.permission")}
      </span>
      <div className="flex flex-wrap gap-2">
        {chosen.map((name) => (
          <span
            key={name}
            className="flex h-9 items-center gap-1 rounded-md bg-muted pr-1 pl-3 text-sm"
          >
            {label("action", name)}
            <button
              type="button"
              aria-label={t("rules.try.remove", {
                name: label("action", name),
              })}
              onClick={() => onChange(chosen.filter((one) => one !== name))}
              className="flex size-7 cursor-pointer items-center justify-center rounded-sm text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
            >
              <X aria-hidden className="size-4" />
            </button>
          </span>
        ))}
        {rest.length > 0 && chosen.length < MOST && (
          <select
            aria-label={t("rules.try.add")}
            value=""
            onChange={(event) => onChange([...chosen, event.target.value])}
            className="h-9 w-24 appearance-none rounded-md border bg-background px-3 text-sm text-muted-foreground"
          >
            <option value="" disabled>
              {`+ ${t("rules.try.add")}`}
            </option>
            {groups.map((group) => (
              <optgroup key={group} label={t(`rules.group.${group}`)}>
                {rest
                  .filter((name) => actionGroup(name) === group)
                  .map((name) => (
                    <option key={name} value={name}>
                      {label("action", name)}
                    </option>
                  ))}
              </optgroup>
            ))}
          </select>
        )}
      </div>
    </div>
  );
}

interface Answered {
  key: string;
  label: string;
  now: Decision;
  applied: Decision;
  rules?: TrialAnswer["rules"];
}

// The rule a row's answer rests on. Where the draft changes the answer it
// is the draft that did.
function Because({
  row,
  draft,
  open,
}: {
  row: Answered;
  draft?: string;
  open?: (rule: string) => void;
}) {
  const { t } = useEnv();
  if (draft !== undefined && row.now !== row.applied) {
    return (
      <span className="flex items-center gap-2">
        {draft}
        <Badge variant="outline">{t("rules.draft")}</Badge>
      </span>
    );
  }
  if (!row.rules) return null;
  if (row.rules.length === 0) {
    return row.now === "deny" ? (
      <span className="text-muted-foreground">{t("rules.try.noRule")}</span>
    ) : null;
  }
  return (
    <span className="flex flex-wrap gap-x-3 gap-y-1">
      {row.rules.map((rule) =>
        open ? (
          <button
            key={rule.id}
            type="button"
            onClick={() => open(rule.id)}
            className="min-h-6 cursor-pointer text-left underline underline-offset-4"
          >
            {rule.name}
          </button>
        ) : (
          <span key={rule.id}>{rule.name}</span>
        ),
      )}
    </span>
  );
}

// Several permissions are asked at once of a text as it would stand, and
// each answered for today and for after it is applied (ADR-0441).
export function Trial({
  text,
  names,
  initial,
  ask,
  extra,
  draft,
  open,
}: {
  text: string;
  names: EditorNames;
  // The choices of the text, which the trial starts from.
  initial?: Choices;
  ask: (question: TrialQuestion) => Promise<TrialOutcome>;
  // Fields above the button, such as the draft picked.
  extra?: ReactNode;
  // What the rule the text would put in use is called, where it is kept.
  draft?: string;
  // Opens a rule an answer rests on; absent where the app cannot.
  open?: (rule: string) => void;
}) {
  const env = useEnv();
  const { t, label } = env;
  const id = useId();
  const [subject, setSubject] = useState("");
  // Null until the person picks, so that the policy's own choice stands.
  const [picked, setPicked] = useState<string[] | null>(null);
  const [resource, setResource] = useState("");
  const [context, setContext] = useState<Record<string, string>>({});
  const [rows, setRows] = useState<{ of: string; rows: Answered[] }>({
    of: "",
    rows: [],
  });
  const [said, setSaid] = useState<{ of: string; words: string[] }>();
  const [pending, setPending] = useState(false);

  const targets: Choice[] = [
    ...choices("Iam::Org", "rules.target.org", [names.org]),
    ...choices("Iam::Team", "rules.people.teams", names.teams),
    ...choices("Iam::Project", "rules.people.projects", names.projects),
    ...choices("Iam::Bot", "rules.people.bots", names.bots),
    ...choices(
      "Iam::Installation",
      "rules.target.installations",
      names.installations,
    ),
    ...choices("Iam::Operator", "rules.target.operators", names.operators),
  ];
  const offered = new Set(targets.map((one) => one.type));
  const askable = (type: string) =>
    names.catalogue.filter(
      (one) =>
        one.principals.includes(type) &&
        !(type === "Iam::User" && THROUGH_A_BOT.includes(one.name)) &&
        one.resources.some((to) => offered.has(to)),
    );
  const subjects = [
    ...choices("Iam::User", "rules.people.people", names.members),
    ...choices("Iam::Bot", "rules.people.bots", names.bots),
  ].filter((one) => askable(one.type).length > 0);

  // The trial starts from what the policy says: who it names, or a
  // kind it names, then what that one may do, and where.
  const named = (initial?.who ?? []).map((target) => target.entity?.grn);
  const kinds = (initial?.who ?? []).map((target) => target.kind);
  const exact = subjects.filter((one) => named.includes(one.grn));
  const matching =
    exact.length > 0
      ? exact
      : subjects.filter((one) => kinds.includes(one.type));
  const wanted = initial?.actions ?? [];
  const first =
    (matching.length > 0 ? matching : subjects).find((one) =>
      askable(one.type).some((may) => wanted.includes(may.name)),
    ) ??
    matching[0] ??
    subjects[0];
  const who = subjects.find((one) => one.grn === subject) ?? first;
  const may = who ? askable(who.type) : [];
  const actions = orderActions(may.map((one) => one.name)).flatMap((name) =>
    may.filter((one) => one.name === name),
  );
  const there = (initial?.where ?? []).map(
    (target) => target.entity?.grn ?? target.within?.grn,
  );
  const wantedHere = actions.filter((one) => wanted.includes(one.name));
  const places = targets.filter((one) =>
    actions.some((action) => action.resources.includes(one.type)),
  );
  const where =
    places.find((one) => one.grn === resource) ??
    places.find((one) => there.includes(one.grn)) ??
    places.find((one) =>
      wantedHere.some((action) => action.resources.includes(one.type)),
    ) ??
    places[0];
  const offeredHere = actions.filter((one) =>
    where ? one.resources.includes(where.type) : false,
  );
  const offeredNames = offeredHere.map((one) => one.name);
  const fromPolicy = offeredNames.filter((name) => wanted.includes(name));
  const kept = picked?.filter((name) => offeredNames.includes(name));
  // A place none of the picked ones can be done on starts over.
  const chosen = (
    !kept || (kept.length === 0 && picked!.length > 0)
      ? fromPolicy.length > 0
        ? fromPolicy
        : offeredNames.slice(0, 1)
      : kept
  ).slice(0, MOST);
  // A policy may name a subject a trial is not asked of, a connector.
  const unasked = (initial?.who.length ?? 0) > 0 && matching.length === 0;
  if (!who || !where) {
    return names.unread?.length ? (
      <Unread names={names} />
    ) : (
      <p>{t("rules.try.noChoice")}</p>
    );
  }

  const contextKey = (action: string) =>
    (CONTEXT_KEYS as Record<string, string>)[action];
  const keys = [...new Set(chosen.map(contextKey).filter(Boolean))];
  const valueOf = (key: string) =>
    context[key] ?? initial?.when.find((one) => one.key === key)?.value ?? "";
  const given = keys
    .filter((key) => valueOf(key).trim() !== "")
    .map((key) => [key, valueOf(key)] as const);
  const question: TrialQuestion = {
    subject: { type: who.type, grn: who.grn },
    actions: chosen,
    resource: { type: where.type, grn: where.grn },
    ...(given.length === 0 ? {} : { context: Object.fromEntries(given) }),
  };

  // The table stands beside the subject, place and text it answered; the
  // message beside the whole question.
  const standing = JSON.stringify([text, who.grn, where.grn]);
  const asked = JSON.stringify([text, question]);
  const shown = rows.of === standing ? rows.rows : [];
  const rowsOf = (answer: TrialAnswer): Answered[] => {
    const { action, now, applied, forOwner } = answer;
    if (!now || !applied) return [];
    const key = contextKey(action);
    const value = key ? valueOf(key).trim() : "";
    const name = `${label("action", action)}${value && ` (${value})`}`;
    const own = {
      key: action,
      label: forOwner ? `${name}, ${t("rules.try.onItsOwn")}` : name,
      now,
      applied,
      rules: answer.rules,
    };
    if (!forOwner) return [own];
    return [
      own,
      {
        key: `${action}\nowner`,
        label: `${name}, ${t("rules.try.forOwner")}`,
        ...forOwner,
      },
    ];
  };
  const explained =
    shown.some((row) => row.rules) ||
    (draft !== undefined && shown.some((row) => row.now !== row.applied));
  // A permission a bot's owner is answered too has two rows.
  const permissions = new Set(shown.map((row) => row.key.split("\n")[0])).size;
  const run = async () => {
    if (chosen.length === 0) return;
    setPending(true);
    const outcome = await ask(question).catch((): TrialOutcome => ({
      status: "failed",
    }));
    setPending(false);
    const words: string[] = [];
    if (outcome.status !== "ok") {
      words.push(t(`rules.try.${outcome.status}`));
    } else if (outcome.problems.length > 0) {
      words.push(t("rules.try.problems"));
      words.push(...outcome.problems.map((problem) => problem.message));
    } else {
      const needs = [...new Set(outcome.results.flatMap((one) => one.needs))];
      if (needs.length > 0) {
        words.push(
          t("rules.try.needs", {
            keys: needs.map((one) => label("key", one)).join(", "),
          }),
        );
      }
      const answered = outcome.results.flatMap(rowsOf);
      setRows({ of: standing, rows: answered });
      if (answered.some((row) => [row.now, row.applied].includes("unknown"))) {
        words.push(t("rules.try.unknownNote"));
      }
    }
    setSaid({ of: asked, words });
  };
  const pick = (all: readonly Choice[]) =>
    all.map((one) => ({
      value: one.grn,
      name: one.name,
      group: t(one.group),
    }));

  return (
    <div className="flex flex-col gap-6 md:flex-row md:items-start">
      <div className="flex flex-col gap-4 rounded-xl border bg-card p-5 md:w-80 md:shrink-0">
        <Unread names={names} />
        {unasked && (
          <p className="text-sm text-muted-foreground">
            {t("rules.try.otherSubject")}
          </p>
        )}
        <Select
          label={t("rules.who")}
          value={who.grn}
          options={pick(subjects)}
          onChange={setSubject}
        />
        <Select
          label={t("rules.where")}
          value={where.grn}
          options={pick(places)}
          onChange={setResource}
        />
        <Permissions
          chosen={chosen}
          offered={offeredNames}
          onChange={setPicked}
        />
        {chosen.some((name) => name.startsWith("iam:document.")) && (
          <p className="text-sm text-muted-foreground">
            {t("rules.try.documentNote")}
          </p>
        )}
        {keys.map((key) => (
          <div key={key} className="flex flex-col gap-1.5">
            <label
              htmlFor={`${id}-${key}`}
              className="text-sm text-muted-foreground"
            >
              {label("key", key)}
            </label>
            <Input
              id={`${id}-${key}`}
              value={valueOf(key)}
              onChange={(event) =>
                setContext({ ...context, [key]: event.target.value })
              }
              onKeyDown={(event) => {
                if (event.key !== "Enter") return;
                event.preventDefault();
                void run();
              }}
            />
          </div>
        ))}
        {extra}
        <Button
          type="button"
          size="lg"
          disabled={pending || chosen.length === 0 || text.trim() === ""}
          onClick={run}
        >
          {pending ? t("rules.try.asking") : t("rules.try.ask")}
        </Button>
        <p className="text-xs text-muted-foreground">{t("rules.try.note")}</p>
      </div>
      <div aria-live="polite" className="flex min-w-0 flex-1 flex-col gap-3">
        {said?.of === asked &&
          said.words.map((word, at) => <p key={at}>{word}</p>)}
        {shown.length > 0 && (
          <div className="overflow-x-auto">
            <table className="w-full border-y text-sm">
              <caption className="pb-2 text-left font-semibold">
                {`${who.name}, ${where.name}`}
                <span className="ml-2 font-normal text-muted-foreground">
                  {t("rules.try.count", { count: String(permissions) })}
                </span>
              </caption>
              <thead className="bg-muted/40 text-muted-foreground">
                <tr className="h-10 border-b">
                  <th className="px-3 text-left font-normal">
                    {t("rules.try.permission")}
                  </th>
                  <th className="px-3 text-left font-normal">
                    {t("rules.try.now")}
                  </th>
                  <th className="px-3 text-left font-normal">
                    {t("rules.try.applied")}
                  </th>
                  {explained && (
                    <th className="px-3 text-left font-normal">
                      {t("rules.try.rules")}
                    </th>
                  )}
                </tr>
              </thead>
              <tbody>
                {shown.map((row) => (
                  <tr
                    key={row.key}
                    className={
                      row.now === row.applied
                        ? "h-10 border-b last:border-b-0"
                        : "h-10 border-b bg-primary/5 last:border-b-0"
                    }
                  >
                    <td className="px-3">{row.label}</td>
                    <td className="px-3">
                      <DecisionMark decision={row.now} />
                    </td>
                    <td className="px-3">
                      <DecisionMark decision={row.applied} />
                    </td>
                    {explained && (
                      <td className="px-3">
                        <Because row={row} draft={draft} open={open} />
                      </td>
                    )}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </div>
  );
}
