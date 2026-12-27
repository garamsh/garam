import { SearchIcon } from "lucide-react";
import { useState } from "react";

import { cn } from "../lib/class-names";
import { Button } from "../ui/button";
import { Input } from "../ui/input";
import { useEnv } from "./env";
import {
  ACTION_GROUPS,
  actionGroup,
  addItem,
  orderActions,
  removeItem,
  type ActionGroup,
  type Picking,
} from "./model";

// The actions a rule is about: the kinds on the left, the kind's
// actions to tick on the right, and one search over them all.
export function Actions({
  actions,
  picking,
  asked,
  onPick,
}: {
  // Every action of the catalogue.
  actions: readonly string[];
  picking: Picking;
  asked: boolean;
  onPick: (picking: Picking) => void;
}) {
  const { t, label } = useEnv();
  const [group, setGroup] = useState<ActionGroup>();
  const [search, setSearch] = useState("");
  const chosen = picking.choices.actions;
  const ordered = orderActions(actions);
  const groups = ACTION_GROUPS.filter((one) =>
    actions.some((action) => actionGroup(action) === one),
  );
  // Opens on the first kind the rule names.
  const [first] = useState(() =>
    groups.find((one) => chosen.some((action) => actionGroup(action) === one)),
  );
  const at = group ?? first ?? groups[0];
  const needle = search.trim().toLowerCase();
  const shown = ordered.filter((action) =>
    needle
      ? label("action", action).toLowerCase().includes(needle)
      : actionGroup(action) === at,
  );
  const ticked = shown.filter((action) => chosen.includes(action)).length;

  const set = (list: string[], on: boolean) => {
    let next = picking;
    for (const action of list) {
      const index = next.choices.actions.indexOf(action);
      if (on && index < 0) next = addItem(next, "actions", action);
      if (!on && index >= 0) next = removeItem(next, "actions", index);
    }
    onPick(next);
  };

  return (
    <div className="flex min-w-0 flex-col gap-2">
      <div className="flex flex-col overflow-hidden rounded-xl border md:flex-row">
        <ul className="flex shrink-0 gap-1 overflow-x-auto border-b p-2 md:w-52 md:flex-col md:overflow-visible md:border-r md:border-b-0">
          {groups.map((one) => {
            const count = chosen.filter(
              (action) => actionGroup(action) === one,
            ).length;
            return (
              <li key={one}>
                <button
                  type="button"
                  aria-current={!needle && at === one ? "true" : undefined}
                  onClick={() => {
                    setGroup(one);
                    setSearch("");
                  }}
                  className={cn(
                    "flex min-h-9 w-full cursor-pointer items-center justify-between gap-3 rounded-md px-3 text-left whitespace-nowrap outline-none focus-visible:ring-2 focus-visible:ring-ring",
                    !needle && at === one && "bg-accent font-semibold",
                  )}
                >
                  {t(`rules.group.${one}`)}
                  {count > 0 && <span className="text-xs">{count}</span>}
                </button>
              </li>
            );
          })}
        </ul>
        <div className="min-w-0 flex-1 p-4">
          <div className="flex flex-wrap items-center gap-3">
            <div className="relative w-full md:w-80">
              <SearchIcon
                aria-hidden
                className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground"
              />
              <Input
                type="search"
                value={search}
                onChange={(event) => setSearch(event.target.value)}
                aria-label={t("rules.everyAction")}
                placeholder={t("rules.everyAction")}
                className="h-9 pl-9"
              />
            </div>
            <span className="ml-auto text-sm text-muted-foreground">
              {t("rules.chosenHere", {
                total: String(shown.length),
                chosen: String(ticked),
              })}
            </span>
            <Button
              type="button"
              variant="outline"
              disabled={shown.length === 0 || ticked === shown.length}
              onClick={() => set(shown, true)}
            >
              {t("rules.selectEvery")}
            </Button>
          </div>
          <ul className="mt-3 divide-y border-t">
            {shown.map((action) => (
              <li key={action}>
                <label className="flex min-h-10 cursor-pointer items-center gap-3">
                  <input
                    type="checkbox"
                    className="size-4 accent-primary"
                    checked={chosen.includes(action)}
                    onChange={(event) => set([action], event.target.checked)}
                  />
                  {label("action", action)}
                </label>
              </li>
            ))}
          </ul>
          {shown.length === 0 && (
            <p className="pt-3 text-muted-foreground">{t("rules.noneFound")}</p>
          )}
        </div>
      </div>
      {chosen.length === 0 && (
        <p
          aria-live="polite"
          className={
            picking.emptied.has("actions") &&
            (asked || !picking.untouched?.has("actions"))
              ? "text-sm text-danger"
              : "text-sm text-muted-foreground"
          }
        >
          {picking.emptied.has("actions")
            ? t("rules.pickOne")
            : t("rules.anything")}
        </p>
      )}
    </div>
  );
}
