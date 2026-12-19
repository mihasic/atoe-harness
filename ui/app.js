const token = document.body.dataset.token;

async function api(path, body, method = body ? "POST" : "GET") {
  const res = await fetch("/api/" + path, {
    method,
    headers: {
      "X-Atoe-Token": token,
      ...(body ? { "Content-Type": "application/json" } : {}),
    },
    body: body ? JSON.stringify(body) : undefined,
  });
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
  html = html.replace(/\n\n+/g, "</p><p>");
  return `<p>${html}</p>`;
}

let state = { projects: [], selected: -1, messages: [], pendingChoice: null, micActive: false };
let modalRecording = false;
let chatRecording = false;

const els = {
  projectList: document.getElementById("projectList"),
  activeTitle: document.getElementById("activeTitle"),
  btnNew: document.getElementById("btnNew"),
  btnHeroNew: document.getElementById("btnHeroNew"),
  btnUndo: document.getElementById("btnUndo"),
  btnUpdate: document.getElementById("btnUpdate"),
  updateLabel: document.getElementById("updateLabel"),
  btnPlay: document.getElementById("btnPlay"),
  btnFullscreen: document.getElementById("btnFullscreen"),
  emptyState: document.getElementById("emptyState"),
  chatView: document.getElementById("chatView"),
  messages: document.getElementById("messages"),
  choiceBar: document.getElementById("choiceBar"),
  statusLine: document.getElementById("statusLine"),
  btnTalk: document.getElementById("btnTalk"),
  talkLabel: document.getElementById("talkLabel"),
  chatInput: document.getElementById("chatInput"),
  btnSend: document.getElementById("btnSend"),
  newModal: document.getElementById("newModal"),
  newGameName: document.getElementById("newGameName"),
  btnModalMic: document.getElementById("btnModalMic"),
  modalMicLabel: document.getElementById("modalMicLabel"),
  modalStatus: document.getElementById("modalStatus"),
  btnModalCancel: document.getElementById("btnModalCancel"),
  btnModalCreate: document.getElementById("btnModalCreate"),
  btnSettings: document.getElementById("btnSettings"),
  settingsModal: document.getElementById("settingsModal"),
  openrouterKey: document.getElementById("openrouterKey"),
  btnRevealKey: document.getElementById("btnRevealKey"),
  settingsStatus: document.getElementById("settingsStatus"),
  btnSettingsClose: document.getElementById("btnSettingsClose"),
  btnSettingsSave: document.getElementById("btnSettingsSave"),
};

function render() {
  els.projectList.innerHTML = "";
  state.projects.forEach((p, idx) => {
    const btn = document.createElement("button");
    btn.className = "project-item" + (idx === state.selected ? " active" : "");
    btn.innerHTML = `<span class="swatch" style="background:${p.current.Player}"></span><span>${escapeHTML(p.name)}</span>`;
    btn.onclick = async () => {
      state = await api("projects/select", { index: idx });
      render();
    };
    els.projectList.appendChild(btn);
  });

  const active = state.selected >= 0 ? state.projects[state.selected] : null;
  if (!active) {
    els.activeTitle.textContent = "Welcome to Atoe";
    els.emptyState.classList.remove("hidden");
    els.chatView.classList.add("hidden");
    els.btnPlay.classList.add("hidden");
    els.btnUndo.classList.add("hidden");
    return;
  }

  els.activeTitle.textContent = active.name;
  els.emptyState.classList.add("hidden");
  els.chatView.classList.remove("hidden");
  els.btnPlay.classList.remove("hidden");
  els.btnUndo.classList.toggle("hidden", active.historyLen <= 1);

  els.messages.innerHTML = "";
  (state.messages || []).forEach((m) => {
    const row = document.createElement("div");
    row.className = "msg " + m.role;
    if (m.role === "assistant") {
      row.innerHTML = `<img src="/poepsik.png" class="msg-avatar" alt="Atoe"><div class="msg-bubble">${renderMarkdown(m.markdown)}</div>`;
    } else {
      row.innerHTML = `<div class="msg-bubble">${renderMarkdown(m.markdown)}</div>`;
    }
    els.messages.appendChild(row);
  });
  els.messages.scrollTop = els.messages.scrollHeight;

  if (state.pendingChoice) {
    els.choiceBar.classList.remove("hidden");
    els.choiceBar.innerHTML = "";
    const actions = [
      { label: state.pendingChoice.options[0], action: "a", cls: "btn-primary" },
      { label: state.pendingChoice.options[1], action: "b", cls: "btn-primary" },
      { label: "You pick!", action: "delegate", cls: "btn-ghost" },
      { label: "Skip", action: "skip", cls: "btn-ghost" },
    ];
    actions.forEach((item) => {
      const b = document.createElement("button");
      b.className = "btn " + item.cls;
      b.textContent = item.label;
      b.onclick = async () => {
        state = await api("choice", { action: item.action });
        render();
      };
      els.choiceBar.appendChild(b);
    });
  } else {
    els.choiceBar.classList.add("hidden");
  }
}

