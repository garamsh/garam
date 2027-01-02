import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import { useT } from "../i18n";
import { EmailConfirm } from "./EmailConfirm";
import { emailWhy } from "./emailWhy";

/** A button that deletes email for good, once that is confirmed. */
export function EmailDelete({
  title,
  note,
  run,
}: {
  title: string;
  note: string;
  run: () => Promise<void>;
}) {
  const t = useT();
  const [asking, setAsking] = useState(false);
  return (
    <>
      <Button
        size="sm"
        variant="outline"
        className="touch:h-11"
        onClick={() => setAsking(true)}
      >
        {t("email.delete")}
      </Button>
      {asking && (
        <EmailConfirm
          title={title}
          note={note}
          act="email.delete"
          destroys
          run={run}
          why={(error) =>
            emailWhy(error, t, {
              failed: "email.deleteFailed",
              unknown: "email.deleteUnknown",
            })
          }
          close={() => setAsking(false)}
        />
      )}
    </>
  );
}
