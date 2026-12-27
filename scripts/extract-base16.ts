#!/usr/bin/env bun

import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { basename, extname, join, resolve } from "node:path";

type RGB = [number, number, number];
type Palette = Record<string, string>;

const args = process.argv.slice(2);
const input = args.find((a) => !a.startsWith("--"));
const outIdx = args.indexOf("--out");
const outDir = resolve(outIdx >= 0 ? args[outIdx + 1] : ".");
const harden = !args.includes("--raw");
const accentIdx = args.indexOf("--accent");
const accentOverrideRaw = accentIdx >= 0 ? args[accentIdx + 1] : null;
// Terminal formats (Kitty, Ghostty, Alacritty, Gogh) have no orange/brown
// slot, so base09/base0F get blended. Most specimens declare their own
// (13 of 18 on 2026-12-27) and the brown blends ran bright orange;
// --orange/--brown carry the source values through instead.
const orangeIdx = args.indexOf("--orange");
const orangeOverrideRaw = orangeIdx >= 0 ? args[orangeIdx + 1] : null;
const brownIdx = args.indexOf("--brown");
const brownOverrideRaw = brownIdx >= 0 ? args[brownIdx + 1] : null;

if (!input) {
  console.error("usage: bun run extract-base16.ts <input> [--out <dir>] [--accent <RRGGBB>] [--orange <RRGGBB>] [--brown <RRGGBB>] [--raw]");
  process.exit(2);
}

for (const [flag, raw] of [["--accent", accentOverrideRaw], ["--orange", orangeOverrideRaw], ["--brown", brownOverrideRaw]] as const) {
  if (raw && !/^#?[0-9a-fA-F]{6}$/.test(raw)) {
    console.error(`invalid ${flag} ${raw}: expected exactly six hex digits`);
    process.exit(2);
  }
}

const inputPath = resolve(input);
const content = readFileSync(inputPath, "utf8");

function cleanHex(hex: string): string {
  const m = hex.match(/#?([0-9a-fA-F]{6})/);
  if (!m) throw new Error(`invalid hex: ${hex}`);
  return `#${m[1].toLowerCase()}`;
}

function bare(hex: string): string {
  return cleanHex(hex).slice(1);
}

function hexToRgb(hex: string): RGB {
  const n = parseInt(cleanHex(hex).slice(1), 16);
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255];
}

function rgbToHex([r, g, b]: RGB): string {
  return "#" + [r, g, b].map((v) => Math.max(0, Math.min(255, Math.round(v))).toString(16).padStart(2, "0")).join("");
}

function mix(a: string, b: string, t: number): string {
  const ar = hexToRgb(a), br = hexToRgb(b);
  return rgbToHex([ar[0] + (br[0] - ar[0]) * t, ar[1] + (br[1] - ar[1]) * t, ar[2] + (br[2] - ar[2]) * t]);
}

function luminance(hex: string): number {
  const srgb = hexToRgb(hex).map((v) => {
    const c = v / 255;
    return c <= 0.03928 ? c / 12.92 : Math.pow((c + 0.055) / 1.055, 2.4);
  });
  return 0.2126 * srgb[0] + 0.7152 * srgb[1] + 0.0722 * srgb[2];
}

function contrast(a: string, b: string): number {
  const l1 = luminance(a), l2 = luminance(b);
  const hi = Math.max(l1, l2), lo = Math.min(l1, l2);
  return (hi + 0.05) / (lo + 0.05);
}

function hsl(hex: string): { h: number; s: number; l: number } {
  const [r0, g0, b0] = hexToRgb(hex).map((v) => v / 255);
  const max = Math.max(r0, g0, b0), min = Math.min(r0, g0, b0);
  const l = (max + min) / 2;
  let h = 0, s = 0;
  if (max !== min) {
    const d = max - min;
    s = l > 0.5 ? d / (2 - max - min) : d / (max + min);
    if (max === r0) h = (g0 - b0) / d + (g0 < b0 ? 6 : 0);
    else if (max === g0) h = (b0 - r0) / d + 2;
    else h = (r0 - g0) / d + 4;
    h *= 60;
  }
  return { h, s: s * 100, l: l * 100 };
}

