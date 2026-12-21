import type { Kind, Page, PropDef, Value, ViewType } from "../port/model";

// What a collection does to the pages around it: each call is one
// change the app keeps through its port.
export interface CollectionActions {
  go: (id: string) => void;
  // Makes a page inside with these values and answers its ID.
  create: (values: Record<string, Value>) => string | Promise<string>;
  setView: (view: ViewType) => void;
  setTitle: (id: string, title: string) => void;
  // Keeps a page's value, or clears it with null.
  setValue: (id: string, prop: string, value: Value | null) => void;
  // Puts a page before another inside the collection (the last place
  // where `before` is null).
  movePage: (id: string, before: string | null) => void;
  moveProp: (prop: string, index: number) => void;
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
}

export interface Drag {
  kind: "row" | "card" | "column" | "prop";
  id: string;
}

export interface ViewProps {
  page: Page;
  children: Page[];
  counts: Record<string, number>;
  actions: CollectionActions;
  readOnly: boolean;
  fresh?: string;
  done: () => void;
  create: (values?: Record<string, Value>) => void;
  drag: Drag | null;
  setDrag: (d: Drag | null) => void;
}
