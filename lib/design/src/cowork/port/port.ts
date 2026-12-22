import type {
  Block,
  Grant,
  Page,
  Role,
  Value,
  Version,
  ViewType,
} from "./model";

// A page or a person a line may name: its ID, its name, and where it is
// among others of that name.
export interface Named {
  id: string;
  name: string;
  where?: string;
}

// The first and the last day of a span, each as `YYYY-MM-DD`.
export interface Days {
  from: string;
  to: string;
}

// The one door the shared Cowork screens reach their data through
// (ADR-0370). The console implements it over platform-sdk-ts and the
// desktop over its Wails bindings; a screen imports neither. Its
// methods follow the page family of ADR-0363 decision 1, and each
// answers in the shapes of `./model`.
//
// A call the server refuses rejects with an Error whose `status` is the
// HTTP status it answered (403 where the person may not, 409 where the
// page has moved on from the version named). One that never reached it
// rejects with status 0, or with the TypeError a fetch throws.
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
  // reaches `onChange` as it happens, and `close` ends the watch. A port
  // that learns the person may no longer read the page says so to
  // `onLost`.
  openLive(
    id: string,
    onChange: (page: Page) => void,
    onLost?: (error: Error) => void,
  ): { close: () => void };

  // What # offers as a page's name is typed in a line, and @ as a
  // person's or a bot's: the best few first. Without them the two are
  // letters like any other.
  findPages?(query: string): Promise<Named[]>;
  findPeople?(query: string): Promise<Named[]>;

  // Views: a page's children filtered and ordered by the server.
  // A calendar names the days it shows.
  queryView(id: string, view: ViewType, days?: Days): Promise<Page[]>;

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

// Why a write was not kept, as far as a person can act on it.
export type Refusal = "denied" | "stale" | "offline" | "failed";

export function refusalOf(error: unknown): Refusal {
  const status =
    error && typeof error === "object" && "status" in error
      ? error.status
      : undefined;
  if (status === 403) return "denied";
  if (status === 409) return "stale";
  if (status === 0 || (status === undefined && error instanceof TypeError))
    return "offline";
  return "failed";
}
