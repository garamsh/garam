import { FileTextIcon } from "lucide-react";
import { useEffect, useId, useRef, useState } from "react";

import { Button } from "../ui/button";
import { Popover, PopoverAnchor, PopoverContent } from "../ui/popover";
import { useEnv } from "./env";
import type { Unshared } from "./model";

interface Asked {
  task: string;
  pages: readonly Unshared[];
}

// What the question stands under: the line or the cell on show that is
// drawn with `data-share-at` of the task's ID.
const anchorOf = (task: string) =>
  [...document.querySelectorAll<HTMLElement>("[data-share-at]")].find(
    (at) => at.dataset.shareAt === task && !at.closest("[hidden]"),
  );

// How long a task's line is waited for before the question stands at
// `otherwise`, for a task that is not listed.
const PATIENCE = 1000;

// How long after the question opens a closing menu or window may still
// take the focus back, which the question then takes again.
const SETTLING = 500;

/**
 * Asks whether to share too the pages a task links that its assignee
 * cannot read (ADR-0475 decision 14). The task is given either way.
 * Draw `question` once, somewhere that outlives the window that gave.
 * It stands under the task's line or assignee, and a press elsewhere or
 * Escape closes it with nothing shared.
 */
export function useShare(share: (task: string, link: string) => Promise<void>) {
  const { why } = useEnv();
  const [asked, setAsked] = useState<Asked>();
  const [otherwise, setOtherwise] = useState<Element | null>(null);
  const [sending, setSending] = useState(false);
  const [failed, setFailed] = useState<string>();

  const ask = (
    task: string,
    pages: readonly Unshared[],
    fallback: Element | null = null,
  ) => {
    if (pages.length === 0) return;
    setFailed(undefined);
    setOtherwise(fallback);
    setAsked({ task, pages });
  };

  const press = async () => {
    if (!asked || sending) return;
    setSending(true);
    setFailed(undefined);
    let left = asked.pages;
    try {
      for (const page of asked.pages) {
        await share(asked.task, page.link);
        left = left.filter((one) => one !== page);
      }
      setAsked(undefined);
    } catch (error) {
      // Those shared are not asked about again.
      setAsked({ ...asked, pages: left });
      setFailed(why(error));
    } finally {
      setSending(false);
    }
  };

  const question = asked && (
    <Question
      key={asked.task}
      asked={asked}
      otherwise={otherwise}
      failed={failed}
      sending={sending}
      share={() => void press()}
      close={() => setAsked(undefined)}
    />
  );

  return { ask, question };
}

// Where the question stands, once that is drawn.
function useAnchor(task: string, otherwise: Element | null) {
  const [at, setAt] = useState<HTMLElement | undefined>(() => anchorOf(task));
  // A line comes with the read after the change, and another takes its
  // place as the reader goes between the screens.
  useEffect(() => {
    const found = () => {
      const next = anchorOf(task);
      if (next) setAt(next);
    };
    found();
    const watch = new MutationObserver(found);
    watch.observe(document.body, {
      childList: true,
      subtree: true,
      attributeFilter: ["hidden"],
    });
    const late = setTimeout(
      () =>
        setAt((was) => was ?? ((otherwise ?? document.body) as HTMLElement)),
      PATIENCE,
    );
    return () => {
      watch.disconnect();
      clearTimeout(late);
    };
  }, [task, otherwise]);
  // The line is shown as the one asked about.
  useEffect(() => {
    if (!at?.matches("[data-share-at]")) return;
    at.setAttribute("data-asked", "");
    return () => at.removeAttribute("data-asked");
  }, [at]);
  return at;
}

function Question({
  asked,
  otherwise,
  failed,
  sending,
  share,
  close,
}: {
  asked: Asked;
  otherwise: Element | null;
  failed: string | undefined;
  sending: boolean;
  share: () => void;
  close: () => void;
}) {
  const { t } = useEnv();
  const at = useAnchor(asked.task, otherwise);
  const title = useId();
  const box = useRef<HTMLDivElement>(null);
  const opened = useRef(0);
  const left = useRef(false);
  if (!at) return null;
  return (
    <Popover open onOpenChange={(open) => !open && close()}>
      <PopoverAnchor virtualRef={{ current: at }} />
      <PopoverContent
        ref={box}
        onOpenAutoFocus={() => {
          opened.current = performance.now();
        }}
        align={at.dataset.shareSide === "start" ? "start" : "end"}
        sideOffset={8}
        aria-labelledby={title}
        className="max-h-(--radix-popover-content-available-height) w-90 max-w-[calc(100vw-2rem)] overflow-y-auto rounded-xl p-4 shadow-lg"
        onPointerDownOutside={() => {
          left.current = true;
        }}
        // The keys go on from the line asked about, unless the reader
        // pressed somewhere else.
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          if (left.current) return;
          (at.matches("button") ? at : at.querySelector("button"))?.focus();
        }}
        // Only a press elsewhere or Escape dismisses it, not the focus
        // going back to where a menu or a window was.
        onFocusOutside={(event) => {
          event.preventDefault();
          if (performance.now() - opened.current < SETTLING)
            box.current?.querySelector("button")?.focus();
        }}
      >
        <h2 id={title} className="mb-2.5 text-name font-semibold">
          {t("taskPages.share.title", { name: asked.pages[0].to })}
        </h2>
        <ul>
          {asked.pages.map((page) => (
            <li key={page.link} className="flex h-9 items-center gap-2 text-sm">
              <FileTextIcon
                aria-hidden
                className="size-4 shrink-0 text-muted-foreground"
              />
              <span className="min-w-0 flex-1 truncate">{page.title}</span>
              <span className="shrink-0 text-xs text-muted-foreground">
                {t("taskPages.share.role")}
              </span>
            </li>
          ))}
        </ul>
        {failed && (
          <p role="alert" className="mt-2 text-sm text-danger">
            {failed}
          </p>
        )}
        <div className="mt-3.5 flex justify-end gap-2">
          <Button
            variant="outline"
            className="h-9 rounded-row border-input px-3.5 text-sm font-choice"
            onClick={close}
          >
            {t("taskPages.share.no")}
          </Button>
          <Button
            className="h-9 rounded-row px-3.5 text-sm font-choice"
            disabled={sending}
            aria-busy={sending}
            onClick={share}
          >
            {t("taskPages.share.yes")}
          </Button>
        </div>
      </PopoverContent>
    </Popover>
  );
}
