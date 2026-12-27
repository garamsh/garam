import { folded, type Counterpart } from "./InboxThread";
import { OWNER, type Standing } from "../core/hub";
import { useT } from "../i18n";
import {
  tagNames,
  type OrganizationNames,
  type useTags,
} from "./organizationTags";
import { type Registration, RegistrationState } from "../core/registeredBots";

// The participant standing for an organization's members, as the core
// names it (ADR-0258).
const CORRESPONDENT = "org:";

export function useSenders({
  registered,
  organizations,
  tags,
  names,
  isBot,
}: {
  registered: Registration[] | undefined;
  organizations: OrganizationNames;
  tags: ReturnType<typeof useTags>;
  names: (id: string) => string;
  isBot: (id: string) => boolean;
}) {
  const t = useT();
  // Who a row or a head is from. An organization is told from what the
  // PC holds alone: its correspondent, the registration of a bot, or the
  // tag of a message. Where it holds none, a note says whose the sender
  // is, or that the organization is not known; a bot waits for the
  // registrations before it is called the reader's own. A sender the
  // server did not find in the organization is shown with neither, and a
  // correspondent, which is named by its organization, without its name.
  const from = (
    id: string,
    mail?: string,
    standing?: Standing,
  ): { sender?: string; organization?: string; note?: string } => {
    const correspondent = id.startsWith(CORRESPONDENT);
    if (folded(standing)) {
      return { sender: correspondent ? undefined : names(id) };
    }
    if (correspondent) {
      const slug = id.slice(CORRESPONDENT.length);
      return { organization: organizations.get(slug) ?? names(id) };
    }
    const registration = registered?.find(
      (one) => one.bot === id && one.state === RegistrationState.StateActive,
    );
    const organization = registration
      ? organizations.get(registration.organization)
      : mail
        ? tagNames(tags, mail, organizations).join(", ")
        : undefined;
    if (organization) return { sender: names(id), organization };
    const own = !registration && isBot(id);
    const note =
      id === OWNER
        ? t("inbox.you")
        : own
          ? registered && t("inbox.myBot")
          : t("inbox.unknownOrg");
    return { sender: names(id), note };
  };

  const counterpart = (id: string): Counterpart => ({
    id,
    name: names(id),
    bot: isBot(id),
    who: isBot(id)
      ? t("inbox.yourBot")
      : id === OWNER
        ? t("inbox.you")
        : t("inbox.outside"),
  });
  return { from, counterpart };
}
