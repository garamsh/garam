import { EllipsisIcon, type LucideIcon } from "lucide-react";
import type { ComponentPropsWithRef, ComponentType, ReactNode } from "react";

import { inboxRow, InboxRowBody } from "../components/inbox";
import { useLongPress } from "../hooks/use-long-press";
import { cn } from "../lib/class-names";
import { Button } from "../ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "../ui/dropdown-menu";

// Something a row can be asked to do. The ⋯, a right click and a long
// press list them all; a quick one is also a button of its own where a
// pointer is over the row.
export interface RowAction {
  key: string;
  label: string;
  icon: LucideIcon;
  run: () => void;
  quick?: boolean;
}

// How many buttons a hover offers beside the ⋯.
const QUICK = 2;

export type RowLink = ComponentType<
  ComponentPropsWithRef<"a"> & { href: string }
>;

export interface RowProps {
  avatar: ReactNode;
  title: string;
  sender?: string;
  organization?: string;
  affiliation?: ReactNode;
  reason?: string;
  time?: ReactNode;
  // What the unread mark says, on a row that has one.
  mark?: string;
  current?: boolean;
  // What a row leads to: an address, drawn with the app's link, or
  // what the app does. byPointer is false where the keyboard did it.
  href?: string;
  link?: RowLink;
  open?: (byPointer: boolean) => void;
  actions?: readonly RowAction[];
  // What the ⋯ is called.
  more: string;
  // What stands under the row, outside what opens it, so that it can
  // hold links of its own.
  foot?: ReactNode;
  // What a test or the app finds the row by.
  id?: string;
  // What a screen sets over the row's own classes, such as its height.
  className?: string;
}

export function InboxListRow({
  avatar,
  title,
  sender,
  organization,
  affiliation,
  reason,
  time,
  mark,
  current,
  href,
  link: Link,
  open,
  actions = [],
  more,
  foot,
  id,
  className,
}: RowProps) {
  const press = useLongPress();
  const body = (
    <InboxRowBody
      avatar={avatar}
      title={title}
      unread={!!mark}
      titleMark={
        mark && (
          <span
            role="img"
            aria-label={mark}
            className="size-2 shrink-0 rounded-full bg-brand"
          />
        )
      }
      time={time}
      sender={sender}
      organization={organization}
      affiliation={affiliation}
      reason={reason}
    />
  );
  const shared = {
    "data-row": id,
    "aria-current": current ? ("true" as const) : undefined,
    // Room for the foot, which lies over it.
    className: cn(inboxRow, className, foot && "pb-8"),
  };
  return (
    <div
      {...press}
      className="group/row relative select-none touch:[-webkit-touch-callout:none]"
    >
      {href && Link ? (
        <Link {...shared} href={href} onClick={() => open?.(true)}>
          {body}
        </Link>
      ) : open ? (
        <button
          {...shared}
          type="button"
          onClick={(event) => open(event.detail > 0)}
        >
          {body}
        </button>
      ) : (
        <div {...shared}>{body}</div>
      )}
      {foot && <div className="absolute right-3 bottom-2 left-15">{foot}</div>}
      {actions.length > 0 && (
        // Over the row's time, and out of the way until the row is
        // pointed at or reached by keyboard. A finger has no hover: it
        // holds the row instead.
        <div className="pointer-events-none absolute top-1 right-1.5 flex items-center gap-0.5 rounded-md bg-popover p-0.5 opacity-0 shadow-sm group-hover/row:pointer-events-auto group-hover/row:opacity-100 group-has-focus-visible/row:pointer-events-auto group-has-focus-visible/row:opacity-100 has-aria-expanded:pointer-events-auto has-aria-expanded:opacity-100 touch:group-hover/row:pointer-events-none touch:group-hover/row:opacity-0">
          {actions
            .filter((one) => one.quick)
            .slice(0, QUICK)
            .map((one) => (
              <Button
                key={one.key}
                variant="ghost"
                size="icon-sm"
                aria-label={one.label}
                title={one.label}
                onClick={one.run}
              >
                <one.icon aria-hidden />
              </Button>
            ))}
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button
                data-more
                variant="ghost"
                size="icon-sm"
                aria-label={more}
                title={more}
              >
                <EllipsisIcon aria-hidden />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              {actions.map((one) => (
                <DropdownMenuItem key={one.key} onSelect={one.run}>
                  <one.icon aria-hidden />
                  {one.label}
                </DropdownMenuItem>
              ))}
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      )}
    </div>
  );
}
