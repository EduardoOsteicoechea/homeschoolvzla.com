import { shellReady } from "/js/app.js";
if (!(await shellReady)) await new Promise(() => {});
import { apiSend } from "/js/lib/api.js";
import { createChatTray } from "/js/lib/chat-tray.js";
import { isPlatformAdmin, refreshAuthSession } from "/js/lib/auth.js";
import { apiFail, requireService } from "/js/lib/productGate.js";
import { loadComparisonClass } from "/js/lib/eoschool-grade3-compare.js?v=6";
import { paintComparisonRow } from "/js/lib/eoschool-comparison-load.js?v=12";
import {
  blankSheetSVG,
  cropItem,
  itemIsAnswer,
  itemIsRead,
  PAGE_H,
  PAGE_W,
  placeItem,
  splitParagraphs,
  svgFromInk,
} from "/js/lib/v2-sheet.js";
import {
  dropV2Queue,
  listV2Queue,
  putV2Queue,
  readV2Item,
  v2DeviceId,
  v2DeviceLabel,
  v2ItemKey,
  writeV2Item,
} from "/js/lib/v2-store.js";

const SUBJECTS = [
  ["bib", "Biblia"],
  ["len", "Lenguaje"],
  ["ide", "Identidad"],
  ["cie", "Ciencias"],
  ["mat", "Matemática"],
  ["eng", "Inglés"],
  ["ia", "IA"],
];

const root = document.querySelector("[data-homework-task]");
const gate = root?.querySelector("[data-gate]");
const deviceId = v2DeviceId();
const deviceLabel = v2DeviceLabel();

const state = {
  students: [],
  days: [],
  studentKey: "",
  planDay: 0,
  section: "",
  sheet: 1,
  data: null,
  mode: "sheet",
  classAt: 0,
  askAt: 0,
  dictateAt: 0,
  tool: "draw",
  color: "#0b0b0c",
  stroke: 0.35,
  brush: "round",
  undo: [],
  pending: 0,
  saving: false,
  reviewView: false,
  trayOpen: false,
  fragments: null,
  chat: null,
};

let stage;
let fit;
let sheetEl;
let loader;
let inkRail;
let zoomRail;
let progressRail;
let pairRail;
let dictateRail;
let readPane;
let zoomPane;
let modal;
let modalTitle;
let modalBody;
let compareModal;
let fragTray;
let syncButton;
let clock;
let presenceTimer;
let flushTimer;

await requireService("homescool", { requireSubscription: true });
await refreshAuthSession();
if (!isPlatformAdmin()) {
  const status = root?.querySelector(".homework-task__status");
  if (status) status.hidden = true;
  if (gate instanceof HTMLElement) gate.hidden = false;
} else {
  if (gate) gate.remove();
  build();
  await boot();
}

function el(tag, attrs = {}, text) {
  const node = document.createElement(tag);
  for (const [key, value] of Object.entries(attrs)) {
    if (value == null || value === false) continue;
    if (key === "class") node.className = value;
    else if (key.startsWith("data-") || key.startsWith("aria-") || key === "role" || key === "type" || key === "title" || key === "id" || key === "hidden") {
      if (key === "hidden") node.hidden = Boolean(value);
      else node.setAttribute(key, value === true ? "" : String(value));
    } else node[key] = value;
  }
  if (text != null) node.append(document.createTextNode(text));
  return node;
}

function railButton(title, onClick, opts = {}) {
  const button = el("button", { type: "button", title, "aria-label": opts.label || title });
  if (opts.icon) button.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, opts.icon));
  else button.append(document.createTextNode(opts.mark || ""));
  if (opts.pressed !== undefined) button.setAttribute("aria-pressed", String(opts.pressed));
  if (opts.ink) button.dataset.ink = opts.ink;
  if (opts.className) button.classList.add(opts.className);
  button.disabled = Boolean(opts.disabled);
  button.addEventListener("click", onClick);
  return button;
}

function pencilControl() {
  const wrap = el("span", { class: "site-rail__pencil-wrap" });
  const pencil = railButton("Lápiz", () => setTool("draw"), {
    icon: "draw",
    className: "site-rail__pencil",
    pressed: state.tool === "draw",
  });
  const toErase = state.tool !== "erase";
  const nub = railButton(toErase ? "Borrador" : "Lápiz", (event) => {
    event.stopPropagation();
    setTool(toErase ? "erase" : "draw");
  }, {
    icon: toErase ? "ink_eraser" : "draw",
    className: "site-rail__pencil-nub",
    ink: toErase ? "erase" : "",
  });
  wrap.append(pencil, nub);
  return wrap;
}

function colorButton() {
  const button = railButton("Color del lápiz", openColorModal, {});
  const swatch = el("span", { class: "homework-task__swatch" });
  swatch.style.background = state.color;
  button.replaceChildren(swatch);
  return button;
}

function strokeButton() {
  const button = railButton(`Grosor ${state.stroke} mm`, openStrokeModal, {});
  const mark = el("span", { class: "homework-task__stroke" });
  mark.style.height = `${Math.max(0.125, state.stroke * 4)}rem`;
  button.replaceChildren(mark);
  return button;
}

function brushButton() {
  return railButton("Pincel", openBrushModal, { icon: "brush", pressed: state.brush !== "round" });
}

