import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import type { LiveEditor } from "./liveEditor";
import { ReferenceTextarea } from "@garam/design/components/reference-textarea";
import { Button } from "@garam/design/ui/button";
import { ChevronRightIcon } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import { CanvasEditor } from "./CanvasEditor";
import { CanvasRead } from "./CanvasUnreadable";
import { canvasOf, emptyCanvas, encodeCanvas } from "./canvasDocument";
import type { CanvasImages } from "./canvasImages";
import { ItemFields } from "./CoworkItem";
import { RenameDialog, TypePicker, typeWord } from "./CoworkPicker";
import { Backlinks, pagesOf, useReferences } from "./CoworkReferences";
import { CoworkRoom } from "./CoworkRoom";
import { PageActions, PageComments, shareable } from "./CoworkShare";
import { CoworkTree, type Place, TYPE_ICONS, placeOf } from "./CoworkTree";
import { DrawerScreen } from "./CoworkViews";
import {
  type CoworkCore,
  type CoworkNode,
  type CoworkSpace,
  DrawerView,
  MEMORY,
  NodeType,
  type PageSharing,
  type Person,
  TRASH,
  depthOf,
  parentOf,
} from "./cowork";
import { useFormat, useT } from "./i18n";
import { InColumn } from "./ListColumn";
import { Markdown } from "./Markdown";
import { codeOf, message } from "./message";
import { useRead } from "./useRead";

const TOP: Place = { at: "drawer", path: "" };

