// What the checks ask of page.ts's two answers.
import assert from "node:assert/strict";

// lost names, for each time the keys were read, those not read back;
// made is make's answer and found the last use's.
export function kept(made, lost, found) {
  const none = Object.fromEntries(Object.keys(lost).map((when) => [when, []]));
  assert.deepEqual(lost, none, "the keys that are not read back");
  assert.ok(made.opensPublished, "the published message of RFC 9180 opens");
  console.log(
    "the engine itself refuses a point off the curve:",
    made.engineRefuses,
  );
  assert.ok(made.openRefused, "nothing is computed with such a point");
  assert.ok(made.documentRefused, "such a point is no receiving key");
  assert.deepEqual(found.publicKeys, made.publicKeys);
  assert.equal(found.extractable, 0);
  assert.deepEqual(found.exportable, []);
  assert.equal(found.opened, found.plain);
  assert.equal(found.copied, found.plain);
  assert.ok(found.signedBefore, "what was signed before verifies");
  assert.ok(found.signsStill, "the key read back signs");
}
