"use client";

import {
  deleteDocument,
  deleteDocumentFolder,
  type RegistrationState,
} from "@/features/orgs/actions";
import { useHydrated } from "@/hooks/use-hydrated";
import type { Locale } from "@/lib/locale";
import { translator } from "@/lib/messages";
import { Button } from "@garam/design/ui/button";

import { ActionDialog } from "../../../../_components/action-dialog";

const initialState: RegistrationState = { status: "idle" };

/**
 * Deletes a document, with every version of it, or a folder, leaving
 * its documents at the top (ADR-0285). Nothing undoes either, so the
 * dialog names what goes and what stays.
 */
export function DeleteDocument({
  org,
  id,
  name,
  kind,
  locale,
}: {
  org: string;
  id: string;
  /** What is deleted is called, for the dialog. */
  name: string;
  kind: "document" | "folder";
  locale: Locale;
}) {
  const hydrated = useHydrated();
  const t = translator(locale);
  return (
    <ActionDialog
      trigger={
        <Button variant="outline" disabled={!hydrated}>
          {t(
            kind === "document" ? "documents.delete" : "documents.deleteFolder",
          )}
        </Button>
      }
      title={t(
        kind === "document"
          ? "documents.deleteTitle"
          : "documents.deleteFolderTitle",
        { name },
      )}
      action={kind === "document" ? deleteDocument : deleteDocumentFolder}
      initialState={initialState}
      fields={{ org, id }}
      confirmLabel={t(
        kind === "document" ? "documents.delete" : "documents.deleteFolder",
      )}
      dismissLabel={t("documents.dismiss")}
      pendingLabel={t("documents.pending")}
      destructive
      done={(state) => state.status === "done"}
    >
      {() => (
        <p className="text-sm text-muted-foreground">
          {t(
            kind === "document"
              ? "documents.deleteBody"
              : "documents.deleteFolderBody",
            { name },
          )}
        </p>
      )}
    </ActionDialog>
  );
}
