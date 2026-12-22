import { useState } from "react";

import { useT } from "../env/env";

// How many stand in sight; the rest are behind one line.
const SHOWN = 4;

const ROW =
  "h-8 w-full rounded px-1.5 text-left text-sm text-muted-foreground hover:bg-muted hover:text-foreground touch:h-11";

// An empty page's starting points, in the body where the writing would
// go; the first character typed takes them away.
export function Templates({
  templates,
  apply,
  failed,
}: {
  templates: { id: string; name: string }[];
  apply: (id: string) => void;
  // Why the last one picked was not applied.
  failed?: string;
}) {
  const { t } = useT();
  const [all, setAll] = useState(false);
  if (!templates.length) return null;
  return (
    <div className="mt-6 animate-in duration-150 fade-in-0">
      <p className="mb-1 text-sm text-muted-foreground">{t("fromTemplate")}</p>
      {failed && (
        <p role="alert" className="mb-1 text-xs text-danger">
          {t("templateFailed", { why: failed })}
        </p>
      )}
      <ul className="-ml-1.5 flex flex-col">
        {(all ? templates : templates.slice(0, SHOWN)).map((tpl) => (
          <li key={tpl.id}>
            <button type="button" onClick={() => apply(tpl.id)} className={ROW}>
              {tpl.name}
            </button>
          </li>
        ))}
        {!all && templates.length > SHOWN && (
          <li>
            <button type="button" onClick={() => setAll(true)} className={ROW}>
              {t("more")}
            </button>
          </li>
        )}
      </ul>
    </div>
  );
}
