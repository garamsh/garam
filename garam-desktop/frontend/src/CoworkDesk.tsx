import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { Button } from "@garam/design/ui/button";
import { useCallback, useEffect, useMemo, useState } from "react";

import { CanvasEditor } from "./CanvasEditor";
import { CanvasRead } from "./CanvasUnreadable";
import { canvasOf, emptyCanvas, encodeCanvas } from "./canvasDocument";
import type { CanvasImages } from "./canvasImages";
import { MEMORY, type CoworkNode, type CoworkSpace } from "./cowork";
import type { Port } from "./coworkPort";
import { useT } from "./i18n";
import type { LiveEditor } from "./liveEditor";
import { Markdown } from "./Markdown";
import { message } from "./message";
import { useRead } from "./useRead";

// The desktop's own parts of Cowork, beside the shared screens: the
// trash, the bots' memory and a canvas.

// What was moved to the trash, to restore or to delete for good.
export function Trash({
  cowork,
  port,
  changed,
}: {
  cowork: CoworkSpace;
  port: Port;
  changed: () => void;
}) {
  const t = useT();
  const read = useCallback(() => port.all(true), [port]);
  const trashed = useRead(read);
  const [purging, setPurging] = useState<{ id: string; name: string }>();
  const [working, setWorking] = useState(false);
  const [failure, setFailure] = useState<string>();
  const done = (work: Promise<unknown>) => {
    setFailure(undefined);
    return work.then(
      () => {
        trashed.refresh();
        changed();
      },
      (error: unknown) => {
        setFailure(t("cowork.writeFailed", { reason: message(error, t) }));
        throw error;
      },
    );
  };
  return (
    <div className="flex flex-col gap-4">
      <h1 className="screen-title">{t("cowork.trash")}</h1>
      {trashed.failure && (
        <p role="alert" className="text-xs text-danger">
          {t("cowork.readFailed", { reason: trashed.failure })}
        </p>
      )}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      {trashed.data?.length === 0 ? (
        <p className="text-sm text-muted-foreground">
          {t("cowork.trashEmpty")}
        </p>
      ) : (
        <ul
          aria-label={t("cowork.trash")}
          className="flex flex-col divide-y rounded-xl border"
        >
          {(trashed.data ?? []).map((p) => {
            const name = p.title || t("cowork.untitled");
            return (
              <li
                key={p.id}
                className="flex items-center gap-3 px-4 py-2 text-sm"
              >
                <span className="min-w-0 flex-1 truncate font-semibold">
                  {name}
                </span>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() =>
                    void done(port.restorePage(p.id)).catch(() => undefined)
                  }
                >
                  {t("cowork.restore")}
                </Button>
                <Button
                  variant="ghost"
                  size="sm"
                  className="text-danger"
                  onClick={() => setPurging({ id: p.id, name })}
                >
                  {t("cowork.purge")}
                </Button>
              </li>
            );
          })}
        </ul>
      )}
      {purging && (
        <AlertDialog
          open
          onOpenChange={(open) => !open && !working && setPurging(undefined)}
        >
          <AlertDialogContent className="gap-3 p-6">
            <AlertDialogTitle className="text-xl font-bold">
              {t("cowork.purgeAsk", { name: purging.name })}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {t("cowork.purgeDetail")}
            </AlertDialogDescription>
            <div className="flex justify-end gap-2">
              <AlertDialogCancel disabled={working}>
                {t("cowork.cancel")}
              </AlertDialogCancel>
              <Button
                variant="destructive"
                disabled={working}
                onClick={() => {
                  setWorking(true);
                  done(cowork.pages.purge(purging.id))
                    .then(
                      () => setPurging(undefined),
                      () => undefined,
                    )
                    .finally(() => setWorking(false));
                }}
              >
                {t("cowork.purge")}
              </Button>
            </div>
          </AlertDialogContent>
        </AlertDialog>
      )}
    </div>
  );
}

