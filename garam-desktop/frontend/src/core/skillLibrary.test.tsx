import { HeldFor, forgetHeld } from "@garam/design/hooks/use-held";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { libraryPort, NAMES_WAIT, orgSkillID } from "../skills/libraryPort";
import type { SkillCalls } from "./skillAdmin";
import type { LibraryCalls } from "./skillLibrary";
import { Skills } from "../skills/Skills";

beforeEach(() => {
  vi.stubGlobal(
    "ResizeObserver",
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  );
});

afterEach(() => {
  cleanup();
  forgetHeld();
});

const SAM = "grn:user:sam";
const DEV = "grn:acme/iam/group/dev";

const listed = {
  id: "mail",
  version: 2,
  name: { ko: "메일 답장", en: "Mail replies" },
  summary: { ko: "답장을 씁니다", en: "Writes replies" },
  categories: ["mail"],
  body: "Answer briefly.",
  sha256: "of-the-body",
  left: 0,
  source: {
    author: "octo",
    repository: "https://github.com/octo/skills",
    path: "mail",
    commit: "0123456789abcdef0123456789abcdef01234567",
  },
  license: { spdx: "MIT", text: "Permission is granted" },
  added: false,
  seen: "seen-mail",
};

const kept = {
  id: "sk-1",
  name: "Mail replies",
  summary: "Writes replies",
  body: "Answer.",
  sha256: "body",
  seen: "seen-kept",
  kind: "public",
  source: {
    id: "mail",
    url: "https://github.com/octo/skills",
    path: "mail",
    commit: "c",
    version: 1,
    author: "octo",
    license: "MIT",
    licenseText: "text",
  },
  allBots: false,
  bots: ["ada"],
  allOff: false,
  off: null,
  newer: {
    version: 2,
    name: "Mail replies",
    summary: "Writes replies",
    body: "Answer briefly.",
    seen: "seen-newer",
  },
};

const preview = {
  from: {
    kind: "github",
    url: "github.com/octo/skills",
    path: "a/SKILL.md",
  },
  name: "Notes",
  summary: "",
  body: "Take notes.",
  seen: "seen-notes",
  source: {
    url: "https://github.com/octo/skills",
    path: "a/SKILL.md",
    commit: "abc",
    author: "octo",
  },
  commitNamed: true,
};

function library(over: Record<string, unknown> = {}) {
  return {
    readPublic: vi.fn(async () => {}),
    public: vi.fn(async () => ({
      items: [listed],
      readAt: new Date().toISOString(),
      state: "current",
    })),
    skills: vi.fn(async () => [kept]),
    orgReferences: vi.fn(async () => []),
    addPublic: vi.fn(async () => {}),
    takesPublic: vi.fn(async () => true),
    addPublicToOrg: vi.fn(async () => {}),
    preview: vi.fn(async () => ({ preview })),
    addPreviewed: vi.fn(async () => {}),
    create: vi.fn(async () => {}),
    edit: vi.fn(async () => {}),
    give: vi.fn(async () => {}),
    takeVersion: vi.fn(async () => {}),
    remove: vi.fn(async () => {}),
    participants: vi.fn(async () => [
      { id: "owner", kind: "person", name: "Sam", role: "", look: "" },
      { id: "ada", kind: "bot", name: "Ada", role: "mail", look: "" },
      { id: "seat", kind: "bot", name: "Seat", role: "", look: "" },
    ]),
    ownBots: vi.fn(async () => ["ada"]),
    organizations: vi.fn(async () => [{ id: "acme", name: "Acme" }]),
    teams: vi.fn(async () => [{ grn: DEV, name: "Dev" }]),
    ...over,
  } as unknown as LibraryCalls;
}

const skills = (mayApply = true) =>
  ({
    list: vi.fn(async () => ({ mayApply, items: [] })),
  }) as unknown as SkillCalls;

const port = (calls = library(), org = skills()) =>
  libraryPort(calls, "en", SAM, org);

