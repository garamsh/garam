import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { Textarea } from "@garam/design/ui/textarea";
import { useEffect, useState } from "react";

import { useT } from "./i18n";
import { message } from "./message";
import type { Core } from "./place";
import type { OrderingName, StoreProduct } from "./shop";
import { StoreOrder, StoreOrders } from "./StoreOrders";

export type StoreCore = Pick<
  Core,
  | "storeProducts"
  | "storeProduct"
  | "storeCover"
  | "orderingNames"
  | "placeStoreOrder"
  | "myOrders"
  | "myOrder"
  | "sayToMaker"
  | "askChanges"
  | "withdrawOrder"
>;

// Where the Store is: its shop window, one product, the person's
// orders or one of them (mockup 9).
type View =
  | { at: "window" }
  | { at: "product"; id: string }
  | { at: "orders" }
  | { at: "order"; id: string };

// The Store (ADR-0267): every published product as a card, a product
// with the order form, and the person's own orders with their
// conversation. It is nobody's space: the person orders in their own
// name, an organization's or a bot's, and nothing is paid.
export function Store({ core }: { core: StoreCore }) {
  const t = useT();
  const [view, setView] = useState<View>({ at: "window" });
  const browsing = view.at === "window" || view.at === "product";
  return (
    <section aria-label={t("shop.title")} className="flex flex-col gap-4">
      <h1 className="pt-2 text-2xl font-bold tracking-tight">
        {t("shop.title")}
      </h1>
      <div role="tablist" className="flex gap-2">
        <Button
          role="tab"
          aria-selected={browsing}
          variant={browsing ? "default" : "outline"}
          size="sm"
          onClick={() => setView({ at: "window" })}
        >
          {t("shop.browse")}
        </Button>
        <Button
          role="tab"
          aria-selected={!browsing}
          variant={!browsing ? "default" : "outline"}
          size="sm"
          onClick={() => setView({ at: "orders" })}
        >
          {t("shop.yourOrders")}
        </Button>
      </div>
      {view.at === "window" && (
        <Window core={core} open={(id) => setView({ at: "product", id })} />
      )}
      {view.at === "product" && (
        <ProductPage
          core={core}
          id={view.id}
          back={() => setView({ at: "window" })}
          ordered={(id) => setView({ at: "order", id })}
        />
      )}
      {view.at === "orders" && (
        <StoreOrders core={core} open={(id) => setView({ at: "order", id })} />
      )}
      {view.at === "order" && (
        <StoreOrder
          core={core}
          id={view.id}
          back={() => setView({ at: "orders" })}
        />
      )}
    </section>
  );
}

// A product's cover, or nothing where it has none.
function Cover({
  core,
  product,
  className,
}: {
  core: Pick<StoreCore, "storeCover">;
  product: StoreProduct;
  className: string;
}) {
  const [src, setSrc] = useState("");
  useEffect(() => {
    let current = true;
    if (product.hasImage)
      core.storeCover(product.id).then(
        (url) => current && setSrc(url),
        () => current && setSrc(""),
      );
    return () => {
      current = false;
    };
  }, [core, product.id, product.hasImage]);
  return src ? (
    <img src={src} alt="" className={`${className} object-cover`} />
  ) : (
    <div aria-hidden className={`${className} bg-muted`} />
  );
}

