import { type ReactNode, useId, useState } from "react";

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
  action: string;
  resource: { type: string; grn: string };
  context?: Record<string, string>;
}

export type Decision = "allow" | "deny" | "unknown";

// What one trial answers.
export type TrialOutcome =
  | {
      status: "ok";
      problems: Problem[];
      // Context keys the question left out; with any, no decision.
      needs: string[];
      now?: Decision;
      applied?: Decision;
      // For a bot a user owns, where acting for that user decides
      // something else than acting on its own, which `now` and
      // `applied` are.
      forOwner?: { now: Decision; applied: Decision };
    }
  // Past the minute's bound.
  | { status: "busy" }
  // Nothing the caller may ask about, there or not.
  | { status: "nothing" }
  | { status: "failed" };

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

interface Answered {
  key: string;
  label: string;
  now: Decision;
  applied: Decision;
}

// One permission at a time is asked of a text as it would stand, and
// answered for today and for after it is applied (ADR-0441). The rows
// of one subject and place stay, so that several can be read together.
export function Trial({
  text,
  names,
  initial,
  ask,
  extra,
}: {
  text: string;
  names: EditorNames;
  // The choices of the text, which the trial starts from.
  initial?: Choices;
  ask: (question: TrialQuestion) => Promise<TrialOutcome>;
  // Fields above the button, such as the draft picked.
  extra?: ReactNode;
}) {
  const env = useEnv();
  const { t, label } = env;
  const id = useId();
  const [subject, setSubject] = useState("");
  const [action, setAction] = useState("");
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
  const offeredByPolicy = actions.filter((one) => wanted.includes(one.name));
  const does =
    actions.find((one) => one.name === action) ??
    offeredByPolicy.find((one) =>
      targets.some(
        (to) => there.includes(to.grn) && one.resources.includes(to.type),
      ),
    ) ??
    offeredByPolicy[0] ??
    actions[0];
  const places = targets.filter((one) => does?.resources.includes(one.type));
  const where =
    places.find((one) => one.grn === resource) ??
    places.find((one) => there.includes(one.grn)) ??
    places[0];
  // A policy may name a subject a trial is not asked of, a connector.
  const unasked = (initial?.who.length ?? 0) > 0 && matching.length === 0;
  if (!who || !does || !where) {
    return names.unread?.length ? (
      <Unread names={names} />
    ) : (
      <p>{t("rules.try.noChoice")}</p>
    );
  }

  const key = (CONTEXT_KEYS as Record<string, string>)[does.name];
  const value = key
    ? (context[key] ??
      initial?.when.find((one) => one.key === key)?.value ??
      "")
    : "";
  const question: TrialQuestion = {
    subject: { type: who.type, grn: who.grn },
    action: does.name,
    resource: { type: where.type, grn: where.grn },
    ...(value.trim() === "" ? {} : { context: { [key]: value } }),
  };

  // Rows stand beside the subject, place and text they answered; the
  // message beside the whole question.
  const standing = JSON.stringify([text, who.grn, where.grn]);
  const asked = JSON.stringify([text, question]);
  const shown = rows.of === standing ? rows.rows : [];
  const run = async () => {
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
    } else if (!outcome.now || !outcome.applied) {
      words.push(
        t("rules.try.needs", {
          keys: outcome.needs.map((one) => label("key", one)).join(", "),
        }),
      );
    } else {
      const name = label("action", does.name);
      const context_ = value.trim() === "" ? "" : ` (${value.trim()})`;
      const answered: Answered[] = [
        {
          key: `${does.name}${context_}`,
          label: outcome.forOwner
            ? `${name}${context_}, ${t("rules.try.onItsOwn")}`
            : `${name}${context_}`,
          now: outcome.now,
          applied: outcome.applied,
        },
      ];
      if (outcome.forOwner) {
        answered.push({
          key: `${does.name}${context_}\nowner`,
          label: `${name}${context_}, ${t("rules.try.forOwner")}`,
          ...outcome.forOwner,
        });
      }
      setRows((was) => ({
        of: standing,
        rows: [
          ...(was.of === standing ? was.rows : []).filter(
            (row) => !answered.some((one) => one.key === row.key),
          ),
          ...answered,
        ],
      }));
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
        <Select
          label={t("rules.try.permission")}
          value={does.name}
          options={actions.map((one) => ({
            value: one.name,
            name: label("action", one.name),
            group: t(`rules.group.${actionGroup(one.name)}`),
          }))}
          onChange={setAction}
        />
        {does.name.startsWith("iam:document.") && (
          <p className="text-sm text-muted-foreground">
            {t("rules.try.documentNote")}
          </p>
        )}
        {key && (
          <div className="flex flex-col gap-1.5">
            <label
              htmlFor={`${id}-context`}
              className="text-sm text-muted-foreground"
            >
              {label("key", key)}
            </label>
            <Input
              id={`${id}-context`}
              value={value}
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
        )}
        {extra}
        <Button
          type="button"
          size="lg"
          disabled={pending || text.trim() === ""}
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
          <table className="w-full border-y text-sm">
            <caption className="pb-2 text-left font-semibold">
              {`${who.name}, ${where.name}`}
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
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </div>
  );
}
