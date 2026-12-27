import { Button } from "@garam/design/ui/button";

import { useT } from "../i18n";
import { saysUnreached } from "../core/unreached";
import { type OrgChats } from "../core/orgChats";
import { OrgUnread } from "../inbox/OrgFilter";

// What of the chats could not be read, with the ways to ask again.
export function ChatProblems({
  toldUnreached,
  whereFailure,
  enginesFailure,
  listing,
  chatsRead,
  orgChats,
  failure,
  failed,
  orgsUnread,
  organizations,
  read,
  readCluster,
  retryOrg,
}: {
  // A notice on the window already says a server was not reached.
  toldUnreached: boolean;
  whereFailure?: string;
  enginesFailure?: string;
  listing: { failure?: string; refresh: () => void };
  chatsRead: { failure?: string; refresh: () => void };
  orgChats: { failure?: string; refresh: () => void };
  // Why this PC's participants could not be read.
  failure?: string;
  // The organizations whose bots could not be read.
  failed: { id: string; name: string; reason: string }[];
  orgsUnread: NonNullable<OrgChats["orgs"]>;
  organizations: readonly { id: string; name: string }[];
  read: () => void;
  readCluster: (id: string) => void;
  retryOrg: (id: string) => void;
}) {
  const t = useT();
  // A server not reached fails every read at once, so their lines are
  // one, with one retry that asks them all again.
  const lost = (reason?: string) => !!reason && saysUnreached(reason, t);
  const unreached = [
    ...new Set(
      [
        whereFailure,
        enginesFailure,
        listing.failure,
        chatsRead.failure,
        ...failed.map((one) => one.reason),
        orgChats.failure,
        failure,
      ].filter((reason) => lost(reason)),
    ),
  ];
  const readAgain = () => {
    read();
    listing.refresh();
    chatsRead.refresh();
    orgChats.refresh();
    for (const one of failed) {
      readCluster(one.id);
      retryOrg(one.id);
    }
  };
  return (
    <>
      {unreached.length > 0 && (
        <div className="flex items-center gap-2 px-7 pt-3">
          {!toldUnreached &&
            unreached.map((reason) => (
              <p key={reason} role="alert" className="text-xs text-danger">
                {reason}
              </p>
            ))}
          <Button variant="outline" size="sm" onClick={readAgain}>
            {t("chat.tryAgain")}
          </Button>
        </div>
      )}
      {[
        whereFailure &&
          !lost(whereFailure) &&
          t("chat.whereFailed", { reason: whereFailure }),
        enginesFailure &&
          !lost(enginesFailure) &&
          t("chat.enginesFailed", { reason: enginesFailure }),
        listing.failure &&
          !lost(listing.failure) &&
          t("chat.workingFailed", { reason: listing.failure }),
        chatsRead.failure &&
          !lost(chatsRead.failure) &&
          t("chat.chatsFailed", { reason: chatsRead.failure }),
      ]
        .filter((line): line is string => !!line)
        .map((line) => (
          <p key={line} role="alert" className="px-7 pt-3 text-xs text-danger">
            {line}
          </p>
        ))}
      {failed
        .filter((one) => !lost(one.reason))
        .map((one) => (
          <div key={one.id} className="flex items-center gap-2 px-7 pt-3">
            <p role="alert" className="text-xs text-danger">
              {t("chat.clusterFailed", {
                organization: one.name,
                reason: one.reason,
              })}
            </p>
            <Button
              variant="outline"
              size="sm"
              onClick={() => {
                readCluster(one.id);
                if (orgsUnread.some((unread) => unread.org === one.id))
                  retryOrg(one.id);
              }}
            >
              {t("chat.tryAgain")}
            </Button>
          </div>
        ))}
      {orgChats.failure && !lost(orgChats.failure) && (
        <div className="flex items-center gap-2 px-7 pt-3">
          <p role="alert" className="text-xs text-danger">
            {t("chat.chatsFailed", { reason: orgChats.failure })}
          </p>
          <Button variant="outline" size="sm" onClick={orgChats.refresh}>
            {t("chat.tryAgain")}
          </Button>
        </div>
      )}
      {orgsUnread
        .filter((one) => !failed.some((each) => each.id === one.org))
        .map((one) => (
          <div key={one.org} className="px-7 pt-3">
            <OrgUnread
              name={
                organizations.find((o) => o.id === one.org)?.name ?? one.name
              }
              retry={() => retryOrg(one.org)}
            />
          </div>
        ))}
      {failure && !lost(failure) && (
        <div className="flex flex-col items-start gap-2 px-7 pt-3">
          <p role="alert" className="text-xs text-danger">
            {t("chat.hereFailed", { reason: failure })}
          </p>
          <Button variant="outline" onClick={read}>
            {t("chat.tryAgain")}
          </Button>
        </div>
      )}
    </>
  );
}
