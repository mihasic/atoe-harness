const token = document.body.dataset.token;
const studioEvents = new EventSource("/api/events?token=" + encodeURIComponent(token));
let pendingChat = null;
let checking = false;
let disconnected = false;

function activityText() {
  if (disconnected) return "Connection lost. Checking again… If this continues, reopen Atoe.";
  const chat = state.chat;
  if (!chat) return "";
  const seconds = Math.max(0, Math.floor((Date.now() - chat.updated) / 1000));
  if (seconds >= 7200) return "Checking the task after a long pause…";
  if (chat.stage?.askContinue) return "Waiting for your answer.";
  return seconds < 10 ? "Just updated" : "Last update " + (seconds < 60 ? seconds + " seconds" : Math.floor(seconds / 60) + " min") + " ago";
}

const STAGE_STEPS = [
  { key: "planning", emoji: "🗺️", label: "Plan" },
  { key: "working", emoji: "🛠️", label: "Build" },
  { key: "verifying", emoji: "🧪", label: "Check" },
  { key: "done", emoji: "🎉", label: "Done" },
];

function stageStepIndex(stage) {
  if (stage === "thinking" || stage === "planning") return 0;
  if (stage === "working" || stage === "refining") return 1;
  if (stage === "verifying") return 2;
  if (stage === "done") return 3;
  return 0;
}

function renderLiveStageHTML() {
  const progressLines = state.chat?.lines || [];
  const st = state.chat?.stage || { stage: "thinking", emoji: "🧠", label: "Working on it..." };
  const activeIdx = stageStepIndex(st.stage);
  const pills = STAGE_STEPS.map((s, idx) => {
    const cls = idx < activeIdx ? "done" : idx === activeIdx ? "active" : "pending";
    return `<span class="stage-pill ${cls}">${s.emoji} ${s.label}</span>`;
  }).join(`<span class="stage-arrow">→</span>`);

  let tasksHTML = "";
  if (st.tasks && st.tasks.length > 0) {
    const items = st.tasks.map((t) => {
      const icon = t.status === "done" ? "✅" : t.status === "active" ? "⚡" : t.status === "skipped" ? "⏭️" : "⏳";
      return `<li class="stage-task ${escapeHTML(t.status || "pending")}"><span>${icon}</span><span>${escapeHTML(t.title)}</span></li>`;
    }).join("");
    tasksHTML = `<ul class="stage-tasks">${items}</ul>`;
  }

  const continueHTML = st.askContinue
    ? `<div class="stage-continue-bar">
         <button class="stage-continue-btn" onclick="window.__atoeContinue(true)">▶️ Keep Going</button>
         <button class="stage-stop-btn" onclick="window.__atoeContinue(false)">⏹ Stop Here</button>
       </div>`
    : "";

  const stopBtnHTML = st.stage !== "done" && !st.askContinue
    ? `<button class="stage-stop-inline" title="Stop current action" onclick="window.__atoeStop()">⏹ Stop</button>`
    : "";

  const toolsHTML = progressLines.length > 0
    ? `<div id="liveProgress" class="live-progress">${progressLines.map((l) => `<div>${escapeHTML(l)}</div>`).join("")}</div>`
    : `<div id="liveProgress" class="live-progress"></div>`;

  return `
    <div id="liveStageCard" class="poepsik-stage-card">
      <div class="poepsik-stage-head">
        <div class="poepsik-stage-avatar stage-${escapeHTML(st.stage || "thinking")}">
          <img src="/poepsik.png" alt="Poepsik">
          <span class="poepsik-mood-badge">${escapeHTML(st.emoji || "✨")}</span>
        </div>
        <div class="poepsik-stage-info">
          <div class="poepsik-stage-toprow">
            <div class="poepsik-stage-label">${escapeHTML(st.label || "Working on it...")}</div>
            ${stopBtnHTML}
          </div>
          <div class="stage-pills">${pills}</div>
        </div>
      </div>
      <small id="chatActivity">${activityText()}</small>
      ${continueHTML}
      ${tasksHTML}
      ${toolsHTML}
    </div>`;
}

window.__atoeStop = async () => {
  showToast("Stopping...");
  try { await api("chat/stop", {}); }
  catch { showToast("Couldn’t confirm Stop. Checking the task…"); }
  await checkChat();
};

