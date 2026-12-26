import { CoworkHome, type HomeRow } from "@garam/design/cowork/home/home";
import type { Page } from "@garam/design/cowork/port/model";
import { PaperclipIcon } from "lucide-react";

import { kindIcon } from "./CoworkPicker";
import type { Person } from "./coworkCore";
import { useLanguage, useT } from "./i18n";

// The most pages the home lists, as the web's does (ADR-0415).
const LATEST = 20;

// What a screen of rows needs from a space: who is in it, whether its
// pages are read, and how a row opens.
interface Listing {
  read: boolean;
  people: Person[];
  // The pages could not be read, which the screen above says.
  failed: boolean;
  again: () => void;
  open: (id: string) => void;
}

// The desktop's data for the shared home of a space: its pages that
// changed last.
export function HomePane({
  title,
  pages,
  kindOf,
  ours,
  create,
  ...listing
}: Listing & {
  title: string;
  // The space's pages, without tasks and the files under pages.
  pages: Page[];
  kindOf: (id: string) => string | undefined;
  // An organization's space, whose rows say who changed them.
  ours: boolean;
  create: () => void;
}) {
  const t = useT();
  const latest = pages
    .filter((page) => !page.folder && !page.trashed)
    .sort((a, b) => b.at - a.at)
    .slice(0, LATEST);
  return (
    <Rows
      {...listing}
      title={title}
      pages={latest}
      all={pages}
      iconOf={(page) => kindIcon(kindOf(page.id))}
      ours={ours}
      empty={t("cowork.empty")}
      create={{ label: t("cowork.newPage"), run: create }}
    />
  );
}

// Every file of an organization's space, wherever it lies.
export function FilesPane({
  pages,
  ...listing
}: Listing & {
  // All the space's pages, which name where a file is.
  pages: Page[];
}) {
  const t = useT();
  return (
    <Rows
      {...listing}
      title={t("cowork.files")}
      pages={pages.filter((page) => page.file && !page.trashed)}
      all={pages}
      iconOf={() => PaperclipIcon}
      ours
      empty={t("cowork.noFiles")}
    />
  );
}

function Rows({
  title,
  pages,
  all,
  iconOf,
  people,
  ours,
  empty,
  read,
  failed,
  again,
  create,
  open,
}: Listing & {
  title: string;
  pages: Page[];
  all: Page[];
  iconOf: (page: Page) => HomeRow["icon"];
  ours: boolean;
  empty: string;
  create?: { label: string; run: () => void };
}) {
  const t = useT();
  const { spoken } = useLanguage();
  const titles = new Map(all.map((page) => [page.id, page.title]));
  const rows: HomeRow[] = pages.map((page) => ({
    id: page.id,
    icon: iconOf(page),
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
        empty,
        untitled: t("cowork.untitled"),
        justNow: t("cowork.justNow"),
        reading: t("cowork.reading"),
        today: t("cowork.today"),
        yesterday: t("cowork.yesterday"),
        week: t("cowork.pastWeek"),
        earlier: t("cowork.earlier"),
      }}
      rows={read ? rows : undefined}
      failed={failed}
      again={again}
      create={create}
      open={(id, className, children) => (
        <button type="button" className={className} onClick={() => open(id)}>
          {children}
        </button>
      )}
    />
  );
}
