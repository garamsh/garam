import {
  Blocks,
  Bot,
  FolderGit2,
  Handshake,
  House,
  Server,
  ScrollText,
  Settings,
  ShieldCheck,
  UserRound,
  UsersRound,
  type LucideIcon,
} from "lucide-react";

import { navigationEn } from "@/lib/messages/navigation.en";
import type { MessageKey, Translate } from "@/lib/messages";

/** An organization as the console shows it: its slug and name, never its GRN. */
export type ConsoleOrg = { slug: string; name: string };

/** One entry of the org-scoped navigation. */
export type ConsoleSection = {
  /** Path segment below the organization; empty for Home. */
  segment: string;
  /** The catalogue key of the section's name. */
  label: MessageKey;
  icon: LucideIcon;
  /**
   * The actions reading what the section lists. The list column leaves the
   * section out where the server denies every one; Home has none and is
   * always listed.
   */
  reads?: readonly string[];
  /**
   * Present on a section whose entries each have a page of their own
   * below it: what the breadcrumb calls the create page, and what it
   * calls an entry's page before that page has named the entry. A
   * section whose identifiers may be `NEW_ITEM` itself has no create
   * page, so that segment stays an entry's.
   */
  items?: {
    create?: MessageKey;
    fallback: MessageKey;
    /** Pages below an entry's own page, each a segment of its own. */
    pages?: readonly ConsoleItemPage[];
    /**
     * Present where an entry holds entries of its own, each with a
     * page of its own below the entry's: what the breadcrumb calls one
     * before its page has named it.
     */
    children?: { fallback: MessageKey };
  };
};

/** A page below one entry's page, such as an operator's setup. */
export type ConsoleItemPage = { segment: string; label: MessageKey };

/** The segment below an item section that opens its create page. */
export const NEW_ITEM = "new";

/** The org-scoped sections, in the palette's and the breadcrumb's order. */
export const CONSOLE_SECTIONS: readonly ConsoleSection[] = [
  { segment: "", label: "nav.home", icon: House },
  {
    segment: "projects",
    label: "nav.projects",
    icon: FolderGit2,
    reads: ["iam:project.read"],
    items: { fallback: "nav.fallback.project" },
  },
  {
    segment: "agents",
    label: "nav.bots",
    icon: Bot,
    reads: ["iam:bot.read"],
    items: { create: "nav.create.bot", fallback: "nav.fallback.bot" },
  },
  {
    // The personal bots members registered with the organization
    // (ADR-0251), each with where it runs and its isolation.
    segment: "registered-bots",
    label: "nav.registeredBots",
    icon: Bot,
    reads: ["iam:bot.read"],
    items: { fallback: "nav.fallback.registeredBot" },
  },
  {
    segment: "people",
    label: "nav.members",
    icon: UserRound,
    reads: ["iam:org.member-list"],
    items: { fallback: "nav.fallback.member" },
  },
  {
    segment: "teams",
    label: "nav.groups",
    icon: UsersRound,
    reads: ["iam:group.read"],
    items: { create: "nav.create.group", fallback: "nav.fallback.group" },
  },
  {
    segment: "settings",
    label: "nav.settings",
    icon: Settings,
    reads: ["iam:org.read"],
  },
  {
    // Where bots run: clusters, PCs and app instances on one list
    // (ADR-0204). A cluster has a page of its own below it.
    segment: "places",
    label: "nav.places",
    icon: Server,
    reads: ["iam:operator.read", "iam:bot.read", "iam:app.read"],
    // A cluster's identifier is typed, and `new` is one: registering
    // stays on the list page rather than taking that segment
    // (ADR-0074). `connect` is its setup and `keys` is reserved beside
    // it; both sit below an identifier, so neither takes one
    // (ADR-0074).
    items: {
      fallback: "nav.fallback.cluster",
      pages: [{ segment: "connect", label: "nav.page.connect" }],
    },
  },
  {
    segment: "apps",
    label: "nav.apps",
    icon: Blocks,
    reads: ["iam:app.read"],
    // An installation is named by its app's slug, and each of its
    // instances by the identifier garam minted (ADR-0192).
    items: {
      fallback: "nav.fallback.app",
      children: { fallback: "nav.fallback.instance" },
    },
  },
  {
    segment: "permissions",
    label: "nav.permissions",
    icon: ShieldCheck,
    reads: ["iam:policy.read"],
    // A policy's identifier is the platform's `p-` or `link-` one, so
    // `new` takes none; `new-version` sits below an identifier.
    items: {
      create: "nav.create.policy",
      fallback: "nav.fallback.policy",
      pages: [{ segment: "new-version", label: "nav.page.newVersion" }],
    },
  },
  {
    segment: "consents",
    label: "nav.appAccess",
    icon: Handshake,
    reads: ["iam:consent.read"],
  },
  {
    segment: "audit",
    label: "nav.audit",
    icon: ScrollText,
    reads: ["iam:audit.read"],
  },
];

/**
 * Where a console pathname sits in the console's structure. `item` is
 * the segment below a section that has item pages: `NEW_ITEM` for its
 * create page, or an entry's identifier.
 */
export type ConsoleLocation =
  | { kind: "orgs" }
  | { kind: "new-org" }
  | {
      kind: "org";
      org: string;
      section: ConsoleSection;
      item?: string;
      itemPage?: ConsoleItemPage;
      /** The identifier of the entry below `item`, where the section nests entries. */
      child?: string;
    }
  | { kind: "invitation" }
  | { kind: "device" }
  | { kind: "sessions" }
  | { kind: "unknown" };

