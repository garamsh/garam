// The dialogs a device is approved in (ADR-0447 Section 5): on the PC in
// use over the Devices screen, and on a new one over the whole window.
import { GlobeIcon, MonitorIcon, SmartphoneIcon } from "lucide-react";
import { type ComponentType, type ReactNode, useEffect, useState } from "react";

import { BrandMark } from "../components/brand-mark";
import { cn } from "../lib/class-names";
import { Button } from "../ui/button";
import { Dialog, DialogContent, DialogTitle } from "../ui/dialog";
import { SettingsFailure } from "./frame";
import type { RemoteKind } from "./remote-port";
import type { RemoteWord } from "./remote-words";

export type RemoteT = (
  word: RemoteWord,
  values?: Record<string, string>,
) => string;

const DIGITS = 6;

// One dialog of the Devices screen. A new PC's covers the window under
// the product's mark.
export function RemoteDialog({
  title,
  whole,
  mark,
  onClose,
  failure,
  actions,
  children,
}: {
  title: ReactNode;
  // The app's router link, on a dialog that covers the window.
  whole?: ComponentType<{
    href: string;
    className?: string;
    children: ReactNode;
  }>;
  // What the dialog is about, over its title.
  mark?: ReactNode;
  onClose: () => void;
  failure?: string;
  actions?: ReactNode;
  children?: ReactNode;
}) {
  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent
        showCloseButton={false}
        aria-describedby={undefined}
        overlayClassName={whole ? "bg-background" : "bg-black/45"}
        // Nothing is ended by a click beside it.
        onInteractOutside={(event) => event.preventDefault()}
        className={cn(
          "gap-0 rounded-2xl border bg-popover p-8 text-center text-name ring-0 sm:max-w-105",
          whole && "bg-card shadow-none",
        )}
      >
        {whole && (
          <div className="absolute inset-x-0 -top-14 flex justify-center">
            <BrandMark linkComponent={whole} />
          </div>
        )}
        {mark && (
          <span
            aria-hidden
            className="mx-auto mb-4 flex size-15 items-center justify-center rounded-2xl bg-muted [&>svg]:size-7"
          >
            {mark}
          </span>
        )}
        <DialogTitle className="min-w-0 text-xl leading-snug font-semibold break-keep wrap-anywhere">
          {title}
        </DialogTitle>
        {children}
        {failure && (
          <div className="mt-3">
            <SettingsFailure>{failure}</SettingsFailure>
          </div>
        )}
        {actions && <div className="mt-6 flex gap-2">{actions}</div>}
      </DialogContent>
    </Dialog>
  );
}

export function DialogText({ children }: { children: ReactNode }) {
  return (
    <p className="mt-2 break-keep text-muted-foreground [&+p]:mt-0">
      {children}
    </p>
  );
}

export function DialogAction({
  primary,
  danger,
  disabled,
  onClick,
  children,
}: {
  primary?: boolean;
  danger?: boolean;
  disabled?: boolean;
  onClick: () => void;
  children: ReactNode;
}) {
  return (
    <Button
      variant={primary ? "default" : "outline"}
      disabled={disabled}
      onClick={onClick}
      className={cn(
        "h-11 flex-1 text-name font-semibold",
        danger && "border-transparent bg-danger text-background",
      )}
    >
      {children}
    </Button>
  );
}

// A link under a dialog's actions.
export function DialogLink({
  onClick,
  children,
}: {
  onClick: () => void;
  children: ReactNode;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className="rounded-sm text-xs text-muted-foreground outline-none focus-visible:ring-3 focus-visible:ring-ring/50"
    >
      {children}
    </button>
  );
}

export function DeviceMark({ kind }: { kind: RemoteKind }) {
  if (kind === "browser") return <GlobeIcon />;
  return kind === "phone" ? <SmartphoneIcon /> : <MonitorIcon />;
}

// The QR code of rows, always dark on white so that a camera reads it.
export function QRCode({ rows, label }: { rows: string[]; label: string }) {
  const dark = rows.flatMap((row, y) =>
    [...row].flatMap((module, x) =>
      module === "1" ? [`M${x} ${y}h1v1h-1z`] : [],
    ),
  );
  return (
    <span className="mx-auto mt-6 mb-4 block size-62 rounded-2xl border bg-white p-4">
      <svg
        role="img"
        aria-label={label}
        viewBox={`0 0 ${rows.length} ${rows.length}`}
        shapeRendering="crispEdges"
        className="size-full fill-black"
      >
        <path d={dark.join("")} />
      </svg>
    </span>
  );
}

// The time left of an approval.
export function TimeLeft({ t, ends }: { t: RemoteT; ends: number }) {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const tick = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(tick);
  }, []);
  const left = Math.max(0, Math.round((ends - now) / 1000));
  return (
    <p className="text-muted-foreground">
      {t("remote.left", {
        minutes: String(Math.floor(left / 60)),
        seconds: String(left % 60),
      })}
    </p>
  );
}

const halves = (number: string) => [number.slice(0, 3), number.slice(3)];

// A number to read and type on the other device.
export function ShownNumber({
  label,
  number,
  small = false,
  mark,
}: {
  label: string;
  number: string;
  // One that was typed already.
  small?: boolean;
  // Said before the label.
  mark?: ReactNode;
}) {
  return (
    <>
      <p className="mt-6 flex items-center justify-center gap-2 text-name text-muted-foreground">
        {mark}
        {label}
      </p>
      <p
        aria-label={label}
        className={cn(
          "mt-3 flex justify-center gap-4 leading-none font-semibold tabular-nums",
          small ? "text-xl text-muted-foreground" : "text-title",
        )}
      >
        {halves(number).map((half, at) => (
          <b key={at}>{half}</b>
        ))}
      </p>
    </>
  );
}

// The six digits of the other device's number: one field, drawn as six
// cells, that is given over as soon as it is whole.
export function NumberCells({
  label,
  disabled,
  onTyped,
}: {
  label: string;
  disabled?: boolean;
  onTyped: (number: string) => void;
}) {
  const [typed, setTyped] = useState("");
  return (
    <>
      <p className="mt-6 text-name text-muted-foreground">{label}</p>
      <label className="group relative mt-3 flex justify-center gap-2">
        <input
          aria-label={label}
          autoFocus
          inputMode="numeric"
          autoComplete="off"
          disabled={disabled}
          value={typed}
          onChange={(event) => {
            const next = event.target.value.replace(/\D/g, "").slice(0, DIGITS);
            setTyped(next);
            if (next.length === DIGITS) onTyped(next);
          }}
          className="absolute inset-0 cursor-default opacity-0"
        />
        {Array.from({ length: DIGITS }, (_, at) => (
          <span
            key={at}
            aria-hidden
            className={cn(
              "flex h-13 w-11 items-center justify-center rounded-lg border border-input text-xl font-semibold",
              at === DIGITS / 2 && "ml-2",
              at === typed.length &&
                "group-focus-within:border-ring group-focus-within:ring-3 group-focus-within:ring-ring/35",
            )}
          >
            {typed[at]}
          </span>
        ))}
      </label>
    </>
  );
}
