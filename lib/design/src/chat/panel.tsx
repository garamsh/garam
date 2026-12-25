import {
  ChevronLeftIcon,
  ChevronRightIcon,
  FileTextIcon,
  PanelRightIcon,
  PaperclipIcon,
  XIcon,
} from "lucide-react";
import {
  type ComponentProps,
  createContext,
  type CSSProperties,
  type ReactNode,
  type Ref,
  useContext,
  useRef,
} from "react";

import { useKeptWidth } from "../hooks/use-kept-width";
import { cn } from "../lib/utils";
import { Button } from "../ui/button";
import type { Made } from "./made";

export const PANEL_WIDTH = 400;
const MIN_WIDTH = 320;
const MAX_WIDTH = 800;
// How far an arrow key moves the edge.
const STEP = 16;
const WIDTH_KEY = "garam-chat-panel-width";

const clamp = (width: number) =>
  Math.min(MAX_WIDTH, Math.max(MIN_WIDTH, Math.round(width)));

// The width the panel stands at, and the way to keep another.
export function usePanelWidth(): [number, (width: number) => void] {
  const [width, keep] = useKeptWidth(WIDTH_KEY, PANEL_WIDTH);
  return [clamp(width), keep];
}

/**
 * The panel at the right of a chat: as wide as the person last dragged
 * it, whatever it shows, over the chat where the window is too narrow
 * for both, and the whole screen on a phone.
 */
export function PanelFrame({
  resizeLabel,
  className,
  style,
  children,
  ...aside
}: ComponentProps<"aside"> & { resizeLabel: string; ref?: Ref<HTMLElement> }) {
  const [shown, keep] = usePanelWidth();
  // Where the drag began: the pointer and the width then.
  const from = useRef<{ x: number; width: number }>(null);
  const end = () => {
    from.current = null;
  };
  return (
    <aside
      {...aside}
      style={{ ...style, "--panel-width": `${shown}px` } as CSSProperties}
      className={cn(
        "relative flex w-(--panel-width) shrink-0 flex-col border-l bg-background outline-none",
        "max-lg:absolute max-lg:inset-y-0 max-lg:right-0 max-lg:z-30 max-lg:max-w-full max-lg:shadow-lg",
        "max-md:fixed max-md:inset-0 max-md:w-full max-md:border-l-0",
        className,
      )}
    >
      <div
        role="separator"
        aria-orientation="vertical"
        aria-label={resizeLabel}
        aria-valuemin={MIN_WIDTH}
        aria-valuemax={MAX_WIDTH}
        aria-valuenow={shown}
        tabIndex={0}
        className="absolute inset-y-0 -left-1 z-10 w-2 cursor-col-resize touch-none outline-none after:absolute after:inset-y-0 after:left-[3px] after:w-0.5 hover:after:bg-ring focus-visible:after:bg-ring active:after:bg-ring max-md:hidden"
        onPointerDown={(event) => {
          if (event.button !== 0) return;
          event.preventDefault();
          event.currentTarget.setPointerCapture?.(event.pointerId);
          from.current = { x: event.clientX, width: shown };
        }}
        onPointerMove={(event) => {
          const at = from.current;
          if (at) keep(clamp(at.width + at.x - event.clientX));
        }}
        onPointerUp={end}
        onPointerCancel={end}
        onKeyDown={(event) => {
          const by =
            event.key === "ArrowLeft"
              ? STEP
              : event.key === "ArrowRight"
                ? -STEP
                : 0;
          if (!by) return;
          event.preventDefault();
          keep(clamp(shown + by));
        }}
      />
      {children}
    </aside>
  );
}

// Where a view opened from the panel goes back to; none for the first.
export const PanelBack = createContext<
  { label: string; back: () => void } | undefined
>(undefined);

/**
 * The head of a panel's view: the way back where the view was opened
 * from another, its title, what can be done with it and the way out. A
 * phone, whose panel is the whole screen, has the one arrow that goes
 * back or out.
 */
