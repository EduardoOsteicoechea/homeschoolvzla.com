import { apiSend } from "./api.js";
import { apiFail } from "./productGate.js";

export function createChatTray(onClose) {
  const tray = document.createElement("aside");
  tray.className = "chat-tray";
  tray.hidden = true;
  tray.setAttribute("aria-label", "Chat");
  const head = document.createElement("header");
  head.className = "chat-tray__head";
  const title = document.createElement("span");
  title.textContent = "Chat";
  const shut = document.createElement("button");
  shut.type = "button";
  shut.title = "Cerrar chat";
  shut.setAttribute("aria-label", "Cerrar chat");
  const shutIcon = document.createElement("span");
  shutIcon.className = "material-symbols-outlined";
  shutIcon.setAttribute("aria-hidden", "true");
  shutIcon.textContent = "close";
  shut.append(shutIcon);
  head.append(title, shut);
  const log = document.createElement("div");
  log.className = "chat-log";
  const status = document.createElement("p");
  status.className = "item-meta";
  status.textContent = "El texto se queda en la barra. Pulsa enviar cuando termines el párrafo.";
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
  let socket = null;
  let audioCtx = null;
  let processor = null;
  let stream = null;
  let sessionReady = false;
  const pendingAudio = [];

  function setStatus(text) {
    status.textContent = text;
  }

  function scrollLog() {
    log.scrollTop = log.scrollHeight;
  }

  function addBubble(kind) {
    const bubble = document.createElement("div");
    bubble.className = kind === "user" ? "chat-bubble chat-bubble--user" : "chat-bubble";
    log.append(bubble);
    scrollLog();
    return bubble;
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

  function enqueue(userText) {
    const pending = addBubble("assistant");
    pending.textContent = "…";
    queued.push(userText);
    chain = chain.then(() => completeTurn(pending));
  }

  async function completeTurn(pending) {
    const userText = queued.shift();
    if (!userText) return;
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

  function deliver(clean) {
    if (!clean) return;
    if (utterStart >= 0) dropCommit = true;
    utterStart = -1;
    heardPartial = false;
    lastCommitted = clean;
    showDraft("");
    const bubble = addBubble("user");
    bubble.textContent = clean;
    enqueue(clean);
  }

  function onPartial(text) {
    if (holdSpeech) return;
    const clean = text.trim();
    if (!clean) return;
    heardPartial = true;
    placeUtterance(clean, false);
  }

  function onCommitted(text) {
    if (holdSpeech) return;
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

  async function startMic() {
    const tokenRes = await apiSend("/chat/scribe-token", { method: "POST" });
    if (tokenRes.status < 200 || tokenRes.status >= 300) {
      apiFail(tokenRes.data?.message || "No se pudo abrir el audio a texto.", { requestId: tokenRes.requestId });
      throw new Error("token");
    }
    const token = String(tokenRes.data?.token || "");
    if (!token) {
      apiFail("No se pudo abrir el audio a texto.");
      throw new Error("token");
    }
    stream = await navigator.mediaDevices.getUserMedia({
      audio: { channelCount: 1, echoCancellation: true, noiseSuppression: true },
    });
    audioCtx = new AudioContext();
    await audioCtx.resume();
    const source = audioCtx.createMediaStreamSource(stream);
    listening = true;
    processor = audioCtx.createScriptProcessor(4096, 1, 1);
    processor.onaudioprocess = (event) => {
      if (!listening || !audioCtx) return;
      sendChunk(pcm16(event.inputBuffer.getChannelData(0), audioCtx.sampleRate));
    };
    const mute = audioCtx.createGain();
    mute.gain.value = 0;
    source.connect(processor);
    processor.connect(mute);
    mute.connect(audioCtx.destination);
    const url = new URL("wss://api.elevenlabs.io/v1/speech-to-text/realtime");
    url.searchParams.set("model_id", "scribe_v3_live");
    url.searchParams.set("audio_format", "pcm_16000");
    url.searchParams.set("commit_strategy", "vad");
    url.searchParams.set("vad_silence_threshold_secs", "0.8");
    url.searchParams.set("token", token);
    socket = new WebSocket(url);
    socket.addEventListener("message", (event) => {
      if (typeof event.data === "string") handleEvent(event.data);
    });
    socket.addEventListener("error", () => setStatus("No se pudo transcribir."));
    setStatus("Conectando el audio a texto…");
  }

  async function stopMic(keepTail = true) {
    const sock = socket;
    listening = false;
    paintMic(false);
    if (!keepTail) holdSpeech = true;
    processor?.disconnect();
    processor = null;
    stream?.getTracks().forEach((track) => track.stop());
    stream = null;
    if (audioCtx) audioCtx.close().catch(() => {});
    audioCtx = null;
    if (keepTail && sock && sock.readyState === WebSocket.OPEN) {
      sock.send(JSON.stringify({ message_type: "commit" }));
      await new Promise((resolve) => { window.setTimeout(resolve, 700); });
    }
    if (sock && sock.readyState === WebSocket.OPEN) sock.close();
    if (socket === sock) socket = null;
    sessionReady = false;
    pendingAudio.length = 0;
    setStatus("El texto se queda en la barra. Pulsa enviar cuando termines.");
  }

  mic.addEventListener("click", async () => {
    if (listening) {
      await stopMic();
      return;
    }
    mic.disabled = true;
    try {
      holdSpeech = false;
      sessionReady = false;
      pendingAudio.length = 0;
      heardPartial = false;
      await startMic();
      paintMic(true);
    } catch (err) {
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
    if (!paintDraft) utterStart = -1;
  });

  form.addEventListener("submit", (event) => {
    event.preventDefault();
    if (listening) {
      holdSpeech = true;
      stopMic(false);
    }
    deliver(draft.value.trim());
  });

  shut.addEventListener("click", () => onClose());

  return {
    tray,
    isOpen: () => !tray.hidden,
    open: () => { tray.hidden = false; },
    close: () => {
      tray.hidden = true;
      if (listening) stopMic();
    },
    place(menu) {
      const root = parseFloat(getComputedStyle(document.documentElement).fontSize) || 16;
      const menuWidth = menu.getBoundingClientRect().width || root * 21.333;
      const width = Math.max(root * 16, (window.innerWidth - menuWidth) / 2);
      tray.style.width = `${width / root}rem`;
      menu.style.marginRight = `${width / root}rem`;
    },
  };
}
