"use strict";

const $ = id => document.getElementById(id);
const entries = [];
const seen = new Set();
const completed = new Set();
let replyTo = "";
let imageData = "";
let imagePreview = "";
let botID = "local-bot";
let sending = false;
const fields = ["user-id", "user-name", "group-id", "guild-id", "role", "scene", "at-me", "all-rooms"];

function groupID() { return $("scene").value === "private" ? "-" + $("user-id").value : $("group-id").value; }
function showError(message) { $("error").textContent = message; $("error").hidden = !message; }
function element(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}
function safeURL(value) {
  try { const url = new URL(value, location.href); return ["http:", "https:"].includes(url.protocol) ? url.href : null; }
  catch { return null; }
}

const viewer = $("viewer"), fullImage = $("full-image"), canvas = $("canvas");
let zoom = 0;
function resizeImage(step) {
  zoom = Math.max(0, Math.min(5, step));
  fullImage.classList.remove("zoomed");
  fullImage.style.width = "";
  if (zoom) {
    const width = fullImage.clientWidth * Math.pow(1.5, zoom);
    fullImage.classList.add("zoomed");
    fullImage.style.width = width + "px";
  }
  $("smaller").disabled = zoom === 0;
  $("larger").disabled = zoom === 5;
}
function enablePreview(img) {
  img.tabIndex = 0;
  img.setAttribute("role", "button");
  img.title = "查看大图";
  img.onclick = () => {
    fullImage.src = img.src;
    viewer.showModal();
    resizeImage(0);
    canvas.scrollTo(0, 0);
  };
  img.onkeydown = event => {
    if (event.key === "Enter" || event.key === " ") { event.preventDefault(); img.click(); }
  };
}
$("smaller").onclick = () => resizeImage(zoom - 1);
$("larger").onclick = () => resizeImage(zoom + 1);
$("fit").onclick = () => resizeImage(0);
fullImage.onclick = () => resizeImage(zoom ? 0 : 1);
$("close-viewer").onclick = () => viewer.close();
canvas.onclick = event => { if (event.target === canvas) viewer.close(); };
viewer.onclose = () => fullImage.removeAttribute("src");
enablePreview($("attachment-preview"));

function renderSegment(parent, segment) {
  const data = segment.data || {};
  if (segment.type === "text") { parent.append(element("span", "segment-text", data.text || "")); return; }
  if (segment.type === "at") { parent.append(element("span", "segment-at", "@" + (data.uid || data.qq))); return; }
  if (segment.type === "reply") { parent.append(element("span", "segment-reply", "回复 " + (data.id || "").slice(0, 8))); return; }
  if (segment.type === "file" && data.file?.startsWith("/media/")) {
    const link = element("a", "", "下载 " + (data.name || "文件"));
    link.href = data.file;
    link.download = data.name || "file";
    parent.append(link);
    return;
  }
  if (["image", "video"].includes(segment.type)) {
    const url = safeURL(data.file || data.url);
    if (!url) { parent.append(element("span", "", "[无法显示的媒体]")); return; }
    const media = element(segment.type === "image" ? "img" : "video");
    if (segment.type === "image") { media.alt = "消息图片"; media.loading = "lazy"; enablePreview(media); }
    else { media.controls = true; media.preload = "metadata"; }
    media.src = url;
    media.addEventListener("error", () => { media.replaceWith(element("span", "", "[媒体已过期或加载失败]")); }, {once: true});
    parent.append(media);
    return;
  }
  if (segment.type === "link" && safeURL(data.url)) {
    const link = element("a", "", data.text || data.url);
    link.href = safeURL(data.url); link.target = "_blank"; link.rel = "noopener noreferrer";
    parent.append(link); return;
  }
  parent.append(element("span", "segment-text", "[" + segment.type + "] " + JSON.stringify(data)));
}

function render() {
  const list = $("messages");
  list.replaceChildren();
  const currentGroup = groupID();
  const currentGuild = $("scene").value === "private" ? "" : $("guild-id").value;
  const visible = entries.filter(entry => $("all-rooms").checked || entry.group_id === currentGroup && entry.guild_id === currentGuild);
  if (!visible.length) {
    const empty = element("div", "empty");
    empty.append(element("div", "empty-mark", "↔"), element("h2", "", "从一条消息开始"), element("p", "", "选择左侧测试身份，发送插件指令。机器人回复、图片和延迟消息都会显示在这里。"));
    list.append(empty);
    return;
  }
  for (const entry of visible) {
    const row = element("article", "entry " + entry.direction);
    row.dataset.id = entry.id;
    row.append(element("div", "avatar", entry.direction === "bot" ? "R" : (entry.user_name || "我").slice(0, 1)));
    const body = element("div", "entry-body");
    const meta = element("div", "meta");
    meta.append(element("span", "", entry.user_name + " · " + entry.user_id), element("time", "", new Date(entry.time).toLocaleTimeString("zh-CN", {hour12: false})));
    if ($("all-rooms").checked) meta.append(element("span", "", entry.group_id + (entry.guild_id ? "/" + entry.guild_id : "")));
    const bubble = element("div", "bubble");
    for (const segment of entry.segments || []) renderSegment(bubble, segment);
    const actions = element("div", "entry-actions");
    if (entry.direction === "user") actions.append(element("span", "pending", completed.has(entry.id) ? "已处理" : "处理中…"));
    const reply = element("button", "", "回复");
    reply.type = "button";
    reply.onclick = () => { replyTo = entry.id; $("reply-text").textContent = "回复 " + entry.user_name + " · " + entry.id.slice(0, 8); $("reply-bar").hidden = false; $("text").focus(); };
    const details = element("details");
    details.append(element("summary", "", "原始消息"), element("pre", "", JSON.stringify(entry, null, 2)));
    actions.append(reply, details);
    body.append(meta, bubble, actions); row.append(body); list.append(row);
  }
  list.scrollTop = list.scrollHeight;
}

