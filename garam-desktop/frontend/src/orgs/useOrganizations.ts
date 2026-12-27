import { useCallback, useEffect, useMemo, useState } from "react";

import { administers, type Overview } from "../core/organization";
import type { Core } from "../core/place";
import { answeredInTime } from "../core/tasks";
import { useT } from "../i18n";
import { message } from "../lib/message";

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
  const t = useT();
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
  // One made or left on garam.sh is read on coming back from there.
  useEffect(() => {
    const read = () => void readOrganizations();
    window.addEventListener("focus", read);
    return () => window.removeEventListener("focus", read);
  }, [readOrganizations]);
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
  // core has said; a failure where it could not be read.
  const [role, setRole] = useState<{
    org: string;
    role: string;
    failure?: string;
  }>();
  const [roleAsked, setRoleAsked] = useState(0);
  useEffect(() => {
    if (!screenOrgId) return;
    let current = true;
    answeredInTime(core.organizationRole(screenOrgId)).then(
      (answer) => current && setRole({ org: screenOrgId, role: answer }),
      (error: unknown) =>
        current &&
        setRole({ org: screenOrgId, role: "", failure: message(error, t) }),
    );
    return () => {
      current = false;
    };
  }, [core, screenOrgId, roleAsked, t]);
  const admin = role?.org === screenOrgId && administers(role?.role);
  const readRoleAgain = () => {
    setRole(undefined);
    setRoleAsked((n) => n + 1);
  };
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
    readRoleAgain,
  };
}
