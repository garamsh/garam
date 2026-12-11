import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { Textarea } from "@garam/design/ui/textarea";
import { useCallback, useEffect, useState } from "react";

import { DocumentFrame } from "./DocumentFrame";
import {
  type DocumentDraft,
  DocumentFormat,
  type DocumentSummary,
  type HubCore,
  type HubDocument,
} from "./hub";
import { message } from "./message";
import { type Names, nameOf } from "./names";
import { StarButton } from "./StarButton";
import { usePolled } from "./usePolled";

// The formats, in the words the screen shows them in. Go's zero value,
// which the core never answers, has none.
const FORMATS: Partial<Record<DocumentFormat, string>> = {
  md: "Markdown",
  html: "HTML",
  txt: "Text",
};

// What the screen shows: the list, one document, or one being written,
// the document's id where it changes one.
type Showing =
  | { at: "list" }
  | { at: "document"; id: string }
  | { at: "writing"; id?: string };

// The hub's documents, which the owner, like any bot, reads and writes.
export function Documents({
  core,
  opened,
}: {
  core: HubCore;
  // A document to show, a new object each time it is asked for.
  opened?: { id: string };
}) {
  const names = nameOf(usePolled(core.participants).data);
  const [showing, setShowing] = useState<Showing>({ at: "list" });
  useEffect(() => {
    if (opened) setShowing({ at: "document", id: opened.id });
  }, [opened]);

  if (showing.at === "document")
    return (
      <DocumentView
        key={showing.id}
        core={core}
        id={showing.id}
        names={names}
        back={() => setShowing({ at: "list" })}
        edit={() => setShowing({ at: "writing", id: showing.id })}
      />
    );
  if (showing.at === "writing")
    return (
      <DocumentForm
        core={core}
        id={showing.id}
        done={(id) => setShowing(id ? { at: "document", id } : { at: "list" })}
      />
    );
  return (
    <DocumentList
      core={core}
      names={names}
      open={(id) => setShowing({ at: "document", id })}
      create={() => setShowing({ at: "writing" })}
    />
  );
}

