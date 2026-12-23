import { Badge } from "@garam/design/ui/badge";
import { useHeld } from "@garam/design/hooks/use-held";
import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { Textarea } from "@garam/design/ui/textarea";
import { StoreIcon } from "lucide-react";
import { useCallback, useEffect, useState } from "react";

import { useT } from "./i18n";
import { EmptyPane } from "./EmptyPane";
import { message } from "./message";
import type { Word } from "./messages.en";
import type { Core } from "./place";
import type { Board, MakerProduct, Order, OrderDetail } from "./shop";
import { OrderFiles } from "./OrderFiles";
import { readUpload, STORE_KINDS } from "./shopFiles";
import { useStateWord } from "./StoreOrders";

export type OProductsCore = Pick<
  Core,
  | "orgProducts"
  | "productBoard"
  | "finishProductItem"
  | "receivedOrders"
  | "receivedOrder"
  | "receivedOrderFile"
  | "addOrderResult"
  | "removeOrderResult"
  | "sayToOrderer"
  | "promoteProduct"
  | "publishProduct"
>;

const ITEM_STATES: Record<string, Word> = {
  open: "maker.item.open",
  waiting: "maker.item.waiting",
  done: "maker.item.done",
};

// What a GRN names, for a person to read where no name comes with it.
const last = (grn: string) => grn.slice(grn.lastIndexOf("/") + 1);

type Tab = "work" | "orders" | "about";

// No files chosen, before any are.
const NO_FILES: File[] = [];

// An organization's products (ADR-0266, mockup 9): each product's work
// board with the process every item sits at, the orders it received
// with the conversation with the orderer, and what the Store shows of
// it. garam keeps all of it, so what is read here is what the
// organization's server holds.
export function OProducts({ core, org }: { core: OProductsCore; org: string }) {
  const t = useT();
  const [products, setProducts] = useState<MakerProduct[]>();
  const [chosen, setChosen] = useHeld<string | undefined>(
    { org, screen: "products", id: "open" },
    undefined,
  );
  const [tab, setTab] = useHeld<Tab>(
    { org, screen: "products", id: "part" },
    "work",
  );
  const [failure, setFailure] = useState<string>();
  useEffect(() => {
    let current = true;
    core.orgProducts(org).then(
      (read) => {
        if (!current) return;
        setProducts(read);
        setChosen((was) =>
          // The first with something waiting, where one has.
          read.some((one) => one.id === was)
            ? was
            : (read.find((one) => one.openItems > 0) ?? read[0])?.id,
        );
      },
      (error) =>
        current &&
        setFailure(t("maker.readFailed", { reason: message(error) })),
    );
    return () => {
      current = false;
    };
  }, [core, org, t]);
  const product = products?.find((one) => one.id === chosen);
  // What a change of the product (the Store's switch, its words)
  // answers replaces what the list held.
  const changed = (next: MakerProduct) =>
    setProducts((all) => all?.map((one) => (one.id === next.id ? next : one)));
  return (
    <section aria-label={t("maker.title")} className="flex flex-col gap-4">
      <h1 className="pt-2 screen-title">{t("maker.title")}</h1>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      {products && products.length === 0 && (
        <EmptyPane icon={StoreIcon} line={t("maker.empty")} />
      )}
      {products && products.length > 0 && (
        <ul aria-label={t("maker.title")} className="flex flex-wrap gap-2">
          {products.map((one) => (
            <li key={one.id}>
              <Button
                variant={one.id === chosen ? "default" : "outline"}
                size="sm"
                aria-current={one.id === chosen ? "true" : undefined}
                onClick={() => setChosen(one.id)}
              >
                {one.name}
              </Button>
            </li>
          ))}
        </ul>
      )}
      {product && (
        <>
          <header className="flex flex-wrap items-center gap-2">
            <h2 className="text-xl font-semibold">{product.name}</h2>
            <Badge variant="secondary">
              {product.published ? t("maker.inStore") : t("maker.notInStore")}
            </Badge>
            <span className="text-xs text-muted-foreground">
              {t("maker.openItems", { count: String(product.openItems) })}
            </span>
          </header>
          <div role="tablist" className="flex gap-2">
            {(["work", "orders", "about"] as const).map((one) => (
              <Button
                key={one}
                role="tab"
                aria-selected={tab === one}
                variant={tab === one ? "default" : "outline"}
                size="sm"
                onClick={() => setTab(one)}
              >
                {t(`maker.${one}`)}
              </Button>
            ))}
          </div>
          {tab === "work" && (
            <WorkBoard key={product.id} core={core} org={org} id={product.id} />
          )}
          {tab === "orders" && (
            <Orders key={product.id} core={core} org={org} id={product.id} />
          )}
          {tab === "about" && (
            <About
              key={product.id}
              core={core}
              org={org}
              product={product}
              changed={changed}
            />
          )}
        </>
      )}
    </section>
  );
}

