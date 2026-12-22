import { Button } from "@garam/design/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@garam/design/ui/dialog";
import { Input } from "@garam/design/ui/input";
import { useState } from "react";

import {
  type CoworkNode,
  type CoworkSpace,
  ExportFormat,
  MEMORY,
  NodeType,
  type PageSharing,
  TRASH,
} from "./cowork";
import { useFormat, useT } from "./i18n";
import { message } from "./message";

// A page's Publish, Export and comments (mockup 14, screen 09;
// ADR-0299): a page, a schedule or a to-do outside the trash and the
// bots' memory takes comments, an organization's is published at a
// public link, and any is exported to Markdown, PDF or HTML. Who a page
// is shared with is the shared screens' Share.

// Whether a node is a page a bot is asked about: a page outside the
// trash and the bots' memory (ADR-0319).
export const askable = (n: CoworkNode) =>
  n.type === NodeType.NodePage && shareable(n);

// Whether a node is one the page shares.
export const shareable = (n: CoworkNode) =>
  (n.type === NodeType.NodePage ||
    n.type === NodeType.NodeSchedule ||
    n.type === NodeType.NodeTodo) &&
  !n.path.startsWith(`${TRASH}/`) &&
  n.path !== TRASH &&
  !n.path.startsWith(`${MEMORY}/`) &&
  n.path !== MEMORY;

// Hands an exported file to the person as a download.
function save(name: string, mediaType: string, content: string) {
  const url = URL.createObjectURL(new Blob([content], { type: mediaType }));
  const link = document.createElement("a");
  link.href = url;
  link.download = name;
  link.click();
  URL.revokeObjectURL(url);
}

// Prints a page's HTML export, which the person saves as a PDF from the
// print dialog: the frame runs no script of the page's own.
function print(html: string) {
  const frame = document.createElement("iframe");
  frame.setAttribute("sandbox", "allow-modals allow-same-origin");
  frame.style.position = "fixed";
  frame.style.width = "0";
  frame.style.height = "0";
  frame.style.border = "0";
  frame.srcdoc = html;
  frame.onload = () => {
    frame.contentWindow?.print();
    setTimeout(() => frame.remove(), 1000);
  };
  document.body.appendChild(frame);
}

// The three formats a page is exported to.
export function ExportDialog({
  cowork,
  node,
  close,
}: {
  cowork: CoworkSpace;
  node: CoworkNode;
  close: () => void;
}) {
  const t = useT();
  const [failure, setFailure] = useState<string>();
  const exportAs = async (format: "markdown" | "pdf" | "html") => {
    setFailure(undefined);
    try {
      const file = await cowork.exportPage(
        node.id,
        format === "markdown"
          ? ExportFormat.ExportMarkdown
          : ExportFormat.ExportHTML,
      );
      if (format === "pdf") print(file.content);
      else save(file.name, file.mediaType, file.content);
      close();
    } catch (error) {
      setFailure(message(error, t));
    }
  };
  return (
    <Dialog open onOpenChange={(o) => !o && close()}>
      <DialogContent className="max-w-md gap-3">
        <DialogTitle>
          {t("cowork.exportNamed", { name: node.name })}
        </DialogTitle>
        <DialogDescription className="sr-only">
          {t("cowork.export")}
        </DialogDescription>
        <div className="flex flex-col items-start gap-1">
          {(["markdown", "pdf", "html"] as const).map((format) => (
            <Button
              key={format}
              variant="ghost"
              onClick={() => void exportAs(format)}
            >
              {t(`cowork.export.${format}`)}
            </Button>
          ))}
        </div>
        {failure && (
          <p role="alert" className="text-xs text-danger">
            {failure}
          </p>
        )}
      </DialogContent>
    </Dialog>
  );
}

// What the person's shared copies hold of their limit, and when this PC
// last brought this page's copy in step.
export function CopyUsage({ sharing }: { sharing: PageSharing }) {
  const t = useT();
  const format = useFormat();
  const mib = (bytes: number) => `${(bytes / (1 << 20)).toFixed(1)} MB`;
  return (
    <p className="text-xs text-muted-foreground">
      {t("cowork.shareUsage", {
        used: mib(sharing.bytes),
        limit: mib(sharing.limit),
      })}
      {sharing.syncedAt &&
        ` ${t("cowork.shareSynced", {
          at: format.dateTime(sharing.syncedAt, {
            dateStyle: "medium",
            timeStyle: "short",
          }),
        })}`}
    </p>
  );
}

