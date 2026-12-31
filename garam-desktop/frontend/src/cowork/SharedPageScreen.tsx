import { Blocks } from "@garam/design/cowork/blocks/blocks";
import { usePageComments } from "@garam/design/cowork/comments/use-page-comments";
import { fromMarkdown } from "@garam/design/cowork/editor/markdown";
import { CoworkProvider, useEnv } from "@garam/design/cowork/env/env";
import { edited } from "@garam/design/cowork/home/edited";
import type { Page, Role } from "@garam/design/cowork/port/model";
import { Button } from "@garam/design/ui/button";
import { MessageCircleIcon } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import type { SharedPage } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import { ShareRole } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import { RowsLoading } from "../components/Loading";
import {
  type CommentCalls,
  commentPort,
  type ReplyCalls,
} from "../core/comments";
import type { SharedWithMeCalls } from "../core/sharedWithMe";
import { useLanguage, useT } from "../i18n";
import { useRead } from "../lib/useRead";
import { ExportDialog } from "./CoworkShare";
import { SharedPageEdit } from "./SharedPageEdit";

// How often an open copy is read again, as an organization's page is.
const READ_AGAIN_MS = 15_000;

// The comments of the copy a share names, whose page is called by the
// share here: no page of this PC holds them.
const ofShare = (calls: CommentCalls): CommentCalls => ({
  ...calls,
  list: (on, query) => calls.list({ share: on.page }, query),
  add: (on, draft) => calls.add({ share: on.page }, draft),
  change: (on, id, change) => calls.change({ share: on.page }, id, change),
  remove: (on, id) => calls.remove({ share: on.page }, id),
});

// The copy of a personal page another person shared: read, exported,
// commented and, where the share lets it, edited.
export function SharedPageScreen({
  calls,
  comments: commentCalls,
  replies,
  share,
  go,
  gone,
}: {
  calls: SharedWithMeCalls;
  // Absent, the copy draws and takes no comment.
  comments?: CommentCalls;
  replies?: ReplyCalls;
  share: string;
  go: (id: string) => void;
  gone: () => void;
}) {
  const t = useT();
  const { spoken } = useLanguage();
  // The share is over, as against a read that did not get through.
  const [ended, setEnded] = useState(false);
  const read = useCallback(async () => {
    try {
      const answer = await calls.page(share);
      setEnded(false);
      return answer;
    } catch (error) {
      const { cause } = error as { cause?: { status?: number } };
      setEnded(cause?.status === 404);
      throw error;
    }
  }, [calls, share]);
  const page = useRead(read);
  const [exporting, setExporting] = useState(false);
  const [editing, setEditing] = useState(false);
  const { refresh } = page;
  useEffect(() => {
    const timer = setInterval(refresh, READ_AGAIN_MS);
    return () => clearInterval(timer);
  }, [refresh]);
  const exporter = useMemo(() => ({ exportPage: calls.exportPage }), [calls]);
  const by = page.data?.ownerName ?? "";
  const body = page.data?.body ?? "";
  // Made again only as the words change, so that a line keeps its ID
  // from one read to the next.
  const blocks = useMemo(() => fromMarkdown(body, by), [body, by]);
  const lines: Page | undefined = page.data && {
    id: share,
    version: page.data.version,
    parent: null,
    title: page.data.name,
    blocks,
    values: {},
    valueBy: {},
    sheet: [],
    view: "list",
    collection: false,
    order: 0,
    by,
    at: Date.parse(page.data.changedAt),
    ...(page.data.commentsState && {
      commentsState: page.data.commentsState,
    }),
  };
  if (!page.data && !ended) {
    if (!page.failure) return <RowsLoading />;
    return (
      <div className="flex flex-col items-start gap-3 p-6">
        <p role="alert" className="text-xs text-danger">
          {t("cowork.readFailed", { reason: page.failure })}
        </p>
        <Button onClick={page.refresh}>{t("shell.tryAgain")}</Button>
        <Button variant="ghost" onClick={gone}>
          {t("cowork.home")}
        </Button>
      </div>
    );
  }
  const data = page.data;
  const name = data?.name || t("cowork.untitled");
  const mayEdit =
    !ended &&
    (data?.role === ShareRole.RoleEdit || data?.role === ShareRole.RoleManage);
  const save = async (text: string, version: number) => {
    try {
      await calls.change(share, text, version);
    } finally {
      // Refused or not, what the page and the person's right are now.
      refresh();
    }
  };
  return (
    <article className="mx-auto w-full max-w-3xl px-9 py-8">
      {ended || !data || !lines ? (
        <div className="flex flex-col items-start gap-3">
          <p role="alert" className="text-xs text-danger">
            {t("cowork.sharedEnded")}
          </p>
          <Button variant="ghost" onClick={gone}>
            {t("cowork.home")}
          </Button>
        </div>
      ) : (
        <>
          <div className="flex items-start justify-between gap-3">
            <h1 className="page-title break-words">{name}</h1>
            <div className="flex gap-2">
              {mayEdit && (
                <Button variant="outline" onClick={() => setEditing(true)}>
                  {t("cowork.edit")}
                </Button>
              )}
              <Button variant="outline" onClick={() => setExporting(true)}>
                {t("cowork.export")}
              </Button>
            </div>
          </div>
          <p className="mt-1 mb-6 text-xs text-muted-foreground">
            {data.ownerName}{" "}
            {edited(data.changedAt, new Date(), spoken, t("cowork.justNow"))}
          </p>
          {page.failure && (
            <p role="alert" className="mb-3 text-xs text-danger">
              {t("cowork.readFailed", { reason: page.failure })}
            </p>
          )}
          <SharedLines
            page={lines}
            data={data}
            calls={commentCalls}
            replies={replies}
            reread={refresh}
            go={go}
          />
          {exporting && (
            <ExportDialog
              cowork={exporter}
              node={{ id: share, name }}
              close={() => setExporting(false)}
            />
          )}
        </>
      )}
      {editing && data && (
        <SharedPageEdit
          name={name}
          body={ended ? "" : body}
          version={data.version}
          mayEdit={mayEdit}
          ended={ended}
          save={save}
          close={() => setEditing(false)}
        />
      )}
    </article>
  );
}

