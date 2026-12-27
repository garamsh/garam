import { useId } from "react";

import type { Secret } from "../core/hub";
import { useT } from "../i18n";

// The engines a bot can run on an account of this PC with.
export const onAccount = (engine: string) =>
  engine === "claude-code" || engine === "codex";

// The choice between this PC's account, where the engine takes one, and
// the owner's model keys. Empty is the account, or no key yet.
export function KeyChoice({
  engine,
  keys,
  value,
  disabled,
  onChange,
}: {
  engine: string;
  keys: Secret[];
  value: string;
  disabled?: boolean;
  onChange: (id: string) => void;
}) {
  const t = useT();
  const id = useId();
  return (
    <div className="flex flex-wrap items-center justify-between gap-3 text-sm">
      <label htmlFor={id} className="font-semibold">
        {t("key.label")}
      </label>
      <select
        id={id}
        value={value}
        disabled={disabled}
        onChange={(event) => onChange(event.target.value)}
        className="h-8 max-w-full rounded-md border bg-background px-2 text-sm"
      >
        {onAccount(engine) ? (
          <option value="">{t("key.account")}</option>
        ) : (
          <option value="" disabled>
            {t("key.choose")}
          </option>
        )}
        {keys.map((key) => (
          <option key={key.id} value={key.id}>
            {key.name}
          </option>
        ))}
      </select>
    </div>
  );
}
