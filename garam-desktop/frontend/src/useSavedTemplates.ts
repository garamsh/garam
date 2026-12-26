import { useEffect, useState } from "react";

import type { TemplateCard } from "@garam/design/cowork/page/templates";

import type { Port } from "./coworkPort";
import { useT } from "./i18n";

// A card is drawn from what its template writes, so each is read; past
// these a card stands without a picture of its lines.
const DRAWN = 24;

// The organization's templates as cards, none while they are not wanted
// or where they cannot be read, as of a server from before them.
export function useSavedTemplates(port: Port, wanted: boolean): TemplateCard[] {
  const t = useT();
  const [cards, setCards] = useState<TemplateCard[]>([]);
  useEffect(() => {
    setCards([]);
    if (!wanted) return;
    let current = true;
    // Who uses it is who it is shared with (ADR-0436 decision 3). No
    // grant of its own on a shared page is the whole organization.
    const who = async (id: string) => {
      if (!port.stored(id)?.shared) return t("cowork.templateMine");
      const grants = await port.listShares(id).catch(() => undefined);
      if (!grants) return undefined;
      return grants.length
        ? t("cowork.templateShared")
        : t("cowork.ui.share.everyone");
    };
    void port
      .templates()
      .then((list) =>
        Promise.all(
          list.map(async (listed, at) => {
            const page =
              at < DRAWN
                ? await port.getPage(listed.id).catch(() => listed)
                : listed;
            return {
              id: page.id,
              name: page.title || t("cowork.untitled"),
              about: await who(page.id),
              lines: page.blocks?.map((b) => b.type),
            };
          }),
        ),
      )
      .then(
        (read) => current && setCards(read),
        () => {},
      );
    return () => {
      current = false;
    };
  }, [port, wanted]);
  return cards;
}