// The copy's lines, read only, with its comments over them.
function SharedLines({
  page,
  data,
  calls,
  replies,
  reread,
  go,
}: {
  page: Page;
  data: SharedPage;
  calls?: CommentCalls;
  replies?: ReplyCalls;
  reread: () => void;
  go: (id: string) => void;
}) {
  const env = useEnv();
  const t = useT();
  const role = useRef(data.role);
  role.current = data.role;
  const open = useRef<(comment: string) => void>(() => {});
  const [openAt, setOpenAt] = useState<{ comment: string }>();
  open.current = (comment) => setOpenAt({ comment });
  const port = useMemo(
    () =>
      calls &&
      replies && {
        ...commentPort(ofShare(calls), replies, "", (_, comment) =>
          open.current(comment),
        ),
        roleOn: async () => role.current,
      },
    [calls, replies],
  );
  const inner = {
    ...env,
    // Nobody of this PC can be named on another's page.
    people: [],
    find: undefined,
    tasks: undefined,
    comments: port && {
      port,
      t: (word: string, vars?: Record<string, string | number>) =>
        t(`cowork.${word}` as Parameters<typeof t>[0], vars),
    },
  } as typeof env;
  return (
    <CoworkProvider env={inner}>
      <CommentedLines
        page={page}
        role={data.role as Role}
        openAt={openAt}
        reread={reread}
        go={go}
      />
    </CoworkProvider>
  );
}

function CommentedLines({
  page,
  role,
  openAt,
  reread,
  go,
}: {
  page: Page;
  role: Role;
  openAt?: { comment: string };
  reread: () => void;
  go: (id: string) => void;
}) {
  const latest = useRef(page);
  latest.current = page;
  const door = useMemo(
    () => ({
      saved: async () => latest.current,
      reread: async () => reread(),
      openAt,
      // No task is made of a comment on a personal page's copy.
      makesTasks: false,
    }),
    [openAt, reread],
  );
  const pages = useMemo(() => ({ [page.id]: page }), [page]);
  const comments = usePageComments({
    page,
    pages,
    role,
    current: true,
    saved: true,
    door,
    go,
  });
  const lines = (
    <Blocks
      page={page}
      readOnly
      titleOf={() => undefined}
      actions={{
        go,
        setBlocks: () => {},
        setView: () => {},
        createPage: () => "",
        pickPage: () => {},
        focusTitle: () => {},
      }}
      botActions={{
        bots: [],
        ask: () => {},
        takeBack: () => {},
        taskStart: () => undefined,
      }}
    />
  );
  return (
    <>
      {comments && (
        <div className="flex justify-end">
          <Button
            variant="ghost"
            ref={comments.bubbleRef}
            aria-pressed={comments.listOpen}
            aria-label={comments.label}
            title={comments.label}
            onClick={comments.toggleList}
          >
            <MessageCircleIcon aria-hidden className="size-4" />
            <span className="tabular-nums">{comments.open || ""}</span>
          </Button>
        </div>
      )}
      {comments ? comments.over(lines) : lines}
      {comments?.window}
    </>
  );
}
