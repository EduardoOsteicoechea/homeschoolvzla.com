import { shellReady } from "/js/app.js";
import { apiSend } from "/js/lib/api.js";
import { showErrorModal } from "/js/lib/error-modal.js";
import { clasesPath, routeStudentKey, routeTail } from "/js/lib/routes.js";
import {
  HOMEWORK_LAYER_IDS,
  HOMEWORK_PAGE_H,
  HOMEWORK_PAGE_W,
  clipStroke,
  emptyHomeworkLayers,
  homeworkInkAllowed,
  inkSvgFromLayers,
  layersFromInk,
  printSvgDocument,
  pathFromPoints,
} from "/js/lib/eoschool-homework-sheet.js";

const STROKE_WIDTHS = [0.225, 0.45, 0.7, 1.1];
const INK_COLOR = "#aaa";
const INK_COLORS = ["#aaa", "#111111", "#d23b3b", "#e0a100", "#2f8f4e", "#2a6fdb", "#7a4ea3", "#e07a2f"];
const ERASER_RADIUS = 2.5;
const SVG_NS = "http://www.w3.org/2000/svg";
const WEEK_COUNT = 40;
const SUBJECTS = [
  ["bib", "Biblia", "menu_book"],
  ["len", "Lenguaje", "abc"],
  ["ide", "Identidad", "person"],
  ["cie", "Ciencias", "science"],
  ["mat", "Matemática", "calculate"],
  ["eng", "Inglés", "translate"],
  ["ia", "IA", "smart_toy"],
];

const LEVELS = [["3er-grado", "3er grado"]];
const root = document.querySelector("[data-homework-task]");

function clasesRoute() {
  const parts = location.pathname.split("/").filter(Boolean).map((part) => decodeURIComponent(part));
  const at = parts.indexOf("clases");
  const rest = at >= 0 ? parts.slice(at + 1) : [];
  return {
    student: rest[0] || "",
    nivel: rest[1] || "",
    week: Number(rest[2]) || 0,
    day: Number(rest[3]) || 0,
    section: rest[4] || "",
  };
}

const opened = clasesRoute();
const studentKey = opened.student || routeStudentKey();
let nivel = opened.nivel;
let planDay = opened.day;
let section = opened.section;
let modalStep = "levels";
const sheetCache = new Map();
const sheetLoads = new Map();
let viewTicket = 0;

const state = {
  payload: null,
  days: [],
  themes: new Map(),
  scores: null,
  modalWeek: 0,
  sheetIndex: 1,
  layers: emptyHomeworkLayers(),
  undo: [],
  tool: "draw",
  layerId: "original",
  strokeAt: 0,
  inkColor: INK_COLOR,
  userZoom: 1,
  panX: 0,
  panY: 0,
  fingers: new Map(),
  pinch: null,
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
let modal;
let modalBody;
let modalTitle;
let modalBack;
let colorModal;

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
  rail = document.querySelector("[data-site-rail-tools]");
  root.append(stage);
  bindSheetGestures();
  ink.addEventListener("pointerdown", onPointerDown);
  ink.addEventListener("pointermove", onPointerMove);
  ink.addEventListener("pointerup", onPointerUp);
  ink.addEventListener("pointercancel", onPointerUp);
  buildModal();
  buildColorModal();
  document.addEventListener("fullscreenchange", () => paintRail());
  new ResizeObserver(applyScale).observe(stage);
}

function clampZoom(value) {
  return Math.min(4, Math.max(0.4, value));
}

function fingerDistance() {
  const pts = [...state.fingers.values()];
  if (pts.length < 2) return 0;
  return Math.hypot(pts[0].x - pts[1].x, pts[0].y - pts[1].y);
}

