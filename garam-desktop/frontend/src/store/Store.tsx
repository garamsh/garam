import { Button } from "@garam/design/ui/button";
import { useHeld, useHeldAct } from "@garam/design/hooks/use-held";
import { Input } from "@garam/design/ui/input";
import { Textarea } from "@garam/design/ui/textarea";
import { useEffect, useMemo, useState } from "react";

import { useT } from "../i18n";
import { InColumn } from "../menu/ListColumn";
import { message } from "../lib/message";
import type { Word } from "../messages.en";
import type { Core } from "../core/place";
import type { FileUpload, OrderingName, StoreProduct } from "../core/shop";
import { MAX_ATTACHMENTS, readUpload, STORE_KINDS } from "./shopFiles";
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
  | "myOrderFile"
>;

// How long a product usually takes, in words; none where its maker
// states none.
function useDurationText() {
  const t = useT();
  return (hours: number) =>
    hours <= 0
      ? ""
      : hours % 24 === 0
        ? t("shop.duration.days", { count: String(hours / 24) })
        : t("shop.duration.hours", { count: String(hours) });
}

// Where the Store is: its shop window, one product or one of the
// person's orders (mockup 9).
type View =
  | { at: "window" }
  | { at: "product"; id: string }
  | { at: "order"; id: string };

// The Store (ADR-0267): every published product as a card, a product
// with the order form, and the person's own orders with their
// conversation. It is nobody's space: the person orders in their own
// name, an organization's or a bot's, and nothing is paid. Browse and
// the person's orders are the column's list, as the mockup has them.
// Where the Store opens, and no files chosen, before anything is.
const WINDOW: View = { at: "window" };
// What the send of a product's order is held by.
const sendOf = (product: string) => ({
  org: "",
  screen: "storeOrder",
  id: `${product}/send`,
});
const NO_FILES: File[] = [];

