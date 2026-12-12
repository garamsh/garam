import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { Textarea } from "@garam/design/ui/textarea";
import {
  lazy,
  Suspense,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";

import { CanvasLive } from "./CanvasLive";
import { canvasImagesOf } from "./canvasImages";
import {
  type DocumentLink,
  type SyncedDocument,
  syncDocument,
} from "./documentSync";
import {
  type DocumentFormat,
  type HubCore,
  type HubDocument,
  type Suggestion,
} from "./hub";
import type { InlineSuggestion } from "./DocumentText";
import { useT } from "./i18n";
import { message } from "./message";
import { changesBetween } from "./textSync";

// The editor and its languages are the largest part of the page, so
// they are fetched when a document is first edited.
const DocumentText = lazy(() =>
  import("./DocumentText").then((m) => ({ default: m.DocumentText })),
);

const AREA = "min-h-96 w-full font-mono text-sm font-normal";

// A document's text edited live: it shows what every other editor,
// person or bot, types where they type it, and sends what is typed here.
// The suggestions made to it stand inside it, to accept or refuse. The
// session ends, and its edits become one version, where the editor is
// left.
export function LiveEditor({
  core,
  link,
  id,
  format,
  suggestions,
  checkpoint,
  decide,
}: {
  core: HubCore;
  link: DocumentLink;
  id: string;
  format: DocumentFormat;
  suggestions: InlineSuggestion[];
  // The state vector their places are in the text of.
  checkpoint?: Uint8Array;
  decide: (suggestion: Suggestion, accept: boolean) => void;
}) {
  const t = useT();
  const [synced, setSynced] = useState<SyncedDocument>();
  const images = useMemo(() => canvasImagesOf(core, id), [core, id]);
  const [failure, setFailure] = useState<string>();
  // Counted up to join again after a session the hub ended.
  const [joined, setJoined] = useState(0);

  useEffect(() => {
    let current = true;
    let session: SyncedDocument | undefined;
    setFailure(undefined);
    syncDocument(link, id, (err) =>
      setFailure(t("docs.lost", { reason: message(err) })),
    ).then(
      (made) => {
        if (!current) {
          void made.leave();
          return;
        }
        session = made;
        setSynced(made);
      },
      (err) =>
        current && setFailure(t("docs.openFailed", { reason: message(err) })),
    );
    return () => {
      current = false;
      setSynced(undefined);
      void session?.leave();
    };
  }, [link, id, joined, t]);

  return (
    <div className="flex flex-col gap-2">
      {failure && (
        <div className="flex items-center gap-2">
          <p role="alert" className="text-xs text-danger">
            {failure}
          </p>
          <Button
            variant="outline"
            size="sm"
            onClick={() => setJoined((n) => n + 1)}
          >
            {t("docs.joinAgain")}
          </Button>
        </div>
      )}
      {synced && format === "canvas" && (
        <CanvasLive text={synced.text} images={images} />
      )}
      {synced && format !== "canvas" && (
        <Suspense fallback={null}>
          <DocumentText
            text={synced.text}
            format={format}
            suggestions={suggestions}
            checkpoint={checkpoint}
            decide={decide}
          />
        </Suspense>
      )}
    </div>
  );
}

// A document that its editor may only suggest changes to: the text is
// changed here and sent as suggestions over the version read, one for
// each place changed.
export function SuggestEditor({
  core,
  document,
  sent,
}: {
  core: HubCore;
  document: HubDocument;
  sent: () => void;
}) {
  const t = useT();
  const [text, setText] = useState(document.content);
  const [note, setNote] = useState("");
  const [working, setWorking] = useState(false);
  const [failure, setFailure] = useState<string>();
  const unchanged = text === document.content;
  // The changes already sent, so a send that failed part way and is
  // tried again sends only what is left.
  const done = useRef(new Set<string>());

  const send = async (event: React.FormEvent) => {
    event.preventDefault();
    if (unchanged) return;
    setWorking(true);
    setFailure(undefined);
    try {
      // One suggestion for each run of lines changed, so each is
      // accepted or refused on its own.
      for (const change of changesBetween(document.content, text)) {
        const key = JSON.stringify([
          document.id,
          document.version,
          change,
          note.trim(),
        ]);
        if (done.current.has(key)) continue;
        await core.suggestDocumentChange({
          document: document.id,
          version: document.version,
          old: "",
          new: change.inserted,
          at: { start: change.start, end: change.end },
          note: note.trim(),
        });
        done.current.add(key);
      }
      sent();
    } catch (error) {
      setFailure(t("docs.suggestFailed", { reason: message(error) }));
      setWorking(false);
    }
  };

  return (
    <form onSubmit={send} className="flex flex-col gap-2">
      <Textarea
        aria-label={t("docs.content")}
        className={AREA}
        value={text}
        onChange={(event) => setText(event.target.value)}
      />
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      <div className="flex items-center gap-2">
        <Input
          aria-label={t("docs.note")}
          placeholder={t("docs.note")}
          value={note}
          onChange={(event) => setNote(event.target.value)}
          className="font-normal"
        />
        <Button type="submit" disabled={unchanged || working}>
          {t("docs.suggest")}
        </Button>
      </div>
    </form>
  );
}

// A new draft copy, written from the latest content: for a rewrite too
// big for one suggestion.
export function CopyWriter({
  core,
  document,
  written,
  cancel,
}: {
  core: HubCore;
  document: HubDocument;
  written: (id: string) => void;
  cancel: () => void;
}) {
  const t = useT();
  const [text, setText] = useState(document.content);
  const [note, setNote] = useState("");
  const [working, setWorking] = useState(false);
  const [failure, setFailure] = useState<string>();

  const save = useCallback(
    (event: React.FormEvent) => {
      event.preventDefault();
      setWorking(true);
      setFailure(undefined);
      core
        .writeDocumentCopy({
          id: "",
          document: document.id,
          version: document.version,
          content: text,
          note: note.trim(),
        })
        .then(
          (copy) => written(copy.id),
          (error) => {
            setFailure(t("docs.copyFailed", { reason: message(error) }));
            setWorking(false);
          },
        );
    },
    [core, document, text, note, written, t],
  );

  return (
    <form onSubmit={save} className="flex flex-col gap-2">
      <Textarea
        aria-label={t("docs.copy")}
        className={AREA}
        value={text}
        onChange={(event) => setText(event.target.value)}
      />
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      <div className="flex items-center gap-2">
        <Input
          aria-label={t("docs.note")}
          placeholder={t("docs.note")}
          value={note}
          onChange={(event) => setNote(event.target.value)}
          className="font-normal"
        />
        <Button type="button" variant="outline" onClick={cancel}>
          {t("docs.cancel")}
        </Button>
        <Button type="submit" disabled={text === document.content || working}>
          {t("docs.saveCopy")}
        </Button>
      </div>
    </form>
  );
}
