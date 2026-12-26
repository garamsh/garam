# ADR 0129: Keep the agent-sandbox place's namespace on uninstall and where the value changes, so no Helm write deletes a bot's files

> Status: accepted
> Date: 2026-12-22

Append-only: once merged, the body below is not rewritten. A fact later found wrong is corrected in an appended note, not edited out; a revised decision is a new ADR that supersedes this one.

## Context

A workspace's files at the agent-sandbox place live in the claim of its Sandbox (bot ADR 0103), which the Sandbox owns, and a place's StorageClass may delete the volume with the claim. The connector deletes a Sandbox only when its Bot is gone (ADR 0099's sweep). The chart renders the place's namespace, so `helm uninstall`, and an upgrade that names another namespace or none, deleted it and every Sandbox, claim and file in it while the Bots still existed.

## Decision

The chart renders the agent-sandbox place's namespace with `helm.sh/resource-policy: keep`, whatever the data volume is. Deleting it is the operator's own act. A release installed again under the same name and namespace takes the namespace over, and with it the Sandboxes, which the connector names as before.

## Consequences

- After an uninstall the namespace, its Sandboxes and their claims remain, and the Sandboxes' Pods keep running until the operator stops or deletes them.
- Helm reads the policy from the release it holds, so a release made before this one is protected once it has been upgraded, not by the upgrade that also changes the namespace.
- The Pod place's namespace is still deleted with the release.

## Signs the decision was wrong

- Operators uninstall to remove the workspaces and are surprised by Pods that stay.
- A way for the files to outlive the namespace appears, such as claims the place keeps elsewhere.

## Rejected alternatives

- **Keep it only where the data volume is `claim`.** A change to `none` in the same upgrade would drop the policy while the claims still hold files.
- **Document that `helm uninstall` deletes the files.** It leaves an upgrade with a renamed value deleting them with no one having asked to remove anything.
