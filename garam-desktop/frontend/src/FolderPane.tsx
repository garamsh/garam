import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { useState } from "react";

import {
  DocumentLevel,
  type DocumentFolder,
  type FolderRule,
  type HubCore,
  OWNER,
  type Participant,
} from "./hub";
import { message } from "./message";

export const LEVEL_WORDS: Record<DocumentLevel, string> = {
  [DocumentLevel.$zero]: "Default",
  [DocumentLevel.LevelEdit]: "Edit directly",
  [DocumentLevel.LevelSuggest]: "Suggest only",
};

// A folder, or the top where folder is absent: who may edit what is in
// it directly and who may only suggest. Documents inherit it, and a
// folder inside takes its own rule over it.
export function FolderPane({
  core,
  folder,
  rules,
  participants,
  changed,
  removed,
}: {
  core: HubCore;
  folder?: DocumentFolder;
  rules: FolderRule[];
  participants: Participant[];
  changed: () => void;
  removed: () => void;
}) {
  const [name, setName] = useState(folder?.name ?? "");
  const [failure, setFailure] = useState<string>();
  const [removing, setRemoving] = useState(false);

  const fail = (what: string) => (error: unknown) =>
    setFailure(`Couldn’t ${what}: ${message(error)}`);
  const levelOf = (who: string) =>
    rules.find((r) => r.participant === who)?.level ?? DocumentLevel.$zero;
  const setLevel = (participant: string, level: DocumentLevel) => {
    setFailure(undefined);
    core
      .setDocumentRule({ folder: folder?.id ?? "", participant, level })
      .then(changed, fail("set the access"));
  };
  const rename = (event: React.FormEvent) => {
    event.preventDefault();
    if (!folder || !name.trim()) return;
    setFailure(undefined);
    core
      .changeDocumentFolder(folder.id, name.trim(), folder.parent)
      .then(changed, fail("rename the folder"));
  };

  return (
    <div className="flex flex-col gap-4 pt-2">
      <div className="flex items-center gap-3">
        <h1 className="text-2xl font-bold tracking-tight">
          {folder?.name ?? "All documents"}
        </h1>
        {folder && (
          <Button
            className="ml-auto"
            variant="outline"
            onClick={() => setRemoving(true)}
          >
            Remove
          </Button>
        )}
      </div>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      {folder && (
        <form onSubmit={rename} className="flex gap-2">
          <Input
            aria-label="Name"
            value={name}
            onChange={(event) => setName(event.target.value)}
            className="font-normal"
          />
          <Button
            type="submit"
            variant="outline"
            disabled={!name.trim() || name.trim() === folder.name}
          >
            Rename
          </Button>
        </form>
      )}
      <section aria-label="Access" className="flex flex-col gap-2">
        <h2 className="text-sm font-semibold">Access</h2>
        <ul className="divide-y rounded-xl border bg-card">
          {participants
            .filter((p) => p.id !== OWNER)
            .map((p) => (
              <li key={p.id} className="flex items-center gap-3 px-3 py-2">
                <span className="truncate text-sm">{p.name}</span>
                <select
                  aria-label={`Access of ${p.name}`}
                  value={levelOf(p.id)}
                  onChange={(event) =>
                    setLevel(p.id, event.target.value as DocumentLevel)
                  }
                  className="ml-auto h-8 rounded-md border bg-background px-2 text-sm"
                >
                  {Object.values(DocumentLevel).map((level) => (
                    <option key={level} value={level}>
                      {LEVEL_WORDS[level]}
                    </option>
                  ))}
                </select>
              </li>
            ))}
        </ul>
        <p className="text-xs text-muted-foreground">
          Applies to everything inside, unless a folder inside sets its own.
        </p>
      </section>
      {removing && folder && (
        <AlertDialog open onOpenChange={(open) => !open && setRemoving(false)}>
          <AlertDialogContent className="gap-3 p-6">
            <AlertDialogTitle className="text-xl font-bold">
              Remove “{folder.name}”?
            </AlertDialogTitle>
            <AlertDialogDescription>
              Only an empty folder can be removed.
            </AlertDialogDescription>
            <div className="flex justify-end gap-2">
              <AlertDialogCancel>Cancel</AlertDialogCancel>
              <Button
                variant="destructive"
                onClick={() => {
                  setRemoving(false);
                  core
                    .removeDocumentFolder(folder.id)
                    .then(removed, fail("remove the folder"));
                }}
              >
                Remove
              </Button>
            </div>
          </AlertDialogContent>
        </AlertDialog>
      )}
    </div>
  );
}
