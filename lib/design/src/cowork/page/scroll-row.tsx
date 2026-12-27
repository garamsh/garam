import { cn } from "../../lib/class-names";
import { ChevronLeftIcon, ChevronRightIcon } from "lucide-react";
import { type ReactNode, useEffect, useRef, useState } from "react";

import { useT } from "../env/env";

// A row wider than the page: the edge that has more beyond it fades
// and carries a button that scrolls on, so a cut column reads as more
// to see and not as the end. A row too low for the button, which would
// cover what is in it, asks for the fade alone.
export function ScrollRow({
  className,
  buttons = true,
  children,
}: {
  className?: string;
  buttons?: boolean;
  children: ReactNode;
}) {
  const { t } = useT();
  const row = useRef<HTMLDivElement>(null);
  const [more, setMore] = useState({ left: false, right: false });

  useEffect(() => {
    const el = row.current;
    if (!el) return;
    // The same answer keeps the same state: the effect runs after each
    // render, and a new object each time would render again for ever.
    const measure = () => {
      const left = el.scrollLeft > 1;
      const right = el.scrollLeft + el.clientWidth < el.scrollWidth - 1;
      setMore((was) =>
        was.left === left && was.right === right ? was : { left, right },
      );
    };
    measure();
    el.addEventListener("scroll", measure, { passive: true });
    const seen = new ResizeObserver(measure);
    seen.observe(el);
    for (const child of el.children) seen.observe(child);
    return () => {
      el.removeEventListener("scroll", measure);
      seen.disconnect();
    };
  });

  const scroll = (by: 1 | -1) =>
    row.current?.scrollBy({
      left: by * row.current.clientWidth * 0.8,
      behavior: "smooth",
    });

  return (
    <div className="relative">
      <div ref={row} className={cn("overflow-x-auto", className)}>
        {children}
      </div>
      {(["left", "right"] as const).map(
        (side) =>
          more[side] && (
            <div
              key={side}
              className={cn(
                "pointer-events-none absolute top-0 bottom-3 flex w-14 items-center",
                side === "left"
                  ? "left-0 justify-start bg-linear-to-r"
                  : "right-0 justify-end bg-linear-to-l",
                "from-background to-transparent",
              )}
            >
              {buttons && (
                <button
                  type="button"
                  onClick={() => scroll(side === "left" ? -1 : 1)}
                  aria-label={t(
                    side === "left" ? "scroll.back" : "scroll.more",
                  )}
                  title={t(side === "left" ? "scroll.back" : "scroll.more")}
                  className="pointer-events-auto flex size-8 items-center justify-center rounded-full border bg-background text-muted-foreground shadow-sm hover:text-foreground touch:size-11"
                >
                  {side === "left" ? (
                    <ChevronLeftIcon className="size-4" />
                  ) : (
                    <ChevronRightIcon className="size-4" />
                  )}
                </button>
              )}
            </div>
          ),
      )}
    </div>
  );
}
