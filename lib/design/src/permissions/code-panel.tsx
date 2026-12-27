import { CheckIcon, CopyIcon } from "lucide-react";
import { lazy, Suspense, useId, useMemo, useState } from "react";

import { Button } from "../ui/button";
import { useEnv } from "./env";
import type { Problem } from "./model";

// The editor is loaded where code is shown alone.
const CodeMirror = lazy(() => import("./code-mirror"));

const NONE: readonly Problem[] = [];

export type CheckState = "checking" | "fine" | "faulty" | "unchecked" | "idle";

// What the check found of the text.
export function CheckLine({
  state,
  problems,
}: {
  state: CheckState;
  problems: readonly Problem[];
}) {
  const { t } = useEnv();
  return (
    <p aria-live="polite" className="flex items-center gap-1.5 text-sm">
      {state === "fine" && (
        <span className="flex items-center gap-1.5 text-[color-mix(in_oklab,var(--ok)_70%,var(--foreground))] dark:text-ok">
          <CheckIcon aria-hidden className="size-4" />
          {t("rules.code.fine")}
        </span>
      )}
      {state === "faulty" && (
        <span className="text-danger">
          {t("rules.code.faults", { count: String(problems.length) })}
        </span>
      )}
      {state === "checking" && t("rules.code.checking")}
      {state === "unchecked" && t("rules.code.unchecked")}
    </p>
  );
}

// The text of a rule. With no `onChange` it takes no edit and offers the
// copy alone.
export function CodePanel({
  text,
  onChange,
  onFormat,
  problems = NONE,
  error,
}: {
  text: string;
  onChange?: (text: string) => void;
  onFormat?: () => void;
  problems?: readonly Problem[];
  // What a save was refused with.
  error?: string;
}) {
  const { t } = useEnv();
  const title = useId();
  const faults = useId();
  const [copied, setCopied] = useState(false);
  const faultLines = useMemo(
    () => problems.flatMap((one) => (one.line ? [one.line] : [])),
    [problems],
  );
  return (
    <section
      aria-labelledby={title}
      className="overflow-hidden rounded-xl border bg-card"
    >
      <div className="flex min-h-11 flex-wrap items-center gap-2 border-b py-1 pr-2.5 pl-4 text-muted-foreground">
        <h2 id={title} className="mr-auto text-sm">
          {t("rules.code")}
        </h2>
        {onFormat && (
          <Button type="button" variant="outline" onClick={onFormat}>
            {t("rules.code.format")}
          </Button>
        )}
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          aria-label={t(copied ? "rules.code.copied" : "rules.code.copy")}
          onClick={async () => {
            await navigator.clipboard.writeText(text);
            setCopied(true);
            setTimeout(() => setCopied(false), 2000);
          }}
        >
          {copied ? <CheckIcon aria-hidden /> : <CopyIcon aria-hidden />}
        </Button>
      </div>
      <Suspense fallback={<pre className="px-4 py-3 text-sm">{text}</pre>}>
        <CodeMirror
          value={text}
          onChange={onChange}
          faultLines={faultLines}
          invalid={error !== undefined || problems.length > 0}
          describedBy={problems.length > 0 || error ? faults : undefined}
          readOnly={onChange === undefined}
          label={t("rules.code.label")}
        />
      </Suspense>
      {(problems.length > 0 || error) && (
        <ul
          id={faults}
          className="flex flex-col gap-1 border-t px-4 py-2 text-sm text-danger"
        >
          {error && <li role="alert">{error}</li>}
          {problems.map((one, at) => (
            <li key={at}>
              {one.line
                ? `${t("rules.code.place", {
                    line: String(one.line),
                    column: String(one.column ?? 1),
                  })} ${one.message}`
                : one.message}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
