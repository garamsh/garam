import { useState } from "react";

import type { OrgMail, OrgMailPage } from "../core/orgMail";
import { latestMail } from "../orgs/orgAlone";
import { joinReads, type OrgRead, unreadOrg } from "../core/orgReads";
import { useT } from "../i18n";
import { message } from "../lib/message";

// The organizations' mail: the newest page, which the caller polls, and
// the older pages asked for.
export function useOrgMail(
  newest: OrgMailPage | undefined,
  olderOrgMail: (pageToken: string) => Promise<OrgMailPage>,
) {
  const t = useT();
  // The pages older than the newest, which polling does not replace,
  // and the token of the page after the last of them; until one is read
  // the newest page's token names the next.
  const [olderMails, setOlderMails] = useState<OrgMail[]>([]);
  const [olderNext, setOlderNext] = useState<{ token?: string }>();
  // How the organizations went on the older pages.
  const [olderReads, setOlderReads] = useState<OrgRead[]>([]);
  const [olderFailure, setOlderFailure] = useState<string>();
  const newestMails = newest?.mail ?? [];
  const nextToken = olderNext ? olderNext.token : newest?.nextPageToken;
  const heldIds = new Set(newestMails.map((one) => one.id));
  const heldMails = [
    ...newestMails,
    ...olderMails.filter((one) => !heldIds.has(one.id)),
  ].sort(latestMail);
  const showOlder = async () => {
    if (!nextToken) return;
    try {
      const page = await olderOrgMail(nextToken);
      setOlderMails((all) => [...all, ...page.mail]);
      setOlderNext({ token: page.nextPageToken });
      setOlderReads((all) => joinReads(all, page.orgs));
      setOlderFailure(undefined);
    } catch (error) {
      setOlderFailure(message(error, t));
    }
  };
  // Reads again what an older page lacked of an organization.
  const reread = (org: string) => {
    // What an older page lacked is read by going back over the pages.
    if (olderReads.some((one) => one.org === org && unreadOrg(one))) {
      setOlderMails([]);
      setOlderNext(undefined);
      setOlderReads([]);
    }
  };
  return {
    heldMails,
    nextToken,
    olderReads,
    olderFailure,
    showOlder,
    reread,
  };
}
