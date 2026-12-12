import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { Textarea } from "@garam/design/ui/textarea";
import { useCallback, useState } from "react";

import { useFormat } from "./i18n";
import type { HubCore, Item, Move, Process, Woken } from "./hub";
import { message } from "./message";
import type { Names } from "./names";
import { StateBadge } from "./ProcessFlow";
import { usePolled } from "./usePolled";

// What became of telling the next owner, in words that hold for a
// person and a bot alike.
const WOKEN: Record<Woken, string> = {
  "": "The next owner isn’t told yet",
  woken: "The next owner was told",
  notified: "The next owner was told",
  held: "Held: your approval waits in the Inbox",
  denied: "The next owner wasn’t told: the wake was refused",
  "not-woken": "Nobody was told",
};

// One item: its content, its sub-items and where they are, how it
// moved, and what its owner does next with it.
export function ItemView({
  core,
  id,
  names,
  open,
  back,
}: {
  core: HubCore;
  id: string;
  names: Names;
  open: (id: string) => void;
  back: (product?: string) => void;
}) {
  const read = useCallback(async () => {
    const { item, moves } = await core.item(id);
    const [{ product, processes }, items] = await Promise.all([
      core.product(item.product),
      core.items({ product: item.product }),
    ]);
    return { item, moves, product, processes, items };
  }, [core, id]);
  const { data, failure, refresh } = usePolled(read);
  const [changing, setChanging] = useState(false);
  const [handing, setHanding] = useState(false);
  const [finishing, setFinishing] = useState(false);
  const [actFailure, setActFailure] = useState<string>();

  if (data && changing)
    return (
      <ItemForm
        core={core}
        editing={data.item}
        done={() => {
          setChanging(false);
          refresh();
        }}
      />
    );

  const finish = () => {
    setFinishing(true);
    setActFailure(undefined);
    core
      .finishItem(id)
      .then(refresh, (error) =>
        setActFailure(`Couldn’t finish the item: ${message(error)}`),
      )
      .finally(() => setFinishing(false));
  };

  const processName = (id: string) =>
    data?.processes.find((one) => one.id === id)?.name ?? id;
  const process = data?.processes.find((one) => one.id === data.item.process);
  const next = process?.next ?? [];
  const parent = data && data.items.find((one) => one.id === data.item.parent);

  return (
    <div className="flex flex-col gap-4">
      <div className="pt-2">
        <Button
          variant="ghost"
          size="sm"
          onClick={() => back(data?.product.id)}
        >
          {data ? `Back to ${data.product.name}` : "All products"}
        </Button>
      </div>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          Couldn’t read the item: {failure}
        </p>
      )}
      {actFailure && (
        <p role="alert" className="text-xs text-danger">
          {actFailure}
        </p>
      )}
      {data && (
        <>
          <div className="flex items-start gap-3">
            <div className="flex min-w-0 flex-col gap-1">
              <h1 className="text-2xl font-bold tracking-tight break-words">
                {data.item.title}
              </h1>
              <p className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                <StateBadge state={data.item.state} />
                <span>
                  In {processName(data.item.process)} of {data.product.name}
                </span>
              </p>
              {parent && (
                <p className="text-xs text-muted-foreground">
                  A sub-item of{" "}
                  <button
                    type="button"
                    onClick={() => open(parent.id)}
                    className="underline underline-offset-2"
                  >
                    {parent.title}
                  </button>
                </p>
              )}
            </div>
            {/* A done item changes no more; a waiting one only in
                its title and content. */}
            {data.item.state !== "done" && (
              <div className="ml-auto flex shrink-0 gap-2">
                <Button variant="outline" onClick={() => setChanging(true)}>
                  Change
                </Button>
                {data.item.state === "open" &&
                  (next.length > 0 ? (
                    <Button onClick={() => setHanding(true)}>Hand on</Button>
                  ) : (
                    <Button onClick={finish} disabled={finishing}>
                      Finish
                    </Button>
                  ))}
              </div>
            )}
          </div>
          {data.item.state === "waiting" && (
            <p className="text-sm text-muted-foreground">
              It waits here until each of its sub-items is done, and is then
              open again.
            </p>
          )}
          {data.item.content && (
            <pre className="rounded-xl border bg-card p-4 text-sm whitespace-pre-wrap break-words">
              {data.item.content}
            </pre>
          )}
          {(data.item.subItems ?? []).length > 0 && (
            <section className="flex flex-col gap-2">
              <h2 className="text-sm font-semibold">Sub-items</h2>
              <SubItems
                of={data.item}
                items={data.items}
                processName={processName}
                open={open}
              />
            </section>
          )}
          <section className="flex flex-col gap-2">
            <h2 className="text-sm font-semibold">How it moved</h2>
            <Moves moves={data.moves} names={names} processName={processName} />
          </section>
          {handing && process && (
            <HandOnDialog
              core={core}
              item={data.item}
              next={next}
              processName={processName}
              handed={() => {
                setHanding(false);
                refresh();
              }}
              close={() => setHanding(false)}
            />
          )}
        </>
      )}
    </div>
  );
}