function build() {
  root.replaceChildren();
  stage = el("div", { class: "homework-task__stage" });
  fit = el("div", { class: "homework-task__fit" });
  sheetEl = el("div", { class: "homework-task__sheet v2-sheet" });
  fit.append(sheetEl);
  stage.append(fit);
  loader = el("div", { class: "homework-task__loading", role: "status", "aria-live": "polite", hidden: "" });
  loader.append(el("span", { class: "homework-task__spinner", "aria-hidden": "true" }), el("span", {}, "Cargando"));
  stage.append(loader);
  clock = el("p", { class: "homework-task__time", hidden: "" });
  const work = el("div", { class: "homework-task__work" });
  work.append(stage);
  root.append(work, clock);
  inkRail = el("aside", { class: "homework-ink-rail", "aria-label": "Dibujo y hojas" });
  zoomRail = el("aside", { class: "homework-zoom-rail", "aria-label": "Actividad" });
  progressRail = el("aside", { class: "homework-progress-rail", "aria-label": "Progreso" });
  pairRail = el("aside", { class: "homework-progress-rail homework-pair-rail", "aria-label": "Preguntas" });
  dictateRail = el("aside", { class: "homework-dictate-rail", "aria-label": "Dictado" });
  document.body.append(inkRail, zoomRail, progressRail, pairRail, dictateRail);
  readPane = el("div", { class: "homework-task__zoom homework-task__read", hidden: "", role: "region", "aria-label": "Clase inmersiva" });
  zoomPane = el("div", { class: "homework-task__zoom", hidden: "", role: "region", "aria-label": "Actividad inmersiva" });
  document.body.append(readPane, zoomPane);
  modal = dialogShell("v2-week-title", "Clases");
  compareModal = dialogShell("v2-compare-title", "Comparar");
  compareModal.querySelector(".homework-task__dialog")?.classList.add("homework-task__dialog--compare");
  fragTray = el("aside", { class: "v2-frag-tray", hidden: "", "aria-label": "Fragmentos" });
  root.append(fragTray);
  window.addEventListener("resize", fitSheet);
  window.addEventListener("online", () => { void flushQueue(); paintSync(); });
  window.addEventListener("offline", paintSync);
  document.addEventListener("fullscreenchange", paintRail);
  stage.addEventListener("pointerdown", onPanStart);
  presenceTimer = window.setInterval(() => { void reportPresence(); }, 8000);
  flushTimer = window.setInterval(() => { void flushQueue(); }, 4000);
}

function dialogShell(id, heading) {
  const host = el("div", { class: "homework-task__modal", hidden: "" });
  const dialog = el("div", { class: "homework-task__dialog", role: "dialog", "aria-modal": "true", "aria-labelledby": id });
  const head = el("div", { class: "homework-task__dialog-head" });
  const title = el("p", { class: "homework-task__dialog-title", id }, heading);
  const close = el("button", { type: "button", title: "Cerrar", "aria-label": "Cerrar" });
  close.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "close"));
  close.addEventListener("click", () => {
    host.hidden = true;
    paintRail();
  });
  head.append(title, close);
  const body = el("div", { class: "homework-task__weeks" });
  dialog.append(head, body);
  host.append(dialog);
  document.body.append(host);
  host._title = title;
  host._body = body;
  return host;
}

async function boot() {
  const students = await apiSend("/eoschool/curriculum/students");
  const days = await apiSend("/eoschool/curriculum/homework-v2");
  state.students = students.data?.students || [];
  state.days = days.data?.days || [];
  const q = new URLSearchParams(location.search);
  state.studentKey = q.get("studentKey") || state.students[0]?.studentKey || "";
  state.planDay = Number(q.get("planDay") || 0);
  state.section = q.get("section") || "";
  state.sheet = Number(q.get("sheet") || 1) || 1;
  if (state.planDay >= 56 && state.section && state.studentKey) await openClass();
  else openBoard();
  paintRail();
}

function rememberURL() {
  const q = new URLSearchParams();
  if (state.studentKey) q.set("studentKey", state.studentKey);
  if (state.planDay) q.set("planDay", String(state.planDay));
  if (state.section) q.set("section", state.section);
  if (state.sheet) q.set("sheet", String(state.sheet));
  history.replaceState(null, "", `${location.pathname}?${q}`);
}

function openBoard() {
  document.body.classList.add("homework-plan-sheet");
  if (inkRail) inkRail.hidden = true;
  modal.hidden = false;
  modal._title.textContent = "Clases";
  const body = modal._body;
  body.replaceChildren();
  const students = el("div", { class: "homework-task__weeks" });
  for (const row of state.students) {
    const button = el("button", { type: "button" }, row.displayName || row.studentKey);
    button.setAttribute("aria-pressed", String(row.studentKey === state.studentKey));
    button.addEventListener("click", () => {
      state.studentKey = row.studentKey;
      openBoard();
    });
    students.append(button);
  }
  body.append(el("p", {}, "Niño"), students);
  const weeks = el("div", { class: "homework-task__weeks" });
  const grouped = new Map();
  for (const day of state.days) {
    const week = Math.ceil(day / 5);
    if (!grouped.has(week)) grouped.set(week, []);
    grouped.get(week).push(day);
  }
  for (const [week, days] of grouped) {
    const wrap = el("div");
    wrap.append(el("p", {}, `Semana ${week}`));
    const row = el("div", { class: "homework-task__weeks" });
    for (const day of days) {
      const button = el("button", { type: "button" }, `Día ${day}`);
      button.setAttribute("aria-pressed", String(day === state.planDay));
      button.addEventListener("click", () => {
        state.planDay = day;
        void openDaySubjects();
      });
      row.append(button);
    }
    wrap.append(row);
    weeks.append(wrap);
  }
  body.append(weeks);
  paintRail();
}

