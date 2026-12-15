#!/usr/bin/env node
// Shared diagram pipeline: <site>/diagrams/*.excalidraw -> <site>/public/docs/diagrams/*.svg
//
// Zero dependencies, offline, deterministic: supports only the element subset the docs diagrams use
// (rectangle / ellipse / diamond / arrow / text) and does not chase excalidraw's
// hand-drawn texture (roughness is only passed through to the excalidraw app), emitting a clean architectural
// SVG for ImageZoom to embed in docs. Sources stay editable in excalidraw.app.
//
// Published through the agore.dev registry as `agore-diagram-renderer` and
// installed at scripts/lib/diagram-renderer.mjs. Each site keeps a thin
// scripts/render-diagrams.mjs wrapper that passes its own directories.
import { readdirSync, readFileSync, writeFileSync, mkdirSync, existsSync } from "node:fs";
import { join, basename } from "node:path";

const FONT =
  '-apple-system, "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", "Noto Sans CJK SC", sans-serif';
const PAD = 24;
const DASH = "9 6";

const esc = (s) =>
  String(s).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
const r2 = (n) => Math.round(n * 100) / 100;

function sceneBounds(els) {
  let minX = Infinity, minY = Infinity, maxX = -Infinity, maxY = -Infinity;
  const eat = (x, y) => {
    minX = Math.min(minX, x); minY = Math.min(minY, y);
    maxX = Math.max(maxX, x); maxY = Math.max(maxY, y);
  };
  for (const el of els) {
    if (el.type === "arrow") {
      for (const [px, py] of el.points ?? [[0, 0], [el.width ?? 0, el.height ?? 0]]) eat(el.x + px, el.y + py);
    } else {
      eat(el.x, el.y);
      eat(el.x + (el.width ?? 0), el.y + (el.height ?? 0));
    }
  }
  return { minX, minY, maxX, maxY };
}

function arrowHead(p1, p2, color, kind) {
  const dx = p2[0] - p1[0], dy = p2[1] - p1[1];
  const len = Math.hypot(dx, dy) || 1;
  const ux = dx / len, uy = dy / len;
  const px = -uy, py = ux;
  const tip = `${r2(p2[0])},${r2(p2[1])}`;
  if (kind === "arrow") {
    const w = 9;
    const a = [p2[0] - ux * w + px * w * 0.55, p2[1] - uy * w + py * w * 0.55];
    const b = [p2[0] - ux * w - px * w * 0.55, p2[1] - uy * w - py * w * 0.55];
    return `<polyline points="${r2(a[0])},${r2(a[1])} ${tip} ${r2(b[0])},${r2(b[1])}" fill="none" stroke="${color}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/>`;
  }
  // triangle (default filled arrow)
  const back = 11, half = 5.5;
  const base = [p2[0] - ux * back, p2[1] - uy * back];
  const a = [base[0] + px * half, base[1] + py * half];
  const b = [base[0] - px * half, base[1] - py * half];
  return `<polygon points="${tip} ${r2(a[0])},${r2(a[1])} ${r2(b[0])},${r2(b[1])}" fill="${color}"/>`;
}

function renderArrow(el, ox = 0, oy = 0) {
  const pts = (el.points ?? [[0, 0], [el.width ?? 0, el.height ?? 0]]).map(([px, py]) => [el.x + px + ox, el.y + py + oy]);
  const stroke = el.strokeColor ?? "#1e1e1e";
  const dash = el.strokeStyle === "dashed" ? ` stroke-dasharray="${DASH}"` : "";
  const d = pts.map((p, i) => `${i === 0 ? "M" : "L"} ${r2(p[0])} ${r2(p[1])}`).join(" ");
  let out = `<path d="${d}" fill="none" stroke="${stroke}" stroke-width="${el.strokeWidth ?? 2}" stroke-linecap="round" stroke-linejoin="round"${dash}/>`;
  const last = pts[pts.length - 1], prev = pts[pts.length - 2] ?? last;
  const head = el.endArrowhead ?? "triangle";
  if (head && head !== "none" && !(prev[0] === last[0] && prev[1] === last[1])) {
    out += arrowHead(prev, last, stroke, head);
  }
  const start = el.startArrowhead;
  if (start && start !== "none" && pts.length > 1) {
    out += arrowHead(pts[1], pts[0], stroke, start);
  }
  return out;
}

function renderText(el) {
  const fs = el.fontSize ?? 16, lh = el.lineHeight ?? 1.25;
  const lines = String(el.text ?? "").split("\n");
  const centered = el.textAlign === "center";
  const anchorX = centered ? el.x + (el.width ?? 0) / 2 : el.x;
  const anchor = centered ? `text-anchor="middle"` : "";
  const baseline = (i) => el.y + fs * (lh * (i + 0.5) + 0.36);
  const tspans = lines
    .map((l, i) => `<tspan x="${r2(anchorX)}" y="${r2(baseline(i))}">${esc(l)}</tspan>`)
    .join("");
  return `<text font-size="${fs}"${anchor ? " " + anchor : ""} fill="${el.strokeColor ?? "#1e1e1e"}">${tspans}</text>`;
}

