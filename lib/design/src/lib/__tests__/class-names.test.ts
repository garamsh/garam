import { readdirSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";

import { cn } from "../class-names";

const SRC = resolve(import.meta.dirname, "../..");

/** The text sizes globals.css names. */
const SIZES = [
  ...readFileSync(resolve(SRC, "styles/globals.css"), "utf8").matchAll(
    /^\s*--text-([a-z0-9]+(?:-[a-z0-9]+)*):/gm,
  ),
].map(([, name]) => name!);

describe("cn", () => {
  it.each(SIZES)("keeps the named size text-%s beside a colour", (name) => {
    expect(cn(`text-${name}`, "text-muted-foreground")).toBe(
      `text-${name} text-muted-foreground`,
    );
  });

  it("lets a later size beat a named one", () => {
    expect(cn("text-page", "text-xs")).toBe("text-xs");
  });

  it("is what every component joins with", () => {
    const direct = readdirSync(SRC, { recursive: true, encoding: "utf8" })
      .filter((file) => /\.tsx?$/.test(file) && file !== "lib/class-names.ts")
      .filter((file) =>
        /^import .* from "cn";$/m.test(
          readFileSync(resolve(SRC, file), "utf8"),
        ),
      );

    expect(direct).toEqual([]);
  });
});