function bindSheetGestures() {
  const remember = (event) => {
    state.fingers.set(event.pointerId, { x: event.clientX, y: event.clientY });
  };
  stage.addEventListener("pointerdown", (event) => {
    remember(event);
    if (state.fingers.size >= 2) {
      state.pinch = { dist: fingerDistance(), zoom: state.userZoom };
      state.draft = null;
      paintInk();
      return;
    }
    if (state.tool === "pan") {
      state.draft = null;
      state.panFrom = { x: event.clientX, y: event.clientY };
      event.stopPropagation();
    }
  }, true);
  stage.addEventListener("pointermove", (event) => {
    if (!state.fingers.has(event.pointerId)) return;
    remember(event);
    if (state.fingers.size >= 2 && state.pinch?.dist) {
      state.userZoom = clampZoom(state.pinch.zoom * (fingerDistance() / state.pinch.dist));
      applyScale();
      return;
    }
    if (state.tool === "pan" && state.panFrom) {
      state.draft = null;
      state.panX += event.clientX - state.panFrom.x;
      state.panY += event.clientY - state.panFrom.y;
      state.panFrom = { x: event.clientX, y: event.clientY };
      applyScale();
      event.stopPropagation();
    }
  }, true);
  const release = (event) => {
    state.fingers.delete(event.pointerId);
    if (state.fingers.size < 2) state.pinch = null;
    if (!state.fingers.size) state.panFrom = null;
  };
  stage.addEventListener("pointerup", release, true);
  stage.addEventListener("pointercancel", release, true);
  stage.addEventListener("wheel", (event) => {
    event.preventDefault();
    state.userZoom = clampZoom(state.userZoom * (event.deltaY > 0 ? 0.9 : 1.1));
    applyScale();
  }, { passive: false });
}

function dayDate(day) {
  const date = new Date(Date.UTC(2026, 10, 30));
  date.setUTCDate(date.getUTCDate() + (day - 41));
  return date.toISOString().slice(0, 10);
}

function dayRow(day) {
  return state.days.find((item) => item.planDay === day);
}

function noteInk(day, sectionId, sheetIndex, svg) {
  const row = dayRow(day);
  const subject = row?.sections?.find((item) => item.id === sectionId);
  if (!subject) return;
  const saved = new Set(subject.ink || []);
  if (String(svg).includes("<path")) saved.add(sheetIndex);
  else saved.delete(sheetIndex);
  subject.ink = [...saved].sort((a, b) => a - b);
  const dot = modal?.querySelector(`[data-evidence="${day}-${sectionId}-${sheetIndex}"]`);
  if (dot) dot.dataset.saved = saved.has(sheetIndex) ? "true" : "false";
}

function applyScale() {
  const sheetBox = fit?.firstElementChild;
  if (!(sheetBox instanceof HTMLElement)) return;
  fit.style.zoom = "1";
  fit.style.transform = "none";
  const width = stage.clientWidth;
  const height = stage.clientHeight;
  const naturalW = sheetBox.offsetWidth;
  const naturalH = sheetBox.offsetHeight;
  if (!width || !height || !naturalW || !naturalH) return;
  const zoom = Math.min(width / naturalW, height / naturalH) * state.userZoom;
  const x = (width - naturalW * zoom) / 2 + state.panX;
  const y = (height - naturalH * zoom) / 2 + state.panY;
  fit.style.transformOrigin = "0 0";
  fit.style.transform = `translate(${x}px, ${y}px) scale(${zoom})`;
}

function stepZoom(factor) {
  state.userZoom = clampZoom(state.userZoom * factor);
  applyScale();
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
      node.setAttribute("stroke", path.color || "#111111");
      node.setAttribute("stroke-width", String(path.width));
      node.setAttribute("stroke-linecap", "round");
      node.setAttribute("stroke-linejoin", "round");
      return node;
    }),
  );
}

function railButton(title, onClick, opts = {}) {
  const button = el("button", { type: "button", title, "aria-label": opts.label || title });
  if (opts.icon) {
    button.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, opts.icon));
  } else {
    button.append(document.createTextNode(opts.mark || ""));
  }
  if (opts.pressed !== undefined) button.setAttribute("aria-pressed", String(opts.pressed));
  button.disabled = Boolean(opts.disabled);
  button.addEventListener("click", onClick);
  return button;
}

function colorButton() {
  const button = railButton("Color del lápiz", openColorModal, {
    pressed: colorModal ? !colorModal.hidden : false,
  });
  const swatch = el("span", { class: "homework-task__swatch" });
  swatch.style.background = state.inkColor;
  button.replaceChildren(swatch);
  return button;
}

