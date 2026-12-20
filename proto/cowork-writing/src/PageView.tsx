import { Button } from "@garam/design/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@garam/design/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@garam/design/ui/sheet";
import { cn } from "@garam/design/lib/utils";
import {
  BotIcon,
  EyeIcon,
  MessageCircleIcon,
  MoreHorizontalIcon,
} from "lucide-react";
import { useRef, useState } from "react";

import { useApp } from "./app-context";
import { Blocks } from "./Blocks";
import { Collection } from "./Collection";
import { Editable } from "./Editable";
import { ago, useT } from "./i18n";
import { fromMarkdown, toMarkdown } from "./markdown";
import {
  ancestors,
  block,
  BOTS,
  canEdit,
  childrenOf,
  grantsOf,
  ME,
  type Page,
  plain,
  sheetFor,
  type Version,
} from "./model";
import { Face, useName } from "./People";
import { AddProp, PropName, PropValue, ValueText } from "./Props";
import { builtInTemplates } from "./seed";
import { ShareDialog, useShareSummary } from "./Share";
import { useStore } from "./store";

// One page, written where it is read. Its header keeps the few things
// that have no place in the text, always in sight: who changed it and
// when, whether it is saved, who else is here, Share, and one ⋯.
export function PageView({
  page,
  titleRef,
  chatOpen,
  toggleChat,
}: {
  page: Page;
  titleRef: React.RefObject<HTMLDivElement | null>;
  // The page's conversation, shown beside it.
  chatOpen: boolean;
  toggleChat: () => void;
}) {
  const { t, lang } = useT();
  const { state, act, save, retrySave } = useStore();
  const app = useApp();
  const name = useName();
  const [sharing, setSharing] = useState(false);
  const [history, setHistory] = useState(false);
  const [markdown, setMarkdown] = useState(false);
  const role = app.roleOn(page);
  const readOnly = !canEdit(role);
  const sheet = sheetFor(state, page);
  const owner = page.parent;
  const children = childrenOf(state, page.id);
  const gathers = children.length > 0 || !!page.collection;
  const blank =
    page.blocks.length === 1 &&
    page.blocks[0].type === "p" &&
    page.blocks[0].text === "" &&
    children.length === 0 &&
    !page.collection;
  const summary = useShareSummary(page);
  const here = [
    ...(state.presence?.[page.id] ?? []),
    ...page.blocks
      .filter((b) => b.bot?.state === "working")
      .map((b) => b.bot!.who),
  ].filter((who, i, all) => who !== app.viewer && all.indexOf(who) === i);

  // What a reader may still do; making from the page is for those who
  // may edit it.
  // Whom a reader asks for more: a manager the page names, or else
  // the space's owner.
  const { grants } = grantsOf(state, page);
  const manager = grants.find((g) => g.role === "manage")?.who;
  const askWho = manager ? name(manager) : t("owner");
  const more = [
    { id: "history", label: t("history"), run: () => setHistory(true) },
    { id: "markdown", label: t("asMarkdown"), run: () => setMarkdown(true) },
  ];
  if (!readOnly)
    more.push(
      {
        id: "template",
        label: t("saveTemplate"),
        run: () => {
          act.saveTemplate(page.id);
          app.toast(t("savedTemplate"));
        },
      },
      {
        id: "duplicate",
        label: t("duplicate"),
        run: () => app.go(act.duplicate(page.id)),
      },
    );
  const trash = () => {
    act.trash(page.id);
    app.go(page.parent ?? "");
    app.toast(t("deleted"), () => {
      act.restore(page.id);
      app.go(page.id);
    });
  };

  return (
    <div className="group/page flex min-h-full flex-col">
      <header className="sticky top-0 z-20 flex h-12 items-center gap-2 bg-background/90 px-4 backdrop-blur max-md:pl-14 touch:h-14">
        <nav
          aria-label={t("path")}
          className="flex min-w-0 flex-1 items-center gap-1 text-sm text-muted-foreground"
        >
          {ancestors(state, page).map((a) => (
            <span key={a.id} className="flex min-w-0 items-center gap-1">
              <button
                type="button"
                onClick={() => app.go(a.id)}
                className="truncate rounded px-1 hover:bg-muted hover:text-foreground"
              >
                {a.title || t("untitled")}
              </button>
              <span aria-hidden>/</span>
            </span>
          ))}
          <span className="truncate px-1 text-foreground/80">
            {page.title || t("untitled")}
          </span>
        </nav>
        {here.length > 0 && (
          <span
            title={t("hereNow", { who: here.map(name).join(", ") })}
            className="flex -space-x-1.5"
          >
            {here.map((who) => (
              <span key={who} className="rounded-full ring-2 ring-background">
                <Face id={who} size={22} />
              </span>
            ))}
          </span>
        )}
        <span
          role="status"
          className={cn(
            "text-right text-xs",
            save === "failed" ? "text-destructive" : "text-muted-foreground",
          )}
        >
          {t(`save.${save}`)}
          {save === "failed" && (
            <button
              type="button"
              onClick={retrySave}
              className="ml-1.5 underline underline-offset-2"
            >
              {t("save.retry")}
            </button>
          )}
        </span>
        <Button
          variant="ghost"
          size="sm"
          aria-pressed={chatOpen}
          onClick={toggleChat}
          title={t("chat.aboutPage")}
          className={cn("gap-1.5 touch:h-11", chatOpen && "bg-muted")}
        >
          <MessageCircleIcon className="size-4" />
          <span className="tabular-nums">
            {state.chats[page.id]?.length || ""}
          </span>
          <span className="sr-only">{t("chat.aboutPage")}</span>
        </Button>
        <Button
          variant="ghost"
          size="sm"
          onClick={() => setSharing(true)}
          className="gap-1.5 touch:h-11"
        >
          {t("share")}
          <span className="text-xs font-normal text-muted-foreground">
            {summary}
          </span>
        </Button>
        {app.design.menu === "inline" ? (
          <span className="flex items-center gap-1">
            {more.map((m) => (
              <Button key={m.id} variant="ghost" size="sm" onClick={m.run}>
                {m.label}
              </Button>
            ))}
            {!readOnly && (
              <Button
                variant="ghost"
                size="sm"
                onClick={trash}
                className="text-destructive"
              >
                {t("toTrash")}
              </Button>
            )}
          </span>
        ) : (
          <DropdownMenu>
            <DropdownMenuTrigger
              aria-label={t("more")}
              className="flex size-8 items-center justify-center rounded-md text-muted-foreground hover:bg-muted touch:size-11"
            >
              <MoreHorizontalIcon className="size-4" />
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-auto min-w-48">
              {more.map((m) => (
                <DropdownMenuItem key={m.id} onSelect={m.run}>
                  {m.label}
                </DropdownMenuItem>
              ))}
              {!readOnly && (
                <>
                  <DropdownMenuSeparator />
                  <DropdownMenuItem variant="destructive" onSelect={trash}>
                    {t("toTrash")}
                  </DropdownMenuItem>
                </>
              )}
            </DropdownMenuContent>
          </DropdownMenu>
        )}
      </header>

      <article
        className={cn(
          "mx-auto w-full max-w-[45.5rem] px-6 pt-12 pointer:pl-16",
          gathers ? "pb-0" : "pb-40",
        )}
      >
        <Editable
          plain
          ref={titleRef}
          readOnly={readOnly}
          html={page.title}
          label={t("title")}
          placeholder={t("untitled")}
          onChange={(v) => act.setTitle(page.id, v)}
          onKeyDown={(e) => {
            if (e.nativeEvent.isComposing || e.keyCode === 229) return;
            if (e.key === "Enter" || e.key === "ArrowDown") {
              e.preventDefault();
              const first = document.querySelector<HTMLElement>(
                "article [role=textbox][aria-multiline=true]",
              );
              first?.focus();
            }
          }}
          className="screen-title data-[empty=true]:before:content-[attr(data-placeholder)]"
        />
        <p className="mt-2 flex flex-wrap items-center gap-x-2 gap-y-1 text-sm text-muted-foreground">
          {/* Who changed it last opens what changed: the versions. */}
          <button
            type="button"
            onClick={() => setHistory(true)}
            title={t("history")}
            className="-mx-1 inline-flex h-7 items-center gap-1.5 rounded px-1 hover:bg-muted hover:text-foreground touch:h-11"
          >
            <Face id={page.by} size={16} />
            {t("editedBy", { who: name(page.by), when: ago(t, page.at) })}
          </button>
          {readOnly && (
            <span className="inline-flex items-center gap-1 rounded bg-muted px-1.5 py-px text-xs text-foreground/80">
              <EyeIcon className="size-3.5" />
              {t("readOnly", {
                role: role ? t(`role.${role}`) : t("role.none"),
              })}
            </span>
          )}
          {readOnly && (
            <span className="block pt-1 text-xs text-muted-foreground">
              {t("readOnlyWhy", { who: askWho })}
            </span>
          )}
        </p>

        {(sheet.length > 0 || !readOnly) && (
          <dl className="mt-5 grid grid-cols-[9rem_1fr] items-center gap-x-2 gap-y-0.5">
            {sheet.map((d) => (
              <div key={d.id} className="contents">
                <dt>
                  {readOnly ? (
                    <span className="px-1.5 text-sm text-muted-foreground">
                      {d.name}
                    </span>
                  ) : (
                    <PropName owner={owner} def={d} />
                  )}
                </dt>
                <dd>
                  {readOnly ? (
                    <span className="px-1.5 text-sm">
                      <ValueText def={d} value={page.values[d.id] ?? null} />
                    </span>
                  ) : (
                    <PropValue
                      owner={owner}
                      def={d}
                      page={page}
                      empty={t("empty")}
                    />
                  )}
                </dd>
              </div>
            ))}
            {!readOnly && (
              <dd className="col-span-2">
                <AddProp owner={owner} className="-ml-px" />
              </dd>
            )}
          </dl>
        )}

        <div className="mt-6">
          <Blocks page={page} readOnly={readOnly} />
        </div>

        {blank && !readOnly && <Templates page={page} />}
      </article>

      {/* The pages inside take the room a board or a calendar needs,
          wider than the text column above them. */}
      {gathers && (
        <section className="mx-auto w-full max-w-[45.5rem] px-6 pb-40 pointer:pl-16">
          {/* Starts where the text does and takes the room to the
              right of it, which a board or a calendar needs. */}
          <div
            style={{
              width: "calc(100% + max(0px, (100cqw - 45.5rem) / 2 - 1.5rem))",
              maxWidth: "76rem",
            }}
          >
            <Collection page={page} readOnly={readOnly} />
          </div>
        </section>
      )}

      <ShareDialog
        page={page}
        open={sharing}
        close={() => setSharing(false)}
        viewer={app.viewer}
      />
      <History page={page} open={history} close={() => setHistory(false)} />
      <MarkdownView
        page={page}
        open={markdown}
        close={() => setMarkdown(false)}
        readOnly={readOnly}
        lang={lang}
      />
    </div>
  );
}

