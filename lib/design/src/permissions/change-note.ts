// What a version changed of the one before, in a few words, where the
// choices of both are known to say it.
import type { PermissionsEnv } from "./env";
import { targetLabel } from "./labels";
import { type EditorNames, orderActions, type Target } from "./model";
import type { RuleVersion } from "./port";

// More than this many are counted, not named.
const MOST_NAMED = 2;

export function changeNote(
  env: PermissionsEnv,
  names: EditorNames,
  version: RuleVersion,
  before?: RuleVersion,
): string {
  const { t, label } = env;
  if (!before) return t("rules.view.note.first");
  const was = before.body;
  const is = version.body;
  if (was.kind !== "text" || is.kind !== "text") return "";
  if (was.text === is.text) return "";
  const text = t("rules.view.note.text");
  const old = was.choices;
  const now = is.choices;
  if (!old || !now) return text;
  // No action named is every one of them, which is no list to compare.
  if ((old.actions.length === 0) !== (now.actions.length === 0)) return text;

  const only = <T>(of: readonly T[], not: readonly T[]) => {
    const held = new Set(not.map((one) => JSON.stringify(one)));
    return of.filter((one) => !held.has(JSON.stringify(one)));
  };
  const said = (
    word: "rules.view.note.added" | "rules.view.note.removed",
    all: readonly string[],
  ) => {
    if (all.length === 0) return [];
    const what =
      all.length <= MOST_NAMED
        ? all.join(", ")
        : t("rules.view.note.more", {
            what: all.slice(0, MOST_NAMED).join(", "),
            count: String(all.length - MOST_NAMED),
          });
    return [t(word, { what })];
  };
  const part = (name: "who" | "where", from: Target[], to: Target[]) => [
    ...said(
      "rules.view.note.added",
      only(to, from).map((one) => targetLabel(env, names, name, one)),
    ),
    ...said(
      "rules.view.note.removed",
      only(from, to).map((one) => targetLabel(env, names, name, one)),
    ),
  ];
  const actions = (all: string[]) =>
    orderActions(all).map((action) => label("action", action));
  const notes = [
    ...said("rules.view.note.added", actions(only(now.actions, old.actions))),
    ...said("rules.view.note.removed", actions(only(old.actions, now.actions))),
    ...part("who", old.who, now.who),
    ...part("where", old.where, now.where),
    ...(JSON.stringify(old.when) === JSON.stringify(now.when)
      ? []
      : [t("rules.view.note.condition")]),
  ];
  return notes.length > 0 ? notes.join(", ") : text;
}
