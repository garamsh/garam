// The names the choices are said in.
import type { PermissionsEnv } from "./env";
import type { EditorNames, Target } from "./model";

function nameOf(names: EditorNames, grn: string): string {
  if (grn === names.org.grn) return names.org.name;
  const all = [
    ...names.members,
    ...names.teams,
    ...names.bots,
    ...names.projects,
    ...names.installations,
    ...names.operators,
    ...names.clusters,
    ...(names.documents ?? []),
  ];
  // A thing no list names is said by its identifier, shortened, never
  // left out.
  return all.find((one) => one.grn === grn)?.name ?? shortId(grn);
}

const LONGEST_ID = 24;

// The last part of an identifier, which typed text may malform.
function shortId(grn: string): string {
  const id = grn.slice(grn.lastIndexOf("/") + 1);
  return id.length <= LONGEST_ID ? id : `${id.slice(0, LONGEST_ID - 1)}…`;
}

// One item of who or of where, as its chip says it.
export function targetLabel(
  env: PermissionsEnv,
  names: EditorNames,
  part: "who" | "where",
  target: Target,
): string {
  if (target.entity) return nameOf(names, target.entity.grn);
  if (!target.within) return env.label("kind", target.kind ?? "");
  const name = nameOf(names, target.within.grn);
  if (!target.kind) {
    return env.t(part === "who" ? "rules.membersOf" : "rules.allIn", { name });
  }
  return env.t("rules.kindIn", {
    name,
    kind:
      target.within.type === "Iam::OrgMembers" && target.kind === "Iam::User"
        ? env.t("rules.memberKind")
        : env.label("kind", target.kind),
  });
}
