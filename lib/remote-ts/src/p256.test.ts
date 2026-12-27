import { afterEach, describe, expect, it, vi } from "vitest";

import { concat } from "./bytes";
import { readPoint } from "./document";
import { importPublic, p256 } from "./hpke";
import { isP256Point } from "./p256";

const prime =
  "ffffffff00000001000000000000000000000000ffffffffffffffffffffffff";
// The generator of the curve (SEC 2).
const gx = "6b17d1f2e12c4247f8bce6e563a440f277037d812deb33a0f4a13945d898c296";
const gy = "4fe342e2fe1a7f9b8ee7eb4a7c0f9e162bce33576b315ececbb6406837bf51f5";
// (0, sqrt(b)) is on the curve, so x = p writes the same point twice.
const zeroY =
  "66485c780e2f83d72433bd5d84a06bb6541c2af31dae871728bf856a174f93f4";

function hex(text: string) {
  const pairs = text.match(/../g)!;
  return concat(new Uint8Array(pairs.map((pair) => parseInt(pair, 16))));
}

const good: [string, string][] = [
  ["the generator", "04" + gx + gy],
  ["a point with x of zero", "04" + "00".repeat(32) + zeroY],
];
const bad: [string, string][] = [
  ["a point off the curve", "04" + gx + gy.slice(0, -1) + "4"],
  ["two zeros", "04" + "00".repeat(64)],
  ["x of the prime", "04" + prime + zeroY],
  ["y not below the prime", "04" + gx + "ff".repeat(32)],
  ["another form", "02" + gx + gy],
  ["a byte less", "04" + gx + gy.slice(2)],
];

describe("a point of P-256", () => {
  afterEach(() => vi.restoreAllMocks());

  it.each(good)("is %s", (_, point) => {
    expect(isP256Point(hex(point))).toBe(true);
  });

  it.each(bad)("is not %s", (_, point) => {
    expect(isP256Point(hex(point))).toBe(false);
  });

  // As an engine does that reads whatever it is given.
  it.each(bad)("is not asked of the engine: %s", async (_, point) => {
    const taken = vi
      .spyOn(crypto.subtle, "importKey")
      .mockResolvedValue({} as CryptoKey);

    await expect(importPublic(p256, hex(point))).rejects.toThrow();
    expect(await readPoint(Buffer.from(hex(point)).toString("base64url"))).toBe(
      null,
    );
    expect(taken).not.toHaveBeenCalled();
  });
});