async function openDaySubjects() {
  const res = await apiSend(`/eoschool/curriculum/homework-v2?planDay=${state.planDay}`);
  const body = modal._body;
  body.replaceChildren(el("p", {}, `Día ${state.planDay}`));
  const row = el("div", { class: "homework-task__weeks" });
  for (const section of res.data?.sections || []) {
    const label = SUBJECTS.find((item) => item[0] === section.id)?.[1] || section.id;
    const button = el("button", { type: "button" }, label);
    button.addEventListener("click", () => {
      state.section = section.id;
      state.sheet = 1;
      modal.hidden = true;
      document.body.classList.remove("homework-plan-sheet");
      if (inkRail) inkRail.hidden = false;
      void openClass();
    });
    row.append(button);
  }
  body.append(row);
}

async function openClass() {
  showLoader(true);
  rememberURL();
  const q = new URLSearchParams({ studentKey: state.studentKey, planDay: String(state.planDay), section: state.section });
  const res = await apiSend(`/eoschool/curriculum/homework-v2?${q}`);
  if (res.status !== 200) {
    apiFail(res.data?.message || "No se pudo abrir la clase.");
    showLoader(false);
    return;
  }
  state.data = res.data;
  if (!res.data.class) {
    showLoader(false);
    openBoard();
    modal._body.append(el("p", {}, res.data.message || "Este niño no tiene clase v2 asignada."));
    return;
  }
  await restoreWorks();
  await checkConflicts();
  paint();
  showLoader(false);
  void reportPresence();
  void reportAllFragments();
  paintRail();
}

async function restoreWorks() {
  const works = new Map((state.data.works || []).map((row) => [`${row.sheet}|${row.itemId}`, row]));
  for (const item of state.data.class.items || []) {
    const key = v2ItemKey(state.studentKey, state.planDay, state.section, item.sheet, item.id);
    const work = works.get(`${item.sheet}|${item.id}`);
    const local = await readV2Item(key);
    if (work?.svg) {
      if (!local?.svg || (local.rev || 0) <= (work.rev || 0)) await writeV2Item(key, { svg: work.svg, rev: work.rev || 0, score: work.score });
    }
  }
}

async function checkConflicts() {
  const works = new Map((state.data.works || []).map((row) => [`${row.sheet}|${row.itemId}`, row]));
  for (const item of state.data.class.items || []) {
    if (!itemIsAnswer(item.kind) || item.kind === "foto") continue;
    const key = v2ItemKey(state.studentKey, state.planDay, state.section, item.sheet, item.id);
    const local = await readV2Item(key);
    const work = works.get(`${item.sheet}|${item.id}`);
    if (local?.svg && work?.svg && local.svg !== work.svg) {
      await openConflict(item, local, work);
      return;
    }
  }
}

function openConflict(item, local, work) {
  return new Promise((resolve) => {
    const host = dialogShell("v2-conflict-title", "Dos copias");
    host.hidden = false;
    const row = el("div", { class: "v2-frag-compare" });
    row.append(previewBox("Este aparato", local.svg), previewBox("Servidor", work.svg));
    const keepLocal = el("button", { type: "button" }, "Quedarme con este aparato");
    const keepServer = el("button", { type: "button" }, "Quedarme con el servidor");
    keepLocal.addEventListener("click", async () => {
      host.remove();
      await saveItem(item, local.svg, true);
      resolve();
    });
    keepServer.addEventListener("click", async () => {
      const key = v2ItemKey(state.studentKey, state.planDay, state.section, item.sheet, item.id);
      await writeV2Item(key, { svg: work.svg, rev: work.rev || 0 });
      host.remove();
      resolve();
    });
    host._body.replaceChildren(el("p", {}, `El fragmento ${item.id} no coincide.`), row, keepLocal, keepServer);
  });
}

function previewBox(title, svg) {
  const box = el("div", { class: "v2-frag-preview" });
  box.append(el("p", {}, title));
  const ink = el("div", { class: "v2-item__svg" });
  ink.innerHTML = svg || "";
  box.append(ink);
  return box;
}

function showLoader(on) {
  if (loader) loader.hidden = !on;
}

function currentPage() {
  const sheets = state.data?.class?.sheets || [];
  return sheets.find((row) => row.index === state.sheet) || sheets[0];
}

function pageItems() {
  const page = currentPage();
  return (state.data?.class?.items || []).filter((item) => item.sheet === (page?.index || 1));
}

function classUnits() {
  return pageItems().filter((item) => itemIsRead(item.kind) || item.read);
}

function askUnits() {
  return pageItems().filter((item) => itemIsAnswer(item.kind) && item.kind !== "foto");
}

function dictateUnits() {
  const items = pageItems().filter((item) => item.kind === "dictado");
  const out = [];
  for (const item of items) {
    const parts = splitParagraphs(item.text);
    if (!parts.length) out.push({ item, text: item.text || "", n: out.length + 1 });
    else parts.forEach((text) => out.push({ item, text, n: out.length + 1 }));
  }
  return out;
}

function isDictatePage() {
  return pageItems().some((item) => item.kind === "dictado" || item.kind === "dictado-respuesta");
}

async function paint() {
  if (!state.data?.class) return;
  const page = currentPage();
  sheetEl.replaceChildren();
  sheetEl.classList.add("v2-sheet");
  sheetEl.appendChild(blankSheetSVG(page?.header || "", false));
  const works = new Map((state.data.works || []).map((row) => [`${row.sheet}|${row.itemId}`, row]));
  for (const item of pageItems()) {
    const key = v2ItemKey(state.studentKey, state.planDay, state.section, item.sheet, item.id);
    const local = await readV2Item(key);
    const work = works.get(`${item.sheet}|${item.id}`);
    placeItem(sheetEl, item, {
      svg: local?.svg || work?.svg,
      score: work?.score ?? local?.score,
      photoUrl: item.kind === "foto"
        ? `/api/eoschool/curriculum/homework-v2/photo?studentKey=${encodeURIComponent(state.studentKey)}&planDay=${state.planDay}&section=${state.section}&sheet=${item.sheet}&item=${item.id}`
        : "",
      ink: state.data.access?.guardar !== false && state.tool !== "pan",
      tool: () => state.tool,
      color: () => state.color,
      stroke: () => state.stroke,
      draw: state.data.access?.guardar === false ? null : (svg, row) => void onInkDone(row, svg),
      onPhoto: state.data.access?.guardar === false ? null : (row, file) => void savePhoto(row, file),
    });
  }
  fitSheet();
  paintModes();
}