export function PanelHead({
  title,
  action,
  close,
  closeLabel,
}: {
  title: ReactNode;
  action?: ReactNode;
  close: () => void;
  closeLabel: string;
}) {
  const from = useContext(PanelBack);
  return (
    <div className="flex h-18 shrink-0 items-center gap-1.5 border-b pr-3.5 pl-5 text-[0.9375rem] font-semibold max-md:h-13 max-md:pr-1.5 max-md:pl-1 max-md:text-base">
      {from && (
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          aria-label={from.label}
          title={from.label}
          onClick={from.back}
          className="-ml-2 text-muted-foreground max-md:ml-0 max-md:size-11"
        >
          <ChevronLeftIcon aria-hidden className="size-4 max-md:size-5" />
        </Button>
      )}
      <h2 className={cn("min-w-0 flex-1 truncate", !from && "max-md:order-2")}>
        {title}
      </h2>
      {action}
      <Button
        type="button"
        variant="ghost"
        size="icon-sm"
        aria-label={closeLabel}
        title={closeLabel}
        onClick={close}
        // With nothing to go back to, a phone draws the way out as the
        // arrow before the title.
        className={cn(
          "text-muted-foreground",
          from ? "max-md:hidden" : "max-md:order-1 max-md:size-11",
        )}
      >
        <XIcon aria-hidden className={cn(!from && "max-md:hidden")} />
        {!from && <ChevronLeftIcon aria-hidden className="size-5 md:hidden" />}
      </Button>
    </div>
  );
}

// The button of a chat's head that opens the panel and closes it.
export function PanelToggle({
  label,
  open,
  className,
  ...props
}: ComponentProps<typeof Button> & { label: string; open: boolean }) {
  return (
    <Button
      type="button"
      variant="ghost"
      size="icon-sm"
      aria-label={label}
      title={label}
      aria-expanded={open}
      className={cn(
        "size-8 text-muted-foreground aria-expanded:bg-muted aria-expanded:text-foreground max-md:size-11",
        className,
      )}
      {...props}
    >
      <PanelRightIcon aria-hidden className="size-4.5" />
    </Button>
  );
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section aria-label={title} className="flex flex-col not-first:mt-6.5">
      <h3 className="mx-2 mb-1.5 text-[0.8125rem] font-medium text-muted-foreground">
        {title}
      </h3>
      {children}
    </section>
  );
}

const row =
  "flex min-h-10 w-full min-w-0 items-center gap-2.5 rounded-lg px-2 text-left text-sm max-md:min-h-12";
const pressed =
  "outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50";

/**
 * What the panel says of the open chat: what its bot made in it, which
 * a page opens from, and the way to the bot's settings. A part with
 * nothing to say is not drawn.
 */
export function ChatOverview({
  labels,
  made,
  time,
  openPage,
  bot,
}: {
  labels: { made: string; bot: string; settings: string };
  made: readonly Made[];
  // A time as the screen says one.
  time: (at: string) => string;
  // Opens a page in the panel; absent, pages are only named.
  openPage?: (page: { id: string; name: string }) => void;
  bot?: { face: ReactNode; open: () => void };
}) {
  return (
    <div className="min-h-0 flex-1 overflow-y-auto px-3 py-5 max-md:px-2 max-md:py-4.5">
      {made.length > 0 && (
        <Section title={labels.made}>
          <ul className="flex flex-col">
            {made.map((one, index) => {
              const Icon = one.kind === "page" ? FileTextIcon : PaperclipIcon;
              const said = (
                <>
                  <Icon
                    aria-hidden
                    className="size-4 shrink-0 text-muted-foreground"
                  />
                  <span className="min-w-0 flex-1 truncate">{one.name}</span>
                  <time
                    dateTime={one.at}
                    className="shrink-0 text-xs text-muted-foreground"
                  >
                    {time(one.at)}
                  </time>
                </>
              );
              return (
                <li key={`${one.name}/${index}`}>
                  {one.kind === "page" && openPage ? (
                    <button
                      type="button"
                      className={cn(row, pressed)}
                      onClick={() => openPage(one)}
                    >
                      {said}
                    </button>
                  ) : (
                    <div className={row}>{said}</div>
                  )}
                </li>
              );
            })}
          </ul>
        </Section>
      )}
      {bot && (
        <Section title={labels.bot}>
          <button
            type="button"
            className={cn(row, pressed, "min-h-12")}
            onClick={bot.open}
          >
            {bot.face}
            <span className="min-w-0 flex-1 truncate">{labels.settings}</span>
            <ChevronRightIcon
              aria-hidden
              className="size-4 shrink-0 text-muted-foreground"
            />
          </button>
        </Section>
      )}
    </div>
  );
}
