import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "@mantine/core/styles.css";
import "@mantine/charts/styles.css";
import "@mantine/notifications/styles.css";
import { App } from "./App";
import { restoreView } from "./session";

const container = document.getElementById("root");
if (container === null) {
  throw new Error("root element not found");
}
restoreView();
createRoot(container).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