function hslToHex(h: number, sPct: number, lPct: number): string {
  const s = sPct / 100;
  const l = lPct / 100;
  const c = (1 - Math.abs(2 * l - 1)) * s;
  const hp = (((h % 360) + 360) % 360) / 60;
  const x = c * (1 - Math.abs((hp % 2) - 1));
  let r1 = 0, g1 = 0, b1 = 0;
  if (hp < 1) [r1, g1, b1] = [c, x, 0];
  else if (hp < 2) [r1, g1, b1] = [x, c, 0];
  else if (hp < 3) [r1, g1, b1] = [0, c, x];
  else if (hp < 4) [r1, g1, b1] = [0, x, c];
  else if (hp < 5) [r1, g1, b1] = [x, 0, c];
  else [r1, g1, b1] = [c, 0, x];
  const m = l - c / 2;
  return rgbToHex([(r1 + m) * 255, (g1 + m) * 255, (b1 + m) * 255]);
}

function isBlue(hex: string): boolean {
  const x = hsl(hex);
  return x.s >= 15 && x.h >= 200 && x.h <= 260;
}

function topKey(key: string): string | null {
  const m = content.match(new RegExp(`(^|\\n)\\s*${key}\\s*[:=]\\s*["']?#?([0-9a-fA-F]{6})["']?`, "i"));
  return m ? cleanHex(m[2]) : null;
}

function textKey(key: string): string | null {
  const m = content.match(new RegExp(`^\\s*${key}\\s*[:=]\\s*["']?([^"'#\\n]+?)["']?\\s*(?:#.*)?$`, "im"));
  return m ? m[1].trim() : null;
}

function indented(parent: string, key: string): string | null {
  const lines = content.split(/\r?\n/);
  let inParent = false;
  for (const line of lines) {
    if (!inParent) {
      if (new RegExp(`^\\s*${parent}\\s*:`).test(line)) inParent = true;
      continue;
    }
    if (/^\S/.test(line) && !line.startsWith("#")) break;
    const m = line.match(new RegExp(`^\\s+${key}\\s*:\\s*["']?#?([0-9a-fA-F]{6})["']?`, "i"));
    if (m) return cleanHex(m[1]);
  }
  return null;
}

function toml(section: string, key: string): string | null {
  const lines = content.split(/\r?\n/);
  let inSection = false;
  for (const line of lines) {
    const head = line.match(/^\s*\[([^\]]+)\]\s*$/);
    if (head) {
      inSection = head[1] === section;
      continue;
    }
    if (!inSection) continue;
    const m = line.match(new RegExp(`^\\s*${key}\\s*=\\s*["']#?([0-9a-fA-F]{6})["']`));
    if (m) return cleanHex(m[1]);
  }
  return null;
}

function tomlValues(): Map<string, string> {
  const values = new Map<string, string>();
  let section = "";
  for (const line of content.split(/\r?\n/)) {
    const head = line.match(/^\s*\[([^\]]+)\]\s*$/);
    if (head) {
      section = head[1];
      continue;
    }
    const m = line.match(/^\s*([A-Za-z0-9_.-]+)\s*=\s*["']([^"']+)["']/);
    if (!m) continue;
    const key = section ? `${section}.${m[1]}` : m[1];
    values.set(key, m[2]);
  }
  return values;
}