// An empty page's starting points, in the body where the writing would
// go; the first character typed takes them away.
function Templates({ page }: { page: Page }) {
  const { t, lang } = useT();
  const { state, act } = useStore();
  const all = [...builtInTemplates(t, lang), ...state.templates].slice(0, 4);
  return (
    <div className="mt-6 animate-in duration-150 fade-in-0">
      <button
        type="button"
        onClick={() =>
          act.setBlocks(page.id, [
            {
              ...block("bot", "", ME),
              bot: { who: BOTS[0].id, ask: "", state: "asking" },
            },
          ])
        }
        className="mb-3 flex h-8 items-center gap-2 rounded px-1.5 text-sm text-muted-foreground hover:bg-muted hover:text-foreground touch:h-11"
      >
        <BotIcon className="size-4" />
        {t("block.bot")}
      </button>
      <p className="mb-1 text-sm text-muted-foreground">{t("fromTemplate")}</p>
      <ul className="flex flex-col">
        {all.map((tpl) => (
          <li key={tpl.id}>
            <button
              type="button"
              onClick={() =>
                act.applyTemplate(page.id, {
                  ...tpl,
                  name:
                    typeof tpl.name === "string" ? tpl.name : tpl.name[lang],
                })
              }
              className="h-8 w-full rounded px-1.5 text-left text-sm text-muted-foreground hover:bg-muted hover:text-foreground touch:h-11"
            >
              {typeof tpl.name === "string" ? tpl.name : tpl.name[lang]}
            </button>
          </li>
        ))}
      </ul>
    </div>
  );
}