window.__atoeContinue = async (keepGoing) => {
  showToast(keepGoing ? "Keeping going!" : "Stopping here...");
  try { await api("chat/continue", { continue: keepGoing }); }
  catch { showToast("Couldn’t confirm your choice. Checking the task…"); }
  await checkChat();
};

function updateLiveStageUI() {
  const card = document.getElementById("liveStageCard");
  if (card) {
    const stream = document.getElementById("chatStream");
    const nearBottom = stream.scrollHeight - stream.scrollTop - stream.clientHeight < 60;
    card.outerHTML = renderLiveStageHTML();
    if (nearBottom || state.chat?.stage?.askContinue) stream.scrollTop = stream.scrollHeight;
  }
}

// The event stream can miss updates during sleep. The server snapshot
// also lets us recover the result if the original POST never returns.
async function checkChat() {
  if (!state.chat || checking) return;
  checking = true;
  const previous = state.chat;
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), 8000);
  try {
    const chat = await api("chat/status", null, "GET", controller.signal);
    if (previous !== state.chat) return;
    if (!chat) {
      const result = await api("state", null, "GET", controller.signal);
      if (previous !== state.chat) return;
      pendingChat = null;
      state = result;
      disconnected = false;
      render();
    } else {
      const changed = JSON.stringify(chat) !== JSON.stringify(previous);
      state.chat = chat;
      disconnected = false;
      if (changed) updateLiveStageUI();
    }
  } catch {
    if (previous === state.chat) disconnected = true;
  } finally {
    clearTimeout(timeout);
    checking = false;
    const label = document.getElementById("chatActivity");
    if (label) label.textContent = activityText();
  }
}

studioEvents.addEventListener("progress", checkChat);
studioEvents.addEventListener("open", checkChat);
window.addEventListener("focus", checkChat);
document.addEventListener("visibilitychange", checkChat);
setInterval(checkChat, 5000);

async function api(path, body, method = body ? "POST" : "GET", signal) {
  const res = await fetch("/api/" + path, {
    method, signal,
    headers: {
      "X-Atoe-Token": token,
      ...(body ? { "Content-Type": "application/json" } : {}),
    },
    body: body ? JSON.stringify(body) : undefined,
  });
  if (!res.ok) throw new Error("Request failed");
  return res.json();
}

function escapeHTML(s) {
  return s.replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
}

