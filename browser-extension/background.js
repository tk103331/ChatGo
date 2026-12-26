// ChatGo Browser Relay service worker.
// Connects to the local relay WebSocket and executes open/snapshot/click/type/
// screenshot commands in a dedicated "ChatGo" tab group.

let ws = null;
let reconnectTimer = null;
let relayUrl = "ws://127.0.0.1:8423/browser/ws";
let relayToken = "";

async function loadConfig() {
  const { relay } = await chrome.storage.local.get("relay");
  if (relay?.url) relayUrl = relay.url;
  if (relay?.token) relayToken = relay.token;
}

function connect() {
  if (ws && (ws.readyState === WebSocket.OPEN || ws.readyState === WebSocket.CONNECTING)) return;
  const sep = relayUrl.includes("?") ? "&" : "?";
  const url = relayUrl + (relayToken ? `${sep}token=${encodeURIComponent(relayToken)}&name=${encodeURIComponent("Chrome Extension")}` : "");
  try {
    ws = new WebSocket(url);
  } catch {
    scheduleReconnect();
    return;
  }
  ws.onopen = () => {
    ws.send(JSON.stringify({ type: "hello", name: "Chrome Extension" }));
  };
  ws.onmessage = async (ev) => {
    let msg;
    try { msg = JSON.parse(ev.data); } catch { return; }
    if (msg.type !== "cmd") return;
    try {
      const data = await handle(msg.action, msg.params || {});
      ws.send(JSON.stringify({ type: "result", id: msg.id, ok: true, data }));
    } catch (e) {
      ws.send(JSON.stringify({ type: "result", id: msg.id, ok: false, error: String(e?.message || e) }));
    }
  };
  ws.onclose = () => { ws = null; scheduleReconnect(); };
  ws.onerror = () => { try { ws.close(); } catch {} };
}

function scheduleReconnect() {
  if (reconnectTimer) return;
  reconnectTimer = setTimeout(() => {
    reconnectTimer = null;
    loadConfig().then(connect);
  }, 1500);
}

async function groupForTab(tab) {
  if (!chrome.tabs.group || !chrome.tabGroups) return;
  const groups = await chrome.tabGroups.query({ title: "ChatGo" });
  const groupId = groups.length ? groups[0].id : undefined;
  try {
    const id = await chrome.tabs.group(groupId ? { groupId, tabIds: [tab.id] } : { tabIds: [tab.id] });
    await chrome.tabGroups.update(id, { title: "ChatGo", color: "blue" });
  } catch {}
}

async function activeTabId(params) {
  if (params.tabId) return params.tabId;
  let [tab] = await chrome.tabs.query({ active: true, lastFocusedWindow: true });
  if (!tab) {
    const tabs = await chrome.tabs.query({});
    tab = tabs.find((t) => t.groupId && t.groupId !== -1) || tabs[0];
  }
  if (!tab) throw new Error("no browser tab available");
  return tab.id;
}

async function handle(action, params) {
  switch (action) {
    case "status":
      return { ok: true, connected: true };
    case "open": {
      if (!params.url) throw new Error("url is required");
      const tab = await chrome.tabs.create({ url: params.url, active: false });
      await groupForTab(tab);
      return { tabId: tab.id, url: params.url };
    }
    case "snapshot": {
      const tabId = await activeTabId(params);
      const [{ result }] = await chrome.scripting.executeScript({
        target: { tabId },
        func: () => {
          const sel = 'a,button,input,textarea,select,[role="button"],[contenteditable="true"]';
          const els = Array.from(document.querySelectorAll(sel)).filter((el) => {
            const r = el.getBoundingClientRect();
            const s = getComputedStyle(el);
            return r.width > 0 && r.height > 0 && s.visibility !== "hidden" && s.display !== "none";
          });
          const lines = [];
          els.forEach((el, i) => {
            const ref = "e" + (i + 1);
            el.setAttribute("data-chatgo-ref", ref);
            const label = (el.innerText || el.getAttribute("aria-label") || el.getAttribute("placeholder") || el.value || "").trim().replace(/\s+/g, " ").slice(0, 100);
            const kind = el.tagName.toLowerCase() + (el.type ? ":" + el.type : "");
            const href = el.getAttribute("href") || "";
            lines.push(`${ref} ${kind} ${label}${href ? " -> " + href : ""}`.trim());
          });
          return { title: document.title, url: location.href, text: lines.join("\n"), count: lines.length };
        },
      });
      return result;
    }
    case "click": {
      const tabId = await activeTabId(params);
      if (!params.ref) throw new Error("ref is required");
      const [{ result }] = await chrome.scripting.executeScript({
        target: { tabId },
        args: [params.ref],
        func: (ref) => {
          const el = document.querySelector(`[data-chatgo-ref="${CSS.escape(ref)}"]`);
          if (!el) return { ok: false, error: "ref not found; take a new snapshot" };
          el.scrollIntoView({ block: "center" });
          el.click();
          return { ok: true };
        },
      });
      if (!result.ok) throw new Error(result.error);
      return result;
    }
    case "type": {
      const tabId = await activeTabId(params);
      if (!params.ref) throw new Error("ref is required");
      const [{ result }] = await chrome.scripting.executeScript({
        target: { tabId },
        args: [params.ref, params.text || "", !!params.enter],
        func: (ref, text, enter) => {
          const el = document.querySelector(`[data-chatgo-ref="${CSS.escape(ref)}"]`);
          if (!el) return { ok: false, error: "ref not found; take a new snapshot" };
          el.focus();
          if ("value" in el) {
            const proto = el.tagName === "TEXTAREA" ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
            const setter = Object.getOwnPropertyDescriptor(proto, "value")?.set;
            if (setter) setter.call(el, text); else el.value = text;
          } else {
            el.textContent = text;
          }
          el.dispatchEvent(new Event("input", { bubbles: true }));
          el.dispatchEvent(new Event("change", { bubbles: true }));
          if (enter) {
            el.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", code: "Enter", bubbles: true }));
            el.dispatchEvent(new KeyboardEvent("keyup", { key: "Enter", code: "Enter", bubbles: true }));
          }
          return { ok: true };
        },
      });
      if (!result.ok) throw new Error(result.error);
      return result;
    }
    case "screenshot": {
      const format = params.format === "jpeg" ? "jpeg" : "png";
      const dataUrl = await chrome.tabs.captureVisibleTab({ format, quality: 80 });
      return { dataUrl };
    }
    default:
      throw new Error("unknown action: " + action);
  }
}

chrome.runtime.onInstalled.addListener(() => loadConfig().then(connect));
chrome.runtime.onStartup.addListener(() => loadConfig().then(connect));
chrome.storage.onChanged.addListener(() => {
  if (ws) { try { ws.close(); } catch {} }
  loadConfig().then(connect);
});
loadConfig().then(connect);
