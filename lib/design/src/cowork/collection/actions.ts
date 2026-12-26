import type { Days } from "../port/port";
import type { LayoutStore } from "../folder/use-layout";
import type {
  Kind,
  Page,
  PropDef,
  Value,
  ViewSort,
  ViewType,
} from "../port/model";

// What a collection does to the pages around it: each call is one
// change the app keeps through its port.
export interface CollectionActions {
  go: (id: string) => void;
  // Makes a page inside with these values and answers its ID.
  create: (values: Record<string, Value>) => string | Promise<string>;
  // Shows the pages another way to this person alone, who may be a
  // reader (`useShownView`).
  showView: (view: ViewType) => void;
  // Makes a view the one the page opens with, for everyone.
  setView: (view: ViewType) => void;
  // The days a calendar shows, told as it opens and as it turns to
  // another month: the app reads the pages of those days.
  showDays?: (days: Days) => void;
  // Keeps a page's title. Answered with a promise, a title the port
  // refuses goes from the screen.
  setTitle: (id: string, title: string) => void | Promise<void>;
  // Keeps a page's value, or clears it with null.
  setValue: (id: string, prop: string, value: Value | null) => void;
  // Puts a page before another inside the collection (the last place
  // where `before` is null).
  movePage: (id: string, before: string | null) => void;
  // Puts a property before another (the last place where `before` is
  // null).
  moveProp: (prop: string, before: string | null) => void;
  addProp: (name: string, kind: Kind) => PropDef | Promise<PropDef>;
  renameProp: (prop: string, name: string) => void;
  removeProp: (prop: string) => void;
  addOption: (prop: string, name: string) => string | Promise<string>;
  // What a board is grouped by and a calendar is placed on.
  setGroup: (prop: string) => void;
  setDateProp: (prop: string) => void;
  setColumns: (keys: string[]) => void;
  // Hands a page to a bot, which then writes in it.
  handTo: (id: string, bot: string) => void;
  // Asks where a page goes, and takes it there. Absent where the app
  // moves none from a list, as `trash` where it deletes none.
  move?: (id: string) => void;
  trash?: (id: string) => void;
  // Whether the person may write one page of the list, which may be
  // less than the page listing it; every one where the app does not
  // say.
  mayWrite?: (page: Page) => boolean;
  // What a folder's list has beside (ADR-0388 decision 5): a file sent
  // into it was made; its order picked; the pages after those shown
  // asked for, where there are more; and a search inside it.
  kept?: () => void;
  sortBy?: (sort: ViewSort) => void;
  showMore?: () => void;
  find?: () => void;
  // The start of a page's words, for its card, and where a person's way
  // of looking at a folder is kept (ADR-0440).
  peek?: (id: string) => Promise<string>;
  layouts?: LayoutStore;
}

export interface Drag {
  kind: "row" | "card" | "column" | "prop";
  id: string;
}

export interface ViewProps {
  page: Page;
  // Whether this is the view the page opens with. Any other is only
  // looked at, and changes nothing by being shown.
  isDefault: boolean;
  children: Page[];
  counts: Record<string, number>;
  actions: CollectionActions;
  readOnly: boolean;
  fresh?: string;
  done: () => void;
  create: (values?: Record<string, Value>) => void;
  drag: Drag | null;
  setDrag: (d: Drag | null) => void;
  // The list is in another order than the one people drag it into, so
  // no row is dragged.
  sorted: boolean;
  // Whether the view ends in its own "New page", which a folder's does
  // not.
  ends: boolean;
}