// A space's Cowork (mockup 14): the node tree in the column, and the
// drawer, node, trash or bots' memory it has selected. It opens on the
// space's top drawer, the person's schedule and to-dos above what it
// holds.
export function Cowork({
  core,
  space,
  title,
  canvasImages,
  opening,
}: {
  core: CoworkCore;
  // The organization's id, empty for the person's own space.
  space: string;
  // The space's name.
  title: string;
  // The images of a canvas node, which the hub keeps for a canvas that
  // was a document of this PC (ADR-0300); absent where none is kept.
  canvasImages?: (id: string) => CanvasImages;
  // A node to open, as the search found it: a new object each time.
  opening?: { id: string };
}) {
  const t = useT();
  const cowork = useMemo(() => core.coworkSpace(space), [core, space]);
  const tree = useRead(cowork.tree);
  const pins = useRead(cowork.pins);
  const people = useRead(cowork.people);
  const mySchedule = useRead(cowork.mySchedule);
  const myTodos = useRead(cowork.myTodos);
  const [place, setPlace] = useState<Place>(TOP);
  const [open, setOpen] = useState<ReadonlySet<string>>(new Set());
  // The drawer a new node is asked for in.
  const [adding, setAdding] = useState<string>();
  const [renaming, setRenaming] = useState<CoworkNode>();
  // The top drawer's view, which no node keeps.
  const [topView, setTopView] = useState(DrawerView.ViewList);
  const [failure, setFailure] = useState<string>();
  // Counts the writes, so what was read before is read again.
  const [written, setWritten] = useState(0);
  // The page just made, which opens to writing.
  const [fresh, setFresh] = useState<string>();

  const nodes = tree.data ?? [];
  const byPath = useMemo(() => new Map(nodes.map((n) => [n.path, n])), [nodes]);
  const pinned = (pins.data ?? []).flatMap((id) => {
    const n = nodes.find((one) => one.id === id);
    return n ? [n] : [];
  });

  const changed = () => {
    setFailure(undefined);
    tree.refresh();
    pins.refresh();
    mySchedule.refresh();
    myTodos.refresh();
    setWritten((n) => n + 1);
  };
  const write = <T,>(work: Promise<T>) =>
    work.then(
      (done) => {
        changed();
        return done;
      },
      (error: unknown) => {
        setFailure(t("cowork.writeFailed", { reason: message(error, t) }));
        throw error;
      },
    );
  // Opens the drawers down to path in the tree.
  const reveal = (path: string) =>
    setOpen((was) => {
      const next = new Set(was);
      for (let at = path; at !== ""; at = parentOf(at)) next.add(at);
      return next;
    });
  const select = (to: Place) => {
    setPlace(to);
    if (to.at === "drawer") reveal(to.path);
    if (to.at === "node") {
      const n = nodes.find((one) => one.id === to.id);
      if (n) reveal(n.parent);
    }
  };
  // The node the search asked for opens once the tree holds it.
  useEffect(() => {
    const n = opening && nodes.find((one) => one.id === opening.id);
    if (n) select(placeOf(n));
  }, [opening, tree.data]);
  const toggle = (path: string) =>
    setOpen((was) => {
      const next = new Set(was);
      if (!next.delete(path)) next.add(path);
      return next;
    });

  const create = async (into: string, type: NodeType, name: string) => {
    const made = await write(
      cowork.create({
        parent: into,
        name,
        type,
        body: null,
        properties: {},
        drawer: null,
        schedule: null,
        todo: null,
      }),
    ).catch(() => undefined);
    if (!made) return;
    setAdding(undefined);
    reveal(into);
    if (type === NodeType.NodePage) setFresh(made.id);
    setPlace(placeOf(made));
  };
  const rename = async (n: CoworkNode, name: string) => {
    const moved = await write(
      cowork.move(n.id, { parent: n.parent, name }),
    ).catch(() => undefined);
    if (!moved) return;
    setRenaming(undefined);
    // A drawer's path is its place, so it follows the rename.
    if (place.at === "drawer" && place.path === n.path)
      setPlace(placeOf(moved));
  };
  const remove = (n: CoworkNode) =>
    write(cowork.trash(n.id)).then(
      () => {
        const inside =
          (place.at === "node" && place.id === n.id) ||
          (place.at === "drawer" &&
            (place.path === n.path || place.path.startsWith(`${n.path}/`)));
        if (inside) setPlace({ at: "drawer", path: n.parent });
      },
      () => undefined,
    );

  const drawerNode = place.at === "drawer" ? byPath.get(place.path) : undefined;
  // A chat room fills the screen: its talk and its meeting's notes.
  const roomNode =
    place.at === "node"
      ? nodes.find((n) => n.id === place.id && n.type === NodeType.NodeChatRoom)
      : undefined;
  const addInto = adding === undefined ? undefined : byPath.get(adding);
  return (
    <>
      <InColumn>
        <CoworkTree
          title={title}
          storage={cowork.storage}
          organization={title}
          nodes={nodes}
          pinned={pinned}
          open={open}
          selected={place}
          select={select}
          toggle={toggle}
          add={setAdding}
          pin={(n) => void write(cowork.pin(n.id)).catch(() => undefined)}
          unpin={(n) => void write(cowork.unpin(n.id)).catch(() => undefined)}
          rename={setRenaming}
          remove={(n) => void remove(n)}
        />
      </InColumn>
      {roomNode ? (
        <div className="flex min-h-0 flex-1 flex-col">
          <Breadcrumb
            title={title}
            place={place}
            nodes={nodes}
            select={select}
          />
          <CoworkRoom
            key={roomNode.id}
            cowork={cowork}
            room={roomNode}
            nodes={nodes}
            everyone={people.data ?? []}
            open={(n) => select(placeOf(n))}
            changed={tree.refresh}
          />
        </div>
      ) : (
        <div className="flex min-h-0 flex-1 flex-col overflow-y-auto">
          <Breadcrumb
            title={title}
            place={place}
            nodes={nodes}
            select={select}
          />
          <div className="flex flex-col gap-4 px-9 pt-8 pb-8">
            {(tree.failure ??
              pins.failure ??
              mySchedule.failure ??
              myTodos.failure) && (
              <p role="alert" className="text-xs text-danger">
                {t("cowork.readFailed", {
                  reason:
                    tree.failure ??
                    pins.failure ??
                    mySchedule.failure ??
                    myTodos.failure ??
                    "",
                })}
              </p>
            )}
            {failure && (
              <p role="alert" className="text-xs text-danger">
                {failure}
              </p>
            )}
            {place.at === "trash" ? (
              <Trash key={written} cowork={cowork} write={write} />
            ) : place.at === "memory" ? (
              <Memory key={written} cowork={cowork} select={select} />
            ) : place.at === "node" ? (
              <NodeScreen
                key={`${place.id}-${written}`}
                cowork={cowork}
                id={place.id}
                people={people.data ?? []}
                rooms={nodes.filter((n) => n.type === NodeType.NodeChatRoom)}
                nodes={nodes}
                open={(n) => select(placeOf(n))}
                write={write}
                canvasImages={canvasImages}
                opensWriting={place.id === fresh}
                opened={() => setFresh(undefined)}
              />
            ) : (
              tree.data && (
                <DrawerScreen
                  title={drawerNode?.name ?? title}
                  path={place.path}
                  drawer={drawerNode?.drawer}
                  agenda={
                    mySchedule.data && myTodos.data
                      ? { schedule: mySchedule.data, todos: myTodos.data }
                      : undefined
                  }
                  people={people.data ?? []}
                  nodes={nodes}
                  children={nodes.filter((n) => n.parent === place.path)}
                  view={
                    drawerNode
                      ? drawerNode.drawer?.view || DrawerView.ViewList
                      : topView
                  }
                  choose={(view) => {
                    if (!drawerNode?.drawer) {
                      setTopView(view);
                      return;
                    }
                    void write(
                      cowork.change(drawerNode.id, {
                        body: null,
                        version: drawerNode.version,
                        properties: null,
                        drawer: { ...drawerNode.drawer, view },
                        schedule: null,
                        todo: null,
                      }),
                    ).catch(() => undefined);
                  }}
                  open={(n) => select(placeOf(n))}
                  add={() => setAdding(place.path)}
                />
              )
            )}
          </div>
        </div>
      )}
      {adding !== undefined && (
        <TypePicker
          into={addInto?.name ?? title}
          depth={depthOf(adding) + 1}
          defaultType={addInto?.drawer?.defaultType || NodeType.NodePage}
          create={(type, name) => create(adding, type, name)}
          close={() => setAdding(undefined)}
        />
      )}
      {renaming && (
        <RenameDialog
          name={renaming.name}
          rename={(name) => rename(renaming, name)}
          close={() => setRenaming(undefined)}
        />
      )}
    </>
  );
}