function fitSheet() {
  if (!stage || !fit) return;
  const box = stage.getBoundingClientRect();
  const scale = Math.min(box.width / (66 * 16), box.height / (51 * 16)) || 1;
  fit.style.transform = `scale(${scale})`;
  fit.dataset.scaled = "";
  const rootSize = Number.parseFloat(getComputedStyle(document.documentElement).fontSize) || 16;
  const w = 66 * rootSize * scale;
  const h = 51 * rootSize * scale;
  fit.style.left = `${Math.max(0, (box.width - w) / 2)}px`;
  fit.style.top = `${Math.max(0, (box.height - h) / 2)}px`;
}

async function onInkDone(item, svg) {
  const raw = svgFromInk(svg, item);
  state.undo.push({ id: item.id, svg: raw });
  await saveItem(item, raw, false);
  paintRail();
}

async function saveItem(item, svg, force) {
  if (state.data?.access?.guardar === false) return;
  const key = v2ItemKey(state.studentKey, state.planDay, state.section, item.sheet, item.id);
  const prev = await readV2Item(key);
  const rev = (prev?.rev || 0) + 1;
  await writeV2Item(key, { svg, rev, score: prev?.score });
  const body = {
    studentKey: state.studentKey, planDay: state.planDay, section: state.section,
    sheet: item.sheet, itemId: item.id, kind: item.kind, pairId: item.pairId || "",
    x: item.x, y: item.y, w: item.w, h: item.h, svg, rev: force ? 0 : (prev?.rev || 0),
  };
  state.saving = true;
  paintSync();
  const res = await apiSend("/eoschool/curriculum/homework-v2/item", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  state.saving = false;
  if (res.status === 200) {
    await dropV2Queue(key);
    if (res.data?.item?.rev) await writeV2Item(key, { svg, rev: res.data.item.rev, score: prev?.score });
  } else {
    await putV2Queue(key, { ...body, key, fragmentId: item.id, queued: true });
  }
  await reportFragment(item, svg, res.status !== 200);
  await refreshPending();
  paintSync();
}

async function refreshPending() {
  const rows = await listV2Queue();
  state.pending = rows.filter((row) => row.studentKey === state.studentKey && row.planDay === state.planDay && row.section === state.section).length;
}

async function flushQueue() {
  const rows = await listV2Queue();
  for (const row of rows) {
    const res = await apiSend("/eoschool/curriculum/homework-v2/item", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        studentKey: row.studentKey, planDay: row.planDay, section: row.section,
        sheet: row.sheet, itemId: row.itemId, kind: row.kind, pairId: row.pairId || "",
        x: row.x, y: row.y, w: row.w, h: row.h, svg: row.svg, rev: 0,
      }),
    });
    if (res.status === 200) await dropV2Queue(row.key);
    else break;
  }
  await refreshPending();
  paintSync();
}

async function savePhoto(item, file) {
  const body = new FormData();
  body.set("studentKey", state.studentKey);
  body.set("planDay", String(state.planDay));
  body.set("section", state.section);
  body.set("sheet", String(item.sheet));
  body.set("item", item.id);
  body.set("image", file);
  const res = await apiSend("/eoschool/curriculum/homework-v2/photo", { method: "POST", body });
  if (res.status !== 200) apiFail(res.data?.message || "No se guardó la foto.");
  else await openClass();
}

async function reviewItem(item) {
  if (state.data?.access?.revision === false) return;
  const promptItem = (state.data.class.items || []).find((row) => row.id === item.pairId) || item;
  const blob = await cropItem(sheetEl, item);
  const body = new FormData();
  body.set("studentKey", state.studentKey);
  body.set("planDay", String(state.planDay));
  body.set("section", state.section);
  body.set("sheet", String(item.sheet));
  body.set("item", item.id);
  body.set("prompt", promptItem.text || promptItem.id);
  body.set("image", blob, "item.png");
  showLoader(true);
  const res = await apiSend("/eoschool/curriculum/homework-v2/review-item", { method: "POST", body, timeoutMs: 120000 });
  showLoader(false);
  if (res.status !== 200) {
    apiFail(res.data?.message || "No se revisó el ítem.");
    return;
  }
  state.reviewView = true;
  await openClass();
  showScore(res.data);
}

async function reviewAll() {
  const items = askUnits();
  for (const item of items) await reviewItem(item);
}

function showScore(data) {
  const host = dialogShell("v2-score-title", "Revisión");
  host.hidden = false;
  const avg = state.data?.score?.average;
  host._body.replaceChildren(
    el("p", { class: "homework-task__report-score" }, avg == null ? "Sin promedio" : String(avg)),
    el("p", {}, data?.item?.narration || data?.narration || "Revisión guardada."),
  );
}

function setTool(tool) {
  state.tool = tool;
  paintRail();
  void paint();
}

function setMode(mode) {
  state.mode = mode;
  if (mode === "class") state.classAt = 0;
  if (mode === "activity") state.askAt = 0;
  if (mode === "pair") {
    state.classAt = 0;
    state.askAt = 0;
  }
  if (mode === "dictate") state.dictateAt = 0;
  paintModes();
  paintRail();
}

