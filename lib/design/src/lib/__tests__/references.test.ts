import { describe, expect, it } from "vitest";

import {
  linkTo,
  mentionOf,
  putReference,
  splitReferences,
  triggerAt,
} from "../references";

describe("references", () => {
  it("writes a link and a mention as markdown a bot reads", () => {
    expect(linkTo("배포 복구 절차", "n1")).toBe("[배포 복구 절차](node:n1)");
    expect(linkTo("[a]\nb", "n2")).toBe("[a b](node:n2)");
    expect(mentionOf("Ops", "grn:acme/iam/bot/ops")).toBe(
      "[@Ops](person:grn:acme/iam/bot/ops)",
    );
  });

  it("cuts a text into its runs and references", () => {
    expect(
      splitReferences(
        "Fix by [Deploy](node:n1), [@Ops](person:grn:acme/iam/bot/ops) [site](https://garam.sh)",
      ),
    ).toEqual([
      "Fix by ",
      { kind: "node", id: "n1", name: "Deploy" },
      ", ",
      { kind: "person", id: "grn:acme/iam/bot/ops", name: "Ops" },
      " [site](https://garam.sh)",
    ]);
  });

  it("opens on # and @ but leaves a heading's # alone", () => {
    expect(triggerAt("see #배", 6)).toEqual({
      kind: "#",
      start: 4,
      query: "배",
    });
    expect(triggerAt("hi @", 4)).toEqual({ kind: "@", start: 3, query: "" });
    expect(triggerAt("#", 1)).toBeUndefined();
    expect(triggerAt("# ", 2)).toBeUndefined();
    expect(triggerAt("a\n# Title", 9)).toBeUndefined();
    expect(triggerAt("a\n#Ti", 5)).toEqual({
      kind: "#",
      start: 2,
      query: "Ti",
    });
    expect(triggerAt("## Two", 6)).toBeUndefined();
    expect(triggerAt("C#", 2)).toBeUndefined();
    expect(triggerAt("mail a@b", 8)).toBeUndefined();
    expect(triggerAt("#a b", 4)).toBeUndefined();
  });

  it("puts the reference where the trigger stood, a space after it", () => {
    const text = "see #de and more";
    const trigger = triggerAt(text, 7);
    expect(trigger).toBeDefined();
    expect(putReference(text, trigger!, 7, "[Deploy](node:n1)")).toEqual({
      text: "see [Deploy](node:n1) and more",
      caret: 21,
    });
    expect(
      putReference("a #de", triggerAt("a #de", 5)!, 5, "[D](node:n)"),
    ).toEqual({
      text: "a [D](node:n) ",
      caret: 14,
    });
  });
});
