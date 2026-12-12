import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import { EllipsisIcon, SearchIcon } from "lucide-react";
import { useCallback, useEffect, useMemo, useState } from "react";

import { useFormat } from "./i18n";
import { CopyWriter, LiveEditor, SuggestEditor } from "./DocumentEditor";
import { CanvasRead } from "./CanvasUnreadable";
import { emptyCanvas, encodeCanvas } from "./canvasDocument";
import { canvasImagesOf } from "./canvasImages";
import { DocumentFrame } from "./DocumentFrame";
import { Copies, History, Suggestions } from "./DocumentPanels";
import { type DocumentLink, hubDocumentLink } from "./documentSync";
import { DocumentTree, type Selected } from "./DocumentTree";
import { FolderPane, LEVEL_WORDS } from "./FolderPane";
import {
  type DocumentDraft,
  type DocumentFolder,
  DocumentFormat,
  DocumentLevel,
  type DocumentSummary,
  type HubCore,
  type HubDocument,
  ReviewState,
  type Suggestion,
} from "./hub";
import { HubAvatar } from "./HubAvatar";
import { InColumn } from "./ListColumn";
import { message } from "./message";
import { type Names, nameOf } from "./names";
import { StarButton } from "./StarButton";
import { useT } from "./i18n";
import type { Word } from "./messages.en";
import { usePolled } from "./usePolled";
import { folderScopes } from "./folderScope";
import {
  NO_ORGANIZATIONS,
  OrganizationChips,
  tagNames,
  useTags,
  type OrganizationNames,
} from "./organizationTags";

// The formats, in the words the form shows them in. Go's zero value,
// which the core never answers, has none.
const FORMATS: Partial<Record<DocumentFormat, Word>> = {
  md: "docs.format.md",
  html: "docs.format.html",
  txt: "docs.format.txt",
  canvas: "docs.format.canvas",
};

// What the screen shows beside the tree: what the tree has selected, or
// a document being written, the id where it changes one and the folder
// where it is new.
type Showing = Selected | { at: "writing"; id?: string; folder: string };

// What the column's + asked for: a document or a folder, a new object
// each click.
export interface DocumentsAsk {
  what: "document" | "folder";
}