// The shop window: a search and a card for each published product.
function Window({
  core,
  open,
}: {
  core: StoreCore;
  open: (id: string) => void;
}) {
  const t = useT();
  const [typed, setTyped] = useState("");
  const [query, setQuery] = useState("");
  const [products, setProducts] = useState<StoreProduct[]>();
  const [failure, setFailure] = useState<string>();
  useEffect(() => {
    let current = true;
    core.storeProducts(query).then(
      (listed) => {
        if (!current) return;
        setFailure(undefined);
        setProducts(listed);
      },
      (error) =>
        current && setFailure(t("shop.readFailed", { reason: message(error) })),
    );
    return () => {
      current = false;
    };
  }, [core, query, t]);
  return (
    <div className="flex flex-col gap-4">
      <form
        role="search"
        className="flex gap-2"
        onSubmit={(event) => {
          event.preventDefault();
          setQuery(typed.trim());
        }}
      >
        <Input
          type="search"
          aria-label={t("shop.searchLabel")}
          placeholder={t("shop.searchLabel")}
          value={typed}
          onChange={(event) => setTyped(event.target.value)}
        />
        <Button type="submit" variant="outline">
          {t("shop.search")}
        </Button>
      </form>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      {products && products.length === 0 && (
        <p className="text-sm text-muted-foreground">{t("shop.empty")}</p>
      )}
      {products && products.length > 0 && (
        <ul className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
          {products.map((product) => (
            <li key={product.id} className="overflow-hidden rounded-xl border">
              <button
                type="button"
                onClick={() => open(product.id)}
                className="flex h-full w-full flex-col text-left outline-none focus-visible:ring-3 focus-visible:ring-ring/50"
              >
                <Cover
                  core={core}
                  product={product}
                  className="aspect-video w-full"
                />
                <span className="flex flex-col gap-1 p-4">
                  <span className="text-sm font-semibold">{product.title}</span>
                  <span className="text-xs text-muted-foreground">
                    {product.summary}
                  </span>
                  <span className="text-xs text-muted-foreground">
                    {t("shop.by", { org: product.orgName })}
                  </span>
                </span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

// One product with its introduction, beside the order form.
function ProductPage({
  core,
  id,
  back,
  ordered,
}: {
  core: StoreCore;
  id: string;
  back: () => void;
  ordered: (id: string) => void;
}) {
  const t = useT();
  const [product, setProduct] = useState<StoreProduct>();
  const [names, setNames] = useState<OrderingName[]>([]);
  const [failure, setFailure] = useState<string>();
  useEffect(() => {
    let current = true;
    core.storeProduct(id).then(
      (read) => current && setProduct(read),
      (error) =>
        current && setFailure(t("shop.readFailed", { reason: message(error) })),
    );
    // A read of the names that fails leaves the person's own.
    core.orderingNames().then(
      (read) => current && setNames(read),
      () => {},
    );
    return () => {
      current = false;
    };
  }, [core, id, t]);
  return (
    <div className="flex flex-col gap-4">
      <div>
        <Button variant="ghost" size="sm" onClick={back}>
          {t("shop.back")}
        </Button>
      </div>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      {product && (
        <div className="grid gap-8 lg:grid-cols-[minmax(0,1fr)_22rem]">
          <div className="flex flex-col gap-3">
            <Cover
              core={core}
              product={product}
              className="aspect-video w-full rounded-xl"
            />
            <h2 className="text-xl font-semibold">{product.title}</h2>
            <p className="text-xs text-muted-foreground">
              {t("shop.by", { org: product.orgName })}
            </p>
            <p className="text-sm text-muted-foreground">{product.summary}</p>
            <p className="text-sm whitespace-pre-wrap">
              {product.introduction}
            </p>
          </div>
          <OrderForm
            core={core}
            product={product.id}
            names={names}
            cancel={back}
            ordered={ordered}
          />
        </div>
      )}
    </div>
  );
}

// The order form: what is needed, in whose name, and that nothing is
// paid. Sending it opens the order.
function OrderForm({
  core,
  product,
  names,
  cancel,
  ordered,
}: {
  core: Pick<StoreCore, "placeStoreOrder">;
  product: string;
  names: OrderingName[];
  cancel: () => void;
  ordered: (id: string) => void;
}) {
  const t = useT();
  const [title, setTitle] = useState("");
  const [request, setRequest] = useState("");
  const [as, setAs] = useState("me");
  const [sending, setSending] = useState(false);
  const [failure, setFailure] = useState<string>();
  const send = () => {
    setSending(true);
    setFailure(undefined);
    const split = as.indexOf(":");
    const chosen = as === "me" ? "me" : as.slice(0, split);
    core
      .placeStoreOrder(product, {
        title: title.trim(),
        request: request.trim(),
        for: chosen,
        subject: as === "me" ? "" : as.slice(split + 1),
      })
      .then(
        (order) => ordered(order.id),
        (error) => {
          setFailure(t("shop.order.failed", { reason: message(error) }));
          setSending(false);
        },
      );
  };
  return (
    <form
      className="flex flex-col gap-3"
      onSubmit={(event) => {
        event.preventDefault();
        send();
      }}
    >
      <label className="flex flex-col gap-1 text-sm">
        <span>{t("shop.order.title")}</span>
        <Input
          required
          maxLength={200}
          value={title}
          onChange={(event) => setTitle(event.target.value)}
        />
      </label>
      <label className="flex flex-col gap-1 text-sm">
        <span>{t("shop.order.need")}</span>
        <Textarea
          rows={6}
          value={request}
          onChange={(event) => setRequest(event.target.value)}
        />
      </label>
      <label className="flex flex-col gap-1 text-sm">
        <span>{t("shop.order.as")}</span>
        <select
          value={as}
          onChange={(event) => setAs(event.target.value)}
          className="h-9 rounded-md border bg-background px-2 text-sm"
        >
          <option value="me">{t("shop.order.you")}</option>
          {names.map((name) => (
            <option
              key={`${name.kind}:${name.subject}`}
              value={`${name.kind}:${name.subject}`}
            >
              {name.kind === "bot"
                ? t("shop.order.bot", { name: name.name })
                : t("shop.order.organization", { name: name.name })}
            </option>
          ))}
        </select>
      </label>
      <p className="text-xs text-muted-foreground">{t("shop.order.free")}</p>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      <div className="flex gap-2">
        <Button type="button" variant="ghost" onClick={cancel}>
          {t("shop.order.cancel")}
        </Button>
        <Button type="submit" disabled={sending || title.trim() === ""}>
          {sending ? t("shop.order.sending") : t("shop.order.send")}
        </Button>
      </div>
    </form>
  );
}
