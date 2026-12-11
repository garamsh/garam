import type { Joined } from "./organization";

const ROLES: Record<string, string> = {
  owner: "Owner",
  admin: "Admin",
  member: "Member",
};

// What the signed-in person is to the organization, as it lists them.
export function Membership({ org, role }: { org: Joined; role: string }) {
  return (
    <section aria-label="Your membership" className="flex flex-col gap-3">
      <h1 className="pt-2 text-2xl font-bold tracking-tight">
        Your membership
      </h1>
      <dl className="divide-y rounded-xl border bg-card text-sm">
        <div className="flex justify-between gap-3 px-4 py-3">
          <dt className="font-semibold">Organization</dt>
          <dd>{org.name}</dd>
        </div>
        {ROLES[role] && (
          <div className="flex justify-between gap-3 px-4 py-3">
            <dt className="font-semibold">Role</dt>
            <dd>{ROLES[role]}</dd>
          </div>
        )}
        <div className="flex justify-between gap-3 px-4 py-3">
          <dt className="font-semibold">This PC joined</dt>
          <dd>
            <time dateTime={org.joinedAt}>
              {new Date(org.joinedAt).toLocaleDateString()}
            </time>
          </dd>
        </div>
      </dl>
    </section>
  );
}
