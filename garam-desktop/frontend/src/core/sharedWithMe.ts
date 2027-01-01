import { SharedWithService } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as document from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/document";

// What the page asks of the core about the pages others shared with the
// signed-in account.
export interface SharedWithMeCalls {
  list: () => Promise<document.SharedPage[]>;
  // One page with its body.
  page: (share: string) => Promise<document.SharedPage>;
  // Writes the body over version, which a copy changed since refuses.
  change: (
    share: string,
    body: string,
    version: number,
  ) => Promise<document.SharedPage>;
  exportPage: (
    share: string,
    format: document.ExportFormat,
  ) => Promise<document.ExportFile>;
}

export const sharedWithMeCalls: SharedWithMeCalls = {
  list: async () => (await SharedWithService.List()) ?? [],
  page: async (share) => await SharedWithService.Page(share),
  change: async (share, body, version) =>
    await SharedWithService.Change(share, body, version),
  exportPage: async (share, format) =>
    await SharedWithService.Export(share, format),
};