function openColorModal() {
  if (!colorModal) return;
  colorModal.querySelectorAll("[data-ink-color]").forEach((node) => {
    node.setAttribute("aria-pressed", String(node.getAttribute("data-ink-color") === state.inkColor));
  });
  colorModal.hidden = false;
  const picked = colorModal.querySelector(`[data-ink-color="${state.inkColor}"]`);
  if (picked instanceof HTMLElement) picked.focus();
  paintRail();
}

function closeColorModal() {
  if (!colorModal) return;
  colorModal.hidden = true;
  paintRail();
}

function pickInkColor(color) {
  state.inkColor = color;
  state.tool = "draw";
  closeColorModal();
}

function printSheet() {
  const html = printSvgDocument(sheet()?.backgroundSvg || "", inkSvgFromLayers(state.layers));
  const frame = window.open("", "tarea-print");
  if (!frame) {
    showErrorModal({ message: "El navegador bloqueó la ventana de impresión." });
    return;
  }
  frame.document.open();
  frame.document.write(html);
  frame.document.close();
  window.setTimeout(() => {
    frame.focus();
    frame.print();
  }, 200);
}

function strokeGauge() {
  const gauge = el("span", {
    class: "homework-task__stroke",
    title: "Grosor del lápiz",
    "aria-label": `Grosor ${state.strokeAt + 1} de ${STROKE_WIDTHS.length}`,
    "data-stroke": String(state.strokeAt),
  });
  gauge.append(el("i"));
  return gauge;
}

function paintRail() {
  if (!rail) return;
  const off = locked();
  const nodes = [
    railButton("Clases", openLevels, { icon: "calendar_view_week", pressed: modal ? !modal.hidden : false }),
    ...(state.payload?.sheets || []).map((item) =>
      railButton(`Hoja ${item.index}`, () => showSheet(item.index), { mark: `H${item.index}`, pressed: state.sheetIndex === item.index }),
    ),
    railButton(document.fullscreenElement ? "Salir de pantalla completa" : "Pantalla completa", toggleFullscreen, {
      icon: document.fullscreenElement ? "fullscreen_exit" : "fullscreen",
      pressed: Boolean(document.fullscreenElement),
    }),
    railButton("Acercar", () => stepZoom(1.25), { icon: "zoom_in" }),
    railButton("Alejar", () => stepZoom(0.8), { icon: "zoom_out" }),
    colorButton(),
    railButton("Mover", () => setTool("pan"), { icon: "pan_tool", pressed: state.tool === "pan" }),
    railButton("Lápiz", () => setTool("draw"), { icon: "draw", pressed: state.tool === "draw", disabled: off }),
    railButton("Más grueso", () => {
      state.strokeAt = Math.min(STROKE_WIDTHS.length - 1, state.strokeAt + 1);
      setTool("draw");
    }, { icon: "add", disabled: off }),
    strokeGauge(),
    railButton("Más fino", () => {
      state.strokeAt = Math.max(0, state.strokeAt - 1);
      setTool("draw");
    }, { icon: "remove", disabled: off }),
    railButton("Goma", () => setTool("erase"), { icon: "ink_eraser", pressed: state.tool === "erase", disabled: off }),
    ...HOMEWORK_LAYER_IDS.map((id, index) =>
      railButton(`Capa L${index + 1}`, () => {
        state.layerId = id;
        paintRail();
      }, { mark: `L${index + 1}`, pressed: state.layerId === id, disabled: off }),
    ),
    railButton("Deshacer", undoLast, { icon: "undo", disabled: off || state.undo.length === 0 }),
    railButton("Imprimir", printSheet, { icon: "print" }),
  ];
  if (canLock() && !off) nodes.push(railButton("Corregir", () => void setLocked(true), { icon: "lock" }));
  if (canLock() && off) nodes.push(railButton("Habilitar", () => void setLocked(false), { icon: "lock_open" }));
  rail.replaceChildren(...nodes);
}

function toggleFullscreen() {
  if (document.fullscreenElement) {
    void document.exitFullscreen();
    return;
  }
  void document.documentElement.requestFullscreen();
}

