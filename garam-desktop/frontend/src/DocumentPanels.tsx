import { Badge } from "@garam/design/ui/badge";
import { Button } from "@garam/design/ui/button";
import { useCallback, useState } from "react";

import {
  type DraftCopy,
  type DocumentVersion,
  type HubCore,
  ReviewState,
  type Suggestion,
  VersionKind,
} from "./hub";
import { useFormat, useT } from "./i18n";
import { message } from "./message";
import type { Word } from "./messages.en";
import type { Names } from "./names";
import { HubAvatar } from "./HubAvatar";
import { usePolled } from "./usePolled";

// A review state or an author kind in the person's words; one the app
// does not know is shown as it came.
function stateWord(t: ReturnType<typeof useT>, state: string): string {
  const words: Record<string, Word> = {
    accepted: "docs.state.accepted",
    refused: "docs.state.refused",
    withdrawn: "docs.state.withdrawn",
    open: "docs.state.open",
  };
  return words[state] ? t(words[state]) : state;
}

function authorKindWord(t: ReturnType<typeof useT>, kind: string): string {
  if (kind === "bot") return t("docs.author.bot");
  if (kind === "person") return t("docs.author.person");
  return kind;
}

// What the buttons of a decision say: a failed one is told in place.
function useDecision(done: () => void) {
  const t = useT();
  const [working, setWorking] = useState(false);
  const [failure, setFailure] = useState<string>();
  const run = (what: Word, action: () => Promise<unknown>) => {
    setWorking(true);
    setFailure(undefined);
    action().then(
      () => {
        setWorking(false);
        done();
      },
      (error) => {
        setFailure(t(what, { reason: message(error) }));
        setWorking(false);
      },
    );
  };
  return { working, failure, run };
}

// The changes suggested to a document, each accepted or refused on its
// own. One whose place changed since it was written no longer merges.
export function Suggestions({
  core,
  id,
  names,
  changed,
}: {
  core: HubCore;
  id: string;
  names: Names;
  changed: () => void;
}) {
  const format = useFormat();
  const t = useT();
  const read = useCallback(() => core.documentSuggestions(id), [core, id]);
  const { data, failure, refresh } = usePolled(read);
  const decision = useDecision(() => {
    refresh();
    changed();
  });
  const decide = (one: Suggestion, accept: boolean) =>
    decision.run(accept ? "docs.acceptFailed" : "docs.refuseFailed", () =>
      core.decideDocumentSuggestion(one.id, accept),
    );
  return (
    <div className="flex flex-col gap-2">
      {(failure || decision.failure) && (
        <p role="alert" className="text-xs text-danger">
          {decision.failure ??
            t("docs.suggestionsFailed", { reason: failure ?? "" })}
        </p>
      )}
      {data?.length === 0 && (
        <p className="text-sm text-muted-foreground">
          {t("docs.noSuggestions")}
        </p>
      )}
      <ul aria-label={t("docs.suggestions")} className="flex flex-col gap-2">
        {data?.map((one) => {
          const open = one.state === ReviewState.StateOpen;
          return (
            <li
              key={one.id}
              className="flex flex-col gap-2 rounded-xl border bg-card p-3"
            >
              <div className="flex items-center gap-2 text-xs text-muted-foreground">
                <HubAvatar id={one.author} size={20} />
                <span className="font-semibold text-foreground">
                  {names(one.author)}
                </span>
                <time dateTime={one.createdAt}>
                  {format.dateTime(one.createdAt)}
                </time>
                {!open && (
                  <Badge variant="secondary">{stateWord(t, one.state)}</Badge>
                )}
                {open && !one.place && (
                  <Badge variant="secondary">{t("docs.outOfDate")}</Badge>
                )}
              </div>
              <p className="font-mono text-sm break-words whitespace-pre-wrap">
                {one.old && (
                  <del className="mr-1 rounded-sm bg-danger/10 text-danger">
                    {one.old}
                  </del>
                )}
                {one.new && (
                  <ins className="rounded-sm bg-ok/15 text-foreground underline">
                    {one.new}
                  </ins>
                )}
              </p>
              {one.note && <p className="text-sm">{one.note}</p>}
              {open && (
                <div className="flex justify-end gap-2">
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={decision.working}
                    onClick={() => decide(one, false)}
                  >
                    {t("docs.refuse")}
                  </Button>
                  <Button
                    size="sm"
                    disabled={decision.working || !one.place}
                    onClick={() => decide(one, true)}
                  >
                    {t("docs.accept")}
                  </Button>
                </div>
              )}
            </li>
          );
        })}
      </ul>
    </div>
  );
}

