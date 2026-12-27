"use client";

import { XIcon } from "lucide-react";
import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
  type KeyboardEvent,
  type PointerEvent,
  type ReactNode,
} from "react";
import { createPortal } from "react-dom";

import { useIsMobile } from "../hooks/use-mobile";
import { cn } from "../lib/class-names";
import { Button } from "./button";

// How many stand at once. The others wait, their time not running.
const SHOWN = 3;
const SHOWN_ON_A_PHONE = 1;
// How far a finger takes a toast to put it away, and how far it moves
// before it is known to be scrolling instead.
const SWIPE_PX = 64;
const SCROLL_PX = 8;

interface Stack {
  region: HTMLElement | null;
  closeLabel: string;
  join: (id: string, first: boolean) => () => void;
  /** Says whether the focus is in a toast, which then keeps its place. */
  keep: (id: string, focused: boolean) => void;
  /** The toasts that stand, each with its place from the top. */
  shown: ReadonlyMap<string, number>;
  came: CameFrom;
}

/** Where the focus was before it came into a toast. */
interface CameFrom {
  note: (at: HTMLElement) => void;
  back: () => HTMLElement | null;
}

function useCameFrom(): CameFrom {
  const at = useRef<HTMLElement>(null);
  return useMemo(
    () => ({
      note: (from) => {
        at.current = from;
      },
      back: () => at.current,
    }),
    [],
  );
}

const StackContext = createContext<Stack | null>(null);

/**
 * The app's one stack of toasts: at the bottom right over whatever is
 * there, dialogs too, and at the top of a phone. Nothing on the screen
 * moves for it.
 */
export function Toaster({
  label,
  closeLabel,
  children,
}: {
  /** What the stack is called to one who cannot see it. */
  label: string;
  closeLabel: string;
  children: ReactNode;
}) {
  const [region, setRegion] = useState<HTMLElement | null>(null);
  const [all, setAll] = useState<{ id: string; first: boolean }[]>([]);
  const came = useCameFrom();
  const [kept, setKept] = useState<string>();
  const keep = useCallback((id: string, focused: boolean) => {
    setKept((kept) => (focused ? id : kept === id ? undefined : kept));
  }, []);
  const most = useIsMobile() ? SHOWN_ON_A_PHONE : SHOWN;
  const join = useCallback((id: string, first: boolean) => {
    setAll((all) => [...all, { id, first }]);
    return () => setAll((all) => all.filter((one) => one.id !== id));
  }, []);
  const stack = useMemo(() => {
    // The focused one, then those that stand first, then the newest.
    const stand = new Set(all.filter((one) => one.id === kept));
    for (const first of [true, false]) {
      const room = most - stand.size;
      if (!room) break;
      const next = all.filter((one) => one.first === first && one.id !== kept);
      for (const one of next.slice(-room)) stand.add(one);
    }
    const shown = new Map(
      all.flatMap((one, at) => (stand.has(one) ? [[one.id, at] as const] : [])),
    );
    return { region, closeLabel, join, keep, shown, came };
  }, [region, closeLabel, join, keep, all, kept, most, came]);
  return (
    <StackContext.Provider value={stack}>
      {children}
      <div
        ref={setRegion}
        role="region"
        aria-label={label}
        aria-live="polite"
        data-slot="toaster"
        className="pointer-events-none fixed inset-x-2.5 top-17 z-60 flex flex-col gap-2 md:inset-x-auto md:top-auto md:right-4 md:bottom-4 md:w-90"
      />
    </StackContext.Provider>
  );
}

/**
 * Keeps what a person does in the toasts from closing a dialog or sheet
 * they stand over.
 */
export function keepForToasts(event: Event) {
  const at = event.target;
  if (at instanceof Element && at.closest('[data-slot="toaster"]'))
    event.preventDefault();
}

const LOOKS = ["focus", "blur", "visibilitychange"] as const;

function watchWindow(changed: () => void) {
  for (const name of LOOKS) addEventListener(name, changed);
  return () => {
    for (const name of LOOKS) removeEventListener(name, changed);
  };
}

const windowAway = () =>
  document.visibilityState === "hidden" || !document.hasFocus();

// Counts duration down while nothing holds it: a pointer or the focus on
// the toast, its waiting behind others, or a window the person is not
// looking at. A new mark gives it the whole duration again.
function useLeaving(
  duration: number | undefined,
  held: boolean,
  close: () => void,
  mark: string,
) {
  const left = useRef(duration);
  const marked = useRef(mark);
  const closing = useRef(close);
  useEffect(() => {
    closing.current = close;
  }, [close]);
  const away = useSyncExternalStore(watchWindow, windowAway, () => false);
  useEffect(() => {
    if (marked.current !== mark) {
      marked.current = mark;
      left.current = duration;
    }
    if (left.current === undefined || held || away) return;
    const from = Date.now();
    const gone = setTimeout(() => closing.current(), left.current);
    return () => {
      clearTimeout(gone);
      left.current = Math.max(0, left.current! - (Date.now() - from));
    };
  }, [held, away, mark, duration]);
}

