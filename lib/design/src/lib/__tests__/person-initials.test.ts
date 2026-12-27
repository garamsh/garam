import { describe, expect, it } from "vitest";

import { personInitials } from "../person-initials";

describe("a person's letters", () => {
  it("takes one character of a wide script, else two letters", () => {
    expect(personInitials("김가람")).toBe("김");
    expect(personInitials("Sam Lee")).toBe("SL");
    expect(personInitials("e2e-runner")).toBe("E2");
    expect(personInitials("")).toBe("?");
  });
});
