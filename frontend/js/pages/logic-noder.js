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
  statement: "Enunciado para análisis",
  conclusion: "Conclusión",
  analysis: "Análisis de enunciado",
};

function printKind(kind) {
  return kind === "conclusion" || kind === "analysis";
}

function shownTitle(node) {
  if (node.kind === "statement" || node.kind === "analysis") return KINDS[node.kind];
  return node.title || KINDS[node.kind] || node.kind;
}
const ZOOM_MIN = 0.25;
const ZOOM_MAX = 2.5;
const GRID = 24;
const STROKE_MIN = 0.05;
const STROKE_MAX = 1;
const INK_COLORS = paletteColors();

const root = document.querySelector("[data-logic-noder]");
const banner = root.querySelector("[data-banner]");
const side = root.querySelector("[data-side]");
const drawRail = root.querySelector("[data-draw-rail]");
const drawTools = root.querySelector("[data-draw-tools]");
const drawCollapse = root.querySelector("[data-draw-collapse]");
const expandHost = root.querySelector("[data-expand]");
const board = root.querySelector("[data-board]");
const world = root.querySelector("[data-world]");
const nodesHost = root.querySelector("[data-nodes]");
const framesHost = root.querySelector("[data-frames]");
const wiresSvg = root.querySelector("[data-wires]");
const imagePick = document.createElement("input");
imagePick.type = "file";
imagePick.accept = "image/png,image/jpeg,image/webp";
imagePick.hidden = true;
root.append(imagePick);
let imagePickNode = "";
const inputsHost = root.querySelector("[data-inputs]");
const sessionsHost = root.querySelector("[data-sessions]");
const statusEl = root.querySelector("[data-status]");
const scoreEl = root.querySelector("[data-score]");
const reasonEl = root.querySelector("[data-reason]");

const state = {
  session: null,
  sessions: [],
  selectedNode: "",
  selectedNodes: [],
  selectedWire: "",
  saveTimer: 0,
  saving: false,
  dirty: false,
  panX: 48,
  panY: 48,
  zoom: 1,
  pointers: new Map(),
  gesture: null,
  tool: "draw",
  color: "#0b0b0c",
  stroke: 0.17,
  expanded: "",
  undo: new Map(),
};
let colorModal = null;
let strokeModal = null;
let colorWheel = null;
let colorValue = null;
let inkH = 0;
let inkS = 0;
let inkV = 0;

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
  if (state.expanded) placeExpand();
});

drawCollapse.addEventListener("click", () => {
  const collapsed = drawRail.dataset.collapsed !== "true";
  drawRail.dataset.collapsed = collapsed ? "true" : "false";
  drawCollapse.setAttribute("aria-expanded", String(!collapsed));
  drawCollapse.setAttribute("aria-label", collapsed ? "Desplegar actividad" : "Plegar actividad");
  drawCollapse.querySelector(".material-symbols-outlined").textContent = collapsed ? "chevron_right" : "chevron_left";
  if (state.expanded) placeExpand();
});
buildColorModal();
buildStrokeModal();
paintDrawRail();

await loadHistory();
if (state.sessions[0]) await openSession(state.sessions[0].id);
else await newSession();
side.hidden = false;
drawRail.hidden = false;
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
    frames: state.session.frames || [],
    selected: state.selectedNodes.slice(),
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
    nodes: Array.isArray(doc.nodes) ? doc.nodes.map((node) => {
      if (node.kind === "statement") node.title = "Enunciado para análisis";
      if (node.kind === "analysis") node.title = "Análisis de enunciado";
      return node;
    }) : [],
    wires: Array.isArray(doc.wires) ? doc.wires : [],
    frames: Array.isArray(doc.frames) ? doc.frames : [],
    inputs: Array.isArray(doc.inputs) ? doc.inputs : [],
    generatedConclusion: doc.generatedConclusion || "",
    score: typeof doc.score === "number" ? doc.score : null,
    reasoning: doc.reasoning || "",
    createdAt: doc.createdAt,
    updatedAt: doc.updatedAt,
  };
  state.selectedNodes = Array.isArray(doc.selected) ? doc.selected.filter((id) => state.session.nodes.some((node) => node.id === id)) : [];
  state.selectedNode = state.selectedNodes[state.selectedNodes.length - 1] || "";
  state.selectedWire = "";
  state.gesture = null;
  state.expanded = "";
  state.undo = new Map();
  state.panX = 48;
  state.panY = 48;
  state.zoom = 1;
  hideExpand();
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
    writeMode: "ink",
    text: "",
    imageKey: "",
    readText: "",
  });
  selectOnly(state.session.nodes[state.session.nodes.length - 1].id);
  state.selectedWire = "";
  paintNodes();
  queueSave();
}

function syncNodeInk(node, source) {
  const canvas = nodesHost.querySelector(`[data-node="${CSS.escape(node.id)}"] .v2-item__ink`);
  if (canvas && canvas !== source) canvas.innerHTML = source.innerHTML;
  const expanded = expandHost.querySelector(".v2-item__ink");
  if (expanded && expanded !== source) expanded.innerHTML = source.innerHTML;
}

function collectInk() {
  if (!state.session) return;
  for (const node of state.session.nodes) {
    if (printKind(node.kind) || node.writeMode === "keys") continue;
    const expanded = state.expanded === node.id ? expandHost.querySelector(".v2-item__ink") : null;
    const svg = expanded || nodesHost.querySelector(`[data-node="${CSS.escape(node.id)}"] .v2-item__ink`);
    if (svg) node.svg = svgFromInk(svg, PAD);
  }
}

function activeInk() {
  if (state.expanded) return expandHost.querySelector(".v2-item__ink");
  if (!state.selectedNode) return null;
  const node = nodeById(state.selectedNode);
  if (!node || node.writeMode === "keys" || printKind(node.kind)) return null;
  return nodesHost.querySelector(`[data-node="${CSS.escape(state.selectedNode)}"] .v2-item__ink`);
}

function inkTargetId() {
  if (state.expanded) return state.expanded;
  const node = nodeById(state.selectedNode);
  if (!node || node.writeMode === "keys" || printKind(node.kind)) return "";
  return state.selectedNode;
}

function pushUndo(id, html) {
  if (!id) return;
  const stack = state.undo.get(id) || [];
  stack.push(html);
  if (stack.length > 40) stack.shift();
  state.undo.set(id, stack);
}

