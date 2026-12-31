import { PlusIcon } from "lucide-react";
import { type ReactNode, useId, useState } from "react";

import { Button } from "../ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "../ui/dropdown-menu";
import { Input } from "../ui/input";
import { Textarea } from "../ui/textarea";
import { type Locale, ROLES, roleOf } from "./catalog";
import { chooseRole, instructionsOf, nameOf, type RoleDraft } from "./draft";

// The words the form draws beside the roles' own, from the app's
// messages.
export interface RoleFormWords {
  role: string;
  change: string;
  name: string;
  instructions: string;
  instructionsHint: string;
  connectors: string;
  suggested: string;
  skills: string;
  automation: string;
  add: string;
  addConnector: string;
  addSkill: string;
}

// A thing a bot may be given. With no `checked` it cannot be selected,
// and `trailing` says what to do first.
export interface Choice {
  id: string;
  name: string;
  line: string;
  // A second line under `line`.
  note?: string;
  checked?: boolean;
  trailing?: ReactNode;
}

// What the app offers of one kind: the rows shown, and what Add lists.
export interface Choices {
  rows: Choice[];
  more: { id: string; name: string }[];
  toggle: (id: string, on: boolean) => void;
}

// A bordered form whose rows each have their name in a column.
export function FormSheet({ children }: { children: ReactNode }) {
  return (
    <div className="@container rounded-xl border bg-card">
      <div className="divide-y">{children}</div>
    </div>
  );
}

export function FormRow({
  label,
  htmlFor,
  disabled,
  children,
}: {
  label?: string;
  // The one control the row's name is the label of.
  htmlFor?: string;
  disabled?: boolean;
  children: ReactNode;
}) {
  const Name = htmlFor ? "label" : "span";
  return (
    <div className="grid gap-x-5 gap-y-1 px-5 py-3.5 @xl:grid-cols-[8rem_minmax(0,1fr)]">
      <Name
        htmlFor={htmlFor}
        className="text-sm leading-8 text-muted-foreground"
      >
        {label}
      </Name>
      <fieldset
        disabled={disabled}
        className="flex min-w-0 flex-col items-start justify-center gap-2"
      >
        {children}
      </fieldset>
    </div>
  );
}

function RoleCards({
  locale,
  label,
  chosen,
  choose,
}: {
  locale: Locale;
  label: string;
  chosen: RoleDraft["role"];
  choose: (role: NonNullable<RoleDraft["role"]>) => void;
}) {
  const group = useId();
  return (
    <div
      role="radiogroup"
      aria-label={label}
      className="grid w-full max-w-[62.5rem] gap-2 @xl:grid-cols-2 @3xl:grid-cols-3"
    >
      {ROLES.map((role) => (
        <label
          key={role.key}
          className="relative flex cursor-pointer flex-col rounded-lg border py-3 pr-3.5 pl-10.5 text-sm has-checked:border-foreground has-focus-visible:ring-3 has-focus-visible:ring-ring/50"
        >
          <input
            type="radio"
            name={group}
            checked={chosen === role.key}
            onChange={() => choose(role.key)}
            // The one chosen already folds the cards again.
            onClick={() => chosen === role.key && choose(role.key)}
            className="absolute top-3.5 left-3.5 size-4 appearance-none rounded-full border border-input checked:border-[5px] checked:border-foreground"
          />
          <span className="font-semibold">{role.name[locale]}</span>
          <span className="text-muted-foreground">{role.line[locale]}</span>
        </label>
      ))}
    </div>
  );
}

function ChoiceRows({ choices }: { choices: Choices }) {
  if (!choices.rows.length) return null;
  return (
    <ul className="w-full max-w-[62.5rem] divide-y rounded-lg border">
      {choices.rows.map((one) => (
        <li
          key={one.id}
          className="grid min-h-11 grid-cols-[1rem_minmax(0,1fr)_auto] items-center gap-x-3 py-1 pr-2.5 pl-3.5 text-sm @2xl:grid-cols-[1rem_11.875rem_minmax(0,1fr)_auto]"
        >
          {one.checked === undefined ? (
            <span />
          ) : (
            <input
              type="checkbox"
              aria-label={one.name}
              checked={one.checked}
              onChange={(event) => choices.toggle(one.id, event.target.checked)}
              className="size-4 accent-primary"
            />
          )}
          <span className="truncate font-[550]">{one.name}</span>
          <span className="col-start-2 row-start-2 text-muted-foreground @2xl:col-start-auto @2xl:row-start-auto">
            {one.line}
            {one.note && <span className="block">{one.note}</span>}
          </span>
          <span className="col-start-3 row-start-1 @2xl:col-start-auto @2xl:row-start-auto">
            {one.trailing}
          </span>
        </li>
      ))}
    </ul>
  );
}