function setTool(tool) {
  state.tool = tool;
  state.draft = null;
  state.panFrom = null;
  paintInk();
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
      return;
    }
    noteInk(planDay, section, index, inkSvgFromLayers(next));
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

function writingTool() {
  return state.tool === "draw" || state.tool === "erase";
}

function onPointerDown(event) {
  if (locked() || !writingTool() || state.fingers.size > 1) return;
  const point = mmFromEvent(event);
  if (!point || !homeworkInkAllowed(point.x, point.y)) return;
  ink.setPointerCapture(event.pointerId);
  state.draft = {
    d: "",
    width: STROKE_WIDTHS[state.strokeAt] ?? STROKE_WIDTHS[0],
    color: state.inkColor,
    points: [point],
  };
  paintInk();
}

function onPointerMove(event) {
  if (!writingTool()) {
    state.draft = null;
    return;
  }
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
  if (!current || locked() || !writingTool()) {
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
  for (const run of runs) {
    next[state.layerId].push({ d: pathFromPoints(run), width: current.width, color: current.color || state.inkColor, points: run });
  }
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
  applyScale();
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

function closeModal() {
  if (!modal) return;
  modal.hidden = true;
  state.modalWeek = 0;
  paintRail();
}

function weekStorageKey() {
  return `hs-last-week:${studentKey}`;
}

function savedWeek() {
  const stored = Number(localStorage.getItem(weekStorageKey()));
  if (stored >= 1 && stored <= WEEK_COUNT) return stored;
  const fromDay = Math.ceil(planDay / 5);
  return fromDay >= 1 && fromDay <= WEEK_COUNT ? fromDay : 1;
}

function rememberWeek(week) {
  localStorage.setItem(weekStorageKey(), String(week));
}

function levelTitle() {
  const slug = nivel || LEVELS[0][0];
  const found = LEVELS.find(([id]) => id === slug);
  return found ? found[1] : slug;
}

function sheetUrl(day, sectionId, sheetIndex) {
  const grade = nivel || LEVELS[0][0];
  const url = clasesPath(studentKey, [grade, String(Math.ceil(day / 5)), String(day), sectionId]);
  return sheetIndex > 1 ? `${url}?hoja=${sheetIndex}` : url;
}

function setBack(label, hidden) {
  modalBack.hidden = hidden;
  if (!hidden) {
    modalBack.title = label;
    modalBack.setAttribute("aria-label", label);
  }
}

function openLevels() {
  modalStep = "levels";
  state.modalWeek = 0;
  modal.hidden = false;
  modalTitle.textContent = "Nivel";
  setBack("", true);
  modalBody.className = "homework-task__levels";
  modalBody.replaceChildren(
    ...LEVELS.map(([slug, label]) => {
      const button = el("button", { type: "button", "aria-pressed": String(slug === nivel) }, label);
      button.addEventListener("click", () => {
        nivel = slug;
        if (!section) history.replaceState(null, "", clasesPath(studentKey, [slug]));
        openWeeks();
      });
      return button;
    }),
  );
  paintRail();
}

function openWeeks() {
  modalStep = "weeks";
  state.modalWeek = 0;
  modal.hidden = false;
  modalTitle.textContent = "Semanas";
  setBack("Nivel", false);
  modalBody.className = "homework-task__weeks";
  const current = savedWeek();
  let marked = null;
  modalBody.replaceChildren(
    ...Array.from({ length: WEEK_COUNT }, (_, index) => {
      const week = index + 1;
      const button = el("button", { type: "button", "aria-pressed": String(week === current) }, `s${week}`);
      button.addEventListener("click", () => showWeek(week));
      if (week === current) marked = button;
      return button;
    }),
  );
  paintRail();
  marked?.focus();
}

function themeLines(day, id) {
  const text = state.themes.get(day)?.get(id) || "";
  if (!text) return [];
  if (id === "bib" && text.includes("·")) {
    return text.split("·").map((part) => {
      const cut = part.split(":");
      return (cut.length > 1 ? cut.slice(1).join(":") : part).trim();
    }).filter(Boolean);
  }
  return [text.trim()];
}

async function loadThemes(days) {
  await Promise.all(days.map(async (day) => {
    if (state.themes.has(day)) return;
    const map = new Map();
    try {
      const res = await fetch(`/eoschool/requirements/curriculum/day-sheets/d${day}.mppe-day.json`);
      if (res.ok) {
        const data = await res.json();
        for (const section of data.sections || []) {
          if (section?.id && section.learning) map.set(section.id, String(section.learning));
        }
      }
    } catch {
      /* the card still opens without the theme line */
    }
    state.themes.set(day, map);
  }));
}

async function loadScores() {
  if (state.scores) return;
  const { status, data } = await apiSend(`/eoschool/curriculum/progress?${new URLSearchParams({ studentKey })}`);
  state.scores = status >= 200 && status < 300 ? data.activityScores || {} : {};
}

async function showWeek(week) {
  modalStep = "days";
  rememberWeek(week);
  state.modalWeek = week;
  modal.hidden = false;
  modalTitle.textContent = `L${levelTitle()} - S${week}`;
  setBack("Semanas", false);
  modalBody.className = "homework-task__days";
  const first = (week - 1) * 5 + 1;
  const days = [0, 1, 2, 3, 4].map((index) => first + index);
  await Promise.all([loadThemes(days), loadScores(), loadCatalog()]);
  if (state.modalWeek !== week) return;
  modalBody.replaceChildren(...days.map((day) => dayCard(day)));
}

function dayCard(day) {
  const card = el("article", { class: "product-dash__card eoschool-curriculum__day-card", "data-plan-day": String(day) });
  const tools = el("div", { class: "eoschool-curriculum__day-tools" });
  const bubble = el("button", { type: "button", class: "eoschool-curriculum__day-bubble", title: `Día ${day}` });
  bubble.append(el("span", { class: "eoschool-curriculum__day-bubble__num" }, String(day)));
  tools.append(bubble);
  const body = el("div", { class: "eoschool-curriculum__day-body" });
  body.append(el("p", { class: "homework-task__day-date" }, dayDate(day)));
  const sections = dayRow(day)?.sections || [];
  const known = new Map(sections.map((item) => [item.id, item]));
  const themeMap = state.themes.get(day) || new Map();
  const rows = SUBJECTS.filter(([id]) => known.has(id) || themeMap.has(id));
  if (!rows.length) body.append(el("p", { class: "homework-task__empty" }, "Sin hoja"));
  for (const [id, label, icon] of rows) {
    const info = known.get(id);
    const saved = new Set(info?.ink || []);
    const count = Number(info?.sheets) || 0;
    const done = count > 0 && saved.size >= count;
    const row = el("div", {
      class: `eoschool-curriculum__subject${done ? " eoschool-curriculum__subject--done" : ""}`,
      "data-curriculum-section": id,
    });
    const progress = el("div", {
      class: "eoschool-curriculum__subject-progress",
      role: "progressbar",
      "aria-valuemin": "0",
      "aria-valuemax": "100",
      "aria-valuenow": done ? "100" : "10",
      "aria-label": `Progreso de ${label}`,
    });
    progress.append(el("span", { class: "eoschool-curriculum__subject-progress__fill" }));
    const main = el("div", { class: "eoschool-curriculum__subject-main" });
    const head = el("div", { class: "eoschool-curriculum__subject-head" });
    const start = el("div", { class: "eoschool-curriculum__subject-head-start" });
    const mark = el("span", { class: "eoschool-curriculum__subject-icon", title: label });
    mark.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, icon));
    start.append(mark);
    const photos = el("div", { class: "eoschool-curriculum__subject-photos" });
    if (!count) photos.setAttribute("aria-hidden", "true");
    for (let sheetNo = 1; sheetNo <= count; sheetNo += 1) {
      const dot = el("button", {
        type: "button",
        class: "eoschool-curriculum__subject-photo",
        title: `Hoja ${sheetNo}`,
        "aria-label": `${label}, hoja ${sheetNo}`,
        "data-evidence": `${day}-${id}-${sheetNo}`,
        "data-saved": saved.has(sheetNo) ? "true" : "false",
      });
      dot.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "fiber_manual_record"));
      dot.addEventListener("click", (event) => {
        event.stopPropagation();
        openSheet(day, id, sheetNo);
      });
      photos.append(dot);
    }
    const title = el("h4", { class: "eoschool-curriculum__subject-title" });
    title.append(el("span", { class: "page-title-sr" }, label));
    const score = state.scores?.[`d${day}:${id}`];
    title.append(el("span", {
      class: "eoschool-curriculum__subject-score",
      "data-curriculum-subject-score": "",
    }, typeof score === "number" ? String(score) : ""));
    head.append(start, photos, title);
    const copy = el("div", { class: "eoschool-curriculum__subject-copy" });
    const theme = el("p", { class: "homework-task__theme" });
    for (const line of themeLines(day, id)) theme.append(el("span", {}, line));
    copy.append(theme);
    main.append(head, copy);
    row.append(progress, main);
    row.addEventListener("click", () => openSheet(day, id, 1));
    body.append(row);
  }
  const openable = rows.find(([id]) => known.has(id));
  bubble.addEventListener("click", () => {
    if (openable) openSheet(day, openable[0], 1);
  });
  bubble.disabled = !openable;
  card.append(tools, body);
  return card;
}

