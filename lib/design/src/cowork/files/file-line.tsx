import {
  ChevronsDownUpIcon,
  ChevronsUpDownIcon,
  DownloadIcon,
  FileIcon,
  FileTextIcon,
  PaperclipIcon,
} from "lucide-react";
import {
  Component,
  useCallback,
  useEffect,
  useState,
  type ComponentType,
  type ReactNode,
} from "react";

import { cn } from "../../lib/class-names";
import { Button } from "../../ui/button";
import { reveal } from "../env/design";
import { useDesign, useEnv } from "../env/env";
import { LargeView } from "./large-view";
import type { FileAbout, FilePort } from "./port";
import {
  RENDERERS,
  rendererOf,
  type FileViewProps,
  type Renderer,
} from "./registry";
import { sizeOf } from "./size";
import { useFolded } from "./use-folded";

// One file's fault stays in its own line (ADR-0387 decision 5).
export class Boundary extends Component<
  { fail: () => void; children: ReactNode },
  { failed: boolean }
> {
  state = { failed: false };

  static getDerivedStateFromError() {
    return { failed: true };
  }

  componentDidCatch() {
    this.props.fail();
  }

  render() {
    return this.state.failed ? null : this.props.children;
  }
}

export function View({
  renderer,
  ...props
}: FileViewProps & { renderer: Renderer }) {
  const [Loaded, setLoaded] = useState<ComponentType<FileViewProps>>();
  const { fail } = props;
  // Not React.lazy, which keeps a failed load for good.
  useEffect(() => {
    let current = true;
    renderer.load().then(
      (got) => current && setLoaded(() => got),
      () => current && fail(),
    );
    return () => {
      current = false;
    };
  }, [renderer, fail]);
  return Loaded ? <Loaded {...props} /> : null;
}

// The card a file is drawn in: its name, what is said of it, and what
// is done with it over its contents.
export function FileCard({
  name,
  said,
  tools,
  children,
}: {
  name: string;
  said?: string;
  tools?: ReactNode;
  children?: ReactNode;
}) {
  return (
    <figure
      aria-label={name}
      className="my-1 flex min-w-0 flex-col gap-2 rounded-lg border border-border p-2"
    >
      <figcaption className="flex min-h-7 min-w-0 items-center gap-2 text-sm">
        <FileIcon
          aria-hidden
          className="size-4 shrink-0 text-muted-foreground"
        />
        <span className="truncate">{name}</span>
        {said && (
          <span className="shrink-0 text-xs text-muted-foreground">{said}</span>
        )}
        {tools && <span className="ml-auto flex shrink-0">{tools}</span>}
      </figcaption>
      {children}
    </figure>
  );
}

// A file's name and size, what is done with it, and its contents where a
// renderer draws them. Where none does or it fails, the first two are
// all there is: a file to download. A preview draws the contents first
// and can be folded to the line.
function Drawn({
  file,
  port,
  preview,
}: {
  file: FileAbout;
  port: FilePort;
  preview?: boolean;
}) {
  const { t, renderers = RENDERERS } = useEnv();
  const design = useDesign();
  const [folded, fold] = useFolded(file.page);
  const [at, setAt] = useState<{ n: number; count: number }>();
  const see = useCallback(
    (n: number, count: number) => setAt({ n, count }),
    [],
  );
  const [failed, setFailed] = useState(false);
  const [unsaved, setUnsaved] = useState(false);
  const fail = useCallback(() => setFailed(true), []);
  const renderer = failed ? undefined : rendererOf(renderers, file);
  const framed = preview ? renderer?.preview : undefined;
  const view = (large: boolean, inside?: boolean) =>
    renderer && (
      <Boundary fail={fail}>
        <View
          renderer={renderer}
          file={file}
          port={port}
          large={large}
          framed={inside}
          at={inside ? see : undefined}
          fail={fail}
        />
      </Boundary>
    );
  const download = () => {
    setUnsaved(false);
    port.download(file.page).catch(() => setUnsaved(true));
  };
  const action = (label: string, run: () => void, icon: ReactNode) => (
    <Button
      variant="ghost"
      size="icon-sm"
      aria-label={label}
      title={label}
      onClick={run}
      className="touch:size-11"
    >
      {icon}
    </Button>
  );
  const tools = (
    <>
      {framed &&
        action(
          t(folded ? "file.unfold" : "file.fold", { name: file.name }),
          () => fold(!folded),
          folded ? <ChevronsUpDownIcon /> : <ChevronsDownUpIcon />,
        )}
      {renderer && <LargeView name={file.name}>{view(true)}</LargeView>}
      {action(
        t("file.download", { name: file.name }),
        download,
        <DownloadIcon />,
      )}
    </>
  );
  const alert = unsaved && (
    <p role="alert" className="text-xs text-destructive">
      {t("file.notDownloaded")}
    </p>
  );
  if (framed && !folded) {
    const Icon = renderer!.types.includes("application/pdf")
      ? FileTextIcon
      : PaperclipIcon;
    return (
      <figure
        aria-label={file.name}
        className="relative my-1 flex min-w-0 flex-col overflow-hidden rounded-xl border border-border bg-card"
      >
        {/* Over the contents, so that the name keeps the caption's width. */}
        <span
          className={cn(
            "absolute top-2 right-2 z-10 flex rounded-md bg-card",
            reveal(design, "row"),
          )}
        >
          {tools}
        </span>
        <div className={framed}>{view(false, true)}</div>
        <figcaption className="flex h-10 min-w-0 items-center gap-2 px-3 text-sm">
          <Icon aria-hidden className="size-4 shrink-0" />
          <span className="truncate">{file.name}</span>
          <span className="ml-auto shrink-0 text-xs text-muted-foreground">
            {at ? t("file.pageAt", at) : sizeOf(file.size)}
          </span>
        </figcaption>
        {alert}
      </figure>
    );
  }
  return (
    <FileCard name={file.name} said={sizeOf(file.size)} tools={tools}>
      {alert}
      {!framed && view(false)}
    </FileCard>
  );
}

export function FileLine({
  file,
  port,
  preview,
}: {
  file: FileAbout;
  port: FilePort;
  // Set for a line of a page's body.
  preview?: boolean;
}) {
  // A new version is tried afresh.
  return (
    <Drawn
      key={`${file.page}:${file.version}`}
      file={file}
      port={port}
      preview={preview}
    />
  );
}
