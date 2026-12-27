// What a rule's row says of who it is about, what they may do and over
// what.
import type { PermissionsEnv } from "./env";
import { targetLabel } from "./labels";
import type { EditorNames, Target } from "./model";
import type { Rule } from "./port";

export interface Cells {
  who: string;
  may: string;
  where: string;
  // All of it, the actions a cell only counts included.
  searched: string[];
}

const NOTHING: Cells = { who: "", may: "", where: "", searched: [] };

// More actions than this are counted after the first.
const LISTED = 2;

export function cellsOf(
  env: PermissionsEnv,
  names: EditorNames | undefined,
  { says }: Rule,
): Cells {
  const { t, label } = env;
  if (says?.kind === "code") {
    const code = t("rules.view.codeRule");
    return { ...NOTHING, who: code, searched: [code, ...(says.terms ?? [])] };
  }
  if (says?.kind === "role") {
    const { subject: who, role: may, over: where } = says;
    return { who, may, where, searched: [who, may, where] };
  }
  if (!says || !names) return NOTHING;
  const { choices } = says;

  // A kind alone is every one of it.
  const said = (part: "who" | "where", target: Target) =>
    target.entity || target.within
      ? targetLabel(env, names, part, target)
      : t("rules.every", { kind: targetLabel(env, names, part, target) });
  const place = (target: Target) => {
    const at = target.entity?.grn ?? target.within?.grn;
    return at === names.org.grn && !target.kind
      ? t("rules.whole", { name: names.org.name })
      : said("where", target);
  };
  const who = choices.who.length
    ? choices.who.map((target) => said("who", target)).join(", ")
    : t("rules.anyone");
  const where = choices.where.length
    ? choices.where.map(place).join(", ")
    : t("rules.anywhere");
  const actions = choices.actions.map((action) => label("action", action));
  const may =
    actions.length === 0
      ? t("rules.anything")
      : actions.length <= LISTED
        ? actions.join(", ")
        : t("rules.more", {
            first: actions[0],
            count: String(actions.length - 1),
          });
  return { who, may, where, searched: [who, may, where, ...actions] };
}
