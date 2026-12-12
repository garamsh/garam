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
      snapshot: "AQID",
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

describe("hubCore document suggestion set", () => {
  beforeEach(() => service.DocumentSuggestions.mockReset());

  it("decodes the snapshot the core answers in base64", async () => {
    const suggestions = [{ id: "s1" }];
    service.DocumentSuggestions.mockResolvedValue({
      version: 3,
      snapshot: "AQID",
      suggestions,
    });
    const set = await hubCore.documentSuggestionSet("d1");
    expect(set.snapshot).toEqual(new Uint8Array([1, 2, 3]));
    expect(set.suggestions).toEqual(suggestions);
  });

  it("answers no snapshot and no suggestions where the core sent none", async () => {
    service.DocumentSuggestions.mockResolvedValue({
      version: 1,
      snapshot: null,
      suggestions: null,
    });
    expect(await hubCore.documentSuggestionSet("d1")).toEqual({
      snapshot: undefined,
      suggestions: [],
    });
  });
});
