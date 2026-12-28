import { FileTextIcon, LockIcon } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { Bar } from "../components/rows-loading";
import { Button } from "../ui/button";
import { useEnv } from "./env";
import type { InboxRow, LinkPreview } from "./model";
import type { InboxPort } from "./port";

type Read = { links: readonly LinkPreview[] } | { failed: unknown } | undefined;

const line = "flex h-10 w-full items-center gap-2 border-t text-left text-sm";

// The pages a row's task or card links, read as they are shown. Those
// the reader may not see are said once, together.
export function Documents({ row, port }: { row: InboxRow; port: InboxPort }) {
  const { t, why, openLink } = useEnv();
  const [read, setRead] = useState<Read>(undefined);
  const [tries, setTries] = useState(0);
  // A row read again is a new object with the same links.
  const latest = useRef(row);
  useEffect(() => {
    latest.current = row;
  });
  useEffect(() => {
    let gone = false;
    port.documents(latest.current).then(
      (links) => !gone && setRead({ links }),
      (failed) => !gone && setRead({ failed }),
    );
    return () => {
      gone = true;
    };
  }, [port, row.id, row.link, tries]);
  if (!read)
    return (
      <div role="status" aria-busy className="mt-6">
        <span className="sr-only">{t("arrivals.doc.loading")}</span>
        <Bar className="h-4 w-2/5" />
      </div>
    );
  if ("failed" in read)
    return (
      <div role="alert" className="mt-6 flex items-center gap-2 text-sm">
        <span className="text-muted-foreground">{why(read.failed)}</span>
        <Button
          variant="ghost"
          size="sm"
          onClick={() => {
            setRead(undefined);
            setTries((n) => n + 1);
          }}
        >
          {t("arrivals.retry")}
        </Button>
      </div>
    );
  if (read.links.length === 0) return null;
  const hidden = read.links.filter((one) => one.state === "hidden").length;
  return (
    <ul className="mt-6 flex flex-col border-b">
      {read.links
        .filter((one) => one.state !== "hidden")
        .map((one) => (
          <li key={one.link}>
            <button
              type="button"
              className={`${line} outline-none hover:bg-muted/60 focus-visible:ring-3 focus-visible:ring-ring/50`}
              onClick={() => openLink(one.link)}
            >
              <FileTextIcon
                aria-hidden
                className="size-4 shrink-0 text-muted-foreground"
              />
              <span className="truncate">{one.title ?? one.link}</span>
            </button>
          </li>
        ))}
      {hidden > 0 && (
        <li className={`${line} text-muted-foreground`}>
          <LockIcon aria-hidden className="size-4 shrink-0" />
          {hidden > 1
            ? t("arrivals.doc.hiddenMany", { n: String(hidden) })
            : t("arrivals.doc.hidden")}
        </li>
      )}
    </ul>
  );
}