function undoLast() {
  const id = inkTargetId();
  const svg = activeInk();
  const stack = id ? state.undo.get(id) : null;
  if (!svg || !stack?.length) return;
  svg.innerHTML = stack.pop();
  const node = nodeById(id);
  if (node) {
    node.svg = svgFromInk(svg, PAD);
    syncNodeInk(node, svg);
  }
  paintDrawRail();
  queueSave();
}

function clearCurrentFragment() {
  const id = inkTargetId();
  const svg = activeInk();
  const node = nodeById(id);
  if (!svg || !node) return;
  pushUndo(id, svg.innerHTML);
  svg.replaceChildren();
  node.svg = svgFromInk(svg, PAD);
  syncNodeInk(node, svg);
  paintDrawRail();
  queueSave();
}

function nodeById(id) {
  return state.session?.nodes.find((node) => node.id === id);
}

function canWire(fromKind, toKind) {
  if (toKind === "premiseSet") return fromKind === "premise";
  if (toKind === "hermeneuticSet") return fromKind === "hermeneutic";
  if (toKind === "conclusion" || toKind === "analysis") return fromKind === "premiseSet" || fromKind === "hermeneuticSet" || fromKind === "statement";
  return false;
}

function inputAccepts(node, fromKind, socket) {
  if (!node) return false;
  if (printKind(node.kind)) {
    if (socket === "premiseSet") return fromKind === "premiseSet";
    if (socket === "hermeneuticSet") return fromKind === "hermeneuticSet";
    if (socket === "statement") return fromKind === "statement";
    return fromKind === "premiseSet" || fromKind === "hermeneuticSet" || fromKind === "statement";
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
  if (printKind(to.kind)) {
    state.session.wires = state.session.wires.filter((wire) => wire.to !== to.id || nodeById(wire.from)?.kind !== from.kind);
  }
  state.session.wires.push({ id: uid(), from: from.id, to: to.id });
  state.selectedWire = "";
  setStatus("");
  paintNodes();
  queueSave();
  if (to.kind === "premiseSet" || to.kind === "hermeneuticSet") void readIntoSet(to, from);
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
  paintFrames();
  if (state.expanded) showExpand(state.expanded);
  paintDrawRail();
  requestAnimationFrame(() => {
    paintFrames();
    paintWires();
  });
}

function bindNodeInk(svg, node) {
  svg.addEventListener("pointerdown", () => {
    if (state.tool === "pan") return;
    pushUndo(node.id, svg.innerHTML);
  }, true);
  bindInk(svg, PAD, {
    tool: () => state.tool,
    color: () => state.color,
    stroke: () => state.stroke,
    dash: () => false,
    brush: () => "grafito",
    draw: () => {
      node.svg = svgFromInk(svg, PAD);
      syncNodeInk(node, svg);
      paintDrawRail();
      queueSave();
    },
  });
}

function siteRailRight() {
  const rail = document.querySelector("[data-site-rail], .site-rail");
  return rail ? rail.getBoundingClientRect().right : 0;
}

function placeExpand() {
  const siteRight = siteRailRight();
  drawRail.style.position = "fixed";
  drawRail.style.top = "0";
  drawRail.style.bottom = "0";
  drawRail.style.left = `${siteRight}px`;
  drawRail.style.zIndex = "15";
  const railBox = drawRail.getBoundingClientRect();
  expandHost.style.left = `${Math.max(siteRight, railBox.right)}px`;
  expandHost.style.top = "0";
  expandHost.style.right = "0";
  expandHost.style.bottom = "0";
}

function clearExpandPlace() {
  drawRail.style.position = "";
  drawRail.style.top = "";
  drawRail.style.bottom = "";
  drawRail.style.left = "";
  drawRail.style.zIndex = "";
  expandHost.style.left = "";
}

function hideExpand() {
  state.expanded = "";
  expandHost.hidden = true;
  expandHost.replaceChildren();
  clearExpandPlace();
}

function expandNode(id) {
  collectInk();
  selectNode(id);
  state.expanded = id;
  showExpand(id);
  paintDrawRail();
}

function showExpand(id) {
  const node = nodeById(id);
  if (!node || printKind(node.kind) || node.writeMode === "keys") {
    hideExpand();
    return;
  }
  expandHost.hidden = false;
  placeExpand();
  expandHost.replaceChildren();
  const head = document.createElement("div");
  head.className = "logic-noder__expand-head";
  const title = document.createElement("p");
  title.className = "logic-noder__expand-title";
  title.textContent = shownTitle(node);
  const fold = document.createElement("button");
  fold.type = "button";
  fold.className = "logic-noder__icon";
  fold.title = "Plegar";
  fold.setAttribute("aria-label", "Plegar");
  fold.innerHTML = '<span class="material-symbols-outlined" aria-hidden="true">close_fullscreen</span>';
  fold.addEventListener("click", () => {
    collectInk();
    hideExpand();
    paintNodes();
  });
  head.append(title, fold);
  const wrap = document.createElement("div");
  wrap.className = "logic-noder__expand-pad";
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
  wrap.append(pad);
  expandHost.append(head, wrap);
  bindNodeInk(svg, node);
}

function buildNode(node) {
  const card = document.createElement("article");
  card.className = "logic-noder__node";
  card.dataset.node = node.id;
  card.dataset.kind = node.kind;
  if (state.selectedNodes.includes(node.id)) card.dataset.selected = "";
  card.style.left = `${node.x}px`;
  card.style.top = `${node.y}px`;
  card.addEventListener("pointerdown", (event) => {
    if (event.target.closest("[data-socket], button, .logic-noder__pad, textarea, input")) return;
    const near = socketAt(event.clientX, event.clientY, 16);
    if (near && near.nodeId === node.id) {
      event.preventDefault();
      event.stopPropagation();
      startLink(event, node, near.kind, near.socket);
      return;
    }
    selectNode(node.id, event.shiftKey);
  });

  const head = document.createElement("header");
  head.className = "logic-noder__node-head";
  const title = document.createElement("p");
  title.className = "logic-noder__node-title";
  title.textContent = shownTitle(node);
  const drop = document.createElement("button");
  drop.type = "button";
  drop.className = "logic-noder__icon";
  drop.title = "Quitar nodo";
  drop.setAttribute("aria-label", "Quitar nodo");
  drop.innerHTML = '<span class="material-symbols-outlined" aria-hidden="true">delete</span>';
  drop.addEventListener("click", (event) => {
    event.stopPropagation();
    removeNodes([node.id]);
  });
  const tools = document.createElement("div");
  tools.className = "logic-noder__node-tools";
  if (node.kind === "premise") {
    const photo = document.createElement("button");
    photo.type = "button";
    photo.className = "logic-noder__icon";
    photo.title = "Añadir imagen";
    photo.setAttribute("aria-label", "Añadir imagen");
    photo.innerHTML = '<span class="material-symbols-outlined" aria-hidden="true">image</span>';
    photo.addEventListener("click", (event) => {
      event.stopPropagation();
      imagePickNode = node.id;
      imagePick.click();
    });
    const keys = document.createElement("button");
    keys.type = "button";
    keys.className = "logic-noder__icon";
    const keyboard = node.writeMode === "keys";
    keys.title = keyboard ? "Escribir a mano" : "Escribir con el teclado";
    keys.setAttribute("aria-label", keys.title);
    keys.innerHTML = `<span class="material-symbols-outlined" aria-hidden="true">${keyboard ? "draw" : "keyboard"}</span>`;
    keys.addEventListener("click", (event) => {
      event.stopPropagation();
      collectInk();
      node.writeMode = keyboard ? "ink" : "keys";
      if (state.expanded === node.id) hideExpand();
      paintNodes();
      queueSave();
      void refreshSetsFor(node.id);
    });
    tools.append(photo, keys);
  }
  if (!printKind(node.kind) && node.writeMode !== "keys") {
    const grow = document.createElement("button");
    grow.type = "button";
    grow.className = "logic-noder__icon";
    grow.title = "Expandir";
    grow.setAttribute("aria-label", "Expandir");
    grow.innerHTML = '<span class="material-symbols-outlined" aria-hidden="true">open_in_full</span>';
    grow.addEventListener("click", (event) => {
      event.stopPropagation();
      expandNode(node.id);
    });
    tools.append(grow);
  }
  tools.append(drop);
  head.append(title, tools);
  bindHeaderDrag(head, node, card);

  const body = document.createElement("div");
  body.className = "logic-noder__node-body";

  if (printKind(node.kind)) {
    body.append(socketEl(node, "in", "hermeneuticSet", "Hermeneutic set"));
    body.append(socketEl(node, "in", "premiseSet", "Conjunto de premisas"));
    body.append(socketEl(node, "in", "statement", "Enunciado para análisis"));
  } else if (node.kind === "premiseSet" || node.kind === "hermeneuticSet") {
    body.append(socketEl(node, "in", "in", "Entrada"));
  }
  if (!printKind(node.kind)) {
    body.append(socketEl(node, "out", "out", "Salida"));
  }

  if (node.kind === "conclusion") {
    const print = document.createElement("div");
    print.className = "logic-noder__print";
    print.dataset.print = "";
    renderMarkup(print, state.session.generatedConclusion || "");
    body.append(print);
  } else if (node.kind === "analysis") {
    const print = document.createElement("div");
    print.className = "logic-noder__print";
    print.dataset.analysis = "";
    paintAnalysis(print);
    body.append(print);
  } else if (node.kind === "premise" && node.writeMode === "keys") {
    const field = document.createElement("textarea");
    field.className = "logic-noder__keys";
    field.value = node.text || "";
    field.rows = 5;
    field.setAttribute("aria-label", "Texto de la premisa");
    field.addEventListener("pointerdown", (event) => {
      event.stopPropagation();
      selectNode(node.id, event.shiftKey);
    });
    field.addEventListener("input", () => {
      node.text = field.value;
      node.readText = field.value;
      queueSave();
      paintSetLists();
    });
    field.addEventListener("change", () => void refreshSetsFor(node.id));
    body.append(field);
  } else {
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
      selectNode(node.id, event.shiftKey);
      event.stopPropagation();
    });
    bindNodeInk(svg, node);
    body.append(pad);
  }

  if (node.kind === "premise" && node.imageKey) {
    const shot = document.createElement("img");
    shot.className = "logic-noder__shot";
    shot.alt = "Imagen de la premisa";
    shot.src = `/api/logic-noder/sessions/${encodeURIComponent(state.session.id)}/nodes/${encodeURIComponent(node.id)}/image?k=${encodeURIComponent(node.imageKey)}`;
    body.append(shot);
  }

  if (node.kind === "premiseSet" || node.kind === "hermeneuticSet") {
    body.append(setList(node));
  }

  if (node.kind === "conclusion") {
    const actions = document.createElement("div");
    actions.className = "logic-noder__actions";
    const genBtn = document.createElement("button");
    genBtn.type = "button";
    genBtn.className = "button";
    genBtn.textContent = "Generar conclusión";
    genBtn.addEventListener("click", () => void runConclude());
    actions.append(genBtn);
    body.append(actions);
  }
  if (node.kind === "analysis") {
    const actions = document.createElement("div");
    actions.className = "logic-noder__actions";
    const scoreBtn = document.createElement("button");
    scoreBtn.type = "button";
    scoreBtn.className = "button";
    scoreBtn.textContent = "Analizar";
    scoreBtn.addEventListener("click", () => void runAnalyze());
    actions.append(scoreBtn);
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
  button.dataset.kind = printKind(node.kind) && kind === "in" ? socket : node.kind;
  button.title = label;
  button.setAttribute("aria-label", label);
  button.addEventListener("pointerdown", (event) => {
    event.preventDefault();
    event.stopPropagation();
    startLink(event, node, kind, socket);
  });
  return button;
}