function renderMarkdown(md) {
  let html = escapeHTML(md || "");
  html = html.replace(/```([\s\S]*?)```/g, (_, code) => `<pre><code>${code.trim()}</code></pre>`);
  html = html.replace(/`([^`]+)`/g, (_, code) => {
    if (/^#[0-9a-fA-F]{6}$/.test(code)) {
      return `<code><span class="color-chip" style="background:${code}"></span>${code}</code>`;
    }
    return `<code>${code}</code>`;
  });
  html = html.replace(/^### (.+)$/gm, "<h3>$1</h3>");
  html = html.replace(/^## (.+)$/gm, "<h2>$1</h2>");
  html = html.replace(/^# (.+)$/gm, "<h1>$1</h1>");
  html = html.replace(/\*\*([^*]+)\*\*/g, "<strong>$1</strong>");
  html = html.replace(/\*([^*]+)\*/g, "<em>$1</em>");
  html = html.replace(/^- (.+)$/gm, "<li>$1</li>");
  html = html.replace(/(<li>[\s\S]*?<\/li>)/g, "<ul>$1</ul>");
  html = html.replace(/<\/ul>\s*<ul>/g, "");
  html = html.replace(/\[\[actions:(\d+)\|([^\]]+)\]\]/g, (_, n, list) =>
    `<details class="dev-actions"><summary>${n} steps</summary><div class="dev-actions-list">${list}</div></details>`
  );
  html = html.replace(/\n\n+/g, "</p><p>");
  return `<p>${html}</p>`;
}

let state = { projects: [], selected: -1, messages: [], pendingChoice: null };
let currentScreen = "home"; // "home" or "studio"
let micTarget = null;
let browserRec = null;

function showToast(msg) {
  const t = document.getElementById("toast");
  t.textContent = msg;
  t.classList.remove("hidden");
  clearTimeout(showToast._timer);
  showToast._timer = setTimeout(() => t.classList.add("hidden"), 3500);
}

function setScreen(name) {
  currentScreen = name;
  document.getElementById("homeScreen").classList.toggle("hidden", name !== "home");
  document.getElementById("studioScreen").classList.toggle("hidden", name !== "studio");
  render();
  if (name === "studio") {
    document.getElementById("chatInput").focus();
  } else {
    const firstCard = document.querySelector("#gameGrid .game-card");
    (firstCard || document.getElementById("btnNewGame")).focus();
  }
}

function render() {
  if (currentScreen === "home") {
    renderHome();
  } else {
    renderStudio();
  }
}

function renderHome() {
  const grid = document.getElementById("gameGrid");
  grid.innerHTML = "";
  if (!state.projects || state.projects.length === 0) {
    grid.innerHTML = `<p class="subtitle">No games yet. Tap <strong>New Game</strong> to create your first one!</p>`;
    return;
  }
  state.projects.forEach((p, idx) => {
    const g = p.current || {};
    const card = document.createElement("div");
    card.className = "game-card";
    card.tabIndex = 0;
    card.setAttribute("role", "button");
    card.setAttribute("aria-label", "Open " + p.name);
    card.innerHTML = `
      <div class="game-card-top">
        <div class="game-card-title">${escapeHTML(p.name)}</div>
        <div class="swatches">
          <span class="swatch" style="background:${escapeHTML(g.Sky || "#38bdf8")}"></span>
          <span class="swatch" style="background:${escapeHTML(g.Player || "#facc15")}"></span>
          <span class="swatch" style="background:${escapeHTML(g.Obstacle || "#ef4444")}"></span>
        </div>
      </div>
      <div class="game-card-actions">
        <button class="card-open-btn">Build</button>
        <button class="card-play-btn">▶ Play</button>
        <button class="card-del-btn" title="Delete game" aria-label="Delete ${escapeHTML(p.name)}">✕</button>
      </div>
    `;
    const openGame = async () => {
      state = await api("projects/select", { index: idx });
      setScreen("studio");
    };
    card.addEventListener("keydown", (e) => {
      if (e.target === card && (e.key === "Enter" || e.key === " ")) {
        e.preventDefault();
        openGame();
      }
    });
    card.querySelector(".game-card-top").onclick = openGame;
    card.querySelector(".card-open-btn").onclick = openGame;
    card.querySelector(".card-play-btn").onclick = async (e) => {
      e.stopPropagation();
      await api("projects/select", { index: idx });
      const res = await api("play", {});
      if (res.error) showToast(res.error);
      else showToast("Opening " + p.name + "...");
    };
    card.querySelector(".card-del-btn").onclick = async (e) => {
      e.stopPropagation();
      if (!confirm(`Delete "${p.name}"?`)) return;
      const res = await api("projects/delete", { index: idx });
      if (res.error) showToast(res.error);
      else {
        state = res;
        renderHome();
      }
    };
    grid.appendChild(card);
  });
}

function renderStudio() {
  const active = state.projects && state.projects[state.selected];
  document.getElementById("projectTitle").textContent = active ? active.name : "My Game";
  document.getElementById("btnUndo").disabled = !(active && active.historyLen > 1);

  const stream = document.getElementById("chatStream");
  stream.innerHTML = "";
  const msgs = state.messages || [];
  const interrupted = msgs.at(-1)?.interrupted && !state.chat;
  const busy = Boolean(state.chat || interrupted);
  document.getElementById("btnSend").disabled = busy;
  document.getElementById("btnClearChat").disabled = Boolean(state.chat);
  document.getElementById("btnUndo").disabled ||= busy;
  document.getElementById("btnPublish").disabled = busy;
  const appendMsg = (role, md) => {
    const row = document.createElement("div");
    row.className = "msg-row " + (role === "user" ? "user" : "assistant");
    if (role !== "user") {
      const img = document.createElement("img");
      img.src = "/poepsik.png";
      img.alt = "Poepsik";
      img.className = "msg-avatar";
      row.appendChild(img);
    }
    const div = document.createElement("div");
    div.className = "msg " + (role === "user" ? "user" : "assistant");
    div.innerHTML = md === null ? renderLiveStageHTML() : renderMarkdown(md);
    row.appendChild(div);
    stream.appendChild(row);
  };

  if (msgs.length === 0) {
    appendMsg("assistant", `Hi! Let's build **${active ? active.name : "your game"}** together. Tap the microphone or type what you want to add or change!`);
  } else {
    msgs.forEach((m) => appendMsg(m.role, m.markdown));
  }
  if (state.chat && state.chat.project === active?.name) {
    appendMsg("assistant", null);
  } else if (state.chat) {
    appendMsg("assistant", "Working on another game. Open that game to see progress.");
  } else if (interrupted) {
    appendMsg("assistant", "This task was interrupted. Should I check what’s already saved and continue where we left off?");
    const actions = document.createElement("div");
    actions.className = "stage-continue-bar";
    actions.innerHTML = '<button class="stage-continue-btn">Continue</button><button class="stage-stop-btn">Stop here</button>';
    actions.firstChild.onclick = () => sendMessage(true);
    actions.lastChild.onclick = async () => {
      try {
        state = await api("chat/dismiss", {});
        render();
      } catch { showToast("Couldn’t save your choice. Please try again."); }
    };
    stream.lastChild.lastChild.appendChild(actions);
  }
  stream.scrollTop = stream.scrollHeight;

  const choiceBar = document.getElementById("choiceBar");
  choiceBar.innerHTML = "";
  if (!busy && state.pendingChoice && state.pendingChoice.options) {
    choiceBar.classList.remove("hidden");
    state.pendingChoice.options.forEach((opt, i) => {
      const btn = document.createElement("button");
      btn.className = "choice-btn";
      btn.textContent = opt;
      btn.onclick = async () => {
        state = await api("choice", { index: i });
        renderStudio();
      };
      choiceBar.appendChild(btn);
    });
  } else {
    choiceBar.classList.add("hidden");
  }
}

