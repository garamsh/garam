import "pretendard/dist/web/variable/pretendardvariable-dynamic-subset.css";
import "./styles.css";

import { applyTheme } from "@garam/design/lib/theme";
import { StrictMode, useState } from "react";
import { createRoot } from "react-dom/client";

import { App } from "./App";
import { type Lang, loadLang, saveLang } from "./i18n";

applyTheme("system");
if (new URLSearchParams(location.search).get("touch") === "1")
  document.documentElement.dataset.touch = "";

function Root() {
  const [lang, setLang] = useState<Lang>(loadLang);
  document.documentElement.lang = lang;
  return (
    <App
      lang={lang}
      setLang={(next) => {
        saveLang(next);
        setLang(next);
      }}
    />
  );
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <Root />
  </StrictMode>,
);
