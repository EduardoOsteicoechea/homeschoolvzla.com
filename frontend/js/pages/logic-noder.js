import { shellReady } from "/js/app.js?v=4";
if (!(await shellReady)) await new Promise(() => {});
import { apiSend } from "/js/lib/api.js";
import { refreshAuthSession } from "/js/lib/auth.js";
import { apiFail, requireService } from "/js/lib/productGate.js";
import { setBanner } from "/js/lib/page-loader.js";
import { bindInk, cropSVG, drawAnswerGuides, innerSVG, svgFromInk } from "/js/lib/v2-sheet.js?v=28";

const PAD = { w: 80, h: 36, kind: "respuesta" };
const KINDS = {
  premise: "Premisa",
  hermeneutic: "Condición hermenéutica",
  premiseSet: "Conjunto de premisas",
  hermeneuticSet: "Hermeneutic set",
  conclusion: "Conclusión",
};

const root = document.querySelector("[data-logic-noder]");
const banner = root.querySelector("[data-banner]");
const side = root.querySelector("[data-side]");
const board = root.querySelector("[data-board]");
const nodesHost = root.querySelector("[data-nodes]");
const wiresSvg = root.querySelector("[data-wires]");
const inputsHost = root.querySelector("[data-inputs]");
const sessionsHost = root.querySelector("[data-sessions]");
const statusEl = root.querySelector("[data-status]");
const scoreEl = root.querySelector("[data-score]");
const reasonEl = root.querySelector("[data-reason]");

const state = {
  session: null,
  sessions: [],
  pendingFrom: "",
  saveTimer: 0,
  saving: false,
  dirty: false,
};

await requireService("homescool", { requireSubscription: true });
await refreshAuthSession();
setBanner(banner, "");
banner.hidden = true;
side.hidden = false;
board.hidden = false;

root.querySelector("[data-new-session]").addEventListener("click", () => void newSession());
root.querySelector("[data-add-input]").addEventListener("click", () => {
  if (!state.session) return;
  state.session.inputs.push("");
  paintInputs();
  queueSave();
});
root.querySelectorAll("[data-add]").forEach((button) => {
  button.addEventListener("click", () => addNode(button.dataset.add));
});
board.addEventListener("click", (event) => {
  if (event.target === board || event.target === nodesHost || event.target === wiresSvg) {
    state.pendingFrom = "";
    paintNodes();
  }
});
window.addEventListener("resize", paintWires);

await loadHistory();
if (state.sessions[0]) await openSession(state.sessions[0].id);
else await newSession();

function uid() {
  const bytes = new Uint8Array(12);
  crypto.getRandomValues(bytes);
  return [...bytes].map((n) => n.toString(16).padStart(2, "0")).join("");
}

function setStatus(text) {
  statusEl.textContent = text || "";
}

function queueSave() {
  state.dirty = true;
  window.clearTimeout(state.saveTimer);
  state.saveTimer = window.setTimeout(() => void saveSession(), 500);
}

