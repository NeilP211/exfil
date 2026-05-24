import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  // The WASM client crate is built into the sibling ../client/pkg directory,
  // outside the web root; allow the dev server to serve it.
  server: { fs: { allow: [".."] } },
  test: { environment: "node" },
});
