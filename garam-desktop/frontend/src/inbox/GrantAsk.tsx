import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import type { GrantRequest, HubCore } from "../core/hub";
import { useT } from "../i18n";
import { message } from "../lib/message";
import type { Word } from "../messages.en";
import type { Names } from "../lib/names";
import { SiteAsk, useSiteAsk } from "./SiteAddress";

// The action of a bot's call of a connector's tool, whose resource is the
// connector.
const TOOL_CALL = "tool.call";

// The action of a bot's use of a secret, whose resource is the secret.
const SECRET_USE = "secret.use";

// What a request for a grant says, in words: who asks for what.
export function grantAsk(
  request: GrantRequest,
  names: Names,
  connectorName: (id: string) => string,
  t: ReturnType<typeof useT>,
) {
  const who = names(request.principal);
  return request.action === TOOL_CALL
    ? t("waiting.useConnector", {
        name: who,
        connector: connectorName(request.resource),
      })
    : t("waiting.asksFor", {
        name: who,
        action: request.action,
        resource: names(request.resource),
      });
}

// A bot's request for a grant, and the owner's two answers to it. done is
// told when it is answered. A secret whose site is at an address inside
// a network is granted once the owner confirmed the address.
export function GrantAsk({
  core,
  request,
  title,
  done,
}: {
  core: HubCore;
  request: GrantRequest;
  // What the request says, as grantAsk writes it.
  title: string;
  done: () => void;
}) {
  const t = useT();
  const [busy, setBusy] = useState(false);
  // Kept here, as what failed may be gone from the next read.
  const [failure, setFailure] = useState<string>();

  const ask = useSiteAsk(core);
  const grant = async () => {
    if (request.action === SECRET_USE) {
      if (ask.asked) await ask.confirm();
      else {
        const kept = (await core.secrets()).find(
          (one) => one.id === request.resource,
        );
        if (await ask.check(kept?.sites ?? [])) return false;
      }
    }
    await core.approveGrantRequest(request.id);
    return true;
  };

  const answer = (what: Word, call: () => Promise<boolean>) => {
    setBusy(true);
    setFailure(undefined);
    call()
      .then((answered) => answered && done())
      .catch((error) => setFailure(t(what, { reason: message(error, t) })))
      .finally(() => setBusy(false));
  };

  return (
    <div className="flex flex-col items-start gap-4">
      <h1 className="screen-title wrap-anywhere">{title}</h1>
      {ask.asked && <SiteAsk asked={ask.asked} />}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        <Button
          disabled={busy}
          onClick={() => answer("waiting.grantFailed", grant)}
        >
          {t(ask.asked ? "address.confirmGrant" : "waiting.grant")}
        </Button>
        <Button
          variant="outline"
          disabled={busy}
          onClick={() =>
            answer("waiting.refuseFailed", async () => {
              await core.refuseGrantRequest(request.id);
              return true;
            })
          }
        >
          {t("waiting.refuse")}
        </Button>
      </div>
    </div>
  );
}