type Acts =
  /** Takes the words as a way to what they are about. */
  | { open: () => void; action?: never }
  | { open?: never; action?: { label: string; run: () => void } };

export type ToastProps = Acts & {
  title: ReactNode;
  text?: ReactNode;
  /** A glyph or a face before the words. */
  icon?: ReactNode;
  /** A card says what it is in its title and keeps its action apart. */
  card?: boolean;
  /** What stands under the words. */
  children?: ReactNode;
  /** A quieter way to go on, before the action. A card with an action has it. */
  also?: { label: string; run: () => void };
  /** A problem interrupts; anything else waits its turn to be read. */
  alert?: boolean;
  /** How long it stays, in milliseconds. Without one it stays until closed. */
  duration?: number;
  /**
   * Which news it says now, where one toast says one after another: a
   * change gives it its whole time again and has it read again.
   */
  mark?: string;
  /** Stands before newer ones: its chance is lost if it goes unseen. */
  first?: boolean;
  /** Names the close button where no Toaster does. */
  closeLabel?: string;
  close: () => void;
};

/**
 * One notice, standing while it is rendered. Where no Toaster holds it,
 * it stands where it is rendered.
 */
export function Toast(props: ToastProps) {
  const stack = useContext(StackContext);
  const id = useId();
  const join = stack?.join;
  const first = !!props.first;
  useLayoutEffect(() => join?.(id, first), [join, id, first]);
  const place = stack?.shown.get(id);
  const shown = !stack || (!!stack.region && place !== undefined);
  const [held, setHeld] = useState(false);
  const mark = props.mark ?? "";
  useLeaving(props.duration, held || !shown, props.close, mark);
  // One that has stood before is not read again as it comes back.
  const [stood, setStood] = useState<{ mark: string; left: boolean }>();
  if (shown && stood?.mark !== mark) setStood({ mark, left: false });
  else if (!shown && stood?.mark === mark && !stood.left)
    setStood({ mark, left: true });
  const back = stood?.mark === mark && stood.left;
  const keepIn = stack?.keep;
  const keep = useCallback(
    (focused: boolean) => keepIn?.(id, focused),
    [keepIn, id],
  );
  if (!stack)
    return <ToastCard {...props} hold={setHeld} keep={keep} />;
  if (!stack.region || !shown) return null;
  return createPortal(
    <ToastCard
      {...props}
      closeLabel={stack.closeLabel}
      hold={setHeld}
      keep={keep}
      back={back}
      place={place}
      came={stack.came}
    />,
    stack.region,
  );
}

