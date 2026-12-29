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
const ZOOM_MIN = 0.25;
const ZOOM_MAX = 2.5;
const GRID = 24;

const root = document.querySelector("[data-logic-noder]");
const banner = root.querySelector("[data-banner]");
const side = root.querySelector("[data-side]");
const board = root.querySelector("[data-board]");
const world = root.querySelector("[data-world]");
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
  selectedNode: "",
  selectedWire: "",
  saveTimer: 0,
  saving: false,
  dirty: false,
  panX: 48,
  panY: 48,
  zoom: 1,
  pointers: new Map(),
  gesture: null,
};

await requireService("homescool", { requireSubscription: true });
await refreshAuthSession();
setBanner(banner, "");
banner.hidden = true;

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

board.addEventListener("pointerdown", onBoardPointerDown);
board.addEventListener("pointermove", onBoardPointerMove);
board.addEventListener("pointerup", onBoardPointerUp);
board.addEventListener("pointercancel", onBoardPointerUp);
board.addEventListener("wheel", onBoardWheel, { passive: false });
board.addEventListener("contextmenu", (event) => event.preventDefault());
window.addEventListener("keydown", onKey);
window.addEventListener("resize", () => {
  applyView();
  paintWires();
});

await loadHistory();
if (state.sessions[0]) await openSession(state.sessions[0].id);
else await newSession();
side.hidden = false;
board.hidden = false;
applyView();
paintWires();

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
  state.selectedNode = "";
  state.selectedWire = "";
  state.gesture = null;
  state.panX = 48;
  state.panY = 48;
  state.zoom = 1;
  paintAll();
}

