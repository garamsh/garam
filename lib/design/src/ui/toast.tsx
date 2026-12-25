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
  type PointerEvent,
  type ReactNode,
} from "react";
import { createPortal } from "react-dom";

import { useIsMobile } from "../hooks/use-mobile";
import { cn } from "../lib/utils";
import { Button } from "./button";

// How many stand at once. The older wait behind the newer, their time not
// running.
const SHOWN = 3;
const SHOWN_ON_A_PHONE = 1;
// How far a finger takes a toast to put it away.
const SWIPE_PX = 64;

interface Stack {
  region: HTMLElement | null;
  closeLabel: string;
  join: (id: string) => () => void;
  shown: ReadonlySet<string>;
}

const StackContext = createContext<Stack | null>(null);

/**
 * The app's one stack of toasts: at the bottom right over whatever is
 * there, and at the top of a phone. Nothing on the screen moves for it.
 */
export function Toaster({
  closeLabel,
  children,
}: {
  closeLabel: string;
  children: ReactNode;
}) {
  const [region, setRegion] = useState<HTMLElement | null>(null);
  const [ids, setIds] = useState<string[]>([]);
  const most = useIsMobile() ? SHOWN_ON_A_PHONE : SHOWN;
  const join = useCallback((id: string) => {
    setIds((all) => [...all, id]);
    return () => setIds((all) => all.filter((one) => one !== id));
  }, []);
  const stack = useMemo(
    () => ({ region, closeLabel, join, shown: new Set(ids.slice(-most)) }),
    [region, closeLabel, join, ids, most],
  );
  return (
    <StackContext.Provider value={stack}>
      {children}
      <div
        ref={setRegion}
        data-slot="toaster"
        className="pointer-events-none fixed inset-x-2.5 top-17 z-50 flex flex-col gap-2.5 md:inset-x-auto md:top-auto md:right-4 md:bottom-4 md:w-90"
      />
    </StackContext.Provider>
  );
}

// Counts duration down while nothing holds it: a pointer or the focus on
// the toast, or a window the person is not looking at.
function useLeaving(
  duration: number | undefined,
  held: boolean,
  close: () => void,
) {
  const left = useRef(duration);
  const closing = useRef(close);
  useEffect(() => {
    closing.current = close;
  }, [close]);
  const [away, setAway] = useState(false);
  useEffect(() => {
    const look = () => setAway(document.visibilityState === "hidden");
    look();
    document.addEventListener("visibilitychange", look);
    return () => document.removeEventListener("visibilitychange", look);
  }, []);
  useEffect(() => {
    if (left.current === undefined || held || away) return;
    const from = Date.now();
    const gone = setTimeout(() => closing.current(), left.current);
    return () => {
      clearTimeout(gone);
      left.current = Math.max(0, left.current! - (Date.now() - from));
    };
  }, [held, away]);
}

export interface ToastProps {
  title: ReactNode;
  text?: ReactNode;
  /** A glyph or a face before the words. */
  icon?: ReactNode;
  action?: { label: string; run: () => void };
  /** Takes the words as a way to what they are about; not with an action. */
  open?: () => void;
  /** A card says what it is in its title and keeps its action apart. */
  card?: boolean;
  /** What stands under the words. */
  children?: ReactNode;
  /** A problem interrupts; anything else waits its turn to be read. */
  alert?: boolean;
  /** How long it stays, in milliseconds. Without one it stays until closed. */
  duration?: number;
  close: () => void;
}

/**
 * One notice, standing while it is rendered. Where no Toaster holds it,
 * it stands where it is rendered.
 */
export function Toast(props: ToastProps) {
  const stack = useContext(StackContext);
  const id = useId();
  const join = stack?.join;
  useLayoutEffect(() => join?.(id), [join, id]);
  if (!stack) return <ToastCard {...props} />;
  if (!stack.region || !stack.shown.has(id)) return null;
  return createPortal(
    <ToastCard {...props} closeLabel={stack.closeLabel} />,
    stack.region,
  );
}

function ToastCard({
  title,
  text,
  icon,
  action,
  open,
  card,
  children,
  alert,
  duration,
  close,
  closeLabel = "×",
}: ToastProps & { closeLabel?: string }) {
  const [over, setOver] = useState(false);
  const [focused, setFocused] = useState(false);
  const from = useRef<number>(undefined);
  const [dragged, setDragged] = useState(0);
  useLeaving(duration, over || focused, close);

  const release = (event: PointerEvent) => {
    if (from.current === undefined) return;
    const far = Math.abs(event.clientX - from.current) >= SWIPE_PX;
    from.current = undefined;
    setDragged(0);
    setOver(false);
    if (far) close();
  };
  const act = action && (
    <Button
      variant={card ? "default" : "outline"}
      size={card ? "default" : "sm"}
      className="shrink-0"
      onClick={action.run}
    >
      {action.label}
    </Button>
  );
  const shut = (
    <Button
      variant="ghost"
      size="icon-xs"
      className="shrink-0 text-muted-foreground"
      aria-label={closeLabel}
      onClick={close}
    >
      <XIcon aria-hidden />
    </Button>
  );
  const words = (
    <>
      <span className="block text-sm font-semibold break-words">{title}</span>
      {text && (
        <span className="mt-px line-clamp-2 text-xs break-words text-muted-foreground">
          {text}
        </span>
      )}
    </>
  );
  return (
    <div
      role={alert ? "alert" : "status"}
      data-slot="toast"
      className="pointer-events-auto touch-pan-y rounded-card border bg-popover py-3.5 pr-3 pl-4 text-popover-foreground shadow-xl"
      style={dragged ? { translate: `${dragged}px 0` } : undefined}
      onPointerEnter={() => setOver(true)}
      onPointerLeave={() => from.current === undefined && setOver(false)}
      onFocus={() => setFocused(true)}
      onBlur={(event) => {
        if (!event.currentTarget.contains(event.relatedTarget))
          setFocused(false);
      }}
      onPointerDown={(event) => {
        if (event.pointerType !== "touch") return;
        from.current = event.clientX;
        setOver(true);
      }}
      onPointerMove={(event) => {
        if (from.current !== undefined)
          setDragged(event.clientX - from.current);
      }}
      onPointerUp={release}
      onPointerCancel={release}
    >
      {card ? (
        <>
          <div className="flex items-center justify-between gap-3">
            <p className="text-base font-semibold">{title}</p>
            {shut}
          </div>
          {text && (
            <p className="mt-1.5 text-sm text-muted-foreground">{text}</p>
          )}
          {action && <div className="mt-4 flex justify-end">{act}</div>}
        </>
      ) : (
        <div
          className={cn(
            "flex gap-3",
            text || children ? "items-start" : "items-center",
          )}
        >
          {icon && (
            <span className="flex shrink-0 text-muted-foreground [&>svg]:size-4.5">
              {icon}
            </span>
          )}
          {open ? (
            <button
              type="button"
              className="min-w-0 flex-1 cursor-pointer text-left"
              onClick={open}
            >
              {words}
            </button>
          ) : (
            <div className="min-w-0 flex-1">
              {words}
              {children}
              {text && action && <div className="mt-3">{act}</div>}
            </div>
          )}
          {!text && act}
          {shut}
        </div>
      )}
    </div>
  );
}
