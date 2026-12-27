import { MonitorIcon } from "lucide-react";

// An organization as the rail names it.
export interface Org {
  id: string;
  name: string;
}

// An organization's mark, or this PC's where there is no organization.
export function OrgBadge({ org }: { org?: Org }) {
  return (
    <span
      aria-hidden
      className="flex size-6 shrink-0 items-center justify-center rounded-md bg-sidebar-primary text-xs font-semibold text-sidebar-primary-foreground uppercase"
    >
      {org ? [...org.name][0] : <MonitorIcon className="size-3.5" />}
    </span>
  );
}