export function PublishDialog({
  cowork,
  node,
  sharing,
  changed,
  close,
}: {
  cowork: CoworkSpace;
  node: CoworkNode;
  sharing: PageSharing;
  changed: (sharing: PageSharing) => void;
  close: () => void;
}) {
  const t = useT();
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  const [copied, setCopied] = useState(false);
  const act = (work?: (id: string) => Promise<PageSharing>) => {
    if (!work) return;
    setBusy(true);
    setFailure(undefined);
    work(node.id)
      .then(changed, (error) => setFailure(message(error, t)))
      .finally(() => setBusy(false));
  };
  const link = sharing.publicLink;
  return (
    <Dialog open onOpenChange={(o) => !o && close()}>
      <DialogContent className="max-w-md gap-3">
        <DialogTitle>
          {t("cowork.publishTitle", { name: node.name })}
        </DialogTitle>
        <DialogDescription>
          {link ? t("cowork.publishedNote") : t("cowork.publishNote")}
        </DialogDescription>
        {link && (
          <div className="flex items-center gap-2">
            <Input
              readOnly
              aria-label={t("cowork.publicLink")}
              value={link}
              onFocus={(e) => e.target.select()}
            />
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() =>
                void navigator.clipboard
                  ?.writeText(link)
                  .then(() => setCopied(true))
              }
            >
              {copied ? t("cowork.copied") : t("cowork.copyLink")}
            </Button>
          </div>
        )}
        {failure && (
          <p role="alert" className="text-xs text-danger">
            {failure}
          </p>
        )}
        <div className="flex justify-end gap-2">
          <Button type="button" variant="ghost" onClick={close}>
            {t("cowork.done")}
          </Button>
          {link ? (
            <Button
              type="button"
              variant="destructive"
              disabled={busy}
              onClick={() => act(cowork.unpublish)}
            >
              {t("cowork.unpublish")}
            </Button>
          ) : (
            <Button
              type="button"
              disabled={busy}
              onClick={() => act(cowork.publish)}
            >
              {t("cowork.publish")}
            </Button>
          )}
        </div>
      </DialogContent>
    </Dialog>
  );
}

// What is said about a shared page. A personal page has comments only
// while it is shared, on its copy.
export function PageComments({
  cowork,
  node,
  sharing,
  changed,
}: {
  cowork: CoworkSpace;
  node: CoworkNode;
  sharing: PageSharing;
  changed: (sharing: PageSharing) => void;
}) {
  const t = useT();
  const format = useFormat();
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  if (cowork.storage === "pc" && !sharing.shared) return null;
  const comments = sharing.comments ?? [];
  return (
    <section
      aria-label={t("cowork.comments")}
      className="flex flex-col gap-2 border-t pt-4"
    >
      <h2 className="text-sm font-semibold">{t("cowork.comments")}</h2>
      {comments.length === 0 ? (
        <p className="text-sm text-muted-foreground">
          {t("cowork.commentsNone")}
        </p>
      ) : (
        <ul className="flex flex-col gap-2">
          {comments.map((c) => (
            <li key={c.id} className="text-sm">
              <p className="text-xs text-muted-foreground">
                {c.name || c.author} ·{" "}
                {format.dateTime(c.at, {
                  dateStyle: "medium",
                  timeStyle: "short",
                })}
              </p>
              <p className="whitespace-pre-wrap">{c.body}</p>
            </li>
          ))}
        </ul>
      )}
      <form
        className="flex items-end gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          if (!text.trim()) return;
          setBusy(true);
          setFailure(undefined);
          cowork
            .comment(node.id, text.trim())
            .then(
              (answer) => {
                changed(answer);
                setText("");
              },
              (error) => setFailure(message(error, t)),
            )
            .finally(() => setBusy(false));
        }}
      >
        <textarea
          aria-label={t("cowork.commentOn", { name: node.name })}
          value={text}
          rows={2}
          onChange={(e) => setText(e.target.value)}
          className="flex-1 resize-y rounded-md border bg-background px-2 py-1 text-sm"
        />
        <Button type="submit" size="sm" disabled={busy || !text.trim()}>
          {t("cowork.comment")}
        </Button>
      </form>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
    </section>
  );
}