async function saveSession() {
  if (!state.session || state.saving) {
    if (state.session) state.dirty = true;
    return;
  }
  collectInk();
  state.saving = true;
  state.dirty = false;
  const body = {
    id: state.session.id,
    title: state.session.title,
    nodes: state.session.nodes,
    wires: state.session.wires,
    inputs: state.session.inputs,
    generatedConclusion: state.session.generatedConclusion || "",
    score: state.session.score ?? null,
    reasoning: state.session.reasoning || "",
    createdAt: state.session.createdAt,
    updatedAt: state.session.updatedAt,
  };
  const res = await apiSend(`/logic-noder/sessions/${encodeURIComponent(state.session.id)}`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  state.saving = false;
  if (res.status !== 200) {
    apiFail(res.data?.message || "No se pudo guardar la sesión.");
    return;
  }
  state.session.updatedAt = res.data.updatedAt;
  await loadHistory();
  if (state.dirty) queueSave();
}

async function loadHistory() {
  const res = await apiSend("/logic-noder/sessions");
  if (res.status !== 200) {
    apiFail(res.data?.message || "No se pudo leer el historial.");
    return;
  }
  state.sessions = res.data.sessions || [];
  paintHistory();
}

async function newSession() {
  if (state.session) await saveSession();
  const res = await apiSend("/logic-noder/sessions", { method: "POST" });
  if (res.status !== 200) {
    apiFail(res.data?.message || "No se pudo abrir una sesión nueva.");
    return;
  }
  applySession(res.data);
  await loadHistory();
}

async function openSession(id) {
  if (state.session?.id === id) return;
  if (state.session) await saveSession();
  const res = await apiSend(`/logic-noder/sessions/${encodeURIComponent(id)}`);
  if (res.status !== 200) {
    apiFail(res.data?.message || "No se pudo abrir esa sesión.");
    return;
  }
  applySession(res.data);
}

function applySession(doc) {
  state.session = {
    id: doc.id,
    title: doc.title || "Sesión",
    nodes: Array.isArray(doc.nodes) ? doc.nodes : [],
    wires: Array.isArray(doc.wires) ? doc.wires : [],
    inputs: Array.isArray(doc.inputs) ? doc.inputs : [],
    generatedConclusion: doc.generatedConclusion || "",
    score: typeof doc.score === "number" ? doc.score : null,
    reasoning: doc.reasoning || "",
    createdAt: doc.createdAt,
    updatedAt: doc.updatedAt,
  };
  state.pendingFrom = "";
  paintAll();
}

function paintAll() {
  paintInputs();
  paintNodes();
  paintHistory();
  paintScore();
}

function paintScore() {
  if (typeof state.session?.score === "number") {
    scoreEl.hidden = false;
    scoreEl.textContent = `Solidez: ${state.session.score}`;
  } else {
    scoreEl.hidden = true;
    scoreEl.textContent = "";
  }
  if (state.session?.reasoning) {
    reasonEl.hidden = false;
    reasonEl.textContent = state.session.reasoning;
  } else {
    reasonEl.hidden = true;
    reasonEl.textContent = "";
  }
}

function paintHistory() {
  sessionsHost.replaceChildren();
  for (const row of state.sessions) {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "button logic-noder__session";
    if (row.id === state.session?.id) button.dataset.current = "";
    const when = row.updatedAt ? new Date(row.updatedAt).toLocaleString("es-VE") : "";
    const score = typeof row.score === "number" ? ` · ${row.score}` : "";
    button.textContent = `${row.title || "Sesión"}${score}`;
    button.title = when;
    button.addEventListener("click", () => void openSession(row.id));
    sessionsHost.append(button);
  }
}

function paintInputs() {
  inputsHost.replaceChildren();
  (state.session?.inputs || []).forEach((text, index) => {
    const row = document.createElement("div");
    row.className = "logic-noder__input";
    const field = document.createElement("textarea");
    field.value = text;
    field.rows = 2;
    field.setAttribute("aria-label", `Condición ${index + 1}`);
    field.addEventListener("input", () => {
      state.session.inputs[index] = field.value;
      queueSave();
    });
    const trash = document.createElement("button");
    trash.type = "button";
    trash.className = "logic-noder__icon";
    trash.title = "Quitar condición";
    trash.setAttribute("aria-label", "Quitar condición");
    trash.innerHTML = '<span class="material-symbols-outlined" aria-hidden="true">delete</span>';
    trash.addEventListener("click", () => {
      state.session.inputs.splice(index, 1);
      paintInputs();
      queueSave();
    });
    row.append(field, trash);
    inputsHost.append(row);
  });
}

function addNode(kind) {
  if (!state.session || !KINDS[kind]) return;
  collectInk();
  const n = state.session.nodes.length;
  const narrow = board.clientWidth < 640;
  state.session.nodes.push({
    id: uid(),
    kind,
    x: narrow ? 16 : 24 + (n % 3) * 340,
    y: narrow ? 16 + n * 300 : 24 + Math.floor(n / 3) * 300,
    svg: "",
    title: KINDS[kind],
  });
  paintNodes();
  queueSave();
}

function collectInk() {
  if (!state.session) return;
  for (const node of state.session.nodes) {
    const svg = nodesHost.querySelector(`[data-node="${CSS.escape(node.id)}"] .v2-item__ink`);
    if (svg) node.svg = svgFromInk(svg, PAD);
  }
}

function nodeById(id) {
  return state.session?.nodes.find((node) => node.id === id);
}

function canWire(fromKind, toKind) {
  if (toKind === "premiseSet") return fromKind === "premise";
  if (toKind === "hermeneuticSet") return fromKind === "hermeneutic";
  if (toKind === "conclusion") return fromKind === "premiseSet" || fromKind === "hermeneuticSet";
  return false;
}

function connect(fromId, toId) {
  const from = nodeById(fromId);
  const to = nodeById(toId);
  if (!from || !to || from.id === to.id) return;
  if (!canWire(from.kind, to.kind)) {
    setStatus("Esa conexión no entra en este nodo.");
    return;
  }
  if (state.session.wires.some((wire) => wire.from === from.id && wire.to === to.id)) return;
  if (to.kind === "conclusion") {
    const same = state.session.wires.filter((wire) => wire.to === to.id && nodeById(wire.from)?.kind === from.kind);
    if (same.length) {
      state.session.wires = state.session.wires.filter((wire) => wire.to !== to.id || nodeById(wire.from)?.kind !== from.kind);
    }
  }
  state.session.wires.push({ id: uid(), from: from.id, to: to.id });
  state.pendingFrom = "";
  setStatus("");
  paintNodes();
  queueSave();
}

function paintNodes() {
  collectInk();
  nodesHost.replaceChildren();
  for (const node of state.session?.nodes || []) {
    nodesHost.append(buildNode(node));
  }
  requestAnimationFrame(paintWires);
}

function buildNode(node) {
  const card = document.createElement("article");
  card.className = "logic-noder__node";
  card.dataset.node = node.id;
  card.dataset.kind = node.kind;
  card.style.left = `${node.x}px`;
  card.style.top = `${node.y}px`;

  const head = document.createElement("header");
  head.className = "logic-noder__node-head";
  const title = document.createElement("p");
  title.className = "logic-noder__node-title";
  title.textContent = node.title || KINDS[node.kind] || node.kind;
  const drop = document.createElement("button");
  drop.type = "button";
  drop.className = "logic-noder__icon";
  drop.title = "Quitar nodo";
  drop.setAttribute("aria-label", "Quitar nodo");
  drop.innerHTML = '<span class="material-symbols-outlined" aria-hidden="true">delete</span>';
  drop.addEventListener("click", (event) => {
    event.stopPropagation();
    collectInk();
    state.session.nodes = state.session.nodes.filter((row) => row.id !== node.id);
    state.session.wires = state.session.wires.filter((wire) => wire.from !== node.id && wire.to !== node.id);
    paintNodes();
    queueSave();
  });
  head.append(title, drop);
  bindDrag(head, node, card);

  const ports = document.createElement("div");
  ports.className = "logic-noder__ports";
  if (node.kind !== "premise" && node.kind !== "hermeneutic") {
    const inn = portButton("in", node);
    ports.append(inn);
  }
  if (node.kind !== "conclusion") {
    const out = portButton("out", node);
    ports.append(out);
  }

  const pad = document.createElement("div");
  pad.className = "logic-noder__pad";
  const stage = document.createElement("div");
  stage.className = "logic-noder__stage";
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("class", "v2-item__ink");
  svg.setAttribute("viewBox", `0 0 ${PAD.w} ${PAD.h}`);
  svg.setAttribute("preserveAspectRatio", "none");
  if (node.svg) svg.innerHTML = innerSVG(node.svg);
  stage.append(svg);
  drawAnswerGuides(stage, PAD, "lines");
  pad.append(stage);
  bindInk(svg, PAD, {
    tool: () => "draw",
    color: () => "#0b0b0c",
    stroke: () => 0.17,
    dash: () => false,
    brush: () => "grafito",
    draw: () => {
      node.svg = svgFromInk(svg, PAD);
      queueSave();
    },
  });

  card.append(head, ports, pad);

  if (node.kind === "premiseSet") {
    const order = document.createElement("ol");
    order.className = "logic-noder__order";
    state.session.wires.filter((wire) => wire.to === node.id).forEach((wire, index) => {
      const item = document.createElement("li");
      item.textContent = `Premisa ${index + 1}`;
      order.append(item);
    });
    card.append(order);
  }

  if (node.kind === "conclusion") {
    if (state.session.generatedConclusion) {
      const gen = document.createElement("p");
      gen.className = "logic-noder__generated";
      gen.textContent = state.session.generatedConclusion;
      card.append(gen);
    }
    const actions = document.createElement("div");
    actions.className = "logic-noder__actions";
    const genBtn = document.createElement("button");
    genBtn.type = "button";
    genBtn.className = "button";
    genBtn.textContent = "Generar conclusión";
    genBtn.addEventListener("click", () => void runConclude());
    const scoreBtn = document.createElement("button");
    scoreBtn.type = "button";
    scoreBtn.className = "button";
    scoreBtn.textContent = "Analizar";
    scoreBtn.addEventListener("click", () => void runAnalyze());
    actions.append(genBtn, scoreBtn);
    card.append(actions);
  }
  return card;
}

function portButton(kind, node) {
  const button = document.createElement("button");
  button.type = "button";
  button.className = "logic-noder__icon logic-noder__port";
  button.dataset.port = kind;
  button.title = kind === "in" ? "Entrada" : "Salida";
  button.setAttribute("aria-label", kind === "in" ? "Entrada" : "Salida");
  button.innerHTML = `<span class="material-symbols-outlined" aria-hidden="true">${kind === "in" ? "west" : "east"}</span>`;
  if (kind === "out" && state.pendingFrom === node.id) button.dataset.armed = "";
  button.addEventListener("click", (event) => {
    event.stopPropagation();
    if (kind === "out") {
      state.pendingFrom = state.pendingFrom === node.id ? "" : node.id;
      paintNodes();
      return;
    }
    if (!state.pendingFrom) {
      setStatus("Elige primero la salida de otro nodo.");
      return;
    }
    connect(state.pendingFrom, node.id);
  });
  return button;
}

function bindDrag(handle, node, card) {
  handle.addEventListener("pointerdown", (event) => {
    if (event.target.closest("button")) return;
    event.preventDefault();
    handle.setPointerCapture(event.pointerId);
    const startX = event.clientX;
    const startY = event.clientY;
    const origX = node.x;
    const origY = node.y;
    const move = (ev) => {
      node.x = Math.max(0, origX + ev.clientX - startX);
      node.y = Math.max(0, origY + ev.clientY - startY);
      card.style.left = `${node.x}px`;
      card.style.top = `${node.y}px`;
      paintWires();
    };
    const up = () => {
      handle.removeEventListener("pointermove", move);
      handle.removeEventListener("pointerup", up);
      queueSave();
    };
    handle.addEventListener("pointermove", move);
    handle.addEventListener("pointerup", up);
  });
}

function portPoint(nodeId, kind) {
  const port = nodesHost.querySelector(`[data-node="${CSS.escape(nodeId)}"] [data-port="${kind}"]`);
  if (!port) return null;
  const boardBox = board.getBoundingClientRect();
  const box = port.getBoundingClientRect();
  return {
    x: box.left + box.width / 2 - boardBox.left + board.scrollLeft,
    y: box.top + box.height / 2 - boardBox.top + board.scrollTop,
  };
}

function paintWires() {
  const width = Math.max(board.scrollWidth, board.clientWidth);
  const height = Math.max(board.scrollHeight, board.clientHeight);
  wiresSvg.setAttribute("viewBox", `0 0 ${width} ${height}`);
  wiresSvg.setAttribute("width", String(width));
  wiresSvg.setAttribute("height", String(height));
  wiresSvg.replaceChildren();
  for (const wire of state.session?.wires || []) {
    const from = portPoint(wire.from, "out");
    const to = portPoint(wire.to, "in");
    if (!from || !to) continue;
    const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
    const mid = (from.x + to.x) / 2;
    path.setAttribute("d", `M ${from.x} ${from.y} C ${mid} ${from.y}, ${mid} ${to.y}, ${to.x} ${to.y}`);
    path.setAttribute("class", "logic-noder__wire");
    wiresSvg.append(path);
  }
}

function graphPayload() {
  collectInk();
  const conclusion = state.session.nodes.find((node) => node.kind === "conclusion");
  if (!conclusion) return null;
  const premiseWire = state.session.wires.find((wire) => wire.to === conclusion.id && nodeById(wire.from)?.kind === "premiseSet");
  const hermeneuticWire = state.session.wires.find((wire) => wire.to === conclusion.id && nodeById(wire.from)?.kind === "hermeneuticSet");
  if (!premiseWire || !hermeneuticWire) return null;
  const premises = state.session.wires.filter((wire) => wire.to === premiseWire.from).map((wire) => nodeById(wire.from)).filter(Boolean);
  const hermeneutics = state.session.wires.filter((wire) => wire.to === hermeneuticWire.from).map((wire) => nodeById(wire.from)).filter(Boolean);
  if (!premises.length || !hermeneutics.length) return null;
  return { conclusion, premises, hermeneutics, premiseSet: nodeById(premiseWire.from), hermeneuticSet: nodeById(hermeneuticWire.from) };
}

async function imagesFor(graph, includeConclusion) {
  const body = new FormData();
  const rows = [];
  graph.premises.forEach((node, index) => rows.push({ node, label: `Premisa ${index + 1}` }));
  if (graph.premiseSet) rows.push({ node: graph.premiseSet, label: "Conjunto de premisas" });
  graph.hermeneutics.forEach((node, index) => rows.push({ node, label: `Condición hermenéutica ${index + 1}` }));
  if (graph.hermeneuticSet) rows.push({ node: graph.hermeneuticSet, label: "Hermeneutic set" });
  if (includeConclusion) rows.push({ node: graph.conclusion, label: "Conclusión" });
  for (const row of rows) {
    const svg = row.node.svg || `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${PAD.w} ${PAD.h}"></svg>`;
    const blob = await cropSVG(svg, PAD);
    if (!blob) throw new Error("No se pudo leer un recuadro.");
    body.append("label", row.label);
    body.append("image", blob, "nodo.png");
  }
  return body;
}

async function runConclude() {
  const graph = graphPayload();
  if (!graph) {
    apiFail("Conecta las premisas a un conjunto, las condiciones a un hermeneutic set, y esos dos conjuntos a la conclusión.");
    return;
  }
  setStatus("Generando la conclusión…");
  await saveSession();
  try {
    const body = await imagesFor(graph, false);
    const res = await apiSend(`/logic-noder/sessions/${encodeURIComponent(state.session.id)}/conclude`, {
      method: "POST",
      body,
      timeoutMs: 180000,
    });
    if (res.status !== 200) {
      setStatus("");
      apiFail(res.data?.message || "No se pudo generar la conclusión.");
      return;
    }
    state.session.generatedConclusion = res.data.conclusion || "";
    paintNodes();
    setStatus("Conclusión generada.");
  } catch (err) {
    setStatus("");
    apiFail(err.message || "No se pudo generar la conclusión.");
  }
}

async function runAnalyze() {
  const graph = graphPayload();
  if (!graph) {
    apiFail("Conecta las premisas a un conjunto, las condiciones a un hermeneutic set, y esos dos conjuntos a la conclusión.");
    return;
  }
  setStatus("Analizando el argumento…");
  await saveSession();
  try {
    const body = await imagesFor(graph, true);
    const res = await apiSend(`/logic-noder/sessions/${encodeURIComponent(state.session.id)}/analyze`, {
      method: "POST",
      body,
      timeoutMs: 180000,
    });
    if (res.status !== 200) {
      setStatus("");
      apiFail(res.data?.message || "No se pudo analizar el argumento.");
      return;
    }
    state.session.score = res.data.score;
    state.session.reasoning = res.data.reasoning || "";
    paintScore();
    await loadHistory();
    setStatus("Análisis listo.");
  } catch (err) {
    setStatus("");
    apiFail(err.message || "No se pudo analizar el argumento.");
  }
}
