import {
  ChevronDownIcon,
  ChevronRightIcon,
  MoreHorizontalIcon,
} from "lucide-react";
import { type ReactNode, useCallback, useState } from "react";

import { Rows } from "../components/rows-loading";
import { cn } from "../lib/class-names";
import { intlLocale } from "../lib/locale";
import { useRead } from "../skills/env";
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "../ui/alert-dialog";
import { Badge } from "../ui/badge";
import { Button } from "../ui/button";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "../ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "../ui/dropdown-menu";
import { Input } from "../ui/input";
import { changeNote } from "./change-note";
import { CodePanel } from "./code-panel";
import { Compared } from "./compared";
import { EffectMark } from "./effect";
import { useEnv } from "./env";
import { History } from "./history";
import { Unread } from "./unread";
import { targetLabel } from "./labels";
import {
  ACTION_GROUPS,
  actionGroup,
  type EditorNames,
  orderActions,
} from "./model";
import type {
  Effect,
  PermissionsPort,
  RuleBody,
  RuleDetail,
  RuleSays,
  RuleVersion,
} from "./port";
import { stamp } from "./stamp";

function Fact({ term, children }: { term: string; children: ReactNode }) {
  return (
    <div className="flex min-w-0 flex-1 flex-col gap-1 px-5 py-4">
      <dt className="text-sm text-muted-foreground">{term}</dt>
      <dd className="wrap-anywhere">{children}</dd>
    </div>
  );
}

// Who, where and when, as far as the rule's choices say them, or what
// the rule says where its current text is one they cannot say.
function Summary({
  body,
  says,
  names,
  current,
}: {
  body?: RuleBody;
  says?: RuleSays;
  names: EditorNames;
  current: string;
}) {
  const env = useEnv();
  const { t, label } = env;
  const code = (
    <span className="text-muted-foreground">{t("rules.view.codeRule")}</span>
  );
  const choices = body?.kind === "text" ? body.choices : undefined;
  const role =
    body?.kind === "role"
      ? body
      : !choices && says?.kind === "role"
        ? says
        : undefined;
  const list = (
    part: "who" | "where",
    open: "rules.anyone" | "rules.anywhere",
  ) =>
    !choices
      ? code
      : choices[part].length === 0
        ? t(open)
        : choices[part]
            .map((target) => targetLabel(env, names, part, target))
            .join(", ");
  return (
    <dl className="flex flex-col divide-y rounded-xl border bg-card md:flex-row md:divide-x md:divide-y-0">
      <Fact term={t("rules.who")}>
        {role ? role.subject : list("who", "rules.anyone")}
      </Fact>
      <Fact term={t("rules.where")}>
        {role ? role.over : list("where", "rules.anywhere")}
      </Fact>
      <Fact term={t("rules.when")}>
        {role
          ? t("rules.when.none")
          : !choices
            ? code
            : choices.when.length === 0
              ? t("rules.when.none")
              : choices.when
                  .map((one) => `${label("key", one.key)} = ${one.value}`)
                  .join(", ")}
      </Fact>
      <Fact term={t("rules.view.current")}>{current}</Fact>
    </dl>
  );
}