// A version's lines against the one before it: what it added, what it
// changed and, struck through, what it took out.
function VersionLines({ now, before }: { now: Version; before?: Version }) {
  const { t } = useT();
  const was = new Map((before?.blocks ?? []).map((b) => [b.id, b.text]));
  const kept = new Set(now.blocks.map((b) => b.id));
  const lines: {
    id: string;
    text: string;
    how: "same" | "new" | "changed" | "gone";
  }[] = [];
  now.blocks.forEach((b) => {
    if (!before) lines.push({ id: b.id, text: b.text, how: "same" });
    else if (!was.has(b.id)) lines.push({ id: b.id, text: b.text, how: "new" });
    else
      lines.push({
        id: b.id,
        text: b.text,
        how: was.get(b.id) === b.text ? "same" : "changed",
      });
  });
  for (const b of before?.blocks ?? [])
    if (!kept.has(b.id)) lines.push({ id: b.id, text: b.text, how: "gone" });
  return (
    <ul className="flex flex-col gap-0.5">
      {lines
        .filter((l) => plain(l.text) || l.how !== "same")
        .map((l) => (
          <li
            key={`${l.how}-${l.id}`}
            className={cn(
              "rounded px-1",
              l.how === "new" && "bg-emerald-500/15",
              l.how === "changed" && "bg-amber-500/15",
              l.how === "gone" &&
                "bg-red-500/10 text-muted-foreground line-through",
            )}
          >
            {l.how !== "same" && (
              <span className="sr-only">{t(`history.${l.how}`)} </span>
            )}
            {plain(l.text) || "—"}
          </li>
        ))}
    </ul>
  );
}