function openSheet(day, sectionId, sheetIndex) {
  closeModal();
  if (!nivel) nivel = LEVELS[0][0];
  const same = day === planDay && sectionId === section && state.payload;
  planDay = day;
  history.replaceState(null, "", sheetUrl(day, sectionId, sheetIndex));
  if (same) {
    showSheet(sheetIndex);
    return;
  }
  void showSection(sectionId, sheetIndex);
}

async function loadCatalog() {
  if (state.days.length) return;
  const catalog = await apiSend(`/eoschool/curriculum/homework?${new URLSearchParams({ studentKey })}`, { cache: "no-store" });
  if (catalog.status >= 200 && catalog.status < 300) state.days = catalog.data.days || [];
}

function sheetKey(day, sectionId) {
  return `${day}/${sectionId}`;
}

async function fetchHomework(day, sectionId) {
  const key = sheetKey(day, sectionId);
  if (sheetCache.has(key)) return { status: 200, data: sheetCache.get(key), requestId: "" };
  if (sheetLoads.has(key)) return sheetLoads.get(key);
  const job = (async () => {
    const q = new URLSearchParams({ studentKey, planDay: String(day), section: sectionId });
    const result = await apiSend(`/eoschool/curriculum/homework?${q}`, { cache: "no-store" });
    sheetLoads.delete(key);
    if (result.status >= 200 && result.status < 300) sheetCache.set(key, result.data);
    return result;
  })();
  sheetLoads.set(key, job);
  return job;
}

