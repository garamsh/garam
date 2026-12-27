import {
  type CoworkNode,
  type CoworkSpace,
  NodeType,
  type PageSharing,
  type Person,
} from "../core/coworkCore";
import { useT } from "../i18n";
import { codeOf } from "../lib/message";
import { ItemFields } from "./CoworkItem";
import { Backlinks } from "./CoworkReferences";
import { CopyUsage } from "./CoworkShare";

// The desktop's own parts below a page: a schedule's or a to-do's
// fields, the pages that link it and what was last done with it.
export function PageFooter({
  cowork,
  id,
  node,
  people,
  nodes,
  sharing,
  asked,
  templated,
  write,
  stale,
  open,
}: {
  cowork: CoworkSpace;
  id: string;
  node: CoworkNode | undefined;
  people: Person[];
  nodes: CoworkNode[];
  sharing: PageSharing | undefined;
  asked: string | undefined;
  // Whether this page was just saved as a template.
  templated: boolean;
  write: <T>(work: Promise<T>) => Promise<T>;
  // Reads the node again, which another write moved past.
  stale: () => void;
  open: (id: string) => void;
}) {
  const t = useT();
  return (
    <div className="mt-8 flex flex-col gap-4">
      {node?.type === NodeType.NodeFile && !node.file && (
        <p className="text-sm text-muted-foreground">{t("cowork.noFile")}</p>
      )}
      {node && (
        <ItemFields
          node={node}
          people={people}
          rooms={nodes.filter((n) => n.type === NodeType.NodeChatRoom)}
          change={(item) =>
            write(
              cowork
                .change(id, {
                  body: null,
                  version: node.version,
                  properties: null,
                  drawer: null,
                  schedule: item.schedule ?? null,
                  todo: item.todo ?? null,
                })
                // The next save is over what the node says now.
                .catch((error: unknown) => {
                  if (codeOf(error)?.code !== "document.conflict") throw error;
                  stale();
                  throw new Error(t("cowork.saveStale"));
                }),
            )
          }
        />
      )}
      {node && <Backlinks cowork={cowork} id={id} open={(n) => open(n.id)} />}
      {asked && (
        <p role="status" className="text-xs text-muted-foreground">
          {asked}
        </p>
      )}
      {templated && (
        <p role="status" className="text-xs text-muted-foreground">
          {t("cowork.templateSaved")}
        </p>
      )}
      {cowork.storage === "pc" && sharing?.shared && (
        <CopyUsage sharing={sharing} />
      )}
    </div>
  );
}