function selectOnly(id) {
  state.selectedNodes = id ? [id] : [];
  state.selectedNode = id || "";
  state.selectedWire = "";
  paintSelection();
}

function selectNode(id, additive) {
  if (additive) {
    if (state.selectedNodes.includes(id)) {
      state.selectedNodes = state.selectedNodes.filter((row) => row !== id);
    } else {
      state.selectedNodes = state.selectedNodes.concat(id);
    }
  } else if (!state.selectedNodes.includes(id)) {
    state.selectedNodes = [id];
  }
  state.selectedNode = state.selectedNodes.includes(id) ? id : (state.selectedNodes[state.selectedNodes.length - 1] || "");
  state.selectedWire = "";
  paintSelection();
  queueSave();
}

function paintSelection() {
  nodesHost.querySelectorAll(".logic-noder__node").forEach((card) => {
    if (state.selectedNodes.includes(card.dataset.node)) card.dataset.selected = "";
    else delete card.dataset.selected;
  });
  paintDrawRail();
  paintWires();
}

function bindHeaderDrag(handle, node, card) {
  handle.addEventListener("pointerdown", (event) => {
    if (event.target.closest("button")) return;
    event.preventDefault();
    event.stopPropagation();
    selectNode(node.id, event.shiftKey);
    const moving = state.selectedNodes.includes(node.id) ? state.selectedNodes.slice() : [node.id];
    const origins = moving.map((id) => {
      const row = nodeById(id);
      return { id, x: row.x, y: row.y };
    });
    card.style.zIndex = "7";
    handle.setPointerCapture(event.pointerId);
    const worldPt = clientToWorld(event.clientX, event.clientY);
    const grabX = worldPt.x - node.x;
    const grabY = worldPt.y - node.y;
    const move = (ev) => {
      const next = clientToWorld(ev.clientX, ev.clientY);
      const start = origins.find((item) => item.id === node.id);
      const dx = next.x - grabX - start.x;
      const dy = next.y - grabY - start.y;
      for (const origin of origins) {
        const row = nodeById(origin.id);
        const host = nodesHost.querySelector(`[data-node="${CSS.escape(origin.id)}"]`);
        if (!row || !host) continue;
        row.x = origin.x + dx;
        row.y = origin.y + dy;
        host.style.left = `${row.x}px`;
        host.style.top = `${row.y}px`;
      }
      paintFrames();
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
    if (!printKind(node.kind)) return true;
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
  if (event.target.closest(".logic-noder__node, .logic-noder__frame, [data-socket], .logic-noder__wire-hit, [data-expand]")) return;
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
  state.selectedNodes = [];
  state.selectedNode = "";
  state.selectedWire = "";
  nodesHost.querySelectorAll(".logic-noder__node").forEach((card) => delete card.dataset.selected);
  paintWires();
  queueSave();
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
    if (state.expanded) {
      collectInk();
      hideExpand();
      paintNodes();
      return;
    }
    state.gesture = null;
    paintWires();
    return;
  }
  if (event.key === "Delete" || event.key === "Backspace") {
    if (state.selectedWire) {
      event.preventDefault();
      removeWire(state.selectedWire);
      return;
    }
    if (state.selectedNodes.length) {
      event.preventDefault();
      removeNodes(state.selectedNodes.slice());
    }
    return;
  }
  if ((event.key === "g" || event.key === "G") && !event.ctrlKey && !event.metaKey && !event.altKey) {
    event.preventDefault();
    groupSelection();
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
    const slot = printKind(toNode.kind) ? fromNode.kind : "in";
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
      state.selectedNodes = [];
      state.selectedNode = "";
      nodesHost.querySelectorAll(".logic-noder__node").forEach((card) => delete card.dataset.selected);
      paintWires();
    });
    group.append(hit);
  }
  return group;
}

