import { Button } from "@garam/design/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@garam/design/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import { Input } from "@garam/design/ui/input";
import { EllipsisIcon, XIcon } from "lucide-react";
import { useState } from "react";

import {
  type CoworkNode,
  type CoworkSpace,
  ExportFormat,
  MEMORY,
  NodeType,
  type PageSharing,
  ShareRole,
  type ShareDraft,
  TRASH,
} from "./cowork";
import { AskDialog } from "./CoworkAsk";
import { useFormat, useT } from "./i18n";
import { message } from "./message";

// A page's Share, Publish and Export (mockup 14, screen 09; ADR-0299):
// a page, a schedule or a to-do outside the trash and the bots' memory
// is shared with people and bots, an organization's is published at a
// public link, and any is exported to Markdown, PDF or HTML.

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

const input =
  "h-8 rounded-md border bg-background px-2 text-sm disabled:opacity-50";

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

export function PageActions({
  cowork,
  node,
  sharing,
  changed,
}: {
  cowork: CoworkSpace;
  node: CoworkNode;
  // Absent until read, or where it could not be read.
  sharing?: PageSharing;
  changed: (sharing: PageSharing) => void;
}) {
  const t = useT();
  const [open, setOpen] = useState<"share" | "publish" | "ask">();
  const [failure, setFailure] = useState<string>();
  const [asked, setAsked] = useState<string>();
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
    } catch (error) {
      setFailure(message(error, t));
    }
  };
  return (
    <div className="flex flex-col items-end gap-1">
      <div className="flex items-center gap-2">
        {askable(node) && cowork.askBot && (
          <Button
            size="sm"
            variant="outline"
            onClick={() => {
              setAsked(undefined);
              setOpen("ask");
            }}
          >
            {t("cowork.ask")}
          </Button>
        )}
        {shareable(node) && (
          <Button
            size="sm"
            variant="outline"
            disabled={!sharing}
            onClick={() => setOpen("share")}
          >
            {t("cowork.share")}
          </Button>
        )}
        {shareable(node) && cowork.publish && (
          <Button
            size="sm"
            variant="outline"
            disabled={!sharing}
            onClick={() => setOpen("publish")}
          >
            {sharing?.publicLink ? t("cowork.published") : t("cowork.publish")}
          </Button>
        )}
        <DropdownMenu>
          <DropdownMenuTrigger
            aria-label={t("cowork.exportNamed", { name: node.name })}
            title={t("cowork.exportNamed", { name: node.name })}
            className="grid size-8 place-items-center rounded-md hover:bg-accent"
          >
            <EllipsisIcon aria-hidden className="size-4" />
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuLabel>{t("cowork.export")}</DropdownMenuLabel>
            <DropdownMenuItem onSelect={() => void exportAs("markdown")}>
              {t("cowork.export.markdown")}
            </DropdownMenuItem>
            <DropdownMenuItem onSelect={() => void exportAs("pdf")}>
              {t("cowork.export.pdf")}
            </DropdownMenuItem>
            <DropdownMenuItem onSelect={() => void exportAs("html")}>
              {t("cowork.export.html")}
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      {asked && (
        <p role="status" className="text-xs text-muted-foreground">
          {asked}
        </p>
      )}
      {open === "ask" && (
        <AskDialog
          cowork={cowork}
          node={node}
          sent={(bot) =>
            setAsked(t("cowork.asked", { name: bot.name || bot.id }))
          }
          close={() => setOpen(undefined)}
        />
      )}
      {open === "share" && sharing && (
        <ShareDialog
          cowork={cowork}
          node={node}
          sharing={sharing}
          changed={changed}
          close={() => setOpen(undefined)}
        />
      )}
      {open === "publish" && sharing && cowork.publish && (
        <PublishDialog
          cowork={cowork}
          node={node}
          sharing={sharing}
          changed={changed}
          close={() => setOpen(undefined)}
        />
      )}
    </div>
  );
}

