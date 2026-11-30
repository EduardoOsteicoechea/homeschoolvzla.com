import { shellReady } from "/js/app.js";
import { apiSend } from "/js/lib/api.js";
import { showErrorModal } from "/js/lib/error-modal.js";
import { routeStudentKey, routeTail, studentPath } from "/js/lib/routes.js";
import {
  HOMEWORK_LAYER_IDS,
  HOMEWORK_PAGE_H,
  HOMEWORK_PAGE_W,
  clipStroke,
  emptyHomeworkLayers,
  homeworkInkAllowed,
  inkSvgFromLayers,
  layersFromInk,
  pathFromPoints,
} from "/js/lib/eoschool-homework-sheet.js";

const SUBJECTS = { bib: "Biblia", len: "Lenguaje", ide: "Identidad", cie: "Ciencias", mat: "Matemáticas", ia: "IA" };
const STROKE_WIDTHS = [0.3, 0.45, 0.7, 1.1];
const ERASER_RADIUS = 2.5;
const SVG_NS = "http://www.w3.org/2000/svg";

const root = document.querySelector("[data-homework-task]");
const studentKey = routeStudentKey();
const [rawDay = "", section = ""] = routeTail();
const planDay = Number(rawDay);

const state = {
  payload: null,
  sheetIndex: 1,
  layers: emptyHomeworkLayers(),
  undo: [],
  tool: "draw",
  layerId: "original",
  strokeAt: 1,
  userZoom: 1,
  draft: null,
  saveTimer: 0,
};

function cloneLayers(layers) {
  const copy = {};
  for (const id of HOMEWORK_LAYER_IDS) {
    copy[id] = layers[id].map((path) => ({ ...path, points: path.points.map((point) => ({ ...point })) }));
  }
  return copy;
}

function el(tag, attrs = {}, text = "") {
  const node = document.createElement(tag);
  for (const [key, value] of Object.entries(attrs)) node.setAttribute(key, value);
  if (text) node.textContent = text;
  return node;
}

function setStatus(text) {
  root.replaceChildren(el("p", { class: "homework-task__status" }, text));
}

const locked = () => Boolean(state.payload?.locked);
const canLock = () => Boolean(state.payload?.canLock);

function sheet() {
  const sheets = state.payload?.sheets || [];
  return sheets.find((item) => item.index === state.sheetIndex) || sheets[0];
}

let stage;
let fit;
let bg;
let ink;
let rail;

function build() {
  root.replaceChildren();
  stage = el("div", { class: "homework-task__stage" });
  fit = el("div", { class: "homework-task__fit" });
  const sheetBox = el("div", { class: "homework-task__sheet" });
  bg = el("div", { class: "homework-task__bg" });
  ink = document.createElementNS(SVG_NS, "svg");
  ink.setAttribute("class", "homework-task__ink");
  ink.setAttribute("viewBox", `0 0 ${HOMEWORK_PAGE_W} ${HOMEWORK_PAGE_H}`);
  sheetBox.append(bg, ink);
  fit.append(sheetBox);
  stage.append(fit);
  rail = el("aside", { class: "homework-task__rail", "aria-label": "Herramientas de la tarea" });
  root.append(stage, rail);

  ink.addEventListener("pointerdown", onPointerDown);
  ink.addEventListener("pointermove", onPointerMove);
  ink.addEventListener("pointerup", onPointerUp);
  ink.addEventListener("pointercancel", onPointerUp);
  fit.addEventListener(
    "wheel",
    (event) => {
      if (state.tool !== "zoom") return;
      event.preventDefault();
      state.userZoom = Math.min(4, Math.max(0.4, state.userZoom * (event.deltaY > 0 ? 0.9 : 1.1)));
      applyScale();
    },
    { passive: false },
  );
  new ResizeObserver(applyScale).observe(stage);
}

function applyScale() {
  const sheetBox = fit?.firstElementChild;
  if (!(sheetBox instanceof HTMLElement)) return;
  const width = stage.clientWidth;
  const height = stage.clientHeight;
  if (!width || !height || !sheetBox.offsetWidth || !sheetBox.offsetHeight) return;
  const scale = Math.min(width / sheetBox.offsetWidth, height / sheetBox.offsetHeight);
  fit.style.transform = `scale(${scale * state.userZoom})`;
}

function paintBackground() {
  bg.innerHTML = sheet()?.backgroundSvg || "";
  const svg = bg.querySelector("svg");
  if (svg) {
    svg.setAttribute("width", `${HOMEWORK_PAGE_W}mm`);
    svg.setAttribute("height", `${HOMEWORK_PAGE_H}mm`);
  }
}