// Where the screen stands: the space, then each drawer down to it.
function Breadcrumb({
  title,
  place,
  nodes,
  select,
}: {
  title: string;
  place: Place;
  nodes: CoworkNode[];
  select: (place: Place) => void;
}) {
  const t = useT();
  const node =
    place.at === "node" ? nodes.find((n) => n.id === place.id) : undefined;
  const path = place.at === "drawer" ? place.path : node ? node.path : "";
  const names = path === "" ? [] : path.split("/");
  const crumbs = [
    { label: title, to: TOP },
    ...names.map((name, i) => {
      const at = names.slice(0, i + 1).join("/");
      return {
        label: name,
        to:
          node && at === node.path
            ? placeOf(node)
            : ({ at: "drawer", path: at } as Place),
      };
    }),
    ...(place.at === "trash"
      ? [{ label: t("cowork.trash"), to: place }]
      : place.at === "memory"
        ? [{ label: t("cowork.memory"), to: place }]
        : []),
  ];
  // At the top the page's own title already says where it is.
  if (crumbs.length === 1) return null;
  return (
    <nav
      aria-label={t("cowork.where")}
      className="flex h-topbar shrink-0 items-center border-b px-6 text-sm"
    >
      <ol className="flex min-w-0 items-center gap-1">
        {crumbs.map((crumb, i) => {
          const last = i === crumbs.length - 1;
          return (
            <li
              key={`${i}-${crumb.label}`}
              className="flex min-w-0 items-center gap-1"
            >
              {i > 0 && (
                <ChevronRightIcon
                  aria-hidden
                  className="size-3.5 shrink-0 text-muted-foreground"
                />
              )}
              {last ? (
                <span aria-current="page" className="truncate font-semibold">
                  {crumb.label}
                </span>
              ) : (
                <button
                  type="button"
                  onClick={() => select(crumb.to)}
                  className="truncate text-muted-foreground hover:text-foreground hover:underline"
                >
                  {crumb.label}
                </button>
              )}
            </li>
          );
        })}
      </ol>
    </nav>
  );
}

