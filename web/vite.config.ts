import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

const TEST_TIMEOUT_MS = 20_000;

export default defineConfig({
  plugins: [react()],
  server: {
    proxy: {
      "/api": process.env.SYNTH_URL ?? "http://localhost:8082",
    },
  },
  build: {
    outDir: "dist",
  },
  test: {
    environment: "jsdom",
    setupFiles: ["./src/setupTests.ts"],
    testTimeout: TEST_TIMEOUT_MS,
  },
});
