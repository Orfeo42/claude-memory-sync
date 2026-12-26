import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "@mantine/core/styles.css";
import "@mantine/notifications/styles.css";
import { App } from "./App";
import { restoreView, trackView } from "./session";

const container = document.getElementById("root");
if (container === null) {
  throw new Error("root element not found");
}
restoreView();
trackView();
createRoot(container).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