// The page's earlier states, newest first, each with who and when; one
// opened can be brought back, which is itself a new state.
function History({
  page,
  open,
  close,
}: {
  page: Page;
  open: boolean;
  close: () => void;
}) {
  const { t } = useT();
  const { state, act } = useStore();
  const app = useApp();
  const name = useName();
  const versions = [...(state.versions[page.id] ?? [])].reverse();
  const [chosen, setChosen] = useState<Version | null>(null);
  const [naming, setNaming] = useState("");
  const shown = chosen ?? versions[0] ?? null;
  const latest = shown === versions[0];
  // Who changed the page after the version shown, whose changes alone
  // can be taken back.
  const since = shown
    ? [
        ...new Set(
          versions.slice(0, versions.indexOf(shown)).flatMap((v) => v.authors),
        ),
      ]
    : [];
  const hasChildren = childrenOf(state, page.id).length > 0;
  const done = (text: string) => {
    setChosen(null);
    close();
    app.toast(text);
  };
  return (
    <Sheet open={open} onOpenChange={(o) => !o && close()}>
      <SheetContent className="w-[26rem] sm:max-w-md">
        <SheetHeader>
          <SheetTitle>{t("history")}</SheetTitle>
          <SheetDescription>{t("historyAbout")}</SheetDescription>
        </SheetHeader>
        <div className="flex min-h-0 flex-1 flex-col gap-3 px-4 pb-4">
          {versions.length === 0 && (
            <p className="text-sm text-muted-foreground">{t("historyNone")}</p>
          )}
          <ul className="flex max-h-64 flex-col overflow-y-auto">
            {versions.map((v, i) => (
              <li key={`${v.at}-${i}`}>
                <button
                  type="button"
                  onClick={() => setChosen(v)}
                  className={cn(
                    "flex min-h-9 w-full items-center gap-2 rounded px-2 py-1 text-left text-sm hover:bg-muted",
                    shown === v && "bg-muted",
                  )}
                >
                  <span className="flex -space-x-1">
                    {v.authors.slice(0, 3).map((a) => (
                      <Face key={a} id={a} size={18} />
                    ))}
                  </span>
                  <span className="min-w-0 flex-1">
                    <span className="block truncate">
                      {v.tag ?? v.authors.map(name).join(", ")}
                    </span>
                    {v.cause && !v.tag && (
                      <span className="block truncate text-xs text-muted-foreground">
                        {v.cause === "restore"
                          ? t("history.restored")
                          : t("history.for", { cause: v.cause })}
                      </span>
                    )}
                  </span>
                  <span className="text-xs text-muted-foreground">
                    {ago(t, v.at)}
                  </span>
                </button>
              </li>
            ))}
          </ul>
          {shown && (
            <>
              <div className="min-h-0 flex-1 overflow-y-auto rounded-md bg-muted/40 p-3 text-sm whitespace-pre-wrap">
                <p className="mb-2 font-semibold">
                  {shown.title || t("untitled")}
                </p>
                <VersionLines
                  now={shown}
                  before={versions[versions.indexOf(shown) + 1]}
                />
              </div>
              <p className="text-xs text-muted-foreground">
                {t("history.legend")}
              </p>
              {latest ? (
                <form
                  className="flex gap-2"
                  onSubmit={(e) => {
                    e.preventDefault();
                    if (!naming.trim()) return;
                    act.tagVersion(page.id, app.viewer, naming.trim());
                    setNaming("");
                  }}
                >
                  <input
                    value={naming}
                    onChange={(e) => setNaming(e.target.value)}
                    placeholder={t("history.namePlaceholder")}
                    aria-label={t("history.name")}
                    className="h-9 min-w-0 flex-1 rounded-md border bg-transparent px-2 text-sm"
                  />
                  <Button type="submit" variant="secondary">
                    {t("history.name")}
                  </Button>
                </form>
              ) : (
                <div className="flex flex-col gap-2">
                  <Button
                    onClick={() => {
                      act.restoreVersion(page.id, shown);
                      done(t("history.restoredToast"));
                    }}
                  >
                    {t("restoreVersion")}
                  </Button>
                  {hasChildren && (
                    <Button
                      variant="secondary"
                      onClick={() => {
                        act.restoreTree(page.id, shown.at);
                        done(t("history.restoredToast"));
                      }}
                    >
                      {t("history.restoreTree")}
                    </Button>
                  )}
                  {since.map((who) => (
                    <Button
                      key={who}
                      variant="ghost"
                      onClick={() => {
                        act.revertAuthor(page.id, who, shown);
                        done(t("history.revertedToast", { who: name(who) }));
                      }}
                    >
                      {t("history.revertAuthor", { who: name(who) })}
                    </Button>
                  ))}
                </div>
              )}
            </>
          )}
        </div>
      </SheetContent>
    </Sheet>
  );
}

