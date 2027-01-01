// First, so that every call into the core carries its key.
import "./runtimeKey.js";
import "pretendard/dist/web/variable/pretendardvariable-dynamic-subset.css";
import "@fontsource-variable/geist-mono";
import "@garam/design/styles/globals.css";
import "./fonts.css";
import "./primary.css";

import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { restore, unpack } from "@garam/design/hooks/use-handed";
import { TitleHints } from "@garam/design/ui/title-hints";
import { macKeys } from "@garam/design/lib/keys";

import { App } from "./App";
import { CloseGuard } from "./computer/CloseGuard";
import { EarlierModeAnnounce } from "./computer/EarlierMode";
import { LanguageProvider, nameComputer } from "./i18n";
import { LINUX, PlatformContext } from "./lib/platform";
import { core } from "./core/place";
import { refuseDrop } from "./refuse-drop";
import { undoWriting } from "./undo-writing";
import { mendDrags } from "./webkit-drags";
import { followSystemTheme } from "./settings/theme";
import { VersionChange } from "./computer/VersionChange";

followSystemTheme();
refuseDrop(window);
// The core names WebKitGTK, and what draws its window, in the address.
const webkitgtk = new URLSearchParams(location.search).get("webkitgtk");
if (webkitgtk) {
  mendDrags(window, webkitgtk === "x11");
  undoWriting(window);
}

// The window that takes another's place opens on what that one showed.
const { page, missed } = await core.takeHanded().catch((error: unknown) => {
  console.error("the page before is not known", error);
  return { page: "", missed: "" };
});
if (page) restore(unpack(page));

// Asked once, ahead of the first screen: what this computer runs stands
// for the run.
const platform = await core.platform().catch((error: unknown) => {
  console.error("what this computer runs is not known", error);
  return LINUX;
});
nameComputer(platform.os);
macKeys(platform.os === "darwin");

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <PlatformContext.Provider value={platform}>
      <LanguageProvider core={core}>
        <VersionChange core={core} missed={missed}>
          <App core={core} />
        </VersionChange>
        <CloseGuard core={core} />
        <EarlierModeAnnounce core={core} />
        <TitleHints />
      </LanguageProvider>
    </PlatformContext.Provider>
  </StrictMode>,
);
