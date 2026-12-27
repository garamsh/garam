import type { SortStore } from "@garam/design/cowork/collection/use-shown-sort";
import type { LayoutStore } from "@garam/design/cowork/folder/use-layout";
import type { WideStore } from "@garam/design/cowork/page/use-wide";
import { storedLanguage, spoken } from "../i18n";
import { coworkWordsEn } from "./messages.coworkUi.en";
import { coworkWordsKo } from "./messages.coworkUi.ko";
import { block } from "@garam/design/cowork/editor/blocks";
import {
  fromMarkdown,
  rereadMarkdown,
  toMarkdown,
} from "@garam/design/cowork/editor/markdown";
import type {
  Block,
  Kind,
  Page,
  PropDef,
  Role,
  Span,
  Value,
  Version,
  ViewSort,
  ViewType,
} from "@garam/design/cowork/port/model";
import type { CoworkPort, Named } from "@garam/design/cowork/port/port";

import {
  type CoworkSpace,
  ShareRole,
  type Sheet,
  type StoredPage,
  type PageSharing,
} from "../core/coworkCore";
import { answeredInTime } from "../core/tasks";

// The shared screens' one door to a space's pages (ADR-0370), over the
// core's bindings.

const KINDS: readonly string[] = [
  "text",
  "number",
  "checkbox",
  "date",
  "person",
  "people",
  "status",
  "select",
  "relation",
];

// The person's choices of how a page shows the pages inside, kept on
// this PC. A sheet has no list layout, so a list the person makes the
// page open with is kept here.
export interface ViewChoice {
  view?: "list";
  group?: string;
  dateProp?: string;
  columns?: string[];
}

const two = (n: number) => String(n).padStart(2, "0");

// A time as the core writes it, RFC 3339, in this PC's clock.
const toLocal = (at: string) => {
  if (!at.includes("T")) return at;
  const d = new Date(at);
  return `${d.getFullYear()}-${two(d.getMonth() + 1)}-${two(d.getDate())}T${two(d.getHours())}:${two(d.getMinutes())}`;
};
const toWire = (at: string) =>
  at.includes("T") ? new Date(at).toISOString() : at;

const isSpan = (v: unknown): v is Span =>
  typeof v === "object" && v !== null && "start" in v;

const span = (v: Span, time: (at: string) => string): Span => ({
  start: time(v.start),
  ...(v.end && { end: time(v.end) }),
});

export const propDefs = (
  sheet: Sheet | undefined,
  list: "properties" | "ownProperties" = "properties",
): PropDef[] =>
  (sheet?.[list] ?? []).map((d) => ({
    id: d.id,
    name: d.name,
    kind: KINDS.includes(d.kind) ? (d.kind as Kind) : "unknown",
    ...(d.options && {
      options: d.options.map((o) => ({ id: o.id, name: o.name })),
    }),
  }));

// The built-in properties the pages of a collection are listed by
// (ADR-0363): no sheet defines them, and their names are the app's.
export const BUILTINS = [
  { id: "status", kind: "status", name: "cowork.prop.status" },
  { id: "assignee", kind: "person", name: "cowork.prop.assignee" },
  { id: "due", kind: "date", name: "cowork.prop.due" },
] as const;

export const isBuiltin = (id: string) => BUILTINS.some((b) => b.id === id);

// The view a sheet says the page opens with. Every page is answered with
// a sheet, a table first where nobody wrote one, so that one says
// nothing.
const opensWith = (sheet: Sheet | undefined) => {
  const first = sheet?.views?.[0];
  if (!first || (first.id === "table" && !sheet?.properties?.length))
    return undefined;
  return first.layout as string as ViewType;
};

// The numbers a refused file is worded with.
const SAID = ["limit", "left", "returning", "returnsAt", "retryAfter"] as const;

