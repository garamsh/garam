import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { Badge } from "@garam/design/ui/badge";
import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { useCallback, useEffect, useState } from "react";

import { WhoPicker } from "./Groups";
import { type HubCore, ItemState, OWNER, type Process } from "./hub";
import { ItemForm, ItemView } from "./ItemView";
import { message } from "./message";
import { nameOf, type Names } from "./names";
import { ProcessFlow, ProcessForm } from "./ProcessFlow";
import { usePolled } from "./usePolled";

// What the screen shows: the list, one product, one item, or a product
// being written, the product's id where it changes one.
type Showing =
  | { at: "list" }
  | { at: "product"; id: string }
  | { at: "item"; id: string }
  | { at: "writing"; id?: string };

// The products, their processes and items, as the owner builds and
// runs them. opened is an item to show, as a clicked notification asks.
export function Products({
  core,
  opened,
}: {
  core: HubCore;
  opened?: { item: string };
}) {
  const participants = usePolled(core.participants).data;
  const groups = usePolled(core.groups);
  const names = nameOf([...(participants ?? []), ...(groups.data ?? [])]);
  const [showing, setShowing] = useState<Showing>({ at: "list" });
  // A group made in a form is named as soon as the form closes.
  const { refresh: refreshGroups } = groups;
  useEffect(refreshGroups, [refreshGroups, showing]);
  useEffect(() => {
    if (opened) setShowing({ at: "item", id: opened.item });
  }, [opened]);

  const list = () => setShowing({ at: "list" });
  const openProduct = (id: string) => setShowing({ at: "product", id });
  const openItem = (id: string) => setShowing({ at: "item", id });

  if (showing.at === "item")
    return (
      <ItemView
        key={showing.id}
        core={core}
        id={showing.id}
        names={names}
        open={openItem}
        back={(product) => (product ? openProduct(product) : list())}
      />
    );
  if (showing.at === "product")
    return (
      <ProductView
        key={showing.id}
        core={core}
        id={showing.id}
        names={names}
        back={list}
        edit={() => setShowing({ at: "writing", id: showing.id })}
        openItem={openItem}
      />
    );
  if (showing.at === "writing")
    return (
      <ProductForm
        core={core}
        id={showing.id}
        done={(id) => (id ? openProduct(id) : list())}
      />
    );
  return (
    <ProductList
      core={core}
      names={names}
      open={openProduct}
      openItem={openItem}
      create={() => setShowing({ at: "writing" })}
    />
  );
}

// The open items in processes the owner owns or leads a group of.
const waitingFor = (core: HubCore) =>
  core.items({ owner: OWNER, state: ItemState.StateOpen });

// How many items wait for the owner, beside the navigation's entry.
export function WaitingCount({ core }: { core: HubCore }) {
  const read = useCallback(() => waitingFor(core), [core]);
  const count = usePolled(read).data?.length ?? 0;
  if (count === 0) return null;
  return (
    <Badge
      aria-label={`${count} waiting for you`}
      className="ml-1.5 text-caption"
    >
      {count}
    </Badge>
  );
}

