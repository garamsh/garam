import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { Textarea } from "@garam/design/ui/textarea";
import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from "react";

import {
  type DocumentLink,
  type SyncedDocument,
  syncDocument,
} from "./documentSync";
import type { HubCore, HubDocument } from "./hub";
import { message } from "./message";
import { changeBetween, holdSelection, writeText } from "./textSync";

const AREA = "min-h-96 w-full font-mono text-sm font-normal";

// A document's text edited live: it shows what every other editor,
// person or bot, types as they type it, and sends what is typed here.
// The session ends, and its edits become one version, where the editor
// is left.
export function LiveEditor({ link, id }: { link: DocumentLink; id: string }) {
  const area = useRef<HTMLTextAreaElement>(null);
  const [synced, setSynced] = useState<SyncedDocument>();
  const [value, setValue] = useState("");
  const [failure, setFailure] = useState<string>();
  // Counted up to join again after a session the hub ended.
  const [joined, setJoined] = useState(0);
  // Where the selection goes once the text another editor changed is
  // drawn.
  const selection = useRef<{ start: number; end: number }>(undefined);
  const hold = useRef<() => { start: number; end: number }>(undefined);

  useEffect(() => {
    let current = true;
    let session: SyncedDocument | undefined;
    setFailure(undefined);
    syncDocument(link, id, (err) =>
      setFailure(`Lost the document: ${message(err)}`),
    ).then(
      (made) => {
        if (!current) {
          void made.leave();
          return;
        }
        session = made;
        made.text.observe((event) => {
          setValue(made.text.toString());
          if (!event.transaction.local && hold.current)
            selection.current = hold.current();
        });
        setValue(made.text.toString());
        setSynced(made);
      },
      (err) =>
        current && setFailure(`Couldn’t open the document: ${message(err)}`),
    );
    return () => {
      current = false;
      setSynced(undefined);
      void session?.leave();
    };
  }, [link, id, joined]);

  useLayoutEffect(() => {
    if (selection.current && area.current) {
      area.current.setSelectionRange(
        selection.current.start,
        selection.current.end,
      );
      selection.current = undefined;
    }
  }, [value]);

  const remember = () => {
    const el = area.current;
    if (synced && el)
      hold.current = holdSelection(
        synced.text,
        el.selectionStart,
        el.selectionEnd,
      );
  };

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
            Join again
          </Button>
        </div>
      )}
      <Textarea
        ref={area}
        aria-label="Content"
        className={AREA}
        value={value}
        disabled={!synced}
        onChange={(event) => {
          if (synced) writeText(synced.text, event.target.value);
          remember();
        }}
        onSelect={remember}
      />
    </div>
  );
}

// A document that its editor may only suggest changes to: the text is
// changed here and sent as one suggestion over the version read.
export function SuggestEditor({
  core,
  document,
  sent,
}: {
  core: HubCore;
  document: HubDocument;
  sent: () => void;
}) {
  const [text, setText] = useState(document.content);
  const [note, setNote] = useState("");
  const [working, setWorking] = useState(false);
  const [failure, setFailure] = useState<string>();
  const change = changeBetween(document.content, text);
  const unchanged = text === document.content;

  const send = (event: React.FormEvent) => {
    event.preventDefault();
    if (unchanged) return;
    setWorking(true);
    setFailure(undefined);
    core
      .suggestDocumentChange({
        document: document.id,
        version: document.version,
        old: "",
        new: change.inserted,
        at: { start: change.start, end: change.end },
        note: note.trim(),
      })
      .then(sent, (error) => {
        setFailure(`Couldn’t send the suggestion: ${message(error)}`);
        setWorking(false);
      });
  };

  return (
    <form onSubmit={send} className="flex flex-col gap-2">
      <Textarea
        aria-label="Content"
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
          aria-label="Note"
          placeholder="Note"
          value={note}
          onChange={(event) => setNote(event.target.value)}
          className="font-normal"
        />
        <Button type="submit" disabled={unchanged || working}>
          Suggest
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
            setFailure(`Couldn’t save the copy: ${message(error)}`);
            setWorking(false);
          },
        );
    },
    [core, document, text, note, written],
  );

  return (
    <form onSubmit={save} className="flex flex-col gap-2">
      <Textarea
        aria-label="Copy"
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
          aria-label="Note"
          placeholder="Note"
          value={note}
          onChange={(event) => setNote(event.target.value)}
          className="font-normal"
        />
        <Button type="button" variant="outline" onClick={cancel}>
          Cancel
        </Button>
        <Button type="submit" disabled={text === document.content || working}>
          Save copy
        </Button>
      </div>
    </form>
  );
}