function paintModes() {
  const classOn = state.mode === "class" || state.mode === "pair";
  const askOn = state.mode === "activity" || state.mode === "pair" || state.mode === "dictate";
  const dictateOn = state.mode === "dictate" || (askOn && isDictatePage());
  document.body.classList.toggle("homework-progress-rail-on", classOn || askOn);
  document.body.classList.toggle("homework-zoom-rail-on", askOn);
  document.body.classList.toggle("homework-pair-rail-on", state.mode === "pair");
  document.body.classList.toggle("homework-dictate-rail-on", dictateOn && state.data?.access?.dictado !== false);
  readPane.hidden = !classOn;
  zoomPane.hidden = !askOn;
  readPane.classList.toggle("homework-task--pair", state.mode === "pair");
  zoomPane.classList.toggle("homework-task--pair", state.mode === "pair");
  if (classOn) paintRead();
  if (askOn) paintAsk();
  paintProgress();
  paintDictateRail();
  paintZoomRail();
}

function paintRead() {
  const units = classUnits();
  const item = units[state.classAt] || units[0];
  readPane.replaceChildren();
  const card = el("div", { class: "homework-task__read-card" });
  if (item?.svg) {
    const wrap = el("div", { class: "v2-item__svg" });
    wrap.innerHTML = item.svg;
    card.append(wrap);
  } else {
    card.append(el("p", {}, item?.text || "Esta hoja no tiene clase para leer."));
  }
  if (state.data?.access?.audio) {
    const speak = railButton("Leer", () => void playSpeak(item?.text || ""), { icon: "volume_up" });
    card.append(speak);
  }
  readPane.append(card);
}

function paintAsk() {
  const units = askUnits();
  const item = units[state.askAt] || units[0];
  zoomPane.replaceChildren();
  if (!item) {
    zoomPane.append(el("p", {}, "Esta hoja no tiene preguntas."));
    return;
  }
  const prompt = (state.data.class.items || []).find((row) => row.id === item.pairId);
  const card = el("div", { class: "v2-ask-card" });
  if (prompt?.text) card.append(el("p", {}, prompt.text));
  const box = el("div", { class: "v2-sheet v2-sheet--mini" });
  const clone = { ...item, x: 6, y: 14, w: Math.min(item.w, PAGE_W - 12), h: Math.min(item.h, PAGE_H - 20) };
  box.appendChild(blankSheetSVG("", false));
  void readV2Item(v2ItemKey(state.studentKey, state.planDay, state.section, item.sheet, item.id)).then((local) => {
    placeItem(box, clone, {
      svg: local?.svg,
      ink: state.data.access?.guardar !== false,
      tool: () => state.tool,
      color: () => state.color,
      stroke: () => state.stroke,
      draw: (svg, row) => void onInkDone(item, svg),
    });
  });
  card.append(box);
  zoomPane.append(card);
}

function paintProgress() {
  const classOn = state.mode === "class" || state.mode === "pair";
  const askOn = state.mode === "activity" || state.mode === "pair";
  fillProgress(progressRail, classOn ? classUnits() : askOn ? askUnits() : [], classOn ? state.classAt : state.askAt, (index) => {
    if (classOn) state.classAt = index;
    else state.askAt = index;
    paintModes();
  }, () => {
    if (classOn) state.classAt = Math.max(0, state.classAt - 1);
    else state.askAt = Math.max(0, state.askAt - 1);
    paintModes();
  }, () => {
    if (classOn) state.classAt = Math.min(classUnits().length - 1, state.classAt + 1);
    else state.askAt = Math.min(askUnits().length - 1, state.askAt + 1);
    paintModes();
  });
  fillProgress(pairRail, state.mode === "pair" ? askUnits() : [], state.askAt, (index) => {
    state.askAt = index;
    paintModes();
  }, () => {
    state.askAt = Math.max(0, state.askAt - 1);
    paintModes();
  }, () => {
    state.askAt = Math.min(askUnits().length - 1, state.askAt + 1);
    paintModes();
  });
}

function fillProgress(rail, units, at, onPick, onPrev, onNext) {
  if (!rail) return;
  rail.replaceChildren();
  const dots = el("div", { class: "homework-progress-rail__dots homework-task__zoom-dots" });
  units.forEach((unit, index) => {
    const button = el("button", { type: "button", class: "homework-task__zoom-dot", title: String(index + 1) }, String(index + 1));
    if (index === at) button.setAttribute("aria-current", "true");
    button.addEventListener("click", () => onPick(index));
    dots.append(button);
  });
  const nav = el("div", { class: "homework-progress-rail__nav" });
  const prev = railButton("Anterior", onPrev, { icon: "expand_less" });
  const next = railButton("Siguiente", onNext, { icon: "expand_more" });
  nav.append(prev, next);
  rail.append(dots, nav);
}

function paintDictateRail() {
  if (!dictateRail) return;
  dictateRail.replaceChildren();
  const units = dictateUnits();
  const list = el("div", { class: "homework-dictate-rail__list" });
  const canVoice = state.data?.access?.dictado !== false && state.data?.access?.audio !== false;
  units.forEach((unit, index) => {
    const row = el("div", { class: "homework-dictate-rail__row" });
    row.append(el("span", { class: "homework-dictate-rail__n" }, String(unit.n)));
    if (canVoice) {
      const speak = railButton("Leer el párrafo", () => {
        state.dictateAt = index;
        void playSpeak(unit.text);
      }, { icon: "volume_up" });
      row.append(speak);
    }
    if (state.data?.access?.dictado !== false && state.data?.access?.revision !== false) {
      const answer = pageItems().find((item) => item.kind === "dictado-respuesta");
      const check = railButton("Revisar este párrafo", () => { if (answer) void reviewItem(answer); }, { icon: "fact_check" });
      row.append(check);
    }
    list.append(row);
  });
  dictateRail.append(list);
}