function paintInk() {
  const paths = HOMEWORK_LAYER_IDS.flatMap((id) => state.layers[id]);
  if (state.draft) paths.push(state.draft);
  ink.replaceChildren(
    ...paths.map((path) => {
      const node = document.createElementNS(SVG_NS, "path");
      node.setAttribute("d", path.d);
      node.setAttribute("fill", "none");
      node.setAttribute("stroke", "#111111");
      node.setAttribute("stroke-width", String(path.width));
      node.setAttribute("stroke-linecap", "round");
      node.setAttribute("stroke-linejoin", "round");
      return node;
    }),
  );
}

function railButton(label, title, onClick, opts = {}) {
  const button = el("button", { type: "button", title, "aria-label": title }, label);
  if (opts.pressed !== undefined) button.setAttribute("aria-pressed", String(opts.pressed));
  button.disabled = Boolean(opts.disabled);
  button.addEventListener("click", onClick);
  return button;
}

function paintRail() {
  const off = locked();
  const buttons = [
    railButton("Día", "Elegir día y materia", () => void openPicker()),
    railButton("Zoom", "Zoom", () => setTool("zoom"), { pressed: state.tool === "zoom" }),
    railButton("Lápiz", "Lápiz", () => setTool("draw"), { pressed: state.tool === "draw", disabled: off }),
    railButton("+", "Más grueso", () => {
      state.strokeAt = Math.min(STROKE_WIDTHS.length - 1, state.strokeAt + 1);
    }, { disabled: off }),
    railButton("−", "Más fino", () => {
      state.strokeAt = Math.max(0, state.strokeAt - 1);
    }, { disabled: off }),
    railButton("Goma", "Goma", () => setTool("erase"), { pressed: state.tool === "erase", disabled: off }),
    ...HOMEWORK_LAYER_IDS.map((id, index) =>
      railButton(`L${index + 1}`, `Capa L${index + 1}`, () => {
        state.layerId = id;
        paintRail();
      }, { pressed: state.layerId === id, disabled: off }),
    ),
    railButton("Volver", "Deshacer", undoLast, { disabled: off || state.undo.length === 0 }),
    ...(state.payload?.sheets || []).map((item) =>
      railButton(`H${item.index}`, `Hoja ${item.index}`, () => showSheet(item.index), { pressed: state.sheetIndex === item.index }),
    ),
    railButton("Pant.", "Pantalla completa", () => void root.requestFullscreen?.()),
    railButton("Impr.", "Imprimir", () => window.print()),
  ];
  if (canLock() && !off) buttons.push(railButton("Corr.", "Corregir", () => void setLocked(true)));
  if (canLock() && off) buttons.push(railButton("Hab.", "Habilitar", () => void setLocked(false)));
  rail.replaceChildren(...buttons);
}

function setTool(tool) {
  state.tool = tool;
  paintRail();
}

function undoLast() {
  const prev = state.undo.pop();
  if (!prev) return;
  state.layers = prev;
  scheduleSave(prev, state.sheetIndex);
  paintInk();
  paintRail();
}

function scheduleSave(next, index) {
  if (locked()) return;
  window.clearTimeout(state.saveTimer);
  state.saveTimer = window.setTimeout(async () => {
    const { status, data, requestId } = await apiSend("/eoschool/curriculum/homework", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ studentKey, planDay, section, sheet: index, svg: inkSvgFromLayers(next) }),
    });
    if (status === 409) {
      if (state.payload) state.payload.locked = true;
      paintRail();
      showErrorModal({ message: "La tarea ya está corregida.", requestId });
      return;
    }
    if (status < 200 || status >= 300) {
      showErrorModal({ message: data.message || "No se pudo guardar el dibujo.", requestId });
    }
  }, 400);
}

function remember(next) {
  state.undo = [...state.undo.slice(-30), cloneLayers(state.layers)];
  state.layers = next;
  scheduleSave(next, state.sheetIndex);
  paintInk();
  paintRail();
}

function mmFromEvent(event) {
  const rect = ink.getBoundingClientRect();
  if (!rect.width || !rect.height) return null;
  return {
    x: ((event.clientX - rect.left) / rect.width) * HOMEWORK_PAGE_W,
    y: ((event.clientY - rect.top) / rect.height) * HOMEWORK_PAGE_H,
  };
}

function onPointerDown(event) {
  if (locked() || state.tool === "zoom") return;
  const point = mmFromEvent(event);
  if (!point || !homeworkInkAllowed(point.x, point.y)) return;
  ink.setPointerCapture(event.pointerId);
  state.draft = { d: "", width: STROKE_WIDTHS[state.strokeAt] ?? 0.45, points: [point] };
  paintInk();
}

