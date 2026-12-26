const urlEl = document.getElementById("url");
const tokenEl = document.getElementById("token");
const statusEl = document.getElementById("status");
chrome.storage.local.get("relay").then(({ relay }) => {
  if (relay?.url) urlEl.value = relay.url;
  if (relay?.token) tokenEl.value = relay.token;
});
document.getElementById("save").addEventListener("click", async () => {
  const url = urlEl.value.trim() || "ws://127.0.0.1:8423/browser/ws";
  const token = tokenEl.value.trim();
  await chrome.storage.local.set({ relay: { url, token } });
  statusEl.textContent = "已保存，扩展会自动重连。";
});
