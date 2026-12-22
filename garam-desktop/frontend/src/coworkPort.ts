import type {
  Block,
  Kind,
  Page,
  PropDef,
  Role,
  Span,
  Value,
  Version,
  ViewType,
} from "@garam/design/cowork/port/model";
import type { CoworkPort } from "@garam/design/cowork/port/port";

import {
  type CoworkSpace,
  ShareRole,
  type Sheet,
  type StoredPage,
} from "./cowork";
import { type Body, blocksOf, readBody, writeBody } from "./coworkBody";

// The shared screens' one door to a space's pages (ADR-0370), over the
// core's bindings.

const KINDS: readonly string[] = [
  "text",
  "number",
  "checkbox",
  "date",
  "person",
  "status",
  "select",
];

// The person's choices of how a page shows the pages inside, kept on
// this PC.
export interface ViewChoice {
  view?: ViewType;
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

export const propDefs = (sheet: Sheet | undefined): PropDef[] =>
  (sheet?.properties ?? [])
    .filter((d) => KINDS.includes(d.kind))
    .map((d) => ({
      id: d.id,
      name: d.name,
      kind: d.kind as Kind,
      ...(d.options && {
        options: d.options.map((o) => ({ id: o.id, name: o.name })),
      }),
    }));

const valuesOf = (stored: StoredPage): Record<string, Value> =>
  Object.fromEntries(
    Object.entries(stored.properties ?? {}).map(([id, v]) => [
      id,
      isSpan(v) ? span(v, toLocal) : (v as Value),
    ]),
  );

export interface Port extends CoworkPort {
  // Every page outside the trash, or in it, without its lines.
  all: (trashed?: boolean) => Promise<Page[]>;
  // The page as the core last answered it.
  stored: (id: string) => StoredPage | undefined;
  // How a page shows the pages inside it on this PC.
  choose: (id: string, choice: ViewChoice) => void;
  // A page as the screen draws it, of one the core answered.
  page: (stored: StoredPage) => Page;
}

export function coworkPort(
  cowork: CoworkSpace,
  space: string,
  viewer: string,
  titleOf: (id: string) => string,
): Port {
  const held = new Map<string, StoredPage>();
  const bodies = new Map<string, Body>();
  const moments = new Map<string, Map<number, number>>();
  const key = (id: string) => `garam-desktop:cowork-view:${space}:${id}`;

  const chosen = (id: string): ViewChoice => {
    try {
      return JSON.parse(window.localStorage.getItem(key(id)) ?? "{}");
    } catch {
      return {};
    }
  };

  const model = (stored: StoredPage): Page => {
    let body = bodies.get(stored.id);
    // A listed page comes without its body.
    if (stored.kind === "page" && stored.body !== undefined) {
      body = readBody(stored.body, stored.editor, body);
      bodies.set(stored.id, body);
    }
    const choice = chosen(stored.id);
    const sheet = stored.sheet;
    // Every page is answered with a sheet, a table first where nobody
    // wrote one: only one that says something shows the pages inside as
    // anything but a list before the person chooses.
    const first = sheet?.views?.[0]?.layout;
    const layout = first === "table" ? undefined : first;
    const collection = !!sheet?.properties?.length || !!layout;
    return {
      id: stored.id,
      version: stored.version,
      parent: stored.parent || null,
      title: stored.title,
      blocks: body
        ? blocksOf(body)
        : [{ id: `${stored.id}-blank`, type: "p", text: "", by: viewer }],
      values: valuesOf(stored),
      valueBy: {},
      sheet: propDefs(sheet),
      view:
        choice.view ??
        (layout as ViewType | undefined) ??
        (collection ? "table" : "list"),
      collection,
      ...choice,
      order: stored.order,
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

  const getPage = async (id: string) => {
    const stored = await cowork.pages.get(id);
    // A page read whole with no body has an empty one.
    return keep({ ...stored, body: stored.body ?? "" });
  };

  const all = async (trashed = false) =>
    (await cowork.pages.list(trashed)).map((stored) => {
      const before = held.get(stored.id);
      const merged = {
        ...stored,
        body:
          before && before.version === stored.version ? before.body : undefined,
      };
      held.set(stored.id, merged);
      return model(merged);
    });

  const versionAt = (id: string, at: number) => {
    const version = moments.get(id)?.get(at);
    if (version === undefined) throw new Error(`no version at ${at}`);
    return version;
  };

  return {
    all,
    stored: (id) => held.get(id),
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
      return options?.trashed
        ? pages
        : pages.filter((p) => p.parent === parent);
    },
    getPage,
    createPage: async (parent, after) =>
      keep(await cowork.pages.create(parent ?? "", after ?? "")),
    changePage: async (id, change, version) => {
      let body: Body | undefined;
      // A canvas's body is drawn, not written in lines.
      if (change.blocks && (held.get(id)?.kind ?? "page") === "page")
        body = writeBody(change.blocks, bodies.get(id), titleOf);
      const stored = await cowork.pages.change(id, {
        title: change.title ?? null,
        body: body?.text ?? null,
        version,
      });
      if (body) bodies.set(id, body);
      return keep({ ...stored, body: stored.body ?? body?.text });
    },
    setPageValues: async (id, values) =>
      keep(
        await cowork.pages.setValues(
          id,
          Object.fromEntries(
            Object.entries(values).map(([k, v]) => [
              k,
              isSpan(v) ? span(v, toWire) : v,
            ]),
          ),
        ),
      ),
    trashPage: (id) => cowork.pages.trash(id),
    restorePage: (id) => cowork.pages.restore(id),
    movePage: async (id, parent, after) => {
      keep(await cowork.pages.move(id, parent ?? "", after ?? ""));
    },
    openLive: (id, onChange) => ({
      close: cowork.pages.watch(id, () => {
        getPage(id).then(onChange, () => undefined);
      }),
    }),
    queryView: async (id, view) =>
      view === "list"
        ? (await all()).filter((p) => p.parent === id)
        : (await cowork.pages.queryView(id, view)).map(keep),
    roleOn: async (id) =>
      ((held.get(id) ?? (await cowork.pages.get(id))).role as Role) || null,
    listShares: async (id) => {
      // Sharing is read from the platform, which may be out of reach:
      // the page still opens.
      const sharing = await cowork.sharing(id).catch(() => undefined);
      return (sharing?.shares ?? []).map((s) => ({
        who: s.recipient,
        role: s.role as Role,
      }));
    },
    setShares: async (id, shares) => {
      await cowork.setShares(
        id,
        shares.map((g) => ({
          recipient: g.who,
          role:
            g.role === "edit" || g.role === "manage"
              ? ShareRole.RoleEdit
              : ShareRole.RoleComment,
        })),
      );
    },
    listVersions: async (id) => {
      const kept = await cowork.pages.versions(id);
      const at = new Map<number, number>();
      const out: Version[] = [];
      // From the newest back, so each version's lines keep the IDs of the
      // lines they became.
      let newer = bodies.get(id);
      for (const v of [...kept].reverse()) {
        let when = Date.parse(v.at);
        while (at.has(when)) when -= 1;
        at.set(when, v.version);
        newer = readBody(v.body ?? "", v.editor, newer);
        const blocks: Block[] = blocksOf(newer);
        out.unshift({
          at: when,
          by: v.editor,
          authors: v.authors ?? [v.editor],
          ...(v.name && { tag: v.name }),
          title: v.title,
          blocks,
          values: valuesOf({ properties: v.properties } as StoredPage),
        });
      }
      moments.set(id, at);
      return out;
    },
    nameVersion: (id, at, name) =>
      cowork.pages.nameVersion(id, versionAt(id, at), name),
    revertPage: async (id, at, options) =>
      keep(await cowork.pages.revert(id, versionAt(id, at), !!options?.tree)),
    takeBackChanges: async (id, who, since) =>
      keep(await cowork.pages.takeBack(id, who, versionAt(id, since))),
  };
}
