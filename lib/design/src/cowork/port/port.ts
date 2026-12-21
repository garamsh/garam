import type {
  Block,
  Grant,
  Page,
  Role,
  Value,
  Version,
  ViewType,
} from "./model";

// The one door the shared Cowork screens reach their data through
// (ADR-0370). The console implements it over platform-sdk-ts and the
// desktop over its Wails bindings; a screen imports neither. Its
// methods follow the page family of ADR-0363 decision 1, and each
// answers in the shapes of `./model`.
export interface CoworkPort {
  // Pages.
  listPages(
    parent: string | null,
    options?: { trashed?: boolean },
  ): Promise<Page[]>;
  getPage(id: string): Promise<Page>;
  createPage(parent: string | null, after?: string): Promise<Page>;
  changePage(
    id: string,
    change: { title?: string; blocks?: Block[] },
    version: number,
  ): Promise<Page>;
  setPageValues(
    id: string,
    values: Record<string, Value | null>,
  ): Promise<Page>;
  trashPage(id: string): Promise<void>;
  restorePage(id: string): Promise<void>;
  movePage(id: string, parent: string | null, after?: string): Promise<void>;

  // The page as the person has it open: what others and bots write
  // reaches `onChange` as it happens, and `close` ends the watch.
  openLive(id: string, onChange: (page: Page) => void): { close: () => void };

  // Views: a page's children filtered and ordered by the server.
  queryView(id: string, view: ViewType): Promise<Page[]>;

  // Shares.
  roleOn(id: string): Promise<Role | null>;
  listShares(id: string): Promise<Grant[]>;
  setShares(id: string, shares: Grant[]): Promise<void>;

  // Versions.
  listVersions(id: string): Promise<Version[]>;
  nameVersion(id: string, at: number, name: string): Promise<void>;
  // Takes the page back to the version made at `at`; with `tree`, the
  // pages under it go back to that moment too.
  revertPage(
    id: string,
    at: number,
    options?: { tree?: boolean },
  ): Promise<Page>;
  // Takes back what `who` changed since the version made at `since`,
  // leaving the others' changes.
  takeBackChanges(id: string, who: string, since: number): Promise<Page>;
}