function ToastCard({
  title,
  text,
  icon,
  action,
  also,
  open,
  card,
  children,
  alert,
  close,
  closeLabel = "Close",
  hold,
  keep,
  back,
  place,
  came,
}: ToastProps & {
  hold: (held: boolean) => void;
  keep: (focused: boolean) => void;
  back?: boolean;
  place?: number;
  came?: CameFrom;
}) {
  const [over, setOver] = useState(false);
  const [focused, setFocused] = useState(false);
  const held = over || focused;
  useEffect(() => {
    hold(held);
    return () => hold(false);
  }, [hold, held]);
  useEffect(() => {
    keep(focused);
    return () => keep(false);
  }, [keep, focused]);
  const own = useCameFrom();
  const { note, back: cameFrom } = came ?? own;
  const node = useRef<HTMLDivElement>(null);
  // Heard from the node itself: React hears nothing of the focus that
  // moves while it takes a toast away.
  useLayoutEffect(() => {
    const card = node.current!;
    const came = (event: FocusEvent) => {
      setFocused(true);
      const left = event.relatedTarget;
      if (left instanceof HTMLElement && !left.closest('[data-slot="toast"]'))
        note(left);
    };
    const went = (event: FocusEvent) => {
      if (!card.contains(event.relatedTarget as Node | null)) setFocused(false);
    };
    card.addEventListener("focusin", came);
    card.addEventListener("focusout", went);
    return () => {
      card.removeEventListener("focusin", came);
      card.removeEventListener("focusout", went);
    };
  }, [note]);
  // The focus of one that goes passes to another's close button, where
  // a press takes nothing back, or back where it was.
  useLayoutEffect(() => {
    const card = node.current!;
    return () => {
      if (!card.contains(document.activeElement)) return;
      const others = card.parentElement!.querySelectorAll<HTMLElement>(
        '[data-slot="toast-close"]',
      );
      const next = [...others].find((one) => !card.contains(one));
      (next ?? cameFrom())?.focus();
    };
  }, [cameFrom]);

  const from = useRef<{ x: number; y: number }>(undefined);
  const [dragged, setDragged] = useState(0);
  const settle = () => {
    from.current = undefined;
    setDragged(0);
    setOver(false);
  };
  const release = (event: PointerEvent) => {
    if (!from.current) return;
    const far = Math.abs(event.clientX - from.current.x) >= SWIPE_PX;
    settle();
    if (far) close();
  };
  const move = (event: PointerEvent) => {
    if (!from.current) return;
    const x = event.clientX - from.current.x;
    const y = Math.abs(event.clientY - from.current.y);
    if (y > SCROLL_PX && y > Math.abs(x)) settle();
    else setDragged(x);
  };
  const escape = (event: KeyboardEvent) => {
    if (event.key !== "Escape") return;
    event.preventDefault();
    event.stopPropagation();
    close();
  };

  const under = !!text && !card;
  const act = action && (
    <Button
      variant={card ? "default" : "outline"}
      className={cn(
        "shrink-0 rounded-row",
        under
          ? "h-auto px-3 py-1 text-xs max-md:h-10 max-md:w-full"
          : "h-9 px-4 font-choice",
        card &&
          "h-8 bg-foreground px-3 text-background hover:bg-foreground/90 max-md:h-10 max-md:w-full",
      )}
      onClick={action.run}
    >
      {action.label}
    </Button>
  );
  const shut = (
    <Button
      variant="ghost"
      size="icon-xs"
      data-slot="toast-close"
      className="shrink-0 text-muted-foreground"
      aria-label={closeLabel}
      onClick={close}
    >
      <XIcon aria-hidden className="size-3.5" />
    </Button>
  );
  const words = (
    <>
      <span
        className={cn(
          "block text-sm break-words",
          text || children ? "font-semibold" : "font-medium",
        )}
      >
        {title}
      </span>
      {text && (
        <span
          className={cn(
            "mt-px text-xs text-muted-foreground",
            open ? "block truncate" : "line-clamp-2 break-words",
          )}
        >
          {text}
        </span>
      )}
    </>
  );
  return (
    <div
      ref={node}
      role={back ? "group" : alert ? "alert" : "status"}
      aria-live={back ? "off" : undefined}
      data-slot="toast"
      className={cn(
        "pointer-events-auto touch-pan-y rounded-toast border bg-popover py-3 pr-3 pl-4 text-popover-foreground shadow-toast",
      )}
      style={{
        order: place,
        translate: dragged ? `${dragged}px 0` : undefined,
      }}
      onKeyDown={escape}
      onPointerEnter={() => setOver(true)}
      onPointerLeave={() => !from.current && setOver(false)}
      onPointerDown={(event) => {
        if (event.pointerType !== "touch") return;
        from.current = { x: event.clientX, y: event.clientY };
        setOver(true);
      }}
      onPointerMove={move}
      onPointerUp={release}
      onPointerCancel={settle}
    >
      {card ? (
        <>
          <div className="flex h-7 items-center justify-between gap-3">
            <p className="text-name font-semibold">{title}</p>
            {shut}
          </div>
          {text && (
            <p className="mt-1.5 text-sm text-muted-foreground">{text}</p>
          )}
          {children}
          {action && (
            <div className="mt-4 flex justify-end gap-2">
              {also && (
                <Button
                  variant="ghost"
                  className="h-8 shrink-0 rounded-row px-3 max-md:h-10 max-md:w-full"
                  onClick={also.run}
                >
                  {also.label}
                </Button>
              )}
              {act}
            </div>
          )}
        </>
      ) : (
        <div
          className={cn(
            "flex gap-3",
            text || children ? "items-start" : "items-center",
          )}
        >
          {icon && (
            <span
              className={cn(
                "flex shrink-0 text-muted-foreground [&>svg]:size-4.5",
                (text || children) && "mt-0.5",
              )}
            >
              {icon}
            </span>
          )}
          <div className="min-w-0 flex-1">
            {open ? (
              <button
                type="button"
                className="block w-full cursor-pointer text-left"
                onClick={open}
              >
                {words}
              </button>
            ) : (
              words
            )}
            {children}
            {under && action && <div className="mt-3">{act}</div>}
          </div>
          {!text && act}
          {shut}
        </div>
      )}
    </div>
  );
}
