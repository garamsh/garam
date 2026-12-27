import { defineConfig, globalIgnores } from "eslint/config";
import nextTs from "eslint-config-next/typescript";

// Every app compiles this package's source with its own `@/` alias, so
// an `@/` import here would resolve inside whichever app imported it.
// A library of the format loads nothing else either (ADR-0457 §9).
const ownFilesAlone = {
  patterns: [
    {
      group: ["@/*"],
      message:
        "lib/remote-ts is compiled by each app: import its own files relatively.",
    },
  ],
};

export default defineConfig([
  ...nextTs,
  { rules: { "no-restricted-imports": ["error", ownFilesAlone] } },
  globalIgnores(["coverage/**"]),
]);
