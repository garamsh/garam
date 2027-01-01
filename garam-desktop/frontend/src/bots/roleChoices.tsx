import { roleOf } from "@garam/design/roles/catalog";
import type { RoleDraft } from "@garam/design/roles/draft";
import type { Choice, Choices, RoleFormWords } from "@garam/design/roles/form";
import { useCallback } from "react";

import { Kind } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/skill/models";
import { State } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/skill/catalog/models";
import type { HubCore } from "../core/hub";
import type { LibraryCalls } from "../core/skillLibrary";
import { useLanguage, useT } from "../i18n";
import { usePolled } from "../lib/usePolled";
import {
  type ConnectorsCore,
  PROVIDERS,
  useConnect,
} from "../components/useConnect";
import type { Part } from "./madeParts";

const publicKey = (id: string) => `public:${id}`;

// What this app offers a new bot: the owner's connectors, their own
// skills, the public skills the role suggests, and the names their bots
// hold. It selects nothing itself.
export function useRoleChoices({
  core,
  draft,
  change,
}: {
  core: ConnectorsCore &
    Pick<HubCore, "automationTools"> & { library?: LibraryCalls };
  draft: RoleDraft;
  change: (draft: RoleDraft) => void;
}) {
  const t = useT();
  const { spoken } = useLanguage();
  const connectors = usePolled(core.connectors);
  const participants = usePolled(core.participants).data;
  const { library } = core;
  const readSkills = useCallback(
    async () => (library ? await library.skills() : undefined),
    [library],
  );
  const readPublic = useCallback(
    async () => (library ? await library.public() : undefined),
    [library],
  );
  const kept = usePolled(readSkills).data;
  const list = usePolled(readPublic).data;
  const github = useConnect({
    core,
    provider: "github",
    offer: !connectors.data?.some((one) => one.provider === "github"),
    words: t("newBot.connect"),
    changed: connectors.refresh,
  });

  const held = connectors.data ?? [];
  // Slack is an organization's bot's alone, and this app makes personal
  // bots.
  const suggested = (roleOf(draft.role)?.connectors ?? []).filter(
    (one) => one.key !== "slack",
  );
  const found = suggested.map((one) => ({
    one,
    kept: held.find(
      (each) =>
        each.provider === one.key || each.name.toLowerCase() === one.key,
    ),
  }));
  const listed = new Set(found.flatMap(({ kept }) => kept?.id ?? []));
  const others = held.filter((each) => !listed.has(each.id));
  const has = (id: string) => draft.connectors.includes(id);
  const rows: Choice[] = [
    ...found.flatMap(({ one, kept }): Choice[] => {
      const row = { name: one.name, line: one.line[spoken] };
      if (kept) return [{ ...row, id: kept.id, checked: has(kept.id) }];
      // A service this app cannot sign in to, and none kept by hand, is
      // not shown: there is nothing to give.
      return connectors.data && one.key in PROVIDERS
        ? [{ ...row, id: one.key, trailing: github.button }]
        : [];
    }),
    ...others
      .filter((each) => has(each.id))
      .map((each) => ({
        id: each.id,
        name: each.name,
        line: "",
        checked: true,
      })),
  ];
  const offeredAutomation = roleOf(draft.role)?.automation;
  // The connectors the role's first automation would be allowed: those
  // selected that its task works with.
  const used = held.filter(
    (each) =>
      has(each.id) &&
      found.some(
        ({ one, kept }) =>
          kept?.id === each.id && offeredAutomation?.uses.includes(one.key),
      ),
  );
  const outputs = offeredAutomation?.outputs ?? [];
  const select = (list: string[], id: string, on: boolean) =>
    on ? [...list, id] : list.filter((each) => each !== id);

  const offered: Choices = {
    rows,
    more: others.filter((each) => !has(each.id)),
    toggle: (id, on) =>
      change({ ...draft, connectors: select(draft.connectors, id, on) }),
  };
  // A skill of the public list is selected under its id there, so that
  // it stays selected once it is one of the person's own.
  const skills = new Map<
    string,
    { name: string; line: string; give: (bot: string) => Promise<unknown> }
  >();
  // A list read too long ago adds nothing, so it offers nothing.
  for (const item of list?.state === State.Current ? (list.items ?? []) : [])
    skills.set(publicKey(item.id), {
      name: item.name[spoken],
      line: item.summary[spoken],
      give: (bot) =>
        library!.addPublic(
          { id: item.id, seen: item.seen },
          { allBots: false, bots: [bot] },
        ),
    });
  const own: string[] = [];
  const everyBots = new Set<string>();
  for (const one of kept ?? []) {
    const listed =
      one.kind === Kind.KindPublic ? publicKey(one.source.id) : undefined;
    const key = listed && !own.includes(listed) ? listed : one.id;
    own.push(key);
    // One given to every bot is the new one's already.
    if (one.allBots) everyBots.add(key);
    skills.set(key, {
      name: one.name,
      line: one.summary,
      give: (bot) => library!.switch(one.id, bot, true),
    });
  }
  // Until the person's own are read, one they keep could be added twice.
  const roleSkills = kept
    ? (roleOf(draft.role)?.skills ?? [])
        .map(publicKey)
        .filter((key) => skills.has(key))
    : [];
  const picked = [...skills.keys()].filter(
    (key) => draft.skills.includes(key) && !everyBots.has(key),
  );
  const shown = [...new Set([...roleSkills, ...picked])].filter(
    (key) => !everyBots.has(key),
  );
  const taught: Choices = {
    rows: shown.map((key) => ({
      id: key,
      name: skills.get(key)!.name,
      line: skills.get(key)!.line,
      checked: draft.skills.includes(key),
    })),
    more: own
      .filter((key) => !everyBots.has(key) && !shown.includes(key))
      .map((key) => ({ id: key, name: skills.get(key)!.name })),
    toggle: (id, on) =>
      change({ ...draft, skills: select(draft.skills, id, on) }),
  };

  const words: RoleFormWords = {
    role: t("newBot.role"),
    change: t("newBot.roleChange"),
    name: t("newBot.name"),
    instructions: t("newBot.instructions"),
    instructionsHint: t("newBot.instructionsHint"),
    connectors: t("newBot.connectors"),
    suggested: t("newBot.suggested"),
    skills: t("newBot.skills"),
    automation: t("newBot.automation"),
    add: t("newBot.add"),
    addConnector: t("newBot.addConnector"),
    addSkill: t("newBot.addSkill"),
  };

  // What the line under the automation says it may do, made from the
  // same lists as what it is allowed.
  const uses = used.length
    ? t(outputs.length ? "newBot.mayAlsoUse" : "newBot.mayUse", {
        names: used.map((one) => one.name).join(", "),
      })
    : "";
  const note = outputs.reduceRight(
    (rest, output) =>
      rest ? t(`newBot.may.${output}And`, { rest }) : t(`newBot.may.${output}`),
    uses,
  );

  return {
    words,
    note: note || undefined,
    // What the automation of bot is allowed. It throws where the tools
    // of a connector it is to use cannot be read.
    allow: async (bot: string) => {
      const listed = used.length ? await core.automationTools(bot) : [];
      const tools = used.flatMap((one) => {
        const own = listed.filter((tool) => tool.connector === one.id);
        // A connector whose server did not answer is left out of the
        // list, with no error.
        if (!own.length) throw new Error(`no tools listed for ${one.name}`);
        return own.map((tool) => tool.name);
      });
      return { tools, outputs: [...outputs], all: false };
    },
    connectors: offered,
    skills: library && taught,
    // How a sign-in to a service started here goes.
    said: github.said,
    names: (participants ?? [])
      .filter((one) => one.kind === "bot")
      .map((one) => one.name),
    // What the bot is to be given: what was selected and is still here.
    chosen: (bot: string): Part[] => [
      ...held
        .filter((one) => has(one.id))
        .map((one) => ({
          name: one.name,
          give: () => core.giveConnector(one.id, bot),
        })),
      ...picked.map((key) => ({
        name: skills.get(key)!.name,
        give: () => skills.get(key)!.give(bot),
      })),
    ],
  };
}