function graphPayload(kind) {
  collectInk();
  const host = state.session.nodes.find((node) => node.kind === kind);
  if (!host) return null;
  const premiseWire = state.session.wires.find((wire) => wire.to === host.id && nodeById(wire.from)?.kind === "premiseSet");
  const hermeneuticWire = state.session.wires.find((wire) => wire.to === host.id && nodeById(wire.from)?.kind === "hermeneuticSet");
  const statementWire = state.session.wires.find((wire) => wire.to === host.id && nodeById(wire.from)?.kind === "statement");
  if (!premiseWire || !hermeneuticWire || !statementWire) return null;
  const premises = state.session.wires.filter((wire) => wire.to === premiseWire.from).map((wire) => nodeById(wire.from)).filter(Boolean);
  const hermeneutics = state.session.wires.filter((wire) => wire.to === hermeneuticWire.from).map((wire) => nodeById(wire.from)).filter(Boolean);
  if (!premises.length || !hermeneutics.length) return null;
  return { host, premises, hermeneutics, premiseSet: nodeById(premiseWire.from), hermeneuticSet: nodeById(hermeneuticWire.from), statement: nodeById(statementWire.from) };
}

function noteLabel(node, title) {
  const bits = [title];
  if (node.writeMode === "keys" && node.text) bits.push(`Teclado: ${node.text}`);
  if (node.readText) bits.push(`Lectura: ${node.readText}`);
  if (node.imageKey) bits.push("Tiene una imagen adjunta.");
  return bits.join(". ");
}

async function imagesFor(graph) {
  const body = new FormData();
  const rows = [];
  graph.premises.forEach((node, index) => rows.push({ node, label: noteLabel(node, `Premisa ${index + 1}`) }));
  if (graph.premiseSet) rows.push({ node: graph.premiseSet, label: noteLabel(graph.premiseSet, "Conjunto de premisas") });
  graph.hermeneutics.forEach((node, index) => rows.push({ node, label: noteLabel(node, `Condición hermenéutica ${index + 1}`) }));
  if (graph.hermeneuticSet) rows.push({ node: graph.hermeneuticSet, label: noteLabel(graph.hermeneuticSet, "Hermeneutic set") });
  if (graph.statement) rows.push({ node: graph.statement, label: noteLabel(graph.statement, "Enunciado para análisis") });
  for (const row of rows) {
    body.append("label", row.label);
    if (row.node.writeMode === "keys") continue;
    const svg = row.node.svg || `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${PAD.w} ${PAD.h}"></svg>`;
    const blob = await cropSVG(svg, PAD);
    if (!blob) throw new Error("No se pudo leer un recuadro.");
    body.append("image", blob, "nodo.png");
    if (row.node.imageKey) {
      const shot = await fetch(`/api/logic-noder/sessions/${encodeURIComponent(state.session.id)}/nodes/${encodeURIComponent(row.node.id)}/image`, { credentials: "include" });
      if (shot.ok) body.append("image", await shot.blob(), "nota.webp");
    }
  }
  return body;
}