async function sendChat() {
  const text = els.chatInput.value.trim();
  if (!text) return;
  els.chatInput.value = "";
  els.statusLine.textContent = "Atoe is thinking…";
  els.btnSend.disabled = true;
  state = await api("chat", { text });
  els.btnSend.disabled = false;
  els.statusLine.textContent = "";
  render();
}

els.btnSend.onclick = sendChat;
els.chatInput.addEventListener("keydown", (e) => {
  if (e.key === "Enter" && !e.shiftKey) {
    e.preventDefault();
    sendChat();
  }
});

els.btnTalk.onclick = async () => {
  if (!chatRecording) {
    const res = await api("mic/start", {});
    if (res.error) {
      els.statusLine.textContent = res.error;
      return;
    }
    chatRecording = true;
    els.btnTalk.classList.add("recording");
    els.talkLabel.textContent = "Stop";
    els.statusLine.textContent = "Listening (RU / NL / UK / EN)…";
  } else {
    chatRecording = false;
    els.btnTalk.classList.remove("recording");
    els.talkLabel.textContent = "Talk";
    els.statusLine.textContent = "Recognizing speech…";
    const res = await api("mic/stop", {});
    if (res.error) {
      els.statusLine.textContent = res.error;
      return;
    }
    els.statusLine.textContent = "";
    if (res.text) {
      els.chatInput.value = res.text;
      els.chatInput.focus();
    }
  }
};

function openNewModal() {
  els.newGameName.value = "";
  els.modalStatus.textContent = "";
  els.newModal.classList.remove("hidden");
  els.newGameName.focus();
}
els.btnNew.onclick = openNewModal;
els.btnHeroNew.onclick = openNewModal;
els.btnModalCancel.onclick = () => els.newModal.classList.add("hidden");
els.btnModalCreate.onclick = async () => {
  const name = els.newGameName.value.trim();
  els.newModal.classList.add("hidden");
  state = await api("projects", { name });
  render();
};
els.newGameName.addEventListener("keydown", (e) => {
  if (e.key === "Enter") els.btnModalCreate.click();
});
els.btnModalMic.onclick = async () => {
  if (!modalRecording) {
    const res = await api("mic/start", {});
    if (res.error) {
      els.modalStatus.textContent = res.error;
      return;
    }
    modalRecording = true;
    els.btnModalMic.classList.add("recording");
    els.modalMicLabel.textContent = "Stop";
    els.modalStatus.textContent = "Say the game name…";
  } else {
    modalRecording = false;
    els.btnModalMic.classList.remove("recording");
    els.modalMicLabel.textContent = "Talk";
    els.modalStatus.textContent = "Recognizing…";
    const res = await api("mic/stop", {});
    if (res.error) {
      els.modalStatus.textContent = res.error;
      return;
    }
    els.modalStatus.textContent = "";
    if (res.text) els.newGameName.value = res.text;
  }
};

els.btnPlay.onclick = async () => {
  const res = await api("play", {});
  if (res.url) window.open(res.url, "_blank");
};

els.btnUndo.onclick = async () => {
  state = await api("undo", {});
  render();
};

els.btnFullscreen.onclick = () => {
  if (!document.fullscreenElement) {
    document.documentElement.requestFullscreen?.();
  } else {
    document.exitFullscreen?.();
  }
};

els.btnSettings.onclick = async () => {
  els.settingsStatus.textContent = "";
  const res = await api("settings/openrouter");
  els.openrouterKey.value = res.key || "";
  els.openrouterKey.type = "password";
  els.settingsModal.classList.remove("hidden");
};
els.btnSettingsClose.onclick = () => els.settingsModal.classList.add("hidden");
els.btnRevealKey.onpointerdown = () => { els.openrouterKey.type = "text"; };
els.btnRevealKey.onpointerup = () => { els.openrouterKey.type = "password"; };
els.btnRevealKey.onpointerleave = () => { els.openrouterKey.type = "password"; };
els.btnSettingsSave.onclick = async () => {
  const res = await api("settings/openrouter", { key: els.openrouterKey.value });
  if (res.error) {
    els.settingsStatus.textContent = res.error;
    return;
  }
  els.settingsStatus.textContent = "Saved on this device.";
  setTimeout(() => els.settingsModal.classList.add("hidden"), 500);
};

api("state").then((s) => {
  state = s;
  render();
});

api("update").then((u) => {
  if (u && u.available) {
    els.updateLabel.textContent = "Update to v" + u.latest;
    els.btnUpdate.classList.remove("hidden");
  }
});

els.btnUpdate.onclick = async () => {
  els.btnUpdate.disabled = true;
  els.updateLabel.textContent = "Updating…";
  const u = await api("update/apply", {});
  if (u && u.applied) {
    els.updateLabel.textContent = "Updated to v" + u.latest + " — reopen Atoe";
  } else {
    els.btnUpdate.disabled = false;
    els.updateLabel.textContent = u?.error ? "Update failed" : "Update";
  }
};
