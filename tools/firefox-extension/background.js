// One browser-owned native connection follows this machine's theme snapshot.
const HOST = "base16accent";
const SIDEBERY = "sidebery-vaultadd@jaycee1285";
let latest = null;
let port = null;
let reconnectTimer = null;
let reconnectDelay = 500;
let stopping = false;
let applying = Promise.resolve();
let windowRetryTimer = null;

async function themeWindow(win, payload) {
  try {
    await browser.theme.update(win.id, win.incognito ? payload.privateTheme : payload.theme);
    return true;
  } catch (error) {
    // A window closing during an apply must not block every other window.
    const stillOpen = await browser.windows.get(win.id).then(() => true, () => false);
    if (!stillOpen) return true;
    console.error("base16changer: window palette", win.id, error);
    return false;
  }
}

async function apply(payload) {
  if (stopping) return;
  if (payload?.version !== 1 || !["light", "dark"].includes(payload.mode) ||
      typeof payload.name !== "string" || typeof payload.sideberyCSS !== "string" ||
      !payload.theme?.colors || !payload.privateTheme?.colors) throw new Error("invalid native palette");
  const wins = await browser.windows.getAll();
  let retry = false;
  for (const win of wins) {
    if (!await themeWindow(win, payload)) retry = true;
  }
  latest = payload;
  reconnectDelay = 500;
  // Sidebery pulls this cache when a sidebar opens after the update.
  await browser.runtime.sendMessage(SIDEBERY, {
    type: "BASE16_PALETTE", version: 1, name: payload.name,
    mode: payload.mode, sideberyCSS: payload.sideberyCSS,
  }).catch(() => {});
  clearTimeout(windowRetryTimer);
  if (retry && !stopping) {
    windowRetryTimer = setTimeout(() => {
      applying = applying.then(() => latest && apply(latest)).catch(error => console.error("base16changer:", error));
    }, 1000);
  }
}

function connect() {
  if (stopping) return;
  try {
    port = browser.runtime.connectNative(HOST);
    port.onMessage.addListener(payload => {
      applying = applying.then(() => apply(payload)).catch(error => console.error("base16changer:", error));
    });
    port.onDisconnect.addListener(() => {
      console.warn("base16changer: native host disconnected", browser.runtime.lastError?.message || "");
      port = null;
      if (!stopping) {
        reconnectTimer = setTimeout(connect, reconnectDelay);
        reconnectDelay = Math.min(reconnectDelay * 2, 30000);
      }
    });
  } catch (error) {
    console.error("base16changer: native connect", error);
    reconnectTimer = setTimeout(connect, reconnectDelay);
    reconnectDelay = Math.min(reconnectDelay * 2, 30000);
  }
}

browser.windows.onCreated.addListener(win => {
  applying = applying.then(async () => {
    if (stopping) return;
    if (latest && !await themeWindow(win, latest) && !stopping) {
      clearTimeout(windowRetryTimer);
      windowRetryTimer = setTimeout(() => {
        applying = applying.then(() => latest && apply(latest)).catch(error => console.error("base16changer:", error));
      }, 1000);
    }
  }).catch(error => console.error("base16changer: new window", error));
});
browser.runtime.onMessageExternal.addListener((message, sender) => {
  if (sender.id !== SIDEBERY || message?.type !== "BASE16_GET_PALETTE") return undefined;
  return Promise.resolve(latest && {
    type: "BASE16_PALETTE", version: 1, name: latest.name,
    mode: latest.mode, sideberyCSS: latest.sideberyCSS,
  });
});
window.addEventListener("unload", () => {
  stopping = true;
  clearTimeout(reconnectTimer);
  clearTimeout(windowRetryTimer);
  port?.disconnect();
});
connect();