function paintZoomRail() {
  if (!zoomRail) return;
  const tools = el("div", { class: "homework-task__zoom-tools" });
  tools.append(
    pencilControl(),
    colorButton(),
    railButton("Goma", () => setTool("erase"), { icon: "ink_eraser", ink: "erase", pressed: state.tool === "erase" }),
    brushButton(),
    strokeButton(),
    railButton("Deshacer", undoLast, { icon: "undo", disabled: state.undo.length === 0 }),
  );
  if (isDictatePage() && state.data?.access?.dictado !== false) {
    tools.append(railButton("Revisar el dictado", () => {
      const answer = pageItems().find((item) => item.kind === "dictado-respuesta");
      if (answer) void reviewItem(answer);
    }, { icon: "fact_check" }));
  } else {
    tools.append(railButton("Revisar", () => {
      const item = askUnits()[state.askAt];
      if (item) void reviewItem(item);
    }, { icon: "fact_check", disabled: state.data?.access?.revision === false }));
    if (state.mode === "pair" && state.data?.access?.chat) {
      tools.append(railButton("Chat", toggleChat, { icon: "forum", pressed: Boolean(state.chat?.isOpen?.()) }));
    }
  }
  zoomRail.replaceChildren(tools);
}

function undoLast() {
  const last = state.undo.pop();
  if (!last) return;
  const item = (state.data.class.items || []).find((row) => row.id === last.id);
  const box = sheetEl.querySelector(`[data-item="${CSS.escape(last.id)}"] .v2-item__ink`);
  if (box) {
    const paths = box.querySelectorAll("path");
    paths[paths.length - 1]?.remove();
    if (item) void saveItem(item, svgFromInk(box, item), false);
  }
  paintRail();
}

function toggleChat() {
  if (!state.chat) {
    state.chat = createChatTray(() => state.chat.close(), { immerse: true });
    document.body.append(state.chat.tray);
  }
  if (state.chat.isOpen()) state.chat.close();
  else state.chat.open();
  paintZoomRail();
}

function paintRail() {
  paintSheetRail();
  paintDrawRail();
  const rail = document.querySelector("[data-site-rail-tools]");
  if (!rail) return;
  const fullscreen = railButton(document.fullscreenElement ? "Salir de pantalla completa" : "Pantalla completa", toggleFullscreen, {
    icon: document.fullscreenElement ? "fullscreen_exit" : "fullscreen",
    pressed: Boolean(document.fullscreenElement),
  });
  const nodes = [
    fullscreen,
    railButton("Fragmentos", toggleTray, { icon: "view_agenda", pressed: state.trayOpen }),
  ];
  if (!document.body.classList.contains("homework-plan-sheet")) {
    nodes.push(railButton("Imprimir", () => window.print(), { icon: "print" }));
    if (state.planDay && state.section) {
      nodes.push(railButton("Criterios generales", () => { void openGeneralCriteria(); }, { icon: "rule" }));
      nodes.push(paintSync());
      nodes.push(railButton("Subir", () => { void confirmUpload(); }, { icon: "cloud_upload" }));
    }
    if (state.reviewView) {
      nodes.push(railButton("Tarea del niño", () => {
        state.reviewView = false;
        paintRail();
      }, { icon: "draw" }));
    }
  }
  rail.replaceChildren(...nodes);
}

function paintSheetRail() {
  const dock = document.querySelector("[data-site-rail-dock]");
  if (!dock) return;
  if (document.body.classList.contains("homework-plan-sheet")) {
    dock.replaceChildren();
    return;
  }
  const nodes = [];
  if (state.planDay && state.section) {
    nodes.push(railButton("Criterios de esta clase", () => { void openClassCriteria(); }, { icon: "smart_toy" }));
  }
  nodes.push(
    railButton("Clases", openBoard, { icon: "calendar_view_week", className: "site-rail__classes", pressed: !modal.hidden }),
    railButton("Comparación", () => { void openCompare(); }, { icon: "compare", pressed: !compareModal.hidden }),
  );
  dock.replaceChildren(...nodes);
  if (state.data?.class) {
    const button = el("button", {
      type: "button",
      class: "site-rail__review",
      title: "revisar",
      "aria-label": "revisar",
    });
    button.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "fact_check"));
    button.disabled = state.data.access?.revision === false;
    button.addEventListener("click", () => { void reviewAll(); });
    dock.append(button);
  }
}