// The catalogue's actions by kind, saying which the rule names.
function Permissions({
  chosen,
  every,
  effect,
  actions,
  views,
}: {
  // The choice of table or code, at the end of the tools' row.
  views: ReactNode;
  chosen: readonly string[];
  // The rule names no action, so it holds them all.
  every: boolean;
  effect: Effect;
  actions: readonly string[];
}) {
  const { t, label } = useEnv();
  const [search, setSearch] = useState("");
  const [missing, setMissing] = useState(true);
  const [open, setOpen] = useState<ReadonlySet<string>>(new Set());
  const needle = search.trim().toLowerCase();
  const has = (action: string) => every || chosen.includes(action);
  const all = orderActions(actions);
  const groups = ACTION_GROUPS.map((group) => {
    const of = all.filter((action) => actionGroup(action) === group);
    const rows = of.filter(
      (action) =>
        (missing || has(action)) &&
        label("action", action).toLowerCase().includes(needle),
    );
    return { group, of, rows, named: of.filter(has) };
  }).filter((one) => one.rows.length > 0);
  // The kinds the rule touches come first.
  groups.sort(
    (a, b) => Number(a.named.length === 0) - Number(b.named.length === 0),
  );
  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center gap-3">
        <Input
          type="search"
          value={search}
          onChange={(event) => setSearch(event.target.value)}
          aria-label={t("rules.view.find")}
          placeholder={t("rules.view.find")}
          className="h-9 w-full md:w-96"
        />
        <label className="ml-auto flex cursor-pointer items-center gap-2 text-sm text-muted-foreground">
          <input
            type="checkbox"
            className="size-4 accent-primary"
            checked={missing}
            onChange={(event) => setMissing(event.target.checked)}
          />
          {t("rules.view.showMissing")}
        </label>
        {views}
      </div>
      <table className="w-full border-y text-sm">
        <thead className="bg-muted/40 text-muted-foreground">
          <tr className="h-10 border-b">
            <th className="px-3 text-left font-normal">
              {t("rules.view.kind")}
            </th>
            <th className="px-3 text-left font-normal">
              {t("rules.view.permission")}
            </th>
            <th className="w-32 px-3 text-left font-normal max-md:hidden">
              {t("rules.view.chosen")}
            </th>
          </tr>
        </thead>
        {groups.map(({ group, of, rows, named }) => {
          const shown = needle !== "" || open.has(group);
          return (
            <tbody key={group} className="border-b last:border-b-0">
              <tr className="h-10">
                <td className="px-3">
                  <button
                    type="button"
                    aria-expanded={shown}
                    onClick={() =>
                      setOpen((was) => {
                        const next = new Set(was);
                        if (!next.delete(group)) next.add(group);
                        return next;
                      })
                    }
                    className={cn(
                      "inline-flex min-h-8 cursor-pointer items-center gap-2 text-left outline-none focus-visible:ring-2 focus-visible:ring-ring",
                      named.length > 0
                        ? "font-semibold"
                        : "text-muted-foreground",
                    )}
                  >
                    {shown ? (
                      <ChevronDownIcon aria-hidden className="size-4" />
                    ) : (
                      <ChevronRightIcon aria-hidden className="size-4" />
                    )}
                    {t(`rules.group.${group}`)}
                  </button>
                </td>
                <td
                  className={cn(
                    "px-3",
                    named.length === 0 && "text-muted-foreground",
                  )}
                >
                  {named.length === 0
                    ? t("rules.view.missing")
                    : named.map((action) => label("action", action)).join(", ")}
                </td>
                <td className="px-3 text-muted-foreground max-md:hidden">
                  {t("rules.chosenOf", {
                    total: String(of.length),
                    chosen: String(named.length),
                  })}
                </td>
              </tr>
              {shown &&
                rows.map((action) => (
                  <tr key={action} className="h-8">
                    <td
                      className={cn(
                        "pr-3 pl-9",
                        !has(action) && "text-muted-foreground",
                      )}
                    >
                      {label("action", action)}
                    </td>
                    <td className="px-3" colSpan={2}>
                      {has(action) ? (
                        <EffectMark effect={effect} />
                      ) : (
                        <span className="text-muted-foreground">
                          {t("rules.view.missing")}
                        </span>
                      )}
                    </td>
                  </tr>
                ))}
            </tbody>
          );
        })}
      </table>
    </div>
  );
}