function renderShape(el) {
  const stroke = el.strokeColor ?? "#1e1e1e";
  const fill = el.backgroundColor && el.backgroundColor !== "transparent" ? el.backgroundColor : "none";
  const dash = el.strokeStyle === "dashed" ? ` stroke-dasharray="${DASH}"` : "";
  const w = el.width ?? 0, h = el.height ?? 0;
  const common = `stroke="${stroke}" stroke-width="${el.strokeWidth ?? 2}"${dash}`;
  let body;
  if (el.type === "rectangle") {
    const rx = el.roundness?.type === 3 ? Math.min(12, Math.min(w, h) / 3) : 0;
    body = `<rect x="${r2(el.x)}" y="${r2(el.y)}" width="${r2(w)}" height="${r2(h)}" rx="${r2(rx)}" fill="${fill}" ${common}/>`;
  } else if (el.type === "ellipse") {
    body = `<ellipse cx="${r2(el.x + w / 2)}" cy="${r2(el.y + h / 2)}" rx="${r2(w / 2)}" ry="${r2(h / 2)}" fill="${fill}" ${common}/>`;
  } else if (el.type === "diamond") {
    const pts = [
      [el.x, el.y + h / 2], [el.x + w / 2, el.y], [el.x + w, el.y + h / 2], [el.x + w, el.y + h],
    ].map((p) => `${r2(p[0])},${r2(p[1])}`).join(" ");
    body = `<polygon points="${pts}" fill="${fill}" ${common} stroke-linejoin="round"/>`;
  } else {
    return "";
  }
  return body;
}

function renderScene(name, scene) {
  const els = scene.elements ?? [];
  const { minX, minY, maxX, maxY } = sceneBounds(els);
  const w = Math.ceil(maxX - minX + PAD * 2);
  const h = Math.ceil(maxY - minY + PAD * 2);
  const ox = PAD - minX, oy = PAD - minY;
  const parts = els.map((el) => {
    if (el.type === "arrow") return renderArrow(el, ox, oy);
    const shifted = { ...el, x: el.x + ox, y: el.y + oy };
    if (el.type === "text") return renderText(shifted);
    return renderShape(shifted);
  });
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${w} ${h}" width="${w}" height="${h}" font-family='${FONT}'>
<rect x="0" y="0" width="${w}" height="${h}" fill="#ffffff"/>
${parts.join("\n")}
</svg>
`;
  return { name, svg, w, h };
}

function failAnimated(name, reason) {
  throw new Error(`render-diagrams: ${name} ${reason}`);
}

// Animated SVGs are maintained by hand; this only checks constraints and copies bytes for deterministic output.
function validateAnimated(name, svg) {
  const viewBox = svg.match(/viewBox\s*=\s*["']([^"']+)["']/i);
  if (!viewBox) failAnimated(name, "missing viewBox");
  if (/<script[\s/>]/i.test(svg)) failAnimated(name, "contains <script>");
  if (/\b(?:href|xlink:href)\s*=\s*["'](?!#|data:)/i.test(svg)) {
    failAnimated(name, "references external href");
  }
  if (/url\(\s*["']?\s*(?:https?:)?\/\//i.test(svg)) failAnimated(name, "references external url()");
  if (!/<style[\s/>]/i.test(svg) && !/<(?:animate|animateTransform|animateMotion|set)[\s/>]/i.test(svg)) {
    failAnimated(name, "missing <style> or SMIL animation");
  }
  return viewBox[1];
}

/**
 * Render every `*.excalidraw` under `srcDir` to `outDir` and copy each
 * validated `animated/*.svg` alongside. Returns the number of files written.
 */
export function renderDiagrams({ srcDir, outDir, log = console.log }) {
  mkdirSync(outDir, { recursive: true });
  const files = existsSync(srcDir) ? readdirSync(srcDir).filter((f) => f.endsWith(".excalidraw")).sort() : [];
  const animatedDir = join(srcDir, "animated");
  const animated = existsSync(animatedDir)
    ? readdirSync(animatedDir).filter((f) => f.endsWith(".svg")).sort()
    : [];
  if (files.length === 0 && animated.length === 0) {
    log(`render-diagrams: no sources under ${srcDir}`);
    return { rendered: 0, copied: 0 };
  }
  for (const f of files) {
    const scene = JSON.parse(readFileSync(join(srcDir, f), "utf8"));
    const { name, svg, w, h } = renderScene(basename(f, ".excalidraw"), scene);
    writeFileSync(join(outDir, `${name}.svg`), svg);
    log(`render-diagrams: ${name}.svg (${w}x${h})`);
  }
  for (const f of animated) {
    const svg = readFileSync(join(animatedDir, f), "utf8");
    const viewBox = validateAnimated(f, svg);
    writeFileSync(join(outDir, f), svg);
    const dims = viewBox.trim().split(/\s+/).slice(2).join("x");
    log(`render-diagrams: ${f} (animated ${dims})`);
  }
  return { rendered: files.length, copied: animated.length };
}
