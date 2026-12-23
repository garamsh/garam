import { DownloadIcon, FileIcon } from "lucide-react";
import {
  Component,
  useCallback,
  useEffect,
  useState,
  type ComponentType,
  type ReactNode,
} from "react";

import { Button } from "../../ui/button";
import { useEnv } from "../env/env";
import { LargeView } from "./large-view";
import type { FileAbout, FilePort } from "./port";
import {
  RENDERERS,
  rendererOf,
  type FileViewProps,
  type Renderer,
} from "./registry";
import { sizeOf } from "./size";

// One file's fault stays in its own line (ADR-0387 decision 5).
class Boundary extends Component<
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

function View({ renderer, ...props }: FileViewProps & { renderer: Renderer }) {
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
// all there is: a file to download.
function Drawn({ file, port }: { file: FileAbout; port: FilePort }) {
  const { t, renderers = RENDERERS } = useEnv();
  const [failed, setFailed] = useState(false);
  const [unsaved, setUnsaved] = useState(false);
  const fail = useCallback(() => setFailed(true), []);
  const renderer = failed ? undefined : rendererOf(renderers, file);
  const view = (large: boolean) =>
    renderer && (
      <Boundary fail={fail}>
        <View
          renderer={renderer}
          file={file}
          port={port}
          large={large}
          fail={fail}
        />
      </Boundary>
    );
  const download = () => {
    setUnsaved(false);
    port.download(file.page).catch(() => setUnsaved(true));
  };
  return (
    <FileCard
      name={file.name}
      said={sizeOf(file.size)}
      tools={
        <>
          {renderer && <LargeView name={file.name}>{view(true)}</LargeView>}
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t("file.download", { name: file.name })}
            title={t("file.download", { name: file.name })}
            onClick={download}
            className="touch:size-11"
          >
            <DownloadIcon />
          </Button>
        </>
      }
    >
      {unsaved && (
        <p role="alert" className="text-xs text-destructive">
          {t("file.notDownloaded")}
        </p>
      )}
      {view(false)}
    </FileCard>
  );
}

export function FileLine({ file, port }: { file: FileAbout; port: FilePort }) {
  // A new version is tried afresh.
  return <Drawn key={`${file.page}:${file.version}`} file={file} port={port} />;
}