function paintAll() {
  paintInputs();
  paintNodes();
  paintHistory();
  paintScore();
  applyView();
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

function viewCenter() {
  const box = board.getBoundingClientRect();
  return clientToWorld(box.left + box.width / 2, box.top + box.height / 2);
}

function addNode(kind) {
  if (!state.session || !KINDS[kind]) return;
  collectInk();
  const n = state.session.nodes.length;
  const center = viewCenter();
  state.session.nodes.push({
    id: uid(),
    kind,
    x: center.x - 150 + (n % 3) * 36,
    y: center.y - 90 + n * 36,
    svg: "",
    title: KINDS[kind],
  });
  state.selectedNode = state.session.nodes[state.session.nodes.length - 1].id;
  state.selectedWire = "";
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

function inputAccepts(node, fromKind, socket) {
  if (!node) return false;
  if (node.kind === "conclusion") {
    if (socket === "premiseSet") return fromKind === "premiseSet";
    if (socket === "hermeneuticSet") return fromKind === "hermeneuticSet";
    return fromKind === "premiseSet" || fromKind === "hermeneuticSet";
  }
  return canWire(fromKind, node.kind);
}

function connect(fromId, toId, socket) {
  const from = nodeById(fromId);
  const to = nodeById(toId);
  if (!from || !to || from.id === to.id) return false;
  if (!inputAccepts(to, from.kind, socket)) {
    setStatus("Esa conexión no entra en este nodo.");
    return false;
  }
  if (state.session.wires.some((wire) => wire.from === from.id && wire.to === to.id)) return true;
  if (to.kind === "conclusion") {
    state.session.wires = state.session.wires.filter((wire) => wire.to !== to.id || nodeById(wire.from)?.kind !== from.kind);
  }
  state.session.wires.push({ id: uid(), from: from.id, to: to.id });
  state.selectedWire = "";
  setStatus("");
  paintNodes();
  queueSave();
  return true;
}

function removeWire(id) {
  if (!state.session) return;
  state.session.wires = state.session.wires.filter((wire) => wire.id !== id);
  if (state.selectedWire === id) state.selectedWire = "";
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
  if (state.selectedNode === node.id) card.dataset.selected = "";
  card.style.left = `${node.x}px`;
  card.style.top = `${node.y}px`;
  card.addEventListener("pointerdown", (event) => {
    if (event.target.closest("[data-socket], button, .logic-noder__pad")) return;
    const near = socketAt(event.clientX, event.clientY, 16);
    if (near && near.nodeId === node.id) {
      event.preventDefault();
      event.stopPropagation();
      startLink(event, node, near.kind, near.socket);
      return;
    }
    selectNode(node.id);
  });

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
    if (state.selectedNode === node.id) state.selectedNode = "";
    paintNodes();
    queueSave();
  });
  head.append(title, drop);
  bindHeaderDrag(head, node, card);

  const body = document.createElement("div");
  body.className = "logic-noder__node-body";

  if (node.kind === "conclusion") {
    body.append(socketEl(node, "in", "premiseSet", "Conjunto de premisas"));
    body.append(socketEl(node, "in", "hermeneuticSet", "Hermeneutic set"));
  } else if (node.kind === "premiseSet" || node.kind === "hermeneuticSet") {
    body.append(socketEl(node, "in", "in", "Entrada"));
  }
  if (node.kind !== "conclusion") {
    body.append(socketEl(node, "out", "out", "Salida"));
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
  pad.addEventListener("pointerdown", (event) => {
    const near = socketAt(event.clientX, event.clientY, 14);
    if (near) {
      const owner = nodeById(near.nodeId);
      if (owner) {
        event.preventDefault();
        event.stopPropagation();
        startLink(event, owner, near.kind, near.socket);
        return;
      }
    }
    selectNode(node.id);
    event.stopPropagation();
  });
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
  body.append(pad);

  if (node.kind === "premiseSet") {
    const order = document.createElement("ol");
    order.className = "logic-noder__order";
    state.session.wires.filter((wire) => wire.to === node.id).forEach((wire, index) => {
      const item = document.createElement("li");
      item.textContent = `Premisa ${index + 1}`;
      order.append(item);
    });
    body.append(order);
  }

  if (node.kind === "conclusion") {
    if (state.session.generatedConclusion) {
      const gen = document.createElement("p");
      gen.className = "logic-noder__generated";
      gen.textContent = state.session.generatedConclusion;
      body.append(gen);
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
    body.append(actions);
  }

  card.append(head, body);
  return card;
}

function socketEl(node, kind, socket, label) {
  const button = document.createElement("button");
  button.type = "button";
  button.className = "logic-noder__socket";
  button.dataset.socket = kind;
  button.dataset.node = node.id;
  button.dataset.slot = socket;
  button.dataset.kind = node.kind === "conclusion" && kind === "in" ? socket : node.kind;
  button.title = label;
  button.setAttribute("aria-label", label);
  button.addEventListener("pointerdown", (event) => {
    event.preventDefault();
    event.stopPropagation();
    startLink(event, node, kind, socket);
  });
  return button;
}

function selectNode(id) {
  state.selectedNode = id;
  state.selectedWire = "";
  nodesHost.querySelectorAll(".logic-noder__node").forEach((card) => {
    if (card.dataset.node === id) card.dataset.selected = "";
    else delete card.dataset.selected;
  });
  paintWires();
}

function bindHeaderDrag(handle, node, card) {
  handle.addEventListener("pointerdown", (event) => {
    if (event.target.closest("button")) return;
    event.preventDefault();
    event.stopPropagation();
    selectNode(node.id);
    card.style.zIndex = "7";
    handle.setPointerCapture(event.pointerId);
    const worldPt = clientToWorld(event.clientX, event.clientY);
    const grabX = worldPt.x - node.x;
    const grabY = worldPt.y - node.y;
    const move = (ev) => {
      const next = clientToWorld(ev.clientX, ev.clientY);
      node.x = next.x - grabX;
      node.y = next.y - grabY;
      card.style.left = `${node.x}px`;
      card.style.top = `${node.y}px`;
      paintWires();
    };
    const up = () => {
      handle.removeEventListener("pointermove", move);
      handle.removeEventListener("pointerup", up);
      handle.removeEventListener("pointercancel", up);
      card.style.zIndex = "";
      queueSave();
    };
    handle.addEventListener("pointermove", move);
    handle.addEventListener("pointerup", up);
    handle.addEventListener("pointercancel", up);
  });
}

function startLink(event, node, kind, socket) {
  selectNode(node.id);
  let fromId = node.id;
  let detached = null;
  if (kind === "in") {
    const existing = wiresInto(node, socket);
    if (!existing.length) {
      state.gesture = {
        type: "link-in",
        pointerId: event.pointerId,
        toId: node.id,
        socket,
      };
      board.setPointerCapture(event.pointerId);
      paintWires(clientToWorld(event.clientX, event.clientY), null, null, node.id, socket);
      return;
    }
    detached = existing[existing.length - 1];
    fromId = detached.from;
    state.session.wires = state.session.wires.filter((wire) => wire.id !== detached.id);
    paintWires();
  }
  state.gesture = {
    type: "link",
    pointerId: event.pointerId,
    fromId,
    detached,
  };
  board.setPointerCapture(event.pointerId);
  paintWires(null, clientToWorld(event.clientX, event.clientY), fromId);
}

function wiresInto(node, socket) {
  return (state.session?.wires || []).filter((wire) => {
    if (wire.to !== node.id) return false;
    if (node.kind !== "conclusion") return true;
    return nodeById(wire.from)?.kind === socket;
  });
}

function clientToWorld(clientX, clientY) {
  const box = board.getBoundingClientRect();
  return {
    x: (clientX - box.left - state.panX) / state.zoom,
    y: (clientY - box.top - state.panY) / state.zoom,
  };
}

function applyView() {
  world.style.transform = `translate(${state.panX}px, ${state.panY}px) scale(${state.zoom})`;
  const size = GRID * state.zoom;
  const major = size * 5;
  board.style.backgroundSize = `${major}px ${major}px, ${major}px ${major}px, ${size}px ${size}px, ${size}px ${size}px`;
  board.style.backgroundPosition = `${state.panX}px ${state.panY}px`;
}

function zoomAt(clientX, clientY, nextZoom) {
  const box = board.getBoundingClientRect();
  const worldPt = clientToWorld(clientX, clientY);
  state.zoom = Math.min(ZOOM_MAX, Math.max(ZOOM_MIN, nextZoom));
  state.panX = clientX - box.left - worldPt.x * state.zoom;
  state.panY = clientY - box.top - worldPt.y * state.zoom;
  applyView();
  paintWires();
}

function onBoardWheel(event) {
  event.preventDefault();
  const factor = event.deltaY < 0 ? 1.08 : 1 / 1.08;
  zoomAt(event.clientX, event.clientY, state.zoom * factor);
}

function onBoardPointerDown(event) {
  if (event.target.closest(".logic-noder__node, [data-socket], .logic-noder__wire-hit")) return;
  state.pointers.set(event.pointerId, { x: event.clientX, y: event.clientY });
  if (state.pointers.size === 2) {
    const pts = [...state.pointers.values()];
    state.gesture = {
      type: "pinch",
      dist: Math.hypot(pts[0].x - pts[1].x, pts[0].y - pts[1].y),
      zoom: state.zoom,
      midX: (pts[0].x + pts[1].x) / 2,
      midY: (pts[0].y + pts[1].y) / 2,
    };
    return;
  }
  if (event.button !== 0 && event.button !== 1) return;
  state.selectedNode = "";
  state.selectedWire = "";
  nodesHost.querySelectorAll(".logic-noder__node").forEach((card) => delete card.dataset.selected);
  paintWires();
  state.gesture = {
    type: "pan",
    pointerId: event.pointerId,
    x: event.clientX,
    y: event.clientY,
    panX: state.panX,
    panY: state.panY,
  };
  board.setPointerCapture(event.pointerId);
  board.dataset.panning = "";
}

function onBoardPointerMove(event) {
  if (state.pointers.has(event.pointerId)) {
    state.pointers.set(event.pointerId, { x: event.clientX, y: event.clientY });
  }
  const gesture = state.gesture;
  if (!gesture) return;
  if (gesture.type === "pinch" && state.pointers.size >= 2) {
    const pts = [...state.pointers.values()];
    const dist = Math.hypot(pts[0].x - pts[1].x, pts[0].y - pts[1].y);
    const midX = (pts[0].x + pts[1].x) / 2;
    const midY = (pts[0].y + pts[1].y) / 2;
    if (gesture.dist > 0) zoomAt(midX, midY, gesture.zoom * (dist / gesture.dist));
    state.panX += midX - gesture.midX;
    state.panY += midY - gesture.midY;
    gesture.midX = midX;
    gesture.midY = midY;
    gesture.dist = dist;
    gesture.zoom = state.zoom;
    applyView();
    return;
  }
  if (gesture.pointerId !== event.pointerId) return;
  if (gesture.type === "pan") {
    state.panX = gesture.panX + event.clientX - gesture.x;
    state.panY = gesture.panY + event.clientY - gesture.y;
    applyView();
    return;
  }
  if (gesture.type === "link") {
    paintWires(null, clientToWorld(event.clientX, event.clientY), gesture.fromId);
    return;
  }
  if (gesture.type === "link-in") {
    paintWires(clientToWorld(event.clientX, event.clientY), null, null, gesture.toId, gesture.socket);
  }
}

function onBoardPointerUp(event) {
  state.pointers.delete(event.pointerId);
  const gesture = state.gesture;
  if (!gesture) return;
  if (gesture.type === "pinch") {
    if (state.pointers.size < 2) state.gesture = null;
    return;
  }
  if (gesture.pointerId !== event.pointerId) return;
  board.releasePointerCapture?.(event.pointerId);
  delete board.dataset.panning;
  if (gesture.type === "pan") {
    state.gesture = null;
    return;
  }
  const hit = socketAt(event.clientX, event.clientY);
  if (gesture.type === "link") {
    if (hit && hit.kind === "in" && hit.nodeId !== gesture.fromId) {
      connect(gesture.fromId, hit.nodeId, hit.socket);
    } else if (gesture.detached) {
      queueSave();
      paintNodes();
    } else {
      paintWires();
    }
  } else if (gesture.type === "link-in") {
    if (hit && hit.kind === "out" && hit.nodeId !== gesture.toId) {
      connect(hit.nodeId, gesture.toId, gesture.socket);
    } else {
      paintWires();
    }
  }
  state.gesture = null;
}

function socketAt(clientX, clientY, radius = 22) {
  const el = document.elementFromPoint(clientX, clientY);
  const direct = el?.closest?.("[data-socket]");
  if (direct) {
    return {
      kind: direct.dataset.socket,
      nodeId: direct.dataset.node,
      socket: direct.dataset.slot,
    };
  }
  let best = null;
  let bestDist = radius;
  nodesHost.querySelectorAll("[data-socket]").forEach((socket) => {
    const box = socket.getBoundingClientRect();
    const dx = clientX - (box.left + box.width / 2);
    const dy = clientY - (box.top + box.height / 2);
    const dist = Math.hypot(dx, dy);
    if (dist < bestDist) {
      bestDist = dist;
      best = socket;
    }
  });
  if (!best) return null;
  return {
    kind: best.dataset.socket,
    nodeId: best.dataset.node,
    socket: best.dataset.slot,
  };
}

function onKey(event) {
  if (event.target.closest("textarea, input")) return;
  if (event.key === "Escape") {
    state.gesture = null;
    paintWires();
    return;
  }
  if ((event.key === "Delete" || event.key === "Backspace") && state.selectedWire) {
    event.preventDefault();
    removeWire(state.selectedWire);
  }
}

function socketPoint(nodeId, kind, slot) {
  const selector = slot && slot !== "in" && slot !== "out"
    ? `[data-node="${CSS.escape(nodeId)}"] [data-socket="${kind}"][data-slot="${slot}"]`
    : `[data-node="${CSS.escape(nodeId)}"] [data-socket="${kind}"]`;
  const port = nodesHost.querySelector(selector);
  if (!port) return null;
  const worldBox = world.getBoundingClientRect();
  const box = port.getBoundingClientRect();
  return {
    x: (box.left + box.width / 2 - worldBox.left) / state.zoom,
    y: (box.top + box.height / 2 - worldBox.top) / state.zoom,
  };
}

function noodlePath(from, to) {
  const dx = Math.max(Math.abs(to.x - from.x) * 0.5, 48);
  return `M ${from.x} ${from.y} C ${from.x + dx} ${from.y}, ${to.x - dx} ${to.y}, ${to.x} ${to.y}`;
}

function paintWires(tempFrom, tempTo, fromId, toId, toSlot) {
  wiresSvg.replaceChildren();
  for (const wire of state.session?.wires || []) {
    const fromNode = nodeById(wire.from);
    const toNode = nodeById(wire.to);
    if (!fromNode || !toNode) continue;
    const from = socketPoint(wire.from, "out");
    const slot = toNode.kind === "conclusion" ? fromNode.kind : "in";
    const to = socketPoint(wire.to, "in", slot);
    if (!from || !to) continue;
    wiresSvg.append(wirePath(from, to, fromNode.kind, wire.id));
  }
  if (tempTo && fromId) {
    const from = socketPoint(fromId, "out");
    const fromNode = nodeById(fromId);
    if (from && fromNode) wiresSvg.append(wirePath(from, tempTo, fromNode.kind, "", true));
  }
  if (tempFrom && toId) {
    const to = socketPoint(toId, "in", toSlot || "in");
    if (to) wiresSvg.append(wirePath(tempFrom, to, "premise", "", true));
  }
}

function wirePath(from, to, kind, id, temp) {
  const group = document.createElementNS("http://www.w3.org/2000/svg", "g");
  const d = noodlePath(from, to);
  const shadow = document.createElementNS("http://www.w3.org/2000/svg", "path");
  shadow.setAttribute("d", d);
  shadow.setAttribute("class", "logic-noder__wire-shadow");
  const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
  path.setAttribute("d", d);
  path.setAttribute("class", "logic-noder__wire");
  path.dataset.kind = kind;
  if (id && state.selectedWire === id) path.dataset.selected = "";
  if (temp) path.dataset.temp = "";
  group.append(shadow, path);
  if (id) {
    const hit = document.createElementNS("http://www.w3.org/2000/svg", "path");
    hit.setAttribute("d", d);
    hit.setAttribute("class", "logic-noder__wire-hit");
    hit.dataset.wire = id;
    hit.addEventListener("pointerdown", (event) => {
      event.preventDefault();
      event.stopPropagation();
      if (state.selectedWire === id) {
        removeWire(id);
        return;
      }
      state.selectedWire = id;
      state.selectedNode = "";
      nodesHost.querySelectorAll(".logic-noder__node").forEach((card) => delete card.dataset.selected);
      paintWires();
    });
    group.append(hit);
  }
  return group;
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