// What was moved to the trash, to restore or to delete for good.
function Trash({
  cowork,
  write,
}: {
  cowork: CoworkSpace;
  write: <T>(work: Promise<T>) => Promise<T>;
}) {
  const t = useT();
  const read = useCallback(() => cowork.children(TRASH), [cowork]);
  const trashed = useRead(read);
  const [purging, setPurging] = useState<CoworkNode>();
  const [working, setWorking] = useState(false);
  return (
    <div className="flex flex-col gap-4">
      <h1 className="screen-title">{t("cowork.trash")}</h1>
      {trashed.failure && (
        <p role="alert" className="text-xs text-danger">
          {t("cowork.readFailed", { reason: trashed.failure })}
        </p>
      )}
      {trashed.data?.length === 0 ? (
        <p className="text-sm text-muted-foreground">
          {t("cowork.trashEmpty")}
        </p>
      ) : (
        <ul
          aria-label={t("cowork.trash")}
          className="flex flex-col divide-y rounded-xl border"
        >
          {(trashed.data ?? []).map((n) => {
            const Icon = TYPE_ICONS[n.type];
            return (
              <li
                key={n.id}
                className="flex items-center gap-3 px-4 py-2 text-sm"
              >
                <Icon aria-hidden className="size-4 shrink-0" />
                <span className="min-w-0 flex-1">
                  <span className="block truncate font-semibold">{n.name}</span>
                  <span className="block truncate text-xs text-muted-foreground">
                    {n.trashedFrom
                      ? t("cowork.trashedFrom", { path: n.trashedFrom })
                      : t("cowork.trashedFromTop")}
                  </span>
                </span>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() =>
                    void write(cowork.restore(n.id)).catch(() => undefined)
                  }
                >
                  {t("cowork.restore")}
                </Button>
                <Button
                  variant="ghost"
                  size="sm"
                  className="text-danger"
                  onClick={() => setPurging(n)}
                >
                  {t("cowork.purge")}
                </Button>
              </li>
            );
          })}
        </ul>
      )}
      {purging && (
        <AlertDialog
          open
          onOpenChange={(open) => !open && !working && setPurging(undefined)}
        >
          <AlertDialogContent className="gap-3 p-6">
            <AlertDialogTitle className="text-xl font-bold">
              {t("cowork.purgeAsk", { name: purging.name })}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {t("cowork.purgeDetail")}
            </AlertDialogDescription>
            <div className="flex justify-end gap-2">
              <AlertDialogCancel disabled={working}>
                {t("cowork.cancel")}
              </AlertDialogCancel>
              <Button
                variant="destructive"
                disabled={working}
                onClick={() => {
                  setWorking(true);
                  write(cowork.purge(purging.id))
                    .then(
                      () => setPurging(undefined),
                      () => undefined,
                    )
                    .finally(() => setWorking(false));
                }}
              >
                {t("cowork.purge")}
              </Button>
            </div>
          </AlertDialogContent>
        </AlertDialog>
      )}
    </div>
  );
}