async function sendMessage(resume = false) {
  if (state.chat) return;
  const input = document.getElementById("chatInput");
  const text = input.value.trim();
  if (resume !== Boolean(state.messages?.at(-1)?.interrupted)) return;
  if (!resume) {
    if (!text) return;
    input.value = "";
    autoResizeInput(input);
    state.messages = (state.messages || []).concat({ role: "user", markdown: text });
  }
  const request = {};
  pendingChat = request;
  disconnected = false;
  state.chat = { project: state.projects[state.selected].name, updated: Date.now() };
  renderStudio();
  try {
    const result = await api("chat", resume ? { resume: true } : { text });
    if (request !== pendingChat) return;
    pendingChat = null;
    if (result.error) showToast(result.error);
    state = result;
    render();
  } catch {
    if (request !== pendingChat) return;
    disconnected = true;
    await checkChat();
  }
}

// Browser 16kHz mono WAV capture (with WinMM fallback)
function encodeWAV16k(chunks, sampleRate) {
  let total = 0;
  for (const c of chunks) total += c.length;
  const merged = new Float32Array(total);
  let off = 0;
  for (const c of chunks) { merged.set(c, off); off += c.length; }
  const ratio = sampleRate / 16000;
  const outLen = Math.max(1, Math.floor(merged.length / ratio));
  const pcm = new Int16Array(outLen);
  for (let i = 0; i < outLen; i++) {
    const s = Math.max(-1, Math.min(1, merged[Math.floor(i * ratio)] || 0));
    pcm[i] = s < 0 ? s * 0x8000 : s * 0x7fff;
  }
  const buf = new ArrayBuffer(44 + pcm.byteLength);
  const v = new DataView(buf);
  const wStr = (o, s) => { for (let i = 0; i < s.length; i++) v.setUint8(o + i, s.charCodeAt(i)); };
  wStr(0, "RIFF");
  v.setUint32(4, 36 + pcm.byteLength, true);
  wStr(8, "WAVEfmt ");
  v.setUint32(16, 16, true);
  v.setUint16(20, 1, true);
  v.setUint16(22, 1, true);
  v.setUint32(24, 16000, true);
  v.setUint32(28, 32000, true);
  v.setUint16(32, 2, true);
  v.setUint16(34, 16, true);
  wStr(36, "data");
  v.setUint32(40, pcm.byteLength, true);
  new Uint8Array(buf, 44).set(new Uint8Array(pcm.buffer));
  let bin = "";
  const bytes = new Uint8Array(buf);
  for (let i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i]);
  return btoa(bin);
}

let micBaseText = "";

