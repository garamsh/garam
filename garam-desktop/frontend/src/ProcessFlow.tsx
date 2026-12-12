import { Badge } from "@garam/design/ui/badge";
import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { useState } from "react";

import { WhoPicker } from "./Groups";
import type { HubCore, Item, ItemState, Process, ProcessDraft } from "./hub";
import { useT } from "./i18n";
import { message } from "./message";
import type { Word } from "./messages.en";
import type { Names } from "./names";

// An item's state in the screen's words.
export const STATES: Record<ItemState, Word | undefined> = {
  "": undefined,
  open: "item.state.open",
  waiting: "item.state.waiting",
  done: "item.state.done",
};

export function StateBadge({ state }: { state: ItemState }) {
  const t = useT();
  const word = STATES[state];
  return (
    <Badge variant={state === "open" ? "default" : "secondary"}>
      {word && t(word)}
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
  const t = useT();
  const nameOfProcess = (id: string) =>
    processes.find((one) => one.id === id)?.name ?? id;
  return (
    <div
      role="list"
      aria-label={t("flow.flow")}
      className="flex items-start gap-3 overflow-x-auto pb-2"
    >
      {flowColumns(processes).map((column, step) => (
        <div
          key={step}
          role="listitem"
          aria-label={t("flow.step", { number: step + 1 })}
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
                  {t("flow.owner", { name: names(process.owner) })}
                </p>
                <p className="text-xs text-muted-foreground">
                  {next.length
                    ? t("flow.then", {
                        names: next.map(nameOfProcess).join(", "),
                      })
                    : t("flow.final")}
                </p>
                {here.length > 0 && (
                  <ul
                    aria-label={t("flow.itemsIn", { name: process.name })}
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
                    aria-label={t("flow.newItemIn", { name: process.name })}
                    onClick={() => newItem(process)}
                  >
                    {t("flow.newItem")}
                  </Button>
                  <Button
                    variant="ghost"
                    size="sm"
                    aria-label={t("flow.changeNamed", { name: process.name })}
                    onClick={() => change(process)}
                  >
                    {t("flow.change")}
                  </Button>
                  <Button
                    variant="ghost"
                    size="sm"
                    aria-label={t("flow.removeNamed", { name: process.name })}
                    onClick={() => remove(process)}
                  >
                    {t("flow.remove")}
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
  const t = useT();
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
      setFailure(t("flow.chooseOwner"));
      return;
    }
    setBusy(true);
    setFailure(undefined);
    const draft: ProcessDraft = { name, owner, next };
    (editing
      ? core.changeProcess(editing.id, draft)
      : core.addProcess(product, draft)
    ).then(done, (error) => {
      setFailure(t("flow.saveFailed", { reason: message(error) }));
      setBusy(false);
    });
  };

  return (
    <form onSubmit={submit} className="flex flex-col gap-4 pt-2">
      <h1 className="text-2xl font-bold tracking-tight">
        {editing ? t("flow.changeProcess") : t("flow.newProcess")}
      </h1>
      <fieldset disabled={busy} className="flex flex-col gap-4">
        <label className="flex flex-col gap-1.5 text-sm font-medium">
          {t("flow.name")}
          <Input
            value={name}
            onChange={(event) => setName(event.target.value)}
            className="font-normal"
          />
        </label>
        <WhoPicker
          core={core}
          label={t("flow.ownerLabel")}
          value={owner}
          change={setOwner}
        />
        <fieldset className="flex flex-col gap-1.5">
          <legend className="text-sm font-medium">
            {t("flow.nextProcesses")}
          </legend>
          {others.length === 0 ? (
            <p className="text-sm text-muted-foreground">{t("flow.noOther")}</p>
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
          <p className="text-xs text-muted-foreground">{t("flow.nextHelp")}</p>
        </fieldset>
        {failure && (
          <p role="alert" className="text-xs text-danger">
            {failure}
          </p>
        )}
        <div className="flex justify-end gap-2">
          <Button type="button" variant="outline" onClick={done}>
            {t("flow.cancel")}
          </Button>
          <Button type="submit" disabled={!name.trim()}>
            {busy ? t("flow.saving") : editing ? t("flow.save") : t("flow.add")}
          </Button>
        </div>
      </fieldset>
    </form>
  );
}
