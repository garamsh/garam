import { Button } from "@garam/design/ui/button";
import { XIcon } from "lucide-react";

import { useApp } from "./app-context";
import { ago, useT } from "./i18n";
import { plain } from "./model";
import { Face, useName } from "./People";
import { useStore } from "./store";

// What came to the person. Each line has one thing to do with it: an
// item about a page opens the page, any other becomes one, at the top
// of Cowork, where it can be dragged under another later.
export function InboxScreen() {
  const { t } = useT();
  const { state, act } = useStore();
  const app = useApp();
  const name = useName();

  // One line of the page an item is about: its first written line.
  const preview = (id?: string) =>
    (id ? state.pages[id]?.blocks : [])
      ?.map((b) => plain(b.text).trim())
      .find(Boolean);
  return (
    <div className="mx-auto w-full max-w-[40.5rem] px-6 pt-24 pb-24 max-md:pt-14 pointer:pl-16">
      <h1 className="screen-title pb-4">{t("menu.inbox")}</h1>
      {state.inbox.length === 0 ? (
        <p className="text-sm text-muted-foreground">{t("inbox.empty")}</p>
      ) : (
        <ul className="flex flex-col">
          {state.inbox.map((item) => (
            <li
              key={item.id}
              className="group/row flex items-center gap-3 rounded-md py-2.5 pr-1"
            >
              <Face id={item.from} size={28} />
              <div className="min-w-0 flex-1">
                <p className="truncate text-page">{item.text}</p>
                <p className="text-xs text-muted-foreground">
                  {name(item.from)} · {ago(t, item.at)}
                </p>
                {preview(item.page) && (
                  <p className="truncate text-sm text-muted-foreground">
                    {preview(item.page)}
                  </p>
                )}
              </div>
              {item.page ? (
                <Button
                  variant="ghost"
                  size="sm"
                  className="touch:h-11"
                  onClick={() => {
                    act.dismiss(item.id);
                    app.go(item.page!);
                  }}
                >
                  {t("open")}
                </Button>
              ) : (
                <Button
                  variant="ghost"
                  size="sm"
                  className="touch:h-11"
                  onClick={() => {
                    const id = act.inboxToPage(
                      item.id,
                      t("inbox.intro", { who: name(item.from) }),
                    );
                    app.go(id);
                    app.openChat(id);
                  }}
                >
                  {t("inbox.toPage")}
                </Button>
              )}
              <button
                type="button"
                aria-label={t("inbox.done")}
                title={t("inbox.done")}
                onClick={() => {
                  act.dismiss(item.id);
                  app.toast(t("inbox.doneToast"), () => act.restoreInbox(item));
                }}
                className="flex size-8 items-center justify-center rounded-md text-muted-foreground hover:bg-muted touch:size-11"
              >
                <XIcon className="size-4" />
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
