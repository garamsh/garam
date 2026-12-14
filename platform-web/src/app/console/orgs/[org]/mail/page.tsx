import type { Metadata } from "next";

import { LocalTime } from "@/components/local-time";
import { lookupMyOrgMail, slugFromGrn } from "@/features/orgs";
import { readLocale } from "@/lib/locale-server";
import { translator } from "@/lib/messages";
import { Banner } from "@garam/design/components/banner";

import { ListPage } from "../../../_components/templates/list-page";

/** Head metadata for the mail route, in the request's language. */
export async function generateMetadata(): Promise<Metadata> {
  return { title: translator(await readLocale())("orgMail.pageTitle") };
}

type Params = { params: Promise<{ org: string }> };

/**
 * The mail an administrator sent to every member of the organization
 * (ADR-0282), newest first. Any member reads their own; it asks for no
 * permission and takes no reply. A list garam did not answer is said,
 * never shown as empty.
 */
export default async function OrgMailPage({ params }: Params) {
  const { org } = await params;
  const locale = await readLocale();
  const t = translator(locale);
  const read = await lookupMyOrgMail();

  if (read.status !== "ok") {
    return (
      <ListPage title={t("orgMail.title")}>
        <Banner
          tone={read.status === "unreachable" ? "warn" : "info"}
          title={t(
            read.status === "unreachable"
              ? "orgMail.unreachable"
              : "orgMail.readRefused",
          )}
        />
      </ListPage>
    );
  }

  const mail = read.data.filter((one) => slugFromGrn(one.org) === org);
  return (
    <ListPage
      title={t("orgMail.title")}
      description={t("orgMail.description")}
      count={mail.length}
    >
      {mail.length === 0 ? (
        <p role="note" className="text-muted-foreground">
          {t("orgMail.none")}
        </p>
      ) : (
        <ul aria-label={t("orgMail.title")} className="flex flex-col gap-4">
          {mail.map((one) => (
            <li key={one.id}>
              <article className="flex flex-col gap-2 rounded-xl border p-4">
                <header className="flex flex-col gap-1">
                  <h2 className="text-lg font-semibold break-words">
                    {one.subject}
                  </h2>
                  <p className="text-sm text-muted-foreground">
                    {t("orgMail.from", { sender: one.senderName })} ·{" "}
                    <LocalTime value={one.sentAt} locale={locale} />
                  </p>
                </header>
                <p className="whitespace-pre-wrap break-words">{one.body}</p>
              </article>
            </li>
          ))}
        </ul>
      )}
    </ListPage>
  );
}
