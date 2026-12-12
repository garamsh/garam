import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import type { HubCore } from "./hub";
import { useT } from "./i18n";
import { message } from "./message";
import type { Word } from "./messages.en";
import type { Names } from "./names";
import { usePolled } from "./usePolled";

// The action of a bot's call of a connector's tool, whose resource is the
// connector.
const TOOL_CALL = "tool.call";

// What waits for the owner: the grant requests.
export function Waiting({ core, names }: { core: HubCore; names: Names }) {
  const t = useT();
  const requests = usePolled(core.grantRequests);
  const connectors = usePolled(core.connectors).data;
  const connectorName = (id: string) =>
    connectors?.find((one) => one.id === id)?.name ?? id;
  // The one answer being given: another waits for it.
  const [busy, setBusy] = useState(false);
  // Kept here, as what failed may be gone from the next read.
  const [failure, setFailure] = useState<string>();

  const answer = (what: Word, call: () => Promise<void>) => {
    setBusy(true);
    setFailure(undefined);
    call()
      .catch((error) => setFailure(t(what, { reason: message(error, t) })))
      .finally(() => {
        setBusy(false);
        requests.refresh();
      });
  };

  const waiting = requests.data?.length ?? 0;
  return (
    <section aria-label={t("waiting.title")} className="flex flex-col gap-3">
      {requests.failure && (
        <p role="alert" className="text-xs text-danger">
          {t("waiting.readFailed", { reason: requests.failure })}
        </p>
      )}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      {waiting > 0 && (
        <h2 className="text-sm font-semibold">{t("waiting.title")}</h2>
      )}
      {requests.data?.map((request) => {
        const who = names(request.principal);
        return (
          <article
            key={request.id}
            aria-label={t("waiting.requestFrom", { name: who })}
            className="flex flex-col gap-3 rounded-xl border bg-card px-4 py-3"
          >
            {request.action === TOOL_CALL ? (
              <p className="text-sm break-words">
                {t("waiting.useConnector", {
                  name: who,
                  connector: connectorName(request.resource),
                })}
              </p>
            ) : (
              <p className="text-sm break-words">
                {t("waiting.asksFor", {
                  name: who,
                  action: request.action,
                  resource: names(request.resource),
                })}
              </p>
            )}
            <div className="flex justify-end gap-2">
              <Button
                variant="outline"
                size="sm"
                disabled={busy}
                onClick={() =>
                  answer("waiting.refuseFailed", () =>
                    core.refuseGrantRequest(request.id),
                  )
                }
              >
                {t("waiting.refuse")}
              </Button>
              <Button
                size="sm"
                disabled={busy}
                onClick={() =>
                  answer("waiting.grantFailed", () =>
                    core.approveGrantRequest(request.id),
                  )
                }
              >
                {t("waiting.grant")}
              </Button>
            </div>
          </article>
        );
      })}
    </section>
  );
}