function autoResizeInput(el) {
  if (!el || el.tagName !== "TEXTAREA") return;
  el.style.height = "auto";
  el.style.height = Math.min(140, Math.max(54, el.scrollHeight)) + "px";
}

async function toggleMic(target) {
  const btn = target === "new" ? document.getElementById("btnNewGameMic") : document.getElementById("btnMic");
  const inputEl = target === "new" ? document.getElementById("newGameName") : document.getElementById("chatInput");
  if (micTarget) {
    btn.classList.remove("recording");
    const activeTarget = micTarget;
    micTarget = null;
    const targetInput = activeTarget === "new" ? document.getElementById("newGameName") : document.getElementById("chatInput");
    showToast("Transcribing...");
    let res;
    if (browserRec) {
      const rec = browserRec;
      browserRec = null;
      rec.proc.disconnect();
      rec.src.disconnect();
      rec.stream.getTracks().forEach((t) => t.stop());
      await rec.ctx.close();
      const wavB64 = encodeWAV16k(rec.chunks, rec.sampleRate);
      res = await api("transcribe", { wav: wavB64 });
    } else {
      res = await api("mic/stop", {});
    }
    if (res.error) {
      showToast(res.error);
      return;
    }
    const text = (res.text || "").trim();
    if (!text) {
      showToast("Couldn't hear anything — try again!");
      return;
    }
    const prefix = micBaseText ? micBaseText.trimEnd() + " " : "";
    targetInput.value = prefix + text;
    autoResizeInput(targetInput);
    targetInput.focus();
    targetInput.selectionStart = targetInput.selectionEnd = targetInput.value.length;
    showToast("Ready to edit or press Enter to send");
    return;
  }

  micTarget = target;
  micBaseText = inputEl.value;
  btn.classList.add("recording");
  showToast("Listening... click mic again when done");

  try {
    const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
    const ctx = new (window.AudioContext || window.webkitAudioContext)();
    const src = ctx.createMediaStreamSource(stream);
    const proc = ctx.createScriptProcessor(4096, 1, 1);
    const chunks = [];
    proc.onaudioprocess = (e) => chunks.push(new Float32Array(e.inputBuffer.getChannelData(0)));
    src.connect(proc);
    proc.connect(ctx.destination);
    browserRec = { stream, ctx, src, proc, chunks, sampleRate: ctx.sampleRate };
  } catch {
    browserRec = null;
    const res = await api("mic/start", {});
    if (res.error) {
      micTarget = null;
      btn.classList.remove("recording");
      showToast(res.error);
    }
  }
}

function toggleFullscreen() {
  if (!document.fullscreenElement) document.documentElement.requestFullscreen().catch(() => {});
  else document.exitFullscreen().catch(() => {});
}

// Wire up controls
document.getElementById("btnBack").onclick = () => setScreen("home");
document.getElementById("btnSend").onclick = () => sendMessage();
document.getElementById("chatInput").addEventListener("keydown", (e) => {
  if (e.key === "Enter" && !e.shiftKey) {
    e.preventDefault();
    sendMessage();
  }
});
document.getElementById("btnMic").onclick = () => toggleMic("chat");
document.getElementById("btnNewGameMic").onclick = () => toggleMic("new");

document.getElementById("btnPlay").onclick = async () => {
  const res = await api("play", {});
  if (res.error) showToast(res.error);
  else showToast("Opening your game!");
};
document.getElementById("btnUndo").onclick = async () => {
  state = await api("undo", {});
  renderStudio();
};
document.getElementById("btnClearChat").onclick = async () => {
  if (!confirm("Clear chat history and start fresh context for this game?")) return;
  state = await api("chat/clear", {});
  renderStudio();
  showToast("Chat & context cleared!");
};
document.getElementById("btnPublish").onclick = async () => {
  showToast("Publishing your game...");
  const res = await api("publish", {});
  if (res.error) {
    showToast(res.error);
  } else {
    showToast(res.message || "Published!");
    state = await api("state");
    renderStudio();
  }
};

document.getElementById("btnNewGame").onclick = () => {
  document.getElementById("newGameName").value = "";
  document.getElementById("newModal").classList.remove("hidden");
  document.getElementById("newGameName").focus();
};
document.getElementById("btnNewCancel").onclick = () => document.getElementById("newModal").classList.add("hidden");
document.getElementById("btnNewCreate").onclick = async () => {
  const name = document.getElementById("newGameName").value.trim() || "New Game";
  document.getElementById("newModal").classList.add("hidden");
  state = await api("projects", { name });
  setScreen("studio");
};
document.getElementById("newGameName").addEventListener("keydown", (e) => {
  if (e.key === "Enter") document.getElementById("btnNewCreate").click();
});