// Gives an error the HTTP status and the code the screens tell a refusal
// by, which the core puts in its cause, and the numbers it says.
export const refused = (error: unknown): never => {
  if (error instanceof Error) {
    const { status, code, params } = (error.cause ?? {}) as {
      status?: unknown;
      code?: unknown;
      params?: Record<string, string>;
    };
    if (typeof status === "number") Object.assign(error, { status });
    if (typeof code === "string") Object.assign(error, { code });
    for (const name of SAID)
      if (params?.[name] !== undefined)
        Object.assign(error, { [name]: Number(params[name]) });
  }
  throw error;
};
const call = <T>(work: Promise<T>) => work.catch(refused);

const valuesOf = (stored: StoredPage): Record<string, Value> =>
  Object.fromEntries(
    Object.entries(stored.properties ?? {}).map(([id, v]) => [
      id,
      isSpan(v) ? span(v, toLocal) : (v as Value),
    ]),
  );

// A page with an assignee is a task (ADR-0377), which the tree and the
// search for a page leave out.
export const isTask = (page: Pick<Page, "values">) => !!page.values.assignee;

// How often an organization's open page is asked for new comments.
export const COMMENTS_POLL = 15_000;

// The pages that are neither a task nor under one.
export const withoutTasks = (pages: Page[]) => {
  const under = new Map(pages.map((page) => [page.id, page]));
  const ofTask = (page: Page | undefined): boolean =>
    !!page && (isTask(page) || ofTask(under.get(page.parent ?? "")));
  return pages.filter((page) => !ofTask(page));
};

// The pages that are neither a file under a page nor under one
// (ADR-0388 decision 4). A file at the top stays.
export const withoutFiles = (pages: Page[]) => {
  const under = new Map(pages.map((page) => [page.id, page]));
  const inFile = (page: Page | undefined): boolean =>
    !!page &&
    ((!!page.file && !!page.parent) || inFile(under.get(page.parent ?? "")));
  return pages.filter((page) => !inFile(page));
};

// The facts of a page a list sorts by, as the core names them.
const SORTS = {
  title: "title",
  changed: ".changed",
  type: ".type",
  size: ".size",
} as const;

const sortKey = (sort: ViewSort | undefined) =>
  sort && sort.by !== "order"
    ? {
        property: SORTS[sort.by],
        direction: sort.desc ? ("descending" as const) : ("ascending" as const),
      }
    : undefined;

export interface Port extends CoworkPort {
  // An organization's templates, a page from one, and one made of a
  // page (ADR-0436). The person's own space keeps none.
  templates: () => Promise<Page[]>;
  saveTemplate: (id: string) => Promise<Page>;
  startTemplate: (
    template: string,
    parent: string | null,
    after: string,
  ) => Promise<Page>;
  // Every page outside the trash, or in it, without its lines.
  all: (trashed?: boolean) => Promise<Page[]>;
  // Whether the space is known to keep folders, as the pages last read
  // outside the trash said; false before any were.
  folders: () => boolean;
  // The page as the core last answered it.
  stored: (id: string) => StoredPage | undefined;
  // Whom a block made here is by.
  viewer: () => string;
  // How a page shows the pages inside it on this PC.
  choose: (id: string, choice: ViewChoice) => void;
  // The order picked for a page's list, kept on this PC (ADR-0388).
  sorts: SortStore;
  layouts: LayoutStore;
  // Which pages are read wide, kept on this PC.
  widths: WideStore;
  // A page as the screen draws it, of one the core answered.
  page: (stored: StoredPage) => Page;
  findPages: (query: string) => Promise<Named[]>;
  findPeople: (query: string) => Promise<Named[]>;
  // Whether the last share of the page made a copy that was not given
  // the comments this PC holds; it is said once.
  tookEarlier: (id: string) => boolean;
  // What the last write of the page's shares answered, taken once.
  wrote: (id: string) => PageSharing | undefined;
}

