import { useEnv } from "./env";
import type { Happened } from "./model";

// What happened to a task, the earliest first, each with what its maker
// said of it: why a task was handed back is read here.
export function History({ history }: { history: readonly Happened[] }) {
  const { t, when } = useEnv();
  return (
    <ul className="flex flex-col gap-2 text-sm leading-6">
      {history.map((one) => (
        <li key={one.id}>
          <p className="flex gap-2">
            <span className="min-w-0 wrap-anywhere">
              {t(`taskPages.history.${one.move}`, {
                name: one.by?.name ?? "garam",
                to: one.to?.name ?? "",
              })}
            </span>
            <time className="ml-auto shrink-0 text-xs text-muted-foreground">
              {when(one.at)}
            </time>
          </p>
          {one.note && (
            <p className="whitespace-pre-wrap text-muted-foreground wrap-anywhere">
              {one.note}
            </p>
          )}
        </li>
      ))}
    </ul>
  );
}
