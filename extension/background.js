
// LightVela Browser Bridge - background service worker
// Polls the local relay for commands from the LightVela bot and executes
// them in this Chrome via the debugger (CDP) API.
let polling = false;
let attached = new Set();

async function cfg() {
  const d = await chrome.storage.local.get(["relayUrl","token","enabled","blacklist"]);
  return { relayUrl: (d.relayUrl||"http://127.0.0.1:8765").replace(/\/$/,""),
           token: d.token||"", enabled: d.enabled !== false,
           blacklist: d.blacklist || ["bank","pay","alipay","wechat","wallet"] };
}
async function log(msg) {
  const d = await chrome.storage.local.get(["logs"]);
  const logs = (d.logs||[]).slice(-49); logs.push({t: Date.now(), msg});
  await chrome.storage.local.set({logs});
}
function blocked(url, list) { return list.some(k => url.toLowerCase().includes(k.toLowerCase())); }

async function attach(tabId) {
  if (attached.has(tabId)) return;
  await chrome.debugger.attach({tabId}, "1.3"); attached.add(tabId);
}
chrome.debugger.onDetach.addListener(src => { if (src.tabId) attached.delete(src.tabId); });
async function cdp(tabId, method, params={}) {
  await attach(tabId);
  return chrome.debugger.sendCommand({tabId}, method, params);
}
async function activeTab() {
  const [tab] = await chrome.tabs.query({active:true, currentWindow:true});
  if (!tab) throw new Error("no active tab");
  return tab;
}
async function evalJs(tabId, expr) {
  const r = await cdp(tabId, "Runtime.evaluate",
    {expression: expr, returnByValue: true, awaitPromise: true});
  if (r.exceptionDetails) throw new Error(r.exceptionDetails.text || "eval error");
  return r.result ? r.result.value : null;
}

const SNAPSHOT_JS = `(() => {
  const els = [...document.querySelectorAll('a,button,input,textarea,select,[role=button]')]
    .filter(e => e.offsetParent !== null).slice(0, 80)
    .map((e,i) => ({i, tag: e.tagName.toLowerCase(),
      text: (e.innerText||e.value||e.placeholder||'').trim().slice(0,80),
      sel: e.id ? '#'+e.id : ''}));
  return {url: location.href, title: document.title,
          text: document.body.innerText.slice(0, 6000), elements: els};
})()`;

async function exec(cmd) {
  const c = await cfg();
  const p = cmd.params || {};
  switch (cmd.action) {
    case "tabs.list": {
      const tabs = await chrome.tabs.query({});
      return tabs.map(t => ({id:t.id, title:t.title, url:t.url, active:t.active}));
    }
    case "tabs.open": {
      if (blocked(p.url||"", c.blacklist)) throw new Error("domain blacklisted");
      const t = await chrome.tabs.create({url: p.url});
      return {id: t.id, url: p.url};
    }
    case "tabs.close": await chrome.tabs.remove(p.tabId); return {closed: p.tabId};
    case "tabs.activate": await chrome.tabs.update(p.tabId, {active:true}); return {active: p.tabId};
    case "navigate": {
      if (blocked(p.url||"", c.blacklist)) throw new Error("domain blacklisted");
      const t = p.tabId ? await chrome.tabs.get(p.tabId) : await activeTab();
      await chrome.tabs.update(t.id, {url: p.url});
      return {id: t.id, url: p.url};
    }
    case "snapshot": {
      const t = p.tabId ? await chrome.tabs.get(p.tabId) : await activeTab();
      if (blocked(t.url||"", c.blacklist)) throw new Error("domain blacklisted");
      return evalJs(t.id, SNAPSHOT_JS);
    }
    case "click": {
      const t = p.tabId ? await chrome.tabs.get(p.tabId) : await activeTab();
      const js = p.selector
        ? `document.querySelector(${JSON.stringify(p.selector)})?.click(), 'clicked'`
        : `(()=>{const e=[...document.querySelectorAll('a,button,[role=button]')]
             .find(x=>(x.innerText||'').trim().includes(${JSON.stringify(p.text||"")}));
             if(!e) return 'not found'; e.click(); return 'clicked';})()`;
      return {result: await evalJs(t.id, js)};
    }
    case "type": {
      const t = p.tabId ? await chrome.tabs.get(p.tabId) : await activeTab();
      if (p.selector) await evalJs(t.id,
        `document.querySelector(${JSON.stringify(p.selector)})?.focus(), 'focused'`);
      await cdp(t.id, "Input.insertText", {text: p.text||""});
      if (p.enter) await cdp(t.id, "Input.dispatchKeyEvent",
        {type:"keyDown", key:"Enter", code:"Enter", windowsVirtualKeyCode:13});
      return {typed: (p.text||"").length};
    }
    case "scroll": {
      const t = p.tabId ? await chrome.tabs.get(p.tabId) : await activeTab();
      await evalJs(t.id, `window.scrollBy(0, ${Number(p.dy)||600}), 'scrolled'`);
      return {scrolled: Number(p.dy)||600};
    }
    case "screenshot": {
      const t = p.tabId ? await chrome.tabs.get(p.tabId) : await activeTab();
      const r = await cdp(t.id, "Page.captureScreenshot", {format:"png"});
      return {png_base64_len: r.data.length, png_base64: r.data};
    }
    case "wait": await new Promise(r => setTimeout(r, Math.min(p.ms||1000, 10000)));
      return {waited: p.ms||1000};
    default: throw new Error("unknown action: " + cmd.action);
  }
}

async function pollLoop() {
  if (polling) return; polling = true;
  while (true) {
    const c = await cfg();
    if (!c.enabled || !c.token) { await new Promise(r=>setTimeout(r,3000)); continue; }
    try {
      const resp = await fetch(c.relayUrl + "/poll", {headers: {"X-Token": c.token}});
      if (resp.ok || resp.status === 204)
        await chrome.storage.local.set({connected: true, lastSeen: Date.now()});
      if (resp.status === 204) continue;
      if (!resp.ok) throw new Error("relay " + resp.status);
      const cmd = await resp.json();
      await log("cmd: " + cmd.action);
      let out;
      try { out = {id: cmd.id, ok: true, result: await exec(cmd)}; }
      catch (e) { out = {id: cmd.id, ok: false, error: String(e.message||e)}; }
      await fetch(c.relayUrl + "/result", {method:"POST",
        headers: {"X-Token": c.token, "Content-Type":"application/json"},
        body: JSON.stringify(out)});
      await chrome.storage.local.set({lastSeen: Date.now(), connected: true});
    } catch (e) {
      await chrome.storage.local.set({connected: false});
      await new Promise(r=>setTimeout(r,3000));
    }
  }
}
chrome.runtime.onInstalled.addListener(() => {
  chrome.sidePanel.setPanelBehavior({openPanelOnActionClick: true}).catch(()=>{});
  pollLoop();
});
chrome.runtime.onStartup.addListener(pollLoop);
chrome.alarms.create("keepalive", {periodInMinutes: 0.5});
chrome.alarms.onAlarm.addListener(pollLoop);
pollLoop();