/** What the breadcrumb and the page call the CLI sign-in page. */
export const DEVICE_LABEL = navigationEn["nav.device"];

/** What the breadcrumb, the page and the user menu call the sessions page. */
export const SESSIONS_LABEL = navigationEn["nav.sessions"];

/** A breadcrumb entry; the last one is the current page and has no href. */
export type Crumb = { label: string; href?: string };

/** The URL of a section inside an organization; "" is Home. */
export function orgHref(org: string, segment: string): string {
  return segment ? `/console/orgs/${org}/${segment}` : `/console/orgs/${org}`;
}

/**
 * Reads the shell's position out of the pathname. The shell renders in
 * a layout, which does not re-render on navigation, so every part that
 * marks the current route derives it from the live pathname instead.
 */
export function parseConsolePath(pathname: string): ConsoleLocation {
  const segments = pathname.split("/").filter(Boolean);
  if (segments[0] !== "console" || segments.length > 6) {
    return { kind: "unknown" };
  }
  if (segments[1] === "invitations") return { kind: "invitation" };
  if (segments.length === 2 && segments[1] === "device") {
    return { kind: "device" };
  }
  if (segments.length === 2 && segments[1] === "sessions") {
    return { kind: "sessions" };
  }
  if (segments[1] !== "orgs") return { kind: "unknown" };
  if (segments.length === 2) return { kind: "orgs" };
  if (segments[2] === "new") return { kind: "new-org" };

  const segment = segments.length >= 4 ? segments[3] : "";
  const section = CONSOLE_SECTIONS.find((item) => item.segment === segment);
  if (!section) return { kind: "unknown" };
  if (segments.length === 6) {
    if (section.items?.children) {
      return {
        kind: "org",
        org: segments[2],
        section,
        item: segments[4],
        child: segments[5],
      };
    }
    const itemPage = section.items?.pages?.find(
      (page) => page.segment === segments[5],
    );
    if (!itemPage) return { kind: "unknown" };
    return {
      kind: "org",
      org: segments[2],
      section,
      item: segments[4],
      itemPage,
    };
  }
  if (segments.length === 5) {
    if (!section.items) return { kind: "unknown" };
    return { kind: "org", org: segments[2], section, item: segments[4] };
  }
  return { kind: "org", org: segments[2], section };
}

/**
 * The trail from the organizations list down to the current page.
 * `itemName` is what an item page has named its entry; until it has,
 * the crumb carries the section's fallback rather than the identifier.
 */
export function consoleCrumbs(
  location: ConsoleLocation,
  orgs: readonly ConsoleOrg[],
  t: Translate,
  itemName?: string,
): Crumb[] {
  const organizations: Crumb = {
    label: t("nav.organizations"),
    href: "/console/orgs",
  };
  switch (location.kind) {
    case "orgs":
      return [{ label: organizations.label }];
    case "new-org":
      return [organizations, { label: t("nav.newOrganization") }];
    case "org": {
      // An organization the caller cannot see is not in the list; its
      // slug is the only name the shell has for it.
      const org = orgs.find((candidate) => candidate.slug === location.org);
      const trail: Crumb[] = [
        organizations,
        { label: org?.name ?? location.org, href: orgHref(location.org, "") },
      ];
      const { section, item, itemPage, child } = location;
      if (item === undefined || !section.items) {
        return [...trail, { label: t(section.label) }];
      }
      const sectionCrumb: Crumb = {
        label: t(section.label),
        href: orgHref(location.org, section.segment),
      };
      if (child !== undefined && section.items.children) {
        return [
          ...trail,
          sectionCrumb,
          {
            // The installation is named by its app's slug, which the
            // trail already holds.
            label: item,
            href: orgHref(location.org, `${section.segment}/${item}`),
          },
          { label: itemName ?? t(section.items.children.fallback) },
        ];
      }
      if (itemPage && section.items) {
        return [
          ...trail,
          sectionCrumb,
          {
            label: itemName ?? t(section.items.fallback),
            href: orgHref(location.org, `${section.segment}/${item}`),
          },
          { label: t(itemPage.label) },
        ];
      }
      return [
        ...trail,
        sectionCrumb,
        {
          label:
            item === NEW_ITEM && section.items.create !== undefined
              ? t(section.items.create)
              : (itemName ?? t(section.items.fallback)),
        },
      ];
    }
    case "invitation":
      return [organizations, { label: t("nav.invitation") }];
    case "device":
      return [organizations, { label: t("nav.device") }];
    case "sessions":
      return [organizations, { label: t("nav.sessions") }];
    case "unknown":
      return [];
  }
}

/**
 * Whether the location is inside an organization the caller's list,
 * read in full, does not hold. A list the API did not answer (`null`)
 * says nothing either way.
 */
export function isUnknownOrg(
  location: ConsoleLocation,
  orgs: readonly ConsoleOrg[] | null,
): boolean {
  return (
    location.kind === "org" &&
    orgs !== null &&
    !orgs.some((org) => org.slug === location.org)
  );
}

/**
 * The trail to a page that does not exist: the crumbs above it that do,
 * then "Not found" in place of a name the page never read. An unknown
 * organization has nothing above it but the organizations list.
 */
export function notFoundCrumbs(
  location: ConsoleLocation,
  orgs: readonly ConsoleOrg[] | null,
  t: Translate,
): Crumb[] {
  const notFound: Crumb = { label: t("nav.notFound") };
  if (location.kind !== "org" || isUnknownOrg(location, orgs)) {
    return [{ label: t("nav.organizations"), href: "/console/orgs" }, notFound];
  }
  return [...consoleCrumbs(location, orgs ?? [], t).slice(0, -1), notFound];
}
