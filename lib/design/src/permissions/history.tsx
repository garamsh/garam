import { useState } from "react";

import { Rows } from "../components/rows-loading";
import { Button } from "../ui/button";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "../ui/dialog";
import { intlLocale } from "../lib/locale";
import { changeNote } from "./change-note";
import { Compared } from "./compared";
import { type PermissionsEnv, useEnv } from "./env";
import type { RuleChange, RuleDetail, RuleHistory, RuleVersion } from "./port";
import { stamp } from "./stamp";

// The Korean object particle after a number as it is read.
const particle = (version: number) =>
  [2, 4, 5, 9].includes(version % 10) ? "를" : "을";

function sentence(t: PermissionsEnv["t"], did: RuleChange["did"]): string {
  switch (did.kind) {
    case "versionAdded":
    case "used":
      return t(`rules.view.history.${did.kind}`, {
        version: String(did.version),
        eul: particle(did.version),
      });
    case "renamed":
      return did.from && did.to
        ? t("rules.view.history.renamedFrom", { from: did.from, to: did.to })
        : t("rules.view.history.renamed");
    default:
      return t(`rules.view.history.${did.kind}`);
  }
}

// What a change can be compared by: the version it made and the one that
// stood before it.
function sides(
  did: RuleChange["did"],
  versions: RuleVersion[],
): { version: RuleVersion; base: RuleVersion } | undefined {
  const of = (n?: number) => versions.find((one) => one.version === n);
  if (did.kind !== "versionAdded" && did.kind !== "used") return undefined;
  const version = of(did.version);
  const base = of(did.kind === "used" ? did.from : did.version - 1);
  return version && base && version !== base ? { version, base } : undefined;
}

// What was done to the rule, newest first.
export function History({
  detail,
  first,
  failure,
  older,
}: {
  detail: RuleDetail;
  first?: RuleHistory;
  failure?: unknown;
  older: (page: string) => Promise<RuleHistory | null>;
}) {
  const env = useEnv();
  const { t, why } = env;
  const [more, setMore] = useState<{
    after?: RuleHistory;
    items: RuleChange[];
    next?: string;
  }>({ items: [] });
  const [failed, setFailed] = useState<string>();
  const [pending, setPending] = useState(false);
  const [open, setOpen] = useState<ReturnType<typeof sides>>();

  if (!first) {
    return failure === undefined ? (
      <Rows label={t("rules.view.tab.history")} />
    ) : (
      <p role="alert" className="text-sm text-danger">
        {t("rules.failed", { reason: why(failure) })}
      </p>
    );
  }
  // Older pages follow the first page they were read after, and no other.
  const followed = more.after === first;
  const items = followed ? [...first.items, ...more.items] : first.items;
  const next = followed ? more.next : first.next;
  const read = async (page: string) => {
    setPending(true);
    setFailed(undefined);
    try {
      const found = await older(page);
      if (found) {
        setMore((was) => ({
          after: first,
          items: [...(was.after === first ? was.items : []), ...found.items],
          next: found.next,
        }));
      }
    } catch (error) {
      setFailed(why(error));
    }
    setPending(false);
  };
  const now = new Date();
  const locale = intlLocale(env.locale);
  return (
    <div className="flex flex-col items-start gap-3">
      {items.length === 0 ? (
        <p className="text-muted-foreground">{t("rules.view.history.none")}</p>
      ) : (
        <table className="w-full border-y text-sm">
          <thead className="bg-muted/40 text-muted-foreground">
            <tr className="h-10 border-b">
              <th className="w-44 px-3 text-left font-normal max-md:w-auto">
                {t("rules.view.history.time")}
              </th>
              <th className="w-44 px-3 text-left font-normal max-md:hidden">
                {t("rules.view.history.person")}
              </th>
              <th className="px-3 text-left font-normal">
                {t("rules.view.history.what")}
              </th>
              <th className="w-24" />
            </tr>
          </thead>
          <tbody>
            {items.map((one) => {
              const compared = sides(one.did, detail.versions);
              const said = sentence(t, one.did);
              const note =
                one.did.kind === "versionAdded" && compared
                  ? changeNote(
                      env,
                      detail.names,
                      compared.version,
                      compared.base,
                    )
                  : "";
              return (
                <tr key={one.id} className="h-10 border-b last:border-b-0">
                  <td className="px-3 text-muted-foreground">
                    {stamp(one.at, now, locale)}
                  </td>
                  <td className="px-3 max-md:hidden">{one.by}</td>
                  <td className="px-3 py-2 wrap-anywhere">
                    {note ? `${said}. ${note}` : said}
                    <span className="block text-muted-foreground md:hidden">
                      {one.by}
                    </span>
                  </td>
                  <td className="px-3">
                    {compared && (
                      <Button
                        variant="link"
                        aria-label={`${t("rules.view.compare")} v${compared.version.version}`}
                        onClick={() => setOpen(compared)}
                      >
                        {t("rules.view.compare")}
                      </Button>
                    )}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      )}
      {failed && (
        <p role="alert" className="text-sm text-danger">
          {t("rules.failed", { reason: failed })}
        </p>
      )}
      {next && (
        <Button
          variant="outline"
          size="lg"
          disabled={pending}
          onClick={() => read(next)}
        >
          {t("rules.view.history.older")}
        </Button>
      )}
      <Dialog open={!!open} onOpenChange={(on) => !on && setOpen(undefined)}>
        <DialogContent className="sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>v{open?.version.version}</DialogTitle>
          </DialogHeader>
          {open && <Compared version={open.version} base={open.base} />}
        </DialogContent>
      </Dialog>
    </div>
  );
}
