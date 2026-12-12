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

import { BotUsage } from "./BotUsage";
import { WhoPicker } from "./Groups";
import { type HubCore, ItemState, OWNER, type Process } from "./hub";
import { ItemForm, ItemView } from "./ItemView";
import { useT } from "./i18n";
import { message } from "./message";
import type { Word } from "./messages.en";
import { nameOf, type Names } from "./names";
import type { Core } from "./place";
import { ProcessFlow, ProcessForm } from "./ProcessFlow";
import { usePolled } from "./usePolled";

// What the screen shows: the list, one product, one item, or a product
// being written, the product's id where it changes one.
type Showing =
  | { at: "list" }
  | { at: "product"; id: string }
  | { at: "item"; id: string }
  | { at: "writing"; id?: string };

// The Store: the products, their processes and items, as the owner
// builds and runs them. opened is an item to show, as a clicked
// notification asks.
export function Products({
  core,
  org,
  opened,
}: {
  core: HubCore & Pick<Core, "botUsage">;
  // The organization the Store is of.
  org: string;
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
      org={org}
      open={openProduct}
      openItem={openItem}
      create={() => setShowing({ at: "writing" })}
    />
  );
}

// The open items in processes the owner owns or leads a group of.
const waitingFor = (core: HubCore) =>
  core.items({ owner: OWNER, state: ItemState.StateOpen });

// How many items wait for the owner.
export function useWaitingCount(core: HubCore) {
  const read = useCallback(() => waitingFor(core), [core]);
  return usePolled(read).data?.length ?? 0;
}

// That count, beside the menu's Store.
export function WaitingCount({ count }: { count: number }) {
  const t = useT();
  return (
    <Badge
      aria-label={t("store.waitingCount", { count })}
      className="ml-1.5 text-caption"
    >
      {count}
    </Badge>
  );
}

function ProductList({
  core,
  org,
  open,
  openItem,
  create,
}: {
  core: HubCore & Pick<Core, "botUsage">;
  org: string;
  open: (id: string) => void;
  openItem: (id: string) => void;
  create: () => void;
}) {
  const t = useT();
  const { data: products, failure } = usePolled(core.products);

  return (
    <div className="flex flex-col gap-4">
      <div className="flex items-center gap-3 pt-2">
        <h1 className="text-2xl font-bold tracking-tight">
          {t("store.title")}
        </h1>
        <Button className="ml-auto" onClick={create}>
          {t("store.newProduct")}
        </Button>
      </div>
      <BotUsage core={core} org={org} />
      <WaitingForYou core={core} openItem={openItem} />
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {t("store.readFailed", { reason: failure })}
        </p>
      )}
      {products?.length === 0 && (
        <p className="text-sm text-muted-foreground">{t("store.none")}</p>
      )}
      {products && products.length > 0 && (
        <ul
          aria-label={t("store.products")}
          className="grid grid-cols-[repeat(auto-fill,minmax(14rem,1fr))] gap-3"
        >
          {products.map((product) => (
            <li key={product.id}>
              <button
                type="button"
                onClick={() => open(product.id)}
                className="flex h-full w-full flex-col gap-2 overflow-hidden rounded-xl border bg-card p-4 text-left hover:bg-muted/50"
              >
                <span className="text-sm font-semibold break-words">
                  {product.name}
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
  const t = useT();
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
    return t("store.where", {
      process: at?.name ?? process,
      product: found?.product.name ?? product,
    });
  };

  return (
    <section aria-label={t("store.waiting")} className="flex flex-col gap-2">
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {t("store.waitingFailed", { reason: failure })}
        </p>
      )}
      {data && data.items.length > 0 && (
        <>
          <h2 className="text-sm font-semibold">{t("store.waiting")}</h2>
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
  const t = useT();
  const howMany = (n: number, one: Word, many: Word) =>
    t(n === 1 ? one : many, { count: n });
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
          {t("store.all")}
        </Button>
      </div>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {t("store.productFailed", { reason: failure })}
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
                {t("store.managedBy", { name: names(data.product.manager) })}
              </p>
            </div>
            <div className="ml-auto flex shrink-0 gap-2">
              <Button variant="outline" onClick={edit}>
                {t("store.change")}
              </Button>
              <Button variant="outline" onClick={() => setRemoving("product")}>
                {t("store.remove")}
              </Button>
            </div>
          </div>
          <div className="flex items-center gap-3">
            <h2 className="text-sm font-semibold">{t("store.processes")}</h2>
            <Button
              variant="outline"
              size="sm"
              className="ml-auto"
              onClick={() => setWriting({ at: "process" })}
            >
              {t("store.addProcess")}
            </Button>
          </div>
          {data.processes.length === 0 ? (
            <p className="text-sm text-muted-foreground">
              {t("store.noProcess")}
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
              title={t("store.removeProduct", { name: data.product.name })}
              description={t("store.removeProductBody", {
                processes: howMany(
                  data.processes.length,
                  "store.processCount",
                  "store.processesCount",
                ),
                items: howMany(
                  data.items.length,
                  "store.itemCount",
                  "store.itemsCount",
                ),
              })}
              remove={() => core.removeProduct(id)}
              removed={back}
              close={() => setRemoving(undefined)}
            />
          )}
          {removing && removing !== "product" && (
            <RemoveDialog
              title={t("store.removeProcess", { name: removing.name })}
              description={t("store.removeProcessBody")}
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
  const t = useT();
  const [working, setWorking] = useState(false);
  const [failure, setFailure] = useState<string>();
  const confirm = () => {
    setWorking(true);
    setFailure(undefined);
    remove().then(removed, (error) => {
      setFailure(t("store.removeFailed", { reason: message(error) }));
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
          <AlertDialogCancel disabled={working}>
            {t("store.cancel")}
          </AlertDialogCancel>
          <Button variant="destructive" onClick={confirm} disabled={working}>
            {t("store.remove")}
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
  const t = useT();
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
      setFailure(t("store.chooseManager"));
      return;
    }
    setBusy(true);
    setFailure(undefined);
    const draft = { name, manager };
    (id ? core.changeProduct(id, draft) : core.createProduct(draft)).then(
      (kept) => done(kept.id),
      (error) => {
        setFailure(t("store.saveFailed", { reason: message(error) }));
        setBusy(false);
      },
    );
  };

  return (
    <form onSubmit={save} className="flex flex-col gap-4 pt-2">
      <h1 className="text-2xl font-bold tracking-tight">
        {id ? t("store.changeProduct") : t("store.newProduct")}
      </h1>
      {readFailure && (
        <p role="alert" className="text-xs text-danger">
          {t("store.productFailed", { reason: readFailure })}
        </p>
      )}
      {ready && (
        // Nothing changes under a save on its way.
        <fieldset disabled={busy} className="flex flex-col gap-4">
          <label className="flex flex-col gap-1.5 text-sm font-medium">
            {t("store.name")}
            <Input
              value={name}
              onChange={(event) => setName(event.target.value)}
              className="font-normal"
            />
          </label>
          <WhoPicker
            core={core}
            label={t("store.manager")}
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
              {t("store.cancel")}
            </Button>
            <Button type="submit" disabled={!name.trim()}>
              {busy
                ? t("store.saving")
                : id
                  ? t("store.save")
                  : t("store.create")}
            </Button>
          </div>
        </fieldset>
      )}
    </form>
  );
}