// The processes of a product in the order they run, each with the
// items at it.
function WorkBoard({
  core,
  org,
  id,
}: {
  core: Pick<OProductsCore, "productBoard" | "finishProductItem">;
  org: string;
  id: string;
}) {
  const t = useT();
  const [board, setBoard] = useState<Board>();
  const [failure, setFailure] = useState<string>();
  const [busy, setBusy] = useState(false);
  const read = useCallback(
    () =>
      core.productBoard(org, id).then(
        (one) => setBoard(one),
        (error) =>
          setFailure(t("maker.readFailed", { reason: message(error) })),
      ),
    [core, org, id, t],
  );
  useEffect(() => {
    let current = true;
    core.productBoard(org, id).then(
      (one) => current && setBoard(one),
      (error) =>
        current &&
        setFailure(t("maker.readFailed", { reason: message(error) })),
    );
    return () => {
      current = false;
    };
  }, [core, org, id, t]);
  const finish = (item: string) => {
    setBusy(true);
    setFailure(undefined);
    core.finishProductItem(org, item).then(
      async () => {
        await read();
        setBusy(false);
      },
      (error) => {
        setFailure(t("maker.actFailed", { reason: message(error) }));
        setBusy(false);
      },
    );
  };
  return (
    <div className="flex flex-col gap-3">
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      {board && board.processes.length === 0 && (
        <p className="text-sm text-muted-foreground">{t("maker.noProcess")}</p>
      )}
      {board && board.processes.length > 0 && (
        <ol className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
          {board.processes.map((process) => {
            const items = board.items.filter(
              (item) => item.process === process.id,
            );
            return (
              <li
                key={process.id}
                className="flex flex-col gap-2 rounded-xl border bg-card p-3"
              >
                <div className="flex flex-col">
                  <span className="text-sm font-semibold">{process.name}</span>
                  <span className="text-xs text-muted-foreground">
                    {t("maker.lead", { name: last(process.owner) })}
                  </span>
                </div>
                {items.length === 0 ? (
                  <p className="text-xs text-muted-foreground">
                    {t("maker.noItem")}
                  </p>
                ) : (
                  <ul className="flex flex-col gap-2">
                    {items.map((item) => (
                      <li
                        key={item.id}
                        className="flex flex-col gap-1 rounded-lg border p-2"
                      >
                        <span className="text-sm">{item.title}</span>
                        {item.content && (
                          <span className="text-xs text-muted-foreground">
                            {item.content}
                          </span>
                        )}
                        <span className="flex items-center gap-2">
                          <Badge variant="secondary">
                            {ITEM_STATES[item.state]
                              ? t(ITEM_STATES[item.state])
                              : item.state}
                          </Badge>
                          {item.state !== "done" && (
                            <Button
                              variant="outline"
                              size="sm"
                              disabled={busy}
                              aria-label={`${t("maker.finish")}: ${item.title}`}
                              onClick={() => finish(item.id)}
                            >
                              {t("maker.finish")}
                            </Button>
                          )}
                        </span>
                      </li>
                    ))}
                  </ul>
                )}
              </li>
            );
          })}
        </ol>
      )}
    </div>
  );
}

