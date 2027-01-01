import { ChevronDownIcon, TriangleAlertIcon } from "lucide-react";

import { UnreadDot } from "../components/unread-dot";
import { orgColor } from "../lib/org-color";
import { cn } from "../lib/class-names";
import { Button } from "../ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "../ui/dropdown-menu";

export interface FilteredOrg {
  id: string;
  name: string;
  // What waits for the person there.
  yours: number;
}

// Above this many, the organizations are one button's menu.
const CHIPS = 4;

// The chosen chip is filled and the rest are only outlined, faintly.
const chip =
  "border-border font-normal text-muted-foreground aria-pressed:border-transparent aria-pressed:bg-foreground/10 aria-pressed:text-foreground aria-pressed:hover:bg-foreground/10 dark:aria-pressed:hover:bg-foreground/10";

export const OrgMark = ({ org }: { org: { id: string; name: string } }) => (
  <span
    aria-hidden
    className={`flex aspect-square min-w-3.5 shrink-0 items-center justify-center rounded-sm px-0.5 text-badge font-semibold uppercase ${orgColor(org.id)}`}
  >
    {[...org.name][0]}
  </span>
);

// Narrows a list to one organization; it chooses no space (ADR-0398).
// menu keeps them one button's menu however few, for a narrow column.
export function OrgFilter({
  orgs,
  total,
  only,
  choose,
  words,
  menu = false,
  unseen,
}: {
  orgs: readonly FilteredOrg[];
  total: number;
  only: string | undefined;
  choose: (org: string | undefined) => void;
  words: {
    // What the choice is called, every organization, and its short
    // form for a button.
    label: string;
    all: string;
    allShort: string;
  };
  menu?: boolean;
  // Says what is unread in the organizations the choice leaves out.
  unseen?: string;
}) {
  if (orgs.length === 0) return null;
  const chosen = orgs.find((one) => one.id === only);
  if (!menu && orgs.length <= CHIPS)
    return (
      <div
        role="group"
        aria-label={words.label}
        className="flex flex-wrap gap-1.5 pb-1 max-md:pt-2"
      >
        {[undefined, ...orgs].map((org) => (
          <Button
            key={org?.id ?? ""}
            size="sm"
            variant="ghost"
            className={cn(
              "h-auto min-w-0 gap-1.5 rounded-full px-3 py-1 text-xs leading-4.75 max-md:h-9 max-md:px-3",
              chip,
            )}
            aria-pressed={only === org?.id}
            onClick={() => choose(org?.id)}
          >
            {org && <OrgMark org={org} />}
            <span className="truncate">{org ? org.name : words.allShort}</span>
          </Button>
        ))}
      </div>
    );
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          size="sm"
          variant="secondary"
          className="max-w-full self-start rounded-full"
        >
          {chosen && <OrgMark org={chosen} />}
          <span className="truncate">{chosen?.name ?? words.all}</span>
          <ChevronDownIcon aria-hidden />
          {unseen && <UnreadDot label={unseen} />}
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="w-80">
        <DropdownMenuRadioGroup
          value={only ?? ""}
          onValueChange={(org) => choose(org || undefined)}
        >
          {[undefined, ...orgs].map((org) => (
            <DropdownMenuRadioItem key={org?.id ?? ""} value={org?.id ?? ""}>
              {org && <OrgMark org={org} />}
              <span className="min-w-0 flex-1 truncate">
                {org?.name ?? words.all}
              </span>
              <span className="text-muted-foreground">
                {(org ? org.yours : total) || ""}
              </span>
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

// One line for an organization that could not be read, with the rest of
// the list shown under it.
export function OrgUnread({
  line,
  retry,
  retryName,
  onRetry,
}: {
  line: string;
  retry: string;
  // The button's name where several stand at once.
  retryName?: string;
  onRetry: () => void;
}) {
  return (
    <div
      role="status"
      className="flex items-center gap-2 rounded-lg border px-3 py-1.5 text-xs text-muted-foreground"
    >
      <TriangleAlertIcon aria-hidden className="size-4 shrink-0 text-warn" />
      <span className="min-w-0 flex-1 break-words">{line}</span>
      <Button
        variant="ghost"
        size="xs"
        aria-label={retryName}
        onClick={onRetry}
      >
        {retry}
      </Button>
    </div>
  );
}