function resolveTomlExpr(values: Map<string, string>, expr: string, seen = new Set<string>()): string | null {
  const raw = expr.trim();
  if (/^#?[0-9a-fA-F]{6}$/.test(raw)) return cleanHex(raw);

  const ref = raw.match(/^[A-Za-z0-9_.-]+$/);
  if (ref) {
    if (seen.has(raw)) return null;
    const next = values.get(raw);
    if (!next) return null;
    seen.add(raw);
    return resolveTomlExpr(values, next, seen);
  }

  const mixMatch = raw.match(/^mix\(([^,]+),\s*([^,]+),\s*([0-9.]+)\)$/);
  if (mixMatch) {
    const a = resolveTomlExpr(values, mixMatch[1].trim(), seen);
    const b = resolveTomlExpr(values, mixMatch[2].trim(), seen);
    return a && b ? mix(a, b, Number(mixMatch[3])) : null;
  }

  const toneMatch = raw.match(/^(darken|lighten|brighten)\(([^,]+),\s*(-?[0-9.]+)\)$/);
  if (toneMatch) {
    const base = resolveTomlExpr(values, toneMatch[2].trim(), seen);
    if (!base) return null;
    const amount = Number(toneMatch[3]);
    if (toneMatch[1] === "darken") return mix(base, "#000000", amount);
    if (toneMatch[1] === "lighten") return mix(base, "#ffffff", amount);
    return amount >= 0 ? mix(base, "#ffffff", amount) : mix(base, "#000000", Math.abs(amount));
  }

  return null;
}

function inferVariant(p: Palette): "light" | "dark" {
  const declared = (textKey("variant") ?? "").toLowerCase();
  if (declared === "light" || declared === "dark") return declared;
  return luminance(p.base00) > luminance(p.base05) ? "light" : "dark";
}

function accentFor(p: Palette): string {
  if (accentOverrideRaw) {
    return nearestReadableHue(cleanHex(accentOverrideRaw), [p.base00, p.base01]);
  }
  const explicitCandidates = [
    topKey("accent"), topKey("cursor"), topKey("cursor-color"),
    topKey("active_border_color"), topKey("active_tab_background"),
    topKey("bell_border_color"), toml("colors.cursor", "cursor"),
  ];
  for (const explicit of explicitCandidates) {
    if (explicit && !isBlue(explicit) && contrast(explicit, p.base00) >= 4.5 && contrast(explicit, p.base01) >= 4.5) return explicit;
  }
  for (const key of ["base08", "base09", "base0E", "base0F", "base0B", "base0C", "base0D"]) {
    const color = p[key];
    if (!color) continue;
    if (key !== "base0D" && isBlue(color)) continue;
    if (hsl(color).s < 25) continue;
    if (contrast(color, p.base00) >= 4.5 && contrast(color, p.base01) >= 4.5) return color;
  }
  return p.base0D;
}

function bestReadable(bg: string, candidates: string[]): string {
  let best = candidates[0];
  let bestRatio = -1;
  for (const c of candidates) {
    const r = contrast(c, bg);
    if (r > bestRatio) {
      best = c;
      bestRatio = r;
    }
  }
  return best;
}

function passesAll(fg: string, bgs: string[], threshold = 4.5): boolean {
  return bgs.every((bg) => contrast(fg, bg) >= threshold);
}

function nearestReadableHue(hex: string, bgs: string[], threshold = 4.5): string {
  if (passesAll(hex, bgs, threshold)) return hex;
  const original = hsl(hex);
  let best: { hex: string; delta: number; ratio: number } | null = null;
  for (let s = Math.max(20, original.s); s <= 100; s += 5) {
    for (let l = 2; l <= 98; l += 1) {
      const candidate = hslToHex(original.h, s, l);
      const ratios = bgs.map((bg) => contrast(candidate, bg));
      const minRatio = Math.min(...ratios);
      if (minRatio < threshold) continue;
      const delta = Math.abs(l - original.l) + Math.abs(s - original.s) * 0.15;
      if (!best || delta < best.delta || (delta === best.delta && minRatio > best.ratio)) {
        best = { hex: candidate, delta, ratio: minRatio };
      }
    }
  }
  return best?.hex ?? bestReadable(bgs[0], [hex, "#000000", "#ffffff"]);
}

function hardenPalette(p: Palette): Palette {
  const next = { ...p };
  if (contrast(next.base05, next.base00) < 4.5) {
    next.base05 = bestReadable(next.base00, [next.base05, next.base06, next.base07, "#000000", "#ffffff"]);
  }

  // Base16changer uses base01/base02 as UI surfaces. Some upstream "base16"
  // specimens use chromatic slots there; normalize when they are not a quiet
  // ramp from the primary background.
  if (contrast(next.base01, next.base00) > 2.25 || contrast(next.base05, next.base01) < 4.5) {
    next.base01 = mix(next.base00, next.base05, 0.1);
  }
  if (contrast(next.base02, next.base00) > 3.0 || contrast(next.base05, next.base02) < 4.5) {
    next.base02 = mix(next.base00, next.base05, 0.2);
  }
  if (contrast(next.base04, next.base00) < 4.5) {
    next.base04 = mix(next.base00, next.base05, 0.55);
  }
  next.base04 = nearestReadableHue(next.base04, [next.base00]);
  if (contrast(next.base06, next.base00) < 4.5) {
    next.base06 = mix(next.base00, next.base05, 0.8);
  }
  if (contrast(next.base07, next.base00) < 4.5) {
    next.base07 = bestReadable(next.base00, [next.base07, next.base06, next.base05, "#000000", "#ffffff"]);
  }
  next.base03 = nearestReadableHue(next.base03, [next.base00]);

  const readableSurfaces = [next.base00, next.base01];
  for (const key of ["base08", "base0A", "base0B", "base0C", "base0D", "base0E"]) {
    next[key] = nearestReadableHue(next[key], readableSurfaces);
  }
  // Orange/brown only need the primary surface: they color numbers and markers,
  // not UI on base01, and a source value the WCAG gate accepts should survive
  // (John, 2026-12-27: "A to AA-ish is fine"; heatshield fe6700 was being pulled to ff9247).
  for (const key of ["base09", "base0F"]) {
    next[key] = nearestReadableHue(next[key], [next.base00]);
  }

  // Keep fuzzel/GTK selection text readable. This intentionally allows a more
  // visible selection band than the canonical Base16 low-contrast base02 ramp.
  if (contrast(next.base05, next.base02) < 4.5) {
    const source = next.base02;
    const sourceHsl = hsl(source);
    let best: { hex: string; delta: number } | null = null;
    for (let l = 2; l <= 98; l += 1) {
      const candidate = hslToHex(sourceHsl.h, Math.max(15, sourceHsl.s), l);
      if (contrast(next.base05, candidate) < 4.5) continue;
      if (contrast(candidate, next.base00) < 1.2 || contrast(candidate, next.base01) < 1.2) continue;
      const delta = Math.abs(l - sourceHsl.l);
      if (!best || delta < best.delta) best = { hex: candidate, delta };
    }
    if (best) next.base02 = best.hex;
  }
  return next;
}

function terminalPalette(nameToHex: (name: string) => string | null): Palette | null {
  const bg = nameToHex("background");
  const fg = nameToHex("foreground");
  const colors = Array.from({ length: 16 }, (_, i) => nameToHex(`color${i}`));
  if (!bg || !fg || colors.some((c) => !c)) return null;
  const red = colors[1]!, yellow = colors[3]!;
  const orange = orangeOverrideRaw ? cleanHex(orangeOverrideRaw) : mix(red, yellow, 0.5);
  const brown = brownOverrideRaw ? cleanHex(brownOverrideRaw) : mix(orange, bg, 0.4);
  return {
    base00: bg,
    base01: mix(bg, fg, 0.1),
    base02: mix(bg, fg, 0.2),
    base03: colors[8]!,
    base04: mix(bg, fg, 0.4),
    base05: fg,
    base06: mix(bg, fg, 0.8),
    base07: colors[15]!,
    base08: red,
    base09: orange,
    base0A: yellow,
    base0B: colors[2]!,
    base0C: colors[6]!,
    base0D: colors[4]!,
    base0E: colors[5]!,
    base0F: brown,
  };
}

function parseKitty(): Palette | null {
  return terminalPalette((name) => {
    const key = name === "background" || name === "foreground" ? name : name.replace("color", "color");
    const m = content.match(new RegExp(`^\\s*${key}\\s*(?:=\\s*["']?)?#?([0-9a-fA-F]{6})\\b`, "im"));
    return m ? cleanHex(m[1]) : null;
  });
}

function parseAlacritty(): Palette | null {
  const bg = toml("colors.primary", "background") ?? toml("base", "background");
  const fg = toml("colors.primary", "foreground") ?? toml("base", "foreground");
  const normal = ["black", "red", "green", "yellow", "blue", "magenta", "cyan", "white"].map((k) => toml("colors.normal", k));
  const bright = ["black", "red", "green", "yellow", "blue", "magenta", "cyan", "white"].map((k) => toml("colors.bright", k));
  if (bg && fg && normal.every(Boolean) && bright.every(Boolean)) {
    const all = [...normal, ...bright] as string[];
    return terminalPalette((name) => {
      if (name === "background") return bg;
      if (name === "foreground") return fg;
      const idx = Number(name.replace("color", ""));
      return all[idx] ?? null;
    });
  }
  return null;
}

function parsePaletteDsl(): Palette | null {
  const values = tomlValues();
  const get = (key: string) => {
    const expr = values.get(key);
    return expr ? resolveTomlExpr(values, expr) : null;
  };
  const bg = get("base.background");
  const fg = get("base.foreground");
  const ansi = ["black", "red", "green", "yellow", "blue", "magenta", "cyan", "white"].map((k) => get(`ansi.${k}`));
  const bright = ["black", "red", "green", "yellow", "blue", "magenta", "cyan", "white"].map((k) => get(`ansi.bright.${k}`));
  if (!bg || !fg || ansi.some((c) => !c) || bright.some((c) => !c)) return null;
  const all = [...ansi, ...bright] as string[];
  return terminalPalette((name) => {
    if (name === "background") return bg;
    if (name === "foreground") return fg;
    const idx = Number(name.replace("color", ""));
    return all[idx] ?? null;
  });
}

function parseBase16(): Palette | null {
  const p: Palette = {};
  for (const key of ["base00", "base01", "base02", "base03", "base04", "base05", "base06", "base07", "base08", "base09", "base0A", "base0B", "base0C", "base0D", "base0E", "base0F"]) {
    const v = indented("palette", key) ?? topKey(key);
    if (!v) return null;
    p[key] = v;
  }
  return p;
}

function parseGogh(): Palette | null {
  return terminalPalette((name) => {
    if (name === "background" || name === "foreground") return topKey(name);
    const idx = Number(name.replace("color", ""));
    const goghIdx = idx + 1;
    const key = `color_${String(goghIdx).padStart(2, "0")}`;
    return topKey(key);
  });
}

function parseGhostty(): Palette | null {
  const entries = new Map<number, string>();
  for (const line of content.split(/\r?\n/)) {
    const m = line.match(/^\s*palette\s*=\s*(\d{1,2})\s*=\s*#?([0-9a-fA-F]{6})\s*(?:#.*)?$/);
    if (m) entries.set(Number(m[1]), cleanHex(m[2]));
  }
  if (entries.size !== 16 || Array.from({ length: 16 }, (_, i) => entries.has(i)).some((present) => !present)) return null;
  return terminalPalette((name) => {
    if (name === "background" || name === "foreground") return topKey(name);
    return entries.get(Number(name.replace("color", ""))) ?? null;
  });
}

function slugify(s: string): string {
  return s.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "") || "scheme";
}

function titleFromFile(path: string): string {
  return basename(path, extname(path)).replace(/[-_]+/g, " ").replace(/\b\w/g, (m) => m.toUpperCase());
}

const rawPalette = parseBase16() ?? parseGogh() ?? parseKitty() ?? parseGhostty() ?? parseAlacritty() ?? parsePaletteDsl();
if (!rawPalette) {
  console.error(`could not parse ${inputPath}; inspect manually and map named colors to base16 slots`);
  process.exit(1);
}

const palette = harden ? hardenPalette(rawPalette) : rawPalette;
const name = textKey("name") ?? textKey("scheme") ?? titleFromFile(inputPath);
const variant = inferVariant(palette);
const accent = accentFor(palette);
const yaml = [
  'system: "base16"',
  `name: "${name.replace(/"/g, '\\"')}"`,
  'author: "Converted with base16convert"',
  `variant: "${variant}"`,
  `accent: "${bare(accent)}"`,
  "palette:",
  ...["base00", "base01", "base02", "base03", "base04", "base05", "base06", "base07", "base08", "base09", "base0A", "base0B", "base0C", "base0D", "base0E", "base0F"].map((k) => `  ${k}: "${palette[k]}"`),
  "",
].join("\n");

mkdirSync(outDir, { recursive: true });
const outPath = join(outDir, `${slugify(name)}.yaml`);
writeFileSync(outPath, yaml);
console.log(outPath);