// The bots' memory: on this PC, what the person's bots keep; in an
// organization, each bot's memory is its own and its owner's.
function Memory({
  cowork,
  select,
}: {
  cowork: CoworkSpace;
  select: (place: Place) => void;
}) {
  const t = useT();
  const read = useCallback(
    () =>
      cowork.storage === "pc"
        ? cowork.children(MEMORY)
        : Promise.resolve([] as CoworkNode[]),
    [cowork],
  );
  const kept = useRead(read);
  return (
    <div className="flex flex-col gap-4">
      <h1 className="screen-title">{t("cowork.memory")}</h1>
      {cowork.storage === "server" ? (
        <p className="text-sm text-muted-foreground">{t("cowork.memoryOrg")}</p>
      ) : kept.failure ? (
        <p role="alert" className="text-xs text-danger">
          {t("cowork.readFailed", { reason: kept.failure })}
        </p>
      ) : kept.data?.length === 0 ? (
        <p className="text-sm text-muted-foreground">
          {t("cowork.memoryEmpty")}
        </p>
      ) : (
        <ul
          aria-label={t("cowork.memory")}
          className="flex flex-col divide-y rounded-xl border"
        >
          {(kept.data ?? []).map((n) => {
            const Icon = TYPE_ICONS[n.type];
            return (
              <li key={n.id}>
                <button
                  type="button"
                  onClick={() => select({ at: "node", id: n.id })}
                  className="flex w-full items-center gap-3 px-4 py-2 text-left text-sm hover:bg-muted/40"
                >
                  <Icon aria-hidden className="size-4 shrink-0" />
                  <span className="truncate font-semibold">{n.name}</span>
                </button>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}

// Whether the person can write a node's body: not a file's, and not
// one in Memory or the Trash.
// What the person wrote in a body and has not saved, by node, kept for
// the run: another screen and coming back opens the writing again, so
// leaving it loses nothing. Saving or discarding it forgets it.
const drafts = new Map<string, string>();

function writableOf(n: CoworkNode): boolean {
  return (
    n.type !== NodeType.NodeFile &&
    n.path !== MEMORY &&
    !n.path.startsWith(`${MEMORY}/`) &&
    !n.path.startsWith(`${TRASH}/`)
  );
}

// A node that is not a drawer: its properties, a schedule's or a
// to-do's own fields, what links it, and its body, which the person
// edits with `#` and `@` references (ADR-0298). A canvas is drawn page
// by page, and drawn on where it is edited.
function NodeScreen({
  cowork,
  id,
  people,
  rooms,
  nodes,
  open,
  write,
  canvasImages,
  opensWriting = false,
  opened,
}: {
  cowork: CoworkSpace;
  id: string;
  people: Person[];
  rooms: CoworkNode[];
  nodes: CoworkNode[];
  open: (n: CoworkNode) => void;
  write: <T>(work: Promise<T>) => Promise<T>;
  canvasImages?: (id: string) => CanvasImages;
  // Whether the node opens with its body being written, and what is
  // told once it has.
  opensWriting?: boolean;
  opened?: () => void;
}) {
  const t = useT();
  const format = useFormat();
  const images = useMemo(() => canvasImages?.(id), [canvasImages, id]);
  const read = useCallback(() => cowork.node(id), [cowork, id]);
  const node = useRead(read);
  // Who the node is shared with and what is said about it (ADR-0299);
  // where it cannot be read, as when the person is signed out, the
  // node still shows and exports.
  const readSharing = useCallback(() => cowork.sharing(id), [cowork, id]);
  const sharing = useRead(readSharing);
  const [shared, setShared] = useState<PageSharing>();
  const pageSharing = shared ?? sharing.data;
  const refs = useReferences(people, nodes, open);
  const [editing, setEditing] = useState<string>();
  const [saving, setSaving] = useState(false);
  // The body edited live with the others who edit it, where the space
  // keeps it that way: the editor holds the document, `editing` shows it.
  const [live, setLive] = useState<LiveEditor>();
  const [offline, setOffline] = useState(false);
  const liveRef = useRef<LiveEditor | undefined>(undefined);
  liveRef.current = live;
  // A screen drawn anew or left with the editor open sends what the
  // person wrote and is not yet sent; only where the platform cannot be
  // reached does it let the stream go, and the edit with it.
  useEffect(
    () => () => {
      const editor = liveRef.current;
      void editor?.close().catch(() => editor.leave());
    },
    [],
  );
  useEffect(() => {
    if (!live) return;
    const stopRemote = live.onRemote((text) => setEditing(text));
    const stopState = live.onState((state) => setOffline(state === "offline"));
    return () => {
      stopRemote();
      stopState();
    };
  }, [live]);
  const startEditing = (body: string) => {
    if (!cowork.live) {
      setEditing(body);
      return;
    }
    // Opening writes nothing: through write, its success would count as
    // a change and draw this screen anew, dropping the editor just opened.
    // A failure still shows as write shows it.
    setSaving(true);
    cowork
      .live(id)
      .then(
        (editor) => {
          setLive(editor);
          setEditing(editor.text());
        },
        (error: unknown) => write(Promise.reject(error)),
      )
      .catch(() => undefined)
      .finally(() => setSaving(false));
  };
  const edit = (next: string) => {
    setEditing(next);
    // A live body is sent as it is written; only a body saved whole
    // waits to be lost.
    if (live) live.replace(next);
    else drafts.set(id, next);
  };
  const stopEditing = () => {
    drafts.delete(id);
    setDiscarding(false);
    setEditing(undefined);
  };
  // Asked before Cancel drops what was written and not saved.
  const [discarding, setDiscarding] = useState(false);
  const loaded = node.data;
  useEffect(() => {
    if (!loaded || editing !== undefined) return;
    const kept = drafts.get(id);
    if (kept !== undefined && writableOf(loaded)) {
      setEditing(kept);
      return;
    }
    if (!opensWriting) return;
    opened?.();
    if (writableOf(loaded)) startEditing(loaded.body ?? "");
    // startEditing is drawn anew each render and reads only the id.
  }, [opensWriting, loaded]);
  if (node.failure)
    return (
      <p role="alert" className="text-xs text-danger">
        {t("cowork.readFailed", { reason: node.failure })}
      </p>
    );
  const n = node.data;
  if (!n) return null;
  const Icon = TYPE_ICONS[n.type];
  const properties = Object.entries(n.properties ?? {}).filter(
    ([, v]) => v !== undefined && v !== null && v !== "",
  );
  const writable = writableOf(n);
  return (
    <article className="flex max-w-3xl flex-col gap-4">
      <div className="flex items-start gap-4">
        <div className="flex min-w-0 flex-1 flex-col gap-1">
          <p className="flex items-center gap-2 text-sm text-muted-foreground">
            <Icon aria-hidden className="size-4" />
            {t(typeWord(n.type))}
          </p>
          <h1 className="screen-title">{n.name}</h1>
          <p className="text-xs text-muted-foreground">
            {t("cowork.column.changed")}{" "}
            {format.dateTime(n.changedAt, {
              dateStyle: "medium",
              timeStyle: "short",
            })}
          </p>
        </div>
        {writable && editing === undefined && (
          <Button
            variant="outline"
            disabled={saving}
            onClick={() => startEditing(n.body ?? "")}
          >
            {t("cowork.edit")}
          </Button>
        )}
        <PageActions
          cowork={cowork}
          node={n}
          sharing={shareable(n) ? pageSharing : undefined}
          changed={setShared}
        />
      </div>
      <ItemFields
        node={n}
        people={people}
        rooms={rooms}
        change={(item) =>
          write(
            cowork
              .change(n.id, {
                body: null,
                version: n.version,
                properties: null,
                drawer: null,
                schedule: item.schedule ?? null,
                todo: item.todo ?? null,
              })
              // The next save is over what the node says now.
              .catch((error: unknown) => {
                if (codeOf(error)?.code !== "document.conflict") throw error;
                node.refresh();
                throw new Error(t("cowork.saveStale"));
              }),
          )
        }
      />
      {properties.length > 0 && (
        <dl className="grid grid-cols-[10rem_1fr] gap-x-4 gap-y-1 text-sm">
          {properties.map(([name, value]) => (
            <div key={name} className="contents">
              <dt className="text-muted-foreground">{name}</dt>
              <dd>
                {typeof value === "boolean"
                  ? value
                    ? "✓"
                    : ""
                  : String(value)}
              </dd>
            </div>
          ))}
        </dl>
      )}
      <Backlinks cowork={cowork} id={n.id} open={open} />
      {n.type === NodeType.NodeFile && (
        <p className="text-sm text-muted-foreground">
          {n.file
            ? t("cowork.fileOf", {
                type: n.file.mediaType,
                size: `${Math.max(1, Math.round(n.file.bytes / 1024))} KB`,
              })
            : t("cowork.noFile")}
        </p>
      )}
      {editing === undefined ? (
        n.body &&
        (n.type === NodeType.NodeCanvas ? (
          <CanvasRead content={n.body} images={images} />
        ) : (
          <Markdown text={n.body} chip={refs.chip} page />
        ))
      ) : (
        <form
          className="flex flex-col gap-2 border-t pt-4"
          onKeyDown={(e) => {
            // Ctrl+Enter saves where it is written, as Save does.
            if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) {
              e.preventDefault();
              if (!saving) e.currentTarget.requestSubmit();
            }
          }}
          onSubmit={(e) => {
            e.preventDefault();
            setSaving(true);
            const done: Promise<unknown> = live
              ? live.close().then(() => setLive(undefined))
              : cowork.change(n.id, {
                  body: editing,
                  version: n.version,
                  properties: null,
                  drawer: null,
                  schedule: null,
                  todo: null,
                });
            // A saved body draws this screen anew, which must not find
            // the draft again; one that fails keeps it.
            drafts.delete(id);
            write(done)
              .then(
                () => setEditing(undefined),
                () => {
                  if (!live && editing !== undefined) drafts.set(id, editing);
                },
              )
              .finally(() => setSaving(false));
          }}
        >
          {n.type === NodeType.NodeCanvas ? (
            <CanvasEdit content={editing} change={edit} images={images} />
          ) : (
            <>
              <ReferenceTextarea
                aria-label={t("cowork.body")}
                autoFocus
                value={editing}
                onChange={edit}
                pages={pagesOf(nodes, n.id)}
                people={refs.people}
                labels={refs.labels}
                rows={16}
                className="w-full rounded-lg border bg-transparent p-3 font-mono text-sm"
              />
              <p className="text-xs text-muted-foreground">
                {t("cowork.ref.hint")}
              </p>
            </>
          )}
          <div className="flex justify-end gap-2">
            {(!live || offline) && (
              <Button
                type="button"
                variant="ghost"
                disabled={saving}
                onClick={() => {
                  if (live) {
                    void live.leave();
                    setLive(undefined);
                    stopEditing();
                  } else if (editing !== (n.body ?? "")) setDiscarding(true);
                  else stopEditing();
                }}
              >
                {live ? t("cowork.liveLeave") : t("cowork.cancel")}
              </Button>
            )}
            {offline && (
              <p role="status" className="self-center text-xs text-warning">
                {t("cowork.liveOffline")}
              </p>
            )}
            <Button type="submit" disabled={saving}>
              {live ? t("cowork.liveDone") : t("cowork.save")}
            </Button>
          </div>
          <AlertDialog open={discarding} onOpenChange={setDiscarding}>
            <AlertDialogContent>
              <AlertDialogHeader>
                <AlertDialogTitle>{t("cowork.discardTitle")}</AlertDialogTitle>
              </AlertDialogHeader>
              <AlertDialogFooter>
                <AlertDialogCancel>{t("cowork.keepWriting")}</AlertDialogCancel>
                <AlertDialogAction variant="destructive" onClick={stopEditing}>
                  {t("cowork.discard")}
                </AlertDialogAction>
              </AlertDialogFooter>
            </AlertDialogContent>
          </AlertDialog>
        </form>
      )}
      {shareable(n) && pageSharing && (
        <PageComments
          cowork={cowork}
          node={n}
          sharing={pageSharing}
          changed={setShared}
        />
      )}
    </article>
  );
}

// A canvas being edited: its pages drawn on, kept as the body they
// encode. A body that does not read as a canvas starts a new one.
function CanvasEdit({
  content,
  change,
  images,
}: {
  content: string;
  change: (content: string) => void;
  images?: CanvasImages;
}) {
  const pages = useMemo(() => canvasOf(content) ?? emptyCanvas(), [content]);
  return (
    <CanvasEditor
      pages={pages}
      change={(next) => change(encodeCanvas(next))}
      images={images}
    />
  );
}
