import { PAGE_TAB, PAGE_TABS } from "@garam/design/components/page-tabs";
import { ScreenHead } from "@garam/design/components/screen-head";
import { Tabs, TabsList, TabsTrigger } from "@garam/design/ui/tabs";
import type { ReactNode } from "react";

import type { Word } from "../messages.en";
import { useT } from "../i18n";

// What a tab of a frame's screen draws at its top: the screen's name,
// what the tab offers beside it, and the tabs. A tab that draws a screen
// of its own, as one bot's or one team's, leaves it out.
export type Head = (action?: ReactNode) => ReactNode;

// The head of a screen of the frame, over the view each tab is.
export function head<View extends string>({
  title,
  tabs,
  current,
  pick,
}: {
  title: Word;
  tabs: readonly { view: View; label: Word }[];
  current: View;
  pick: (view: View) => void;
}): Head {
  return (action) => (
    <FrameHead
      title={title}
      tabs={tabs}
      current={current}
      pick={pick}
      action={action}
    />
  );
}

function FrameHead<View extends string>({
  title,
  tabs,
  current,
  pick,
  action,
}: {
  title: Word;
  tabs: readonly { view: View; label: Word }[];
  current: View;
  pick: (view: View) => void;
  action?: ReactNode;
}) {
  const t = useT();
  return (
    <div className="flex shrink-0 flex-col gap-3 px-6 pt-6">
      <ScreenHead title={t(title)}>{action}</ScreenHead>
      <Tabs value={current} onValueChange={(to) => pick(to as View)}>
        <TabsList variant="line" className={PAGE_TABS}>
          {tabs.map((tab) => (
            <TabsTrigger key={tab.view} value={tab.view} className={PAGE_TAB}>
              {t(tab.label)}
            </TabsTrigger>
          ))}
        </TabsList>
      </Tabs>
    </div>
  );
}
