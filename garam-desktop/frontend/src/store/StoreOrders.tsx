import { useHeld, useHeldAct } from "@garam/design/hooks/use-held";
import { Badge } from "@garam/design/ui/badge";
import { Button } from "@garam/design/ui/button";
import { Textarea } from "@garam/design/ui/textarea";
import { useCallback, useEffect, useState } from "react";

import { useFormat, useT } from "../i18n";
import { message } from "../lib/message";
import type { Word } from "../messages.en";
import type { StoreCore } from "./Store";
import { OrderFiles } from "./OrderFiles";
import type { Order, OrderDetail } from "../core/shop";

const STATES: Record<string, Word> = {
  open: "shop.state.open",
  delivered: "shop.state.delivered",
  withdrawn: "shop.state.withdrawn",
};

// The state of an order, in words.
export function useStateWord() {
  const t = useT();
  return (state: string) => (STATES[state] ? t(STATES[state]) : state);
}

// The state of an order the person placed: Your turn where it is open
// and waits for them, else the state (ADR-0275).
function useOrdererState() {
  const t = useT();
  const stateWord = useStateWord();
  return (order: Order) =>
    order.state === "open" && order.turn === "orderer"
      ? t("shop.order.turn.orderer")
      : stateWord(order.state);
}

// The person's orders, the newest first, as the column's list: each
// with its state, the one shown marked, opening its order. It reads
// again when `reload` changes, so an order just placed or withdrawn is
// listed as it now stands.
export function StoreOrders({
  core,
  open,
  selected,
  reload,
}: {
  core: Pick<StoreCore, "myOrders">;
  open: (id: string) => void;
  selected?: string;
  reload?: unknown;
}) {
  const t = useT();
  const stateWord = useOrdererState();
  const [orders, setOrders] = useState<Order[]>();
  const [failure, setFailure] = useState<string>();
  useEffect(() => {
    let current = true;
    core.myOrders().then(
      (read) => {
        if (!current) return;
        setOrders(read);
        setFailure(undefined);
      },
      (error) =>
        current && setFailure(t("shop.readFailed", { reason: message(error) })),
    );
    return () => {
      current = false;
    };
  }, [core, t, reload]);
  return (
    <div className="flex flex-col gap-1">
      {failure && (
        <p role="alert" className="px-2 text-xs text-danger">
          {failure}
        </p>
      )}
      {orders && orders.length === 0 && (
        <p className="px-2 text-sm text-muted-foreground">
          {t("shop.noOrders")}
        </p>
      )}
      {orders && orders.length > 0 && (
        <ul aria-label={t("shop.yourOrders")} className="flex flex-col gap-0.5">
          {orders.map((order) => (
            <li key={order.id}>
              <button
                type="button"
                onClick={() => open(order.id)}
                aria-current={order.id === selected || undefined}
                className={`flex w-full items-center gap-2 min-h-8 rounded-md px-2 py-1 text-left text-sm transition-colors hover:bg-sidebar-accent ${order.id === selected ? "bg-sidebar-accent font-medium" : ""}`}
              >
                <span className="flex min-w-0 flex-1 flex-col">
                  <span className="truncate text-sm font-semibold">
                    {order.title}
                  </span>
                  <span className="truncate text-xs text-muted-foreground">
                    {order.productName}
                  </span>
                </span>
                <Badge variant="secondary">{stateWord(order)}</Badge>
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

// Which act on the order is being written: a message, or a request for
// changes.
type Writing = "message" | "changes";

// One order of the person: its request, the steps its work took, the
// result and the conversation with the maker, where the person may
// write, ask for changes to what was delivered, or withdraw an open
// order.
export function StoreOrder({
  core,
  id,
  back,
}: {
  core: Pick<
    StoreCore,
    "myOrder" | "myOrderFile" | "sayToMaker" | "askChanges" | "withdrawOrder"
  >;
  id: string;
  back: () => void;
}) {
  const t = useT();
  const format = useFormat();
  const stateWord = useOrdererState();
  const [detail, setDetail] = useState<OrderDetail>();
  const [failure, setFailure] = useState<string>();
  const about = { org: "", screen: "myOrder" };
  const [writing, setWriting] = useHeld<Writing | undefined>(
    { ...about, id: `${id}/writing` },
    undefined,
  );
  const [body, setBody, dropBody] = useHeld({ ...about, id: `${id}/body` }, "");
  // A question to confirm is not held: come back to, nothing asks.
  const [asking, setAsking] = useState(false);
  const [{ busy = false, failure: actFailure }, run] = useHeldAct({
    ...about,
    id: `${id}/act`,
  });

  const read = useCallback(
    () =>
      core.myOrder(id).then(
        (order) => setDetail(order),
        (error) => setFailure(t("shop.readFailed", { reason: message(error) })),
      ),
    [core, id, t],
  );
  useEffect(() => {
    let current = true;
    core.myOrder(id).then(
      (order) => current && setDetail(order),
      (error) =>
        current && setFailure(t("shop.readFailed", { reason: message(error) })),
    );
    return () => {
      current = false;
    };
    // An act that ended, here or on a screen since left, is read back.
  }, [core, id, t, busy]);

  // Does one act, then reads the order again, which is what garam now holds.
  const act = (send: () => Promise<void>) =>
    run(
      async () => {
        await send();
        setWriting(undefined);
        setAsking(false);
        dropBody();
        await read();
      },
      (error) => t("shop.order.actFailed", { reason: message(error) }),
    );

  if (!detail)
    return failure ? (
      <p role="alert" className="text-xs text-danger">
        {failure}
      </p>
    ) : null;
  const { order, steps, messages, files } = detail;
  const attached = files.filter((file) => file.role === "attachment");
  const results = files.filter((file) => file.role === "result");
  const readFile = (file: string) => core.myOrderFile(id, file);
  const when = (at: string) =>
    format.dateTime(at, { dateStyle: "medium", timeStyle: "short" });
  return (
    <div className="flex flex-col gap-4">
      <div>
        <Button variant="ghost" size="sm" onClick={back}>
          {t("shop.yourOrders")}
        </Button>
      </div>
      <header className="flex flex-col gap-1">
        <h2 className="text-xl font-semibold">{order.title}</h2>
        <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
          <Badge variant="secondary">{stateWord(order)}</Badge>
          <span>{order.productName}</span>
          <span>{when(order.placedAt)}</span>
        </div>
      </header>
      {(actFailure ?? failure) && (
        <p role="alert" className="text-xs text-danger">
          {actFailure ?? failure}
        </p>
      )}
      {order.request && (
        <section className="flex flex-col gap-1">
          <h3 className="text-sm font-semibold">{t("shop.order.request")}</h3>
          <p className="text-sm whitespace-pre-wrap">{order.request}</p>
        </section>
      )}
      {attached.length > 0 && (
        <section className="flex flex-col gap-1">
          <h3 className="text-sm font-semibold">
            {t("shop.order.attachments")}
          </h3>
          <OrderFiles files={attached} read={readFile} />
        </section>
      )}
      <section className="flex flex-col gap-1">
        <h3 className="text-sm font-semibold">{t("shop.order.steps")}</h3>
        <ol className="flex flex-col gap-1 text-sm">
          <li>
            {t("shop.order.sent")}{" "}
            <span className="text-muted-foreground">
              {when(order.placedAt)}
            </span>
          </li>
          {steps.map((step) => (
            <li key={`${step.process}-${step.at}`}>
              {step.process}{" "}
              <span className="text-muted-foreground">{when(step.at)}</span>
            </li>
          ))}
          {order.deliveredAt && (
            <li>
              {t("shop.order.deliveredStep")}{" "}
              <span className="text-muted-foreground">
                {when(order.deliveredAt)}
              </span>
            </li>
          )}
        </ol>
      </section>
      <section className="flex flex-col gap-1">
        <h3 className="text-sm font-semibold">{t("shop.order.results")}</h3>
        {order.result ? (
          <p className="text-sm whitespace-pre-wrap">{order.result}</p>
        ) : (
          <p className="text-sm text-muted-foreground">
            {t("shop.order.noResult")}
          </p>
        )}
        {results.length > 0 && (
          <>
            <h4 className="text-xs font-semibold">{t("shop.order.files")}</h4>
            <OrderFiles files={results} read={readFile} />
          </>
        )}
      </section>
      <section className="flex flex-col gap-2">
        <h3 className="text-sm font-semibold">
          {t("shop.order.talk", { maker: order.maker })}
        </h3>
        {messages.length === 0 ? (
          <p className="text-sm text-muted-foreground">
            {t("shop.order.noMessages")}
          </p>
        ) : (
          <ul className="flex flex-col gap-2">
            {messages.map((one) => (
              <li key={one.id} className="rounded-md border p-3 text-sm">
                <div className="text-xs text-muted-foreground">
                  {one.side === "orderer"
                    ? t("shop.order.you.said")
                    : order.maker}
                  , {when(one.at)}
                  {one.kind === "change" && `, ${t("shop.order.change")}`}
                </div>
                <p className="whitespace-pre-wrap">{one.body}</p>
              </li>
            ))}
          </ul>
        )}
      </section>
      {order.state !== "withdrawn" && (
        <div className="flex flex-col gap-3">
          {writing && (
            <div className="flex flex-col gap-2">
              <label className="flex flex-col gap-1 text-sm">
                <span>
                  {writing === "changes"
                    ? t("shop.order.changesBody")
                    : t("shop.order.message", { maker: order.maker })}
                </span>
                <Textarea
                  rows={4}
                  readOnly={busy}
                  value={body}
                  onChange={(event) => setBody(event.target.value)}
                />
              </label>
              <div className="flex gap-2">
                <Button
                  variant="ghost"
                  size="sm"
                  disabled={busy}
                  onClick={() => setWriting(undefined)}
                >
                  {t("shop.order.cancel")}
                </Button>
                <Button
                  size="sm"
                  disabled={busy || body.trim() === ""}
                  onClick={() =>
                    act(() =>
                      writing === "changes"
                        ? core.askChanges(order.id, body.trim())
                        : core.sayToMaker(order.id, body.trim()),
                    )
                  }
                >
                  {writing === "changes"
                    ? t("shop.order.askChanges")
                    : t("shop.order.say")}
                </Button>
              </div>
            </div>
          )}
          {asking && (
            <div
              role="group"
              aria-label={t("shop.order.withdrawAsk")}
              className="flex flex-col gap-2 rounded-md border bg-muted p-3 text-sm"
            >
              <p>{t("shop.order.withdrawAsk")}</p>
              <div className="flex justify-end gap-2">
                <Button
                  variant="outline"
                  size="sm"
                  disabled={busy}
                  onClick={() => setAsking(false)}
                >
                  {t("shop.order.keep")}
                </Button>
                <Button
                  variant="destructive"
                  size="sm"
                  disabled={busy}
                  onClick={() => act(() => core.withdrawOrder(order.id))}
                >
                  {t("shop.order.withdraw")}
                </Button>
              </div>
            </div>
          )}
          {!writing && !asking && (
            <div className="flex flex-wrap gap-2">
              <Button
                variant="outline"
                size="sm"
                onClick={() => setWriting("message")}
              >
                {t("shop.order.message", { maker: order.maker })}
              </Button>
              {order.state === "delivered" && (
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => setWriting("changes")}
                >
                  {t("shop.order.askChanges")}
                </Button>
              )}
              {order.state === "open" && (
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => setAsking(true)}
                >
                  {t("shop.order.withdraw")}
                </Button>
              )}
            </div>
          )}
        </div>
      )}
    </div>
  );
}