// The bots' memory: on this PC, what the person's bots keep, read where
// it is listed; in an organization, each bot's memory is its own and its
// owner's.
export function Memory({ cowork }: { cowork: CoworkSpace }) {
  const t = useT();
  const read = useCallback(
    () =>
      cowork.storage === "pc"
        ? cowork.children(MEMORY)
        : Promise.resolve([] as CoworkNode[]),
    [cowork],
  );
  const kept = useRead(read);
  const [open, setOpen] = useState<CoworkNode>();
  return (
    <div className="flex flex-col gap-4">
      <h1 className="screen-title">{t("cowork.memory")}</h1>
      {cowork.storage === "server" ? (
        <p className="text-sm text-muted-foreground">{t("cowork.memoryOrg")}</p>
      ) : kept.failure ? (
        <p role="alert" className="text-xs text-danger">
          {t("cowork.readFailed", { reason: kept.failure })}
        </p>
      ) : kept.data?.length === 0 ? (
        <p className="text-sm text-muted-foreground">
          {t("cowork.memoryEmpty")}
        </p>
      ) : (
        <ul
          aria-label={t("cowork.memory")}
          className="flex flex-col divide-y rounded-xl border"
        >
          {(kept.data ?? []).map((n) => (
            <li key={n.id}>
              <button
                type="button"
                onClick={() =>
                  void cowork.node(n.id).then(setOpen, () => undefined)
                }
                className="flex w-full px-4 py-2 text-left text-sm font-semibold hover:bg-muted/40"
              >
                {n.name}
              </button>
            </li>
          ))}
        </ul>
      )}
      {open?.body && <Markdown text={open.body} page />}
    </div>
  );
}

// A canvas: read, and drawn on where it is edited. An organization's is
// edited live with the others who draw on it.
export function CanvasBody({
  cowork,
  id,
  readOnly,
  images: imagesOf,
  changed,
}: {
  cowork: CoworkSpace;
  id: string;
  readOnly: boolean;
  images?: (id: string) => CanvasImages;
  changed: () => void;
}) {
  const t = useT();
  const images = useMemo(() => imagesOf?.(id), [imagesOf, id]);
  const read = useCallback(() => cowork.node(id), [cowork, id]);
  const node = useRead(read);
  const [editing, setEditing] = useState<string>();
  const [live, setLive] = useState<LiveEditor>();
  const [saving, setSaving] = useState(false);
  const [failure, setFailure] = useState<string>();
  const [unsaved, setUnsaved] = useState(false);
  useEffect(() => {
    const stop = live?.onState((state) => setUnsaved(state === "unsaved"));
    return () => {
      stop?.();
      setUnsaved(false);
    };
  }, [live]);
  const pages = useMemo(
    () => canvasOf(editing ?? "") ?? emptyCanvas(),
    [editing],
  );
  const failed = (error: unknown) =>
    setFailure(t("cowork.writeFailed", { reason: message(error, t) }));
  const start = () => {
    setFailure(undefined);
    if (!cowork.live) {
      setEditing(node.data?.body ?? "");
      return;
    }
    cowork.live(id).then((editor) => {
      setLive(editor);
      setEditing(editor.text());
    }, failed);
  };
  const keep = () => {
    if (!node.data || editing === undefined) return;
    setSaving(true);
    const done: Promise<unknown> = live
      ? live.close().then(() => setLive(undefined))
      : cowork.change(id, {
          body: editing,
          version: node.data.version,
          properties: null,
          drawer: null,
          schedule: null,
          todo: null,
        });
    done
      .then(() => {
        setEditing(undefined);
        node.refresh();
        changed();
      }, failed)
      .finally(() => setSaving(false));
  };
  return (
    <div className="flex flex-col gap-3">
      {unsaved && (
        <p role="alert" className="text-xs text-danger">
          {t("cowork.liveUnsaved")}
        </p>
      )}
      {(node.failure || failure) && (
        <p role="alert" className="text-xs text-danger">
          {failure ?? t("cowork.readFailed", { reason: node.failure ?? "" })}
        </p>
      )}
      {editing === undefined ? (
        <>
          {node.data?.body && (
            <CanvasRead content={node.data.body} images={images} />
          )}
          {!readOnly && node.data && (
            <Button variant="outline" className="self-start" onClick={start}>
              {t("cowork.edit")}
            </Button>
          )}
        </>
      ) : (
        <>
          <CanvasEditor
            pages={pages}
            change={(next) => {
              const text = encodeCanvas(next);
              setEditing(text);
              live?.replace(text);
            }}
            images={images}
          />
          <div className="flex justify-end gap-2">
            {!live && (
              <Button variant="ghost" onClick={() => setEditing(undefined)}>
                {t("cowork.cancel")}
              </Button>
            )}
            <Button disabled={saving} onClick={keep}>
              {live ? t("cowork.liveDone") : t("cowork.save")}
            </Button>
          </div>
        </>
      )}
    </div>
  );
}