function paintDrawRail() {
  if (!inkRail) return;
  if (document.body.classList.contains("homework-plan-sheet")) {
    inkRail.replaceChildren();
    inkRail.hidden = true;
    return;
  }
  inkRail.hidden = false;
  const readable = classUnits().length > 0;
  const asking = askUnits().length > 0;
  const modes = el("div", { class: "homework-ink-rail__modes", role: "group", "aria-label": "Modo de la clase" });
  modes.append(
    railButton("Clase inmersiva", () => setMode("class"), { icon: "auto_stories", pressed: state.mode === "class", disabled: !readable }),
    railButton("Par inmersivo", () => setMode("pair"), { icon: "vertical_split", pressed: state.mode === "pair", disabled: !readable || !asking }),
    railButton("Actividad inmersiva", () => setMode(isDictatePage() ? "dictate" : "activity"), {
      icon: "quiz",
      pressed: state.mode === "activity" || state.mode === "dictate",
      disabled: !asking && !isDictatePage(),
    }),
    railButton("Hoja", () => setMode("sheet"), { icon: "description", pressed: state.mode === "sheet" }),
  );
  const tools = el("div", { class: "homework-ink-rail__tools" });
  tools.append(
    railButton("Mover", () => setTool("pan"), { icon: "pan_tool", pressed: state.tool === "pan" }),
    pencilControl(),
    colorButton(),
    railButton("Goma", () => setTool("erase"), { icon: "ink_eraser", ink: "erase", pressed: state.tool === "erase" }),
    brushButton(),
    strokeButton(),
  );
  const sheets = el("div", { class: "homework-ink-rail__sheets", role: "group", "aria-label": "Hojas" });
  for (const page of state.data?.class?.sheets || []) {
    sheets.append(railButton(`Hoja ${page.index}`, () => {
      state.sheet = page.index;
      state.mode = "sheet";
      rememberURL();
      void paint();
      paintRail();
    }, { mark: `h${page.index}`, pressed: state.sheet === page.index }));
  }
  inkRail.replaceChildren(modes, tools, sheets);
}

function paintSync() {
  if (!syncButton) {
    syncButton = railButton("Sincronización", openSaveProgress, { icon: "cloud", className: "homework-task__sync" });
  }
  const icon = syncButton.querySelector(".material-symbols-outlined");
  if (!navigator.onLine) {
    if (icon) icon.textContent = "cloud_off";
    syncButton.dataset.sync = "off";
  } else if (state.saving || state.pending) {
    if (icon) icon.textContent = "cloud_sync";
    syncButton.dataset.sync = "busy";
  } else {
    if (icon) icon.textContent = "cloud_done";
    syncButton.dataset.sync = "live";
  }
  if (state.pending) syncButton.dataset.count = String(state.pending);
  else delete syncButton.dataset.count;
  syncButton.title = state.pending ? `Sincronización, ${state.pending} pendientes` : "Sincronización";
  return syncButton;
}

function toggleFullscreen() {
  if (document.fullscreenElement) void document.exitFullscreen();
  else void document.documentElement.requestFullscreen();
}

function openColorModal() {
  const host = dialogShell("v2-color-title", "Color del lápiz");
  host.hidden = false;
  const input = el("input", { type: "color", value: state.color });
  input.addEventListener("input", () => {
    state.color = input.value;
    paintRail();
  });
  host._body.replaceChildren(input);
}

function openStrokeModal() {
  const host = dialogShell("v2-stroke-title", "Grosor");
  host.hidden = false;
  const input = el("input", { type: "range", min: "0.05", max: "1", step: "0.01", value: String(state.stroke) });
  input.addEventListener("input", () => {
    state.stroke = Number(input.value);
    paintRail();
  });
  host._body.replaceChildren(input);
}

function openBrushModal() {
  const host = dialogShell("v2-brush-title", "Pincel");
  host.hidden = false;
  const row = el("div", { class: "homework-task__weeks" });
  for (const brush of ["round", "square"]) {
    const button = el("button", { type: "button" }, brush === "round" ? "Redondo" : "Cuadrado");
    button.addEventListener("click", () => {
      state.brush = brush;
      host.hidden = true;
      paintRail();
    });
    row.append(button);
  }
  host._body.replaceChildren(row);
}

async function openGeneralCriteria() {
  const host = dialogShell("v2-general-title", "Criterios generales");
  host.hidden = false;
  const res = await apiSend("/eoschool/curriculum/review-criteria");
  const doc = res.data || {};
  const global = el("ol", { class: "agent-criteria" });
  for (const line of doc.global || []) global.append(el("li", {}, line));
  const section = el("ol", { class: "agent-criteria" });
  for (const line of doc.sections?.[state.section] || []) section.append(el("li", {}, line));
  host._body.replaceChildren(el("p", {}, "Todas las materias"), global, el("p", {}, SUBJECTS.find((row) => row[0] === state.section)?.[1] || state.section), section);
}

async function openClassCriteria() {
  const host = dialogShell("v2-class-title", "Criterios de esta clase");
  host.hidden = false;
  const res = await apiSend(`/eoschool/curriculum/review-class-criteria?day=${state.planDay}&section=${encodeURIComponent(state.section)}`);
  const list = el("ol", { class: "agent-criteria" });
  for (const line of res.data?.lines || []) list.append(el("li", {}, line));
  host._body.replaceChildren(list);
}

async function openCompare() {
  compareModal.hidden = false;
  compareModal._title.textContent = state.planDay ? `Día ${state.planDay}` : "Comparar";
  compareModal._body.replaceChildren(el("p", {}, "Cargando…"));
  paintRail();
  if (!state.planDay || !state.section) {
    compareModal._body.replaceChildren(el("p", {}, "Abre una clase primero."));
    return;
  }
  try {
    const row = await loadComparisonClass(state.planDay, state.section);
    const places = Array.isArray(row?.places) ? row.places : [];
    if (!row || !places.length) {
      compareModal._body.replaceChildren(el("p", {}, "Sin comparación para esta clase."));
      return;
    }
    compareModal._body.replaceChildren();
    paintComparisonRow(compareModal._body, row);
  } catch {
    compareModal._body.replaceChildren(el("p", {}, "No se pudo cargar la comparación."));
  }
}

async function openSaveProgress() {
  const host = dialogShell("v2-save-title", "Progreso de guardado");
  host.hidden = false;
  const rows = await listV2Queue();
  const mine = rows.filter((row) => row.studentKey === state.studentKey && row.planDay === state.planDay && row.section === state.section);
  if (!mine.length) host._body.replaceChildren(el("p", {}, "Nada pendiente."));
  else {
    const list = el("ol");
    for (const row of mine) list.append(el("li", {}, row.itemId || row.fragmentId));
    host._body.replaceChildren(list);
  }
}

