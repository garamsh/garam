# ADR 0285: An organization deletes documents and folders, shares documents with another organization and edits canvases in the console

> Status: accepted
> Date: 2026-12-13

Drafted for #2857, #2856, #2863 and #2855, the four follow-ups of
[ADR-0277](./0277-an-organization-keeps-documents-in-folders-that-members-edit-together-and-the-console-lists-them-second-in-its-menu.md).
It completes 0277 and leaves its decisions as they are.

## Context

0277 left four things out: a document or a folder could not be deleted,
sharing stopped at the organization's edge, "Move mine here" moved only
what the caller had already made in the organization, and the console
drew a canvas but did not edit one.

## Decision

1. **A document is deleted with every version of it** (`deleteDocument`,
   `DELETE /orgs/{org}/documents/{document}`, 204). Its author deletes it,
   and so does a holder of `iam:document.manage`; another member is
   refused with 403, `document.not_yours`, and the route needs
   `iam:document.write` as every write does. A document the organization
   does not hold, or that another does, is 404. Nothing keeps a deleted
   document: the versions go with it, because a version is only read to
   merge a change into its document.
2. **A folder is deleted without its documents** (`deleteDocumentFolder`,
   `DELETE /orgs/{org}/document-folders/{folder}`, 200 with `released`).
   Only a holder of `iam:document.manage` deletes one, since a folder is
   every member's, and its documents are at the top, as the column's
   `ON DELETE SET NULL` already said (0277 decision 1). The answer says
   how many.
3. **The console offers both where they are allowed.** A document's page
   offers Delete where `canShare` says the caller is its author or
   manages; an open folder offers Delete folder to who manages. Each is
   a confirmation that says what goes and what stays, and each ends on
   the list, since the page it was on is gone.

## Consequences

- **A deleted document cannot be restored.** The dialog says so.
- **A folder's name is free again** once it is deleted.

## Signs the decision was wrong

- **Members delete what others still need.** If a deletion is regretted
  often, a deleted document is kept for a while, as a decision of its
  own.

## Declined

- **Deleting a folder with its documents.** A folder is a place, not
  the work in it, and a deletion that takes documents by a second hand
  is the one nobody confirms.