// The draft copies of a document, and the one open: its difference from
// the latest content, to apply whole or leave.
export function Copies({
  core,
  id,
  names,
  opened,
  open,
  write,
  changed,
}: {
  core: HubCore;
  id: string;
  names: Names;
  opened?: string;
  open: (copy?: string) => void;
  write: () => void;
  changed: () => void;
}) {
  const format = useFormat();
  const t = useT();
  const read = useCallback(() => core.documentCopies(id), [core, id]);
  const { data, failure, refresh } = usePolled(read);
  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-center">
        <Button className="ml-auto" variant="outline" size="sm" onClick={write}>
          {t("docs.newCopy")}
        </Button>
      </div>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {t("docs.copiesFailed", { reason: failure })}
        </p>
      )}
      {data?.length === 0 && (
        <p className="text-sm text-muted-foreground">{t("docs.noCopies")}</p>
      )}
      <ul aria-label={t("docs.copies")} className="flex flex-col gap-2">
        {data?.map((copy) => (
          <li key={copy.id} className="rounded-xl border bg-card">
            <button
              type="button"
              aria-expanded={opened === copy.id}
              onClick={() => open(opened === copy.id ? undefined : copy.id)}
              className="flex w-full items-center gap-2 px-3 py-2 text-left text-sm"
            >
              <HubAvatar id={copy.author} size={20} />
              <span className="font-semibold">{names(copy.author)}</span>
              {copy.note && <span className="truncate">{copy.note}</span>}
              <span className="ml-auto flex items-center gap-2 text-xs text-muted-foreground">
                {copy.state !== ReviewState.StateOpen && (
                  <Badge variant="secondary">{stateWord(t, copy.state)}</Badge>
                )}
                <time dateTime={copy.changedAt}>
                  {format.dateTime(copy.changedAt)}
                </time>
              </span>
            </button>
            {opened === copy.id && (
              <CopyDiff
                core={core}
                copy={copy}
                decided={() => {
                  refresh();
                  changed();
                }}
              />
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}

// One copy against the latest content: the lines it removes and the
// lines it puts in. Applying it, or leaving it, is the owner's.
function CopyDiff({
  core,
  copy,
  decided,
}: {
  core: HubCore;
  copy: DraftCopy;
  decided: () => void;
}) {
  const t = useT();
  const read = useCallback(() => core.documentCopy(copy.id), [core, copy.id]);
  const { data, failure } = usePolled(read);
  const decision = useDecision(decided);
  const open = copy.state === ReviewState.StateOpen;
  return (
    <div className="flex flex-col gap-2 border-t p-3">
      {(failure || decision.failure) && (
        <p role="alert" className="text-xs text-danger">
          {decision.failure ??
            t("docs.copyReadFailed", { reason: failure ?? "" })}
        </p>
      )}
      {data && (
        <pre
          aria-label={t("docs.difference")}
          className="overflow-x-auto rounded-lg border bg-background p-3 font-mono text-sm"
        >
          {data.diff?.map((hunk, i, all) =>
            hunk.op === "equal" ? (
              <Unchanged
                key={i}
                text={hunk.text}
                first={i === 0}
                last={i === all.length - 1}
              />
            ) : hunk.op === "insert" ? (
              <ins key={i} className="bg-ok/15 whitespace-pre-wrap underline">
                {hunk.text}
              </ins>
            ) : (
              <del
                key={i}
                className="bg-danger/10 whitespace-pre-wrap text-danger"
              >
                {hunk.text}
              </del>
            ),
          )}
        </pre>
      )}
      {data && open && !data.merges && (
        <p className="text-xs text-muted-foreground">{t("docs.copyStale")}</p>
      )}
      {open && (
        <div className="flex justify-end gap-2">
          <Button
            variant="outline"
            size="sm"
            disabled={decision.working}
            onClick={() =>
              decision.run("docs.leaveFailed", () =>
                core.decideDocumentCopy(copy.id, false),
              )
            }
          >
            {t("docs.leave")}
          </Button>
          <Button
            size="sm"
            disabled={decision.working || !data?.merges}
            onClick={() =>
              decision.run("docs.applyFailed", () =>
                core.decideDocumentCopy(copy.id, true),
              )
            }
          >
            {t("docs.apply")}
          </Button>
        </div>
      )}
    </div>
  );
}

// How many lines of an unchanged run stay beside the changes around it.
const CONTEXT_LINES = 2;

// A run the copy leaves as it is: the lines next to a change, and the
// rest folded away until asked for.
function Unchanged({
  text,
  first,
  last,
}: {
  text: string;
  first: boolean;
  last: boolean;
}) {
  const t = useT();
  const [all, setAll] = useState(false);
  const lines = text.match(/[^\n]*\n|[^\n]+$/g) ?? [];
  const kept = (first ? 0 : CONTEXT_LINES) + (last ? 0 : CONTEXT_LINES);
  const folded = lines.length - kept;
  if (all || folded < 2)
    return (
      <span className="whitespace-pre-wrap text-muted-foreground">{text}</span>
    );
  const head = first ? 0 : CONTEXT_LINES;
  const tail = last ? 0 : CONTEXT_LINES;
  return (
    <>
      <span className="whitespace-pre-wrap text-muted-foreground">
        {lines.slice(0, head).join("")}
      </span>
      <button
        type="button"
        onClick={() => setAll(true)}
        className="my-1 block w-full rounded-md bg-muted px-2 py-0.5 text-left text-xs text-muted-foreground hover:text-foreground"
      >
        {t("docs.unchanged", { count: folded })}
      </button>
      <span className="whitespace-pre-wrap text-muted-foreground">
        {lines.slice(lines.length - tail).join("")}
      </span>
    </>
  );
}

const KIND_WORDS: Record<VersionKind, Word | undefined> = {
  [VersionKind.$zero]: undefined,
  [VersionKind.KindCreate]: "docs.kind.created",
  [VersionKind.KindEdit]: "docs.kind.edited",
  [VersionKind.KindSuggestion]: "docs.kind.suggestion",
  [VersionKind.KindCopy]: "docs.kind.copy",
  [VersionKind.KindUndo]: "docs.kind.undone",
};

// Every version of a document, the latest first, who made it and what
// kind of participant they are. Any but the first can be undone, which
// is a version of its own.
export function History({
  core,
  id,
  names,
  changed,
}: {
  core: HubCore;
  id: string;
  names: Names;
  changed: () => void;
}) {
  const format = useFormat();
  const t = useT();
  const read = useCallback(() => core.documentHistory(id), [core, id]);
  const { data, failure, refresh } = usePolled(read);
  const decision = useDecision(() => {
    refresh();
    changed();
  });
  const undone = new Set(
    data?.filter((v) => v.kind === VersionKind.KindUndo).map((v) => v.undoes),
  );
  const line = (v: DocumentVersion) =>
    [
      KIND_WORDS[v.kind] && t(KIND_WORDS[v.kind] as Word),
      v.from && t("docs.from", { name: names(v.from) }),
    ]
      .filter(Boolean)
      .join(" ");
  return (
    <div className="flex flex-col gap-2">
      {(failure || decision.failure) && (
        <p role="alert" className="text-xs text-danger">
          {decision.failure ??
            t("docs.historyFailed", { reason: failure ?? "" })}
        </p>
      )}
      <ol
        aria-label={t("docs.history")}
        className="divide-y rounded-xl border bg-card"
      >
        {data?.map((v) => (
          <li
            key={v.number}
            className="flex items-center gap-3 px-3 py-2 text-sm"
          >
            <span className="w-8 text-xs text-muted-foreground">
              v{v.number}
            </span>
            <HubAvatar id={v.author} size={28} />
            <span className="flex min-w-0 flex-col">
              <span className="truncate">
                <span className="font-semibold">{names(v.author)}</span>{" "}
                <Badge variant="secondary">
                  {authorKindWord(t, v.authorKind)}
                </Badge>
              </span>
              <span className="truncate text-xs text-muted-foreground">
                {line(v)}
              </span>
            </span>
            <time
              dateTime={v.at}
              className="ml-auto text-xs text-muted-foreground"
            >
              {format.dateTime(v.at)}
            </time>
            {v.number > 1 && v.kind !== VersionKind.KindUndo && (
              <Button
                variant="outline"
                size="sm"
                disabled={decision.working || undone.has(v.number)}
                onClick={() =>
                  decision.run("docs.undoFailed", () =>
                    core.undoDocumentVersion(id, v.number),
                  )
                }
              >
                {undone.has(v.number) ? t("docs.undone") : t("docs.undo")}
              </Button>
            )}
          </li>
        ))}
      </ol>
    </div>
  );
}
