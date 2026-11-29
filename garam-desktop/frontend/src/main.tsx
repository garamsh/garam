import { StrictMode } from "react";
import { createRoot } from "react-dom/client";

import { App } from "./App";
import { listBots } from "./place";

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App listBots={listBots} />
  </StrictMode>,
);