function DocumentList({
  core,
  names,
  open,
  create,
}: {
  core: HubCore;
  names: Names;
  open: (id: string) => void;
  create: () => void;
}) {
  const { data: documents, failure } = usePolled(core.documents);
  return (
    <div className="flex flex-col gap-4">
      <div className="flex items-center gap-3 pt-2">
        <h1 className="text-2xl font-bold tracking-tight">Documents</h1>
        <Button className="ml-auto" onClick={create}>
          New document
        </Button>
      </div>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          Couldn’t read the documents: {failure}
        </p>
      )}
      {documents?.length === 0 && (
        <p className="text-sm text-muted-foreground">No documents yet.</p>
      )}
      {documents && documents.length > 0 && (
        <ul
          aria-label="Documents"
          className="divide-y rounded-xl border bg-card"
        >
          {documents.map((document) => (
            <li key={document.id}>
              <button
                type="button"
                onClick={() => open(document.id)}
                className="flex w-full flex-col gap-0.5 px-4 py-3 text-left hover:bg-muted/50"
              >
                <span className="truncate text-sm font-semibold">
                  {document.title}
                </span>
                {document.description && (
                  <span className="truncate text-xs text-muted-foreground">
                    {document.description}
                  </span>
                )}
                <About document={document} names={names} />
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

// Who wrote a document, in which format, and when it last changed.
function About({
  document,
  names,
}: {
  document: DocumentSummary;
  names: Names;
}) {
  return (
    <span className="flex flex-wrap gap-x-2 text-xs text-muted-foreground">
      <span>{FORMATS[document.format]}</span>
      <span>· by {names(document.author)}</span>
      {document.editor !== document.author && (
        <span>· changed by {names(document.editor)}</span>
      )}
      <time dateTime={document.changedAt}>
        · {new Date(document.changedAt).toLocaleString()}
      </time>
    </span>
  );
}

function DocumentView({
  core,
  id,
  names,
  back,
  edit,
}: {
  core: HubCore;
  id: string;
  names: Names;
  back: () => void;
  edit: () => void;
}) {
  // Absent until the core answers. html is the frame's, for md and html.
  const [shown, setShown] = useState<{ document: HubDocument; html: string }>();
  const [failure, setFailure] = useState<string>();
  const [removing, setRemoving] = useState(false);

  const read = useCallback(() => {
    setFailure(undefined);
    core
      .document(id)
      .then(async (document) => ({
        document,
        html: document.format === "txt" ? "" : await core.documentHtml(id),
      }))
      .then(setShown, (error) => setFailure(message(error)));
  }, [core, id]);
  useEffect(read, [read]);

  return (
    <div className="flex flex-col gap-4">
      <div className="pt-2">
        <Button variant="ghost" size="sm" onClick={back}>
          All documents
        </Button>
      </div>
      {failure && (
        <div className="flex flex-col items-start gap-2">
          <p role="alert" className="text-xs text-danger">
            Couldn’t read the document: {failure}
          </p>
          <Button variant="outline" onClick={read}>
            Try again
          </Button>
        </div>
      )}
      {shown && (
        <>
          <div className="flex items-start gap-3">
            <div className="flex min-w-0 flex-col gap-1">
              <h1 className="text-2xl font-bold tracking-tight break-words">
                {shown.document.title}
              </h1>
              {shown.document.description && (
                <p className="text-sm text-muted-foreground">
                  {shown.document.description}
                </p>
              )}
              <About document={shown.document} names={names} />
            </div>
            <div className="ml-auto flex shrink-0 gap-2">
              <StarButton kind="document" id={id} name={shown.document.title} />
              <Button variant="outline" onClick={edit}>
                Edit
              </Button>
              <Button variant="outline" onClick={() => setRemoving(true)}>
                Remove
              </Button>
            </div>
          </div>
          {shown.document.format === "txt" ? (
            <pre className="rounded-xl border bg-card p-4 text-sm whitespace-pre-wrap break-words">
              {shown.document.content}
            </pre>
          ) : (
            <DocumentFrame title={shown.document.title} html={shown.html} />
          )}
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
  const [working, setWorking] = useState(false);
  const [failure, setFailure] = useState<string>();
  const remove = () => {
    setWorking(true);
    setFailure(undefined);
    core.removeDocument(document.id).then(removed, (error) => {
      setFailure(`Couldn’t remove the document: ${message(error)}`);
      setWorking(false);
    });
  };
  return (
    <AlertDialog open onOpenChange={(open) => !open && !working && close()}>
      <AlertDialogContent className="gap-3 p-6">
        <AlertDialogTitle className="text-xl font-bold">
          Remove “{document.title}”?
        </AlertDialogTitle>
        <AlertDialogDescription>
          It is gone for you and for every bot, and can’t be brought back.
        </AlertDialogDescription>
        {failure && (
          <p role="alert" className="text-xs text-danger">
            {failure}
          </p>
        )}
        <div className="flex justify-end gap-2">
          <AlertDialogCancel disabled={working}>Cancel</AlertDialogCancel>
          <Button variant="destructive" onClick={remove} disabled={working}>
            Remove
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

// A document being written: a new one, or the one id names. It answers
// done with the document kept, or with nothing where it was left.
function DocumentForm({
  core,
  id,
  done,
}: {
  core: HubCore;
  id?: string;
  done: (id?: string) => void;
}) {
  // Absent while the document to change is read.
  const [draft, setDraft] = useState<DocumentDraft | undefined>(
    id ? undefined : EMPTY,
  );
  const [readFailure, setReadFailure] = useState<string>();
  const [saving, setSaving] = useState(false);
  const [failure, setFailure] = useState<string>();

  useEffect(() => {
    if (!id) return;
    core.document(id).then(
      // The change is written over the version read, and merged into
      // what others wrote since.
      ({ title, description, content, format, folder, version }) =>
        setDraft({ title, description, content, format, folder, version }),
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
    (id ? core.changeDocument(id, draft) : core.createDocument(draft)).then(
      (kept) => done(kept.id),
      (error) => {
        setFailure(`Couldn’t save the document: ${message(error)}`);
        setSaving(false);
      },
    );
  };

  return (
    <form onSubmit={save} className="flex flex-col gap-4 pt-2">
      <h1 className="text-2xl font-bold tracking-tight">
        {id ? "Edit document" : "New document"}
      </h1>
      {readFailure && (
        <p role="alert" className="text-xs text-danger">
          Couldn’t read the document: {readFailure}
        </p>
      )}
      {draft && (
        // Nothing changes under a save on its way.
        <fieldset disabled={saving} className="flex flex-col gap-4">
          <label className="flex flex-col gap-1.5 text-sm font-medium">
            Title
            <Input
              value={draft.title}
              onChange={(event) => change({ title: event.target.value })}
              className="font-normal"
            />
          </label>
          <label className="flex flex-col gap-1.5 text-sm font-medium">
            Description
            <Input
              value={draft.description}
              onChange={(event) => change({ description: event.target.value })}
              className="font-normal"
            />
          </label>
          <label className="flex flex-col gap-1.5 text-sm font-medium">
            Format
            <select
              value={draft.format}
              onChange={(event) =>
                change({ format: event.target.value as DocumentFormat })
              }
              className="h-9 rounded-md border bg-background px-2 text-sm font-normal"
            >
              {(Object.keys(FORMATS) as DocumentFormat[]).map((format) => (
                <option key={format} value={format}>
                  {FORMATS[format]}
                </option>
              ))}
            </select>
          </label>
          <label className="flex flex-col gap-1.5 text-sm font-medium">
            Content
            <Textarea
              value={draft.content}
              onChange={(event) => change({ content: event.target.value })}
              className="min-h-80 font-mono font-normal"
            />
          </label>
          {failure && (
            <p role="alert" className="text-xs text-danger">
              {failure}
            </p>
          )}
          <div className="flex justify-end gap-2">
            <Button type="button" variant="outline" onClick={() => done(id)}>
              Cancel
            </Button>
            <Button type="submit" disabled={!draft.title.trim()}>
              Save
            </Button>
          </div>
        </fieldset>
      )}
    </form>
  );
}
