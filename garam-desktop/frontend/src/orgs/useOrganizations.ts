import { useCallback, useEffect, useMemo, useState } from "react";

import { administers, type Overview } from "../core/organization";
import type { Core } from "../core/place";
import { answeredInTime } from "../core/tasks";

// The organizations joined, the chosen one, the one the screen shown is
// of and the person's role there.
export function useOrganizations(
  core: Core,
  {
    view,
    at,
    signedIn,
    keyringLocked,
  }: {
    view?: string;
    at?: string;
    // Each is read again where either changes.
    signedIn?: boolean;
    keyringLocked: boolean;
  },
) {
  // The organizations of the account and the one worked in, as the core
  // keeps them; absent until the core answers.
  const [overview, setOverview] = useState<Overview>();
  const readOrganizations = useCallback(
    () =>
      core.organizations().then(
        (answer) => setOverview(answer),
        () => setOverview(undefined),
      ),
    [core],
  );
  useEffect(() => {
    void readOrganizations();
  }, [readOrganizations, signedIn, keyringLocked]);
  const orgs = useMemo(() => overview?.joined ?? [], [overview]);
  const org = useMemo(
    () => orgs.find((one) => one.id === overview?.current),
    [orgs, overview?.current],
  );
  const orgId = org?.id;
  // The organization of the screens that are an organization's.
  // Settings is of the chosen one.
  const screenOrg =
    view === "settings" ? org : (orgs.find((one) => one.id === at) ?? org);
  const screenOrgId = screenOrg?.id;
  // The names of the organizations joined.
  const orgNames = useMemo(
    () => new Map(orgs.map((one) => [one.id, one.name] as const)),
    [orgs],
  );
  // The signed-in person's role in the screen's organization, once the
  // core has said; none where it could not be read.
  const [role, setRole] = useState<{ org: string; role: string }>();
  const [asked, setAsked] = useState(0);
  // What was changed on garam.sh or the console, and a role that could
  // not be read, are read on coming back to the window.
  useEffect(() => {
    const read = () => {
      void readOrganizations();
      setAsked((n) => n + 1);
    };
    // A window brought back up may be told it shows and not that it
    // has the focus.
    const shown = () => {
      if (document.visibilityState === "visible") read();
    };
    window.addEventListener("focus", read);
    document.addEventListener("visibilitychange", shown);
    return () => {
      window.removeEventListener("focus", read);
      document.removeEventListener("visibilitychange", shown);
    };
  }, [readOrganizations]);
  useEffect(() => {
    if (!screenOrgId) return;
    let current = true;
    answeredInTime(core.organizationRole(screenOrgId)).then(
      (answer) => current && setRole({ org: screenOrgId, role: answer }),
      () => current && setRole({ org: screenOrgId, role: "" }),
    );
    return () => {
      current = false;
    };
  }, [core, screenOrgId, asked]);
  const admin = role?.org === screenOrgId && administers(role?.role);
  return {
    overview,
    readOrganizations,
    orgs,
    org,
    orgId,
    screenOrg,
    screenOrgId,
    orgNames,
    role,
    admin,
  };
}