export function Store({ core }: { core: StoreCore }) {
  const t = useT();
  const [view, setView] = useHeld<View>(
    { org: "", screen: "store", id: "open" },
    WINDOW,
  );
  const browsing = view.at !== "order";
  // An order that was not placed in time may have been all the same, so
  // the list is read again as a send fails.
  const [{ failure: unsent }] = useHeldAct(
    sendOf(view.at === "product" ? view.id : ""),
  );
  const reload = useMemo(() => ({ view, unsent }), [view, unsent]);
  return (
    <div className="flex min-h-0 flex-1 gap-8">
      <InColumn pane="w-52 shrink-0">
        <nav
          aria-label={t("shop.title")}
          className="flex shrink-0 flex-col gap-1"
        >
          <button
            type="button"
            aria-current={browsing || undefined}
            onClick={() => setView({ at: "window" })}
            className={`flex w-full items-center min-h-8 rounded-md px-2 py-1 text-left text-sm transition-colors hover:bg-sidebar-accent ${browsing ? "bg-sidebar-accent font-medium" : ""}`}
          >
            {t("shop.browse")}
          </button>
          <h2 className="px-2 pt-3 text-xs font-semibold text-muted-foreground">
            {t("shop.yourOrders")}
          </h2>
          <StoreOrders
            core={core}
            selected={view.at === "order" ? view.id : undefined}
            reload={reload}
            open={(id) => setView({ at: "order", id })}
          />
        </nav>
      </InColumn>
      <section
        aria-label={t("shop.title")}
        className="flex min-w-0 flex-1 flex-col gap-4"
      >
        <h1 className="pt-2 screen-title">{t("shop.title")}</h1>
        {view.at === "window" && (
          <Window core={core} open={(id) => setView({ at: "product", id })} />
        )}
        {view.at === "product" && (
          <ProductPage
            core={core}
            id={view.id}
            back={() => setView({ at: "window" })}
            // Only one still on the screen that sent it is taken to it.
            ordered={(order) =>
              setView((was) =>
                was.at === "product" && was.id === view.id
                  ? { at: "order", id: order }
                  : was,
              )
            }
          />
        )}
        {view.at === "order" && (
          <StoreOrder
            // Another order starts afresh: nothing asked of one is
            // answered about the next.
            key={view.id}
            core={core}
            id={view.id}
            back={() => setView({ at: "window" })}
          />
        )}
      </section>
    </div>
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
  const [typed, setTyped] = useHeld(
    { org: "", screen: "store", id: "typed" },
    "",
  );
  const [query, setQuery] = useHeld(
    { org: "", screen: "store", id: "query" },
    "",
  );
  const [kind, setKind] = useHeld({ org: "", screen: "store", id: "kind" }, "");
  const duration = useDurationText();
  const [products, setProducts] = useState<StoreProduct[]>();
  const [failure, setFailure] = useState<string>();
  useEffect(() => {
    let current = true;
    core.storeProducts(query, kind).then(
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
  }, [core, query, kind, t]);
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
      <div
        role="radiogroup"
        aria-label={t("shop.kind")}
        className="flex flex-wrap gap-2"
      >
        {["", ...STORE_KINDS].map((one) => (
          <button
            key={one || "all"}
            type="button"
            role="radio"
            aria-checked={kind === one}
            onClick={() => setKind(one)}
            className={`h-8 rounded-full border px-3 text-sm ${kind === one ? "border-primary bg-primary text-primary-foreground" : "bg-background hover:bg-accent"}`}
          >
            {t(`shop.kind.${one || "all"}` as Word)}
          </button>
        ))}
      </div>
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
                  {duration(product.durationHours) && (
                    <span className="text-xs text-muted-foreground">
                      {duration(product.durationHours)}
                    </span>
                  )}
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
  const duration = useDurationText();
  const [product, setProduct] = useState<StoreProduct>();
  const [names, setNames] = useState<OrderingName[]>();
  const [namesFailure, setNamesFailure] = useState<string>();
  const [failure, setFailure] = useState<string>();
  useEffect(() => {
    let current = true;
    core.storeProduct(id).then(
      (read) => current && setProduct(read),
      (error) =>
        current && setFailure(t("shop.readFailed", { reason: message(error) })),
    );
    // A read of the names that fails is said, and leaves the person's own.
    core.orderingNames().then(
      (read) => current && setNames(read),
      (error) =>
        current &&
        setNamesFailure(
          t("shop.order.namesFailed", { reason: message(error) }),
        ),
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
            {product.chain && product.chain.length > 0 && (
              <section className="flex flex-col gap-1">
                <h3 className="text-sm font-semibold">{t("shop.howMade")}</h3>
                <ol className="flex flex-wrap items-center gap-2 text-sm">
                  {product.chain.map((link, index) => (
                    <li key={link.id} className="rounded-full border px-3 py-1">
                      {index > 0 && "→ "}
                      {link.name}
                    </li>
                  ))}
                </ol>
                {duration(product.durationHours) && (
                  <p className="text-xs text-muted-foreground">
                    {duration(product.durationHours)}
                  </p>
                )}
              </section>
            )}
            {product.maker && (
              <p className="rounded-lg border p-3 text-sm">
                <span className="font-medium">{product.orgName}</span>
                <br />
                <span className="text-xs text-muted-foreground">
                  {t("shop.maker.counts", {
                    products: String(product.maker.products),
                    people: String(product.maker.people),
                    bots: String(product.maker.bots),
                  })}
                </span>
              </p>
            )}
          </div>
          <OrderForm
            core={core}
            product={product.id}
            names={names}
            namesFailure={namesFailure}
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
  namesFailure,
  cancel,
  ordered,
}: {
  core: Pick<StoreCore, "placeStoreOrder">;
  product: string;
  // Absent until they are read.
  names?: OrderingName[];
  namesFailure?: string;
  cancel: () => void;
  ordered: (id: string) => void;
}) {
  const t = useT();
  const about = { org: "", screen: "storeOrder" };
  const [title, setTitle, dropTitle] = useHeld(
    { ...about, id: `${product}/title` },
    "",
  );
  const [request, setRequest, dropRequest] = useHeld(
    { ...about, id: `${product}/request` },
    "",
  );
  const [as, setAs, dropAs] = useHeld({ ...about, id: `${product}/as` }, "me");
  // Files are not held: the box that names them comes back empty, and
  // what it does not show is not sent.
  const [chosenFiles, setChosenFiles] = useState<File[]>(NO_FILES);
  // Whom it may be in the name of can change while the form is away.
  const chosenAs =
    names && !names.some((one) => `${one.kind}:${one.subject}` === as)
      ? "me"
      : as;
  // What was written for an order goes once it is placed or given up.
  const drop = () => {
    dropTitle();
    dropRequest();
    dropAs();
  };
  const [{ busy: sending, failure }, act] = useHeldAct(sendOf(product));
  const send = () => {
    const split = chosenAs.indexOf(":");
    const chosen = chosenAs === "me" ? "me" : chosenAs.slice(0, split);
    act(
      () =>
        Promise.all(chosenFiles.map(readUpload))
          .then((files: FileUpload[]) =>
            core.placeStoreOrder(product, {
              title: title.trim(),
              request: request.trim(),
              for: chosen,
              subject: chosenAs === "me" ? "" : chosenAs.slice(split + 1),
              files,
            }),
          )
          .then((order) => {
            drop();
            ordered(order.id);
          }),
      (error) => t("shop.order.failed", { reason: message(error) }),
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
          readOnly={sending}
          value={title}
          onChange={(event) => setTitle(event.target.value)}
        />
      </label>
      <label className="flex flex-col gap-1 text-sm">
        <span>{t("shop.order.need")}</span>
        <Textarea
          rows={6}
          readOnly={sending}
          value={request}
          onChange={(event) => setRequest(event.target.value)}
        />
      </label>
      <label className="flex flex-col gap-1 text-sm">
        <span>{t("shop.order.attach")}</span>
        <Input
          type="file"
          multiple
          onChange={(event) =>
            setChosenFiles(
              Array.from(event.target.files ?? []).slice(0, MAX_ATTACHMENTS),
            )
          }
        />
        <span className="text-xs text-muted-foreground">
          {t("shop.order.attachHint")}
        </span>
      </label>
      <div className="flex flex-col gap-1 text-sm">
        <span id="shop-order-as">{t("shop.order.as")}</span>
        <div
          role="radiogroup"
          aria-labelledby="shop-order-as"
          className="flex flex-wrap gap-2"
        >
          {[
            { value: "me", label: t("shop.order.you") },
            ...(names ?? []).map((name) => ({
              value: `${name.kind}:${name.subject}`,
              label:
                name.kind === "bot"
                  ? t("shop.order.bot", { name: name.name })
                  : t("shop.order.organization", { name: name.name }),
            })),
          ].map((choice) => (
            <button
              key={choice.value}
              type="button"
              role="radio"
              aria-checked={chosenAs === choice.value}
              onClick={() => setAs(choice.value)}
              className={`h-8 rounded-full border px-3 text-sm ${chosenAs === choice.value ? "border-primary bg-primary text-primary-foreground" : "bg-background hover:bg-accent"}`}
            >
              {choice.label}
            </button>
          ))}
        </div>
        {namesFailure && (
          <p role="alert" className="text-xs text-danger">
            {namesFailure}
          </p>
        )}
      </div>
      <p className="text-xs text-muted-foreground">{t("shop.order.free")}</p>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      <div className="flex gap-2">
        <Button
          type="button"
          variant="ghost"
          onClick={() => {
            drop();
            cancel();
          }}
        >
          {t("shop.order.cancel")}
        </Button>
        <Button type="submit" disabled={sending || title.trim() === ""}>
          {sending ? t("shop.order.sending") : t("shop.order.send")}
        </Button>
      </div>
    </form>
  );
}
