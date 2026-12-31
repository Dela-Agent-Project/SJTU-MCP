import { readFileSync, writeFileSync } from "node:fs";

// Keep the wheel geometry identical to the site's theme-aware favicon.
const source = readFileSync("web/favicon.svg", "utf8");
const theme = /<style\b[^>]*>[\s\S]*?<\/style>/i;
if (!theme.test(source) || !source.includes("currentColor")) {
  throw new Error("Expected a theme-aware wheel in web/favicon.svg");
}

const wheel = source.replace(/<svg\b/, '<svg width="1024" height="1024"');
const ink = wheel.replaceAll("currentColor", "#171717");
const white = wheel.replaceAll("currentColor", "#f4f4f6");
const title = "<title>SJTU-MCP</title>";
const tile = `<defs>
    <linearGradient id="graphite" x1="25%" y1="0%" x2="75%" y2="100%">
      <stop stop-color="#60697c"/>
      <stop offset=".55" stop-color="#353b49"/>
      <stop offset="1" stop-color="#1c1c21"/>
    </linearGradient>
  </defs>
  <rect width="32" height="32" rx="7.5" fill="url(#graphite)"/>
  <rect x=".2" y=".2" width="31.6" height="31.6" rx="7.3" fill="none" stroke="#fff" stroke-opacity=".18" stroke-width=".4"/>`;

writeFileSync("wheel-ink.svg", ink.replace(theme, title));
writeFileSync("wheel-white.svg", white.replace(theme, title));
writeFileSync("icon.svg", white.replace(theme, `${title}\n  ${tile}`));
