#!/usr/bin/env node
// Site binding for the shared diagram renderer (registry item
// `agore-diagram-renderer`, installed at scripts/lib/diagram-renderer.mjs).
// Renders diagrams/*.excalidraw and copies validated diagrams/animated/*.svg
// into public/docs/diagrams/. Run through ./dx diagrams.
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { renderDiagrams } from "./lib/diagram-renderer.mjs";

const docsRoot = join(dirname(fileURLToPath(import.meta.url)), "..");

renderDiagrams({
  srcDir: join(docsRoot, "diagrams"),
  outDir: join(docsRoot, "public", "docs", "diagrams"),
});