function Versions({
  detail,
  onUse,
}: {
  detail: RuleDetail;
  onUse: (version: number) => void;
}) {
  const env = useEnv();
  const { t } = env;
  const [picked, setPicked] = useState<number>();
  const [open, setOpen] = useState<RuleVersion>();
  const versions = [...detail.versions].sort((a, b) => b.version - a.version);
  const current = versions.find((one) => one.version === detail.current);
  const dated = versions.some((one) => one.at);
  const now = new Date();
  const locale = intlLocale(env.locale);
  const chosen = versions.find(
    (one) => one.version === picked && one.version !== detail.current,
  );
  return (
    <div className="flex flex-col gap-3">
      <div className="flex min-h-9 flex-wrap items-center gap-2">
        {chosen && (
          <>
            <span className="text-sm text-muted-foreground">
              {t("rules.view.selected", { version: String(chosen.version) })}
            </span>
            <Button variant="outline" size="lg" onClick={() => setOpen(chosen)}>
              {t("rules.view.compareWith", { version: String(detail.current) })}
            </Button>
            {detail.mayWrite && (
              <Button
                variant="outline"
                size="lg"
                onClick={() => onUse(chosen.version)}
              >
                {t("rules.view.useVersion")}
              </Button>
            )}
          </>
        )}
      </div>
      <table className="w-full border-y text-sm">
        <thead className="bg-muted/40 text-muted-foreground">
          <tr className="h-10 border-b">
            <th
              className="w-10 px-3"
              aria-label={t("rules.view.pickVersion")}
            />
            <th className="px-3 text-left font-normal">
              {t("rules.view.version")}
            </th>
            <th className="px-3 text-left font-normal max-md:hidden">
              {t("rules.view.change")}
            </th>
            <th className="px-3 text-left font-normal">
              {t("rules.view.author")}
            </th>
            {dated && (
              <th className="px-3 text-left font-normal max-md:hidden">
                {t("rules.view.written")}
              </th>
            )}
            <th className="w-24" />
          </tr>
        </thead>
        <tbody>
          {versions.map((one, at) => {
            const inUse = one.version === detail.current;
            return (
              <tr
                key={one.version}
                className={cn(
                  "h-10 border-b last:border-b-0",
                  picked === one.version && "bg-primary/5",
                )}
              >
                <td className="px-3">
                  <input
                    type="radio"
                    name="version"
                    aria-label={`v${one.version}`}
                    className="size-4 accent-primary"
                    checked={picked === one.version}
                    onChange={() => setPicked(one.version)}
                  />
                </td>
                <td className="px-3">
                  <span className="flex items-center gap-2 font-semibold">
                    v{one.version}
                    {inUse && !detail.rule.draft && (
                      <Badge variant="outline">{t("rules.view.inUse")}</Badge>
                    )}
                  </span>
                </td>
                <td className="px-3 wrap-anywhere max-md:hidden">
                  {changeNote(env, detail.names, one, versions[at + 1])}
                </td>
                <td className="px-3 text-muted-foreground">{one.author}</td>
                {dated && (
                  <td className="px-3 text-muted-foreground max-md:hidden">
                    {one.at && stamp(one.at, now, locale)}
                  </td>
                )}
                <td className="px-3">
                  <Button
                    variant="link"
                    aria-label={`${t(inUse ? "rules.view.open" : "rules.view.compare")} v${one.version}`}
                    onClick={() => setOpen(one)}
                  >
                    {t(inUse ? "rules.view.open" : "rules.view.compare")}
                  </Button>
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
      <Dialog open={!!open} onOpenChange={(on) => !on && setOpen(undefined)}>
        <DialogContent className="sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>v{open?.version}</DialogTitle>
          </DialogHeader>
          {open && <Compared version={open} base={current} />}
        </DialogContent>
      </Dialog>
    </div>
  );
}

type Asked =
  | { what: "activate" }
  | { what: "stop" }
  | { what: "delete" }
  | { what: "use"; version: number };

export const RULE_TABS = ["permissions", "versions", "history"] as const;

export type RuleTab = (typeof RULE_TABS)[number];

// A host that keeps the open tab in its address.
export type RuleTabsAddress = {
  shown: RuleTab;
  href: (tab: RuleTab) => string;
  show: (tab: RuleTab) => void;
};

// One rule: what it comes to, and the versions it has had.
export function RuleView({
  port,
  org,
  rule,
  back,
  edit,
  test,
  tabs,
}: {
  port: PermissionsPort;
  org: string;
  rule: string;
  // Back to the list, which a deletion goes to as well.
  back: () => void;
  edit: () => void;
  test: () => void;
  // Left out, the open tab is the screen's own.
  tabs?: RuleTabsAddress;
}) {
  const env = useEnv();
  const { t, why } = env;
  const load = useCallback(() => port.rule(org, rule), [port, org, rule]);
  const read = useRead(load, undefined, {
    org,
    screen: "permissions",
    id: rule,
  });
  const loadHistory = useCallback(
    async () => (await port.history?.(org, rule)) ?? null,
    [port, org, rule],
  );
  const history = useRead(loadHistory, undefined, {
    org,
    screen: "permissions",
    id: `${rule}/history`,
  });
  const [own, setOwn] = useState<RuleTab>("permissions");
  const [code, setCode] = useState(false);
  const [asked, setAsked] = useState<Asked>();
  const [failure, setFailure] = useState<string>();
  const detail = read.data;

  if (!detail) {
    return read.failure === undefined ? (
      <Rows label={t("rules.title")} />
    ) : (
      <p role="alert" className="text-sm text-danger">
        {t("rules.failed", { reason: why(read.failure) })}
      </p>
    );
  }

  // A rule something else wrote is stopped where it was made.
  const stoppable =
    !!port.stop &&
    detail.mayWrite &&
    !detail.rule.draft &&
    detail.rule.origin === undefined;
  const current = detail.versions.find((one) => one.version === detail.current);
  const body = current?.body;
  // Not shown to a caller who may not read the audit.
  const hasHistory =
    !!port.history &&
    history.data !== null &&
    (history.data !== undefined || history.failure !== undefined);
  // An address can ask for a history this caller has none of.
  const wanted = tabs?.shown ?? own;
  const tab =
    wanted === "history" && (!port.history || history.data === null)
      ? "permissions"
      : wanted;
  const run = async (what: Asked) => {
    setAsked(undefined);
    setFailure(undefined);
    try {
      if (what.what === "activate") await port.activate(org, rule);
      if (what.what === "stop") await port.stop?.(org, rule);
      if (what.what === "use") await port.use(org, rule, what.version);
      if (what.what === "delete") {
        await port.remove(org, rule);
        back();
        return;
      }
      read.reload();
      history.reload();
    } catch (error) {
      setFailure(why(error));
    }
  };
  const segment = (
    value: boolean,
    word: "rules.view.asTable" | "rules.view.asCode",
  ) => (
    <button
      type="button"
      aria-pressed={code === value}
      onClick={() => setCode(value)}
      className={cn(
        "min-h-8 cursor-pointer rounded-md px-4 text-sm outline-none focus-visible:ring-2 focus-visible:ring-ring",
        code === value ? "bg-accent font-semibold" : "text-muted-foreground",
      )}
    >
      {t(word)}
    </button>
  );
  const tabButton = (value: RuleTab, children: ReactNode) => {
    const look = cn(
      "-mb-px flex h-10 cursor-pointer items-center gap-2 border-b-2 border-transparent text-sm text-muted-foreground outline-none focus-visible:ring-2 focus-visible:ring-ring",
      tab === value && "border-foreground font-semibold text-foreground",
    );
    const current = tab === value ? "page" : undefined;
    if (!tabs) {
      return (
        <button
          type="button"
          aria-current={current}
          onClick={() => setOwn(value)}
          className={look}
        >
          {children}
        </button>
      );
    }
    return (
      <a
        href={tabs.href(value)}
        aria-current={current}
        // A press that asks for another window is the browser's.
        onClick={(event) => {
          if (event.metaKey || event.shiftKey || event.ctrlKey || event.altKey)
            return;
          event.preventDefault();
          tabs.show(value);
        }}
        className={look}
      >
        {children}
      </a>
    );
  };
  const views = (
    <div className="flex self-end rounded-lg border p-0.5">
      {segment(false, "rules.view.asTable")}
      {segment(true, "rules.view.asCode")}
    </div>
  );
  return (
    <section aria-label={detail.rule.name} className="flex flex-col gap-4">
      <header className="flex flex-col gap-1">
        <Button variant="link" className="self-start px-0" onClick={back}>
          {t("rules.view.crumb")}
        </Button>
        <div className="flex min-h-11 flex-wrap items-center gap-3">
          <h1 className="screen-title wrap-anywhere">{detail.rule.name}</h1>
          <EffectMark effect={detail.rule.effect} />
          {detail.rule.draft && (
            <Badge variant="outline">{t("rules.draft")}</Badge>
          )}
          <div className="ml-auto flex flex-wrap items-center gap-2">
            {body?.kind === "text" && (
              <Button variant="outline" size="lg" onClick={test}>
                {t("rules.view.test")}
              </Button>
            )}
            {detail.rule.draft && detail.mayWrite && (
              <Button
                variant="outline"
                size="lg"
                onClick={() => setAsked({ what: "activate" })}
              >
                {t("rules.view.activate")}
              </Button>
            )}
            {/* A role is changed where it was given. */}
            {body?.kind === "text" && detail.mayWrite && (
              <Button size="lg" onClick={edit}>
                {t("rules.view.edit")}
              </Button>
            )}
            {(stoppable || detail.rule.removable) && (
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button
                    variant="ghost"
                    size="icon-lg"
                    aria-label={t("rules.view.more")}
                  >
                    <MoreHorizontalIcon />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  {stoppable && (
                    <DropdownMenuItem
                      onSelect={() => setAsked({ what: "stop" })}
                    >
                      {t("rules.view.stop")}
                    </DropdownMenuItem>
                  )}
                  {detail.rule.removable && (
                    <DropdownMenuItem
                      variant="destructive"
                      onSelect={() => setAsked({ what: "delete" })}
                    >
                      {t("rules.delete")}
                    </DropdownMenuItem>
                  )}
                </DropdownMenuContent>
              </DropdownMenu>
            )}
          </div>
        </div>
      </header>
      {failure && (
        <p role="alert" className="text-sm text-danger">
          {t("rules.view.failed", { reason: failure })}
        </p>
      )}
      <Unread names={detail.names} />
      <Summary
        body={body}
        says={detail.rule.says}
        names={detail.names}
        current={t(
          current?.at ? "rules.view.currentDated" : "rules.view.currentValue",
          {
            version: String(detail.current),
            author: current?.author ?? "",
            ...(current?.at && {
              at: stamp(current.at, new Date(), intlLocale(env.locale)),
            }),
          },
        )}
      />
      <nav aria-label={detail.rule.name} className="flex gap-8 border-b">
        {tabButton("permissions", t("rules.view.tab.permissions"))}
        {tabButton(
          "versions",
          <>
            {t("rules.view.tab.versions")}
            <span className="text-xs font-normal text-muted-foreground">
              {detail.versions.length}
            </span>
          </>,
        )}
        {hasHistory && tabButton("history", t("rules.view.tab.history"))}
      </nav>
      {tab === "history" && hasHistory && (
        <History
          detail={detail}
          first={history.data ?? undefined}
          failure={history.failure}
          older={async (page) =>
            (await port.history?.(org, rule, page)) ?? null
          }
        />
      )}
      {tab === "versions" && (
        <Versions
          detail={detail}
          onUse={(version) => setAsked({ what: "use", version })}
        />
      )}
      {tab === "permissions" && body?.kind === "role" && (
        <p>
          {t("rules.view.role")}: {body.role}
        </p>
      )}
      {tab === "permissions" && body?.kind === "text" && (
        <>
          {code ? (
            <>
              {views}
              <CodePanel text={body.text} />
            </>
          ) : body.choices ? (
            <Permissions
              views={views}
              chosen={body.choices.actions}
              every={body.choices.actions.length === 0}
              effect={detail.rule.effect}
              actions={detail.names.actions}
            />
          ) : (
            <>
              {views}
              <p className="text-muted-foreground">
                {t("rules.view.codeRule")}
              </p>
            </>
          )}
        </>
      )}
      <AlertDialog
        open={!!asked}
        onOpenChange={(on) => !on && setAsked(undefined)}
      >
        <AlertDialogContent>
          {asked && (
            <>
              <AlertDialogHeader>
                <AlertDialogTitle>
                  {asked.what === "activate"
                    ? t("rules.view.activate.title")
                    : asked.what === "delete"
                      ? t("rules.view.delete.title", { name: detail.rule.name })
                      : asked.what === "stop"
                        ? t("rules.view.stop.title")
                        : t("rules.view.useVersion.title", {
                            version: String(asked.version),
                          })}
                </AlertDialogTitle>
                <AlertDialogDescription>
                  {t(
                    asked.what === "activate"
                      ? "rules.view.activate.body"
                      : asked.what === "delete"
                        ? "rules.delete.body"
                        : asked.what === "stop"
                          ? "rules.view.stop.body"
                          : "rules.view.useVersion.body",
                  )}
                </AlertDialogDescription>
              </AlertDialogHeader>
              <AlertDialogFooter>
                <AlertDialogCancel>
                  {t("rules.delete.cancel")}
                </AlertDialogCancel>
                <Button
                  variant={asked.what === "delete" ? "destructive" : "default"}
                  onClick={() => run(asked)}
                >
                  {t(
                    asked.what === "delete"
                      ? "rules.delete"
                      : asked.what === "stop"
                        ? "rules.view.stop"
                        : "rules.view.confirm",
                  )}
                </Button>
              </AlertDialogFooter>
            </>
          )}
        </AlertDialogContent>
      </AlertDialog>
    </section>
  );
}
