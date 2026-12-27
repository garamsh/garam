import { describe, expect, it } from "vitest";

import {
  grnOf,
  ruleName,
  ruleSays,
  type Named,
  type NamedRule,
} from "../naming";

const ORG = "grn:root/iam/org/acme";
const BOT = `${ORG}/bot/jin`;
const USER = "grn:root/iam/user/u-1";
const DOC = `${ORG}/document/d-1`;
const BLANK = `${ORG}/document/d-2`;
const FOLDER = `${ORG}/document/d-3`;

// The words are the apps'; a test says which one was asked and with what.
const named: Named = {
  t: (word, values) =>
    [word.replace(/^permissions\./, ""), ...Object.values(values ?? {})].join(
      "|",
    ),
  action: (id) =>
    ({
      "iam:bot.host": "host bots",
      "iam:document.read": "read",
      "iam:document.comment": "comment",
      "iam:document.write": "write",
      "iam:document.manage": "manage",
    })[id],
  person: () => "Ada",
  thing: (grn) => ({ [ORG]: "Acme", [BOT]: "jin" })[grn],
  app: (slug) => `app ${slug}`,
  title: (grn) => ({ [DOC]: "Plan", [BLANK]: "", [FOLDER]: "Sales" })[grn],
  folder: (grn) => grn === FOLDER,
  names: {
    org: { grn: ORG, name: "Acme" },
    members: [],
    teams: [],
    bots: [],
    projects: [],
    installations: [],
    operators: [],
    clusters: [],
    actions: [],
    catalogue: [],
  },
};

const rule = (of: Partial<NamedRule>): NamedRule => ({ name: "Rule", ...of });

const link = (principal: string, resource: string, role: string) => ({
  principal,
  resource,
  role,
});

describe("the name of a rule", () => {
  it("is what a person gave it", () => {
    expect(ruleName(rule({ name: "bot owner link" }), named)).toBe(
      "bot owner link",
    );
    expect(ruleName(rule({ name: "mine", managedBy: "" }), named)).toBe("mine");
  });

  it("never shows a stored name the platform wrote", () => {
    for (const managedBy of ["documents", "clusters", "members", "later"]) {
      expect(
        ruleName(rule({ name: "kept inside thing", managedBy }), named),
      ).toBe("link.name.automatic");
    }
  });

  it("says who a role link is of, and whose bot an owner link is", () => {
    const said = (role: ReturnType<typeof link>) =>
      ruleName(rule({ managedBy: "members", link: role }), named);

    expect(said(link(USER, ORG, "admin"))).toBe("link.name.role|Ada");
    expect(said(link(USER, BOT, "owner"))).toBe("link.name.owner|jin");
  });

  it("says the member default and a grant of an install", () => {
    expect(
      ruleName(
        rule({ name: "document default view", managedBy: "documents" }),
        named,
      ),
    ).toBe("link.name.memberDefault");
    expect(
      ruleName(
        rule({ name: "notes-app iam:bot.host", managedBy: "clusters" }),
        named,
      ),
    ).toBe("link.name.grant|app notes-app|host bots");
    expect(
      ruleName(
        rule({ name: "notes-app iam:something.new", managedBy: "clusters" }),
        named,
      ),
    ).toBe("link.name.grantOther|app notes-app");
  });

  it("names the document a rule is on, where the reader may see it", () => {
    const said = (name: string, resource?: string) =>
      ruleName(rule({ name, managedBy: "documents", resource }), named);

    expect(said("document page edit", DOC)).toBe("link.name.shareOf|'Plan'");
    expect(said("document share view", FOLDER)).toBe(
      "link.name.folderOf|'Sales'",
    );
    expect(said("document listed only", DOC)).toBe("link.name.listedOf|'Plan'");
    expect(said("document bot home", DOC)).toBe("link.name.botOf|'Plan'");
    expect(said("document share edit", BLANK)).toBe(
      "link.name.shareOf|link.name.untitled",
    );
    expect(said("document share edit", `${ORG}/document/hidden`)).toBe(
      "link.name.shareOf|link.name.unreadable",
    );
    expect(said("document share edit")).toBe("link.name.documentShare");
  });
});

describe("what a rule says in the list", () => {
  const said = (of: Partial<NamedRule>) => ruleSays(rule(of), named);

  it("is who, the role and over what of a role link", () => {
    expect(said({ link: link(USER, ORG, "admin") })).toEqual({
      kind: "role",
      subject: "Ada",
      role: "link.role.admin",
      over: "rules.whole|Acme",
    });
  });

  it("calls the owner of a bot the bot's owner", () => {
    expect(said({ link: link(USER, BOT, "owner") })).toMatchObject({
      role: "link.role.botOwner",
      over: "jin",
    });
  });

  it("is the choices where the list reads them", () => {
    const choices = { who: [], actions: [], where: [], when: [] };

    expect(said({ choices })).toEqual({ kind: "choices", choices });
  });

  it("is code where a text has no choices, searched by what it names", () => {
    const text = `permit (principal == Iam::Bot::"${BOT}", action in [Iam::Action::"bot.host"], resource in Iam::Org::"${ORG}");`;

    expect(said({ text })).toEqual({
      kind: "code",
      terms: ["jin", "Acme", "host bots"],
    });
  });

  it("says a share's document and team by name", () => {
    const team = { type: "Iam::Team", grn: `${ORG}/group/sales` };
    const document = { type: "Iam::Document", grn: DOC };
    const choices = {
      who: [{ within: team }],
      actions: [],
      where: [{ within: document }],
      when: [],
    };

    expect(said({ choices })).toMatchObject({
      choices: { who: [{ entity: team }], where: [{ entity: document }] },
    });
  });

  it("is code, searched by the title, where the list says neither", () => {
    expect(said({ managedBy: "documents", resource: DOC })).toEqual({
      kind: "code",
      terms: ["Plan"],
    });
  });
});

describe("what a sharing setting's rule covers", () => {
  const said = (kind: string, principals: string[], actions: string[]) =>
    ruleSays(
      rule({
        name: "document page view",
        managedBy: "documents",
        resource: DOC,
        documentRule: { kind, principals, actions },
      }),
      named,
    );
  const ALL = [
    "document.read",
    "document.comment",
    "document.write",
    "document.manage",
  ];

  it("says a share of one page as of that page alone", () => {
    expect(
      said("page-share", [USER], ["document.read", "document.comment"]),
    ).toEqual({
      kind: "role",
      subject: "Ada",
      role: "read, comment",
      over: "link.document.pageOnly|'Plan'",
    });
  });

  it("says who a page shared to those listed falls on", () => {
    expect(said("listed-only", [], ALL)).toEqual({
      kind: "role",
      subject: "link.document.unlisted",
      role: "rules.anything",
      over: "Plan",
    });
  });

  it("says whom a bot's home does not forbid", () => {
    expect(said("bot-home", [BOT, USER], ALL)).toEqual({
      kind: "role",
      subject: "link.document.othersThan|jin, Ada",
      role: "rules.anything",
      over: "Plan",
    });
  });

  it.each([
    ["a kind", "page-copy", ["document.read"]],
    ["an action", "page-share", ["document.read", "document.print"]],
  ])("says %s it does not know as code", (_, kind, actions) => {
    expect(said(kind, [USER], actions)).toMatchObject({ kind: "code" });
  });
});

describe("a GRN", () => {
  it("is of the last type and identifier it names", () => {
    expect(grnOf(`${BOT}#note`)).toEqual({ type: "bot", id: "jin" });
  });
});