function onPointerMove(event) {
  const current = state.draft;
  if (!current) return;
  const point = mmFromEvent(event);
  if (!point) return;
  current.points.push(point);
  current.d = pathFromPoints(current.points);
  paintInk();
}

function onPointerUp() {
  const current = state.draft;
  state.draft = null;
  if (!current || locked()) {
    paintInk();
    return;
  }
  const next = cloneLayers(state.layers);
  if (state.tool === "erase") {
    next[state.layerId] = next[state.layerId].filter(
      (path) => !path.points.some((point) => current.points.some((hit) => Math.hypot(point.x - hit.x, point.y - hit.y) <= ERASER_RADIUS)),
    );
    remember(next);
    return;
  }
  const runs = clipStroke(current.points);
  if (!runs.length) {
    paintInk();
    return;
  }
  for (const run of runs) next[state.layerId].push({ d: pathFromPoints(run), width: current.width, points: run });
  remember(next);
}

function showSheet(index) {
  state.sheetIndex = index;
  const saved = state.payload?.inks.find((item) => item.index === index);
  state.layers = saved ? layersFromInk(saved.svg) : emptyHomeworkLayers();
  state.undo = [];
  state.draft = null;
  paintBackground();
  paintInk();
  paintRail();
}

async function setLocked(next) {
  const { status, data, requestId } = await apiSend("/eoschool/curriculum/homework/lock", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ studentKey, planDay, section, locked: next }),
  });
  if (status < 200 || status >= 300) {
    showErrorModal({ message: data.message || "No se pudo cambiar la corrección.", requestId });
    return;
  }
  if (state.payload) state.payload.locked = next;
  paintRail();
}

async function loadSheet() {
  if (!Number.isFinite(planDay) || planDay < 1 || !section) return;
  const q = new URLSearchParams({ studentKey, planDay: String(planDay), section });
  const { status, data, requestId } = await apiSend(`/eoschool/curriculum/homework?${q}`);
  if (status < 200 || status >= 300) {
    showErrorModal({ message: data.message || "No se pudo abrir la tarea.", requestId });
    return;
  }
  state.payload = data;
  showSheet(data.sheets?.[0]?.index ?? 1);
  applyScale();
}

function closePicker(modal) {
  modal.remove();
}

function renderPicker(modal, days, pickedDay) {
  const dialog = modal.firstElementChild;
  const picked = days.find((day) => day.planDay === pickedDay);
  const choices = el("div", { class: "homework-task__choices" });
  if (!picked) {
    for (const day of days) {
      const button = el("button", { type: "button" }, `Día ${day.planDay}`);
      button.addEventListener("click", () => renderPicker(modal, days, day.planDay));
      choices.append(button);
    }
  } else {
    for (const item of picked.sections || []) {
      const label = `${SUBJECTS[item.id] || item.id} · ${item.sheets} hojas`;
      const button = el("button", { type: "button" }, label);
      button.addEventListener("click", () => location.assign(studentPath(studentKey, [String(picked.planDay), item.id])));
      choices.append(button);
    }
  }
  const back = el("button", { type: "button" }, picked ? "Volver" : "Cerrar");
  back.addEventListener("click", () => (picked ? renderPicker(modal, days, 0) : closePicker(modal)));
  dialog.setAttribute("aria-label", picked ? "Materia" : "Día");
  dialog.replaceChildren(el("h2", {}, picked ? `Día ${picked.planDay}` : "Día"), choices, back);
}

async function openPicker() {
  const q = new URLSearchParams({ studentKey });
  const { status, data, requestId } = await apiSend(`/eoschool/curriculum/homework?${q}`);
  if (status < 200 || status >= 300) {
    showErrorModal({ message: data.message || "No se pudieron leer los días.", requestId });
    return;
  }
  const modal = el("div", { class: "homework-task__modal", role: "presentation" });
  const dialog = el("div", { class: "homework-task__dialog", role: "dialog", "aria-modal": "true" });
  modal.append(dialog);
  modal.addEventListener("click", (event) => {
    if (event.target === modal) closePicker(modal);
  });
  modal.addEventListener("keydown", (event) => {
    if (event.key === "Escape") closePicker(modal);
  });
  root.append(modal);
  renderPicker(modal, data.days || [], 0);
  dialog.querySelector("button")?.focus();
}

if (root instanceof HTMLElement && (await shellReady)) {
  if (!studentKey) {
    setStatus("Elige un estudiante.");
  } else {
    build();
    paintRail();
    paintInk();
    await loadSheet();
  }
}