async function confirmUpload() {
  const host = dialogShell("v2-upload-title", "Subir");
  host.hidden = false;
  const rows = await listV2Queue();
  const mine = rows.filter((row) => row.studentKey === state.studentKey);
  const go = el("button", { type: "button" }, "Subir ahora");
  go.addEventListener("click", async () => {
    await flushQueue();
    host.hidden = true;
  });
  host._body.replaceChildren(el("p", {}, mine.length ? `${mine.length} fragmentos en cola.` : "No hay nada por subir."), go);
}

async function playSpeak(text) {
  if (state.data?.access?.audio === false) return;
  const said = String(text || "").trim();
  if (!said) return;
  const res = await apiSend("/chat/speak", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ text: said.slice(0, 4000) }),
  });
  if (res.status !== 200 || !res.data?.audio) {
    apiFail(res.data?.message || "No se pudo leer en voz.");
    return;
  }
  const audio = new Audio(`data:${res.data.mime || "audio/mpeg"};base64,${res.data.audio}`);
  void audio.play();
}

let pan = null;
function onPanStart(event) {
  if (state.tool !== "pan") return;
  pan = { x: event.clientX, y: event.clientY, left: Number.parseFloat(fit.style.left) || 0, top: Number.parseFloat(fit.style.top) || 0 };
  stage.setPointerCapture(event.pointerId);
  stage.addEventListener("pointermove", onPanMove);
  stage.addEventListener("pointerup", onPanEnd);
}

function onPanMove(event) {
  if (!pan) return;
  fit.style.left = `${pan.left + event.clientX - pan.x}px`;
  fit.style.top = `${pan.top + event.clientY - pan.y}px`;
}

function onPanEnd() {
  pan = null;
  stage.removeEventListener("pointermove", onPanMove);
  stage.removeEventListener("pointerup", onPanEnd);
}

async function reportPresence() {
  if (!state.studentKey || !state.planDay || !state.section) return;
  await apiSend("/eoschool/curriculum/homework-v2/presence", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      studentKey: state.studentKey,
      planDay: state.planDay,
      section: state.section,
      deviceId,
      label: deviceLabel,
    }),
  });
}

async function reportFragment(item, svg, queued) {
  await apiSend("/eoschool/curriculum/homework-v2/fragment", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      studentKey: state.studentKey,
      planDay: state.planDay,
      section: state.section,
      deviceId,
      fragmentId: item.id,
      sheet: item.sheet,
      svg: svg || "",
      queued: Boolean(queued),
    }),
  });
}

async function reportAllFragments() {
  for (const item of state.data?.class?.items || []) {
    const local = await readV2Item(v2ItemKey(state.studentKey, state.planDay, state.section, item.sheet, item.id));
    await reportFragment(item, local?.svg || "", false);
  }
}

async function toggleTray() {
  state.trayOpen = !state.trayOpen;
  fragTray.hidden = !state.trayOpen;
  if (state.trayOpen) await paintTray();
  paintRail();
}

async function paintTray() {
  const q = new URLSearchParams({
    studentKey: state.studentKey,
    planDay: String(state.planDay),
    section: state.section,
  });
  const res = await apiSend(`/eoschool/curriculum/homework-v2/fragments?${q}`);
  state.fragments = res.data;
  fragTray.replaceChildren(el("p", { class: "v2-frag-tray__title" }, "Fragmentos"));
  const groups = res.data?.groups || [];
  if (!groups.length) {
    fragTray.append(el("p", {}, "Todavía no hay copias de fragmentos."));
    return;
  }
  for (const group of groups) {
    const block = el("section", { class: "v2-frag-group" });
    block.append(el("h2", {}, group.fragmentId));
    for (const copy of group.copies || []) {
      const card = el("article", { class: "v2-frag-copy" });
      card.append(el("p", {}, `${copy.label || copy.deviceId} · rev ${copy.rev || 0}${copy.queued ? " · en cola" : ""}`));
      const preview = el("div", { class: "v2-frag-preview" });
      preview.innerHTML = copy.svg || "";
      card.append(preview);
      const setBtn = el("button", { type: "button" }, "Setear");
      setBtn.addEventListener("click", () => void setFragment(group.fragmentId, copy.deviceId));
      const cmp = el("button", { type: "button" }, "Previsualizar comparación");
      cmp.addEventListener("click", () => previewCompare(group, copy));
      card.append(setBtn, cmp);
      if (copy.queued) card.append(el("p", {}, "Cola: este fragmento todavía no se guardó."));
      block.append(card);
    }
    fragTray.append(block);
  }
}

function previewCompare(group, copy) {
  const host = dialogShell("v2-frag-cmp-title", "Comparar fragmento");
  host.hidden = false;
  const canonical = group.canonicalSvg || "";
  const row = el("div", { class: "v2-frag-compare" });
  row.append(previewBox("Copia del niño", canonical), previewBox(copy.label || copy.deviceId, copy.svg || ""));
  host._body.replaceChildren(el("p", {}, group.fragmentId), row);
}

async function setFragment(fragmentId, fromDevice) {
  const res = await apiSend("/eoschool/curriculum/homework-v2/fragment/set", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      studentKey: state.studentKey,
      planDay: state.planDay,
      section: state.section,
      fragmentId,
      deviceId: fromDevice,
    }),
  });
  if (res.status !== 200) {
    apiFail(res.data?.message || "No se pudo setear el fragmento.");
    return;
  }
  await openClass();
  if (state.trayOpen) await paintTray();
}