function ShareDialog({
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
  const recipients = sharing.recipients ?? [];
  const [drafts, setDrafts] = useState<ShareDraft[]>(
    (sharing.shares ?? []).map((s) => ({
      recipient: s.recipient,
      role: s.role,
    })),
  );
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  const nameOf = (id: string) =>
    recipients.find((r) => r.id === id)?.name ||
    sharing.shares?.find((s) => s.recipient === id)?.name ||
    id;
  const others = recipients.filter(
    (r) => !drafts.some((d) => d.recipient === r.id),
  );
  const personal = cowork.storage === "pc";
  return (
    <Dialog open onOpenChange={(o) => !o && close()}>
      <DialogContent className="max-w-md gap-3">
        <DialogTitle>{t("cowork.shareTitle", { name: node.name })}</DialogTitle>
        <DialogDescription>
          {personal ? t("cowork.shareCopy") : t("cowork.shareOrg")}
        </DialogDescription>
        <form
          className="flex flex-col gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            setBusy(true);
            setFailure(undefined);
            cowork
              .setShares(node.id, drafts)
              .then(
                (answer) => {
                  changed(answer);
                  close();
                },
                (error) => setFailure(message(error, t)),
              )
              .finally(() => setBusy(false));
          }}
        >
          {drafts.length === 0 ? (
            <p className="text-sm text-muted-foreground">
              {t("cowork.shareNone")}
            </p>
          ) : (
            <ul
              aria-label={t("cowork.sharedWith")}
              className="flex flex-col gap-1"
            >
              {drafts.map((d) => (
                <li
                  key={d.recipient}
                  className="flex items-center gap-2 text-sm"
                >
                  <span className="flex-1 truncate">{nameOf(d.recipient)}</span>
                  <select
                    aria-label={t("cowork.shareRole", {
                      name: nameOf(d.recipient),
                    })}
                    value={d.role || ShareRole.RoleComment}
                    onChange={(e) =>
                      setDrafts((was) =>
                        was.map((one) =>
                          one.recipient === d.recipient
                            ? { ...one, role: e.target.value as ShareRole }
                            : one,
                        ),
                      )
                    }
                    className={input}
                  >
                    <option value={ShareRole.RoleComment}>
                      {t("cowork.shareRole.comment")}
                    </option>
                    <option value={ShareRole.RoleEdit}>
                      {t("cowork.shareRole.edit")}
                    </option>
                  </select>
                  <button
                    type="button"
                    aria-label={t("cowork.shareRemove", {
                      name: nameOf(d.recipient),
                    })}
                    onClick={() =>
                      setDrafts((was) =>
                        was.filter((one) => one.recipient !== d.recipient),
                      )
                    }
                    className="grid size-6 place-items-center rounded hover:bg-accent"
                  >
                    <XIcon aria-hidden className="size-3" />
                  </button>
                </li>
              ))}
            </ul>
          )}
          {others.length > 0 && (
            <select
              aria-label={t("cowork.shareAdd")}
              value=""
              onChange={(e) =>
                e.target.value &&
                setDrafts((was) => [
                  ...was,
                  { recipient: e.target.value, role: ShareRole.RoleComment },
                ])
              }
              className={input}
            >
              <option value="">{t("cowork.shareAdd")}</option>
              {others.map((r) => (
                <option key={r.id} value={r.id}>
                  {r.org ? `${r.name} · ${r.org}` : r.name}
                </option>
              ))}
            </select>
          )}
          {personal && <CopyUsage sharing={sharing} />}
          {failure && (
            <p role="alert" className="text-xs text-danger">
              {failure}
            </p>
          )}
          <div className="flex justify-end gap-2">
            <Button type="button" variant="ghost" onClick={close}>
              {t("cowork.cancel")}
            </Button>
            <Button type="submit" disabled={busy}>
              {t("cowork.save")}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}

// What the person's shared copies hold of their limit, and when this PC
// last brought this page's copy in step.
function CopyUsage({ sharing }: { sharing: PageSharing }) {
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

function PublishDialog({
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