function AddMenu({
  label,
  named,
  choices,
}: {
  label: string;
  named: string;
  choices: Choices;
}) {
  if (!choices.more.length) return null;
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          type="button"
          variant="outline"
          aria-label={named}
          className="px-3 text-muted-foreground"
        >
          <PlusIcon aria-hidden />
          {label}
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start">
        {choices.more.map((one) => (
          <DropdownMenuItem
            key={one.id}
            onSelect={() => choices.toggle(one.id, true)}
          >
            {one.name}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

const offers = (choices?: Choices): choices is Choices =>
  !!choices && (choices.rows.length > 0 || choices.more.length > 0);

// The form a bot is made on: the roles first, and once one is chosen the
// cards fold to a line and the rest follows. An app that may not give a
// kind of thing hands none of it, and its row is not drawn.
export function RoleForm({
  locale,
  words,
  draft,
  change,
  connectors,
  skills,
  automation = false,
  automationNote,
  nameError,
  afterName,
  children,
  form,
  locked,
}: {
  locale: Locale;
  words: RoleFormWords;
  draft: RoleDraft;
  change: (draft: RoleDraft) => void;
  connectors?: Choices;
  skills?: Choices;
  // Whether the app can make the automation a role offers.
  automation?: boolean;
  // What selecting it would allow it to do, where anything.
  automationNote?: string;
  nameError?: string;
  // Rows of the app's own: under the name, and at the end.
  afterName?: ReactNode;
  children?: ReactNode;
  // The form that the name's field submits on Enter.
  form?: string;
  // What the role chose and the person wrote can no longer change.
  locked?: boolean;
}) {
  const id = useId();
  const role = roleOf(draft.role);
  const [open, setOpen] = useState(false);
  const folded = role && !open;
  const offered = automation ? role?.automation : undefined;
  return (
    <FormSheet>
      <FormRow label={words.role} disabled={locked}>
        {folded ? (
          <p className="flex min-h-8 flex-wrap items-center gap-x-3 text-sm">
            <span className="font-semibold">{role.name[locale]}</span>
            <span className="text-muted-foreground">{role.line[locale]}</span>
            <button
              type="button"
              onClick={() => setOpen(true)}
              className="font-medium underline underline-offset-3"
            >
              {words.change}
            </button>
          </p>
        ) : (
          <RoleCards
            locale={locale}
            label={words.role}
            chosen={draft.role}
            choose={(key) => {
              change(chooseRole(draft, key));
              setOpen(false);
            }}
          />
        )}
      </FormRow>
      {role && (
        <>
          <FormRow label={words.name} htmlFor={`${id}-name`} disabled={locked}>
            <Input
              id={`${id}-name`}
              form={form}
              value={nameOf(draft, locale)}
              onChange={(event) =>
                change({ ...draft, name: event.target.value })
              }
              aria-invalid={nameError ? true : undefined}
              aria-describedby={nameError ? `${id}-nameError` : undefined}
              className="h-9 max-w-60"
            />
            {nameError && (
              <p id={`${id}-nameError`} className="text-sm text-danger">
                {nameError}
              </p>
            )}
          </FormRow>
          {afterName}
          <FormRow
            label={words.instructions}
            htmlFor={`${id}-instructions`}
            disabled={locked}
          >
            <Textarea
              id={`${id}-instructions`}
              value={instructionsOf(draft, locale)}
              onChange={(event) =>
                change({ ...draft, instructions: event.target.value })
              }
              placeholder={words.instructionsHint}
              className="min-h-23 max-w-[62.5rem]"
            />
          </FormRow>
          {offers(connectors) && (
            <FormRow label={words.connectors} disabled={locked}>
              {role.connectors.length > 0 && (
                <p className="text-sm text-muted-foreground">
                  {words.suggested}
                </p>
              )}
              <ChoiceRows choices={connectors} />
              <AddMenu
                label={words.add}
                named={words.addConnector}
                choices={connectors}
              />
            </FormRow>
          )}
          {offers(skills) && (
            <FormRow label={words.skills} disabled={locked}>
              <ChoiceRows choices={skills} />
              <AddMenu
                label={words.add}
                named={words.addSkill}
                choices={skills}
              />
            </FormRow>
          )}
          {offered && (
            <FormRow label={words.automation} disabled={locked}>
              <ChoiceRows
                choices={{
                  rows: [
                    {
                      id: "automation",
                      name: offered.when[locale],
                      line: offered.task[locale],
                      note: automationNote,
                      checked: draft.automation,
                    },
                  ],
                  more: [],
                  toggle: (_, on) => change({ ...draft, automation: on }),
                }}
              />
            </FormRow>
          )}
          {children}
        </>
      )}
    </FormSheet>
  );
}
