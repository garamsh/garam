"use client";

import { useState } from "react";

import {
  importDocuments,
  type RegistrationState,
} from "@/features/orgs/actions";
import { useHydrated } from "@/hooks/use-hydrated";
import {
  IMPORT_ACCEPT,
  readImports,
  type ImportedFile,
} from "@/lib/document-files";
import type { Locale } from "@/lib/locale";
import { translator } from "@/lib/messages";
import { Button } from "@garam/design/ui/button";

import { ActionDialog } from "../../../../_components/action-dialog";

const initialState: RegistrationState = { status: "idle" };

type Picked = { documents: ImportedFile[]; left: string[] };

/**
 * Brings documents from the person's own device into the open folder,
 * each written with them as its author (ADR-0285). The platform keeps
 * no personal documents: what a person keeps themselves is files, and
 * choosing them is the move.
 */
export function ImportDocuments({
  org,
  folder,
  name,
  locale,
}: {
  org: string;
  /** The folder's identifier; empty for the top. */
  folder: string;
  /** What the folder is called, or what the top is. */
  name: string;
  locale: Locale;
}) {
  const hydrated = useHydrated();
  const t = translator(locale);
  const [picked, setPicked] = useState<Picked>({ documents: [], left: [] });
  return (
    <ActionDialog
      trigger={
        <Button variant="outline" disabled={!hydrated}>
          {t("documents.import")}
        </Button>
      }
      title={t("documents.importTitle", { folder: name })}
      action={importDocuments}
      initialState={initialState}
      fields={{ org, folder }}
      confirmLabel={t("documents.importConfirm")}
      dismissLabel={t("documents.dismiss")}
      pendingLabel={t("documents.pending")}
      blocked={picked.documents.length === 0}
      onOpen={() => setPicked({ documents: [], left: [] })}
      done={(state) => state.status === "done"}
    >
      {() => (
        <div className="flex flex-col gap-3 text-sm">
          <p className="text-muted-foreground">
            {t("documents.importBody", { folder: name })}
          </p>
          <label className="flex flex-col gap-1">
            <span>{t("documents.importFiles")}</span>
            <input
              type="file"
              multiple
              accept={IMPORT_ACCEPT}
              onChange={async (event) =>
                setPicked(
                  await readImports(Array.from(event.target.files ?? [])),
                )
              }
            />
          </label>
          <input
            type="hidden"
            name="documents"
            value={JSON.stringify(picked.documents)}
          />
          {picked.documents.length > 0 && (
            <p>
              {t("documents.importReady", { count: picked.documents.length })}
            </p>
          )}
          {picked.left.length > 0 && (
            <p role="status" className="text-muted-foreground">
              {t("documents.importLeft", { names: picked.left.join(", ") })}
            </p>
          )}
        </div>
      )}
    </ActionDialog>
  );
}
