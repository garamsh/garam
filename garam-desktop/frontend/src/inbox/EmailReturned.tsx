import { written } from "@garam/design/lib/hidden-marks";
import { useEffect, useState } from "react";

import type { EmailSend } from "../core/botEmail";
import { administers } from "../core/organization";
import type { Core } from "../core/place";
import { useT } from "../i18n";
import { EmailTry } from "./EmailTry";

type ReturnedCore = Pick<Core, "organizationRole" | "writeToReturned">;

// An email that came back. Nothing more goes to the address, until an
// administrator lets it.
export function EmailReturned({
  core,
  org,
  send,
}: {
  core: ReturnedCore;
  org: string;
  send: EmailSend;
}) {
  const t = useT();
  const [may, setMay] = useState(false);
  const [lifted, setLifted] = useState(false);
  useEffect(() => {
    let current = true;
    core.organizationRole(org).then(
      (role) => current && setMay(administers(role)),
      // A role that is not read is no administrator's.
      () => {},
    );
    return () => {
      current = false;
    };
  }, [core, org]);
  const from = send.to.filter((one) => one.returned);
  return (
    <>
      <p className="text-xs text-destructive">
        {from.length > 0
          ? t("email.state.returned", {
              address: from.map((one) => written(one.address)).join(", "),
            })
          : t("email.state.returnedAll")}
      </p>
      {lifted ? (
        <p role="status" className="text-xs text-muted-foreground">
          {t("email.writesAgain")}
        </p>
      ) : (
        may &&
        from.length > 0 && (
          <EmailTry
            word="email.writeAgain"
            run={async () => {
              for (const one of from)
                await core.writeToReturned(org, one.address);
              setLifted(true);
            }}
          />
        )
      )}
    </>
  );
}
