"use client";

import Link from "next/link";
import { useActionState } from "react";

import { placeOrder, type RegistrationState } from "@/features/orgs/actions";
import type { OrderingName } from "@/features/orgs";
import { useTranslator } from "@/lib/messages/locale-context";
import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { Textarea } from "@garam/design/ui/textarea";

const initialState: RegistrationState = { status: "idle" };

/**
 * The order form of mockup 9: what is needed, in whose name, and the
 * note that nothing is paid. Placing it opens the order.
 */
export function OrderForm({
  product,
  names,
}: {
  product: string;
  names: readonly OrderingName[];
}) {
  const t = useTranslator();
  const [state, place, placing] = useActionState(placeOrder, initialState);
  return (
    <form action={place} className="flex flex-col gap-3">
      <input type="hidden" name="product" value={product} />
      <label className="flex flex-col gap-1">
        <span>{t("store.order.title")}</span>
        <Input name="title" required maxLength={200} autoComplete="off" />
      </label>
      <label className="flex flex-col gap-1">
        <span>{t("store.order.need")}</span>
        <Textarea name="request" rows={6} maxLength={131072} />
      </label>
      <label className="flex flex-col gap-1">
        <span>{t("store.order.as")}</span>
        <select
          name="as"
          defaultValue="me"
          className="h-9 rounded-md border bg-background px-2"
        >
          <option value="me">{t("store.order.you")}</option>
          {names.map((name) => (
            <option
              key={`${name.kind}:${name.subject}`}
              value={`${name.kind}:${name.subject}`}
            >
              {name.kind === "bot"
                ? t("store.order.bot", { name: name.name })
                : t("store.order.for.organization", { name: name.name })}
            </option>
          ))}
        </select>
      </label>
      <p className="text-muted-foreground">{t("store.order.free")}</p>
      <div className="flex items-center gap-3">
        <Button asChild variant="ghost">
          <Link href="/console/store">{t("store.order.cancel")}</Link>
        </Button>
        <Button type="submit" disabled={placing}>
          {placing ? t("store.order.sending") : t("store.order.send")}
        </Button>
      </div>
      {state.status === "error" && (
        <p role="alert" className="text-destructive">
          {state.message}
        </p>
      )}
    </form>
  );
}