test("the public list is named in the app's language and added by what was shown", async () => {
  const calls = library();
  const read = await libraryPort(calls, "ko", SAM, skills()).browse();

  expect(read.public[0]).toMatchObject({
    name: "메일 답장",
    summary: "답장을 씁니다",
    sha256: "seen-mail",
    author: "octo",
  });
  expect(read.publicAsOf).toBeDefined();

  await port(calls).add({
    source: { kind: "public", id: "mail", version: 2 },
    sha256: "seen-mail",
    to: { bots: ["ada"] },
  });
  expect(calls.addPublic).toHaveBeenCalledWith(
    { id: "mail", seen: "seen-mail" },
    { allBots: false, bots: ["ada"] },
  );
});

test("a list never read has no time of reading, and an unreadable one says so", async () => {
  const read = await port(
    library({
      public: vi.fn(async () => ({
        items: null,
        readAt: "0001-01-01T00:00:00Z",
        state: "unreadable",
      })),
    }),
  ).browse();

  expect(read).toMatchObject({ public: [], publicUnreadable: true });
  expect(read.publicAsOf).toBeUndefined();
});

test("asking to read the list again reads it anew", async () => {
  const calls = library();
  await libraryPort(calls, "en").reread!();
  expect(calls.readPublic).toHaveBeenCalledOnce();
});

test("a public skill goes to an organization's teams", async () => {
  const calls = library();

  await port(calls).add({
    source: { kind: "public", id: "mail", version: 2 },
    sha256: "seen-mail",
    to: { org: "acme", target: { teams: [DEV] } },
  });

  expect(calls.addPublicToOrg).toHaveBeenCalledWith(
    SAM,
    "acme",
    { id: "mail", seen: "seen-mail" },
    { teams: [DEV] },
  );
  expect(calls.addPublic).not.toHaveBeenCalled();
});

test("organizations are offered to who may apply, where the server takes public skills", async () => {
  expect(await port().orgs!()).toEqual([
    { id: "acme", name: "Acme", teams: [{ id: DEV, name: "Dev" }] },
  ]);
  expect(await port(library(), skills(false)).orgs!()).toEqual([]);

  const unknown = skills();
  expect(
    await port(library({ takesPublic: vi.fn(async () => false) }), unknown)
      .orgs!(),
  ).toEqual([]);
  expect(unknown.list).not.toHaveBeenCalled();
});

test("a person in no organization asks no server", async () => {
  const calls = library({ organizations: vi.fn(async () => []) });

  expect(await port(calls).orgs!()).toEqual([]);
  expect(await libraryPort(calls, "en").orgs!()).toEqual([]);
  expect(calls.takesPublic).not.toHaveBeenCalled();
});

test("a text of an address is shown with what was not checked and added as shown", async () => {
  const calls = library();

  const shown = await port(calls).preview!({
    kind: "github",
    url: "github.com/octo/skills",
  });

  expect(shown).toMatchObject({
    sha256: "seen-notes",
    commitNamed: true,
    origin: { kind: "github", author: "octo", commit: "abc" },
  });
  if (!shown || "choose" in shown) throw new Error("no preview");
  await port(calls).add({
    source: shown.ref,
    sha256: shown.sha256,
    to: { bots: "all" },
  });
  expect(calls.addPreviewed).toHaveBeenCalledWith(preview.from, "seen-notes", {
    allBots: true,
    bots: [],
  });
});

test("a file picker left without a choice answers nothing", async () => {
  const calls = library({ preview: vi.fn(async () => ({})) });

  expect(await port(calls).preview!({ kind: "file" })).toBeUndefined();
  expect(calls.preview).toHaveBeenCalledWith({
    kind: "file",
    url: "",
    path: "",
  });
});

