import { useEffect, useRef } from "react";

import { LOWER, type MenuKey, YOU } from "./shellMenu";

// The screen a menu or a page opens: a menu's, an organization's home,
// the Store or Settings, and the organization it is of, which the
// person's own screens have none of.
export interface Target {
  space: string;
  menu: MenuKey | "home" | "settings" | "store";
}

// Whether a screen is an organization's.
export const ofOrganization = (menu: string | undefined) =>
  menu === "home" || LOWER.some((one) => one === menu);

type Left = { to: Target; drill: boolean };

// Where Cowork and Settings, whose menus replace the column's, were
// entered from, which their way back leads to.
export function useWayBack({
  active,
  signingIn,
  screenOrgId,
  orgId,
  folded,
  screenOf,
  enter,
}: {
  active?: Target["menu"];
  signingIn: boolean;
  screenOrgId?: string;
  orgId?: string;
  folded: boolean;
  screenOf: (menu: Target["menu"], of?: string) => Target;
  enter: (to: Target, how?: { drill: boolean }) => void;
}) {
  const beforeCowork = useRef<Left>(undefined);
  const beforeSettings = useRef<Left>(undefined);
  // Another organization chosen forgets where Cowork was entered from,
  // so its way back leads where a window just opened leads it.
  useEffect(() => {
    beforeCowork.current = undefined;
  }, [orgId]);
  useEffect(() => {
    if (!active || active === "settings" || signingIn) return;
    if (ofOrganization(active) && screenOrgId !== orgId) return;
    const left = { to: screenOf(active), drill: !folded };
    beforeSettings.current = left;
    if (active !== "cowork") beforeCowork.current = left;
  });
  const goBack = (last: Left | undefined) => {
    // A screen of an organization no longer chosen gives way to the
    // chosen one's chat.
    if (last && (last.to.space === YOU || last.to.space === orgId))
      enter(last.to, { drill: last.drill });
    else enter(screenOf("chat", orgId));
  };
  return { beforeCowork, beforeSettings, goBack };
}
