import {
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
} from "@garam/design/ui/tabs";

import { useT } from "./i18n";

export type TeamsPart = "bots" | "people";

// The organization's Teams screen (ADR-0398). Until it draws the teams
// themselves it holds the organization's bots and its people, a tab
// each.
export function Teams({
  part,
  show,
  children,
}: {
  part: TeamsPart;
  show: (part: TeamsPart) => void;
  // The screen of the part shown.
  children: React.ReactNode;
}) {
  const t = useT();
  return (
    <Tabs
      value={part}
      onValueChange={(to) => show(to as TeamsPart)}
      className="min-h-0 flex-1 gap-0"
    >
      <div className="flex shrink-0 border-b px-6 py-2">
        <TabsList aria-label={t("menu.teams")}>
          <TabsTrigger value="bots">{t("menu.bots")}</TabsTrigger>
          <TabsTrigger value="people">{t("menu.people")}</TabsTrigger>
        </TabsList>
      </div>
      <TabsContent value={part} className="flex min-h-0 flex-col">
        {children}
      </TabsContent>
    </Tabs>
  );
}
