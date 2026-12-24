import { CoworkHome, type HomeRow } from "@garam/design/cowork/home/home";
import type { Page } from "@garam/design/cowork/port/model";

import { kindIcon } from "./CoworkPicker";
import type { Person } from "./coworkCore";
import { useLanguage, useT } from "./i18n";

// The most pages the home lists, as the web's does (ADR-0415).
const LATEST = 20;

// The desktop's data for the shared home of a space: its pages that
// changed last.
export function HomePane({
  title,
  pages,
  read,
  kindOf,
  people,
  ours,
  failed,
  again,
  create,
  open,
}: {
  title: string;
  // The space's pages, without tasks and the files under pages.
  pages: Page[];
  read: boolean;
  kindOf: (id: string) => string | undefined;
  people: Person[];
  // An organization's space, whose rows say who changed them.
  ours: boolean;
  // The pages could not be read, which the screen above says.
  failed: boolean;
  again: () => void;
  create: () => void;
  open: (id: string) => void;
}) {
  const t = useT();
  const { spoken } = useLanguage();
  const titles = new Map(pages.map((page) => [page.id, page.title]));
  const rows: HomeRow[] = pages
    .filter((page) => !page.drawer && !page.trashed)
    .sort((a, b) => b.at - a.at)
    .slice(0, LATEST)
    .map((page) => ({
      id: page.id,
      icon: kindIcon(kindOf(page.id)),
      title: page.title,
      parent: page.parent ? titles.get(page.parent) : undefined,
      who: ours
        ? (people.find((one) => one.id === page.by)?.name ?? "")
        : undefined,
      at: page.at,
    }));
  return (
    <CoworkHome
      title={title}
      locale={spoken}
      now={new Date()}
      words={{
        empty: t("cowork.empty"),
        untitled: t("cowork.untitled"),
        justNow: t("cowork.justNow"),
        reading: t("cowork.reading"),
        today: t("cowork.today"),
        yesterday: t("cowork.yesterday"),
        week: t("cowork.pastWeek"),
        earlier: t("cowork.earlier"),
        find: t("cowork.findPage"),
      }}
      rows={read ? rows : undefined}
      failed={failed}
      again={again}
      create={{ label: t("cowork.newPage"), run: create }}
      open={(id, className, children) => (
        <button type="button" className={className} onClick={() => open(id)}>
          {children}
        </button>
      )}
    />
  );
}