test("the person's own skills say where they are from and what is newer", async () => {
  const [one] = await port().mine!();

  expect(one).toMatchObject({
    sha256: "seen-kept",
    bots: ["ada"],
    origin: { kind: "public", version: 1, license: { spdx: "MIT" } },
    newer: { version: 2, sha256: "seen-newer" },
  });
});

test("writing, giving, taking a version and removing go to the core", async () => {
  const calls = library();
  const of = port(calls);
  const words = { name: "n", summary: "s", body: "b" };

  await of.save!(words);
  await of.save!({ ...words, id: "sk-1", sha256: "x" });
  await of.retarget!("sk-1", "all");
  await of.takeVersion!({ id: "sk-1", sha256: "seen-newer" });
  await of.remove!("sk-1");

  expect(calls.create).toHaveBeenCalledWith(words, {
    allBots: false,
    bots: [],
  });
  expect(calls.edit).toHaveBeenCalledWith("sk-1", words);
  expect(calls.give).toHaveBeenCalledWith("sk-1", { allBots: true, bots: [] });
  expect(calls.takeVersion).toHaveBeenCalledWith("sk-1", "seen-newer");
  expect(calls.remove).toHaveBeenCalledWith("sk-1");
});

test("only the person's own bots are offered", async () => {
  const calls = library();

  const bots = await port(calls).bots!();

  expect(bots.map((bot) => [bot.id, bot.about])).toEqual([["ada", "mail"]]);
  expect(calls.ownBots).toHaveBeenCalledWith(["ada", "seat"]);
});

test("the screen opens a public skill, says garam has not checked it, and keeps the place", async () => {
  const screenOf = () => (
    <HeldFor account="a">
      <Skills library={library()} />
    </HeldFor>
  );
  forgetHeld();
  const shown = render(screenOf());
  const [card] = await screen.findAllByRole("button", { name: "Mail replies" });
  fireEvent.click(card);
  expect(
    await screen.findByText("garam has not checked this skill"),
  ).toBeDefined();

  shown.unmount();
  render(screenOf());

  expect(
    await screen.findByText("garam has not checked this skill"),
  ).toBeDefined();
});

const referred = (skill: string, over: Record<string, unknown> = {}) => ({
  org: "acme",
  skill,
  version: 1,
  name: `name of ${skill}`,
  summary: `what ${skill} does`,
  body: `text of ${skill}`,
  state: "",
  allBots: false,
  bots: ["ada"],
  newer: null,
  ...over,
});

const orgCalls = (refs = [referred("sk")]) => {
  const calls = library({
    skills: vi.fn(async () => []),
    orgReferences: vi.fn(async () => refs),
    previewOrg: vi.fn(async () => ({
      name: "Orders",
      summary: "When ordering.",
      body: "Order twice.",
      version: 3,
      seen: "seen-orders",
    })),
    addOrg: vi.fn(async () => {}),
    giveOrg: vi.fn(async () => {}),
    takeOrgVersion: vi.fn(async () => {}),
    removeOrg: vi.fn(async () => {}),
  });
  return calls;
};

const applying = () =>
  ({
    list: vi.fn(async () => ({
      mayApply: false,
      items: [
        { id: "sk", name: "Orders", summary: "", on: true, version: 3 },
        { id: "off", name: "Off", summary: "", on: false, version: 1 },
        { id: "draft", name: "Draft", summary: "", on: true },
      ],
    })),
  }) as unknown as SkillCalls;

test("an organization's skill that is on is offered to the person's bots and added by what was shown", async () => {
  const calls = orgCalls();
  const of = libraryPort(calls, "en", SAM, applying());

  const read = await of.browse();
  const shown = await of.preview!({ kind: "org", org: "acme", skill: "sk" });
  await of.add({
    source: { kind: "org", org: "acme", skill: "sk" },
    sha256: "seen-orders",
    to: { bots: ["ada"] },
  });

  expect(read.organization).toMatchObject([
    { id: "sk", orgName: "Acme", added: true, bots: ["ada"] },
  ]);
  expect(shown).toMatchObject({
    body: "Order twice.",
    sha256: "seen-orders",
    origin: { kind: "org", org: "Acme" },
  });
  expect(calls.addOrg).toHaveBeenCalledWith(SAM, "acme", "sk", "seen-orders", {
    allBots: false,
    bots: ["ada"],
  });
});

