import { useMemo, useState } from "react";

import { DocumentView } from "./Documents";
import { FolderPane } from "./FolderPane";
import { HubAvatar } from "./HubAvatar";
import { type DocumentLink, hubDocumentLink } from "./documentSync";
import { type DocumentSummary, type HubCore } from "./hub";
import { useFormat, useT } from "./i18n";
import { InColumn } from "./ListColumn";
import type { Word } from "./messages.en";
import { nameOf } from "./names";
import { tagNames, useTags } from "./organizationTags";
import { usePolled } from "./usePolled";

const FORMAT_WORDS: Partial<Record<DocumentSummary["format"], Word>> = {
  md: "docs.format.md",
  html: "docs.format.html",
  txt: "docs.format.txt",
  canvas: "docs.format.canvas",
};

// An organization's documents: the ones its registered bots made, in a
// table, with the folders that hold them in the column (ADR-0270). The
// owner's own documents are of no organization, and the ones of the
// organization's people wait for the platform's documents (#2503), so
// neither shows here.
export function OrgDocuments({
  core,
  organization,
  name,
  opened,
  link = hubDocumentLink,
}: {
  core: HubCore;
  organization: string;
  name: string;
  // A document to show, a new object each time it is asked for.
  opened?: { id: string };
  link?: DocumentLink;
}) {
  const t = useT();
  const format = useFormat();
  const participants = usePolled(core.participants);
  const names = nameOf(participants.data);
  const documents = usePolled(core.documents);
  const folders = usePolled(core.documentFolders);
  const editing = usePolled(core.documentsEditing);
  const tags = useTags(core.documentOrganizations);
  const [folder, setFolder] = useState<string>();
  const [document, setDocument] = useState<string>();
  const [last, setLast] = useState(opened);
  // A document asked for opens, once per ask.
  if (opened !== last) {
    setLast(opened);
    if (opened) setDocument(opened.id);
  }

  const mine = useMemo(() => {
    const one = new Map([[organization, name]]);
    return (documents.data ?? []).filter(
      (doc) => tagNames(tags, doc.id, one).length > 0,
    );
  }, [documents.data, tags, organization, name]);
  const list = folders.data?.folders ?? [];
  // The folders holding any, with how many.
  const counts = useMemo(() => {
    const counted = new Map<string, number>();
    for (const doc of mine) {
      counted.set(doc.folder, (counted.get(doc.folder) ?? 0) + 1);
    }
    return counted;
  }, [mine]);
  const shown =
    folder === undefined ? mine : mine.filter((d) => d.folder === folder);
  const editors = useMemo(
    () =>
      new Map((editing.data ?? []).map((one) => [one.document, one.editors])),
    [editing.data],
  );
  const failure = documents.failure ?? folders.failure ?? editing.failure;
  const word = (id: string) => list.find((f) => f.id === id)?.name ?? id;

  if (document) {
    return (
      <div className="min-h-0 flex-1 overflow-y-auto px-9 py-8">
        <DocumentView
          key={document}
          core={core}
          link={link}
          id={document}
          names={names}
          organizations={[name]}
          folders={list}
          back={() => {
            documents.refresh();
            setDocument(undefined);
          }}
          share={(id) => {
            setDocument(undefined);
            setFolder(id);
          }}
        />
      </div>
    );
  }
  return (
    <>
      <InColumn>
        <ul aria-label={t("orgdocs.folders")} className="flex flex-col">
          {[
            { id: undefined, label: t("orgdocs.all"), count: mine.length },
            ...[...counts].map(([id, count]) => ({
              id,
              label: id ? word(id) : t("orgdocs.top"),
              count,
            })),
          ].map((one) => (
            <li key={one.id ?? "all"}>
              <button
                type="button"
                aria-current={folder === one.id || undefined}
                onClick={() => setFolder(one.id)}
                className="flex h-9 w-full items-center gap-2 rounded-lg px-2 text-left text-sm hover:bg-muted/60 aria-[current]:bg-muted aria-[current]:font-semibold"
              >
                <span className="min-w-0 flex-1 truncate">{one.label}</span>
                <span className="text-xs text-muted-foreground">
                  {one.count}
                </span>
              </button>
            </li>
          ))}
        </ul>
      </InColumn>
      <div className="flex min-h-0 flex-1 flex-col gap-6 overflow-y-auto px-9 py-8">
        <h1 className="text-2xl font-bold tracking-tight">
          {t("orgdocs.title", { organization: name })}
        </h1>
        {failure && (
          <p role="alert" className="text-xs text-danger">
            {t("docs.readFailed", { reason: failure })}
          </p>
        )}
        {shown.length === 0 ? (
          <p className="text-sm text-muted-foreground">{t("orgdocs.none")}</p>
        ) : (
          <table className="w-full text-left text-sm">
            <thead className="text-xs text-muted-foreground">
              <tr>
                <th className="py-2 font-medium">{t("orgdocs.name")}</th>
                <th className="py-2 font-medium">{t("orgdocs.owner")}</th>
                <th className="py-2 font-medium">{t("orgdocs.editing")}</th>
                <th className="py-2 font-medium">{t("orgdocs.changed")}</th>
              </tr>
            </thead>
            <tbody>
              {[...shown]
                .sort((a, b) => b.changedAt.localeCompare(a.changedAt))
                .map((doc) => (
                  <tr key={doc.id} className="border-t">
                    <td className="py-2">
                      <button
                        type="button"
                        onClick={() => setDocument(doc.id)}
                        className="flex items-center gap-2 text-left font-semibold hover:underline"
                      >
                        {doc.title}
                        {FORMAT_WORDS[doc.format] && (
                          <span className="rounded-full bg-muted px-2 text-xs font-normal text-muted-foreground">
                            {t(FORMAT_WORDS[doc.format] as Word)}
                          </span>
                        )}
                      </button>
                    </td>
                    <td className="py-2">{names(doc.author)}</td>
                    <td className="py-2">
                      <span className="flex -space-x-2">
                        {(editors.get(doc.id) ?? []).map((one) => (
                          <span
                            key={one.participant}
                            title={names(one.participant)}
                            className="rounded-full border-2 border-background"
                          >
                            <HubAvatar id={one.participant} size={24} />
                          </span>
                        ))}
                      </span>
                    </td>
                    <td className="py-2 text-muted-foreground">
                      {format.dateTime(doc.changedAt)}
                    </td>
                  </tr>
                ))}
            </tbody>
          </table>
        )}
        {folder !== undefined && (
          <FolderPane
            key={folder}
            core={core}
            folder={list.find((f) => f.id === folder)}
            rules={
              (folder
                ? list.find((f) => f.id === folder)?.rules
                : folders.data?.top) ?? []
            }
            participants={participants.data ?? []}
            changed={folders.refresh}
            removed={() => {
              folders.refresh();
              setFolder(undefined);
            }}
          />
        )}
      </div>
    </>
  );
}
