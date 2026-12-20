import { useApp } from "./app-context";
import { ago, useT } from "./i18n";
import { BOTS, type Page, type State } from "./model";
import { Face, useName } from "./People";
import { useStore } from "./store";

// The pages a bot wrote in or changed a value of, the latest first.
function workOf(state: State, bot: string): Page[] {
  return Object.values(state.pages)
    .filter(
      (p) =>
        !p.trashed &&
        (p.blocks.some((b) => b.by === bot || b.bot?.who === bot) ||
          Object.values(p.valueBy).includes(bot)),
    )
    .sort((a, b) => b.at - a.at);
}

// The bots as colleagues: what each is doing now and the pages it
// worked on last, each a click away.
export function BotsScreen() {
  const { t } = useT();
  const { state } = useStore();
  const app = useApp();
  const name = useName();

  return (
    <div className="mx-auto w-full max-w-[44rem] px-6 pt-6 pb-24">
      <h1 className="screen-title pb-4">{t("menu.bots")}</h1>
      <ul className="flex flex-col gap-6">
        {BOTS.map((bot) => {
          const work = workOf(state, bot.id);
          const now = Object.values(state.pages).find((p) =>
            p.blocks.some(
              (b) => b.bot?.who === bot.id && b.bot.state === "working",
            ),
          );
          return (
            <li key={bot.id} className="flex gap-3">
              <Face id={bot.id} size={40} />
              <div className="min-w-0 flex-1">
                <p className="font-medium">{name(bot.id)}</p>
                <p className="text-sm text-muted-foreground">
                  {now
                    ? t("bots.workingOn", { page: now.title || t("untitled") })
                    : t("bots.idle")}
                </p>
                {work.length > 0 && (
                  <ul className="mt-2 flex flex-col">
                    {work.slice(0, 4).map((p) => (
                      <li key={p.id}>
                        <button
                          type="button"
                          onClick={() => app.go(p.id)}
                          className="flex w-full items-center gap-2 rounded-md px-1.5 py-1 text-left text-sm hover:bg-muted"
                        >
                          <span className="min-w-0 flex-1 truncate">
                            {p.title || t("untitled")}
                          </span>
                          <span className="text-xs text-muted-foreground">
                            {ago(t, p.at)}
                          </span>
                        </button>
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            </li>
          );
        })}
      </ul>
    </div>
  );
}