test("giving, taking a version and removing an organization's skill name it", async () => {
  const calls = orgCalls();
  const of = port(calls);
  const [one] = await of.mine!();

  await of.retarget!(one.id, "all");
  await of.takeVersion!({ id: one.id, sha256: "seen-newer" });
  await of.remove!(one.id);

  expect(calls.giveOrg).toHaveBeenCalledWith(SAM, "acme", "sk", {
    allBots: true,
    bots: [],
  });
  expect(calls.takeOrgVersion).toHaveBeenCalledWith(
    SAM,
    "acme",
    "sk",
    "seen-newer",
  );
  expect(calls.removeOrg).toHaveBeenCalledWith(SAM, "acme", "sk");
  expect(calls.give).not.toHaveBeenCalled();
  expect(calls.remove).not.toHaveBeenCalled();
});

test("a skill the organization no longer uses says so and is taken out", async () => {
  const calls = orgCalls([
    referred("sk", { state: "gone", name: "", summary: "", body: "" }),
    referred("other", { state: "unread", name: "", summary: "", body: "" }),
  ]);
  render(
    <HeldFor account="org">
      <Skills library={calls} />
    </HeldFor>,
  );
  fireEvent.mouseDown(await screen.findByRole("tab", { name: /In use/ }), {
    button: 0,
  });
  expect(await screen.findByText("It cannot be read now")).toBeDefined();
  expect(screen.getByText("Your organization no longer uses it")).toBeDefined();

  const [gone] = screen.getAllByRole("button", {
    name: "A skill of your organization",
  });
  fireEvent.click(gone);
  fireEvent.click(await screen.findByRole("button", { name: "Remove" }));
  expect(screen.queryByText("Text the bot reads")).toBeNull();
});

test("a newer version of an organization's skill is shown with both texts and taken by what was shown", async () => {
  const calls = orgCalls([
    referred("sk", {
      newer: {
        version: 2,
        name: "name of sk",
        summary: "what sk does",
        body: "newer text of sk",
        seen: "seen-newer",
      },
    }),
  ]);
  render(
    <HeldFor account="newer">
      <Skills library={calls} account={SAM} />
    </HeldFor>,
  );
  fireEvent.mouseDown(await screen.findByRole("tab", { name: /In use/ }), {
    button: 0,
  });
  fireEvent.click(await screen.findByRole("button", { name: "name of sk" }));

  fireEvent.click(
    await screen.findByRole("button", { name: "Use the new version" }),
  );

  expect(calls.takeOrgVersion).toHaveBeenCalledWith(
    SAM,
    "acme",
    "sk",
    "seen-newer",
  );
});

test("a garam that does not answer leaves the person's own skills listed", async () => {
  vi.spyOn(console, "error").mockImplementation(() => {});
  vi.useFakeTimers();
  try {
    const never = () => new Promise<never>(() => {});
    const calls = library({
      orgReferences: vi.fn(async () => [referred("sk", { state: "unread" })]),
      organizations: vi.fn(never),
    });

    const listed = libraryPort(calls, "en").mine!();
    await vi.advanceTimersByTimeAsync(NAMES_WAIT);

    expect((await listed).map((one) => [one.id, one.state])).toEqual([
      [kept.id, undefined],
      [orgSkillID("acme", "sk"), "unread"],
    ]);

    const unreferred = libraryPort(
      library({ orgReferences: vi.fn(async () => Promise.reject("down")) }),
      "en",
    );
    expect((await unreferred.mine!()).map((one) => one.id)).toEqual([kept.id]);
  } finally {
    vi.useRealTimers();
  }
});
