import { Bar, Rows } from "@garam/design/components/rows-loading";

import { useT } from "../i18n";

// Rows shaped like a list's, shown until the list is read.
export function RowsLoading(props: { rows?: number; avatar?: boolean }) {
  const t = useT();
  return <Rows label={t("shell.reading")} {...props} />;
}

// Lines shaped like a conversation's, one side and the other, shown
// until it is read.
export function MessagesLoading() {
  const t = useT();
  return (
    <div role="status" aria-busy className="flex flex-col gap-5">
      <span className="sr-only">{t("shell.reading")}</span>
      <div className="flex items-start gap-3">
        <Bar className="size-8 shrink-0 rounded-full" />
        <div className="flex flex-1 flex-col gap-2 pt-1">
          <Bar className="h-3 w-2/3" />
          <Bar className="h-3 w-1/2" />
        </div>
      </div>
      <Bar className="ml-auto h-9 w-2/5 rounded-2xl" />
      <div className="flex items-start gap-3">
        <Bar className="size-8 shrink-0 rounded-full" />
        <Bar className="mt-1 h-3 w-3/5" />
      </div>
    </div>
  );
}