function ProductList({
  core,
  names,
  open,
  openItem,
  create,
}: {
  core: HubCore;
  names: Names;
  open: (id: string) => void;
  openItem: (id: string) => void;
  create: () => void;
}) {
  const { data: products, failure } = usePolled(core.products);
  const openItems = useCallback(
    () => core.items({ state: ItemState.StateOpen }),
    [core],
  );
  const counted = usePolled(openItems).data;
  const openIn = (product: string) =>
    counted?.filter((item) => item.product === product).length ?? 0;

  return (
    <div className="flex flex-col gap-4">
      <div className="flex items-center gap-3 pt-2">
        <h1 className="text-2xl font-bold tracking-tight">Products</h1>
        <Button className="ml-auto" onClick={create}>
          New product
        </Button>
      </div>
      <WaitingForYou core={core} openItem={openItem} />
      {failure && (
        <p role="alert" className="text-xs text-danger">
          Couldn’t read the products: {failure}
        </p>
      )}
      {products?.length === 0 && (
        <p className="text-sm text-muted-foreground">No products yet.</p>
      )}
      {products && products.length > 0 && (
        <ul
          aria-label="Products"
          className="divide-y rounded-xl border bg-card"
        >
          {products.map((product) => (
            <li key={product.id}>
              <button
                type="button"
                onClick={() => open(product.id)}
                className="flex w-full flex-col gap-0.5 px-4 py-3 text-left hover:bg-muted/50"
              >
                <span className="truncate text-sm font-semibold">
                  {product.name}
                </span>
                <span className="flex flex-wrap gap-x-2 text-xs text-muted-foreground">
                  <span>Managed by {names(product.manager)}</span>
                  {counted && <span>· {openIn(product.id)} open</span>}
                </span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

// The items waiting for the owner, each one step from its view.
function WaitingForYou({
  core,
  openItem,
}: {
  core: HubCore;
  openItem: (id: string) => void;
}) {
  const read = useCallback(async () => {
    const items = await waitingFor(core);
    const products = await Promise.all(
      [...new Set(items.map((item) => item.product))].map(core.product),
    );
    return { items, products };
  }, [core]);
  const { data, failure } = usePolled(read);
  const where = (product: string, process: string) => {
    const found = data?.products.find((one) => one.product.id === product);
    const at = found?.processes.find((one) => one.id === process);
    return `in ${at?.name ?? process} of ${found?.product.name ?? product}`;
  };

  return (
    <section aria-label="Waiting for you" className="flex flex-col gap-2">
      {failure && (
        <p role="alert" className="text-xs text-danger">
          Couldn’t read what waits for you: {failure}
        </p>
      )}
      {data && data.items.length > 0 && (
        <>
          <h2 className="text-sm font-semibold">Waiting for you</h2>
          <ul className="divide-y rounded-xl border bg-card">
            {data.items.map((item) => (
              <li key={item.id}>
                <button
                  type="button"
                  onClick={() => openItem(item.id)}
                  className="flex w-full flex-col gap-0.5 px-4 py-3 text-left hover:bg-muted/50"
                >
                  <span className="truncate text-sm font-semibold">
                    {item.title}
                  </span>
                  <span className="text-xs text-muted-foreground">
                    {where(item.product, item.process)}
                  </span>
                </button>
              </li>
            ))}
          </ul>
        </>
      )}
    </section>
  );
}

// What the product's page shows instead of its flow: a process or an
// item being written.
type Writing =
  { at: "process"; editing?: Process } | { at: "item"; process: Process };

function ProductView({
  core,
  id,
  names,
  back,
  edit,
  openItem,
}: {
  core: HubCore;
  id: string;
  names: Names;
  back: () => void;
  edit: () => void;
  openItem: (id: string) => void;
}) {
  const read = useCallback(async () => {
    const [shown, items] = await Promise.all([
      core.product(id),
      core.items({ product: id }),
    ]);
    return { ...shown, items };
  }, [core, id]);
  const { data, failure, refresh } = usePolled(read);
  const [writing, setWriting] = useState<Writing>();
  const [removing, setRemoving] = useState<"product" | Process>();

  if (data && writing?.at === "process")
    return (
      <ProcessForm
        core={core}
        product={id}
        processes={data.processes}
        editing={writing.editing}
        done={() => {
          setWriting(undefined);
          refresh();
        }}
      />
    );
  if (writing?.at === "item")
    return (
      <ItemForm
        core={core}
        process={writing.process}
        done={(item) => (item ? openItem(item.id) : setWriting(undefined))}
      />
    );

  return (
    <div className="flex flex-col gap-4">
      <div className="pt-2">
        <Button variant="ghost" size="sm" onClick={back}>
          All products
        </Button>
      </div>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          Couldn’t read the product: {failure}
        </p>
      )}
      {data && (
        <>
          <div className="flex items-start gap-3">
            <div className="flex min-w-0 flex-col gap-1">
              <h1 className="text-2xl font-bold tracking-tight break-words">
                {data.product.name}
              </h1>
              <p className="text-xs text-muted-foreground">
                Managed by {names(data.product.manager)}
              </p>
            </div>
            <div className="ml-auto flex shrink-0 gap-2">
              <Button variant="outline" onClick={edit}>
                Change
              </Button>
              <Button variant="outline" onClick={() => setRemoving("product")}>
                Remove
              </Button>
            </div>
          </div>
          <div className="flex items-center gap-3">
            <h2 className="text-sm font-semibold">Processes</h2>
            <Button
              variant="outline"
              size="sm"
              className="ml-auto"
              onClick={() => setWriting({ at: "process" })}
            >
              Add process
            </Button>
          </div>
          {data.processes.length === 0 ? (
            <p className="text-sm text-muted-foreground">
              No process yet. Add the first one; the processes after it make a
              chain or branches.
            </p>
          ) : (
            <ProcessFlow
              processes={data.processes}
              items={data.items}
              names={names}
              openItem={openItem}
              newItem={(process) => setWriting({ at: "item", process })}
              change={(process) =>
                setWriting({ at: "process", editing: process })
              }
              remove={setRemoving}
            />
          )}
          {removing === "product" && (
            <RemoveDialog
              title={`Remove “${data.product.name}”?`}
              description={`Its ${howMany(data.processes.length, "process", "processes")} and ${howMany(data.items.length, "item", "items")} go with it, for you and for every bot, and can’t be brought back.`}
              remove={() => core.removeProduct(id)}
              removed={back}
              close={() => setRemoving(undefined)}
            />
          )}
          {removing && removing !== "product" && (
            <RemoveDialog
              title={`Remove the process “${removing.name}”?`}
              description="A process that holds items, or that another names next, stays."
              remove={() => core.removeProcess(removing.id)}
              removed={() => {
                setRemoving(undefined);
                refresh();
              }}
              close={() => setRemoving(undefined)}
            />
          )}
        </>
      )}
    </div>
  );
}

const howMany = (n: number, one: string, many: string) =>
  `${n} ${n === 1 ? one : many}`;

function RemoveDialog({
  title,
  description,
  remove,
  removed,
  close,
}: {
  title: string;
  description: string;
  remove: () => Promise<void>;
  removed: () => void;
  close: () => void;
}) {
  const [working, setWorking] = useState(false);
  const [failure, setFailure] = useState<string>();
  const confirm = () => {
    setWorking(true);
    setFailure(undefined);
    remove().then(removed, (error) => {
      setFailure(`Couldn’t remove it: ${message(error)}`);
      setWorking(false);
    });
  };
  return (
    <AlertDialog open onOpenChange={(open) => !open && !working && close()}>
      <AlertDialogContent className="gap-3 p-6">
        <AlertDialogTitle className="text-xl font-bold">
          {title}
        </AlertDialogTitle>
        <AlertDialogDescription>{description}</AlertDialogDescription>
        {failure && (
          <p role="alert" className="text-xs text-danger">
            {failure}
          </p>
        )}
        <div className="flex justify-end gap-2">
          <AlertDialogCancel disabled={working}>Cancel</AlertDialogCancel>
          <Button variant="destructive" onClick={confirm} disabled={working}>
            Remove
          </Button>
        </div>
      </AlertDialogContent>
    </AlertDialog>
  );
}

// A product being written: a new one, or the one id names. A product
// needs a manager, which the form asks for before the core does.
function ProductForm({
  core,
  id,
  done,
}: {
  core: HubCore;
  id?: string;
  done: (id?: string) => void;
}) {
  const [name, setName] = useState("");
  const [manager, setManager] = useState("");
  // Absent while the product to change is read.
  const [ready, setReady] = useState(!id);
  const [readFailure, setReadFailure] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();

  useEffect(() => {
    if (!id) return;
    core.product(id).then(
      ({ product }) => {
        setName(product.name);
        setManager(product.manager);
        setReady(true);
      },
      (error) => setReadFailure(message(error)),
    );
  }, [core, id]);

  const save = (event: React.FormEvent) => {
    event.preventDefault();
    if (!name.trim()) return;
    if (!manager) {
      setFailure("Choose who manages the product.");
      return;
    }
    setBusy(true);
    setFailure(undefined);
    const draft = { name, manager };
    (id ? core.changeProduct(id, draft) : core.createProduct(draft)).then(
      (kept) => done(kept.id),
      (error) => {
        setFailure(`Couldn’t save the product: ${message(error)}`);
        setBusy(false);
      },
    );
  };

  return (
    <form onSubmit={save} className="flex flex-col gap-4 pt-2">
      <h1 className="text-2xl font-bold tracking-tight">
        {id ? "Change product" : "New product"}
      </h1>
      {readFailure && (
        <p role="alert" className="text-xs text-danger">
          Couldn’t read the product: {readFailure}
        </p>
      )}
      {ready && (
        // Nothing changes under a save on its way.
        <fieldset disabled={busy} className="flex flex-col gap-4">
          <label className="flex flex-col gap-1.5 text-sm font-medium">
            Name
            <Input
              value={name}
              onChange={(event) => setName(event.target.value)}
              className="font-normal"
            />
          </label>
          <WhoPicker
            core={core}
            label="Manager"
            value={manager}
            change={(chosen) => {
              setManager(chosen);
              setFailure(undefined);
            }}
          />
          {failure && (
            <p role="alert" className="text-xs text-danger">
              {failure}
            </p>
          )}
          <div className="flex justify-end gap-2">
            <Button type="button" variant="outline" onClick={() => done(id)}>
              Cancel
            </Button>
            <Button type="submit" disabled={!name.trim()}>
              {busy ? "Saving…" : id ? "Save" : "Create product"}
            </Button>
          </div>
        </fieldset>
      )}
    </form>
  );
}
