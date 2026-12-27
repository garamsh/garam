import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import type { HubCore, SiteAddress } from "../core/hub";
import { useT } from "../i18n";
import { message } from "../lib/message";

type Translate = ReturnType<typeof useT>;

// Whether a site's address asks something the owner answers here, which
// the Inbox lists and counts.
export const waits = (one: SiteAddress) => one.found.length > 0 || one.taken;

// Whether the secrets' screen says something of it: also why nothing is
// sent, which no answer changes.
export const says = (one: SiteAddress) => waits(one) || one.barred.length > 0;

export const addressTitle = (one: SiteAddress, t: Translate) =>
  one.found.length > 0
    ? t(one.confirmed.length > 0 ? "address.changed" : "address.new", {
        host: one.host,
      })
    : one.barred.length > 0
      ? t("address.barred", { host: one.host })
      : t("address.taken", { host: one.host });

// The host a site names, without its port.
const hostOf = (site: string) => site.replace(/:\d+$/, "").toLowerCase();

// Whether one is the name of one of sites, or under one of them.
export const isOf = (one: SiteAddress, sites: readonly string[]) =>
  sites.map(hostOf).some((host) =>
    host.startsWith("*.")
      ? one.host.endsWith(host.slice(1))
      : // An IPv6 address is in brackets where it is a site.
        host.replace(/^\[|\]$/g, "") === one.host,
  );

function Addresses({ one }: { one: SiteAddress }) {
  const t = useT();
  const now = one.found.length > 0 ? one.found : one.barred;
  const rows = [
    [t("address.confirmed"), one.confirmed],
    [t("address.now"), now],
  ] as const;
  return (
    <dl className="grid w-fit grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-sm">
      {rows
        .filter(([, addresses]) => addresses.length > 0)
        .map(([label, addresses]) => (
          <div key={label} className="contents">
            <dt className="text-muted-foreground">{label}</dt>
            <dd className="font-mono break-all">{addresses.join(", ")}</dd>
          </div>
        ))}
    </dl>
  );
}

// What became of a site's address, and the owner's answer to it. done is
// told once they answered.
export function SiteAddressNotice({
  core,
  one,
  head: Head = "h4",
  done,
}: {
  core: Pick<HubCore, "confirmSite" | "siteTold">;
  one: SiteAddress;
  // The Inbox reads one as a screen of its own.
  head?: "h1" | "h4";
  done: () => void;
}) {
  const t = useT();
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  const answer = (call: () => Promise<void>) => {
    setBusy(true);
    setFailure(undefined);
    call()
      .then(done, (error) =>
        setFailure(t("address.failed", { reason: message(error) })),
      )
      .finally(() => setBusy(false));
  };
  const found = one.found.length > 0;
  const barred = !found && one.barred.length > 0;
  return (
    <div className="flex flex-col items-start gap-2">
      <Head
        className={
          Head === "h1"
            ? "screen-title wrap-anywhere"
            : "text-sm font-medium wrap-anywhere"
        }
      >
        {addressTitle(one, t)}
      </Head>
      <Addresses one={one} />
      <p className="text-sm text-muted-foreground">
        {t(
          found
            ? "address.foundAbout"
            : barred
              ? "address.barredAbout"
              : "address.takenAbout",
        )}
      </p>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      {waits(one) && (
        <Button
          size="sm"
          disabled={busy}
          onClick={() =>
            answer(() =>
              found
                ? core.confirmSite(one.host, one.found)
                : core.siteTold(one.host),
            )
          }
        >
          {t(found ? "address.confirm" : "address.ok")}
        </Button>
      )}
    </div>
  );
}

// Asks the owner to confirm the addresses inside a network of the sites
// a value is about to go to. check answers whether there is any to
// confirm, which `asked` then holds, and confirm keeps what they read.
export function useSiteAsk(core: Pick<HubCore, "checkSites" | "confirmSite">) {
  const [asked, setAsked] = useState<SiteAddress[]>();
  return {
    asked,
    clear: () => setAsked(undefined),
    // A look-up that failed asks nothing: the hub sends to no address that
    // was not confirmed, and asks in the Inbox.
    check: async (sites: string[]) => {
      const names = await core.checkSites(sites).catch(() => []);
      setAsked(names.length > 0 ? names : undefined);
      return names.length > 0;
    },
    confirm: async () => {
      for (const one of asked ?? [])
        if (one.found.length > 0) await core.confirmSite(one.host, one.found);
    },
  };
}

export function SiteAsk({ asked }: { asked: SiteAddress[] }) {
  const t = useT();
  return (
    <div
      role="group"
      aria-label={t("address.ask")}
      className="flex flex-col gap-3 rounded-lg border px-3 py-2"
    >
      <p className="text-sm">{t("address.ask")}</p>
      {asked.map((one) => (
        <div key={one.host} className="flex flex-col gap-1">
          <p className="font-mono text-sm break-all">{one.host}</p>
          <Addresses one={one} />
          {one.found.length === 0 && (
            <p className="text-xs text-danger">{t("address.barredAbout")}</p>
          )}
        </div>
      ))}
    </div>
  );
}
