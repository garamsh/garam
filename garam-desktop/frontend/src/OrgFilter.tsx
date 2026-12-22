import { UnreadDot } from "@garam/design/components/unread-dot";
import { orgColor } from "@garam/design/lib/org-color";
import { Button } from "@garam/design/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import { ChevronDownIcon, TriangleAlertIcon } from "lucide-react";

import { useLanguage, useT } from "./i18n";
import { objectParticle } from "./josa";

export interface FilteredOrg {
  id: string;
  name: string;
  // What waits for the person there.
  yours: number;
}

// Above this many, the organizations are one button's menu.
const CHIPS = 4;

export const Mark = ({ org }: { org: { id: string; name: string } }) => (
  <span
    aria-hidden
    className={`flex size-3.5 shrink-0 items-center justify-center rounded-sm text-badge font-semibold uppercase ${orgColor(org.id)}`}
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
  menu = false,
  unseen,
}: {
  orgs: FilteredOrg[];
  total: number;
  only: string | undefined;
  choose: (org: string | undefined) => void;
  menu?: boolean;
  // Says what is unread in the organizations the choice leaves out.
  unseen?: string;
}) {
  const t = useT();
  if (orgs.length === 0) return null;
  const chosen = orgs.find((one) => one.id === only);
  if (!menu && orgs.length <= CHIPS)
    return (
      <div
        role="group"
        aria-label={t("inbox.orgFilter")}
        className="flex flex-wrap gap-2"
      >
        {[undefined, ...orgs].map((org) => (
          <Button
            key={org?.id ?? ""}
            size="sm"
            variant={only === org?.id ? "secondary" : "outline"}
            className="min-w-0 rounded-full"
            aria-pressed={only === org?.id}
            onClick={() => choose(org?.id)}
          >
            {org && <Mark org={org} />}
            <span className="truncate">
              {org ? org.name : t("inbox.orgAllShort")}
            </span>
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
          {chosen && <Mark org={chosen} />}
          <span className="truncate">{chosen?.name ?? t("inbox.orgAll")}</span>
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
              {org && <Mark org={org} />}
              <span className="min-w-0 flex-1 truncate">
                {org?.name ?? t("inbox.orgAll")}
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
  name,
  retry,
}: {
  name: string;
  retry: () => void;
}) {
  const t = useT();
  const { spoken } = useLanguage();
  return (
    <div
      role="status"
      className="flex items-center gap-2 rounded-lg border px-3 py-1.5 text-xs text-muted-foreground"
    >
      <TriangleAlertIcon aria-hidden className="size-4 shrink-0 text-warn" />
      <span className="min-w-0 flex-1 truncate">
        {t("inbox.orgUnread", {
          // Korean marks the name as the object, by how it ends.
          name: spoken === "ko" ? name + objectParticle(name) : name,
        })}
      </span>
      <Button variant="ghost" size="xs" onClick={retry}>
        {t("inbox.tryAgain")}
      </Button>
    </div>
  );
}