function prefetchDay(day, except) {
  const ids = (dayRow(day)?.sections || []).map((item) => item.id).filter((id) => id && id !== except);
  for (const id of ids) void fetchHomework(day, id);
}

async function showSection(sectionId, sheetIndex) {
  const ticket = ++viewTicket;
  const result = await fetchHomework(planDay, sectionId);
  if (ticket !== viewTicket) return;
  if (result.status < 200 || result.status >= 300) {
    showErrorModal({ message: result.data?.message || "No se pudo abrir la tarea.", requestId: result.requestId });
    return;
  }
  section = sectionId;
  state.payload = result.data;
  history.replaceState(null, "", sheetUrl(planDay, sectionId, sheetIndex));
  const first = result.data.sheets?.[0]?.index ?? 1;
  const pick = (result.data.sheets || []).some((item) => item.index === sheetIndex) ? sheetIndex : first;
  showSheet(pick);
  prefetchDay(planDay, sectionId);
}

function buildModal() {
  modal = el("div", { class: "homework-task__modal", hidden: "" });
  const dialog = el("div", {
    class: "homework-task__dialog homework-task__dialog--board",
    role: "dialog",
    "aria-modal": "true",
    "aria-labelledby": "homework-week-title",
  });
  const head = el("div", { class: "homework-task__dialog-head" });
  modalBack = el("button", { type: "button", title: "Semanas", "aria-label": "Volver a las semanas", hidden: "" });
  modalBack.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "arrow_back"));
  modalBack.addEventListener("click", () => {
    if (modalStep === "days") openWeeks();
    else openLevels();
  });
  modalTitle = el("p", { class: "homework-task__dialog-title", id: "homework-week-title" }, "Semanas");
  const close = el("button", { type: "button", title: "Cerrar", "aria-label": "Cerrar" });
  close.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "close"));
  close.addEventListener("click", closeModal);
  head.append(modalBack, modalTitle, close);
  modalBody = el("div", { class: "homework-task__weeks" });
  dialog.append(head, modalBody);
  modal.append(dialog);
  modal.addEventListener("click", (event) => {
    if (event.target === modal) closeModal();
  });
  document.addEventListener("keydown", (event) => {
    if (event.key !== "Escape") return;
    if (colorModal && !colorModal.hidden) {
      closeColorModal();
      return;
    }
    if (modal && !modal.hidden) closeModal();
  });
  root.append(modal);
}

