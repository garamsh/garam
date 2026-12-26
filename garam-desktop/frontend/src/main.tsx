// First, so that every call into the core carries its key.
import "./runtimeKey.js";
import "pretendard/dist/web/variable/pretendardvariable-dynamic-subset.css";
import "@fontsource-variable/geist-mono";
import "@garam/design/styles/globals.css";
import "./fonts.css";
import "./primary.css";

import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { TitleHints } from "@garam/design/ui/title-hints";

import { App } from "./App";
import { CloseGuard } from "./CloseGuard";
import { LanguageProvider } from "./i18n";
import { core } from "./place";
import { refuseDrop } from "./refuse-drop";
import { followSystemTheme } from "./theme";

followSystemTheme();
refuseDrop(window);

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <LanguageProvider core={core}>
      <App core={core} />
      <CloseGuard core={core} />
      <TitleHints />
    </LanguageProvider>
  </StrictMode>,
);