// The orders a product received, each opening its conversation.
function Orders({
  core,
  org,
  id,
}: {
  core: Pick<
    OProductsCore,
    | "receivedOrders"
    | "receivedOrder"
    | "sayToOrderer"
    | "receivedOrderFile"
    | "addOrderResult"
    | "removeOrderResult"
  >;
  org: string;
  id: string;
}) {
  const t = useT();
  const stateWord = useStateWord();
  const [orders, setOrders] = useState<Order[]>();
  const [opened, setOpened] = useState<string>();
  const [failure, setFailure] = useState<string>();
  useEffect(() => {
    let current = true;
    core.receivedOrders(org, id).then(
      (read) => current && setOrders(read),
      (error) =>
        current &&
        setFailure(t("maker.readFailed", { reason: message(error) })),
    );
    return () => {
      current = false;
    };
  }, [core, org, id, t]);
  if (opened)
    return (
      <ReceivedOrder
        core={core}
        org={org}
        id={opened}
        back={() => setOpened(undefined)}
      />
    );
  return (
    <div className="flex flex-col gap-3">
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      {orders && orders.length === 0 && (
        <p className="text-sm text-muted-foreground">{t("maker.noOrders")}</p>
      )}
      {orders && orders.length > 0 && (
        <ul
          aria-label={t("maker.orders")}
          className="divide-y rounded-xl border bg-card"
        >
          {orders.map((order) => (
            <li key={order.id}>
              <button
                type="button"
                onClick={() => setOpened(order.id)}
                className="flex w-full items-center justify-between gap-3 px-4 py-3 text-left hover:bg-accent"
              >
                <span className="flex min-w-0 flex-col">
                  <span className="truncate text-sm font-semibold">
                    {order.title}
                  </span>
                  <span className="text-xs text-muted-foreground">
                    {t("maker.from", { name: last(order.placedBy) })} ·{" "}
                    {new Date(order.placedAt).toLocaleDateString()}
                  </span>
                </span>
                <Badge variant="secondary">{stateWord(order.state)}</Badge>
                {order.state === "open" && order.turn === "maker" && (
                  <Badge>{t("maker.order.turn.maker")}</Badge>
                )}
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

// One received order: what was asked, the steps, the result and the
// conversation, to which the maker writes.
function ReceivedOrder({
  core,
  org,
  id,
  back,
}: {
  core: Pick<
    OProductsCore,
    | "receivedOrder"
    | "sayToOrderer"
    | "receivedOrderFile"
    | "addOrderResult"
    | "removeOrderResult"
  >;
  org: string;
  id: string;
  back: () => void;
}) {
  const t = useT();
  const stateWord = useStateWord();
  const [detail, setDetail] = useState<OrderDetail>();
  const [failure, setFailure] = useState<string>();
  const [body, setBody, dropBody] = useHeld(
    { org, screen: "orderReply", id },
    "",
  );
  const [busy, setBusy] = useState(false);
  const [chosen, setChosen, dropChosen] = useHeld<File[]>(
    { org, screen: "orderResults", id },
    NO_FILES,
  );
  const [picker, setPicker] = useState(0);
  const read = useCallback(
    () =>
      core.receivedOrder(org, id).then(
        (one) => setDetail(one),
        (error) =>
          setFailure(t("maker.readFailed", { reason: message(error) })),
      ),
    [core, org, id, t],
  );
  useEffect(() => {
    let current = true;
    core.receivedOrder(org, id).then(
      (one) => current && setDetail(one),
      (error) =>
        current &&
        setFailure(t("maker.readFailed", { reason: message(error) })),
    );
    return () => {
      current = false;
    };
  }, [core, org, id, t]);
  const send = () => {
    setBusy(true);
    setFailure(undefined);
    core.sayToOrderer(org, id, body.trim()).then(
      async () => {
        dropBody();
        await read();
        setBusy(false);
      },
      (error) => {
        setFailure(t("maker.actFailed", { reason: message(error) }));
        setBusy(false);
      },
    );
  };
  // Hands each file chosen over, one by one, and reads the order again.
  const handOver = () => {
    setBusy(true);
    setFailure(undefined);
    (async () => {
      for (const file of chosen)
        await core.addOrderResult(org, id, await readUpload(file));
      dropChosen();
      setPicker((was) => was + 1);
      await read();
    })().then(
      () => setBusy(false),
      (error) => {
        setFailure(t("maker.actFailed", { reason: message(error) }));
        setBusy(false);
      },
    );
  };
  const takeBack = async (file: string) => {
    await core.removeOrderResult(org, id, file);
    await read();
  };
  if (!detail)
    return failure ? (
      <p role="alert" className="text-xs text-danger">
        {failure}
      </p>
    ) : null;
  const { order, steps, messages, files } = detail;
  const attached = files.filter((file) => file.role === "attachment");
  const results = files.filter((file) => file.role === "result");
  const readFile = (file: string) => core.receivedOrderFile(org, id, file);
  const when = (at: string) => new Date(at).toLocaleString();
  return (
    <div className="flex flex-col gap-4">
      <div>
        <Button variant="ghost" size="sm" onClick={back}>
          {t("maker.orders")}
        </Button>
      </div>
      <header className="flex flex-col gap-1">
        <h3 className="text-lg font-semibold">{order.title}</h3>
        <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
          <Badge variant="secondary">{stateWord(order.state)}</Badge>
          {order.state === "open" && (
            <Badge>{t(`maker.order.turn.${order.turn}` as Word)}</Badge>
          )}
          <span>{t("maker.from", { name: last(order.placedBy) })}</span>
          <span>{when(order.placedAt)}</span>
        </div>
      </header>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      {order.request && (
        <p className="text-sm whitespace-pre-wrap">{order.request}</p>
      )}
      {attached.length > 0 && (
        <section className="flex flex-col gap-1">
          <h4 className="text-sm font-semibold">{t("maker.order.attached")}</h4>
          <OrderFiles files={attached} read={readFile} />
        </section>
      )}
      {steps.length > 0 && (
        <ol className="flex flex-col gap-1 text-sm">
          {steps.map((step) => (
            <li key={`${step.process}-${step.at}`}>
              {step.process}{" "}
              <span className="text-muted-foreground">{when(step.at)}</span>
            </li>
          ))}
        </ol>
      )}
      {order.result && (
        <p className="text-sm whitespace-pre-wrap">{order.result}</p>
      )}
      <section className="flex flex-col gap-2">
        <h4 className="text-sm font-semibold">
          {t("maker.order.resultFiles")}
        </h4>
        <OrderFiles
          files={results}
          read={readFile}
          remove={takeBack}
          removeLabel={(name) => t("maker.order.removeResult", { name })}
        />
        {order.state !== "withdrawn" && (
          <div className="flex items-center gap-2">
            <Input
              key={picker}
              type="file"
              multiple
              aria-label={t("maker.order.addResult")}
              onChange={(event) =>
                setChosen(Array.from(event.target.files ?? []))
              }
            />
            <Button
              size="sm"
              disabled={busy || chosen.length === 0}
              onClick={handOver}
            >
              {busy
                ? t("maker.order.addingResult")
                : t("maker.order.addResultSend")}
            </Button>
          </div>
        )}
      </section>
      <ul className="flex flex-col gap-2">
        {messages.map((one) => (
          <li key={one.id} className="rounded-md border p-3 text-sm">
            <div className="text-xs text-muted-foreground">
              {last(one.author)} · {when(one.at)}
            </div>
            <p className="whitespace-pre-wrap">{one.body}</p>
          </li>
        ))}
      </ul>
      {order.state !== "withdrawn" && (
        <div className="flex flex-col gap-2">
          <label className="flex flex-col gap-1 text-sm">
            <span>{t("maker.reply")}</span>
            <Textarea
              rows={3}
              value={body}
              onChange={(event) => setBody(event.target.value)}
            />
          </label>
          <div>
            <Button
              size="sm"
              disabled={busy || body.trim() === ""}
              onClick={send}
            >
              {t("maker.replySend")}
            </Button>
          </div>
        </div>
      )}
    </div>
  );
}

// What the Store shows of the product, with the switch that shows it
// there. The platform says what a showing still needs.
function About({
  core,
  org,
  product,
  changed,
}: {
  core: Pick<OProductsCore, "promoteProduct" | "publishProduct">;
  org: string;
  product: MakerProduct;
  changed: (next: MakerProduct) => void;
}) {
  const t = useT();
  const [title, setTitle] = useState(product.promotion.title);
  const [summary, setSummary] = useState(product.promotion.summary);
  const [introduction, setIntroduction] = useState(
    product.promotion.introduction,
  );
  const [kind, setKind] = useState(product.promotion.kind);
  const [hours, setHours] = useState(String(product.promotion.durationHours));
  const [saved, setSaved] = useState(false);
  const [failure, setFailure] = useState<string>();
  const [busy, setBusy] = useState(false);
  const run = (send: () => Promise<MakerProduct>, saved: boolean) => {
    setBusy(true);
    setFailure(undefined);
    setSaved(false);
    send().then(
      (next) => {
        changed(next);
        setSaved(saved);
        setBusy(false);
      },
      (error) => {
        setFailure(t("maker.actFailed", { reason: message(error) }));
        setBusy(false);
      },
    );
  };
  return (
    <div className="flex flex-col gap-6">
      <form
        className="flex flex-col gap-3"
        onSubmit={(event) => {
          event.preventDefault();
          run(
            () =>
              core.promoteProduct(org, product.id, {
                title: title.trim(),
                summary: summary.trim(),
                introduction,
                hasImage: product.promotion.hasImage,
                kind,
                durationHours: Number(hours) || 0,
              }),
            true,
          );
        }}
      >
        <label className="flex flex-col gap-1 text-sm">
          <span>{t("maker.about.title")}</span>
          <Input
            maxLength={200}
            value={title}
            onChange={(event) => setTitle(event.target.value)}
          />
        </label>
        <label className="flex flex-col gap-1 text-sm">
          <span>{t("maker.about.summary")}</span>
          <Input
            maxLength={300}
            value={summary}
            onChange={(event) => setSummary(event.target.value)}
          />
        </label>
        <label className="flex flex-col gap-1 text-sm">
          <span>{t("maker.about.kind")}</span>
          <select
            value={kind}
            onChange={(event) => setKind(event.target.value)}
            className="h-8 rounded-lg border bg-background px-2 text-sm"
          >
            {STORE_KINDS.map((one) => (
              <option key={one} value={one}>
                {t(`shop.kind.${one}` as Word)}
              </option>
            ))}
          </select>
        </label>
        <label className="flex flex-col gap-1 text-sm">
          <span>{t("maker.about.duration")}</span>
          <Input
            type="number"
            min={0}
            max={8760}
            value={hours}
            onChange={(event) => setHours(event.target.value)}
          />
        </label>
        <label className="flex flex-col gap-1 text-sm">
          <span>{t("maker.about.introduction")}</span>
          <Textarea
            rows={8}
            value={introduction}
            onChange={(event) => setIntroduction(event.target.value)}
          />
        </label>
        <div className="flex items-center gap-3">
          <Button type="submit" size="sm" disabled={busy}>
            {t("maker.about.save")}
          </Button>
          {saved && <p role="status">{t("maker.about.saved")}</p>}
        </div>
      </form>
      <div className="flex flex-col gap-2">
        <p className="text-xs text-muted-foreground">
          {t("maker.about.needs")}
        </p>
        <div>
          <Button
            variant="outline"
            size="sm"
            disabled={busy}
            onClick={() =>
              run(
                () => core.publishProduct(org, product.id, !product.published),
                false,
              )
            }
          >
            {product.published
              ? t("maker.about.unpublish")
              : t("maker.about.publish")}
          </Button>
        </div>
      </div>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
    </div>
  );
}