async function runConclude() {
  const graph = graphPayload("conclusion");
  if (!graph) {
    apiFail("Conecta las premisas a un conjunto, las condiciones a un hermeneutic set, el enunciado para análisis y esos tres nodos a la conclusión.");
    return;
  }
  setStatus("Generando la conclusión…");
  await saveSession();
  try {
    const body = await imagesFor(graph);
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
  const graph = graphPayload("analysis");
  if (!graph) {
    apiFail("Conecta las premisas a un conjunto, las condiciones a un hermeneutic set, el enunciado para análisis y esos tres nodos al análisis de enunciado.");
    return;
  }
  setStatus("Analizando el argumento…");
  await saveSession();
  try {
    const body = await imagesFor(graph);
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
    paintNodes();
    await loadHistory();
    setStatus("Análisis listo.");
  } catch (err) {
    setStatus("");
    apiFail(err.message || "No se pudo analizar el argumento.");
  }
}

function removeNodes(ids) {
  if (!state.session || !ids.length) return;
  collectInk();
  const drop = new Set(ids);
  state.session.nodes = state.session.nodes.filter((row) => !drop.has(row.id));
  state.session.wires = state.session.wires.filter((wire) => !drop.has(wire.from) && !drop.has(wire.to));
  state.session.frames = (state.session.frames || []).map((frame) => ({
    ...frame,
    nodes: frame.nodes.filter((id) => !drop.has(id)),
  })).filter((frame) => frame.nodes.length);
  state.selectedNodes = state.selectedNodes.filter((id) => !drop.has(id));
  state.selectedNode = state.selectedNodes[state.selectedNodes.length - 1] || "";
  if (drop.has(state.expanded)) hideExpand();
  paintNodes();
  queueSave();
}

function groupSelection() {
  if (!state.session || state.selectedNodes.length < 1) return;
  const nodes = state.selectedNodes.filter((id) => nodeById(id));
  if (!nodes.length) return;
  state.session.frames = state.session.frames || [];
  state.session.frames.push({ id: uid(), name: "Marco", nodes });
  paintFrames();
  queueSave();
}

function frameBox(frame) {
  let left = Infinity;
  let top = Infinity;
  let right = -Infinity;
  let bottom = -Infinity;
  for (const id of frame.nodes) {
    const card = nodesHost.querySelector(`[data-node="${CSS.escape(id)}"]`);
    const node = nodeById(id);
    if (!card || !node) continue;
    left = Math.min(left, node.x);
    top = Math.min(top, node.y);
    right = Math.max(right, node.x + card.offsetWidth);
    bottom = Math.max(bottom, node.y + card.offsetHeight);
  }
  if (!Number.isFinite(left)) return null;
  return { left: left - 28, top: top - 46, width: right - left + 56, height: bottom - top + 74 };
}

function paintFrames() {
  if (!framesHost) return;
  framesHost.replaceChildren();
  for (const frame of state.session?.frames || []) {
    const box = frameBox(frame);
    if (!box) continue;
    const el = document.createElement("section");
    el.className = "logic-noder__frame";
    el.dataset.frame = frame.id;
    el.style.left = `${box.left}px`;
    el.style.top = `${box.top}px`;
    el.style.width = `${box.width}px`;
    el.style.height = `${box.height}px`;
    const name = document.createElement("input");
    name.className = "logic-noder__frame-name";
    name.value = frame.name || "Marco";
    name.setAttribute("aria-label", "Nombre del marco");
    name.addEventListener("pointerdown", (event) => event.stopPropagation());
    name.addEventListener("input", () => {
      frame.name = name.value;
      queueSave();
    });
    el.append(name);
    bindFrameDrag(el, frame);
    framesHost.append(el);
  }
}

function bindFrameDrag(handle, frame) {
  handle.addEventListener("pointerdown", (event) => {
    if (event.target.closest("input")) return;
    event.preventDefault();
    event.stopPropagation();
    const members = frame.nodes.map((id) => nodeById(id)).filter(Boolean);
    const origins = members.map((node) => ({ id: node.id, x: node.x, y: node.y }));
    handle.setPointerCapture(event.pointerId);
    const start = clientToWorld(event.clientX, event.clientY);
    const move = (ev) => {
      const next = clientToWorld(ev.clientX, ev.clientY);
      const dx = next.x - start.x;
      const dy = next.y - start.y;
      for (const origin of origins) {
        const row = nodeById(origin.id);
        const host = nodesHost.querySelector(`[data-node="${CSS.escape(origin.id)}"]`);
        if (!row || !host) continue;
        row.x = origin.x + dx;
        row.y = origin.y + dy;
        host.style.left = `${row.x}px`;
        host.style.top = `${row.y}px`;
      }
      paintFrames();
      paintWires();
    };
    const up = () => {
      handle.removeEventListener("pointermove", move);
      handle.removeEventListener("pointerup", up);
      handle.removeEventListener("pointercancel", up);
      queueSave();
    };
    handle.addEventListener("pointermove", move);
    handle.addEventListener("pointerup", up);
    handle.addEventListener("pointercancel", up);
  });
}

function setList(node) {
  const order = document.createElement("ul");
  order.className = "logic-noder__order";
  order.dataset.setList = node.id;
  const wires = state.session.wires.filter((wire) => wire.to === node.id);
  wires.forEach((wire, index) => {
    const from = nodeById(wire.from);
    const item = document.createElement("li");
    const fallback = node.kind === "hermeneuticSet" ? `Condición ${index + 1}` : `Premisa ${index + 1}`;
    item.textContent = (from?.readText || from?.text || "").trim() || fallback;
    order.append(item);
  });
  return order;
}

function paintSetLists() {
  for (const node of state.session?.nodes || []) {
    if (node.kind !== "premiseSet" && node.kind !== "hermeneuticSet") continue;
    const current = nodesHost.querySelector(`[data-set-list="${CSS.escape(node.id)}"]`);
    if (current) current.replaceWith(setList(node));
  }
}

async function noteImages(node) {
  const images = [];
  if (node.writeMode !== "keys") {
    const svg = node.svg || `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${PAD.w} ${PAD.h}"></svg>`;
    const blob = await cropSVG(svg, PAD);
    if (blob) images.push(blob);
  }
  if (node.imageKey) {
    const shot = await fetch(`/api/logic-noder/sessions/${encodeURIComponent(state.session.id)}/nodes/${encodeURIComponent(node.id)}/image`, { credentials: "include" });
    if (shot.ok) images.push(await shot.blob());
  }
  return images;
}

async function readNote(node) {
  if (node.writeMode === "keys" && (node.text || "").trim()) {
    node.readText = node.text.trim();
    return node.readText;
  }
  const body = new FormData();
  if ((node.text || "").trim()) body.append("text", node.text.trim());
  const images = await noteImages(node);
  images.forEach((blob, index) => body.append("image", blob, `nota-${index}.png`));
  if (![...body.keys()].length) {
    node.readText = "";
    return "";
  }
  const res = await apiSend(`/logic-noder/sessions/${encodeURIComponent(state.session.id)}/read`, {
    method: "POST",
    body,
    timeoutMs: 120000,
  });
  if (res.status !== 200) {
    node.readText = (node.text || "").trim();
    return node.readText;
  }
  node.readText = res.data.text || "";
  return node.readText;
}

async function readIntoSet(setNode, note) {
  setStatus("Leyendo la nota…");
  await readNote(note);
  paintSetLists();
  queueSave();
  setStatus("");
}

async function refreshSetsFor(noteId) {
  const sets = (state.session?.wires || []).filter((wire) => wire.from === noteId).map((wire) => nodeById(wire.to)).filter((node) => node && (node.kind === "premiseSet" || node.kind === "hermeneuticSet"));
  for (const setNode of sets) {
    const note = nodeById(noteId);
    if (note) await readIntoSet(setNode, note);
  }
}

function paintAnalysis(host) {
  host.replaceChildren();
  if (typeof state.session?.score !== "number" && !state.session?.reasoning) {
    const empty = document.createElement("p");
    empty.textContent = "El análisis aparece aquí.";
    host.append(empty);
    return;
  }
  if (typeof state.session.score === "number") {
    const head = document.createElement("p");
    head.className = "logic-noder__print-head";
    head.textContent = `Puntaje: ${state.session.score}`;
    host.append(head);
  }
  if (state.session.reasoning) {
    const body = document.createElement("div");
    renderMarkup(body, state.session.reasoning, "");
    host.append(body);
  }
}

function renderMarkup(host, source, emptyText) {
  host.replaceChildren();
  const text = String(source || "").trim();
  if (!text) {
    if (emptyText === "") return;
    const empty = document.createElement("p");
    empty.textContent = emptyText || "La conclusión aparece aquí.";
    host.append(empty);
    return;
  }
  const lines = text.split(/\n/);
  let list = null;
  for (const raw of lines) {
    const line = raw.trimEnd();
    const bullet = line.match(/^\s*[-*]\s+(.*)$/);
    if (bullet) {
      if (!list) {
        list = document.createElement("ul");
        host.append(list);
      }
      const item = document.createElement("li");
      fillInline(item, bullet[1]);
      list.append(item);
      continue;
    }
    list = null;
    if (!line.trim()) continue;
    const heading = line.match(/^#{1,3}\s+(.*)$/);
    const block = document.createElement(heading ? "p" : "p");
    if (heading) block.className = "logic-noder__print-head";
    fillInline(block, heading ? heading[1] : line);
    host.append(block);
  }
}

function fillInline(host, text) {
  const parts = String(text).split(/(\*\*[^*]+\*\*|\*[^*]+\*)/g);
  for (const part of parts) {
    if (part.startsWith("**") && part.endsWith("**")) {
      const strong = document.createElement("strong");
      strong.textContent = part.slice(2, -2);
      host.append(strong);
    } else if (part.startsWith("*") && part.endsWith("*") && part.length > 2) {
      const em = document.createElement("em");
      em.textContent = part.slice(1, -1);
      host.append(em);
    } else if (part) {
      host.append(document.createTextNode(part));
    }
  }
}

imagePick.addEventListener("change", () => void uploadPremiseImage());

async function uploadPremiseImage() {
  const file = imagePick.files && imagePick.files[0];
  const node = nodeById(imagePickNode);
  imagePick.value = "";
  imagePickNode = "";
  if (!file || !node || !state.session) return;
  const body = new FormData();
  body.append("image", file, file.name);
  setStatus("Guardando la imagen…");
  const res = await apiSend(`/logic-noder/sessions/${encodeURIComponent(state.session.id)}/nodes/${encodeURIComponent(node.id)}/image`, {
    method: "POST",
    body,
  });
  if (res.status !== 200) {
    setStatus("");
    apiFail(res.data?.message || "No se pudo guardar la imagen.");
    return;
  }
  node.imageKey = res.data.imageKey || "";
  paintNodes();
  queueSave();
  setStatus("");
  void refreshSetsFor(node.id);
}

function railButton(title, onClick, opts = {}) {
  const button = document.createElement("button");
  button.type = "button";
  button.title = title;
  button.setAttribute("aria-label", opts.label || title);
  if (opts.icon) {
    const icon = document.createElement("span");
    icon.className = "material-symbols-outlined";
    icon.setAttribute("aria-hidden", "true");
    icon.textContent = opts.icon;
    button.append(icon);
  }
  if (opts.pressed !== undefined) button.setAttribute("aria-pressed", String(opts.pressed));
  if (opts.ink) button.dataset.ink = opts.ink;
  if (opts.className) button.classList.add(opts.className);
  button.disabled = Boolean(opts.disabled);
  button.addEventListener("click", onClick);
  return button;
}

function setTool(tool) {
  state.tool = tool;
  paintDrawRail();
}

function paintDrawRail() {
  if (!drawTools) return;
  const canWrite = Boolean(inkTargetId());
  const wrap = document.createElement("span");
  wrap.className = "site-rail__pencil-wrap";
  const pencil = railButton("Lápiz", (event) => {
    event.preventDefault();
    event.stopPropagation();
    setTool("draw");
  }, {
    icon: "draw",
    className: "site-rail__pencil",
    pressed: state.tool === "draw",
  });
  pencil.addEventListener("pointerdown", (event) => {
    event.stopPropagation();
    setTool("draw");
  });
  const toErase = state.tool !== "erase";
  let nubArmed = false;
  const nub = railButton(toErase ? "Borrador" : "Lápiz", (event) => {
    event.preventDefault();
    event.stopPropagation();
    if (nubArmed) {
      nubArmed = false;
      return;
    }
    setTool(state.tool === "erase" ? "draw" : "erase");
  }, {
    icon: toErase ? "ink_eraser" : "draw",
    className: "site-rail__pencil-nub",
    ink: toErase ? "erase" : "",
    pressed: state.tool === "erase",
  });
  nub.addEventListener("pointerdown", (event) => {
    event.stopPropagation();
    nubArmed = true;
    setTool(state.tool === "erase" ? "draw" : "erase");
  });
  wrap.append(pencil, nub);
  const color = railButton("Color del lápiz", openColorModal, {});
  const swatch = document.createElement("span");
  swatch.className = "homework-task__swatch";
  swatch.style.background = state.color;
  color.replaceChildren(swatch);
  const undoStack = inkTargetId() ? state.undo.get(inkTargetId()) : null;
  drawTools.replaceChildren(
    railButton("Mover", () => setTool(state.tool === "pan" ? "draw" : "pan"), { icon: "pan_tool", pressed: state.tool === "pan" }),
    wrap,
    color,
    railButton("Goma", () => setTool("erase"), { icon: "ink_eraser", ink: "erase", pressed: state.tool === "erase" }),
    railButton(`Grosor ${state.stroke} mm`, openStrokeModal, { icon: "line_weight" }),
    railButton("Deshacer", undoLast, { icon: "undo", disabled: !undoStack?.length }),
    railButton("Borrar este fragmento", clearCurrentFragment, { icon: "delete", disabled: !canWrite }),
  );
}

function buildColorModal() {
  colorModal = document.createElement("div");
  colorModal.className = "homework-task__modal";
  colorModal.hidden = true;
  const dialog = document.createElement("div");
  dialog.className = "homework-task__dialog";
  dialog.setAttribute("role", "dialog");
  dialog.setAttribute("aria-modal", "true");
  dialog.setAttribute("aria-labelledby", "logic-color-title");
  const head = document.createElement("div");
  head.className = "homework-task__dialog-head";
  const title = document.createElement("p");
  title.className = "homework-task__dialog-title";
  title.id = "logic-color-title";
  title.textContent = "Color";
  const close = document.createElement("button");
  close.type = "button";
  close.title = "Cerrar";
  close.setAttribute("aria-label", "Cerrar");
  close.innerHTML = '<span class="material-symbols-outlined" aria-hidden="true">close</span>';
  close.addEventListener("click", () => { colorModal.hidden = true; });
  head.append(title, close);
  const palette = document.createElement("div");
  palette.className = "homework-task__colors";
  for (const color of INK_COLORS) {
    const swatch = document.createElement("button");
    swatch.type = "button";
    swatch.title = color;
    swatch.setAttribute("aria-label", color);
    swatch.dataset.inkColor = color;
    swatch.style.background = color;
    swatch.addEventListener("click", () => pickSwatch(color));
    palette.append(swatch);
  }
  const picker = document.createElement("div");
  picker.className = "homework-task__picker";
  colorWheel = document.createElement("canvas");
  colorWheel.className = "homework-task__wheel";
  colorWheel.width = 256;
  colorWheel.height = 256;
  colorWheel.setAttribute("aria-label", "Círculo de color");
  colorWheel.tabIndex = 0;
  colorValue = document.createElement("canvas");
  colorValue.className = "homework-task__value";
  colorValue.width = 32;
  colorValue.height = 256;
  colorValue.setAttribute("aria-label", "Intensidad");
  colorValue.tabIndex = 0;
  bindPicker(colorWheel, readWheel);
  bindPicker(colorValue, readValue);
  picker.append(colorWheel, colorValue);
  dialog.append(head, palette, picker);
  colorModal.append(dialog);
  colorModal.addEventListener("click", (event) => {
    if (event.target === colorModal) colorModal.hidden = true;
  });
  document.body.append(colorModal);
}

function buildStrokeModal() {
  strokeModal = document.createElement("div");
  strokeModal.className = "homework-task__modal";
  strokeModal.hidden = true;
  const dialog = document.createElement("div");
  dialog.className = "homework-task__dialog";
  dialog.setAttribute("role", "dialog");
  dialog.setAttribute("aria-modal", "true");
  dialog.setAttribute("aria-labelledby", "logic-stroke-title");
  const head = document.createElement("div");
  head.className = "homework-task__dialog-head";
  const title = document.createElement("p");
  title.className = "homework-task__dialog-title";
  title.id = "logic-stroke-title";
  title.textContent = "Grosor";
  const close = document.createElement("button");
  close.type = "button";
  close.title = "Cerrar";
  close.setAttribute("aria-label", "Cerrar");
  close.innerHTML = '<span class="material-symbols-outlined" aria-hidden="true">close</span>';
  close.addEventListener("click", () => { strokeModal.hidden = true; });
  head.append(title, close);
  const widths = document.createElement("div");
  widths.className = "homework-task__widths";
  widths.setAttribute("role", "group");
  widths.setAttribute("aria-label", "Grosor del trazo");
  widths.dataset.strokeWidths = "";
  dialog.append(head, widths);
  strokeModal.append(dialog);
  strokeModal.addEventListener("click", (event) => {
    if (event.target === strokeModal) strokeModal.hidden = true;
  });
  document.body.append(strokeModal);
}

function openColorModal() {
  if (!colorModal) return;
  if (strokeModal) strokeModal.hidden = true;
  const hsv = hexToHsv(state.color);
  inkH = hsv.h;
  inkS = hsv.s;
  inkV = hsv.v;
  paintColorUi();
  colorModal.hidden = false;
}

function openStrokeModal() {
  if (!strokeModal) return;
  if (colorModal) colorModal.hidden = true;
  paintStrokeWidths(strokeModal.querySelector("[data-stroke-widths]"));
  strokeModal.hidden = false;
  strokeModal.querySelector("input")?.focus();
}

function paintStrokeWidths(host) {
  if (!host) return;
  const label = document.createElement("span");
  const input = document.createElement("input");
  input.type = "range";
  input.min = String(STROKE_MIN);
  input.max = String(STROKE_MAX);
  input.step = "0.01";
  input.value = String(strokeWidth());
  input.setAttribute("aria-label", "Grosor del trazo");
  const show = (mm) => {
    label.textContent = `${strokeMmText(mm)} mm`;
    input.value = String(mm);
    input.title = `Grosor ${strokeMmText(mm)} mm`;
  };
  input.addEventListener("input", () => {
    state.stroke = Math.round(Number(input.value) * 100) / 100;
    show(state.stroke);
    paintDrawRail();
  });
  host.replaceChildren(label, input);
  show(strokeWidth());
}

function strokeMmText(mm) {
  return mm.toFixed(2).replace(/0+$/, "").replace(/\.$/, "").replace(".", ",");
}

function strokeWidth() {
  const mm = Number(state.stroke);
  if (mm >= STROKE_MIN && mm <= STROKE_MAX) return Math.round(mm * 100) / 100;
  return 0.17;
}

function paintWheel(canvas) {
  if (!canvas) return;
  const size = canvas.width;
  const ctx = canvas.getContext("2d");
  const cx = (size - 1) / 2;
  const img = ctx.createImageData(size, size);
  for (let y = 0; y < size; y++) {
    for (let x = 0; x < size; x++) {
      const dx = x - cx;
      const dy = y - cx;
      const dist = Math.hypot(dx, dy) / cx;
      const i = (y * size + x) * 4;
      if (dist > 1) continue;
      let hue = (Math.atan2(dy, dx) * 180) / Math.PI;
      if (hue < 0) hue += 360;
      const [r, g, b] = hsvToRgb(hue, dist, inkV);
      img.data[i] = r;
      img.data[i + 1] = g;
      img.data[i + 2] = b;
      img.data[i + 3] = 255;
    }
  }
  ctx.clearRect(0, 0, size, size);
  ctx.putImageData(img, 0, 0);
  const ang = (inkH * Math.PI) / 180;
  ctx.beginPath();
  ctx.arc(cx + Math.cos(ang) * inkS * cx, cx + Math.sin(ang) * inkS * cx, size * 0.035, 0, Math.PI * 2);
  ctx.strokeStyle = inkV > 0.55 ? "#111111" : "#ffffff";
  ctx.lineWidth = Math.max(2, size * 0.012);
  ctx.stroke();
}

function paintValueBar(canvas) {
  if (!canvas) return;
  const w = canvas.width;
  const h = canvas.height;
  const ctx = canvas.getContext("2d");
  const img = ctx.createImageData(w, h);
  for (let y = 0; y < h; y++) {
    const [r, g, b] = hsvToRgb(inkH, inkS, 1 - y / (h - 1));
    for (let x = 0; x < w; x++) {
      const i = (y * w + x) * 4;
      img.data[i] = r;
      img.data[i + 1] = g;
      img.data[i + 2] = b;
      img.data[i + 3] = 255;
    }
  }
  ctx.putImageData(img, 0, 0);
  const y = (1 - inkV) * (h - 1);
  ctx.lineWidth = 2;
  ctx.strokeStyle = "#111111";
  ctx.strokeRect(1, y - 4, w - 2, 8);
  ctx.strokeStyle = "#ffffff";
  ctx.strokeRect(2, y - 2, w - 4, 4);
}

function paintColorUi() {
  paintWheel(colorWheel);
  paintValueBar(colorValue);
  colorModal?.querySelectorAll("[data-ink-color]").forEach((node) => {
    node.setAttribute("aria-pressed", String(node.getAttribute("data-ink-color") === state.color));
  });
}

function setInkFromHsv(arm) {
  const [r, g, b] = hsvToRgb(inkH, inkS, inkV);
  state.color = rgbToHex(r, g, b);
  paintColorUi();
  paintDrawRail();
  if (!arm) return;
  setTool("draw");
}

function readWheel(event) {
  const rect = colorWheel.getBoundingClientRect();
  const x = ((event.clientX - rect.left) / rect.width) * colorWheel.width;
  const y = ((event.clientY - rect.top) / rect.height) * colorWheel.height;
  const cx = (colorWheel.width - 1) / 2;
  const dx = x - cx;
  const dy = y - cx;
  let hue = (Math.atan2(dy, dx) * 180) / Math.PI;
  if (hue < 0) hue += 360;
  inkH = hue;
  inkS = Math.min(1, Math.hypot(dx, dy) / cx);
}

function readValue(event) {
  const rect = colorValue.getBoundingClientRect();
  inkV = 1 - Math.min(1, Math.max(0, (event.clientY - rect.top) / rect.height));
}

function bindPicker(canvas, read) {
  const apply = (event, arm) => {
    read(event);
    setInkFromHsv(arm);
  };
  canvas.addEventListener("pointerdown", (event) => {
    event.preventDefault();
    canvas.setPointerCapture(event.pointerId);
    apply(event, false);
  });
  canvas.addEventListener("pointermove", (event) => {
    if (!canvas.hasPointerCapture(event.pointerId)) return;
    apply(event, false);
  });
  canvas.addEventListener("pointerup", (event) => {
    if (!canvas.hasPointerCapture(event.pointerId)) return;
    apply(event, true);
  });
}

function pickSwatch(color) {
  const hsv = hexToHsv(color);
  inkH = hsv.h;
  inkS = hsv.s;
  inkV = hsv.v;
  state.color = color;
  paintColorUi();
  paintDrawRail();
  setTool("draw");
}

function hsvToRgb(h, s, v) {
  const c = v * s;
  const hh = (((h % 360) + 360) % 360) / 60;
  const x = c * (1 - Math.abs((hh % 2) - 1));
  let r = 0;
  let g = 0;
  let b = 0;
  if (hh < 1) [r, g, b] = [c, x, 0];
  else if (hh < 2) [r, g, b] = [x, c, 0];
  else if (hh < 3) [r, g, b] = [0, c, x];
  else if (hh < 4) [r, g, b] = [0, x, c];
  else if (hh < 5) [r, g, b] = [x, 0, c];
  else [r, g, b] = [c, 0, x];
  const m = v - c;
  return [r, g, b].map((n) => Math.round((n + m) * 255));
}

function rgbToHex(r, g, b) {
  return `#${[r, g, b].map((n) => n.toString(16).padStart(2, "0")).join("")}`;
}

function hexToHsv(hex) {
  let body = String(hex || "").trim().toLowerCase().replace(/^#/, "");
  if (body.length === 3) body = body.split("").map((ch) => ch + ch).join("");
  const r = parseInt(body.slice(0, 2), 16) / 255;
  const g = parseInt(body.slice(2, 4), 16) / 255;
  const b = parseInt(body.slice(4, 6), 16) / 255;
  const max = Math.max(r, g, b);
  const min = Math.min(r, g, b);
  const d = max - min;
  let hue = 0;
  if (d) {
    if (max === r) hue = ((g - b) / d) % 6;
    else if (max === g) hue = (b - r) / d + 2;
    else hue = (r - g) / d + 4;
    hue *= 60;
    if (hue < 0) hue += 360;
  }
  return { h: hue, s: max === 0 ? 0 : d / max, v: max };
}

function paletteColors() {
  const colors = [];
  for (let i = 0; i < 12; i++) {
    const n = Math.round((255 * (11 - i)) / 11);
    colors.push(rgbToHex(n, n, n));
  }
  for (const v of [1, 0.82, 0.64, 0.46, 0.28]) {
    for (let i = 0; i < 12; i++) colors.push(rgbToHex(...hsvToRgb(i * 30, 1, v)));
  }
  return colors;
}
