import { written } from "@garam/design/lib/hidden-marks";
import { useEffect, useState } from "react";

import type { EmailSend } from "../core/botEmail";
import { administers } from "../core/organization";
import type { Core } from "../core/place";
import { useT } from "../i18n";
import { EmailTry } from "./EmailTry";
import { emailWhy } from "./emailWhy";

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
  // The addresses that take email again.
  const [lifted, setLifted] = useState<readonly string[]>([]);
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
  const left = from.filter((one) => !lifted.includes(one.address));
  // Each address is asked for, whether or not another went through.
  const lift = async () => {
    const whys: string[] = [];
    for (const { address } of left)
      try {
        await core.writeToReturned(org, address);
        setLifted((before) => [...before, address]);
      } catch (error) {
        whys.push(`${written(address)}: ${emailWhy(error, t)}`);
      }
    return whys.join("\n");
  };
  return (
    <>
      <p className="text-xs text-destructive">
        {from.length > 0
          ? t("email.state.returned", {
              address: from.map((one) => written(one.address)).join(", "),
            })
          : t("email.state.returnedAll")}
      </p>
      {from.length > 0 && left.length === 0 ? (
        <p role="status" className="text-xs text-muted-foreground">
          {t("email.writesAgain")}
        </p>
      ) : (
        may &&
        left.length > 0 && <EmailTry word="email.writeAgain" run={lift} />
      )}
    </>
  );
}
