import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@garam/design/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import { cn } from "@garam/design/lib/utils";
import {
  CalendarDaysIcon,
  FileTextIcon,
  KanbanSquareIcon,
  MenuIcon,
  MoreHorizontalIcon,
  TableIcon,
  Trash2Icon,
} from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import { type AppApi, AppContext } from "./app-context";
import { type Design, loadDesign, saveDesign } from "./design";
import { type Lang, LangContext, translator, useT } from "./i18n";
import {
  block,
  canEdit,
  childrenOf,
  ME,
  PEOPLE,
  type Role,
  roleOf,
  ROLES,
  type ViewType,
} from "./model";
import { FormatBubble } from "./FormatBubble";
import { PageView } from "./PageView";
import { fileBlock } from "./Media";
import { Palette, type PaletteCommand } from "./Palette";
import { useName } from "./People";
import { askBot } from "./BotBlock";
import { Boundary } from "./Boundary";
import { BotsScreen } from "./Bots";
import { ChatScreen, Thread } from "./Chat";
import { InboxScreen } from "./Inbox";
import { VIEW_KEYS, VIEWS } from "./keys";
import { type Screen, Sidebar } from "./Sidebar";
import { Shut } from "./Shut";
import { StoreProvider, useStore } from "./store";

const pageFromHash = () => location.hash.match(/^#\/p\/(.+)$/)?.[1] ?? null;
const screenFromHash = (): Screen => {
  const named = location.hash.match(/^#\/(chat|inbox|bots)$/)?.[1];
  return (named as Screen | undefined) ?? "cowork";
};

// The role the whole screen is shown with when the address names one
// (`?role=view`), to try what a reader sees without signing in as one.
const forcedRoleOf = (): Role | null => {
  const asked = new URLSearchParams(location.search).get("role");
  return (ROLES as readonly string[]).includes(asked ?? "")
    ? (asked as Role)
    : null;
};

export function App({
  lang,
  setLang,
}: {
  lang: Lang;
  setLang: (l: Lang) => void;
}) {
  const t = useMemo(() => translator(lang), [lang]);
  const value = useMemo(() => ({ lang, t }), [lang, t]);
  return (
    <LangContext.Provider value={value}>
      <StoreProvider t={t} lang={lang}>
        <Shell setLang={setLang} />
      </StoreProvider>
    </LangContext.Provider>
  );
}

interface Toast {
  id: number;
  text: string;
  undo?: () => void;
}

function Shell({ setLang }: { setLang: (l: Lang) => void }) {
  const { t, lang } = useT();
  const { state, act, reset, restore, undo, redo } = useStore();
  const name = useName();
  const [design, setDesignState] = useState<Design>(loadDesign);
  const [current, setCurrent] = useState<string | null>(pageFromHash);
  const [screen, setScreen] = useState<Screen>(screenFromHash);
  const [chatOpen, setChatOpen] = useState(false);
  const [navOpen, setNavOpen] = useState(false);
  const navButton = useRef<HTMLButtonElement>(null);
  // Escape closes the folded column and gives the focus back to its
  // button, unless a menu or a window above it takes the key first.
  useEffect(() => {
    if (!navOpen) return;
    const keys = (e: KeyboardEvent) => {
      if (e.key !== "Escape" || e.defaultPrevented) return;
      if (document.querySelector("[role=menu], [role=dialog]")) return;
      setNavOpen(false);
      navButton.current?.focus();
    };
    addEventListener("keydown", keys);
    return () => removeEventListener("keydown", keys);
  }, [navOpen]);
  const [palette, setPalette] = useState<{
    picking?: (p: string | { title: string }) => void;
    start?: string;
  } | null>(null);
  const [toasts, setToasts] = useState<Toast[]>([]);
  const [choosing, setChoosing] = useState<{
    parent: string | null;
    title?: string;
  } | null>(null);
  const [viewer, setViewer] = useState("me");
  const forcedRole = useMemo(forcedRoleOf, []);
  const titleRef = useRef<HTMLDivElement | null>(null);
  const fileInput = useRef<HTMLInputElement | null>(null);

  const setDesign = (next: Design) => {
    setDesignState(next);
    saveDesign(next);
  };

  useEffect(() => {
    const follow = () => {
      setScreen(screenFromHash());
      const id = pageFromHash();
      if (id) setCurrent(id);
    };
    addEventListener("hashchange", follow);
    return () => removeEventListener("hashchange", follow);
  }, []);

  const roots = childrenOf(state, null);
  const page =
    current && state.pages[current] && !state.pages[current].trashed
      ? state.pages[current]
      : roots[0];
  const shownPage = screen === "cowork" ? page?.id : undefined;

  const go = useCallback((id: string) => {
    location.hash = id ? `/p/${id}` : "";
    setCurrent(id || null);
    setScreen("cowork");
    setNavOpen(false);
  }, []);
  const goScreen = useCallback(
    (to: Screen) => {
      if (to === "cowork") go(page?.id ?? "");
      else {
        location.hash = `/${to}`;
        setScreen(to);
        setNavOpen(false);
      }
    },
    [go, page?.id],
  );

  const toast = useCallback((text: string, undoIt?: () => void) => {
    const id = Date.now() + Math.random();
    setToasts((all) => [...all, { id, text, undo: undoIt }]);
    setTimeout(() => setToasts((all) => all.filter((x) => x.id !== id)), 6000);
  }, []);

  // A page made where it is asked for: at once, and opened with the
  // caret in its title. Where the design asks for a kind first, the
  // chooser comes between.
  const make = useCallback(
    (parent: string | null, title = "", view?: ViewType) => {
      const id = act.createPage(
        parent,
        view ? { title, view, collection: true } : { title },
      );
      go(id);
      requestAnimationFrame(() => titleRef.current?.focus());
    },
    [act, go],
  );
  const newPage = useCallback(
    (parent: string | null, title?: string) => {
      if (design.create === "typed") setChoosing({ parent, title });
      else make(parent, title);
    },
    [design.create, make],
  );

  const api: AppApi = useMemo(
    () => ({
      design,
      go,
      focusTitle: () => titleRef.current?.focus(),
      newPage,
      pickPage: (then) => setPalette({ picking: then }),
      toast,
      viewer,
      roleOn: (p) => forcedRole ?? roleOf(state, p, viewer),
      askBot: (pageId, who, ask) => askBot(act, pageId, who, ask, lang),
      openChat: () => setChatOpen(true),
    }),
    [design, go, newPage, toast, viewer, act, lang, forcedRole, state],
  );

  useEffect(() => {
    const keys = (e: KeyboardEvent) => {
      const mod = e.ctrlKey || e.metaKey;
      if (mod && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setPalette((p) => (p ? null : {}));
        return;
      }
      const field = (e.target as HTMLElement).closest?.("input, textarea");
      if (!mod || field) return;
      const z = e.key.toLowerCase() === "z";
      const y = e.key.toLowerCase() === "y";
      if (!z && !y) return;
      // Takes back the person's own changes to the page shown, and no
      // one else's; a bot's task goes back by its version.
      e.preventDefault();
      if (!shownPage) return;
      if ((z && e.shiftKey) || y) redo(shownPage);
      else undo(shownPage);
    };
    addEventListener("keydown", keys, true);
    return () => removeEventListener("keydown", keys, true);
  }, [undo, redo, shownPage]);

  const commands: PaletteCommand[] = [
    ...(page
      ? VIEWS.map((v, i) => ({
          id: `view-${v}`,
          label: t("viewAs", { view: t(`view.${v}`) }),
          shortcut: VIEW_KEYS[i],
          run: () => act.setView(page.id, v),
        }))
      : []),
    ...(page
      ? [
          {
            id: "bot",
            label: t("block.bot"),
            run: () =>
              act.setBlocks(page.id, [
                ...page.blocks,
                {
                  id: `b-${Date.now()}`,
                  type: "bot" as const,
                  text: "",
                  by: "me",
                  bot: { who: "loa", ask: "", state: "asking" as const },
                },
              ]),
          },
          ...(canEdit(api.roleOn(page))
            ? [
                {
                  id: "canvas",
                  label: t("cmd.canvas"),
                  run: () =>
                    act.setBlocks(page.id, [
                      ...page.blocks,
                      block("canvas", "", ME, { strokes: [] }),
                      block("p"),
                    ]),
                },
                {
                  id: "file",
                  label: t("cmd.file"),
                  run: () => fileInput.current?.click(),
                },
              ]
            : []),
          {
            id: "template",
            label: t("saveTemplate"),
            run: () => {
              act.saveTemplate(page.id);
              toast(t("savedTemplate"));
            },
          },
        ]
      : []),
    ...state.templates.map((tpl) => ({
      id: `tpl-${tpl.id}`,
      label: `${t("fromTemplate")}: ${typeof tpl.name === "string" ? tpl.name : tpl.name[lang]}`,
      run: () => {
        const id = act.createPage(page?.parent ?? null);
        act.applyTemplate(id, tpl);
        go(id);
      },
    })),
    ...(shownPage
      ? [
          {
            id: "undo",
            label: t("undo"),
            shortcut: "Ctrl Z",
            run: () => undo(shownPage),
          },
        ]
      : []),
    {
      id: "room",
      label: t("chat.newRoom"),
      run: () => {
        act.makeRoom(t("chat.newRoomName"));
        goScreen("chat");
      },
    },
    {
      id: "lang",
      label: t("language"),
      run: () => setLang(lang === "ko" ? "en" : "ko"),
    },
  ];

  return (
    <AppContext.Provider value={api}>
      <input
        ref={fileInput}
        type="file"
        multiple
        hidden
        onChange={async (e) => {
          const files = [...(e.target.files ?? [])];
          e.target.value = "";
          if (!page || !files.length) return;
          const made = await Promise.all(files.map(fileBlock));
          act.setBlocks(page.id, [...page.blocks, ...made]);
        }}
      />
      <div className="flex h-dvh overflow-hidden bg-background text-foreground">
        {/* The first Tab goes past the column straight to the writing. */}
        <a
          href="#content"
          onClick={(e) => {
            e.preventDefault();
            const to =
              titleRef.current ??
              document.querySelector<HTMLElement>("main h1, main [tabindex]");
            to?.focus();
          }}
          className="fixed top-2 left-2 z-50 -translate-y-20 rounded-md bg-popover px-3 py-2 text-sm shadow-md focus-visible:translate-y-0 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          {t("skipToContent")}
        </a>
        {/* Under 768 pixels the column folds away behind one button and
            slides over the screen when opened. */}
        <button
          type="button"
          aria-label={t("menu")}
          ref={navButton}
          data-nav-button
          aria-expanded={navOpen}
          onClick={() => setNavOpen(true)}
          className="fixed top-0.5 left-0.5 z-30 flex size-11 items-center justify-center rounded-md text-muted-foreground hover:bg-muted md:hidden"
        >
          <MenuIcon className="size-5" />
        </button>
        {navOpen && (
          <div
            aria-hidden
            onClick={() => setNavOpen(false)}
            className="fixed inset-0 z-30 bg-black/40 md:hidden"
          />
        )}
        <div
          className={cn(
            "h-full max-md:fixed max-md:inset-y-0 max-md:left-0 max-md:z-40 max-md:shadow-xl max-md:transition-transform max-md:duration-200",
            !navOpen && "max-md:invisible max-md:-translate-x-full",
          )}
        >
          <Sidebar
            screen={screen}
            goScreen={goScreen}
            current={screen === "cowork" ? (page?.id ?? null) : null}
            openPalette={() => setPalette({})}
            footer={
              <DropdownMenu>
                <DropdownMenuTrigger
                  aria-label={t("more")}
                  className="flex size-8 items-center justify-center rounded-md text-muted-foreground hover:bg-sidebar-accent/60 touch:size-11"
                >
                  <MoreHorizontalIcon className="size-4" />
                </DropdownMenuTrigger>
                <DropdownMenuContent
                  align="end"
                  side="top"
                  className="w-auto min-w-64"
                >
                  <DropdownMenuItem
                    onSelect={() => setLang(lang === "ko" ? "en" : "ko")}
                  >
                    {t("language")}
                  </DropdownMenuItem>
                  <DropdownMenuSub>
                    <DropdownMenuSubTrigger>
                      {t("viewAsPerson")}
                    </DropdownMenuSubTrigger>
                    <DropdownMenuSubContent>
                      {PEOPLE.map((p) => (
                        <DropdownMenuCheckboxItem
                          key={p.id}
                          checked={viewer === p.id}
                          onSelect={() => setViewer(p.id)}
                        >
                          {name(p.id)}
                        </DropdownMenuCheckboxItem>
                      ))}
                    </DropdownMenuSubContent>
                  </DropdownMenuSub>
                  <DropdownMenuSub>
                    <DropdownMenuSubTrigger>
                      {t("orgDefaultRole")}
                    </DropdownMenuSubTrigger>
                    <DropdownMenuSubContent>
                      {ROLES.map((r) => (
                        <DropdownMenuCheckboxItem
                          key={r}
                          checked={state.orgDefault === r}
                          onSelect={() => act.setOrgDefault(r)}
                        >
                          {t(`role.${r}`)}
                        </DropdownMenuCheckboxItem>
                      ))}
                    </DropdownMenuSubContent>
                  </DropdownMenuSub>
                  <DropdownMenuSub>
                    <DropdownMenuSubTrigger>
                      {t("designChoices")}
                    </DropdownMenuSubTrigger>
                    <DropdownMenuSubContent className="min-w-64">
                      <DropdownMenuLabel className="text-xs text-muted-foreground">
                        {t("designChoicesAbout")}
                      </DropdownMenuLabel>
                      {(
                        [
                          ["chrome", "hover", "always"],
                          ["menu", "one", "inline"],
                          ["create", "one", "typed"],
                        ] as const
                      ).map(([key, a, b]) => (
                        <div key={key}>
                          {[a, b].map((v) => (
                            <DropdownMenuCheckboxItem
                              key={v}
                              checked={design[key] === v}
                              onSelect={(e) => {
                                e.preventDefault();
                                setDesign({ ...design, [key]: v });
                              }}
                            >
                              {t(`design.${key}.${v}` as "design.chrome.hover")}
                            </DropdownMenuCheckboxItem>
                          ))}
                        </div>
                      ))}
                    </DropdownMenuSubContent>
                  </DropdownMenuSub>
                  <DropdownMenuSeparator />
                  <DropdownMenuItem
                    onSelect={() => setPalette({ start: t("trash") })}
                  >
                    <Trash2Icon />
                    {t("trash")}
                  </DropdownMenuItem>
                  <DropdownMenuItem
                    onSelect={() => {
                      const before = reset();
                      toast(t("resetDone"), () => restore(before));
                    }}
                  >
                    {t("resetSample")}
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            }
          />
        </div>
        <main className="@container min-w-0 flex-1 overflow-x-hidden overflow-y-auto">
          {viewer !== "me" && (
            <p className="bg-amber-500/12 px-4 py-1.5 text-center text-sm">
              {t("viewingAs", { who: name(viewer) })}{" "}
              <button
                type="button"
                onClick={() => setViewer("me")}
                className="underline underline-offset-2"
              >
                {t("viewAsMe")}
              </button>
            </p>
          )}
          <Boundary at={`${screen}:${page?.id ?? ""}`}>
            {screen === "chat" ? (
              <ChatScreen />
            ) : screen === "inbox" ? (
              <InboxScreen />
            ) : screen === "bots" ? (
              <BotsScreen />
            ) : page ? (
              <PageView
                key={page.id}
                page={page}
                titleRef={titleRef}
                chatOpen={chatOpen}
                toggleChat={() => setChatOpen((o) => !o)}
              />
            ) : (
              <div className="flex h-full items-center justify-center">
                <button
                  type="button"
                  onClick={() => newPage(null)}
                  className="text-muted-foreground hover:text-foreground"
                >
                  + {t("newPage")}
                </button>
              </div>
            )}
          </Boundary>
        </main>
        {screen === "cowork" && page && chatOpen && (
          <aside className="w-80 shrink-0 animate-in border-l bg-background duration-150 fade-in-0 max-lg:fixed max-lg:inset-y-0 max-lg:right-0 max-lg:z-40 max-lg:w-[min(20rem,100vw)] max-lg:shadow-xl">
            <Boundary at={page.id}>
              <Thread pageId={page.id} close={() => setChatOpen(false)} />
            </Boundary>
          </aside>
        )}
      </div>

      {palette && (
        <Palette
          open
          picking={!!palette.picking}
          start={palette.start}
          close={() => setPalette(null)}
          go={(id) => {
            go(id);
            requestAnimationFrame(() =>
              requestAnimationFrame(() => titleRef.current?.focus()),
            );
          }}
          pick={(p) => palette.picking?.(p)}
          make={(title) => newPage(page?.parent ?? null, title)}
          commands={commands}
        />
      )}

      <FormatBubble />

      <KindChooser
        open={!!choosing}
        close={() => setChoosing(null)}
        choose={(view) => {
          const asked = choosing;
          setChoosing(null);
          if (asked) make(asked.parent, asked.title, view);
        }}
      />

      <div
        aria-live="polite"
        className="pointer-events-none fixed inset-x-0 bottom-5 z-50 flex flex-col items-center gap-2"
      >
        {toasts.map((x) => (
          <div
            key={x.id}
            className="pointer-events-auto flex animate-in items-center gap-3 rounded-lg bg-foreground px-4 py-2 text-sm text-background shadow-lg duration-150 fade-in-0 slide-in-from-bottom-2"
          >
            {x.text}
            {x.undo && (
              <button
                type="button"
                onClick={() => {
                  x.undo?.();
                  setToasts((all) => all.filter((y) => y.id !== x.id));
                }}
                className="-my-1 -mr-2 inline-flex min-h-7 items-center rounded px-2 font-semibold underline-offset-2 hover:underline touch:min-h-11 touch:px-3"
              >
                {t("undo")}
              </button>
            )}
          </div>
        ))}
      </div>
    </AppContext.Provider>
  );
}

// The "kind first" choice, offered only where the design asks for it:
// a page, or a page shown as a table, a board or a calendar. The kinds
// that are not pages say where they are made instead.
function KindChooser({
  open,
  close,
  choose,
}: {
  open: boolean;
  close: () => void;
  choose: (view?: ViewType) => void;
}) {
  const { t } = useT();
  const kinds: [ViewType | undefined, typeof FileTextIcon, string][] = [
    [undefined, FileTextIcon, t("newPage")],
    ["table", TableIcon, t("view.table")],
    ["board", KanbanSquareIcon, t("view.board")],
    ["calendar", CalendarDaysIcon, t("view.calendar")],
  ];
  return (
    <Dialog open={open} onOpenChange={(o) => !o && close()}>
      <DialogContent className="sm:max-w-sm" showCloseButton={false}>
        <Shut />
        <DialogHeader>
          <DialogTitle>{t("chooseKind")}</DialogTitle>
          <DialogDescription className="sr-only">
            {t("chooseKind")}
          </DialogDescription>
        </DialogHeader>
        <div className="flex flex-col">
          {kinds.map(([view, Icon, label], i) => (
            <button
              key={label}
              type="button"
              autoFocus={i === 0}
              onClick={() => choose(view)}
              className={cn(
                "flex h-10 items-center gap-3 rounded-md px-2 text-left hover:bg-muted focus-visible:bg-muted focus-visible:outline-none",
              )}
            >
              <Icon className="size-4 text-muted-foreground" />
              {label}
            </button>
          ))}
        </div>
        <ul className="border-t pt-3 text-sm text-muted-foreground">
          <li>{t("elsewhere.room")}</li>
          <li>{t("elsewhere.file")}</li>
          <li>{t("elsewhere.canvas")}</li>
        </ul>
      </DialogContent>
    </Dialog>
  );
}
