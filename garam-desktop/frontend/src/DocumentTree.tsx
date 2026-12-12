import { FileText, Folder, FolderOpen } from "lucide-react";

import type { DocumentFolder, DocumentSummary } from "./hub";
import { useT } from "./i18n";

// What the tree has selected: a document, or a folder, "" being the
// top.
export type Selected =
  { at: "document"; id: string } | { at: "folder"; id: string };

const byName = (a: string, b: string) => a.localeCompare(b);

// The folders and documents as a tree, a folder's own first. A folder
// opens and closes where it is clicked, and is selected with it.
export function DocumentTree({
  folders,
  documents,
  closed,
  query,
  selected,
  select,
  toggle,
  scopes,
  editing,
}: {
  folders: DocumentFolder[];
  documents: DocumentSummary[];
  // The folders closed; all the others show what is inside.
  closed: ReadonlySet<string>;
  // What the documents are searched for; the tree shows the ones whose
  // title has it, with no folders.
  query: string;
  selected?: Selected;
  select: (what: Selected) => void;
  toggle: (folder: string) => void;
  // The word each folder shows for who it is shared with, by folder id.
  scopes?: ReadonlyMap<string, string>;
  // The ids of the documents being edited now.
  editing?: ReadonlySet<string>;
}) {
  const t = useT();
  const level = (parent: string, depth: number): React.ReactNode => [
    ...folders
      .filter((f) => f.parent === parent)
      .sort((a, b) => byName(a.name, b.name))
      .map((f) => {
        const open = !closed.has(f.id);
        return (
          <li key={`f${f.id}`}>
            <Row
              depth={depth}
              active={selected?.at === "folder" && selected.id === f.id}
              label={f.name}
              trail={scopes?.get(f.id)}
              expanded={open}
              onClick={() => {
                toggle(f.id);
                select({ at: "folder", id: f.id });
              }}
              icon={
                open ? (
                  <FolderOpen className="size-4" aria-hidden />
                ) : (
                  <Folder className="size-4" aria-hidden />
                )
              }
            />
            {open && <ul>{level(f.id, depth + 1)}</ul>}
          </li>
        );
      }),
    ...documents
      .filter((d) => d.folder === parent)
      .sort((a, b) => byName(a.title, b.title))
      .map((d) => (
        <li key={`d${d.id}`}>
          <Row
            depth={depth}
            active={selected?.at === "document" && selected.id === d.id}
            label={d.title}
            live={editing?.has(d.id)}
            onClick={() => select({ at: "document", id: d.id })}
            icon={<FileText className="size-4" aria-hidden />}
          />
        </li>
      )),
  ];

  const search = query.trim().toLowerCase();
  const found = documents
    .filter((d) => d.title.toLowerCase().includes(search))
    .sort((a, b) => byName(a.title, b.title));
  return (
    <nav aria-label={t("docs.title")} className="flex flex-col gap-0.5">
      {search ? (
        <>
          <ul>
            {found.map((d) => (
              <li key={`d${d.id}`}>
                <Row
                  depth={0}
                  active={selected?.at === "document" && selected.id === d.id}
                  label={d.title}
                  live={editing?.has(d.id)}
                  onClick={() => select({ at: "document", id: d.id })}
                  icon={<FileText className="size-4" aria-hidden />}
                />
              </li>
            ))}
          </ul>
          {found.length === 0 && (
            <p className="px-2 py-1.5 text-sm text-muted-foreground">
              {t("docs.noMatch")}
            </p>
          )}
        </>
      ) : (
        <ul>{level("", 0)}</ul>
      )}
    </nav>
  );
}

function Row({
  depth,
  active,
  label,
  expanded,
  trail,
  live,
  icon,
  onClick,
}: {
  depth: number;
  active: boolean;
  label: string;
  expanded?: boolean;
  // A word at the end of the row: who a folder is shared with.
  trail?: string;
  // Whether somebody is editing the document now.
  live?: boolean;
  icon: React.ReactNode;
  onClick: () => void;
}) {
  const t = useT();
  return (
    <button
      type="button"
      aria-current={active || undefined}
      aria-expanded={expanded}
      onClick={onClick}
      style={{ paddingLeft: 8 + depth * 14 }}
      className={`flex h-9 w-full items-center gap-2 rounded-lg pr-2 text-left text-sm ${
        active ? "bg-muted font-semibold" : "hover:bg-muted/60"
      }`}
    >
      {icon}
      <span className="min-w-0 flex-1 truncate">{label}</span>
      {trail && (
        <span className="max-w-24 shrink-0 truncate text-xs text-muted-foreground">
          {trail}
        </span>
      )}
      {live && (
        <span
          role="img"
          aria-label={t("docs.editingNow")}
          className="size-2 shrink-0 rounded-full bg-ok"
        />
      )}
    </button>
  );
}
