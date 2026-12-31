// Shared DOM and clipboard utilities.
import { showStatus } from "../components/status.js";

export const $ = (sel, root = document) => root.querySelector(sel);
export const $$ = (sel, root = document) => Array.from(root.querySelectorAll(sel));

export function esc(str) {
  return String(str ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;");
}

export function errText(err) {
  if (!err) return "操作失败";
  return typeof err === "string" ? err : err.message || String(err);
}

export async function copyText(text, label = "已复制") {
  try {
    await navigator.clipboard.writeText(text);
    showStatus(label, "ok");
  } catch {
    const ta = document.createElement("textarea");
    let copied = false;
    try {
      ta.value = text;
      ta.style.position = "fixed";
      ta.style.opacity = "0";
      document.body.appendChild(ta);
      ta.select();
      copied = document.execCommand("copy");
    } catch {
      copied = false;
    } finally {
      ta.remove();
    }
    if (copied) showStatus(label, "ok");
    else showStatus("复制失败，请手动复制并核对内容", "err");
  }
}
