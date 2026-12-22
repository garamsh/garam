import { useT } from "../env/env";

// An empty page's starting points, in the body where the writing would
// go; the first character typed takes them away.
export function Templates({
  templates,
  apply,
}: {
  // Absent where the app keeps no templates.
  templates?: { id: string; name: string }[];
  apply: (id: string) => void;
}) {
  const { t } = useT();
  if (!templates?.length) return null;
  return (
    <div className="mt-6 animate-in duration-150 fade-in-0">
      <p className="mb-1 text-sm text-muted-foreground">{t("fromTemplate")}</p>
      <ul className="-ml-1.5 flex flex-col">
        {templates.slice(0, 4).map((tpl) => (
          <li key={tpl.id}>
            <button
              type="button"
              onClick={() => apply(tpl.id)}
              className="h-8 w-full rounded px-1.5 text-left text-sm text-muted-foreground hover:bg-muted hover:text-foreground touch:h-11"
            >
              {tpl.name}
            </button>
          </li>
        ))}
      </ul>
    </div>
  );
}
