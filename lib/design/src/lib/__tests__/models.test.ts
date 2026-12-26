import { describe, expect, it } from "vitest";

import {
  engineModels,
  isFree,
  modelGroups,
  modelLabel,
  preferredModel,
} from "../models";

describe("modelLabel", () => {
  it("names a model it knows, under any provider prefix an engine adds", () => {
    const sonnet = { name: "Claude Sonnet 5.6", company: "Anthropic" };
    expect(modelLabel("claude-sonnet-5-6")).toEqual(sonnet);
    expect(modelLabel("anthropic/claude-sonnet-5-6")).toEqual(sonnet);
    expect(modelLabel("z-ai/glm-5.3")).toEqual({
      name: "GLM 5.3",
      company: "Z.ai",
    });
  });

  it("names a free model of opencode's under opencode", () => {
    expect(modelLabel("opencode/big-pickle")).toEqual({
      name: "big-pickle",
      company: "opencode",
    });
    expect(isFree("opencode/big-pickle")).toBe(true);
    expect(isFree("anthropic/claude-sonnet-5-6")).toBe(false);
  });

  it("shows an unknown ID as the ID", () => {
    expect(modelLabel("acme/new-1")).toEqual({
      name: "acme/new-1",
      company: null,
    });
  });
});

describe("modelGroups", () => {
  it("leads with the recommended, then each maker, then the unknown", () => {
    expect(
      modelGroups([
        "acme/new-1",
        "z-ai/glm-5.3",
        "claude-haiku-5-5",
        "claude-sonnet-5-6",
      ]),
    ).toEqual([
      { company: null, recommended: true, ids: ["claude-sonnet-5-6"] },
      { company: "Anthropic", recommended: false, ids: ["claude-haiku-5-5"] },
      { company: "Z.ai", recommended: false, ids: ["z-ai/glm-5.3"] },
      { company: null, recommended: false, ids: ["acme/new-1"] },
    ]);
  });
});

describe("preferredModel", () => {
  it.each([
    [["claude-opus-5-6", "claude-sonnet-5-6"], "claude-sonnet-5-6"],
    [["claude-haiku-5-5", "claude-opus-5-6"], "claude-opus-5-6"],
    [["claude-haiku-5-5", "claude-sonnet-4-5"], "claude-sonnet-4-5"],
    [["z-ai/glm-5.3", "acme/new-1"], "z-ai/glm-5.3"],
    [[], ""],
  ])("chooses of %j", (allowed, chosen) => {
    expect(preferredModel(allowed)).toBe(chosen);
  });
});

describe("engineModels", () => {
  it("knows only what Claude Code runs", () => {
    expect(engineModels("claude-code")).toContain("claude-sonnet-5-6");
    expect(engineModels("claude-code")).not.toContain("z-ai/glm-5.3");
    expect(engineModels("codex")).toEqual([]);
  });
});
