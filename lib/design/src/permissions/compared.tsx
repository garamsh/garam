import { cn } from "../lib/class-names";
import { lineDiff } from "../lib/line-diff";
import { CodePanel } from "./code-panel";
import { useEnv } from "./env";
import type { RuleBody, RuleVersion } from "./port";

// A version's text, which a role is said as too, to compare.
export function textOf(body: RuleBody): string {
  return body.kind === "text"
    ? body.text
    : [body.role, body.subject, body.over].join("\n");
}

// What `version` changes of `base`, or its text alone where there is
// nothing to compare it with.
export function Compared({
  version,
  base,
}: {
  version: RuleVersion;
  base?: RuleVersion;
}) {
  const { t } = useEnv();
  if (!base || base.version === version.version) {
    return version.body.kind === "text" ? (
      <CodePanel text={version.body.text} />
    ) : (
      <pre className="text-sm whitespace-pre-wrap">{textOf(version.body)}</pre>
    );
  }
  return (
    <pre
      aria-label={t("rules.view.changes")}
      className="max-h-96 overflow-auto rounded-md border p-3 text-sm whitespace-pre-wrap"
    >
      {lineDiff(textOf(base.body), textOf(version.body)).map((one, at) => (
        <div
          key={at}
          className={cn(
            one.mark === "+" && "bg-ok/10",
            one.mark === "-" && "bg-danger/10",
          )}
        >
          {one.mark !== " " && (
            <span className="sr-only">
              {t(
                one.mark === "+" ? "rules.view.added" : "rules.view.removed",
              )}{" "}
            </span>
          )}
          {one.mark} {one.line}
        </div>
      ))}
    </pre>
  );
}
