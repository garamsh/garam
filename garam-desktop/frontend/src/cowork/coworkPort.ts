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
  Page,
  Role,
  Version,
} from "@garam/design/cowork/port/model";
import type { CoworkPort, Named } from "@garam/design/cowork/port/port";

import type {
  CoworkSpace,
  Sheet,
  StoredPage,
  PageSharing,
} from "../core/coworkCore";
import { keptChoices, type ViewChoice } from "./coworkChoices";
import { openLive } from "./coworkLive";
import {
  isSpan,
  pageOf,
  sortKey,
  span,
  toWire,
  valuesOf,
  withoutFiles,
  withoutTasks,
} from "./coworkModel";
import { call, gone } from "./coworkRefusal";
import { pageShares } from "./coworkShares";

// The shared screens' one door to a space's pages (ADR-0370), over the
// core's bindings.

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
  // The lines of each body read or written, with the text they are of.
  const bodies = new Map<string, { text: string; blocks: Block[] }>();
  const moments = new Map<string, Map<number, number>>();
  const kept = keptChoices(account, space);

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
    return pageOf(stored, {
      title: named(stored),
      blocks,
      viewer,
      chosen: kept.chosen(stored.id),
    });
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
      (await call(cowork.taskPeople()))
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
    layouts: kept.layouts,
    widths: kept.widths,
    sorts: kept.sorts,
    stored: (id) => held.get(id),
    viewer,
    page: keep,
    choose: kept.choose,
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
    openLive: openLive(cowork, { given, getPage, fetched }),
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
    ...pageShares(cowork, held),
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
