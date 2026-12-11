import { Badge } from "@garam/design/ui/badge";
import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { useState } from "react";

import { WhoPicker } from "./Groups";
import type { HubCore, Item, ItemState, Process, ProcessDraft } from "./hub";
import { message } from "./message";
import type { Names } from "./names";

// An item's state in the screen's words.
export const STATES: Record<ItemState, string> = {
  "": "",
  open: "Open",
  waiting: "Waiting on sub-items",
  done: "Done",
};

export function StateBadge({ state }: { state: ItemState }) {
  return (
    <Badge variant={state === "open" ? "default" : "secondary"}>
      {STATES[state]}
    </Badge>
  );
}

// The processes in columns by their distance from the first: a
// process no other names next starts a column-0 walk, and one only a
// cycle reaches starts its own. A process sits in the column of its
// shortest distance, so a branch fans into one column and a loop back
// adds none.
export function flowColumns(processes: Process[]): Process[][] {
  const ids = new Set(processes.map(({ id }) => id));
  const named = new Set(processes.flatMap(({ next }) => next ?? []));
  const depth = new Map<string, number>();
  const walk = (starts: string[]) => {
    let at = starts.filter((id) => !depth.has(id));
    for (let step = 0; at.length > 0; step++) {
      at.forEach((id) => depth.set(id, step));
      at = [
        ...new Set(
          at.flatMap(
            (id) =>
              processes.find((one) => one.id === id)?.next ?? ([] as string[]),
          ),
        ),
      ].filter((id) => ids.has(id) && !depth.has(id));
    }
  };
  walk(processes.filter(({ id }) => !named.has(id)).map(({ id }) => id));
  processes.forEach(({ id }) => walk([id]));
  const columns: Process[][] = [];
  processes.forEach((process) => {
    const at = depth.get(process.id)!;
    (columns[at] ??= []).push(process);
  });
  return columns;
}

// A product's processes as a flow from first to final, each with its
// owner, what follows it, and its items as cards under it.
export function ProcessFlow({
  processes,
  items,
  names,
  openItem,
  newItem,
  change,
  remove,
}: {
  processes: Process[];
  items: Item[];
  names: Names;
  openItem: (id: string) => void;
  newItem: (process: Process) => void;
  change: (process: Process) => void;
  remove: (process: Process) => void;
}) {
  const nameOfProcess = (id: string) =>
    processes.find((one) => one.id === id)?.name ?? id;
  return (
    <div
      role="list"
      aria-label="Flow"
      className="flex items-start gap-3 overflow-x-auto pb-2"
    >
      {flowColumns(processes).map((column, step) => (
        <div
          key={step}
          role="listitem"
          aria-label={`Step ${step + 1}`}
          className="flex w-56 shrink-0 flex-col gap-3"
        >
          {column.map((process) => {
            const next = process.next ?? [];
            const here = items.filter((item) => item.process === process.id);
            return (
              <section
                key={process.id}
                aria-label={process.name}
                className="flex flex-col gap-2 rounded-xl border bg-card p-3"
              >
                <h3 className="text-sm font-semibold break-words">
                  {process.name}
                </h3>
                <p className="text-xs text-muted-foreground">
                  Owner: {names(process.owner)}
                </p>
                <p className="text-xs text-muted-foreground">
                  {next.length
                    ? `Then: ${next.map(nameOfProcess).join(", ")}`
                    : "Final"}
                </p>
                {here.length > 0 && (
                  <ul
                    aria-label={`Items in ${process.name}`}
                    className="flex flex-col gap-1.5"
                  >
                    {here.map((item) => (
                      <li key={item.id}>
                        <button
                          type="button"
                          onClick={() => openItem(item.id)}
                          className="flex w-full flex-col items-start gap-1 rounded-lg border bg-background px-2.5 py-2 text-left hover:bg-muted/50"
                        >
                          <span className="text-sm break-words">
                            {item.title}
                          </span>
                          <StateBadge state={item.state} />
                        </button>
                      </li>
                    ))}
                  </ul>
                )}
                <div className="flex flex-wrap gap-1">
                  <Button
                    variant="outline"
                    size="sm"
                    aria-label={`New item in ${process.name}`}
                    onClick={() => newItem(process)}
                  >
                    New item
                  </Button>
                  <Button
                    variant="ghost"
                    size="sm"
                    aria-label={`Change ${process.name}`}
                    onClick={() => change(process)}
                  >
                    Change
                  </Button>
                  <Button
                    variant="ghost"
                    size="sm"
                    aria-label={`Remove ${process.name}`}
                    onClick={() => remove(process)}
                  >
                    Remove
                  </Button>
                </div>
              </section>
            );
          })}
        </div>
      ))}
    </div>
  );
}

