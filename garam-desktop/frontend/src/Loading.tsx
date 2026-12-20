import { Skeleton } from "@garam/design/ui/skeleton";

import { useT } from "./i18n";

// Bars of falling length, so a column of them reads as text.
const WIDTHS = ["w-3/4", "w-1/2", "w-2/3", "w-2/5"];

// Rows shaped like a list's, shown until the list is read, so the
// answer takes their place without the column jumping or flashing an
// empty line first.
export function RowsLoading({
  rows = 3,
  avatar = true,
}: {
  rows?: number;
  avatar?: boolean;
}) {
  const t = useT();
  return (
    <div role="status" aria-busy className="flex flex-col gap-0.5">
      <span className="sr-only">{t("shell.reading")}</span>
      {Array.from({ length: rows }, (_, row) => (
        <div
          // biome-ignore lint/suspicious/noArrayIndexKey: the rows are alike and never move
          key={row}
          className="flex min-h-8 items-center gap-2.5 px-2 py-1"
        >
          {avatar && <Skeleton className="size-6 shrink-0 rounded-full" />}
          <Skeleton className={`h-3 ${WIDTHS[row % WIDTHS.length]}`} />
        </div>
      ))}
    </div>
  );
}

// Lines shaped like a conversation's, one side and the other, shown
// until it is read.
export function MessagesLoading() {
  const t = useT();
  return (
    <div role="status" aria-busy className="flex flex-col gap-5">
      <span className="sr-only">{t("shell.reading")}</span>
      <div className="flex items-start gap-3">
        <Skeleton className="size-8 shrink-0 rounded-full" />
        <div className="flex flex-1 flex-col gap-2 pt-1">
          <Skeleton className="h-3 w-2/3" />
          <Skeleton className="h-3 w-1/2" />
        </div>
      </div>
      <Skeleton className="ml-auto h-9 w-2/5 rounded-2xl" />
      <div className="flex items-start gap-3">
        <Skeleton className="size-8 shrink-0 rounded-full" />
        <Skeleton className="mt-1 h-3 w-3/5" />
      </div>
    </div>
  );
}
