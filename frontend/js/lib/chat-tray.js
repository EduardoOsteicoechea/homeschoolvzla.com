import { apiSend } from "./api.js";
import { apiFail } from "./productGate.js";

export function createChatTray(onClose, hooks = {}) {
  const tray = document.createElement("aside");
  tray.className = hooks.immerse ? "chat-tray chat-tray--immerse" : "chat-tray";
  tray.hidden = true;
  tray.setAttribute("aria-label", "Chat");
  const head = document.createElement("header");
  head.className = "chat-tray__head";
  const shut = document.createElement("button");
  shut.type = "button";
  shut.title = "Cerrar chat";
  shut.setAttribute("aria-label", "Cerrar chat");
  const shutIcon = document.createElement("span");
  shutIcon.className = "material-symbols-outlined";
  shutIcon.setAttribute("aria-hidden", "true");
  shutIcon.textContent = "close";
  shut.append(shutIcon);
  if (!hooks.immerse) {
    const title = document.createElement("span");
    title.textContent = "Chat";
    head.append(title);
  }
  head.append(shut);
  const log = document.createElement("div");
  log.className = "chat-log";
  const status = document.createElement("p");
  status.className = "item-meta";
  status.textContent = hooks.immerse
    ? "La foto de la pregunta sale con el mensaje."
    : "El texto se queda en la barra. Pulsa enviar cuando termines el párrafo.";
  const form = document.createElement("form");
  form.className = "chat-compose";
  const draft = document.createElement("textarea");
  draft.rows = 2;
  draft.placeholder = "Escribe un mensaje";
  draft.setAttribute("aria-label", "Mensaje");
  const actions = document.createElement("div");
  actions.className = "chat-compose__actions";
  const mic = document.createElement("button");
  mic.type = "button";
  mic.dataset.mic = "";
  mic.setAttribute("aria-pressed", "false");
  mic.title = "Hablar";
  mic.setAttribute("aria-label", "Hablar");
  const micIcon = document.createElement("span");
  micIcon.className = "material-symbols-outlined";
  micIcon.setAttribute("aria-hidden", "true");
  micIcon.textContent = "mic";
  mic.append(micIcon);
  const send = document.createElement("button");
  send.type = "submit";
  send.title = "Enviar";
  send.setAttribute("aria-label", "Enviar");
  const sendIcon = document.createElement("span");
  sendIcon.className = "material-symbols-outlined";
  sendIcon.setAttribute("aria-hidden", "true");
  sendIcon.textContent = "send";
  send.append(sendIcon);
  actions.append(mic, send);
  form.append(draft, actions);
  tray.append(head, log, status, form);

  const turns = [];
  const queued = [];
  let chain = Promise.resolve();
  let heardPartial = false;
  let paintDraft = false;
  let dropCommit = false;
  let holdSpeech = false;
  let lastCommitted = "";
  let utterStart = -1;
  let listening = false;
  let micEpoch = 0;
  let socket = null;
  let audioCtx = null;
  let processor = null;
  let stream = null;
  let sessionReady = false;
  let spokeDraft = false;
  let selectedTurn = "";
  let turnSeq = 0;
  let voice = null;
  let voiceToken = 0;
  const pendingAudio = [];

  function setStatus(text) {
    status.textContent = text;
  }

  function idleStatus() {
    return hooks.immerse
      ? "La foto de la pregunta sale con el mensaje."
      : "El texto se queda en la barra. Pulsa enviar cuando termines.";
  }

  function scrollLog() {
    log.scrollTop = log.scrollHeight;
  }

  function addBubble(kind, id) {
    const bubble = document.createElement("div");
    bubble.className = kind === "user" ? "chat-bubble chat-bubble--user" : "chat-bubble";
    if (id && kind === "user" && hooks.immerse) {
      bubble.dataset.turn = id;
      bubble.tabIndex = 0;
      bubble.setAttribute("role", "button");
      bubble.title = "Usar este mensaje como contexto de la nota";
      const pick = () => selectTurn(id);
      bubble.addEventListener("click", pick);
      bubble.addEventListener("keydown", (event) => {
        if (event.key !== "Enter" && event.key !== " ") return;
        event.preventDefault();
        pick();
      });
    }
    log.append(bubble);
    scrollLog();
    return bubble;
  }

  function selectTurn(id) {
    selectedTurn = selectedTurn === id ? "" : id;
    log.querySelectorAll(".chat-bubble--user").forEach((bubble) => {
      bubble.classList.toggle("chat-bubble--selected", bubble.dataset.turn === selectedTurn);
    });
    paintLive();
  }

  function contextTurn(ownId) {
    if (selectedTurn) {
      const picked = turns.find((item) => item.id === selectedTurn && item.role === "user");
      if (picked && (picked.reply || Number.isInteger(picked.score))) return picked;
    }
    return turns.find((item) => item.id === ownId && item.role === "user");
  }

  function paintLive() {
    const live = log.querySelector("[data-live]");
    if (!live) return;
    const turn = contextTurn(live.dataset.own || "");
    const mark = live.querySelector("[data-mark]");
    const hear = live.querySelector("[data-voice]");
    if (!turn) return;
    const said = turn.content || "";
    if (mark) {
      if (!Number.isInteger(turn.score)) {
        mark.hidden = true;
      } else {
        mark.hidden = false;
        mark.textContent = String(turn.score);
        mark.dataset.wrong = turn.score === 100 ? "false" : "true";
        const title = said ? `Nota de «${said}»` : "Nota";
        mark.title = title;
        mark.setAttribute("aria-label", title);
      }
    }
    if (hear) {
      const title = said ? `Escuchar la respuesta de «${said}»` : "Escuchar";
      hear.title = title;
      hear.setAttribute("aria-label", title);
      hear.hidden = Boolean(turn.spoken) && turn.heard === true;
    }
  }

  function releaseLive() {
    const live = log.querySelector("[data-live]");
    if (!live) return;
    const saved = selectedTurn;
    selectedTurn = "";
    paintLive();
    selectedTurn = saved;
    delete live.dataset.live;
  }

  function iconButton(name, label) {
    const button = document.createElement("button");
    button.type = "button";
    button.title = label;
    button.setAttribute("aria-label", label);
    const icon = document.createElement("span");
    icon.className = "material-symbols-outlined";
    icon.setAttribute("aria-hidden", "true");
    icon.textContent = name;
    button.append(icon);
    return button;
  }

  function primeVoice() {
    if (!voice) voice = new Audio();
    voice.muted = true;
    const pending = voice.play();
    if (pending) pending.catch(() => {});
  }

  function stopVoice() {
    voiceToken += 1;
    if (!voice) return;
    voice.pause();
    if (voice.dataset.url) URL.revokeObjectURL(voice.dataset.url);
    delete voice.dataset.url;
  }

  async function playReply(text) {
    if (tray.hidden) return false;
    const token = voiceToken + 1;
    voiceToken = token;
    const line = String(text || "").trim();
    if (!line) throw new Error("voz");
    const res = await apiSend("/chat/speak", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ text: line }),
    }, { timeoutMs: 45000 });
    if (token !== voiceToken || tray.hidden) return false;
    const audio = String(res.data?.audio || "");
    if (res.status < 200 || res.status >= 300 || !audio) {
      apiFail(res.data?.message || "No se pudo leer en voz.", { requestId: res.requestId });
      throw new Error("voz");
    }
    const binary = atob(audio);
    const bytes = new Uint8Array(binary.length);
    for (let i = 0; i < binary.length; i += 1) bytes[i] = binary.charCodeAt(i);
    const url = URL.createObjectURL(new Blob([bytes], { type: "audio/mpeg" }));
    if (token !== voiceToken || tray.hidden) {
      URL.revokeObjectURL(url);
      return false;
    }
    if (!voice) voice = new Audio();
    if (voice.dataset.url) URL.revokeObjectURL(voice.dataset.url);
    voice.dataset.url = url;
    voice.muted = false;
    voice.src = url;
    await voice.play();
    return token === voiceToken && !tray.hidden;
  }

  function appendRich(parent, text) {
    text.split("**").forEach((bit, index) => {
      if (!bit) return;
      if (index % 2 === 1) {
        const strong = document.createElement("strong");
        strong.textContent = bit;
        parent.append(strong);
        return;
      }
      parent.append(document.createTextNode(bit));
    });
  }

  function fillFormatted(el, text) {
    el.replaceChildren();
    text.replace(/\r\n/g, "\n").split(/\n{2,}/).forEach((block) => {
      const lines = block.split("\n");
      const listed = lines.length > 0 && lines.every((line) => /^[-*]\s+\S/.test(line.trim()));
      if (listed) {
        const list = document.createElement("ul");
        lines.forEach((line) => {
          const item = document.createElement("li");
          appendRich(item, line.trim().replace(/^[-*]\s+/, ""));
          list.append(item);
        });
        el.append(list);
        return;
      }
      const paragraph = document.createElement("p");
      lines.forEach((line, index) => {
        if (index) paragraph.append(document.createElement("br"));
        appendRich(paragraph, line);
      });
      el.append(paragraph);
    });
    scrollLog();
  }

  function enqueue(job) {
    const pending = addBubble("assistant");
    pending.textContent = "…";
    queued.push(job);
    chain = chain.then(() => completeTurn(pending));
  }

  async function completeRevision(pending, job) {
    if (hooks.immerse) setStatus("Revisando…");
    const ctx = hooks.context ? hooks.context() : null;
    if (!ctx?.region) {
      pending.textContent = "Esta pregunta no está en el chat.";
      return;
    }
    const history = turns
      .filter((item) => item.id !== job.id && item.content && (item.role === "user" || item.role === "assistant"))
      .slice(-8)
      .map((item) => ({ role: item.role, content: item.content }));
    const fd = new FormData();
    fd.append("studentKey", ctx.studentKey || "");
    fd.append("planDay", String(ctx.planDay || ""));
    fd.append("section", ctx.section || "");
    fd.append("page", String(ctx.page || ""));
    fd.append("region", ctx.region || "");
    fd.append("text", job.text);
    fd.append("history", JSON.stringify(history));
    fd.append("image", job.image, "pregunta.png");
    let res;
    try {
      res = await apiSend("/chat/revision", { method: "POST", body: fd }, { timeoutMs: 55000 });
    } catch {
      pending.textContent = "No se pudo responder.";
      apiFail("No se pudo responder.");
      return;
    }
    if (res.status < 200 || res.status >= 300) {
      pending.textContent = res.data?.message || "No se pudo responder.";
      apiFail(res.data?.message || "No se pudo responder.", { requestId: res.requestId });
      return;
    }
    const reply = String(res.data?.text || "").trim();
    if (!reply) {
      pending.textContent = "No se pudo responder.";
      return;
    }
    const score = Number(res.data?.score);
    const turn = turns.find((item) => item.id === job.id);
    if (turn) {
      turn.reply = reply;
      turn.spoken = Boolean(job.spoken);
      if (Number.isInteger(score)) turn.score = score;
    }
    turns.push({ role: "assistant", content: reply });
    releaseLive();
    pending.replaceChildren();
    const body = document.createElement("div");
    body.className = "chat-bubble__text";
    pending.append(body);
    fillFormatted(body, reply);
    const actions = document.createElement("div");
    actions.className = "chat-bubble__actions";
    actions.dataset.live = "true";
    actions.dataset.own = job.id;
    const hear = iconButton("volume_up", "Escuchar");
    hear.dataset.voice = "";
    hear.hidden = true;
    hear.addEventListener("click", () => {
      const current = contextTurn(job.id);
      void playReply(current?.reply || reply).then((played) => {
        if (!played || tray.hidden) return;
        if (current) current.heard = true;
        paintLive();
      }).catch(() => {});
    });
    const mark = document.createElement("button");
    mark.type = "button";
    mark.className = "chat-mark";
    mark.dataset.mark = "";
    mark.hidden = true;
    actions.append(hear, mark);
    pending.append(actions);
    paintLive();
    setStatus("La foto de la pregunta sale con el mensaje.");
    if (job.spoken && !tray.hidden) {
      void playReply(reply).then((played) => {
        if (!played || tray.hidden) return;
        if (turn) turn.heard = true;
        paintLive();
      }).catch(() => {
        if (tray.hidden) return;
        if (turn) turn.heard = false;
        paintLive();
      });
    }
  }

  async function completeTurn(pending) {
    const job = queued.shift();
    if (!job?.text) return;
    if (hooks.immerse) {
      try {
        await completeRevision(pending, job);
      } catch {
        pending.textContent = "No se pudo responder.";
        apiFail("No se pudo responder.");
      }
      return;
    }
    const userText = job.text;
    turns.push({ role: "user", content: userText });
    let res;
    try {
      res = await apiSend("/chat", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ messages: turns.slice(-16) }),
      });
    } catch {
      pending.textContent = "No se pudo responder.";
      apiFail("No se pudo responder.");
      return;
    }
    if (res.status < 200 || res.status >= 300) {
      pending.textContent = res.data?.message || "No se pudo responder.";
      apiFail(res.data?.message || "No se pudo responder.", { requestId: res.requestId });
      return;
    }
    const reply = String(res.data?.text || "").trim();
    if (!reply) {
      pending.textContent = "No se pudo responder.";
      return;
    }
    turns.push({ role: "assistant", content: reply });
    fillFormatted(pending, reply);
  }

  function showDraft(text) {
    paintDraft = true;
    draft.value = text;
    paintDraft = false;
  }

  function placeUtterance(spoken, close) {
    const spokenClean = spoken.trim();
    if (!spokenClean) return;
    const current = draft.value;
    let start = utterStart;
    if (start < 0 || start > current.length) start = current.length;
    let prefix = current.slice(0, start);
    if (prefix.length > 0 && !/\s$/.test(prefix)) prefix += " ";
    if (utterStart < 0) utterStart = prefix.length;
    showDraft(prefix + spokenClean);
    if (close) utterStart = -1;
  }

  async function deliver(clean, spoken) {
    if (!clean) return;
    if (utterStart >= 0) dropCommit = true;
    utterStart = -1;
    heardPartial = false;
    lastCommitted = clean;
    showDraft("");
    spokeDraft = false;
    let image = null;
    if (hooks.immerse) {
      setStatus("Tomando la foto de la pregunta…");
      try {
        image = hooks.capture ? await hooks.capture() : null;
      } catch {
        image = null;
      }
      if (!image) {
        setStatus("No se pudo tomar la foto de la pregunta.");
        apiFail("No se pudo tomar la foto de la pregunta.");
        return;
      }
    }
    turnSeq += 1;
    const id = String(turnSeq);
    const bubble = addBubble("user", id);
    bubble.textContent = clean;
    if (hooks.immerse) {
      turns.push({ id, role: "user", content: clean, spoken: Boolean(spoken), score: null, reply: "", heard: false });
      enqueue({ id, text: clean, spoken: Boolean(spoken), image });
      return;
    }
    enqueue({ text: clean });
  }

  function onPartial(text) {
    if (holdSpeech || tray.hidden || !listening) return;
    const clean = text.trim();
    if (!clean) return;
    heardPartial = true;
    spokeDraft = true;
    placeUtterance(clean, false);
  }

  function onCommitted(text) {
    if (holdSpeech || tray.hidden || !listening) return;
    const clean = text.trim();
    if (!clean) return;
    if (dropCommit) {
      dropCommit = false;
      utterStart = -1;
      heardPartial = false;
      return;
    }
    if (!heardPartial && lastCommitted === clean) return;
    heardPartial = false;
    lastCommitted = clean;
    spokeDraft = true;
    placeUtterance(clean, true);
  }

  function pcm16(float32, inRate) {
    const ratio = inRate / 16000;
    const length = Math.max(1, Math.floor(float32.length / ratio));
    const pcm = new Int16Array(length);
    for (let i = 0; i < length; i += 1) {
      const start = Math.floor(i * ratio);
      const end = Math.min(float32.length, Math.floor((i + 1) * ratio));
      let sum = 0;
      let count = 0;
      for (let j = start; j < end; j += 1) {
        sum += float32[j];
        count += 1;
      }
      const sample = Math.max(-1, Math.min(1, count ? sum / count : 0));
      pcm[i] = sample < 0 ? sample * 0x8000 : sample * 0x7fff;
    }
    return pcm;
  }

  function pcmBase64(pcm) {
    const bytes = new Uint8Array(pcm.buffer, pcm.byteOffset, pcm.byteLength);
    let binary = "";
    const step = 0x1000;
    for (let i = 0; i < bytes.length; i += step) {
      binary += String.fromCharCode(...bytes.subarray(i, i + step));
    }
    return btoa(binary);
  }

  function sendChunk(pcm) {
    const payload = JSON.stringify({
      message_type: "input_audio_chunk",
      audio_base_64: pcmBase64(pcm),
      commit: false,
      sample_rate: 16000,
    });
    if (!sessionReady || !socket || socket.readyState !== WebSocket.OPEN) {
      pendingAudio.push(payload);
      if (pendingAudio.length > 80) pendingAudio.shift();
      return;
    }
    socket.send(payload);
  }

  function flushAudio() {
    if (!socket || socket.readyState !== WebSocket.OPEN) return;
    while (pendingAudio.length) {
      const payload = pendingAudio.shift();
      if (payload) socket.send(payload);
    }
  }

  function handleEvent(raw) {
    let data;
    try { data = JSON.parse(raw); } catch { return; }
    const kind = data?.message_type;
    if (tray.hidden || !listening) return;
    if (kind === "session_started") {
      sessionReady = true;
      flushAudio();
      setStatus("Escuchando. El texto entra mientras hablas.");
      return;
    }
    if (kind === "partial_transcript") {
      onPartial(String(data.text || ""));
      return;
    }
    if (kind === "committed_transcript") {
      onCommitted(String(data.text || ""));
      return;
    }
    if (kind === "auth_error" || kind === "quota_exceeded" || kind === "error" || kind === "input_error") {
      setStatus("No se pudo transcribir.");
      apiFail("No se pudo transcribir.");
    }
  }

  function paintMic(on) {
    mic.setAttribute("aria-pressed", String(on));
    mic.setAttribute("aria-label", on ? "Detener" : "Hablar");
    mic.title = on ? "Detener" : "Hablar";
    micIcon.textContent = on ? "stop" : "mic";
  }

  function closeSocket(sock) {
    if (!sock || sock.readyState === WebSocket.CLOSED) return;
    try { sock.close(); } catch { /* ya cerrado */ }
  }

  function releaseHardware() {
    processor?.disconnect();
    processor = null;
    stream?.getTracks().forEach((track) => track.stop());
    stream = null;
    if (audioCtx) audioCtx.close().catch(() => {});
    audioCtx = null;
  }

  function micStill(epoch) {
    return epoch === micEpoch && !tray.hidden;
  }

  function dropAttempt(epoch, bag) {
    bag.node?.disconnect();
    if (processor === bag.node) processor = null;
    bag.stream?.getTracks().forEach((track) => track.stop());
    if (stream === bag.stream) stream = null;
    if (bag.ctx) bag.ctx.close().catch(() => {});
    if (audioCtx === bag.ctx) audioCtx = null;
    closeSocket(bag.sock);
    if (socket === bag.sock) socket = null;
    if (micEpoch === epoch) listening = false;
  }

  async function startMic() {
    const epoch = micEpoch;
    const bag = {};
    const tokenRes = await apiSend("/chat/scribe-token", { method: "POST" });
    if (!micStill(epoch)) throw new Error("closed");
    if (tokenRes.status < 200 || tokenRes.status >= 300) {
      apiFail(tokenRes.data?.message || "No se pudo abrir el audio a texto.", { requestId: tokenRes.requestId });
      throw new Error("token");
    }
    const token = String(tokenRes.data?.token || "");
    if (!token) {
      apiFail("No se pudo abrir el audio a texto.");
      throw new Error("token");
    }
    bag.stream = await navigator.mediaDevices.getUserMedia({
      audio: { channelCount: 1, echoCancellation: true, noiseSuppression: true },
    });
    stream = bag.stream;
    if (!micStill(epoch)) {
      dropAttempt(epoch, bag);
      throw new Error("closed");
    }
    bag.ctx = new AudioContext();
    audioCtx = bag.ctx;
    await bag.ctx.resume();
    if (!micStill(epoch)) {
      dropAttempt(epoch, bag);
      throw new Error("closed");
    }
    const source = bag.ctx.createMediaStreamSource(bag.stream);
    listening = true;
    bag.node = bag.ctx.createScriptProcessor(4096, 1, 1);
    processor = bag.node;
    bag.node.onaudioprocess = (event) => {
      if (!listening || micEpoch !== epoch || audioCtx !== bag.ctx) return;
      sendChunk(pcm16(event.inputBuffer.getChannelData(0), bag.ctx.sampleRate));
    };
    const mute = bag.ctx.createGain();
    mute.gain.value = 0;
    source.connect(bag.node);
    bag.node.connect(mute);
    mute.connect(bag.ctx.destination);
    const url = new URL("wss://api.elevenlabs.io/v1/speech-to-text/realtime");
    url.searchParams.set("model_id", "scribe_v3_live");
    url.searchParams.set("audio_format", "pcm_16000");
    url.searchParams.set("commit_strategy", "vad");
    url.searchParams.set("vad_silence_threshold_secs", "0.8");
    url.searchParams.set("token", token);
    bag.sock = new WebSocket(url);
    socket = bag.sock;
    if (!micStill(epoch)) {
      dropAttempt(epoch, bag);
      throw new Error("closed");
    }
    bag.sock.addEventListener("message", (event) => {
      if (micEpoch !== epoch || tray.hidden) return;
      if (typeof event.data === "string") handleEvent(event.data);
    });
    bag.sock.addEventListener("error", () => {
      if (micEpoch !== epoch || tray.hidden) return;
      setStatus("No se pudo transcribir.");
    });
    setStatus("Conectando el audio a texto…");
  }

  async function stopMic(keepTail = true) {
    const epoch = micEpoch + 1;
    micEpoch = epoch;
    const sock = socket;
    listening = false;
    paintMic(false);
    if (!keepTail) holdSpeech = true;
    releaseHardware();
    sessionReady = false;
    pendingAudio.length = 0;
    if (keepTail && micStill(epoch) && sock && sock.readyState === WebSocket.OPEN) {
      try { sock.send(JSON.stringify({ message_type: "commit" })); } catch { /* cerrado */ }
      await new Promise((resolve) => { window.setTimeout(resolve, 700); });
    }
    if (socket === sock) {
      closeSocket(sock);
      socket = null;
    }
    if (micEpoch === epoch && !tray.hidden) setStatus(idleStatus());
  }

  function cutMic() {
    const live = listening || stream || socket || audioCtx;
    micEpoch += 1;
    listening = false;
    holdSpeech = true;
    paintMic(false);
    releaseHardware();
    const sock = socket;
    socket = null;
    sessionReady = false;
    pendingAudio.length = 0;
    closeSocket(sock);
    if (live) setStatus(idleStatus());
  }

  mic.addEventListener("click", async () => {
    if (listening) {
      await stopMic();
      return;
    }
    stopVoice();
    mic.disabled = true;
    try {
      holdSpeech = false;
      sessionReady = false;
      pendingAudio.length = 0;
      heardPartial = false;
      await startMic();
      paintMic(true);
    } catch (err) {
      if (err instanceof Error && err.message === "closed") return;
      listening = false;
      paintMic(false);
      await stopMic();
      if (!(err instanceof Error) || err.message !== "token") {
        setStatus("No se pudo abrir el micrófono.");
        apiFail("No se pudo abrir el micrófono.");
      }
    } finally {
      mic.disabled = false;
    }
  });

  draft.addEventListener("input", () => {
    if (paintDraft) return;
    utterStart = -1;
    spokeDraft = false;
  });

  form.addEventListener("submit", (event) => {
    event.preventDefault();
    const spoken = spokeDraft || listening;
    stopVoice();
    if (spoken) primeVoice();
    if (listening) {
      holdSpeech = true;
      stopMic(false);
    }
    void deliver(draft.value.trim(), spoken);
  });

  shut.addEventListener("click", () => onClose());

  return {
    tray,
    isOpen: () => !tray.hidden,
    open: () => { tray.hidden = false; },
    close: () => {
      tray.hidden = true;
      stopVoice();
      cutMic();
    },
    place(menu) {
      const root = parseFloat(getComputedStyle(document.documentElement).fontSize) || 16;
      const menuWidth = menu.getBoundingClientRect().width || root * 21.333;
      const width = Math.max(root * 16, (window.innerWidth - menuWidth) / 2);
      tray.style.width = `${width / root}rem`;
      menu.style.marginRight = "0";
    },
  };
}
