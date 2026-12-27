import { StarIcon } from "lucide-react";

import { useT } from "../i18n";
import { type StarKind, useStars } from "./stars";

// The starred rows of kind, in the order they were starred, and the
// others. A star whose row is gone draws nothing, and a row keeps the
// name it has now, not the one it was starred under.
export function useFavorites<T extends { id: string }>(
  kind: StarKind,
  rows: T[],
): [favorites: T[], others: T[]] {
  const { all } = useStars();
  const favorites = all
    .filter((star) => star.kind === kind)
    .map((star) => rows.find((row) => row.id === star.id))
    .filter((row) => row !== undefined);
  return [favorites, rows.filter((row) => !favorites.includes(row))];
}

// The mark of a starred row.
export function StarMark() {
  const t = useT();
  return (
    <>
      <StarIcon
        aria-hidden
        className="size-3 shrink-0 fill-current text-muted-foreground"
      />
      <span className="sr-only">{t("star.starred")}</span>
    </>
  );
}
