import { Button } from "@garam/design/ui/button";

import type { Person } from "./account";

// Who is signed in, and the way out of it or in.
export function Profile({
  signedIn,
  person,
  signIn,
  signOut,
}: {
  // Absent until the core answers.
  signedIn?: boolean;
  // Absent until the core answers, or where it could not read it.
  person?: Person;
  signIn: () => void;
  signOut: () => void;
}) {
  if (signedIn === undefined) return null;
  if (!signedIn) {
    return (
      <section
        aria-label="Profile"
        className="flex flex-col items-start gap-3 pt-2"
      >
        <h1 className="text-2xl font-bold tracking-tight">Profile</h1>
        <p className="text-sm text-muted-foreground">Not signed in.</p>
        <Button onClick={signIn}>Sign in</Button>
      </section>
    );
  }
  return (
    <section
      aria-label="Profile"
      className="flex flex-col items-start gap-4 pt-2"
    >
      <h1 className="text-2xl font-bold tracking-tight">Profile</h1>
      <dl className="flex flex-col gap-3 text-sm">
        <div className="flex flex-col gap-0.5">
          <dt className="text-xs text-muted-foreground">Name</dt>
          <dd className="font-medium break-words">
            {person ? person.name : "Couldn’t read the name."}
          </dd>
        </div>
        <div className="flex flex-col gap-0.5">
          <dt className="text-xs text-muted-foreground">Organizations</dt>
          <dd>{person?.orgs?.map((org) => org.name).join(", ") || "None"}</dd>
        </div>
      </dl>
      <Button variant="outline" onClick={signOut}>
        Sign out
      </Button>
    </section>
  );
}
