import { CheckIcon, ChevronDownIcon, LinkIcon, UsersIcon } from "lucide-react";
import { pageTitle } from "../tree/title";
import { useState, useEffect, useRef } from "react";

import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "../../ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "../../ui/dropdown-menu";
import { FLAT_SHADE } from "../env/design";
import { Face, useEnv, useName, useT } from "../env/env";
import type { MenuEntry } from "../page/more";
import { Shut } from "../page/shut";
import {
  type Grant,
  type Managers,
  type Page,
  type Role,
  ROLES,
} from "../port/model";
import { type Pages, below, grantsOf, narrowedAbove } from "../tree/tree";
import { ariaKeys } from "../../lib/keys";

function useLabel() {
  const { teams } = useEnv();
  const name = useName();
  return (who: string) => teams.find((x) => x.id === who)?.name ?? name(who);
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
  pageOnly,
}: {
  role: Role;
  set: (r: Role) => void;
  remove?: () => void;
  // A grant of one page alone is not one to manage by (ADR-0377).
  pageOnly?: boolean;
}) {
  const { t } = useT();
  const { shareRoles = ROLES } = useEnv();
  return (
    <DropdownMenu>
      <DropdownMenuTrigger className="flex h-8 items-center gap-1 rounded px-2 text-sm text-muted-foreground hover:bg-muted touch:h-11">
        {t(`role.${role}`)}
        <ChevronDownIcon className="size-3.5" />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-auto min-w-40">
        {shareRoles
          .filter((r) => !pageOnly || r !== "manage")
          .map((r) => (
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
  pages,
  orgDefault,
  owner,
  managers,
  told: tell,
  open,
  close,
  closed,
  role,
  setShare,
  setOrgRole,
  setPublicLink,
  restrictable = true,
  restrictionUnread,
  note,
  unread,
  extra = [],
}: {
  page: Page;
  // The pages the screen holds, which the page's grants are read from.
  pages: Pages;
  // The role a new member of the organization has where no page says
  // otherwise. Absent, there is no organization and no line for it.
  orgDefault?: Role;
  // The organization's owner, who manages every page.
  owner: string;
  // Who manages this page, read each time the window opens and again once
  // `of`, the sharing as the app last read it, changes. Where `read`
  // answers null nothing tells, and `owner` stands for it.
  managers?: { read: () => Promise<Managers | null>; of: unknown };
  // Told what `managers.read` answered for the page.
  told?: (page: string, who: string[] | null) => void;
  open: boolean;
  close: () => void;
  // Where the focus goes once the dialog has closed.
  closed: () => void;
  // The viewer's role on the page, as the screen shows it.
  role: Role | null;
  // Writes the page's own grants. `restricted` is said only where the
  // person changes whether those named alone reach the page; undefined
  // grants drop them ("same as above").
  setShare: (grants: Grant[] | undefined, restricted?: boolean) => void;
  // Absent, the organization's role is only read, and the public link
  // is left out.
  setOrgRole?: (role: Role) => void;
  setPublicLink?: (on: boolean) => void;
  // False where the app cannot narrow who a page reaches, nor go back
  // to what it takes from above.
  restrictable?: boolean;
  // True until the app has read whether the page is narrowed: that is
  // neither shown as a choice nor changed till then.
  restrictionUnread?: boolean;
  // What the app says sharing does, under the title.
  note?: string;
  // Present where the page's grants could not be read: it reads them
  // again, and until then nothing here writes.
  unread?: () => void;
  // Other ways the page goes out, such as its Markdown text or a file.
  // Each closes this window and opens its own.
  extra?: MenuEntry[];
}) {
  const { t } = useT();
  const { teams, people } = useEnv();
  const label = useLabel();
  const [query, setQuery] = useState("");
  const { grants, from } = grantsOf(pages, page);
  // null is nothing to tell; undefined is not read yet, which draws no
  // line rather than one that may be wrong.
  const [told, setTold] = useState<{ page: string; is: Managers | null }>();
  const read = useRef(managers?.read);
  const report = useRef(tell);
  useEffect(() => {
    read.current = managers?.read;
    report.current = tell;
  });
  const stamp = managers?.of;
  useEffect(() => {
    if (!open || !read.current) return;
    let current = true;
    read.current().then(
      (is) => {
        if (!current) return;
        setTold({ page: page.id, is });
        // Some of them are no basis for a count.
        report.current?.(page.id, is && !is.partial ? is.who : null);
      },
      () => current && setTold(undefined),
    );
    return () => {
      current = false;
    };
  }, [open, page.id, stamp]);
  const is = told?.page === page.id ? told.is : undefined;
  const fixed =
    !managers || is === null ? (owner ? [owner] : []) : (is?.who ?? []);
  // A manage grant has its own row already. One nobody names is left
  // out rather than drawn as its identifier.
  const managing = fixed.filter(
    (id) =>
      !grants.some((g) => g.who === id && g.role === "manage") &&
      [...people, ...teams].some((x) => x.id === id),
  );
  // Who manages the page has one line, whatever else they are granted.
  const listed = grants.filter(
    (g) => g.role === "manage" || !managing.includes(g.who),
  );
  const own = from?.id === page.id;
  // Only a manager changes who reaches the page; anyone else reads the
  // list as words, with nothing that opens.
  const manages = role === "manage" && !unread;
  // A public link and a copy of a personal page show a folder's words
  // alone. A share within the organization reaches all it holds.
  const onlyWords = (
    <p className="text-xs text-muted-foreground">{t("folder.shareNote")}</p>
  );
  const ownRestricted = own && !!from?.restricted;
  const narrowedBy = narrowedAbove(pages, page);
  const restricted = !!from?.restricted || !!narrowedBy;
  // The page above that the narrowing comes from, where this page does
  // not narrow by itself.
  const above = !ownRestricted && narrowedBy ? pages[narrowedBy] : undefined;
  const parentTitle = (p: Page | null) => (p ? pageTitle(p, t) : "");
  const reach = below(pages, page.id);

  const write = (next: Grant[]) => {
    // Manage taken back leaves the managers' line at once; the next read
    // says who still manages by their role.
    const dropped = grants
      .filter(
        (g) =>
          g.role === "manage" &&
          !next.some((n) => n.who === g.who && n.role === "manage"),
      )
      .map((g) => g.who);
    if (is && dropped.length) {
      const who = is.who.filter((id) => !dropped.includes(id));
      setTold({ page: page.id, is: { ...is, who } });
      report.current?.(page.id, is.partial ? null : who);
    }
    setShare(next);
  };
  const add = (who: string) => {
    setQuery("");
    write([...grants, { who, role: "edit" }]);
  };
  const candidates = [
    ...people.filter((p) => !fixed.includes(p.id)).map((p) => p.id),
    ...teams.map((x) => x.id),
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
        overlayClassName={FLAT_SHADE}
        onCloseAutoFocus={(e) => {
          e.preventDefault();
          closed();
        }}
      >
        <Shut />
        <DialogHeader>
          <DialogTitle>
            {t("share.title", { page: pageTitle(page, t) })}
          </DialogTitle>
          <DialogDescription className="sr-only">
            {t("share.about")}
          </DialogDescription>
          {note && <p className="text-xs text-muted-foreground">{note}</p>}
        </DialogHeader>

        {unread ? (
          <p role="alert" className="flex items-center gap-2 text-sm">
            <span className="flex-1 text-destructive">{t("share.unread")}</span>
            <button
              type="button"
              onClick={unread}
              className="h-8 rounded px-2 hover:bg-muted touch:h-11"
            >
              {t("save.retry")}
            </button>
          </p>
        ) : manages ? (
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
                      {teams.some((x) => x.id === id) ? (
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
          {orgDefault && (
            <li className="flex items-center gap-2 py-1 text-sm">
              <UsersIcon className="size-[18px] text-muted-foreground" />
              <span className="flex-1">
                {restricted ? t("share.restrictedHere") : t("share.org")}
                <span className="block text-xs text-muted-foreground">
                  {above
                    ? t("share.inherited", { page: parentTitle(above) })
                    : narrowedBy && !ownRestricted
                      ? t("share.narrowedAbove")
                      : own
                        ? restricted
                          ? t("share.narrowed")
                          : t("share.orgDefault")
                        : from
                          ? t("share.inherited", { page: parentTitle(from) })
                          : t("share.orgDefault")}
                  {", "}
                  {t("share.orgDefaultWhere")}
                </span>
              </span>
              {!restricted &&
                (manages && setOrgRole ? (
                  <RolePick
                    role={from?.orgRole ?? orgDefault}
                    set={setOrgRole}
                  />
                ) : (
                  <RoleText role={from?.orgRole ?? orgDefault} />
                ))}
            </li>
          )}
          {managing.map((id) => (
            <li
              key={`manages ${id}`}
              className="flex items-center gap-2 py-1 text-sm"
            >
              <Face id={id} />
              <span className="flex-1">{label(id)}</span>
              <span className="px-2 text-sm text-muted-foreground">
                {t("role.manage")}
              </span>
            </li>
          ))}
          {listed.map((g) => (
            <li key={g.who} className="flex items-center gap-2 py-1 text-sm">
              {teams.some((x) => x.id === g.who) ? (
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
                {own && reach > 0 && !g.pageOnly && (
                  <span className="block text-xs text-muted-foreground">
                    {t("share.reach", { n: reach })}
                  </span>
                )}
              </span>
              {manages ? (
                <RolePick
                  role={g.role}
                  pageOnly={g.pageOnly}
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

        {page.folder && orgDefault === undefined && onlyWords}
        {manages && (restrictable || setPublicLink) && (
          <div className="flex flex-col gap-2 border-t pt-3 text-sm">
            {restrictable && (
              <label className="flex min-h-7 items-center gap-2 touch:min-h-11">
                <input
                  type="checkbox"
                  checked={ownRestricted || !!narrowedBy}
                  // What a page above narrows is changed on that page.
                  disabled={
                    restrictionUnread || (!!narrowedBy && !ownRestricted)
                  }
                  onChange={(e) => setShare(grants, e.target.checked)}
                  className="size-4 accent-primary"
                />
                <span className="flex-1">
                  {t("share.restrict")}
                  <span className="block text-xs text-muted-foreground">
                    {t("share.restrictAbout")}
                  </span>
                </span>
              </label>
            )}
            {setPublicLink && (
              <label className="flex min-h-7 items-center gap-2 touch:min-h-11">
                <input
                  type="checkbox"
                  checked={!!page.publicLink}
                  onChange={(e) => setPublicLink(e.target.checked)}
                  className="size-4 accent-primary"
                />
                <span className="flex flex-1 items-center gap-1.5">
                  <LinkIcon className="size-3.5" />
                  {t("share.publicLink")}
                </span>
              </label>
            )}
            {page.folder &&
              orgDefault !== undefined &&
              setPublicLink &&
              onlyWords}
            {restrictable && own && (
              <button
                type="button"
                disabled={restrictionUnread}
                onClick={() => setShare(undefined)}
                className="flex h-8 items-center self-start rounded px-1.5 text-muted-foreground hover:bg-muted disabled:opacity-50 touch:h-11"
              >
                {t("share.sameAsAbove")}
              </button>
            )}
          </div>
        )}
        {extra.length > 0 && (
          <div className="flex flex-col border-t pt-3 text-sm">
            {extra.map((e) => (
              <button
                key={e.id}
                type="button"
                onClick={() => {
                  close();
                  e.run();
                }}
                {...(e.key && {
                  "aria-keyshortcuts": ariaKeys(
                    `Control+Alt+${e.key.toUpperCase()}`,
                  ),
                })}
                className="flex h-8 items-center self-start rounded px-1.5 text-muted-foreground hover:bg-muted hover:text-foreground touch:h-11"
              >
                {e.label}
              </button>
            ))}
          </div>
        )}
      </DialogContent>
    </Dialog>
  );
}