// An item's sub-items, each with its process and state, and theirs
// nested under them.
function SubItems({
  of,
  items,
  processName,
  open,
}: {
  of: Item;
  items: Item[];
  processName: (id: string) => string;
  open: (id: string) => void;
}) {
  return (
    <ul
      aria-label={`Sub-items of ${of.title}`}
      className="flex flex-col gap-1.5 border-l pl-3"
    >
      {(of.subItems ?? []).map((id) => {
        const sub = items.find((one) => one.id === id);
        if (!sub) return null;
        return (
          <li key={id} className="flex flex-col gap-1.5">
            <button
              type="button"
              onClick={() => open(id)}
              className="flex flex-wrap items-center gap-2 text-left text-sm hover:underline"
            >
              <span className="break-words">{sub.title}</span>
              <span className="text-xs text-muted-foreground">
                in {processName(sub.process)}
              </span>
              <StateBadge state={sub.state} />
            </button>
            {(sub.subItems ?? []).length > 0 && (
              <SubItems
                of={sub}
                items={items}
                processName={processName}
                open={open}
              />
            )}
          </li>
        );
      })}
    </ul>
  );
}

function Moves({
  moves,
  names,
  processName,
}: {
  moves: Move[];
  names: Names;
  processName: (id: string) => string;
}) {
  const format = useFormat();
  if (moves.length === 0)
    return <p className="text-sm text-muted-foreground">No move yet.</p>;
  return (
    <ol aria-label="Moves" className="divide-y rounded-xl border bg-card">
      {moves.map((move) => {
        const to = (move.to ?? []).map(processName).join(", ");
        return (
          <li key={move.id} className="flex flex-col gap-0.5 px-4 py-2.5">
            <span className="text-sm">
              {move.from
                ? `${processName(move.from)} → ${to}`
                : `Created in ${to}`}
            </span>
            <span className="flex flex-wrap gap-x-2 text-xs text-muted-foreground">
              <span>by {names(move.by)}</span>
              <time dateTime={move.at}>· {format.dateTime(move.at)}</time>
            </span>
            <span
              className={
                move.woken === "held" || move.woken === "denied"
                  ? "text-xs text-warn"
                  : "text-xs text-muted-foreground"
              }
            >
              {WOKEN[move.woken]}
            </span>
          </li>
        );
      })}
    </ol>
  );
}