export function coworkPort(
  cowork: CoworkSpace,
  space: string,
  viewer: () => string,
  titleOf: (id: string) => string,
  // Whose sign-in an organization's space is read with; the person's own
  // space has none.
  account = "",
): Port {
  // The skills' page goes by the screens' word, whatever it is titled.
  const named = (p: { title: string; reserved?: string }) =>
    p.reserved === "skills"
      ? (spoken(storedLanguage(), navigator.language) === "ko"
          ? coworkWordsKo
          : coworkWordsEn
        ).skills
      : p.title;
  const held = new Map<string, StoredPage>();
  const earlier = new Set<string>();
  const answered = new Map<string, PageSharing>();
  // The lines of each body read or written, with the text they are of.
  const bodies = new Map<string, { text: string; blocks: Block[] }>();
  const moments = new Map<string, Map<number, number>>();
  const key = (id: string) =>
    `garam-desktop:cowork-view:${account}:${space}:${id}`;
  const sortAt = (id: string) =>
    `garam-desktop:cowork-sort:${account}:${space}:${id}`;
  const layoutAt = (id: string) =>
    `garam-desktop:cowork-layout:${account}:${space}:${id}`;
  const wideAt = (id: string) =>
    `garam-desktop:cowork-wide:${account}:${space}:${id}`;

  const chosen = (id: string): ViewChoice => {
    try {
      return JSON.parse(window.localStorage.getItem(key(id)) ?? "{}");
    } catch {
      return {};
    }
  };

  // The lines a body makes, each keeping the ID it had in `held`, or in
  // the body read before.
  const lines = (text: string, by: string, held: Block[] | undefined) => {
    if (held) return rereadMarkdown(text, held, titleOf, by);
    const read = fromMarkdown(text, by);
    return read.length ? read : [block("p", by)];
  };

  const read = (id: string, text: string, by: string, written?: Block[]) => {
    const was = bodies.get(id);
    if (!written && was?.text === text) return was.blocks;
    const blocks = lines(text, by, written ?? was?.blocks);
    bodies.set(id, { text, blocks });
    return blocks;
  };

  const model = (stored: StoredPage): Page => {
    // A listed page comes without its body.
    const blocks =
      stored.kind === "page" && stored.body != null
        ? read(stored.id, stored.body, stored.editor)
        : bodies.get(stored.id)?.blocks;
    const { view: kept, ...choice } = chosen(stored.id);
    const sheet = stored.sheet;
    const opens = opensWith(sheet);
    // A view is on the page where someone put one there. The table and
    // the properties of a sheet alone show nothing until a page is inside.
    const first = sheet?.views?.[0];
    const collection = (!!first && first.id !== "table") || kept === "list";
    return {
      id: stored.id,
      version: stored.version,
      parent: stored.parent || null,
      title: named(stored),
      blocks: blocks ?? [
        { id: `${stored.id}-blank`, type: "p", text: "", by: viewer() },
      ],
      values: valuesOf(stored),
      valueBy: {},
      sheet: propDefs(sheet),
      ...(sheet?.ownProperties && {
        own: propDefs(sheet, "ownProperties"),
      }),
      view: opens ?? (sheet?.properties?.length ? "table" : "list"),
      collection,
      ...choice,
      // A list kept on this PC gives way to a sheet that holds one.
      ...(kept &&
        !sheet?.views?.some((v) => String(v.layout) === "list") && {
          view: kept,
        }),
      order: stored.order,
      folder: stored.kind === "page" && stored.sheet?.folder === true,
      // The core reads no reserved page but the skills'.
      ...(stored.reserved === "skills" && { reserved: "skills" as const }),
      ...(stored.file && { file: stored.file }),
      ...(stored.commentsState && { commentsState: stored.commentsState }),
      // Absent, the tree goes by the shares read of the page.
      ...(stored.shared && { shared: true }),
      by: stored.editor,
      at: Date.parse(stored.changedAt),
      trashed: !!stored.trashedAt,
    };
  };

  const keep = (stored: StoredPage) => {
    const before = held.get(stored.id);
    held.set(stored.id, {
      ...stored,
      // An answer without a body or an order leaves the ones held.
      body: stored.body ?? before?.body,
      order: stored.order || before?.order || 0,
    });
    return model(held.get(stored.id)!);
  };

  // Nothing is kept of a page the person may no longer read.
  const forget = (id: string) => {
    held.delete(id);
    bodies.delete(id);
    moments.delete(id);
  };
  const gone = (error: unknown) =>
    [403, 404].includes((error as { status?: number }).status ?? 0);

  // The revision of the comments each page was last given out with.
  const given = new Map<string, number | undefined>();

  const fetched = async (id: string, asked: Promise<StoredPage>) => {
    const stored = await call(asked).catch((e: unknown) => {
      if (gone(e)) forget(id);
      throw e;
    });
    // A page read whole with no body has an empty one.
    return keep({ ...stored, body: stored.body ?? "" });
  };
  const getPage = async (id: string) => {
    const page = await fetched(id, cowork.pages.get(id));
    given.set(id, page.commentsState?.revision);
    return page;
  };

  let folders = false;
  const all = async (trashed = false) => {
    const known = [...held.values()].filter((p) => !!p.trashedAt === trashed);
    const read = await cowork.pages.list(trashed);
    const listed = read.pages;
    if (!trashed) folders = read.folders;
    // A list is every page the person may read: one held that it no
    // longer names is held no more.
    const named = new Set(listed.map((p) => p.id));
    for (const { id } of known) if (!named.has(id)) forget(id);
    return listed.map((stored) => {
      const before = held.get(stored.id);
      const merged = {
        ...stored,
        body:
          before && before.version === stored.version ? before.body : undefined,
      };
      held.set(stored.id, merged);
      return model(merged);
    });
  };

  // A server that knows no folders answers a sheet without the mark;
  // the page it made or changed stays.
  const marked = (stored: StoredPage, on: boolean) => {
    const page = keep(stored);
    if (on && stored.sheet?.folder !== true)
      throw Object.assign(new Error("no folders"), {
        code: "cowork.folder_unknown",
      });
    return page;
  };

  const versionAt = (id: string, at: number) => {
    const version = moments.get(id)?.get(at);
    if (version === undefined) throw new Error(`no version at ${at}`);
    return version;
  };

  const has = (name: string, query: string) =>
    name.toLowerCase().includes(query.toLowerCase());
  const startsFirst = (query: string) => (a: Named, b: Named) =>
    Number(b.name.toLowerCase().startsWith(query.toLowerCase())) -
    Number(a.name.toLowerCase().startsWith(query.toLowerCase()));

  return {
    all,
    findPages: async (query) => {
      const open = [...held.values()].filter(
        (p) => !p.trashedAt && named(p) && !p.properties?.assignee,
      );
      return open
        .filter((p) => has(named(p), query))
        .map((p) => {
          // Two of one name are told apart by the pages they are in.
          const twin = open.some((o) => o !== p && o.title === p.title);
          return {
            id: p.id,
            name: named(p),
            ...(twin && p.parent && { where: titleOf(p.parent) }),
          };
        })
        .sort(startsFirst(query));
    },
    findPeople: async (query) =>
      (await call(cowork.people()))
        .filter((one) => has(one.name, query))
        .map((one) => ({ id: one.id, name: one.name }))
        .sort(startsFirst(query)),
    folders: () => folders,
    searchUnder: async (under, query) =>
      (await call(cowork.pages.search(under, query))).map((p) => {
        const parent = p.parent && p.parent !== under ? p.parent : "";
        return {
          id: p.id,
          name: named(p),
          ...(parent && { where: titleOf(parent) }),
          ...(p.kind === "file" && { file: true }),
        };
      }),
    layouts: {
      read: (id) => {
        try {
          const kept = window.localStorage.getItem(layoutAt(id));
          return kept === "cards" || kept === "list" ? kept : undefined;
        } catch {
          return undefined;
        }
      },
      write: (id, layout) => {
        try {
          window.localStorage.setItem(layoutAt(id), layout);
        } catch {
          // The choice then lasts as long as the screen is open.
        }
      },
    },
    widths: {
      read: (id) => {
        try {
          return window.localStorage.getItem(wideAt(id)) === "1";
        } catch {
          return false;
        }
      },
      write: (id, wide) => {
        try {
          if (wide) window.localStorage.setItem(wideAt(id), "1");
          else window.localStorage.removeItem(wideAt(id));
        } catch {
          // Not kept: it lasts while the screen is open.
        }
      },
    },
    sorts: {
      read: (id) => {
        try {
          const kept = JSON.parse(
            window.localStorage.getItem(sortAt(id)) ?? "null",
          ) as ViewSort | null;
          if (!kept || !(kept.by === "order" || kept.by in SORTS))
            return undefined;
          return { by: kept.by, desc: kept.desc === true };
        } catch {
          return undefined;
        }
      },
      write: (id, sort) => {
        try {
          window.localStorage.setItem(sortAt(id), JSON.stringify(sort));
        } catch {
          // The order then lasts as long as the screen is open.
        }
      },
    },
    stored: (id) => held.get(id),
    viewer,
    page: keep,
    choose: (id, choice) => {
      try {
        window.localStorage.setItem(
          key(id),
          JSON.stringify({ ...chosen(id), ...choice }),
        );
      } catch {
        // The choice still applies until the screen closes.
      }
    },
    listPages: async (parent, options) => {
      const pages = await all(options?.trashed);
      const worked = options?.withoutTasks ? withoutTasks(pages) : pages;
      const asked = options?.withoutFiles ? withoutFiles(worked) : worked;
      return options?.trashed
        ? asked
        : asked.filter((p) => p.parent === parent);
    },
    getPage,
    templates: async () =>
      (await call(cowork.pages.templates())).map((p) => keep(p)),
    saveTemplate: async (id) => keep(await call(cowork.pages.saveTemplate(id))),
    startTemplate: async (template, parent, after) =>
      keep(
        await call(cowork.pages.startTemplate(template, parent ?? "", after)),
      ),
    createPage: async (parent, after, options) =>
      options?.folder
        ? marked(
            await call(cowork.pages.createFolder(parent ?? "", after ?? "")),
            true,
          )
        : keep(await call(cowork.pages.create(parent ?? "", after ?? ""))),
    setFolder: async (id, on) => {
      const now = await call(cowork.pages.get(id));
      return marked(
        await call(
          cowork.pages.setSheet(
            id,
            { ...now.sheet, folder: on } as Sheet,
            now.version,
          ),
        ),
        on,
      );
    },
    changePage: async (id, change, version) => {
      // A canvas's body is drawn, not written in lines.
      const written =
        (held.get(id)?.kind ?? "page") === "page" ? change.blocks : undefined;
      const body = written && toMarkdown(written, titleOf);
      const answered = await call(
        cowork.pages.change(id, {
          title: change.title ?? null,
          body: body ?? null,
          version,
        }),
      );
      const stored = { ...answered, body: answered.body ?? body };
      if (written && stored.body != null)
        read(id, stored.body, stored.editor, written);
      return keep(stored);
    },
    setPageValues: async (id, values) =>
      keep(
        await call(
          cowork.pages.setValues(
            id,
            Object.fromEntries(
              Object.entries(values).map(([k, v]) => [
                k,
                isSpan(v) ? span(v, toWire) : v,
              ]),
            ),
          ),
        ),
      ),
    trashPage: (id) => call(cowork.pages.trash(id)),
    restorePage: (id) => call(cowork.pages.restore(id)),
    movePage: async (id, parent, after, confirmed) => {
      keep(
        await call(cowork.pages.move(id, parent ?? "", after ?? "", confirmed)),
      );
    },
    openLive: (id, onChange, onLost, onCursors) => {
      const lost = (e: Error) => {
        // A read that only failed is read again at the next change.
        if (gone(e)) onLost?.(e);
      };
      // What the screen was last told, which a list read in between does
      // not move.
      let told = given.get(id);
      const tell = (page: Page) => {
        told = page.commentsState?.revision;
        onChange(page);
      };
      const stop = cowork.pages.watch(
        id,
        () => {
          getPage(id).then(tell, lost);
        },
        onCursors,
      );
      // The live document of an organization's page does not tell of a
      // comment, which moves the page's revision and nothing else. The
      // next read is asked once the one before it is over.
      let timer: ReturnType<typeof setTimeout> | undefined;
      let closed = false;
      const poll = () => {
        timer = setTimeout(() => {
          fetched(id, answeredInTime(cowork.pages.get(id)))
            .then(
              (page) => {
                if (!closed && page.commentsState?.revision !== told)
                  tell(page);
              },
              (e: Error) => {
                if (!closed) lost(e);
              },
            )
            .finally(() => {
              if (!closed) poll();
            });
        }, COMMENTS_POLL);
      };
      if (cowork.storage === "server") poll();
      return {
        close: () => {
          closed = true;
          clearTimeout(timer);
          stop();
        },
        place: stop.place,
      };
    },
    queryView: async (id, view, options) => {
      // The core answers a calendar every page inside, so the days it
      // shows are not asked for; a list in its own order is the pages
      // held.
      const sort = sortKey(options?.sort);
      return {
        pages:
          view === "list" && !sort
            ? (await call(all())).filter((p) => p.parent === id)
            : (await call(cowork.pages.queryView(id, view, sort))).map(keep),
      };
    },
    roleOn: async (id) =>
      ((held.get(id) ?? (await cowork.pages.get(id))).role as Role) || null,
    listShares: async (id) => {
      const sharing = await call(cowork.sharing(id)).catch((e: unknown) => {
        // A page with no title yet has nothing to share it by.
        const page = held.get(id);
        if ((e as { status?: number }).status === 404 && page && !page.title)
          return { shares: [] };
        throw e;
      });
      return (sharing.shares ?? []).map((s) => ({
        who: s.recipient,
        role: s.role as Role,
      }));
    },
    tookEarlier: (id) => earlier.delete(id),
    wrote: (id) => {
      const sharing = answered.get(id);
      answered.delete(id);
      return sharing;
    },
    setShares: async (id, shares, restricted) => {
      const sharing = await call(
        cowork.setShares(
          id,
          // Each role goes as it came: one left alone stays what it was.
          shares.map((g) => ({
            recipient: g.who,
            role: g.role as ShareRole,
          })),
          restricted,
        ),
      );
      answered.set(id, sharing);
      if (sharing.earlierComments) earlier.add(id);
    },
    listVersions: async (id) => {
      const kept = await call(cowork.pages.versions(id));
      const at = new Map<number, number>();
      const out: Version[] = [];
      // From the newest back, so each version's lines keep the IDs of the
      // lines they became.
      let newer = bodies.get(id)?.blocks;
      for (const v of [...kept].reverse()) {
        let when = Date.parse(v.at);
        while (at.has(when)) when -= 1;
        at.set(when, v.version);
        const blocks = lines(v.body ?? "", v.editor, newer);
        newer = blocks;
        out.unshift({
          at: when,
          by: v.editor,
          authors: v.authors ?? [v.editor],
          ...(v.errands && { errands: v.errands }),
          ...(v.name && { tag: v.name }),
          title: named({
            title: v.title,
            reserved: held.get(id)?.reserved,
          }),
          blocks,
          values: valuesOf({ properties: v.properties } as StoredPage),
        });
      }
      moments.set(id, at);
      return out;
    },
    nameVersion: (id, at, name) =>
      call(cowork.pages.nameVersion(id, versionAt(id, at), name)),
    revertPage: async (id, at, options) =>
      keep(
        await call(cowork.pages.revert(id, versionAt(id, at), !!options?.tree)),
      ),
    takeBackChanges: async (id, who, since) =>
      keep(await call(cowork.pages.takeBack(id, who, versionAt(id, since)))),
  };
}