let ghPollTimer = null;

function renderGithubUI(info) {
  const statusEl = document.getElementById("githubStatus");
  const connectBtn = document.getElementById("btnGithubConnect");
  const disconnectBtn = document.getElementById("btnGithubDisconnect");
  const codeBox = document.getElementById("githubCodeBox");
  if (info.connected) {
    statusEl.innerHTML = info.user
      ? `GitHub account: <strong>Connected as @${escapeHTML(info.user)}</strong>`
      : "GitHub account: <strong>Connected</strong>";
    connectBtn.classList.add("hidden");
    disconnectBtn.classList.remove("hidden");
    codeBox.classList.add("hidden");
    if (ghPollTimer) { clearInterval(ghPollTimer); ghPollTimer = null; }
  } else if (info.pending && info.code) {
    statusEl.textContent = "Enter this code on the GitHub page that just opened:";
    codeBox.textContent = info.code;
    codeBox.classList.remove("hidden");
    connectBtn.textContent = "Waiting for GitHub...";
    connectBtn.disabled = true;
    disconnectBtn.classList.add("hidden");
  } else {
    statusEl.textContent = info.status || "Connect your GitHub account to share games online with one click.";
    codeBox.classList.add("hidden");
    connectBtn.classList.remove("hidden");
    connectBtn.textContent = "Connect GitHub";
    connectBtn.disabled = false;
    disconnectBtn.classList.add("hidden");
  }
}

const openSettings = async () => {
  document.getElementById("settingsModal").classList.remove("hidden");
  document.getElementById("apiKeyInput").value = "";
  document.getElementById("apiKeyInput").focus();
  try {
    const [sInfo, ghInfo] = await Promise.all([api("settings"), api("github/status")]);
    const orEl = document.getElementById("openrouterStatus");
    if (orEl) {
      orEl.innerHTML = sInfo.hasOpenRouterKey
        ? `OpenRouter API key: <strong>Saved (${escapeHTML(sInfo.maskedKey || "active")})</strong> — leave blank to keep it.`
        : "OpenRouter API key (for AI &amp; voice, stored securely on this computer).";
    }
    state.githubConnected = !!ghInfo.connected;
    renderGithubUI(ghInfo);
  } catch {}
};
document.getElementById("btnSettingsHome").onclick = openSettings;
document.getElementById("btnSettingsStudio").onclick = openSettings;
document.getElementById("btnSettingsCancel").onclick = () => {
  document.getElementById("settingsModal").classList.add("hidden");
  if (ghPollTimer) { clearInterval(ghPollTimer); ghPollTimer = null; }
};
document.getElementById("btnSettingsSave").onclick = async () => {
  const key = document.getElementById("apiKeyInput").value.trim();
  if (!key) {
    document.getElementById("settingsModal").classList.add("hidden");
    return;
  }
  const res = await api("settings", { apiKey: key });
  if (res.error) {
    showToast(res.error);
    return;
  }
  document.getElementById("apiKeyInput").value = "";
  document.getElementById("settingsModal").classList.add("hidden");
  showToast("OpenRouter key saved!");
};
document.getElementById("apiKeyInput").addEventListener("keydown", (e) => {
  if (e.key === "Enter") document.getElementById("btnSettingsSave").click();
});
document.getElementById("btnGithubConnect").onclick = async () => {
  const res = await api("github/connect", {});
  if (res.error) {
    showToast(res.error);
    return;
  }
  renderGithubUI(res);
  if (ghPollTimer) clearInterval(ghPollTimer);
  ghPollTimer = setInterval(async () => {
    const info = await api("github/status");
    state.githubConnected = !!info.connected;
    renderGithubUI(info);
    if (info.connected) showToast("Connected to GitHub!");
  }, 2000);
};
document.getElementById("btnGithubDisconnect").onclick = async () => {
  const info = await api("github/disconnect", {});
  state.githubConnected = false;
  renderGithubUI(info);
  showToast("Signed out of GitHub.");
};

