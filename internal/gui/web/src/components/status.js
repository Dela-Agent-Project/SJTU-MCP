// Quiet status dot indicators and floating bottom feedback capsule.

let pillTimer = null;

export function showStatus(msg, tone = "") {
  const el = document.querySelector("#status-pill");
  if (!el) return;
  if (pillTimer) clearTimeout(pillTimer);
  el.textContent = msg;
  el.className = `status-pill ${tone}`.trim();
  el.hidden = false;
  pillTimer = setTimeout(() => {
    el.hidden = true;
  }, 2600);
}

export function statusIndicatorHTML(st) {
  if (!st || st.state === "checking") {
    return '<span class="ind checking"><span class="dot"></span><span>检查中</span></span>';
  }
  switch (st.state) {
    case "connected":
      return '<span class="ind ok"><span class="dot"></span><span>已连接</span></span>';
    case "expired":
      return '<span class="ind warn"><span class="dot"></span><span>已过期</span></span>';
    case "unavailable":
      return '<span class="ind err"><span class="dot"></span><span>暂不可用</span></span>';
    default:
      return '<span class="ind"><span class="dot"></span><span>未连接</span></span>';
  }
}
