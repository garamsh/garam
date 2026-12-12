import { FileText } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { LocalTime } from "@/components/local-time";
import { lookupDocumentFolders, lookupDocuments } from "@/features/orgs";
import { readLocale } from "@/lib/locale-server";
import { translator } from "@/lib/messages";
import { checkPermissions } from "@/lib/permission-check";

import { ApiUnreachable } from "../../../_components/api-unreachable";
import { EmptyState } from "../../../_components/empty-state";
import { orgHref } from "../../../_components/navigation";
import { PageHeader } from "../../../_components/page-header";
import { RefusedRead } from "../../../_components/refused-read";
import { NewDocument } from "./_components/new-document";
import { NewFolder } from "./_components/new-folder";
import { lookupNames } from "./_components/names";

/** Head metadata for the documents route, in the request's language. */
export async function generateMetadata(): Promise<Metadata> {
  return { title: translator(await readLocale())("documents.pageTitle") };
}

type Params = {
  params: Promise<{ org: string }>;
  searchParams: Promise<{ folder?: string; before?: string }>;
};

const ROW =
  "flex h-9 items-center justify-between gap-3 rounded-lg px-3 text-sm outline-none hover:bg-accent focus-visible:ring-3 focus-visible:ring-ring/50 aria-[current=page]:bg-accent aria-[current=page]:font-medium aria-[current=page]:text-accent-foreground";

/** The folder filter a query names: `top` is the documents in none. */
const TOP = "top";

/**
 * The organization's documents (ADR-0277, mockup 8 ODocs): its folders
 * with how many documents each holds, and the documents of the one
 * open, the latest change first. A read the server refused or never
 * answered is said, never shown as an empty list.
 */
export default async function DocumentsPage({ params, searchParams }: Params) {
  const [{ org }, query] = await Promise.all([params, searchParams]);
  const locale = await readLocale();
  const t = translator(locale);

  const [folders, documents, nameOf, permissions] = await Promise.all([
    lookupDocumentFolders(org),
    lookupDocuments(org, { folder: query.folder, before: query.before }),
    lookupNames(org),
    checkPermissions(org, { write: { action: "iam:document.write" } }),
  ]);

  if (folders.status === "unreachable" || documents.status === "unreachable") {
    return (
      <div className="flex flex-col gap-6">
        <PageHeader title={t("documents.title")} />
        <ApiUnreachable subject={t("documents.subject")} />
      </div>
    );
  }
  if (folders.status === "forbidden" || documents.status === "forbidden") {
    return (
      <div className="flex flex-col gap-6">
        <PageHeader title={t("documents.title")} />
        <RefusedRead subject={t("documents.subject")} />
      </div>
    );
  }

  const mayWrite = permissions.get("write") !== "denied";
  const open = query.folder;
  const all = folders.data.folders.reduce(
    (sum, f) => sum + f.documents,
    folders.data.top,
  );
  const href = (folder?: string, before?: string) => {
    const search = new URLSearchParams({
      ...(folder ? { folder } : {}),
      ...(before ? { before } : {}),
    }).toString();
    return search
      ? `${orgHref(org, "documents")}?${search}`
      : orgHref(org, "documents");
  };
  const folderRow = (id: string | undefined, name: string, count: number) => (
    <li key={id ?? "all"}>
      <Link
        href={href(id)}
        aria-current={open === id ? "page" : undefined}
        className={ROW}
      >
        <span className="truncate">{name}</span>
        <span className="text-muted-foreground tabular-nums">{count}</span>
      </Link>
    </li>
  );

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title={t("documents.title")}
        count={documents.data.documents.length}
      >
        {mayWrite && (
          <>
            <NewFolder org={org} locale={locale} />
            <NewDocument
              org={org}
              folders={folders.data.folders.map(({ id, name }) => ({
                id,
                name,
              }))}
              folder={open ?? ""}
              locale={locale}
            />
          </>
        )}
      </PageHeader>

      <div className="grid gap-6 md:grid-cols-[14rem_1fr]">
        <nav aria-label={t("documents.folders")}>
          <ul className="flex flex-col gap-1">
            {folderRow(undefined, t("documents.all"), all)}
            {folderRow(TOP, t("documents.top"), folders.data.top)}
            {folders.data.folders.map((f) =>
              folderRow(f.id, f.name, f.documents),
            )}
          </ul>
        </nav>

        <section className="flex min-w-0 flex-col gap-4">
          {documents.data.documents.length === 0 ? (
            <EmptyState icon={FileText} title={t("documents.empty")} />
          ) : (
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b text-left text-muted-foreground">
                  <th className="py-2 pr-4 font-medium">
                    {t("documents.name")}
                  </th>
                  <th className="py-2 pr-4 font-medium">
                    {t("documents.author")}
                  </th>
                  <th className="py-2 font-medium">{t("documents.changed")}</th>
                </tr>
              </thead>
              <tbody>
                {documents.data.documents.map((d) => (
                  <tr key={d.id} className="border-b">
                    <td className="py-2 pr-4">
                      <Link
                        href={`${orgHref(org, "documents")}/${encodeURIComponent(d.id)}`}
                        className="font-medium underline-offset-4 hover:underline"
                      >
                        {d.title}
                      </Link>
                      <span className="ml-2 rounded border px-1.5 py-0.5 text-xs text-muted-foreground">
                        {t(`documents.format.${d.format}`)}
                      </span>
                    </td>
                    <td className="py-2 pr-4">{nameOf(d.author)}</td>
                    <td className="py-2">
                      <LocalTime value={d.changedAt} locale={locale} />
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
          {(documents.data.next || query.before) && (
            <p className="flex gap-4 text-sm">
              {documents.data.next && (
                <Link
                  href={href(open, documents.data.next)}
                  className="underline"
                >
                  {t("documents.older")}
                </Link>
              )}
              {query.before && (
                <Link href={href(open)} className="underline">
                  {t("documents.latest")}
                </Link>
              )}
            </p>
          )}
        </section>
      </div>
    </div>
  );
}
