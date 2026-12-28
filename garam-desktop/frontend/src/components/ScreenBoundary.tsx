import { Button } from "@garam/design/ui/button";
import { Events } from "@wailsio/runtime";
import { Component, type ReactNode } from "react";

import { useT } from "../i18n";

interface Props {
  // The screen's name, which the app's log says.
  screen: string;
  // Whose screen it is. Going to another screen, or another owner's,
  // clears a fault.
  of?: string;
  children: ReactNode;
}

const atOf = ({ of = "", screen }: Props) => `${of}\n${screen}`;

// One screen that fails to draw leaves the menu and the rest of the window
// as they were, and offers to open itself again.
export function ScreenBoundary(props: Props) {
  const t = useT();
  return (
    <Catch
      {...props}
      said={t("shell.screenFailed")}
      again={t("shell.screenAgain")}
    />
  );
}

class Catch extends Component<
  Props & { said: string; again: string },
  { failed: boolean; at: string }
> {
  state = { failed: false, at: atOf(this.props) };

  static getDerivedStateFromError() {
    return { failed: true };
  }

  static getDerivedStateFromProps(props: Props, state: { at: string }) {
    const at = atOf(props);
    return at === state.at ? null : { failed: false, at };
  }

  componentDidCatch(error: unknown) {
    // The kind alone: a message may hold a person's words or a secret.
    void Events.Emit("screen:fault", {
      screen: this.props.screen,
      kind: error instanceof Error ? error.name : typeof error,
    });
  }

  render() {
    if (!this.state.failed) return this.props.children;
    return (
      <div role="alert" className="flex flex-col items-start gap-3 px-6 pt-12">
        <p>{this.props.said}</p>
        <Button
          variant="outline"
          onClick={() => this.setState({ failed: false })}
        >
          {this.props.again}
        </Button>
      </div>
    );
  }
}