// The body as the Markdown text the server keeps: shown, and written
// back into the page when changed, so the mapping can be checked.
function MarkdownView({
  page,
  open,
  close,
  readOnly,
}: {
  page: Page;
  open: boolean;
  close: () => void;
  readOnly: boolean;
  lang: string;
}) {
  const { t } = useT();
  const { state, act } = useStore();
  const text = useRef<HTMLTextAreaElement>(null);
  const titleOf = (id: string) => state.pages[id]?.title || t("untitled");
  return (
    <Dialog open={open} onOpenChange={(o) => !o && close()}>
      <DialogContent className="sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>{t("asMarkdown")}</DialogTitle>
          <DialogDescription>{t("asMarkdownAbout")}</DialogDescription>
        </DialogHeader>
        <textarea
          ref={text}
          readOnly={readOnly}
          defaultValue={toMarkdown(page.blocks, titleOf)}
          aria-label={t("asMarkdown")}
          className="h-80 w-full resize-none rounded-md bg-muted/50 p-3 font-mono text-sm outline-none"
        />
        {!readOnly && (
          <Button
            className="self-end"
            onClick={() => {
              act.setBlocks(
                page.id,
                fromMarkdown(text.current?.value ?? ""),
                ME,
              );
              close();
            }}
          >
            {t("applyMarkdown")}
          </Button>
        )}
      </DialogContent>
    </Dialog>
  );
}
