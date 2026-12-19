
const $ = id => document.getElementById(id);
let inputsLoaded = false;
async function load() {
  const d = await chrome.storage.local.get(
    ["account","bot","relayUrl","token","blacklist","enabled","connected","logs","region"]);
  if (!inputsLoaded) {  // only fill inputs once; never overwrite while editing
    inputsLoaded = true;
    $("region").value = d.region||"lightvela.ai"; applyRegion();
    $("account").value = d.account||""; $("bot").value = d.bot||"";
    $("relayUrl").value = d.relayUrl||"http://127.0.0.1:8765";
    $("token").value = d.token||"";
    $("blacklist").value = (d.blacklist||["bank","pay","alipay","wechat","wallet"]).join(",");
  }
  $("toggle").textContent = d.enabled === false ? "恢复" : "暂停";
  $("status").className = d.connected && d.enabled!==false ? "on" : ""; $("status").textContent = "状态：" + (d.enabled === false ? "已暂停"
    : d.connected ? "已连接中转，等待 Bot 指令" : "未连接（检查中转是否运行、Token 是否一致）");
  $("logs").textContent = (d.logs||[]).slice(-12)
    .map(l => new Date(l.t).toLocaleTimeString() + "  " + l.msg).join("\n");
}
$("save").onclick = async () => {
  await chrome.storage.local.set({
    region: $("region").value, account: $("account").value.trim(), bot: $("bot").value.trim(),
    relayUrl: $("relayUrl").value.trim(), token: $("token").value.trim(),
    blacklist: $("blacklist").value.split(",").map(s=>s.trim()).filter(Boolean),
    enabled: true});
  load();
};
$("toggle").onclick = async () => {
  const d = await chrome.storage.local.get(["enabled"]);
  await chrome.storage.local.set({enabled: d.enabled === false});
  load();
};
$("openLogin").onclick = () => chrome.tabs.create({url: "https://" + $("region").value});
$("openChat").onclick = () => chrome.tabs.create({url: "https://" + $("region").value + "/agents/chat"});
load(); setInterval(load, 2000);

$("tabChat").onclick = () => { $("chatView").style.display=""; $("settingsView").style.display="none";
  $("tabChat").className="on"; $("tabSettings").className=""; };
$("tabSettings").onclick = () => { $("chatView").style.display="none"; $("settingsView").style.display="";
  $("tabSettings").className="on"; $("tabChat").className=""; };
$("openChat2").onclick = () => chrome.tabs.create({url: "https://" + $("region").value + "/agents/chat"});

function applyRegion() {
  $("chatFrame").src = "https://" + $("region").value + "/agents/chat";
}
$("region").onchange = async () => {
  await chrome.storage.local.set({region: $("region").value});
  applyRegion();
};

$("pair").onclick = async () => {
  try {
    const base = ($("relayUrl").value.trim() || "http://127.0.0.1:8765").replace(/\/$/,"");
    const r = await fetch(base + "/pair");
    if (!r.ok) throw new Error("配对窗口已关，重启 exe 再试");
    const d = await r.json();
    $("token").value = d.token;
    $("save").click();
  } catch(e) { $("status").textContent = "状态：自动配对失败（" + e.message + "）"; }
};
