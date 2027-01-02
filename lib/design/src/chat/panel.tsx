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
  useLayoutEffect,
  useRef,
  useState,
} from "react";

import { useKeptWidth } from "../hooks/use-kept-width";
import { cn } from "../lib/class-names";
import { Button } from "../ui/button";
import type { Made } from "./made";

export const PANEL_WIDTH = 400;
const MIN_WIDTH = 320;
const MAX_WIDTH = 800;
// The least the panel leaves to what stands beside it.
const BESIDE_WIDTH = 480;
// How far an arrow key moves the edge.
const STEP = 16;
const WIDTH_KEY = "garam-chat-panel-width";

const clamp = (width: number) =>
  Math.min(MAX_WIDTH, Math.max(MIN_WIDTH, Math.round(width)));

/**
 * How a panel kept `kept` wide stands in `room`: beside the rest, which
 * keeps its least width, or over it where that leaves the panel less
 * than its own.
 */
export function panelFit(kept: number, room: number) {
  const beside = room - BESIDE_WIDTH;
  const over = beside < MIN_WIDTH;
  const max = Math.min(MAX_WIDTH, over ? room : beside);
  return { over, max, width: Math.min(max, clamp(kept)) };
}

// The width of what the panel stands in, which `at`, its child, sits
// two below. Unbounded until it is measured.
function useRoom(at: React.RefObject<HTMLElement | null>) {
  const [room, setRoom] = useState(Infinity);
  useLayoutEffect(() => {
    const stage = at.current?.parentElement?.parentElement;
    if (!stage) return;
    const measure = () => setRoom(stage.clientWidth || Infinity);
    measure();
    if (typeof ResizeObserver === "undefined") return;
    const watched = new ResizeObserver(measure);
    watched.observe(stage);
    return () => watched.disconnect();
  }, [at]);
  return room;
}

// The width the panel stands at, and the way to keep another.
export function usePanelWidth(): [number, (width: number) => void] {
  const [width, keep] = useKeptWidth(WIDTH_KEY, PANEL_WIDTH);
  return [clamp(width), keep];
}

/**
 * The panel at the right of a chat: as wide as the person last dragged
 * it, whatever it shows, and narrower where the chat would keep less
 * than its least width; over the chat where there is no room for both,
 * and the whole screen on a phone. The width they chose stays kept. What
 * it stands in is positioned.
 */
export function PanelFrame({
  resizeLabel,
  className,
  style,
  children,
  ...aside
}: ComponentProps<"aside"> & { resizeLabel: string; ref?: Ref<HTMLElement> }) {
  const [kept, keep] = usePanelWidth();
  const edge = useRef<HTMLDivElement>(null);
  const { over, max, width: shown } = panelFit(kept, useRoom(edge));
  // A width the room holds back is not kept over the one chosen.
  const set = (next: number) => {
    const width = Math.min(max, clamp(next));
    if (width !== shown) keep(width);
  };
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
        over && "absolute inset-y-0 right-0 z-30 max-w-full shadow-lg",
        "max-md:fixed max-md:inset-0 max-md:w-full max-md:border-l-0",
        className,
      )}
    >
      <div
        ref={edge}
        role="separator"
        aria-orientation="vertical"
        aria-label={resizeLabel}
        aria-valuemin={Math.min(MIN_WIDTH, max)}
        aria-valuemax={max}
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
          if (at) set(at.width + at.x - event.clientX);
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
          set(shown + by);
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
    <div className="flex h-18 shrink-0 items-center gap-1.5 border-b pr-3 pl-5 text-read font-semibold max-md:h-13 max-md:pr-1.5 max-md:pl-1 max-md:text-base">
      {from && (
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          aria-label={from.label}
          title={from.label}
          onClick={from.back}
          className="-ml-2 size-6 text-muted-foreground max-md:ml-0 max-md:size-11"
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
          "size-6 text-muted-foreground",
          from ? "max-md:hidden" : "max-md:order-1 max-md:size-11",
        )}
      >
        <XIcon aria-hidden className={cn(!from && "max-md:hidden")} />
        {!from && <ChevronLeftIcon aria-hidden className="size-5 md:hidden" />}
      </Button>
    </div>
  );
}

/**
 * A page read in the panel: its head, its title, who made it and when,
 * then what it says.
 */
export function PanelPage({
  title,
  face,
  author,
  time,
  action,
  close,
  closeLabel,
  children,
}: {
  title: string;
  face: ReactNode;
  author: string;
  time?: ReactNode;
  action?: ReactNode;
  close: () => void;
  closeLabel: string;
  children: ReactNode;
}) {
  return (
    <>
      <PanelHead
        title={title}
        action={action}
        close={close}
        closeLabel={closeLabel}
      />
      <div className="min-h-0 flex-1 overflow-y-auto p-7 text-read leading-page max-md:px-5 max-md:py-6 max-md:text-base">
        <h1 className="mb-3 text-2xl font-bold break-words">{title}</h1>
        <p className="mb-6 flex items-center gap-1.5 text-sm text-muted-foreground">
          {face}
          {author}
          {time}
        </p>
        <div className="flex flex-col gap-4 [&_div]:leading-[inherit]">
          {children}
        </div>
      </div>
    </>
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
    <section aria-label={title} className="flex flex-col not-first:mt-6">
      <h3 className="mx-2 mb-1.5 text-xs font-medium text-muted-foreground">
        {title}
      </h3>
      {children}
    </section>
  );
}

const row =
  "flex min-h-10 w-full min-w-0 items-center gap-3 rounded-row px-2 text-left text-sm max-md:min-h-12";
const pressed =
  "outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50";

/**
 * What the panel says of the open chat: what its bot made in it, which
 * a page opens from, and the way to the bot's settings. A part with
 * nothing to say is not drawn.
 */
export function ChatOverview({
  labels,
  workers,
  made,
  time,
  openPage,
  openFile,
  older,
  record,
  bot,
}: {
  labels: { made: string; bot: string; settings: string };
  // The chat's workers, over everything else.
  workers?: ReactNode;
  made: readonly Made[];
  // A time as the screen says one.
  time: (at: string) => string;
  // Opens a page in the panel; absent, pages are only named.
  openPage?: (page: { id: string; name: string }) => void;
  // Downloads a file; absent, files are only named.
  openFile?: (file: Extract<Made, { kind: "file" }>) => void;
  // Reads what was made before the messages read so far, where there
  // are more of those.
  older?: { label: string; busy: boolean; load: () => void };
  // The chat's work record, between what was made and the bot.
  record?: ReactNode;
  bot?: { face: ReactNode; open: () => void };
}) {
  return (
    <div className="min-h-0 flex-1 overflow-y-auto px-3 py-5 max-md:px-2 max-md:py-4">
      {workers && <div className="mb-6 empty:hidden">{workers}</div>}
      {(made.length > 0 || older) && (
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
                    className="shrink-0 text-stamp text-muted-foreground"
                  >
                    {time(one.at)}
                  </time>
                </>
              );
              const open =
                one.kind === "page"
                  ? openPage && (() => openPage(one))
                  : openFile && (() => openFile(one));
              return (
                <li key={`${one.name}/${index}`}>
                  {open ? (
                    <button
                      type="button"
                      className={cn(row, pressed)}
                      onClick={open}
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
          {older && (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="self-start text-muted-foreground max-md:h-11"
              disabled={older.busy}
              onClick={older.load}
            >
              {older.label}
            </Button>
          )}
        </Section>
      )}
      {record && <div className="not-first:mt-6">{record}</div>}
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
