import { beforeEach, describe, expect, it, vi } from "vitest";

const service = vi.hoisted(() => ({ DocumentSuggestions: vi.fn() }));

vi.mock(
  "../bindings/github.com/garamsh/garam/garam-desktop/internal/app/documentservice",
  () => service,
);

import { hubCore } from "./hub";

describe("hubCore document suggestions", () => {
  beforeEach(() => service.DocumentSuggestions.mockReset());

  it("answers the suggestions of the set the core returns", async () => {
    const suggestions = [{ id: "s1" }];
    service.DocumentSuggestions.mockResolvedValue({
      version: 3,
      stateVector: "AQ==",
      suggestions,
    });
    expect(await hubCore.documentSuggestions("d1")).toEqual(suggestions);
    expect(service.DocumentSuggestions).toHaveBeenCalledWith("d1");
  });

  it("answers none where the set holds none", async () => {
    service.DocumentSuggestions.mockResolvedValue({
      version: 1,
      suggestions: null,
    });
    expect(await hubCore.documentSuggestions("d1")).toEqual([]);
  });
});
