import { apiSend } from "./api.js";
import { DEFAULT_CURRICULUM_STUDENT_KEY } from "./eoschool-curriculum-api.js";
import { mustLog } from "./dev-log.js";
import { showErrorModal } from "./error-modal.js";
const HOMEWORK_PAGE_W = 279.4;
const HOMEWORK_PAGE_H = 215.9;
const HOMEWORK_MARGIN = 10;
const HOMEWORK_GUTTER = 20;
const INK_WIDTH = 0.45;
const INK_FALLBACK = "#111111";
const ERASER_RADIUS = 2.5;
const HOMEWORK_LAYER_IDS = ["original", "translation1", "translation2"];
function emptyHomeworkLayers() {
  return { original: [], translation1: [], translation2: [] };
}
function homeworkColumns() {
  const colW = (HOMEWORK_PAGE_W - 2 * HOMEWORK_MARGIN - HOMEWORK_GUTTER) / 2;
  const bodyY = 24 - 2.5;
  const h = HOMEWORK_PAGE_H - HOMEWORK_MARGIN - bodyY;
  const rightX = HOMEWORK_MARGIN + colW + HOMEWORK_GUTTER;
  return [
    { x: HOMEWORK_MARGIN, y: bodyY, w: colW, h },
    { x: rightX, y: bodyY, w: colW, h }
  ];
}
function homeworkInkAllowed(x, y, columns = homeworkColumns()) {
  return columns.some((col) => x >= col.x && x <= col.x + col.w && y >= col.y && y <= col.y + col.h);
}
function clipStroke(points, columns = homeworkColumns()) {
  const runs = [];
  let cur = [];
  for (const point of points) {
    if (homeworkInkAllowed(point.x, point.y, columns)) {
      cur.push(point);
      continue;
    }
    if (cur.length) {
      runs.push(cur);
      cur = [];
    }
  }
  if (cur.length) runs.push(cur);
  return runs.filter((run) => run.length >= 2);
}
function pathFromPoints(points) {
  return points.map((point, index) => `${index === 0 ? "M" : "L"} ${point.x.toFixed(2)} ${point.y.toFixed(2)}`).join(" ");
}
function inkSvgFromLayers(layers) {
  const groups = HOMEWORK_LAYER_IDS.map((id) => {
    const body = layers[id].map(
      (path) => `<path d="${path.d}" fill="none" stroke="${strokeColor(path.color)}" stroke-opacity="${strokeOpacity(path.opacity)}" stroke-width="${path.width}" stroke-linecap="round" stroke-linejoin="round"/>`
    ).join("");
    return `<g data-layer="${id}">${body}</g>`;
  }).join("");
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${HOMEWORK_PAGE_W} ${HOMEWORK_PAGE_H}">${groups}</svg>`;
}
function printSvgDocument(backgroundSvg, inkSvg) {
  const background = String(backgroundSvg || "");
  const ink = String(inkSvg || "");
  const inner = ink.replace(/^[\s\S]*?<svg\b[^>]*>/i, "").replace(/<\/svg>\s*$/i, "");
  const sheet = /<\/svg>\s*$/i.test(background)
    ? background.replace(/<\/svg>\s*$/i, `${inner}</svg>`)
    : background;
  return `<!DOCTYPE html><html lang="es"><head><meta charset="utf-8"><title>Tarea</title><style>@page{size:279.4mm 215.9mm;margin:0}html,body{margin:0;background:#fff}svg{width:279.4mm;height:215.9mm;display:block}*{print-color-adjust:exact;-webkit-print-color-adjust:exact}</style></head><body>${sheet}</body></html>`;
}
function inkSvg(paths) {
  const layers = emptyHomeworkLayers();
  layers.original = paths;
  return inkSvgFromLayers(layers);
}
function layersFromInk(svg) {
  const layers = emptyHomeworkLayers();
  if (!svg.includes("data-layer=")) {
    layers.original = pathsFromInk(svg);
    return layers;
  }
  const re = /<g\b[^>]*\bdata-layer="(original|translation1|translation2)"[^>]*>([\s\S]*?)<\/g>/gi;
  let match;
  while (match = re.exec(svg)) {
    const id = match[1];
    layers[id] = pathsFromInk(`<svg>${match[2] ?? ""}</svg>`);
  }
  return layers;
}
function pathsFromInk(svg) {
  const out = [];
  const re = /<path\b([^>]*)\/?>/gi;
  let match;
  while (match = re.exec(svg)) {
    const attrs = match[1] ?? "";
    const d = /(?:\sd|^d)="([^"]+)"/.exec(` ${attrs}`)?.[1] ?? "";
    if (!/^[ML0-9\s.,-]+$/.test(d)) continue;
    const width = Number(/(?:\sstroke-width|^stroke-width)="([^"]+)"/.exec(` ${attrs}`)?.[1] ?? INK_WIDTH);
    const color = strokeColor(/(?:\sstroke|^stroke)="([^"]+)"/.exec(` ${attrs}`)?.[1]);
    const opacity = strokeOpacity(/(?:\sstroke-opacity|^stroke-opacity)="([^"]+)"/.exec(` ${attrs}`)?.[1]);
    const points = pointsFromPath(d);
    if (points.length < 2) continue;
    out.push({ d, width: Number.isFinite(width) ? width : INK_WIDTH, color, opacity, points });
  }
  return out;
}
function pointsFromPath(d) {
  const points = [];
  const re = /[ML]\s*(-?\d+(?:\.\d+)?)\s+(-?\d+(?:\.\d+)?)/g;
  let match;
  while (match = re.exec(d)) {
    points.push({ x: Number(match[1]), y: Number(match[2]) });
  }
  return points;
}
function studentKey() {
  const root = document.querySelector("[data-curriculum-progress]");
  return root?.dataset.curriculumStudentKey || DEFAULT_CURRICULUM_STUDENT_KEY;
}
let loadSeq = 0;
function showCurriculumHomework(modal, card, sectionId) {
  const row = modal.querySelector("[data-curriculum-homework]");
  if (!row) return;
  const planDay = Number.parseInt(card.dataset.planDay || "0", 10);
  const seq = ++loadSeq;
  row.hidden = true;
  clearStage(row);
  if (!Number.isFinite(planDay) || planDay < 1) return;
  void loadHomework(modal, row, planDay, sectionId, seq);
}
function clearStage(row) {
  const tabs = row.querySelector("[data-curriculum-homework-tabs]");
  const stage = row.querySelector("[data-curriculum-homework-stage]");
  if (tabs) tabs.replaceChildren();
  if (stage) stage.replaceChildren();
}
async function loadHomework(modal, row, planDay, sectionId, seq) {
  const q = new URLSearchParams({
    studentKey: studentKey(),
    planDay: String(planDay),
    section: sectionId
  });
  const { status, data, requestId } = await apiSend(`/eoschool/curriculum/homework?${q}`, {
    method: "GET"
  });
  if (seq !== loadSeq) return;
  if (status === 401 || status === 403) {
    if (mustLog) console.log("[curriculum-homework] hidden", { status, planDay, sectionId });
    return;
  }
  if (status < 200 || status >= 300) {
    showErrorModal({ message: data.message || "No se pudo abrir la hoja de tarea.", requestId });
    return;
  }
  if (!data.sheets?.length) {
    row.hidden = true;
    return;
  }
  row.hidden = false;
  paintHomework(modal, row, data, planDay, sectionId);
}
function paintHomework(modal, row, data, planDay, sectionId) {
  const tabs = row.querySelector("[data-curriculum-homework-tabs]");
  const stage = row.querySelector("[data-curriculum-homework-stage]");
  const tools = row.querySelector("[data-curriculum-homework-tools]");
  if (!tabs || !stage || !tools) return;
  bindTools(tools);
  tabs.replaceChildren();
  const inkBySheet = new Map(data.inks.map((ink) => [ink.index, ink.svg]));
  data.sheets.forEach((sheet, index) => {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "eoschool-homework__sheet-tab";
    button.dataset.homeworkSheetIndex = String(sheet.index);
    button.setAttribute("role", "tab");
    button.textContent = `Hoja ${sheet.index}`;
    button.addEventListener("click", () => {
      selectSheet(tabs, stage, data, sheet.index, inkBySheet.get(sheet.index) ?? "", planDay, sectionId);
    });
    if (index === 0) button.setAttribute("aria-selected", "true");
    tabs.append(button);
  });
  const first = data.sheets[0];
  if (first) selectSheet(tabs, stage, data, first.index, inkBySheet.get(first.index) ?? "", planDay, sectionId);
  modal.dataset.homeworkPlanDay = String(planDay);
  modal.dataset.homeworkSection = sectionId;
}
function bindTools(tools) {
  if (tools.dataset.bound === "true") return;
  tools.dataset.bound = "true";
  tools.querySelectorAll("[data-homework-tool]").forEach((button) => {
    button.addEventListener("click", () => {
      const tool = button.dataset.homeworkTool === "eraser" ? "eraser" : "pen";
      tools.dataset.tool = tool;
      tools.querySelectorAll("[data-homework-tool]").forEach((peer) => {
        peer.setAttribute("aria-pressed", peer === button ? "true" : "false");
      });
    });
  });
  if (!tools.dataset.tool) tools.dataset.tool = "pen";
}
function selectSheet(tabs, stage, data, index, ink, planDay, sectionId) {
  tabs.querySelectorAll("[data-homework-sheet-index]").forEach((button) => {
    const on = button.dataset.homeworkSheetIndex === String(index);
    button.setAttribute("aria-selected", on ? "true" : "false");
  });
  const sheet = data.sheets.find((item) => item.index === index);
  if (!sheet) return;
  mountCanvas(stage, sheet.backgroundSvg, pathsFromInk(ink), data.columns?.length ? data.columns : homeworkColumns(), {
    planDay,
    sectionId,
    sheet: index
  });
}
function mountCanvas(stage, background, paths, columns, target) {
  stage.replaceChildren();
  const fit = document.createElement("div");
  fit.className = "eoschool-homework__fit";
  fit.dataset.homeworkFit = "";
  const sheet = document.createElement("div");
  sheet.className = "eoschool-homework__sheet";
  sheet.dataset.homeworkSheet = "";
  const bg = document.createElement("div");
  bg.className = "eoschool-homework__bg";
  mountBackground(bg, background);
  const ink = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  ink.setAttribute("class", "eoschool-homework__ink");
  ink.setAttribute("viewBox", `0 0 ${HOMEWORK_PAGE_W} ${HOMEWORK_PAGE_H}`);
  ink.setAttribute("width", `${HOMEWORK_PAGE_W}mm`);
  ink.setAttribute("height", `${HOMEWORK_PAGE_H}mm`);
  ink.dataset.homeworkInk = "";
  sheet.append(bg, ink);
  fit.append(sheet);
  stage.append(fit);
  const state = { paths: paths.slice(), drawing: [], pointerId: -1 };
  paintInk(ink, state.paths);
  fitSheet(stage);
  window.requestAnimationFrame(() => fitSheet(stage));
  if (stage.dataset.fitBound !== "true") {
    stage.dataset.fitBound = "true";
    const watch = stage.parentElement ?? stage;
    window.addEventListener("resize", () => fitSheet(stage));
    if (typeof ResizeObserver !== "undefined") {
      const observer = new ResizeObserver(() => fitSheet(stage));
      observer.observe(watch);
    }
  }
  ink.addEventListener("pointerdown", (ev) => {
    if (!(ev instanceof PointerEvent)) return;
    ink.setPointerCapture(ev.pointerId);
    state.pointerId = ev.pointerId;
    state.drawing = [];
    takePoint(stage, ink, ev, state, columns, target);
  });
  ink.addEventListener("pointermove", (ev) => {
    if (!(ev instanceof PointerEvent) || ev.pointerId !== state.pointerId) return;
    takePoint(stage, ink, ev, state, columns, target);
  });
  const finish = (ev) => {
    if (ev.pointerId !== state.pointerId) return;
    state.pointerId = -1;
    commitDrawing(stage, ink, state, columns, target);
  };
  ink.addEventListener("pointerup", finish);
  ink.addEventListener("pointercancel", finish);
}
function mountBackground(host, svg) {
  const doc = new DOMParser().parseFromString(svg, "image/svg+xml");
  const root = doc.documentElement;
  if (root.nodeName.toLowerCase() !== "svg") return;
  root.querySelectorAll("script, foreignObject, iframe").forEach((node) => node.remove());
  root.setAttribute("width", `${HOMEWORK_PAGE_W}mm`);
  root.setAttribute("height", `${HOMEWORK_PAGE_H}mm`);
  host.replaceChildren(document.importNode(root, true));
}
function takePoint(stage, ink, ev, state, columns, target) {
  const point = eventToMm(ink, ev);
  const tool = stage.closest("[data-curriculum-homework]")?.querySelector("[data-curriculum-homework-tools]")?.dataset.tool;
  if (tool === "eraser") {
    if (!homeworkInkAllowed(point.x, point.y, columns)) return;
    const before = state.paths.length;
    state.paths = state.paths.filter((path) => !pathHits(path, point, ERASER_RADIUS));
    if (state.paths.length !== before) {
      paintInk(ink, state.paths);
      void saveInk(state.paths, target);
    }
    return;
  }
  state.drawing.push(point);
  paintInk(ink, state.paths, clipStroke(state.drawing, columns));
}
function commitDrawing(stage, ink, state, columns, target) {
  const tool = stage.closest("[data-curriculum-homework]")?.querySelector("[data-curriculum-homework-tools]")?.dataset.tool;
  if (tool !== "eraser") {
    for (const run of clipStroke(state.drawing, columns)) {
      state.paths.push({ d: pathFromPoints(run), width: INK_WIDTH, points: run });
    }
  }
  state.drawing = [];
  paintInk(ink, state.paths);
  void saveInk(state.paths, target);
}
function pathHits(path, point, radius) {
  return path.points.some((sample) => {
    const dx = sample.x - point.x;
    const dy = sample.y - point.y;
    return dx * dx + dy * dy <= radius * radius;
  });
}
function strokeColor(color) {
  const value = String(color || "").trim().toLowerCase();
  if (/^#[0-9a-f]{3}$/.test(value) || /^#[0-9a-f]{6}$/.test(value)) return value;
  return INK_FALLBACK;
}
function strokeOpacity(value) {
  const n = Number(value);
  if (!Number.isFinite(n)) return 1;
  return Math.min(1, Math.max(0.05, n));
}
function paintInk(ink, paths, live = []) {
  ink.replaceChildren();
  for (const path of paths) appendPath(ink, path.d, path.width, path.color, path.opacity);
  for (const run of live) appendPath(ink, pathFromPoints(run), INK_WIDTH);
}
function appendPath(ink, d, width, color, opacity) {
  const node = document.createElementNS("http://www.w3.org/2000/svg", "path");
  node.setAttribute("d", d);
  node.setAttribute("fill", "none");
  node.setAttribute("stroke", strokeColor(color));
  node.setAttribute("stroke-opacity", String(strokeOpacity(opacity)));
  node.setAttribute("stroke-width", String(width));
  node.setAttribute("stroke-linecap", "round");
  node.setAttribute("stroke-linejoin", "round");
  ink.append(node);
}
function eventToMm(ink, ev) {
  const rect = ink.getBoundingClientRect();
  const width = rect.width || 1;
  const height = rect.height || 1;
  return {
    x: (ev.clientX - rect.left) / width * HOMEWORK_PAGE_W,
    y: (ev.clientY - rect.top) / height * HOMEWORK_PAGE_H
  };
}
let saveTimer = 0;
let saveToken = 0;
function saveInk(paths, target) {
  window.clearTimeout(saveTimer);
  const token = ++saveToken;
  const svg = inkSvg(paths);
  saveTimer = window.setTimeout(() => {
    void putInk(svg, target, token);
  }, 400);
}
async function putInk(svg, target, token) {
  const { status, data, requestId } = await apiSend("/eoschool/curriculum/homework", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      studentKey: studentKey(),
      planDay: target.planDay,
      section: target.sectionId,
      sheet: target.sheet,
      svg
    })
  });
  if (token !== saveToken) return;
  if (mustLog) console.log("[curriculum-homework] save", { status, sheet: target.sheet, section: target.sectionId });
  if (status < 200 || status >= 300) {
    showErrorModal({ message: data.message || "No se pudo guardar el dibujo.", requestId });
  }
}
function fitSheet(stage) {
  const fit = stage.querySelector("[data-homework-fit]");
  const sheet = stage.querySelector("[data-homework-sheet]");
  if (!fit || !sheet) return;
  sheet.style.transform = "none";
  const naturalW = sheet.offsetWidth;
  const naturalH = sheet.offsetHeight;
  const box = stage.clientWidth;
  if (!naturalW || !naturalH || !box) return;
  const scale = Math.min(1, box / naturalW);
  sheet.style.transform = `scale(${scale})`;
  sheet.style.transformOrigin = "top left";
  const root = Number.parseFloat(getComputedStyle(document.documentElement).fontSize) || 16;
  fit.style.width = `${naturalW * scale / root}rem`;
  fit.style.height = `${naturalH * scale / root}rem`;
}
export {
  HOMEWORK_GUTTER,
  HOMEWORK_LAYER_IDS,
  HOMEWORK_MARGIN,
  HOMEWORK_PAGE_H,
  HOMEWORK_PAGE_W,
  clipStroke,
  emptyHomeworkLayers,
  fitSheet,
  homeworkColumns,
  homeworkInkAllowed,
  inkSvg,
  inkSvgFromLayers,
  printSvgDocument,
  layersFromInk,
  pathFromPoints,
  pathsFromInk,
  showCurriculumHomework
};
