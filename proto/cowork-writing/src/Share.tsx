import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@garam/design/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import { CheckIcon, ChevronDownIcon, LinkIcon, UsersIcon } from "lucide-react";
import { useState } from "react";

import { useT } from "./i18n";
import {
  childrenOf,
  type Grant,
  grantsOf,
  ME,
  type Page,
  PEOPLE,
  type Role,
  ROLES,
  type State,
  TEAMS,
} from "./model";
import { Face, useName } from "./People";
import { Shut } from "./Shut";
import { useStore } from "./store";

// The pages below a page, all the way down.
const below = (state: State, id: string): number =>
  childrenOf(state, id).reduce((n, c) => n + 1 + below(state, c.id), 0);

// Who a page's grants reach, in a word for the Share button: the whole
// organization, or how many.
export function useShareSummary(page: Page) {
  const { t } = useT();
  const { state } = useStore();
  const { grants, from } = grantsOf(state, page);
  if (!from || !from.restricted)
    return grants.length
      ? t("share.everyonePlus", { n: grants.length })
      : t("share.everyone");
  return t("share.count", { n: grants.length + 1 });
}

function useLabel() {
  const { lang } = useT();
  const name = useName();
  return (who: string) =>
    TEAMS.find((x) => x.id === who)?.name[lang] ?? name(who);
}

// A role as words, for one who may not change it.
function RoleText({ role }: { role: Role }) {
  const { t } = useT();
  return (
    <span className="px-2 text-sm text-muted-foreground">
      {t(`role.${role}`)}
    </span>
  );
}