function settingsChanged() {
  const privateChat = $("scene").value === "private";
  $("group-label").hidden = privateChat; $("guild-label").hidden = privateChat;
  $("conversation").textContent = (privateChat ? "私聊 / " : "房间 / ") + groupID() + " · " + botID;
  try { localStorage.setItem("rosm-local-settings", JSON.stringify(Object.fromEntries(fields.map(id => [id, $(id).type === "checkbox" ? $(id).checked : $(id).value])))); } catch {}
  render();
}

function clearImage() {
  imageData = "";
  if (imagePreview) URL.revokeObjectURL(imagePreview);
  imagePreview = "";
  $("image-file").value = ""; $("attachment").hidden = true;
}
function cancelReply() { replyTo = ""; $("reply-bar").hidden = true; }

async function sendMessage(event) {
  event.preventDefault();
  if (sending) return;
  showError("");
  const text = $("text").value;
  const submittedImage = imageData;
  const submittedReply = replyTo;
  if (!text && !imageData && !$("at-me").checked) { showError("请输入消息、添加图片或勾选 @机器人。"); return; }
  const idPattern = /^[a-zA-Z0-9_.-]{1,40}$/;
  const guild = $("scene").value === "private" ? "" : $("guild-id").value;
  if (!idPattern.test($("user-id").value) || !idPattern.test(groupID()) || guild && !idPattern.test(guild)) { showError("用户和房间 ID 请使用 1–40 位字母、数字、点、下划线或短横线。"); return; }
  sending = true; $("send").disabled = true;
  try {
    const response = await fetch("/api/messages", {method: "POST", headers: {"Content-Type": "application/json"}, body: JSON.stringify({
      text, user_id: $("user-id").value, user_name: $("user-name").value, group_id: groupID(), guild_id: guild,
      role: $("role").value, at_me: $("at-me").checked, reply_to: submittedReply, images: submittedImage ? [submittedImage] : []
    })});
    if (!response.ok) throw new Error(await response.text());
    if ($("text").value === text) $("text").value = "";
    if (imageData === submittedImage) clearImage();
    if (replyTo === submittedReply) cancelReply();
  } catch (error) { showError("发送失败：" + error.message); }
  finally { sending = false; $("send").disabled = false; $("text").focus(); }
}

async function init() {
  try {
    const response = await fetch("/api/config");
    if (!response.ok) throw new Error("无法读取适配器配置");
    const config = await response.json(); botID = config.bot.bot_id;
    $("user-id").value = config.default_user; $("group-id").value = config.default_group;
    $("master-info").textContent = "机器人主人 ID：" + ((config.bot.master_id || []).join("、") || "未设置") + "。主人身份由用户 ID 决定。";
    try {
      const saved = JSON.parse(localStorage.getItem("rosm-local-settings") || "null");
      if (saved) for (const id of fields) if (saved[id] !== undefined) { if ($(id).type === "checkbox") $(id).checked = Boolean(saved[id]); else $(id).value = saved[id]; }
    } catch {}
    settingsChanged();
    const stream = new EventSource("/api/events");
    stream.onopen = () => { $("connection").textContent = "已连接"; $("connection").classList.add("online"); };
    stream.onerror = () => { $("connection").textContent = "正在重连"; $("connection").classList.remove("online"); };
    stream.onmessage = event => {
      try {
        const packet = JSON.parse(event.data);
        if (packet.kind === "message" && !seen.has(packet.message.id)) {
          seen.add(packet.message.id); entries.push(packet.message);
          if (entries.length > 200) entries.shift();
          if (seen.size > 1000) seen.delete(seen.values().next().value);
        }
        if (packet.kind === "done") { completed.add(packet.message_id); if (completed.size > 500) completed.delete(completed.values().next().value); }
        render();
      } catch (error) { showError("消息解析失败：" + error.message); }
    };
    window.addEventListener("pagehide", () => stream.close(), {once: true});
  } catch (error) { showError(error.message); $("connection").textContent = "连接失败"; }
}

$("composer").addEventListener("submit", sendMessage);
$("text").addEventListener("keydown", event => { if (event.key === "Enter" && !event.shiftKey && !event.isComposing) { event.preventDefault(); $("composer").requestSubmit(); } });
for (const id of fields) $(id).addEventListener("change", settingsChanged);
for (const button of document.querySelectorAll("[data-prompt]")) button.onclick = () => { $("text").value = button.dataset.prompt; $("text").focus(); };
$("clear").onclick = () => { entries.length = 0; render(); };
$("cancel-reply").onclick = cancelReply;
$("remove-image").onclick = clearImage;
$("image-file").addEventListener("change", async () => {
  const file = $("image-file").files[0];
  if (!file) return;
  clearImage(); showError("");
  if (!["image/png", "image/jpeg", "image/gif", "image/webp"].includes(file.type) || file.size > 4 * 1024 * 1024) { showError("请选择不超过 4 MiB 的 PNG、JPEG、GIF 或 WebP 图片。"); return; }
  try {
    const reader = new FileReader();
    imageData = await new Promise((resolve, reject) => { reader.onload = () => resolve(reader.result); reader.onerror = () => reject(reader.error); reader.readAsDataURL(file); });
    imagePreview = URL.createObjectURL(file); $("attachment-preview").src = imagePreview; $("attachment-name").textContent = file.name; $("attachment").hidden = false;
  } catch (error) { showError("读取图片失败：" + error.message); }
});
init();
