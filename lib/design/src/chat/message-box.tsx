import { ArrowUpIcon, SquareIcon } from "lucide-react";
import {
  type ComponentProps,
  type ReactNode,
  useEffect,
  useId,
  useRef,
  useState,
} from "react";

import { Button } from "../ui/button";
import { Textarea } from "../ui/textarea";

// How long the button waits for a stop to be answered before it takes a
// press again.
const STOP_ANSWERS_IN = 10_000;
// A touch held this long, in milliseconds, is a long press.
const LONG_PRESS = 500;

/**
 * The box a message is written in, inside the app's own form. Enter
 * sends and Shift+Enter breaks the line; an Enter that ends an input
 * method's composition, as in Korean, is neither.
 *
 * A suggestion stands faintly in the box while it is empty. Tab, or a
 * short touch of a box already touched open, hands it to take and sends
 * nothing; once anything is written it does not come back (ADR-0424).
 */
export function MessageBox({
  send,
  above,
  start,
  note,
  suggestion,
  take,
  stop,
  ...field
}: {
  send: { label: string; title: string; disabled: boolean };
  // What stands over the words, such as the files that go with them.
  above?: ReactNode;
  // What stands at the foot's start, such as a button that adds files.
  start?: ReactNode;
  // What stands before the send button, such as the model that answers.
  note?: ReactNode;
  // What the person might say next after the message of, how a screen
  // reader is told to take it, and what puts it in the box.
  suggestion?: { of: string; text: string; hint: string };
  take?: (suggestion: string) => void;
  // Given while the bot works: with nothing written and nothing to send,
  // the button stops that work instead. Where `run` answers a promise,
  // the button takes no press to stop again until it settles.
  stop?: { label: string; run: () => unknown };
} & Omit<
  ComponentProps<"textarea">,
  "className" | "onKeyDown" | "onPointerUp"
>) {
  // The message whose suggestion writing took away.
  const [spent, setSpent] = useState<string>();
  if (field.value && suggestion && spent !== suggestion.of)
    setSpent(suggestion.of);
  const offered =
    !field.value && suggestion && suggestion.of !== spent
      ? suggestion
      : undefined;
  // A phone's first touch opens the keyboard and a long one selects, so
  // neither takes. The focus alone does not tell the box was opened: a
  // box focused by the page shows no keyboard.
  const touched = useRef(false);
  const press = useRef<{ open: boolean; at: number }>(undefined);
  const hint = useId();
  // A box that opens on words written before is written on at their end.
  const words = useRef<HTMLTextAreaElement>(null);
  useEffect(() => {
    const at = words.current?.value.length;
    if (at) words.current?.setSelectionRange(at, at);
  }, []);
  const stops = !!stop && send.disabled && !String(field.value ?? "").trim();
  // What the button was as a pointer went down on it.
  const aimed = useRef<boolean>(null);
  const [waiting, setWaiting] = useState(false);
  const off = stops ? waiting : send.disabled;
  return (
    <div className="flex flex-col rounded-composer border border-input py-2.5 pr-3 pl-4 focus-within:border-muted-foreground">
      {above}
      <Textarea
        ref={words}
        {...field}
        placeholder={offered?.text || field.placeholder}
        aria-describedby={
          [field["aria-describedby"], offered && hint]
            .filter(Boolean)
            .join(" ") || undefined
        }
        variant="bare"
        rows={1}
        className="max-h-40 min-h-7 py-1 leading-5"
        onPointerDown={(event) => {
          press.current = {
            open:
              touched.current && document.activeElement === event.currentTarget,
            at: event.timeStamp,
          };
        }}
        onPointerUp={(event) => {
          // A phone has no Tab key.
          if (event.pointerType !== "touch") return;
          touched.current = true;
          const from = press.current;
          if (offered && from?.open && event.timeStamp - from.at < LONG_PRESS)
            take?.(offered.text);
        }}
        onBlur={(event) => {
          touched.current = false;
          field.onBlur?.(event);
        }}
        onKeyDown={(event) => {
          if (
            event.key === "Tab" &&
            offered &&
            !event.shiftKey &&
            !event.ctrlKey &&
            !event.altKey &&
            !event.metaKey &&
            !event.nativeEvent.isComposing
          ) {
            event.preventDefault();
            take?.(offered.text);
            return;
          }
          if (
            event.key !== "Enter" ||
            event.shiftKey ||
            event.nativeEvent.isComposing ||
            // Safari reports the Enter that ends a composition with
            // isComposing already false and this key code.
            event.keyCode === 229
          )
            return;
          event.preventDefault();
          if (!send.disabled) event.currentTarget.form?.requestSubmit();
        }}
      />
      {offered && (
        <span id={hint} className="sr-only">
          {offered.text}. {offered.hint}
        </span>
      )}
      <div className="flex h-8.5 items-center gap-3 text-muted-foreground">
        {start}
        <span className="ml-auto flex min-w-0 items-center gap-3">
          {note && (
            <span className="min-w-0 truncate text-caption">{note}</span>
          )}
          <Button
            type={stops ? "button" : "submit"}
            size="icon"
            // The mock's send is the ink of the page, not its blue.
            className="relative rounded-send bg-foreground text-background hover:bg-foreground/90 aria-disabled:opacity-50 touch:after:absolute touch:after:-inset-1.5"
            aria-label={stops ? stop.label : send.label}
            title={stops ? stop.label : send.title}
            // Not `disabled`, which would drop the focus.
            aria-disabled={off || undefined}
            onPointerDown={() => {
              aimed.current = stops;
            }}
            onClick={(event) => {
              const was = aimed.current;
              aimed.current = null;
              // A press aimed at what the button no longer is, or the
              // second of a double press, does nothing. A click no pointer
              // made, as a key on the button makes, was aimed at nothing,
              // whatever a press let go elsewhere left behind.
              const astray = event.detail > 0 && was !== null && was !== stops;
              if (off || event.detail > 1 || astray) {
                event.preventDefault();
                return;
              }
              if (!stops) return;
              // Or the button, a submit again once this is drawn, sends.
              event.preventDefault();
              const said = stop.run();
              if (!(said instanceof Promise)) return;
              setWaiting(true);
              const answered = () => {
                clearTimeout(late);
                setWaiting(false);
              };
              const late = setTimeout(answered, STOP_ANSWERS_IN);
              said.then(answered, answered);
            }}
          >
            {stops ? (
              <SquareIcon aria-hidden className="size-3 fill-current" />
            ) : (
              <ArrowUpIcon aria-hidden />
            )}
          </Button>
        </span>
      </div>
    </div>
  );
}