function RolePick({
  role,
  set,
  remove,
}: {
  role: Role;
  set: (r: Role) => void;
  remove?: () => void;
}) {
  const { t } = useT();
  return (
    <DropdownMenu>
      <DropdownMenuTrigger className="flex h-8 items-center gap-1 rounded px-2 text-sm text-muted-foreground hover:bg-muted touch:h-11">
        {t(`role.${role}`)}
        <ChevronDownIcon className="size-3.5" />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-auto min-w-40">
        {ROLES.map((r) => (
          <DropdownMenuItem key={r} onSelect={() => set(r)}>
            {t(`role.${r}`)}
            {r === role && <CheckIcon className="ml-auto size-4" />}
          </DropdownMenuItem>
        ))}
        {remove && (
          <>
            <DropdownMenuSeparator />
            <DropdownMenuItem variant="destructive" onSelect={remove}>
              {t("share.remove")}
            </DropdownMenuItem>
          </>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

// One Share for a page: whom it reaches and with which of four roles.
// The first line is what the page takes from above; a grant added
// here gives the page grants of its own, marked so, until "same as
// above" drops them. People, bots and teams take the same rules.
export function ShareDialog({
  page,
  open,
  close,
  closed,
  role,
}: {
  page: Page;
  open: boolean;
  close: () => void;
  // Where the focus goes once the dialog has closed.
  closed: () => void;
  // The viewer's role on the page, as the screen shows it.
  role: Role | null;
}) {
  const { t } = useT();
  const { state, act } = useStore();
  const label = useLabel();
  const [query, setQuery] = useState("");
  const { grants, from } = grantsOf(state, page);
  const own = from?.id === page.id;
  // Only a manager changes who reaches the page; anyone else reads the
  // list as words, with nothing that opens.
  const manages = role === "manage";
  const restricted = !!from?.restricted;
  const parentTitle = (p: Page | null) => (p ? p.title || t("untitled") : "");
  const reach = below(state, page.id);

  const write = (next: Grant[], narrow = restricted) =>
    act.setShare(page.id, next, narrow);
  const add = (who: string) => {
    setQuery("");
    if (grants.some((g) => g.who === who)) return;
    write([...grants, { who, role: "edit" }]);
  };
  const candidates = [
    ...PEOPLE.filter((p) => p.id !== ME).map((p) => p.id),
    ...TEAMS.map((x) => x.id),
  ].filter(
    (id) =>
      !grants.some((g) => g.who === id) &&
      (!query.trim() ||
        label(id).toLowerCase().includes(query.trim().toLowerCase())),
  );

  return (
    <Dialog open={open} onOpenChange={(o) => !o && close()}>
      <DialogContent
        className="sm:max-w-md"
        showCloseButton={false}
        onCloseAutoFocus={(e) => {
          e.preventDefault();
          closed();
        }}
      >
        <Shut />
        <DialogHeader>
          <DialogTitle>
            {t("share.title", { page: page.title || t("untitled") })}
          </DialogTitle>
          <DialogDescription className="sr-only">
            {t("share.about")}
          </DialogDescription>
        </DialogHeader>

        {manages ? (
          <div className="relative">
            <input
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder={t("share.add")}
              aria-label={t("share.add")}
              className="h-9 w-full rounded-md bg-muted/60 px-3 touch:h-11 text-sm outline-none focus:ring-2 focus:ring-ring/40"
            />
            {query && candidates.length > 0 && (
              <ul className="absolute inset-x-0 top-10 z-10 rounded-md bg-popover p-1 shadow-md ring-1 ring-foreground/10">
                {candidates.map((id) => (
                  <li key={id}>
                    <button
                      type="button"
                      onClick={() => add(id)}
                      className="flex h-8 w-full items-center gap-2 rounded px-2 text-left text-sm hover:bg-muted touch:h-11"
                    >
                      {TEAMS.some((x) => x.id === id) ? (
                        <UsersIcon className="size-4" />
                      ) : (
                        <Face id={id} />
                      )}
                      {label(id)}
                    </button>
                  </li>
                ))}
              </ul>
            )}
          </div>
        ) : (
          <p className="text-sm text-muted-foreground">
            {t("share.onlyManage")}
          </p>
        )}

        <ul className="flex flex-col gap-0.5">
          <li className="flex items-center gap-2 py-1 text-sm">
            <UsersIcon className="size-[18px] text-muted-foreground" />
            <span className="flex-1">
              {restricted ? t("share.restrictedHere") : t("share.org")}
              <span className="block text-xs text-muted-foreground">
                {own
                  ? restricted
                    ? t("share.narrowed")
                    : t("share.orgDefault")
                  : from
                    ? t("share.inherited", { page: parentTitle(from) })
                    : t("share.orgDefault")}
                {" · "}
                {t("share.orgDefaultWhere")}
              </span>
            </span>
            {!restricted &&
              (manages ? (
                <RolePick
                  role={from?.orgRole ?? state.orgDefault}
                  set={(r) => act.setOrgRole(page.id, r)}
                />
              ) : (
                <RoleText role={from?.orgRole ?? state.orgDefault} />
              ))}
          </li>
          <li className="flex items-center gap-2 py-1 text-sm">
            <Face id={ME} />
            <span className="flex-1">{label(ME)}</span>
            <span className="px-2 text-sm text-muted-foreground">
              {t("role.manage")}
            </span>
          </li>
          {grants.map((g) => (
            <li key={g.who} className="flex items-center gap-2 py-1 text-sm">
              {TEAMS.some((x) => x.id === g.who) ? (
                <UsersIcon className="size-[18px] text-muted-foreground" />
              ) : (
                <Face id={g.who} />
              )}
              <span className="flex-1">
                {label(g.who)}
                {!own && (
                  <span className="block text-xs text-muted-foreground">
                    {t("share.inherited", { page: parentTitle(from) })}
                  </span>
                )}
                {own && reach > 0 && (
                  <span className="block text-xs text-muted-foreground">
                    {t("share.reach", { n: reach })}
                  </span>
                )}
              </span>
              {manages ? (
                <RolePick
                  role={g.role}
                  set={(role) =>
                    write(
                      grants.map((x) => (x.who === g.who ? { ...x, role } : x)),
                    )
                  }
                  remove={() => write(grants.filter((x) => x.who !== g.who))}
                />
              ) : (
                <RoleText role={g.role} />
              )}
            </li>
          ))}
        </ul>

        {manages && (
          <div className="flex flex-col gap-2 border-t pt-3 text-sm">
            <label className="flex min-h-7 items-center gap-2 touch:min-h-11">
              <input
                type="checkbox"
                checked={own && restricted}
                onChange={(e) => write(grants, e.target.checked)}
                className="size-4 accent-primary"
              />
              <span className="flex-1">
                {t("share.restrict")}
                <span className="block text-xs text-muted-foreground">
                  {t("share.restrictAbout")}
                </span>
              </span>
            </label>
            <label className="flex min-h-7 items-center gap-2 touch:min-h-11">
              <input
                type="checkbox"
                checked={!!page.publicLink}
                onChange={(e) => act.setPublicLink(page.id, e.target.checked)}
                className="size-4 accent-primary"
              />
              <span className="flex flex-1 items-center gap-1.5">
                <LinkIcon className="size-3.5" />
                {t("share.publicLink")}
              </span>
            </label>
            {own && (
              <button
                type="button"
                onClick={() => act.setShare(page.id, undefined)}
                className="flex h-8 items-center self-start rounded px-1.5 text-muted-foreground hover:bg-muted touch:h-11"
              >
                {t("share.sameAsAbove")}
              </button>
            )}
          </div>
        )}
      </DialogContent>
    </Dialog>
  );
}
