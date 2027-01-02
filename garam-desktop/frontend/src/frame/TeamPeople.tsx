import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbLink,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from "@garam/design/ui/breadcrumb";
import type { ReactNode } from "react";

import { useT } from "../i18n";

import type { Head } from "./Head";

// The Teams menu's "People and bots" tab: the app's teams, or the
// person's own bots, under the frame's head.
export function TeamPeople({
  head,
  today,
  action,
}: {
  head: Head;
  // What the screen offers beside the name.
  action?: ReactNode;
  // The screen the old menus show for this.
  today: ReactNode;
}) {
  return (
    <>
      {head(action)}
      <div className="flex min-h-0 flex-1 flex-col">{today}</div>
    </>
  );
}

// The list of the account's own bots in an organization, which the
// "My bots" block opens: the way back to the teams stands over it, and
// nothing over one bot's page, which has its own.
export function OwnBots({
  back,
  page,
  children,
}: {
  back: () => void;
  // One bot's page is open.
  page: boolean;
  children: ReactNode;
}) {
  const t = useT();
  return (
    <>
      {!page && (
        <Breadcrumb className="shrink-0 px-6 pt-4 max-sm:px-4">
          <BreadcrumbList>
            <BreadcrumbItem>
              <BreadcrumbLink asChild>
                <button type="button" onClick={back}>
                  {t("frame.teams")}
                </button>
              </BreadcrumbLink>
            </BreadcrumbItem>
            <BreadcrumbSeparator />
            <BreadcrumbItem>
              <BreadcrumbPage>{t("frame.home.mine")}</BreadcrumbPage>
            </BreadcrumbItem>
          </BreadcrumbList>
        </Breadcrumb>
      )}
      <div className="flex min-h-0 flex-1 flex-col">{children}</div>
    </>
  );
}