function buildColorModal() {
  colorModal = el("div", { class: "homework-task__modal", hidden: "" });
  const dialog = el("div", {
    class: "homework-task__dialog",
    role: "dialog",
    "aria-modal": "true",
    "aria-labelledby": "homework-color-title",
  });
  const head = el("div", { class: "homework-task__dialog-head" });
  const title = el("p", { class: "homework-task__dialog-title", id: "homework-color-title" }, "Color");
  const close = el("button", { type: "button", title: "Cerrar", "aria-label": "Cerrar" });
  close.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "close"));
  close.addEventListener("click", closeColorModal);
  head.append(title, close);
  const palette = el("div", { class: "homework-task__colors" });
  for (const color of INK_COLORS) {
    const swatch = el("button", {
      type: "button",
      title: color,
      "aria-label": color,
      "data-ink-color": color,
    });
    swatch.style.background = color;
    swatch.addEventListener("click", () => pickInkColor(color));
    palette.append(swatch);
  }
  dialog.append(head, palette);
  colorModal.append(dialog);
  colorModal.addEventListener("click", (event) => {
    if (event.target === colorModal) closeColorModal();
  });
  root.append(colorModal);
}

async function loadSheet() {
  if (!Number.isFinite(planDay) || planDay < 1 || !section) return;
  const ticket = ++viewTicket;
  const catalogPromise = apiSend(`/eoschool/curriculum/homework?${new URLSearchParams({ studentKey })}`, { cache: "no-store" });
  catalogPromise.then((catalog) => {
    if (catalog.status === 200) state.days = catalog.data.days || [];
    prefetchDay(planDay, section);
  });
  const { status, data, requestId } = await fetchHomework(planDay, section);
  if (ticket !== viewTicket) return;
  if (status < 200 || status >= 300) {
    showErrorModal({ message: data.message || "No se pudo abrir la tarea.", requestId });
    return;
  }
  state.payload = data;
  const asked = Number(new URLSearchParams(location.search).get("hoja"));
  const first = data.sheets?.[0]?.index ?? 1;
  const pick = (data.sheets || []).some((item) => item.index === asked) ? asked : first;
  showSheet(pick);
}

if (root instanceof HTMLElement && (await shellReady)) {
  if (location.pathname.includes("/app/actividades")) {
    const [rawDay = "", rawSection = ""] = routeTail();
    const day = Number(rawDay);
    const tail = [LEVELS[0][0]];
    if (day > 0 && rawSection) tail.push(String(Math.ceil(day / 5)), String(day), rawSection);
    location.replace(studentKey ? clasesPath(studentKey, tail) : "/app/clases");
  } else if (!studentKey) {
    setStatus("Elige un estudiante.");
  } else if (Number.isFinite(planDay) && planDay > 0 && section && nivel) {
    build();
    paintRail();
    paintInk();
    await loadSheet();
  } else {
    build();
    paintRail();
    if (nivel && opened.week >= 1 && opened.week <= WEEK_COUNT) await showWeek(opened.week);
    else if (nivel) openWeeks();
    else openLevels();
  }
}
