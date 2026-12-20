import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

// A static page: relative asset paths let the built folder be served
// from anywhere, and the build lands outside the repository, where the
// prototype is tried, unless COWORK_PROTO_OUT names another folder.
export default defineConfig({
  base: "./",
  plugins: [react(), tailwindcss()],
  build: {
    outDir: process.env.COWORK_PROTO_OUT ?? "/var/tmp/garam/cowork-proto",
    emptyOutDir: true,
  },
});
