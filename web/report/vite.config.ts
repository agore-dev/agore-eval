import path from "node:path"
import { fileURLToPath } from "node:url"
import react from "@vitejs/plugin-react"
import tailwindcss from "@tailwindcss/vite"
import type { Plugin } from "vite"
import { defineConfig } from "vitest/config"

const __dirname = path.dirname(fileURLToPath(import.meta.url))

/**
 * Inlines every emitted JS/CSS asset into a single self-contained HTML file so
 * the report works when opened directly via file:// with zero network requests.
 */
function singleFileReport(): Plugin {
  return {
    name: "agore-single-file-report",
    apply: "build",
    enforce: "post",
    generateBundle(_options, bundle) {
      let html = ""
      let htmlKey = ""
      for (const [fileName, chunk] of Object.entries(bundle)) {
        if (chunk.type === "asset" && fileName.endsWith(".html")) {
          html = chunk.source as string
          htmlKey = fileName
        }
      }
      if (!html || !htmlKey) return

      // Inline stylesheets
      html = html.replace(
        /<link[^>]+rel="stylesheet"[^>]+href="([^"]+)"[^>]*>/g,
        (_match, href: string) => {
          const key = Object.keys(bundle).find((k) => href.endsWith(k))
          const asset = key ? bundle[key] : undefined
          if (asset && asset.type === "asset") {
            return `<style>${asset.source}</style>`
          }
          return ""
        },
      )

      // Inline module scripts (preserve the report-data placeholder script untouched)
      html = html.replace(
        /<script([^>]*?)src="([^"]+)"([^>]*)><\/script>/g,
        (_match, before: string, src: string, after: string) => {
          if (src.startsWith("http") || src.startsWith("//")) return _match
          const key = Object.keys(bundle).find((k) => src.endsWith(k))
          const chunk = key ? bundle[key] : undefined
          if (chunk && chunk.type === "chunk") {
            if (chunk.code.includes("__AGORE_REPORT_DATA__")) {
              throw new Error("bundled JS must not contain the literal __AGORE_REPORT_DATA__ token")
            }
            const code = chunk.code.replace(/<\/script/gi, "<\\/script")
            const attrs = `${before}${after}`.replace(/\s*crossorigin(="[^"]*")?/g, "")
            return `<script${attrs}>${code}</script>`
          }
          return ""
        },
      )

      // Remove modulepreload links (everything is already inlined)
      html = html.replace(/<link[^>]+rel="modulepreload"[^>]*>/g, "")
      // Remove any preconnect/dns-prefetch hints to external origins
      html = html.replace(/<link[^>]+rel="(?:preconnect|dns-prefetch)"[^>]*>/g, "")

      for (const forbidden of ["<script src=", "fonts.googleapis.com", "cdn."]) {
        if (html.includes(forbidden)) {
          throw new Error(`single-file report violates offline contract: found ${forbidden}`)
        }
      }

      for (const fileName of Object.keys(bundle)) {
        if (fileName !== htmlKey) delete bundle[fileName]
      }
      const htmlAsset = bundle[htmlKey]
      if (htmlAsset.type === "asset") {
        htmlAsset.source = html
        if (htmlKey !== "index.html") {
          delete bundle[htmlKey]
          bundle["index.html"] = { ...htmlAsset, fileName: "index.html" }
        }
      }
    },
  }
}

export default defineConfig({
  plugins: [react(), tailwindcss(), singleFileReport()],
  base: "./",
  resolve: {
    alias: {
      "@": path.resolve(__dirname, "./src"),
      "@fonts/inter-latin.woff2": path.resolve(
        __dirname,
        "node_modules/@fontsource-variable/inter/files/inter-latin-wght-normal.woff2",
      ),
      "@fonts/jetbrains-mono-latin.woff2": path.resolve(
        __dirname,
        "node_modules/@fontsource-variable/jetbrains-mono/files/jetbrains-mono-latin-wght-normal.woff2",
      ),
    },
  },
  build: {
    target: "es2022",
    cssCodeSplit: false,
    assetsInlineLimit: 100_000_000,
    chunkSizeWarningLimit: 1500,
  },
  test: {
    globals: true,
    environment: "jsdom",
    setupFiles: ["./vitest.setup.ts"],
    css: false,
  },
})
