import { useEnv } from "./env";
import type { EditorNames, NameList } from "./model";
import type { Word } from "./words";

const WORDS: Record<NameList, Word> = {
  members: "rules.people.people",
  teams: "rules.people.teams",
  bots: "rules.people.bots",
  projects: "rules.people.projects",
  installations: "rules.target.installations",
  operators: "rules.target.operators",
  clusters: "rules.unread.clusters",
  catalogue: "rules.unread.catalogue",
};

// Says which lists could not be read: what a screen offers or names from
// one is not all there is.
export function Unread({ names }: { names: EditorNames }) {
  const { t } = useEnv();
  if (!names.unread?.length) return null;
  return (
    <p role="alert" className="text-sm text-danger">
      {t("rules.unread", {
        lists: names.unread.map((list) => t(WORDS[list])).join(", "),
      })}
    </p>
  );
}
