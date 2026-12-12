import { z } from "zod";

import { garamFetchAuthenticated, parserFor } from "@/lib/garam";
import type { components } from "@garam/platform-sdk-ts/api";

import { orgPath, refusableRead, type RefusableRead } from "./orgs";

/** An organization's product, its process and an item on its board (ADR-0263). */
export type Product = components["schemas"]["Product"];
export type ProductProcess = components["schemas"]["ProductProcess"];
export type ProductItem = components["schemas"]["ProductItem"];
export type ProductBoard = components["schemas"]["ProductBoard"];

type ProductList = components["schemas"]["ProductList"];

const ProductParser = parserFor<Product>()(
  z.object({
    id: z.string(),
    org: z.string(),
    name: z.string(),
    manager: z.string(),
    promotion: z.object({
      title: z.string(),
      summary: z.string(),
      introduction: z.string(),
      hasImage: z.boolean(),
    }),
    published: z.boolean(),
    processes: z.number(),
    openItems: z.number(),
    createdAt: z.string(),
  }),
);

const ProcessParser = parserFor<ProductProcess>()(
  z.object({
    id: z.string(),
    product: z.string(),
    name: z.string(),
    owner: z.string(),
    next: z.array(z.string()),
  }),
);

const ItemParser = parserFor<ProductItem>()(
  z.object({
    id: z.string(),
    product: z.string(),
    process: z.string(),
    parent: z.string().optional(),
    title: z.string(),
    content: z.string(),
    state: z.enum(["open", "waiting", "done"]),
    subItems: z.array(z.string()),
    changedAt: z.string(),
  }),
);

const ProductListParser = parserFor<ProductList>()(
  z.object({ products: z.array(ProductParser) }),
);

const ProductBoardParser = parserFor<ProductBoard>()(
  z.object({
    product: ProductParser,
    processes: z.array(ProcessParser),
    items: z.array(ItemParser),
  }),
);

/**
 * The organization's products (`iam:product.read`): a refusal is said as
 * one, and an unanswered read is not an empty list.
 */
export function lookupProducts(org: string): Promise<RefusableRead<Product[]>> {
  return refusableRead(
    garamFetchAuthenticated(
      `/orgs/${orgPath(org)}/products`,
      ProductListParser,
    ).then((list) => list.products),
  );
}

/** One product with its processes and the items in them. */
export function lookupProductBoard(
  org: string,
  product: string,
): Promise<RefusableRead<ProductBoard>> {
  return refusableRead(
    garamFetchAuthenticated(
      `/orgs/${orgPath(org)}/products/${encodeURIComponent(product)}/board`,
      ProductBoardParser,
    ),
  );
}