// Handing an item to one or more of its process's next processes. More
// than one makes a sub-item in each, which the dialog says first.
function HandOnDialog({
  core,
  item,
  next,
  processName,
  handed,
  close,
}: {
  core: HubCore;
  item: Item;
  next: string[];
  processName: (id: string) => string;
  handed: () => void;
  close: () => void;
}) {
  const [chosen, setChosen] = useState<string[]>(next.length === 1 ? next : []);
  const [working, setWorking] = useState(false);
  const [failure, setFailure] = useState<string>();
  const handOn = () => {
    setWorking(true);
    setFailure(undefined);
    core.handOn(item.id, chosen).then(handed, (error) => {
      setFailure(`Couldn’t hand the item on: ${message(error)}`);
      setWorking(false);
    });
  };
  return (
    <AlertDialog open onOpenChange={(open) => !open && !working && close()}>
      <AlertDialogContent className="gap-3 p-6">
        <AlertDialogTitle className="text-xl font-bold">
          Hand on “{item.title}”
        </AlertDialogTitle>
        <AlertDialogDescription>
          Choose where it goes next. Its owner there is told.
        </AlertDialogDescription>
        <fieldset disabled={working} className="flex flex-col gap-2">
          {next.map((id) => (
            <label key={id} className="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={chosen.includes(id)}
                onChange={(event) =>
                  setChosen((now) =>
                    event.target.checked
                      ? [...now, id]
                      : now.filter((one) => one !== id),
                  )
                }
                className="size-4 accent-primary"
              />
              {processName(id)}
            </label>
          ))}
        </fieldset>
        {chosen.length > 1 && (
          <p className="rounded-lg bg-muted px-3.5 py-3 text-sm">
            This makes {chosen.length} sub-items, one in each of{" "}
            {chosen.map(processName).join(" and ")}. “{item.title}” waits until
            they are all done.
          </p>
        )}
        {failure && (
          <p role="alert" className="text-xs text-danger">
            {failure}
          </p>
        )}
        <div className="flex justify-end gap-2">
          <AlertDialogCancel disabled={working}>Cancel</AlertDialogCancel>
          <Button onClick={handOn} disabled={working || chosen.length === 0}>
            {chosen.length > 1 ? "Make sub-items" : "Hand on"}
          </Button>
        </div>
      </AlertDialogContent>
    </AlertDialog>
  );
}

// The form of a new item in a process, or of a change to one's title
// and content.
export function ItemForm({
  core,
  process,
  editing,
  done,
}: {
  core: HubCore;
  // Where a new item is created.
  process?: Process;
  editing?: Item;
  done: (item?: Item) => void;
}) {
  const [title, setTitle] = useState(editing?.title ?? "");
  const [content, setContent] = useState(editing?.content ?? "");
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();

  const submit = (event: React.FormEvent) => {
    event.preventDefault();
    if (!title.trim()) return;
    setBusy(true);
    setFailure(undefined);
    (editing
      ? core.changeItem(editing.id, {
          product: editing.product,
          process: editing.process,
          title,
          content,
        })
      : core.createItem({
          product: process?.product ?? "",
          process: process?.id ?? "",
          title,
          content,
        })
    ).then(done, (error) => {
      setFailure(`Couldn’t save the item: ${message(error)}`);
      setBusy(false);
    });
  };

  return (
    <form onSubmit={submit} className="flex flex-col gap-4 pt-2">
      <h1 className="text-2xl font-bold tracking-tight">
        {editing ? "Change item" : `New item in ${process?.name}`}
      </h1>
      <fieldset disabled={busy} className="flex flex-col gap-4">
        <label className="flex flex-col gap-1.5 text-sm font-medium">
          Title
          <Input
            value={title}
            onChange={(event) => setTitle(event.target.value)}
            className="font-normal"
          />
        </label>
        <label className="flex flex-col gap-1.5 text-sm font-medium">
          Content
          <Textarea
            value={content}
            onChange={(event) => setContent(event.target.value)}
            className="min-h-40 font-normal"
          />
        </label>
        {failure && (
          <p role="alert" className="text-xs text-danger">
            {failure}
          </p>
        )}
        <div className="flex justify-end gap-2">
          <Button type="button" variant="outline" onClick={() => done()}>
            Cancel
          </Button>
          <Button type="submit" disabled={!title.trim()}>
            {busy ? "Saving…" : editing ? "Save" : "Create item"}
          </Button>
        </div>
      </fieldset>
    </form>
  );
}
