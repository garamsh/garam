/**
 * The names people read for the model IDs garam meets, and what it knows
 * of each. The one place they are written: the web and the desktop both
 * draw a model from here. An ID absent from it is shown as the ID and is
 * picked like any other.
 */

export interface ModelLabel {
  /** The name shown; the ID itself for a model garam does not know. */
  name: string;
  /** Who makes it, or null for a model garam does not know. */
  company: string | null;
}

interface Known {
  id: string;
  name: string;
  company: string;
  /** Offered first where it may be used. */
  recommended?: boolean;
}

// In the order a list shows them, the companies in that of their first
// model here.
const KNOWN: readonly Known[] = [
  {
    id: "claude-sonnet-5-6",
    name: "Claude Sonnet 5.6",
    company: "Anthropic",
    recommended: true,
  },
  {
    id: "claude-opus-5-6",
    name: "Claude Opus 5.6",
    company: "Anthropic",
    recommended: true,
  },
  { id: "claude-fable-5-2", name: "Claude Fable 5.2", company: "Anthropic" },
  { id: "claude-haiku-5-5", name: "Claude Haiku 5.5", company: "Anthropic" },
  { id: "claude-opus-5-5", name: "Claude Opus 5.5", company: "Anthropic" },
  { id: "claude-sonnet-5-5", name: "Claude Sonnet 5.5", company: "Anthropic" },
  { id: "z-ai/glm-5.3", name: "GLM 5.3", company: "Z.ai" },
  {
    id: "moonshotai/kimi-k3.1-pro",
    name: "Kimi K3.1 Pro",
    company: "Moonshot AI",
  },
  {
    id: "deepseek/deepseek-v4.1-flash",
    name: "DeepSeek V4.1 Flash",
    company: "DeepSeek",
  },
  { id: "qwen/qwen3.8-27b", name: "Qwen 3.8 27B", company: "Qwen" },
];

/**
 * The entry of an ID. An engine that reads the part before `/` as its
 * provider names Claude `anthropic/claude-…`, which is the same model.
 */
function known(id: string): Known | undefined {
  const bare = id.startsWith("anthropic/") ? id.slice("anthropic/".length) : id;
  return KNOWN.find((model) => model.id === bare);
}

export function modelLabel(id: string): ModelLabel {
  const model = known(id);
  if (model) return { name: model.name, company: model.company };
  return isFree(id)
    ? { name: id.slice(FREE.length), company: "opencode" }
    : { name: id, company: null };
}

/** What stands before the models opencode's makers let anyone use. */
const FREE = "opencode/";

/** Whether a model is one of opencode's own, which needs no key. */
export const isFree = (id: string): boolean => id.startsWith(FREE);

/**
 * The models garam knows an engine to run, for where neither a route nor
 * the engine lists any. Empty for an engine whose models follow the
 * account signed in to it.
 */
export function engineModels(harness: string): string[] {
  if (harness !== "claude-code") return [];
  return KNOWN.filter((model) => model.company === "Anthropic").map(
    (model) => model.id,
  );
}

/**
 * The model to choose ahead of a person, of those allowed: the
 * recommended one, else another Sonnet, else the first.
 */
export function preferredModel(allowed: readonly string[]): string {
  return (
    KNOWN.filter((model) => model.recommended)
      .map((model) => allowed.find((id) => known(id) === model))
      .find((id) => id !== undefined) ??
    allowed.find((id) => id.includes("sonnet")) ??
    allowed[0] ??
    ""
  );
}

export interface ModelGroup {
  /** The company, or null for the recommended and for the unknown. */
  company: string | null;
  recommended: boolean;
  ids: string[];
}

/**
 * The allowed models as a list shows them: the recommended ones first,
 * then each company's, then those garam does not know.
 */
export function modelGroups(allowed: readonly string[]): ModelGroup[] {
  const ids = [...new Set(allowed)];
  const order = (id: string) => {
    const model = known(id);
    return model ? KNOWN.indexOf(model) : KNOWN.length;
  };
  ids.sort((a, b) => order(a) - order(b));
  const groups: ModelGroup[] = [];
  const recommended = ids.filter((id) => known(id)?.recommended);
  if (recommended.length > 0) {
    groups.push({ company: null, recommended: true, ids: recommended });
  }
  for (const id of ids.filter((id) => !known(id)?.recommended)) {
    const { company } = modelLabel(id);
    const group = groups.find((g) => !g.recommended && g.company === company);
    if (group) group.ids.push(id);
    else groups.push({ company, recommended: false, ids: [id] });
  }
  return groups;
}