// The hub's documents, which the owner, like any bot, reads and writes:
// the tree in the column and what it has selected in the screen.
export function Documents({
  core,
  opened,
  ask,
  link = hubDocumentLink,
  organizations = NO_ORGANIZATIONS,
}: {
  core: HubCore;
  // The organizations this PC joined, for the organization a document is
  // of.
  organizations?: OrganizationNames;
  // A document to show, a new object each time it is asked for.
  opened?: { id: string };
  ask?: DocumentsAsk;
  // How a document is edited live.
  link?: DocumentLink;
}) {
  const t = useT();
  const participants = usePolled(core.participants);
  const names = nameOf(participants.data);
  const documents = usePolled(core.documents);
  const folders = usePolled(core.documentFolders);
  const editing = usePolled(core.documentsEditing);
  const tags = useTags(core.documentOrganizations);
  const [showing, setShowing] = useState<Showing>({ at: "folder", id: "" });
  const [closed, setClosed] = useState<ReadonlySet<string>>(new Set());
  const [naming, setNaming] = useState(false);
  const [query, setQuery] = useState("");
  useEffect(() => {
    if (opened) setShowing({ at: "document", id: opened.id });
  }, [opened]);

  const list = folders.data?.folders ?? [];
  const toggle = (id: string) =>
    setClosed((now) => {
      const next = new Set(now);
      if (!next.delete(id)) next.add(id);
      return next;
    });
  // The folder new things go into: the one selected, or the one the
  // document selected is in.
  const here =
    showing.at === "folder"
      ? showing.id
      : showing.at === "document"
        ? (documents.data?.find((one) => one.id === showing.id)?.folder ?? "")
        : showing.folder;
  useEffect(() => {
    if (!ask) return;
    if (ask.what === "folder") setNaming(true);
    else setShowing({ at: "writing", folder: here });
    // Only a new ask does it.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [ask]);
  const failure = documents.failure ?? folders.failure;
  const live = useMemo(
    () => new Set((editing.data ?? []).map((one) => one.document)),
    [editing.data],
  );
  const scopes = useMemo(() => {
    const words = new Map<string, string>();
    for (const [folder, who] of folderScopes(list, folders.data?.top ?? [])) {
      words.set(
        folder,
        who.length === 0
          ? t("docs.scope.you")
          : who.length === 1
            ? names(who[0])
            : t("docs.scope.many", { count: who.length }),
      );
    }
    return words;
    // names is rebuilt each render from the polled participants.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [list, folders.data?.top, participants.data, t]);

  return (
    <>
      <InColumn>
        <div className="flex flex-col gap-2">
          <div className="relative">
            <SearchIcon
              aria-hidden
              className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground"
            />
            <Input
              type="search"
              aria-label={t("docs.search")}
              placeholder={t("docs.search")}
              className="pl-8"
              value={query}
              onChange={(event) => setQuery(event.target.value)}
            />
          </div>
          {naming && (
            <FolderForm
              core={core}
              parent={here}
              done={(made) => {
                setNaming(false);
                if (made) {
                  folders.refresh();
                  setShowing({ at: "folder", id: made.id });
                }
              }}
            />
          )}
          {failure && (
            <p role="alert" className="text-xs text-danger">
              {t("docs.readFailed", { reason: failure })}
            </p>
          )}
          <DocumentTree
            folders={list}
            documents={documents.data ?? []}
            closed={closed}
            query={query}
            selected={showing.at === "writing" ? undefined : showing}
            select={setShowing}
            toggle={toggle}
            scopes={scopes}
            editing={live}
          />
        </div>
      </InColumn>
      <div className="min-h-0 flex-1 overflow-y-auto px-9 py-8">
        {showing.at === "document" ? (
          <DocumentView
            key={showing.id}
            core={core}
            link={link}
            id={showing.id}
            names={names}
            organizations={tagNames(tags, showing.id, organizations)}
            folders={list}
            back={() => {
              documents.refresh();
              setShowing({ at: "folder", id: "" });
            }}
            edit={() =>
              setShowing({ at: "writing", id: showing.id, folder: "" })
            }
            share={(folder) => setShowing({ at: "folder", id: folder })}
          />
        ) : showing.at === "writing" ? (
          <DocumentForm
            core={core}
            id={showing.id}
            folder={showing.folder}
            folders={list}
            done={(id) => {
              documents.refresh();
              setShowing(
                id
                  ? { at: "document", id }
                  : { at: "folder", id: showing.folder },
              );
            }}
          />
        ) : (
          <FolderPane
            key={showing.id}
            core={core}
            folder={list.find((f) => f.id === showing.id)}
            rules={
              (showing.id
                ? list.find((f) => f.id === showing.id)?.rules
                : folders.data?.top) ?? []
            }
            participants={participants.data ?? []}
            changed={folders.refresh}
            removed={() => {
              folders.refresh();
              setShowing({ at: "folder", id: "" });
            }}
          />
        )}
      </div>
    </>
  );
}

// A folder's name, asked where the tree is.
function FolderForm({
  core,
  parent,
  done,
}: {
  core: HubCore;
  parent: string;
  done: (made?: DocumentFolder) => void;
}) {
  const t = useT();
  const [name, setName] = useState("");
  const [failure, setFailure] = useState<string>();
  const make = (event: React.FormEvent) => {
    event.preventDefault();
    if (!name.trim()) return;
    core
      .createDocumentFolder(name.trim(), parent)
      .then(done, (error) =>
        setFailure(t("docs.makeFolderFailed", { reason: message(error) })),
      );
  };
  return (
    <form onSubmit={make} className="flex flex-col gap-2">
      <Input
        aria-label={t("docs.folderName")}
        autoFocus
        value={name}
        onChange={(event) => setName(event.target.value)}
      />
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      <div className="flex justify-end gap-2">
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={() => done()}
        >
          {t("docs.cancel")}
        </Button>
        <Button type="submit" size="sm" disabled={!name.trim()}>
          {t("docs.make")}
        </Button>
      </div>
    </form>
  );
}

// Who wrote a document and when it last changed.
function About({
  document,
  names,
}: {
  document: DocumentSummary;
  names: Names;
}) {
  const format = useFormat();
  const t = useT();
  return (
    <span className="flex flex-wrap gap-x-2 text-xs text-muted-foreground">
      <span>{t("docs.by", { name: names(document.author) })}</span>
      {document.editor !== document.author && (
        <span>· {t("docs.changedBy", { name: names(document.editor) })}</span>
      )}
      <time dateTime={document.changedAt}>
        · {format.dateTime(document.changedAt)}
      </time>
    </span>
  );
}

const VIEWS = ["read", "edit", "suggestions", "copies", "history"] as const;
type View = (typeof VIEWS)[number];
const VIEW_WORDS: Record<View, Word> = {
  read: "docs.view.read",
  edit: "docs.view.edit",
  suggestions: "docs.suggestions",
  copies: "docs.copies",
  history: "docs.history",
};

export function DocumentView({
  core,
  link,
  id,
  names,
  organizations,
  folders,
  back,
  edit,
  share,
}: {
  core: HubCore;
  link: DocumentLink;
  id: string;
  names: Names;
  // The names of the organizations the document is of.
  organizations: readonly string[];
  folders: DocumentFolder[];
  back: () => void;
  // Opens the form of the document's details; absent where there is none.
  edit?: () => void;
  // Shows who may edit what is in the folder.
  share: (folder: string) => void;
}) {
  const t = useT();
  // Absent until the core answers. html is the frame's, for md and
  // html.
  const [shown, setShown] = useState<{
    document: HubDocument;
    html: string;
    level: DocumentLevel;
  }>();
  const [failure, setFailure] = useState<string>();
  const [removing, setRemoving] = useState(false);
  const [decideFailure, setDecideFailure] = useState<string>();
  const [view, setView] = useState<View>("read");
  // The copy open in the copies, or being written.
  const [copy, setCopy] = useState<string>();
  const [writing, setWriting] = useState(false);
  // Counted up to read the document again after a change to it.
  const [stamp, setStamp] = useState(0);
  const again = useCallback(() => setStamp((n) => n + 1), []);

  const read = useCallback(() => {
    setFailure(undefined);
    core
      .document(id)
      .then(async (document) => ({
        document,
        html:
          document.format === "txt" || document.format === "canvas"
            ? ""
            : await core.documentHtml(id),
        level: await core.documentAccess(id),
      }))
      .then(setShown, (error) => setFailure(message(error)));
  }, [core, id]);
  useEffect(read, [read, view, stamp]);

  const editors = usePolled(
    useCallback(() => core.documentEditors(id), [core, id]),
  );
  const suggestions = usePolled(
    useCallback(() => core.documentSuggestionSet(id), [core, id]),
  );
  const open = suggestions.data?.suggestions.filter(
    (s) => s.state === "open",
  ).length;
  // Read again as it goes, for the owner's access follows the folder's
  // permissions, which change while the document is open.
  const access = usePolled(
    useCallback(() => core.documentAccess(id), [core, id]),
  );
  const level = access.data ?? shown?.level;
  const canvasImages = useMemo(() => canvasImagesOf(core, id), [core, id]);
  const inline = useMemo(
    () =>
      (suggestions.data?.suggestions ?? [])
        .filter((s) => s.state === ReviewState.StateOpen && s.place)
        .map((suggestion) => ({
          suggestion,
          author: names(suggestion.author),
        })),
    [suggestions.data, names],
  );
  const decideInline = useCallback(
    (one: Suggestion, accept: boolean) => {
      core.decideDocumentSuggestion(one.id, accept).then(
        () => {
          suggestions.refresh();
          again();
        },
        (error) =>
          setDecideFailure(
            t(accept ? "docs.acceptFailed" : "docs.refuseFailed", {
              reason: message(error),
            }),
          ),
      );
    },
    [core, suggestions, again, t],
  );

  return (
    <div className="flex flex-col gap-4">
      {failure && (
        <div className="flex flex-col items-start gap-2">
          <p role="alert" className="text-xs text-danger">
            {t("docs.documentFailed", { reason: failure })}
          </p>
          <Button variant="outline" onClick={read}>
            {t("docs.tryAgain")}
          </Button>
        </div>
      )}
      {shown && (
        <>
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div className="flex max-w-3xl min-w-0 flex-col gap-1">
              <p className="flex items-center gap-1.5 text-sm text-muted-foreground">
                {folders.find((f) => f.id === shown.document.folder)?.name && (
                  <>
                    <span>
                      {
                        folders.find((f) => f.id === shown.document.folder)
                          ?.name
                      }
                    </span>
                    <span aria-hidden>/</span>
                  </>
                )}
                <span className="text-foreground">{shown.document.title}</span>
              </p>
              <h1 className="text-2xl font-bold tracking-tight break-words">
                {shown.document.title}
              </h1>
              {shown.document.description && (
                <p className="text-sm text-muted-foreground">
                  {shown.document.description}
                </p>
              )}
              {organizations.length > 0 && (
                <div className="flex flex-wrap gap-1">
                  <OrganizationChips names={organizations} />
                </div>
              )}
              <About document={shown.document} names={names} />
            </div>
            <div className="flex shrink-0 items-center gap-2">
              {editors.data && editors.data.length > 0 && (
                <span
                  aria-label={t("docs.editingNow")}
                  className="mr-1 flex items-center -space-x-2"
                >
                  {editors.data.map((e) => (
                    <span
                      key={e.participant}
                      title={names(e.participant)}
                      className="rounded-full border-2 border-background"
                    >
                      <HubAvatar id={e.participant} size={28} />
                    </span>
                  ))}
                </span>
              )}
              <Button
                variant="outline"
                onClick={() => share(shown.document.folder)}
              >
                {t("docs.share")}
              </Button>
              <StarButton kind="document" id={id} name={shown.document.title} />
              <DropdownMenu>
                <DropdownMenuTrigger
                  aria-label={t("docs.more")}
                  className="flex size-9 items-center justify-center rounded-lg border hover:bg-muted"
                >
                  <EllipsisIcon aria-hidden className="size-4" />
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  {edit && (
                    <DropdownMenuItem onSelect={edit}>
                      {t("docs.details")}
                    </DropdownMenuItem>
                  )}
                  <DropdownMenuItem onSelect={() => setRemoving(true)}>
                    {t("docs.remove")}
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            </div>
          </div>
          {editors.data && editors.data.length > 0 && (
            <p
              role="status"
              className="flex max-w-3xl items-center gap-2 rounded-lg bg-primary/10 px-3 py-2 text-sm"
            >
              <span aria-hidden className="size-2 rounded-full bg-ok" />
              {t("docs.liveNow", {
                names: editors.data.map((e) => names(e.participant)).join(", "),
              })}
            </p>
          )}
          <div
            role="group"
            aria-label={t("docs.view")}
            className="flex flex-wrap gap-1"
          >
            {VIEWS.map((one) => (
              <Button
                key={one}
                size="sm"
                variant={view === one ? "secondary" : "ghost"}
                aria-pressed={view === one}
                onClick={() => {
                  setView(one);
                  setWriting(false);
                }}
              >
                {t(VIEW_WORDS[one])}
                {one === "suggestions" && open ? ` ${open}` : ""}
              </Button>
            ))}
          </div>
          {decideFailure && (
            <p role="alert" className="text-xs text-danger">
              {decideFailure}
            </p>
          )}
          {view === "read" &&
            (shown.document.format === "canvas" ? (
              <CanvasRead
                content={shown.document.content}
                images={canvasImages}
              />
            ) : shown.document.format === "txt" ? (
              <pre className="rounded-xl border bg-card p-4 text-sm whitespace-pre-wrap break-words">
                {shown.document.content}
              </pre>
            ) : (
              <DocumentFrame title={shown.document.title} html={shown.html} />
            ))}
          {view === "edit" &&
            (level === DocumentLevel.LevelEdit ? (
              <LiveEditor
                core={core}
                link={link}
                id={id}
                format={shown.document.format}
                suggestions={inline}
                checkpoint={suggestions.data?.snapshot}
                decide={decideInline}
              />
            ) : (
              <SuggestEditor
                core={core}
                document={shown.document}
                sent={() => setView("suggestions")}
              />
            ))}
          {view === "suggestions" && (
            <Suggestions core={core} id={id} names={names} changed={again} />
          )}
          {view === "copies" &&
            (writing ? (
              <CopyWriter
                core={core}
                document={shown.document}
                written={(made) => {
                  setWriting(false);
                  setCopy(made);
                }}
                cancel={() => setWriting(false)}
              />
            ) : (
              <Copies
                core={core}
                id={id}
                names={names}
                opened={copy}
                open={setCopy}
                write={() => setWriting(true)}
                changed={again}
              />
            ))}
          {view === "history" && (
            <History core={core} id={id} names={names} changed={again} />
          )}
          <p className="text-xs text-muted-foreground">
            {t("docs.accessIs", {
              level: t(LEVEL_WORDS[level ?? shown.level]),
            })}
          </p>
          {removing && (
            <RemoveDialog
              core={core}
              document={shown.document}
              removed={back}
              close={() => setRemoving(false)}
            />
          )}
        </>
      )}
    </div>
  );
}

function RemoveDialog({
  core,
  document,
  removed,
  close,
}: {
  core: HubCore;
  document: DocumentSummary;
  removed: () => void;
  close: () => void;
}) {
  const t = useT();
  const [working, setWorking] = useState(false);
  const [failure, setFailure] = useState<string>();
  const remove = () => {
    setWorking(true);
    setFailure(undefined);
    core.removeDocument(document.id).then(removed, (error) => {
      setFailure(t("docs.removeDocFailed", { reason: message(error) }));
      setWorking(false);
    });
  };
  return (
    <AlertDialog open onOpenChange={(open) => !open && !working && close()}>
      <AlertDialogContent className="gap-3 p-6">
        <AlertDialogTitle className="text-xl font-bold">
          {t("docs.removeDocAsk", { title: document.title })}
        </AlertDialogTitle>
        <AlertDialogDescription>
          {t("docs.removeDocBody")}
        </AlertDialogDescription>
        {failure && (
          <p role="alert" className="text-xs text-danger">
            {failure}
          </p>
        )}
        <div className="flex justify-end gap-2">
          <AlertDialogCancel disabled={working}>
            {t("docs.cancel")}
          </AlertDialogCancel>
          <Button variant="destructive" onClick={remove} disabled={working}>
            {t("docs.remove")}
          </Button>
        </div>
      </AlertDialogContent>
    </AlertDialog>
  );
}

const EMPTY: DocumentDraft = {
  title: "",
  description: "",
  content: "",
  format: DocumentFormat.FormatMarkdown,
  folder: "",
  version: 0,
};

// A document being written: a new one in folder, or the details of the
// one id names, whose text is edited in the document itself. It answers
// done with the document kept, or with nothing where it was left.
function DocumentForm({
  core,
  id,
  folder,
  folders,
  done,
}: {
  core: HubCore;
  id?: string;
  folder: string;
  folders: DocumentFolder[];
  done: (id?: string) => void;
}) {
  const t = useT();
  // Absent while the document to change is read.
  const [draft, setDraft] = useState<DocumentDraft | undefined>(
    id ? undefined : { ...EMPTY, folder },
  );
  const [was, setWas] = useState("");
  const [readFailure, setReadFailure] = useState<string>();
  const [saving, setSaving] = useState(false);
  const [failure, setFailure] = useState<string>();

  useEffect(() => {
    if (!id) return;
    core.document(id).then(
      // The change is written over the version read, and merged into
      // what others wrote since.
      ({ title, description, content, format, folder, version }) => {
        setDraft({ title, description, content, format, folder, version });
        setWas(folder);
      },
      (error) => setReadFailure(message(error)),
    );
  }, [core, id]);

  const change = (over: Partial<DocumentDraft>) =>
    setDraft((now) => now && { ...now, ...over });

  const save = (event: React.FormEvent) => {
    event.preventDefault();
    if (!draft || !draft.title.trim()) return;
    setSaving(true);
    setFailure(undefined);
    (id
      ? core
          .changeDocument(id, draft)
          .then((kept) =>
            draft.folder === was
              ? kept
              : core.moveDocument(id, draft.folder).then(() => kept),
          )
      : core.createDocument(
          draft.format === DocumentFormat.FormatCanvas
            ? { ...draft, content: encodeCanvas(emptyCanvas()) }
            : draft,
        )
    ).then(
      (kept) => done(kept.id),
      (error) => {
        setFailure(t("docs.saveFailed", { reason: message(error) }));
        setSaving(false);
      },
    );
  };

  return (
    <form onSubmit={save} className="flex flex-col gap-4 pt-2">
      <h1 className="text-2xl font-bold tracking-tight">
        {id ? t("docs.details") : t("docs.newDocument")}
      </h1>
      {readFailure && (
        <p role="alert" className="text-xs text-danger">
          {t("docs.documentFailed", { reason: readFailure })}
        </p>
      )}
      {draft && (
        // Nothing changes under a save on its way.
        <fieldset disabled={saving} className="flex flex-col gap-4">
          <label className="flex flex-col gap-1.5 text-sm font-medium">
            {t("docs.titleLabel")}
            <Input
              value={draft.title}
              onChange={(event) => change({ title: event.target.value })}
              className="font-normal"
            />
          </label>
          <label className="flex flex-col gap-1.5 text-sm font-medium">
            {t("docs.description")}
            <Input
              value={draft.description}
              onChange={(event) => change({ description: event.target.value })}
              className="font-normal"
            />
          </label>
          <label className="flex flex-col gap-1.5 text-sm font-medium">
            {t("docs.folder")}
            <select
              value={draft.folder}
              onChange={(event) => change({ folder: event.target.value })}
              className="h-9 rounded-md border bg-background px-2 text-sm font-normal"
            >
              <option value="">{t("docs.all")}</option>
              {folders.map((one) => (
                <option key={one.id} value={one.id}>
                  {one.name}
                </option>
              ))}
            </select>
          </label>
          {!id && (
            <label className="flex flex-col gap-1.5 text-sm font-medium">
              {t("docs.format")}
              <select
                value={draft.format}
                onChange={(event) =>
                  change({ format: event.target.value as DocumentFormat })
                }
                className="h-9 rounded-md border bg-background px-2 text-sm font-normal"
              >
                {(Object.keys(FORMATS) as DocumentFormat[]).map((format) => (
                  <option key={format} value={format}>
                    {FORMATS[format] && t(FORMATS[format])}
                  </option>
                ))}
              </select>
            </label>
          )}
          {failure && (
            <p role="alert" className="text-xs text-danger">
              {failure}
            </p>
          )}
          <div className="flex justify-end gap-2">
            <Button type="button" variant="outline" onClick={() => done(id)}>
              {t("docs.cancel")}
            </Button>
            <Button type="submit" disabled={!draft.title.trim()}>
              {t("docs.save")}
            </Button>
          </div>
        </fieldset>
      )}
    </form>
  );
}