// The form of a new process of a product, or of a change to one: its
// name, its owner and the processes that follow it.
export function ProcessForm({
  core,
  product,
  processes,
  editing,
  done,
}: {
  core: HubCore;
  product: string;
  processes: Process[];
  editing?: Process;
  done: () => void;
}) {
  const [name, setName] = useState(editing?.name ?? "");
  const [owner, setOwner] = useState(editing?.owner ?? "");
  const [next, setNext] = useState<string[]>(editing?.next ?? []);
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  // A process never follows itself.
  const others = processes.filter(({ id }) => id !== editing?.id);

  const submit = (event: React.FormEvent) => {
    event.preventDefault();
    if (!name.trim()) return;
    if (!owner) {
      setFailure("Choose who owns the process.");
      return;
    }
    setBusy(true);
    setFailure(undefined);
    const draft: ProcessDraft = { name, owner, next };
    (editing
      ? core.changeProcess(editing.id, draft)
      : core.addProcess(product, draft)
    ).then(done, (error) => {
      setFailure(`Couldn’t save the process: ${message(error)}`);
      setBusy(false);
    });
  };

  return (
    <form onSubmit={submit} className="flex flex-col gap-4 pt-2">
      <h1 className="text-2xl font-bold tracking-tight">
        {editing ? "Change process" : "New process"}
      </h1>
      <fieldset disabled={busy} className="flex flex-col gap-4">
        <label className="flex flex-col gap-1.5 text-sm font-medium">
          Name
          <Input
            value={name}
            onChange={(event) => setName(event.target.value)}
            className="font-normal"
          />
        </label>
        <WhoPicker core={core} label="Owner" value={owner} change={setOwner} />
        <fieldset className="flex flex-col gap-1.5">
          <legend className="text-sm font-medium">Next processes</legend>
          {others.length === 0 ? (
            <p className="text-sm text-muted-foreground">
              No other process yet.
            </p>
          ) : (
            <div className="flex flex-wrap gap-x-4 gap-y-2">
              {others.map(({ id, name }) => (
                <label key={id} className="flex items-center gap-2 text-sm">
                  <input
                    type="checkbox"
                    checked={next.includes(id)}
                    onChange={(event) =>
                      setNext((now) =>
                        event.target.checked
                          ? [...now, id]
                          : now.filter((one) => one !== id),
                      )
                    }
                    className="size-4 accent-primary"
                  />
                  {name}
                </label>
              ))}
            </div>
          )}
          <p className="text-xs text-muted-foreground">
            None makes it final; several make a branch.
          </p>
        </fieldset>
        {failure && (
          <p role="alert" className="text-xs text-danger">
            {failure}
          </p>
        )}
        <div className="flex justify-end gap-2">
          <Button type="button" variant="outline" onClick={done}>
            Cancel
          </Button>
          <Button type="submit" disabled={!name.trim()}>
            {busy ? "Saving…" : editing ? "Save" : "Add process"}
          </Button>
        </div>
      </fieldset>
    </form>
  );
}
