import { Component, type ReactNode } from "react";

import { useT } from "../env/env";

interface Props {
  // Changes when the person goes elsewhere, which clears a fault.
  at: string;
  children: ReactNode;
}

// One screen's fault stays on that screen: the column and the rest of
// the window keep working, and the screen offers to load itself again.
export function Boundary(props: Props) {
  const { t } = useT();
  return <Catch {...props} again={t("fault.again")} said={t("fault.said")} />;
}

class Catch extends Component<
  Props & { again: string; said: string },
  { fault: string | null; at: string }
> {
  state = { fault: null as string | null, at: this.props.at };

  static getDerivedStateFromError(error: unknown) {
    return { fault: error instanceof Error ? error.message : String(error) };
  }

  static getDerivedStateFromProps(
    props: Props,
    state: { fault: string | null; at: string },
  ) {
    return props.at === state.at ? null : { fault: null, at: props.at };
  }

  render() {
    if (!this.state.fault) return this.props.children;
    return (
      <div
        role="alert"
        className="mx-auto flex max-w-md flex-col items-start gap-3 px-6 pt-24"
      >
        <p className="text-page">{this.props.said}</p>
        <p className="font-mono text-xs text-muted-foreground">
          {this.state.fault}
        </p>
        <button
          type="button"
          onClick={() => this.setState({ fault: null })}
          className="h-9 rounded-md border px-3 text-sm hover:bg-muted touch:h-11"
        >
          {this.props.again}
        </button>
      </div>
    );
  }
}
