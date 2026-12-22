import { describe, expect, it } from "vitest";

import { cn } from "../utils";

describe("cn", () => {
  it("keeps a named size beside a colour", () => {
    expect(cn("text-page", "text-muted-foreground")).toBe(
      "text-page text-muted-foreground",
    );
  });

  it("lets a later size beat a named one", () => {
    expect(cn("text-page", "text-xs")).toBe("text-xs");
  });
});
