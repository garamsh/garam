import type { TaskPagesEnv } from "@garam/design/task-pages/env";
import type { Word as TaskWord } from "@garam/design/task-pages/words";
import { useMemo, useState } from "react";

import type { CoworkNode, CoworkSpace } from "../core/coworkCore";
import { useFormat, useLanguage, useT } from "../i18n";
import { message } from "../lib/message";
import { Markdown } from "../components/Markdown";
import { PagePicker } from "../cowork/PagePicker";

// A page of an organization, as a task links one.
const PAGE = /^grn:([^/]+)\/iam\/document\/([^#]+)/;

const DAY = 24 * 60 * 60 * 1000;

// The days from today to the day of `at`, in this PC's time.
const daysFrom = (at: Date) =>
  Math.round(
    (new Date(at).setHours(0, 0, 0, 0) - new Date().setHours(0, 0, 0, 0)) / DAY,
  );

// A page of the person's own, as a task of theirs links one.
const OWN_PAGE = /^page\/([^/]+)$/;

// What the shared task screens ask of this app (ADR-0475), and what is
// drawn beside them while a page is being picked. `org` is empty for
// the person's own space, which links no page.
export function useTaskPagesEnv(
  cowork: CoworkSpace,
  org: string,
  // Absent where no screen opens a page.
  openPage?: (org: string, page: string) => void,
) {
  const t = useT();
  const { spoken } = useLanguage();
  const format = useFormat();
  // What waits on the page being picked.
  const [picking, setPicking] = useState<{
    done: (page?: CoworkNode) => void;
  }>();
  const env = useMemo((): TaskPagesEnv => {
    const near = new Intl.RelativeTimeFormat(spoken, { numeric: "auto" });
    const day = (at: Date) => {
      const from = daysFrom(at);
      if (from === 0 || from === -1) return near.format(from, "day");
      const year = at.getFullYear() !== new Date().getFullYear();
      return format.date(at, {
        year: year ? "numeric" : undefined,
        month: "short",
        day: "numeric",
      });
    };
    return {
      t: (word: TaskWord, values?: Record<string, string>) => t(word, values),
      when: (at: string) => {
        const then = new Date(at);
        return daysFrom(then) === 0
          ? format.time(then, { hour: "2-digit", minute: "2-digit" })
          : day(then);
      },
      // A day is a day here, not an instant of another time zone's.
      due: (due: string) =>
        day(new Date(due.length === 10 ? `${due}T00:00:00` : due)),
      language: spoken,
      why: (error: unknown) => message(error, t),
      words: (text: string) => <Markdown text={text} mentions />,
      openLink: (link: string) => {
        const page = PAGE.exec(link);
        if (page) openPage?.(page[1]!, page[2]!);
        const mine = OWN_PAGE.exec(link);
        if (mine) openPage?.("", mine[1]!);
      },
      pickDocument: org
        ? () =>
            new Promise<{ link: string; title: string } | undefined>((picked) =>
              setPicking({
                done: (page) => {
                  setPicking(undefined);
                  picked(
                    page && {
                      link: `grn:${org}/iam/document/${page.id}`,
                      title: page.name,
                    },
                  );
                },
              }),
            )
        : undefined,
    };
  }, [t, spoken, format, org, openPage]);
  return {
    env,
    picker: picking && <PagePicker cowork={cowork} choose={picking.done} />,
  };
}
