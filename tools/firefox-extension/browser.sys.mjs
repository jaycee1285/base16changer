// Installed privileged code. Profiles supply palette data, never executable code.
import { Subprocess } from "resource://gre/modules/Subprocess.sys.mjs";
import { setTimeout, clearTimeout } from "resource://gre/modules/Timer.sys.mjs";

const LOG = "[base16changer]";
const windows = new Map();
let started = false;
let stopping = false;
let watcher = null;
let retryTimer = null;
let latest = null;
let sequence = 0;

function status(state, detail = "") {
  Services.prefs.setStringPref("base16changer.status", `${state}${detail ? ": " + detail : ""}`);
  if (Services.prefs.getBoolPref("base16changer.diagnostics", false)) {
    const file = PathUtils.join(Services.dirsvc.get("ProfD", Ci.nsIFile).path, "base16-live-status.json");
    const samples = [...windows.keys()].map(win => {
      const root = win.document.documentElement;
      const nav = win.document.getElementById("nav-bar");
      return { private: root.getAttribute("privatebrowsingmode") === "temporary",
        name: root.getAttribute("base16-theme-name"),
        background: win.getComputedStyle(root).getPropertyValue("--mm-bg").trim(),
        surface: win.getComputedStyle(root).getPropertyValue("--mm-toolbar-bg").trim(),
        toolbar: nav && win.getComputedStyle(nav).backgroundColor,
        navSurface: nav && win.getComputedStyle(nav).getPropertyValue("--mm-toolbar-bg").trim(),
        lwt: root.style.getPropertyValue("--lwt-accent-color"),
        themeActive: root.hasAttribute("lwtheme"),
        sidebar: win.SidebarController.currentID,
        sidebarURI: win.document.getElementById("sidebar")?.currentURI?.spec };
    });
    IOUtils.writeJSON(file, { state, detail, sequence, windows: samples, at: new Date().toISOString() })
      .catch(error => console.error(LOG, "diagnostics", error));
  }
}

function applyWindow(win, payload) {
  const previous = windows.get(win);
  const uri = "data:text/css;charset=utf-8," + encodeURIComponent(payload.chromeCSS);
  if (previous !== uri) {
    const utils = win.windowUtils;
    utils.loadSheetUsingURIString(uri, utils.USER_SHEET);
    if (previous) utils.removeSheetUsingURIString(previous, utils.USER_SHEET);
    windows.set(win, uri);
  }
  win.document.documentElement.setAttribute("base16-theme-name", payload.name);
  win.document.documentElement.style.setProperty("color-scheme", payload.mode);
}

function accept(payload) {
  if (payload?.version !== 1 || typeof payload.name !== "string" ||
      !["light", "dark"].includes(payload.mode) || typeof payload.chromeCSS !== "string" ||
      payload.chromeCSS.length > 500000) throw new Error("invalid browser palette payload");
  latest = payload;
  sequence++;
  for (const win of windows.keys()) {
    try { applyWindow(win, payload); }
    catch (error) { console.error(LOG, "window palette", error); }
  }
  status("applied", payload.name);
}

function addWindow(win) {
  if (win.location.href !== "chrome://browser/content/browser.xhtml" || windows.has(win)) return;
  windows.set(win, "");
  win.addEventListener("unload", () => windows.delete(win), { once: true });
  if (latest) {
    try { applyWindow(win, latest); }
    catch (error) { console.error(LOG, "new window palette", error); }
    status("applied", latest.name);
  }
}

export function start(binary) {
  if (started || !Services.prefs.getBoolPref("base16changer.live", false)) return;
  started = true;
  const observer = { observe: addWindow };
  Services.obs.addObserver(observer, "browser-delayed-startup-finished");
  for (const win of Services.wm.getEnumerator("navigator:browser")) addWindow(win);
  Services.obs.addObserver(() => {
    stopping = true;
    clearTimeout(retryTimer);
    watcher?.kill();
    Services.obs.removeObserver(observer, "browser-delayed-startup-finished");
  }, "quit-application");

  const themeFile = Services.env.get("BASE16_THEME_FILE");
  const args = ["-browser-watch", ...(themeFile ? ["-theme-file", themeFile] : [])];
  async function watch() {
    let delay = 1000;
    while (!stopping) {
      let process = null;
      let errors = null;
      try {
        status("connecting");
        watcher = await Subprocess.call({ command: binary, arguments: args, stdin: "pipe", stderr: "pipe" });
        process = watcher;
        if (stopping) {
          process.kill();
          await process.wait();
          break;
        }
        errors = (async () => {
          for (;;) {
            const chunk = await process.stderr.readString();
            if (!chunk) break;
            console.error(LOG, chunk.trim());
            status("waiting", chunk.trim());
          }
        })();
        let buffer = "";
        for (;;) {
          const chunk = await process.stdout.readString();
          if (!chunk) break;
          buffer += chunk;
          if (buffer.length > 2000000) throw new Error("oversize watcher output");
          let newline;
          while ((newline = buffer.indexOf("\n")) >= 0) {
            const line = buffer.slice(0, newline);
            buffer = buffer.slice(newline + 1);
            if (!line) continue;
            try { accept(JSON.parse(line)); delay = 1000; }
            catch (error) { console.error(LOG, "palette", error); }
          }
        }
        await Promise.all([process.wait(), errors]);
      } catch (error) {
        console.error(LOG, "watcher", error);
        process?.kill();
        if (process) await Promise.allSettled([process.wait(), errors]);
      }
      watcher = null;
      if (!stopping) {
        status("reconnecting");
        await new Promise(resolve => { retryTimer = setTimeout(resolve, delay); });
        delay = Math.min(delay * 2, 30000);
      }
    }
  }
  void watch();
}