// Global keyboard navigation (Escape, Arrow keys on Home grid, shortcuts)
document.addEventListener("keydown", (e) => {
  const newModal = document.getElementById("newModal");
  const settingsModal = document.getElementById("settingsModal");
  if (e.key === "Escape") {
    if (!newModal.classList.contains("hidden")) {
      newModal.classList.add("hidden");
      document.getElementById("btnNewGame").focus();
      return;
    }
    if (!settingsModal.classList.contains("hidden")) {
      settingsModal.classList.add("hidden");
      return;
    }
    if (currentScreen === "studio") {
      setScreen("home");
      return;
    }
  }
  const tag = (document.activeElement && document.activeElement.tagName) || "";
  const inInput = tag === "INPUT" || tag === "TEXTAREA";
  if (currentScreen === "home" && !inInput && newModal.classList.contains("hidden") && settingsModal.classList.contains("hidden")) {
    const cards = Array.from(document.querySelectorAll("#gameGrid .game-card"));
    const idx = cards.indexOf(document.activeElement);
    if ((e.key === "ArrowRight" || e.key === "ArrowDown") && cards.length) {
      e.preventDefault();
      cards[(idx + 1) % cards.length].focus();
    } else if ((e.key === "ArrowLeft" || e.key === "ArrowUp") && cards.length) {
      e.preventDefault();
      cards[(idx - 1 + cards.length) % cards.length].focus();
    } else if (e.key.toLowerCase() === "n") {
      e.preventDefault();
      document.getElementById("btnNewGame").click();
    }
  } else if (currentScreen === "studio" && e.altKey) {
    if (e.key.toLowerCase() === "p") {
      e.preventDefault();
      document.getElementById("btnPlay").click();
    } else if (e.key.toLowerCase() === "m") {
      e.preventDefault();
      toggleMic("chat");
    }
  }
});

document.getElementById("btnFullscreenHome").onclick = toggleFullscreen;
document.getElementById("btnFullscreenStudio").onclick = toggleFullscreen;

// Auto-update check (on startup, every 5 min, and on manual click — icon-only in Home & Studio)
let latestUpdate = null;
const updateButtons = () => [
  document.getElementById("btnUpdateHome"),
  document.getElementById("btnUpdateStudio"),
].filter(Boolean);

async function checkUpdates(manual = false, forceFresh = false) {
  const btns = updateButtons();
  try {
    if (manual) {
      btns.forEach((b) => { b.disabled = true; b.title = "Checking for updates..."; });
    }
    const info = await api(manual || forceFresh ? "update?fresh=1" : "update");
    latestUpdate = info;
    if (info && info.available) {
      btns.forEach((b) => {
        b.classList.add("update-btn");
        b.title = "Update available: v" + info.latest + " (click to install)";
      });
      if (manual) showToast("Update v" + info.latest + " is available! Click the update icon to install.");
    } else {
      btns.forEach((b) => {
        b.classList.remove("update-btn");
        b.title = "Check for updates (v" + (info && info.current ? info.current : "?") + ")";
      });
      if (manual) showToast("You're up to date (v" + (info && info.current ? info.current : "?") + ")");
    }
  } catch {
    if (manual) showToast("Could not check for updates.");
  } finally {
    btns.forEach((b) => { b.disabled = false; });
  }
}

async function handleUpdateClick() {
  const btns = updateButtons();
  if (latestUpdate && latestUpdate.available) {
    btns.forEach((b) => { b.disabled = true; });
    showToast("Downloading update v" + latestUpdate.latest + "...");
    const res = await api("update/apply", {});
    if (res.error) {
      showToast(res.error);
      btns.forEach((b) => { b.disabled = false; });
    } else if (res.applied) {
      showToast("Updating and restarting...");
      setTimeout(() => window.close(), 350);
    } else {
      showToast("No update available.");
      btns.forEach((b) => { b.disabled = false; });
    }
  } else {
    await checkUpdates(true);
  }
}
updateButtons().forEach((b) => { b.onclick = handleUpdateClick; });

(async function init() {
  state = await api("state");
  setScreen("home");
  if (!state.supportsUpdates) {
    updateButtons().forEach((button) => button.remove());
    return;
  }
  checkUpdates(false);
  setInterval(() => checkUpdates(false, true), 5 * 60 * 1000);
})();
