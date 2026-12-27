import { CheckIcon } from "lucide-react";
import { type ReactNode, useRef, useState } from "react";

import { cn } from "../lib/class-names";
import { SkillDialog } from "./dialog";
import { useEnv } from "./env";
import type { AddTo, Bots, LibraryBot, LibraryOrg } from "./library-port";

// Which of the choices is taken.
type Choice =
  { of: "bots"; all: boolean } | { of: "org"; org: string; all: boolean };

const same = (a: Choice | undefined, b: Choice) =>
  !!a &&
  a.of === b.of &&
  a.all === b.all &&
  (a.of === "bots" || (b.of === "org" && a.org === b.org));

const toggled = (list: string[], id: string) =>
  list.includes(id) ? list.filter((one) => one !== id) : [...list, id];

function Option({
  checked,
  choose,
  count,
  children,
}: {
  checked: boolean;
  choose: () => void;
  count?: number;
  children: ReactNode;
}) {
  return (
    <label className="flex h-11 shrink-0 cursor-pointer items-center gap-3 rounded-row px-3 text-name max-md:h-12 max-md:text-base has-checked:bg-muted">
      <input
        type="radio"
        name="skill-who"
        checked={checked}
        onChange={choose}
        className="size-4.5 shrink-0 appearance-none rounded-full border border-muted-foreground bg-background outline-none checked:border-6 checked:border-foreground focus-visible:ring-3 focus-visible:ring-ring/50"
      />
      <span className="min-w-0 flex-1 truncate">{children}</span>
      {count !== undefined && (
        <span className="text-xs text-muted-foreground tabular-nums">
          {count}
        </span>
      )}
    </label>
  );
}

function Chips({
  of,
  picked,
  toggle,
}: {
  of: { id: string; name: string }[];
  picked: string[];
  toggle: (id: string) => void;
}) {
  return (
    <div className="flex flex-wrap gap-1.5 pt-2 pr-3 pb-1 pl-10">
      {of.map((one) => {
        const on = picked.includes(one.id);
        return (
          <button
            key={one.id}
            type="button"
            aria-pressed={on}
            onClick={() => toggle(one.id)}
            className={cn(
              "flex h-8 max-w-full items-center gap-1.5 rounded-full border px-3 text-sm max-md:h-10 max-md:text-name outline-none focus-visible:ring-3 focus-visible:ring-ring/50",
              on && "border-transparent bg-primary text-primary-foreground",
            )}
          >
            {on && <CheckIcon aria-hidden className="size-3.5 shrink-0" />}
            <span className="truncate">{one.name}</span>
          </button>
        );
      })}
    </div>
  );
}

// "Who uses it?": the person's bots, and the organizations they may
// apply a skill of. It opens with what `now` names.
export function AddDialog({
  bots,
  orgs,
  now,
  action,
  unchecked,
  failure,
  run,
  close,
  late,
}: {
  // Absent where the app keeps no skills of the person's own.
  bots?: LibraryBot[];
  orgs: LibraryOrg[];
  now?: Bots;
  action: string;
  // Whether the text is one garam checked none of.
  unchecked?: boolean;
  // Why the bots or the organizations could not be read.
  failure?: string;
  run: (to: AddTo) => Promise<unknown>;
  // "moved" where the text is no longer what was shown.
  close: (done?: "added" | "moved") => void;
  late: () => void;
}) {
  const { t, stale } = useEnv();
  const [choice, setChoice] = useState<Choice | undefined>(
    now === undefined ? undefined : { of: "bots", all: now === "all" },
  );
  const [picked, setPicked] = useState<string[]>(Array.isArray(now) ? now : []);
  const moved = useRef(false);
  const to = (): AddTo | undefined => {
    if (!choice) return undefined;
    if (choice.of === "bots") {
      if (choice.all) return { bots: "all" };
      // Changing who uses it may leave no bot.
      if (picked.length || now !== undefined) return { bots: picked };
      return undefined;
    }
    if (choice.all) return { org: choice.org, target: { all: true } };
    if (picked.length) return { org: choice.org, target: { teams: picked } };
    return undefined;
  };
  const take = (next: Choice) => {
    if (!same(choice, next)) setPicked([]);
    setChoice(next);
  };
  const option = (next: Choice, label: string, count?: number) => (
    <Option
      checked={same(choice, next)}
      choose={() => take(next)}
      count={count}
    >
      {label}
    </Option>
  );
  const section = (label: string, children: ReactNode) => (
    <fieldset className="flex min-w-0 flex-col">
      <legend className="mb-1.5 text-xs font-medium text-muted-foreground">
        {label}
      </legend>
      {children}
    </fieldset>
  );
  return (
    <SkillDialog
      narrow
      title={t("library.who")}
      action={action}
      complete={to() !== undefined}
      run={() =>
        run(to() as AddTo).catch((error: unknown) => {
          if (!stale(error)) throw error;
          moved.current = true;
        })
      }
      close={(done) =>
        close(done ? (moved.current ? "moved" : "added") : undefined)
      }
      late={late}
    >
      {unchecked && (
        <p className="text-sm text-muted-foreground">
          {t("library.unchecked")}
        </p>
      )}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      {bots &&
        section(
          t("library.who.mine"),
          <>
            {option(
              { of: "bots", all: true },
              t("library.who.allBots"),
              bots.length,
            )}
            {option({ of: "bots", all: false }, t("library.who.someBots"))}
            {choice?.of === "bots" && !choice.all && (
              <Chips
                of={bots}
                picked={picked}
                toggle={(id) => setPicked(toggled(picked, id))}
              />
            )}
          </>,
        )}
      {orgs.map((org) => {
        const here = choice?.of === "org" && choice.org === org.id;
        return (
          <div key={org.id}>
            {section(
              t("library.who.org", { org: org.name }),
              <>
                {option(
                  { of: "org", org: org.id, all: true },
                  t("library.who.allBots"),
                  org.bots,
                )}
                {!!org.teams.length &&
                  option(
                    { of: "org", org: org.id, all: false },
                    t("library.who.someTeams"),
                  )}
                {here && !choice.all && (
                  <Chips
                    of={org.teams}
                    picked={picked}
                    toggle={(id) => setPicked(toggled(picked, id))}
                  />
                )}
              </>,
            )}
            {here && (
              <p className="pt-2 text-xs text-muted-foreground">
                {t("library.who.told")}
              </p>
            )}
          </div>
        );
      })}
    </SkillDialog>
  );
}
