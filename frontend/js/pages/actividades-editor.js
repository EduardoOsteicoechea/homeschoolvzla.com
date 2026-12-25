import { shellReady } from "/js/app.js?v=2";
import { currentSession } from "/js/lib/auth.js";
import { apiBinary, apiSend, refreshSession, sendKeepalive } from "/js/lib/api.js";
import { createChatTray } from "/js/lib/chat-tray.js";
import { showErrorModal } from "/js/lib/error-modal.js";
import { clasesPath, routeStudentKey, routeTail } from "/js/lib/routes.js";
import {
  HOMEWORK_LAYER_IDS,
  HOMEWORK_PAGE_H,
  HOMEWORK_PAGE_W,
  brushShapes,
  clipStroke,
  emptyHomeworkLayers,
  homeworkInkAllowed,
  inkSvgFromLayers,
  layersFromInk,
  printSvgDocument,
  pathFromPoints,
  simplifyPoints,
  smoothD,
} from "/js/lib/eoschool-homework-sheet.js?v=46";
import { getCurriculumTreat, rememberTreats, rememberedTreats, treatText } from "/js/lib/eoschool-curriculum-treats.js";
import {
  curriculumActivityPhotoURL,
  deleteCurriculumActivityPhoto,
  uploadCurriculumActivityPhoto,
} from "/js/lib/eoschool-curriculum-api.js";
import { loadComparisonClass } from "/js/lib/eoschool-grade3-compare.js?v=7";
import { paintComparisonRow } from "/js/lib/eoschool-comparison-load.js?v=13";
import {
  absorbLegacyInk,
  ackOutbox,
  clearSection,
  compactOutboxBody,
  homeworkInkBody,
  homeworkInkKey,
  homeworkSheetKey,
  loadSection,
  pendingOutbox,
  persistHomeworkStore,
  listDayInk,
  readInk,
  uploadOutbox,
  replaceOutboxBody,
  saveInk,
  writeInk,
  stopOutbox,
  writeOpenSheet,
  writePayload,
} from "/js/lib/homework-store.js";

const STROKE_MIN = 0.05;
const STROKE_MAX = 1;
const INK_COLOR = "#444";
const INK_COLOR_KEY = "hs-ink-color";
const STROKE_KEY = "hs-stroke-at";
const BRUSH_KEY = "hs-brush";
const BRUSHES = [
  ["grafito", "Grafito", "edit"],
  ["aspersor", "Aspersor", "blur_on"],
  ["pincel", "Pincel", "brush"],
  ["pluma", "Pluma", "ink_pen"],
];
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
const INK_COLORS = paletteColors();

function storedInkColor() {
  try {
    const raw = String(localStorage.getItem(INK_COLOR_KEY) || "").trim().toLowerCase();
    if (/^#[0-9a-f]{6}$/.test(raw)) return raw;
  } catch {
    /* a blocked store keeps the default gray */
  }
  return INK_COLOR;
}

function rememberInkColor() {
  try {
    localStorage.setItem(INK_COLOR_KEY, state.inkColor);
  } catch {
    /* the color still applies for this visit */
  }
}

function storedStrokeMm() {
  try {
    const raw = localStorage.getItem(STROKE_KEY);
    const mm = Number(raw);
    if (mm >= STROKE_MIN && mm <= STROKE_MAX) return Math.round(mm * 100) / 100;
  } catch {
    /* a blocked store keeps the default thickness */
  }
  return 0.125;
}

function rememberStroke() {
  try {
    localStorage.setItem(STROKE_KEY, String(state.strokeMm));
  } catch {
    /* the thickness still applies for this visit */
  }
}

function storedChoice(key, allowed, fallback) {
  try {
    const raw = localStorage.getItem(key);
    if (raw != null && allowed.includes(raw)) return raw;
  } catch {
    /* a blocked store keeps the default control */
  }
  return fallback;
}

function rememberChoice(key, value) {
  try {
    localStorage.setItem(key, value);
  } catch {
    /* the control still applies for this visit */
  }
}

function storedBrush() {
  return storedChoice(BRUSH_KEY, BRUSHES.map((item) => item[0]), BRUSHES[0][0]);
}

const openMemory = new Map();

function storedSheetIndex(day, sectionId) {
  return openMemory.get(homeworkSheetKey(studentKey, day, sectionId)) || 0;
}

function rememberSheet(day, sectionId, index) {
  if (!studentKey || !day || !sectionId || !index) return;
  openMemory.set(homeworkSheetKey(studentKey, day, sectionId), index);
  void writeOpenSheet(studentKey, day, sectionId, index).catch(() => {});
}

const openingInk = storedInkColor();
const openingHsv = hexToHsv(openingInk);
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

const LEVELS = [
  ["1er-grado", "1er grado"],
  ["2do-grado", "2do grado"],
  ["3er-grado", "3er grado"],
  ["4to-grado", "4to grado"],
  ["5to-grado", "5to grado"],
  ["6to-grado", "6to grado"],
];
const CURRICULUM_LEVEL = "3er-grado";

function seesClassFilters() {
  return currentSession()?.role !== "student";
}

function slugForGrade(grade) {
  const label = String(grade || "").trim().toLowerCase();
  const found = LEVELS.find(([, name]) => name.toLowerCase() === label);
  return found ? found[0] : CURRICULUM_LEVEL;
}

async function adoptStudentLevel() {
  if (seesClassFilters()) return true;
  const res = await apiSend("/eoschool/curriculum/students");
  const row = res.status === 200 ? (res.data.students || [])[0] : null;
  if (!row?.studentKey) return false;
  rememberStudent(row);
  if (row.studentKey !== studentKey) {
    studentKey = row.studentKey;
    resetSheet();
  }
  nivel = slugForGrade(row.grade);
  return true;
}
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
let studentKey = opened.student || routeStudentKey();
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
  dayPlans: new Map(),
  scores: null,
  records: null,
  attempts: null,
  sectionsDone: null,
  modalWeek: 0,
  sheetIndex: 1,
  photoPreview: null,
  layers: emptyHomeworkLayers(),
  undo: [],
  tool: "pan",
  layerId: "original",
  strokeMm: storedStrokeMm(),
  inkColor: openingInk,
  inkH: openingHsv.h,
  inkS: openingHsv.s,
  inkV: openingHsv.v,
  inkOpacity: 1,
  brush: storedBrush(),
  userZoom: 1,
  panX: 0,
  panY: 0,
  fingers: new Map(),
  pinch: null,
  draft: null,
  saveTimer: 0,
  inkReady: false,
  regionZoom: 1,
  zoomRegion: null,
  immerseOn: false,
  immerseAt: 0,
  dictateAt: 0,
  dictateBusy: false,
  classReadOn: false,
  classReadAt: 0,
  reviewing: false,
  reviewProgress: "",
  regionReviewing: false,
  reviewOn: false,
  savedView: null,
  reviewSheets: null,
};

function cloneLayers(layers) {
  const copy = {};
  for (const id of HOMEWORK_LAYER_IDS) {
    copy[id] = layers[id].map((path) => ({ ...path, points: (path.points || []).map((point) => ({ ...point })) }));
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

const readOnly = () => Boolean(state.payload?.readOnly) || Boolean(state.savedView);
const locked = () => Boolean(state.payload?.locked) || readOnly();
const canLock = () => Boolean(state.payload?.canLock);
const canGrade = () => Boolean(state.payload?.canGrade) || canLock();

function sheet() {
  const saved = state.savedView?.sheets || [];
  const sheets = saved.length ? saved : (state.reviewOn && state.reviewSheets?.length ? state.reviewSheets : state.payload?.sheets || []);
  return sheets.find((item) => item.index === state.sheetIndex) || sheets[0];
}

function evidenceSheet(item) {
  const kind = item?.kind;
  return kind === "evidencia" || kind === "photos";
}

function activitySheet() {
  return sheet()?.kind === "actividad";
}

let stage;
let fit;
let bg;
let ink;
let photosLayer;
let photoBusy = false;
let photoGuardUntil = 0;
const photoWait = [];
let inkCommitted;
let inkRemote;
let inkLive;
let livePath;
let liveFrame = 0;
let pendingMoves = [];
let inkRect = null;
let zoomHits = null;
let zoomModal = null;
let classRead = null;
let immerseChat = null;
let zoomScore = null;
let zoomReview = null;
const regionScores = new Map();
const scoreByPrompt = new Map();
const dictateAudio = new Map();
const dictateScores = new Map();
let dictateBar = null;
let dictateNote = null;
let dictateVoice = null;
let dictateSpeak = null;
let dictateRail = null;
let dictateRailList = null;
let dictateToken = 0;
let dictateRun = 0;
let dictatePlaying = -1;
let dictateFetch = null;
const dictateWriteMs = 48000;
let classVoice = null;
let classVoiceToken = 0;
const classVoiceAudio = new Map();
const classVoiceJobs = new Map();
const dictateJobs = new Map();
let warmToken = 0;
let warmRunning = 0;
const warmQueue = [];
let zoomInk = null;
let zoomRemote = null;
let zoomLive = null;
let zoomFigure = null;
let zoomFigureRemote = null;
let zoomFigureLive = null;
let zoomFigureCommitted = null;
let zoomFigureBox = null;
let zoomSurface = null;
let inkStopped = false;
let zoomCommitted = null;
let saveQueued = false;
let saveJob = null;
let savingLocal = false;
let rail;
let sheetRail;
let inkRail;
let zoomRail;
let zoomTools;
let progressRail;
let progressDots;
let progressNav;
let pairRail;
let pairDots;
let pairNav;
let zoomHead;
let zoomPager;
let zoomDots;
let zoomPrev;
let zoomCount;
let zoomNext;
let readHead;
let readPager;
let readDots;
let readPrev;
let readSpeak;
let readCount;
let readNext;
let modal;
let modalBody;
let modalTitle;
let modalBack;
let modalDownload;
let colorModal;
let colorWheel;
let colorValue;
let brushModal;
let strokeModal;
let compareModal;
let gradeHost;
let clock;
let classTreat;
let sheetLoader;
let clockMark;
let clockPending;
let timeSeconds = 0;
let timeAnchor = 0;
let timeDay = 0;
let timeSection = "";
let timeStopped = false;
let timeFlushing = false;

function build() {
  root.replaceChildren();
  stage = el("div", { class: "homework-task__stage" });
  fit = el("div", { class: "homework-task__fit" });
  const sheetBox = el("div", { class: "homework-task__sheet" });
  bg = el("div", { class: "homework-task__bg" });
  ink = document.createElementNS(SVG_NS, "svg");
  ink.setAttribute("class", "homework-task__ink");
  ink.setAttribute("viewBox", `0 0 ${HOMEWORK_PAGE_W} ${HOMEWORK_PAGE_H}`);
  photosLayer = el("div", { class: "homework-task__photos" });
  zoomHits = document.createElementNS(SVG_NS, "svg");
  zoomHits.setAttribute("class", "homework-task__zoom-hits");
  zoomHits.setAttribute("viewBox", `0 0 ${HOMEWORK_PAGE_W} ${HOMEWORK_PAGE_H}`);
  sheetBox.append(bg, ink, photosLayer, zoomHits);
  fit.append(sheetBox);
  stage.append(fit);
  sheetLoader = el("div", {
    class: "homework-task__loading",
    role: "status",
    "aria-live": "polite",
    hidden: "",
  });
  sheetLoader.append(
    el("span", { class: "homework-task__spinner", "aria-hidden": "true" }),
    el("span", {}, "Cargando"),
  );
  stage.append(sheetLoader);
  // Premios apagados por ahora.
  // classTreat = el("p", { class: "eoschool-curriculum-treat__kept", hidden: "" });
  // stage.prepend(classTreat);
  rail = document.querySelector("[data-site-rail-tools]");
  sheetRail = sheetDock();
  if (!inkRail) {
    inkRail = el("aside", { class: "homework-ink-rail", "aria-label": "Dibujo y hojas" });
    document.body.append(inkRail);
  }
  clock = el("p", { class: "homework-task__time", hidden: "" });
  clockMark = el("span", {});
  clockPending = el("span", { "data-unsaved-mark": "", hidden: "" }, "Sin guardar");
  clock.append(clockMark, clockPending);
  const work = el("div", { class: "homework-task__work" });
  work.append(stage);
  root.append(work, clock);
  window.setInterval(tickTime, 1000);
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState !== "visible") {
      timeAnchor = 0;
      void flushTime();
      return;
    }
    void flushOutbox();
  });
  window.addEventListener("online", () => { void flushOutbox(); });
  void persistHomeworkStore();
  window.addEventListener("pagehide", () => {
    timeAnchor = 0;
    const body = timeBody();
    if (body) sendKeepalive("/eoschool/curriculum/homework/time", body);
  });
  bindSheetGestures();
  ink.addEventListener("pointerdown", onPointerDown);
  ink.addEventListener("pointermove", onPointerMove);
  ink.addEventListener("pointerup", onPointerUp);
  ink.addEventListener("pointercancel", onPointerUp);
  ink.addEventListener("contextmenu", (event) => event.preventDefault());
  bindInkCursor();
  buildZoomModal();
  buildClassRead();
  document.addEventListener("keydown", (event) => {
    const tag = document.activeElement?.tagName;
    const typing = tag === "INPUT" || tag === "TEXTAREA";
    if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "z" && state.zoomRegion) {
      if (typing) return;
      event.preventDefault();
      undoLast();
      return;
    }
    if ((event.key === "ArrowLeft" || event.key === "ArrowRight") && !typing) {
      const zoomOpen = state.zoomRegion && zoomModal && !zoomModal.hidden;
      const aimZoom = zoomOpen && zoomModal.contains(document.activeElement);
      if (aimZoom) {
        event.preventDefault();
        if (event.key === "ArrowLeft") stepZoomBack();
        else stepZoomQuestion();
        return;
      }
      if (state.classReadOn) {
        event.preventDefault();
        stepClassRead(event.key === "ArrowLeft" ? -1 : 1);
        return;
      }
    }
    if (event.key !== "Escape") return;
    if (state.zoomRegion) {
      event.preventDefault();
      closeZoomModal();
      return;
    }
    if (state.classReadOn) {
      event.preventDefault();
      closeClassRead();
    }
  });
  buildModal();
  buildColorModal();
  buildBrushModal();
  buildStrokeModal();
  buildCompareModal();
  buildSaveProgressModal();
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

function armPen(event) {
  if (event.pointerType !== "pen") return;
  state.penSeen = true;
  if (state.drawKind === "touch") {
    state.draft = null;
    state.drawPointer = null;
    state.drawKind = "";
    stopSpray();
    clearLive();
  }
}

function restingFinger(event) {
  return state.tool === "draw" && state.penSeen && event.pointerType === "touch";
}

function bindSheetGestures() {
  const remember = (event) => {
    state.fingers.set(event.pointerId, { x: event.clientX, y: event.clientY });
  };
  const blockFinger = (event) => {
    armPen(event);
    if (!restingFinger(event)) return false;
    event.preventDefault();
    event.stopPropagation();
    return true;
  };
  stage.addEventListener("pointerdown", (event) => {
    if (photoControl(event)) return;
    if (blockFinger(event)) return;
    if (zoomHits?.contains(event.target)) return;
    if (state.tool === "draw") return;
    remember(event);
    if (state.fingers.size >= 2) {
      state.pinch = { dist: fingerDistance(), zoom: state.userZoom };
      state.draft = null;
      clearLive();
      return;
    }
    if (state.tool === "pan") {
      state.draft = null;
      state.panFrom = { x: event.clientX, y: event.clientY };
      event.stopPropagation();
    }
  }, true);
  stage.addEventListener("pointermove", (event) => {
    if (photoControl(event)) return;
    if (blockFinger(event)) return;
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
    if (photoControl(event)) return;
    if (blockFinger(event)) return;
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
  // Day 1 is Monday 2026-09-21. School days are weekdays.
  // After day 37 (2026-11-10) the next school day, day 38, is 2026-11-25.
  const plan = day < 1 ? 1 : day;
  const date = plan >= 38 ? new Date(Date.UTC(2026, 10, 25)) : new Date(Date.UTC(2026, 8, 21));
  let left = plan >= 38 ? plan - 38 : plan - 1;
  while (left > 0) {
    date.setUTCDate(date.getUTCDate() + 1);
    const weekday = date.getUTCDay();
    if (weekday !== 0 && weekday !== 6) left -= 1;
  }
  return date.toISOString().slice(0, 10);
}

function todayStamp() {
  const now = new Date();
  const month = String(now.getMonth() + 1).padStart(2, "0");
  const date = String(now.getDate()).padStart(2, "0");
  return `${now.getFullYear()}-${month}-${date}`;
}

function dayPassed(day) {
  return dayDate(day) < todayStamp();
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
  fit.dataset.scaled = "";
}

function stepZoom(factor) {
  state.userZoom = clampZoom(state.userZoom * factor);
  applyScale();
}

const PHOTO_MAX = 6;
const PHOTO_ROWS = 3;

function legoEvidence() {
  return section === "ia" && planDay >= 51 && planDay <= 58;
}

function activePhotoMax() {
  return PHOTO_MAX;
}
const PHOTO_MM = 66 / 279.4;

function photoControl(event) {
  const node = event.target;
  return node instanceof Element && Boolean(node.closest(".homework-photo__hit, .homework-photo__delete"));
}

function photoSlots() {
  const list = state.savedView?.photos || state.payload?.photos || [];
  const source = Array.isArray(list) ? list : [];
  const out = [];
  for (let i = 0; i < PHOTO_MAX; i += 1) {
    const name = source[i];
    out.push(typeof name === "string" && name ? name : "");
  }
  return out;
}

function photoNames() {
  return photoSlots().filter((name) => name);
}

function photoCount() {
  return photoNames().length + photoWait.length + (state.photoPreview ? 1 : 0);
}

function photosOnSheet(item) {
  if (!item || !evidenceSheet(item)) return [];
  return photoSlots();
}

function photoFramesMm() {
  const margin = 10;
  const gutter = 20;
  const colW = (279.4 - 2 * margin - gutter) / 2;
  const leftX = margin;
  const rightX = margin + colW + gutter;
  const bodyTop = 20.5 - 2.5;
  const maxY = 215.9 - 10;
  const gap = 4;
  const rowH = (maxY - bodyTop - gap * (PHOTO_ROWS - 1)) / PHOTO_ROWS;
  const frames = [];
  for (const x of [leftX, rightX]) {
    for (let i = 0; i < PHOTO_ROWS; i += 1) {
      frames.push({
        x,
        y: bodyTop + i * (rowH + gap),
        w: colW,
        h: rowH,
      });
    }
  }
  return frames;
}

function svgWithPhotoData(background, dataUrls) {
  const frames = photoFramesMm();
  const images = dataUrls.map((href, i) => {
    const frame = frames[i];
    if (!frame || !href) return "";
    const pad = 1.5;
    return `<image href="${href}" x="${(frame.x + pad).toFixed(2)}" y="${(frame.y + pad).toFixed(2)}" width="${(frame.w - pad * 2).toFixed(2)}" height="${(frame.h - pad * 2).toFixed(2)}" preserveAspectRatio="xMidYMid meet"/>`;
  }).join("");
  return String(background || "").replace(/<\/svg>\s*$/i, `${images}</svg>`);
}

async function photoDataURLs(names) {
  const out = [];
  for (const name of names) {
    if (!name) {
      out.push("");
      continue;
    }
    try {
      const res = await fetch(curriculumActivityPhotoURL(studentKey, `d${planDay}`, section, name), { credentials: "include" });
      if (!res.ok) {
        out.push("");
        continue;
      }
      const blob = await res.blob();
      out.push(await new Promise((resolve) => {
        const reader = new FileReader();
        reader.onload = () => resolve(String(reader.result || ""));
        reader.onerror = () => resolve("");
        reader.readAsDataURL(blob);
      }));
    } catch {
      out.push("");
    }
  }
  return out;
}

function paintPhotoLayer() {
  if (!photosLayer || !ink) return;
  const item = sheet();
  const on = evidenceSheet(item);
  ink.style.pointerEvents = on ? "none" : "";
  photosLayer.replaceChildren();
  if (!on) return;
  const frames = photoFramesMm();
  const names = photosOnSheet(item);
  frames.forEach((frame, i) => {
    const name = names[i];
    const preview = !name && state.photoPreview && state.photoPreview.index === i ? state.photoPreview.url : "";
    if (!name && !preview) return;
    const slot = el("div", { class: "homework-photo__slot" });
    slot.style.left = `${frame.x * PHOTO_MM}rem`;
    slot.style.top = `${frame.y * PHOTO_MM}rem`;
    slot.style.width = `${frame.w * PHOTO_MM}rem`;
    slot.style.height = `${frame.h * PHOTO_MM}rem`;
    const src = name ? curriculumActivityPhotoURL(studentKey, `d${planDay}`, section, name) : preview;
    const label = (name || state.photoPreview?.name || "").toLowerCase();
    const previewType = state.photoPreview?.type || "";
    const boxW = `${frame.w * PHOTO_MM - 0.3}rem`;
    const boxH = `${frame.h * PHOTO_MM - 0.3}rem`;
    let view;
    if (label.endsWith(".mp4") || label.endsWith(".webm") || previewType.startsWith("video/")) {
      view = el("video", { controls: "", src });
    } else if (label.endsWith(".blend")) {
      view = el("p", { class: "homework-photo__file" }, "Archivo de Blender");
    } else {
      view = el("img", { alt: "", src });
    }
    view.style.left = "0.15rem";
    view.style.top = "0.15rem";
    view.style.width = boxW;
    view.style.height = boxH;
    slot.append(view);
    if (name && !locked() && !state.reviewOn) {
      const remove = el("button", {
        class: "homework-photo__delete",
        type: "button",
        "aria-label": "Quitar imagen",
      });
      remove.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "close"));
      remove.addEventListener("click", (event) => {
        if (Date.now() < photoGuardUntil) {
          event.preventDefault();
          event.stopPropagation();
          return;
        }
        void removeSheetPhoto(name);
      });
      slot.append(remove);
    }
    photosLayer.append(slot);
  });
  if (locked() || state.reviewOn || photoCount() >= activePhotoMax(item)) return;
  frames.forEach((frame, i) => {
    if (names[i] || (state.photoPreview && state.photoPreview.index === i)) return;
    const hit = el("button", {
      class: "homework-photo__hit",
      type: "button",
      title: "Cargar imagen",
      "aria-label": "Cargar imagen",
    });
    hit.style.left = `${frame.x * PHOTO_MM}rem`;
    hit.style.top = `${frame.y * PHOTO_MM}rem`;
    hit.style.width = `${frame.w * PHOTO_MM}rem`;
    hit.style.height = `${frame.h * PHOTO_MM}rem`;
    hit.addEventListener("click", () => openPhotoPicker(i));
    photosLayer.append(hit);
  });
}

function openPhotoPicker(slot) {
  const index = Number.isInteger(slot) ? slot : photoSlots().findIndex((name) => !name);
  if (locked() || photoCount() >= activePhotoMax() || index < 0 || photoSlots()[index]) return;
  const host = el("div", { class: "homework-task__modal" });
  const dialog = el("div", {
    class: "homework-task__dialog",
    role: "dialog",
    "aria-modal": "true",
    "aria-labelledby": "homework-photo-title",
  });
  const head = el("div", { class: "homework-task__dialog-head" });
  const title = el("p", { class: "homework-task__dialog-title", id: "homework-photo-title" }, legoEvidence() ? "Cargar evidencia" : "Cargar imagen");
  const close = el("button", { type: "button", title: "Cerrar", "aria-label": "Cerrar" });
  close.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "close"));
  const closeHost = () => {
    document.removeEventListener("keydown", onKey);
    host.remove();
  };
  const onKey = (event) => {
    if (event.key === "Escape") closeHost();
  };
  close.addEventListener("click", closeHost);
  head.append(title, close);
  const take = (input) => {
    input.addEventListener("change", () => {
      const picked = input.files && input.files[0];
      const copy = picked ? picked.slice(0, picked.size, picked.type || "application/octet-stream") : null;
      if (copy && picked) copy.evidenceName = picked.name;
      input.value = "";
      photoGuardUntil = Date.now() + 800;
      closeHost();
      if (copy) void enqueueSheetPhoto(copy, index);
    });
  };
  const file = el("input", { type: "file", accept: legoEvidence() ? "image/*,video/mp4,video/webm,.blend" : "image/*", hidden: "" });
  const camera = el("input", { type: "file", accept: "image/*", capture: "environment", hidden: "" });
  take(file);
  take(camera);
  const fromDevice = el("button", { type: "button" }, "Cargar del dispositivo");
  fromDevice.addEventListener("click", () => file.click());
  const fromCamera = el("button", { type: "button" }, "Tomar foto");
  fromCamera.addEventListener("click", () => camera.click());
  dialog.append(head, fromDevice, fromCamera, file, camera);
  host.append(dialog);
  host.addEventListener("click", (event) => {
    if (event.target === host) closeHost();
  });
  document.addEventListener("keydown", onKey);
  (root || document.body).append(host);
  fromDevice.focus();
}

async function reloadSheetPhotos(placement) {
  const key = sheetKey(planDay, section);
  sheetCache.delete(key);
  const result = await fetchHomework(planDay, section, { fresh: true });
  if (result.status < 200 || result.status >= 300 || !state.payload) return null;
  const incoming = Array.isArray(result.data.photos) ? result.data.photos : [];
  const photos = [];
  for (let i = 0; i < PHOTO_MAX; i += 1) {
    const name = incoming[i];
    photos.push(typeof name === "string" && name ? name : "");
  }
  if (placement && placement.name && !photos.includes(placement.name) && placement.slot >= 0 && placement.slot < PHOTO_MAX) {
    photos[placement.slot] = placement.name;
  }
  result.data.photos = photos;
  state.payload.photos = photos;
  state.payload.sheets = result.data.sheets || state.payload.sheets;
  sheetCache.set(key, result.data);
  if (!(state.payload.sheets || []).some((item) => item.index === state.sheetIndex)) {
    const last = state.payload.sheets[state.payload.sheets.length - 1];
    if (last) showSheet(last.index);
    return photos;
  }
  paintRail();
  paintBackground();
  return photos;
}

async function enqueueSheetPhoto(picked, slot) {
  const index = Number.isInteger(slot) ? slot : photoSlots().findIndex((name) => !name);
  if (locked() || !picked || index < 0 || index >= activePhotoMax() || photoSlots()[index]) return;
  if (photoNames().length + photoWait.length >= activePhotoMax()) return;
  photoWait.push({ file: picked, slot: index });
  if (photoBusy) {
    paintPhotoLayer();
    return;
  }
  photoBusy = true;
  try {
    while (photoWait.length && photoNames().length < activePhotoMax()) {
      const job = photoWait.shift();
      await addSheetPhoto(job.file, job.slot);
    }
  } finally {
    photoBusy = false;
    photoWait.length = 0;
    paintPhotoLayer();
  }
}

async function addSheetPhoto(picked, slot) {
  const index = Number.isInteger(slot) ? slot : photoSlots().findIndex((name) => !name);
  if (locked() || !picked || index < 0 || index >= activePhotoMax() || photoSlots()[index] || photoNames().length >= activePhotoMax()) return;
  const localUrl = URL.createObjectURL(picked);
  const before = new Set(photoNames());
  state.photoPreview = { index, url: localUrl, name: picked.evidenceName || picked.name || "", type: picked.type || "" };
  paintPhotoLayer();
  let savedName = "";
  try {
    const data = await uploadCurriculumActivityPhoto({
      studentKey,
      dayId: `d${planDay}`,
      sectionId: section,
      photo: picked,
      slot: index,
    });
    const names = data && data.activityPhotoFiles ? data.activityPhotoFiles[`d${planDay}:${section}`] : null;
    const listed = Array.isArray(names) ? names.filter((name) => typeof name === "string" && name) : [];
    savedName = listed.find((name) => !before.has(name)) || "";
    await reloadSheetPhotos(savedName ? { slot: index, name: savedName } : null);
  } catch (err) {
    showErrorModal({
      message: err instanceof Error ? err.message : "No se pudo cargar la imagen.",
      requestId: err && err.requestId,
    });
  } finally {
    const kept = Boolean(photoSlots()[index]);
    if (kept) {
      URL.revokeObjectURL(localUrl);
      state.photoPreview = null;
    }
    photoGuardUntil = Date.now() + 800;
    paintPhotoLayer();
  }
}

async function removeSheetPhoto(name) {
  if (photoBusy || locked()) return;
  photoBusy = true;
  paintPhotoLayer();
  try {
    await deleteCurriculumActivityPhoto({
      studentKey,
      dayId: `d${planDay}`,
      sectionId: section,
      name,
    });
    await reloadSheetPhotos();
  } catch (err) {
    showErrorModal({
      message: err instanceof Error ? err.message : "No se pudo quitar la imagen.",
      requestId: err && err.requestId,
    });
  } finally {
    photoBusy = false;
    paintPhotoLayer();
  }
}

function drawingPhoto(index) {
  if (state.savedView?.kind !== "drawing") return "";
  const saved = (state.savedView.inks || []).find((item) => item.index === index);
  const svg = String(saved?.svg || "");
  return svg.includes("<image") ? svg : "";
}

function composeUnits(units) {
  const parts = units.map((unit) => {
    const svg = String(unit.svg || "");
    const open = svg.indexOf(">");
    const inner = open >= 0 ? svg.slice(open + 1).replace(/<\/svg>\s*$/i, "") : "";
    const id = String(unit.id || "").replace(/[^a-zA-Z0-9_-]/g, "");
    return `<g id="${id}" transform="translate(${Number(unit.x) || 0} ${Number(unit.y) || 0})">${inner}</g>`;
  });
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 279.4 215.9"><rect width="279.4" height="215.9" fill="#ffffff"/>${parts.join("")}</svg>`;
}

let unitSource = null;
const sentAnswers = new Map();
const answerBusy = new Set();

function pathHitsBox(path, box) {
  return (path.points || []).some((point) => point.x >= box.x && point.x <= box.x + box.w && point.y >= box.y && point.y <= box.y + box.h);
}

function answerMarkup(region) {
  const paths = [];
  for (const id of HOMEWORK_LAYER_IDS) {
    for (const path of state.layers[id] || []) {
      if (pathHitsBox(path, region)) paths.push(path);
    }
  }
  const body = paths.map((path) => {
    const d = String(path.d || pathFromPoints(path.points || [])).replace(/"/g, "");
    const color = String(path.color || "#444444").replace(/"/g, "");
    const width = Number(path.width) > 0 ? Number(path.width) : 0.45;
    const theme = path.theme === "dark" ? "dark" : "light";
    const regionId = String(region.id).replace(/"/g, "");
    return `<path d="${d}" fill="none" stroke="${color}" stroke-width="${width}" stroke-linecap="round" stroke-linejoin="round" data-region="${regionId}" data-theme="${theme}"/>`;
  }).join("");
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${HOMEWORK_PAGE_W} ${HOMEWORK_PAGE_H}">${body}</svg>`;
}

const remoteStrokes = new Map();
let roomSocket = null;
let roomEvents = null;
let roomOpen = false;
let roomReady = false;
let roomForceSave = false;
let roomConn = "";
let roomSeq = 0;
let roomKey = "";
let roomTimer = 0;
const roomOut = [];
const roomAck = new Map();

function roomQuery() {
  return `studentKey=${encodeURIComponent(studentKey)}&planDay=${planDay}&section=${encodeURIComponent(section)}&sheet=${state.sheetIndex}`;
}

function joinInkRoom() {
  if (!studentKey || !planDay || !section || !state.sheetIndex || state.savedView) return;
  const key = `${studentKey}|${planDay}|${section}|${state.sheetIndex}`;
  if (key === roomKey && (roomSocket || roomEvents)) return;
  leaveInkRoom();
  roomKey = key;
  try {
    roomSeq = Number(sessionStorage.getItem(`hs-ink:${key}`)) || 0;
  } catch {
    roomSeq = 0;
  }
  const socket = new WebSocket(`wss://${location.host}/api/eoschool/curriculum/homework/ink?${roomQuery()}`);
  roomSocket = socket;
  let opened = false;
  const giveUp = window.setTimeout(() => {
    if (opened || roomSocket !== socket) return;
    socket.onclose = null;
    socket.close();
    roomSocket = null;
    openInkEvents();
  }, 2500);
  socket.onopen = () => {
    opened = true;
    window.clearTimeout(giveUp);
    roomOpen = true;
    socket.send(JSON.stringify({ op: "hello", seq: roomSeq }));
  };
  socket.onmessage = (event) => acceptInk(event.data);
  socket.onerror = () => {
    if (!opened && roomSocket === socket) {
      window.clearTimeout(giveUp);
      socket.onclose = null;
      roomSocket = null;
      socket.close();
      openInkEvents();
    }
  };
  socket.onclose = () => {
    if (roomSocket !== socket) return;
    roomSocket = null;
    roomOpen = false;
    roomReady = false;
    if (!roomEvents) window.setTimeout(joinInkRoom, 1500);
  };
}

function openInkEvents() {
  if (roomEvents || !roomKey) return;
  const source = new EventSource(`/api/eoschool/curriculum/homework/ink?${roomQuery()}&seq=${roomSeq}`);
  roomEvents = source;
  roomOpen = true;
  source.onmessage = (event) => acceptInk(event.data);
  source.onerror = () => {
    source.close();
    if (roomEvents !== source) return;
    roomEvents = null;
    roomOpen = false;
    roomReady = false;
    window.setTimeout(joinInkRoom, 1500);
  };
}

function leaveInkRoom() {
  roomReady = false;
  roomOpen = false;
  roomConn = "";
  const socket = roomSocket;
  roomSocket = null;
  if (socket) {
    socket.onclose = null;
    socket.close();
  }
  const source = roomEvents;
  roomEvents = null;
  if (source) {
    source.onerror = null;
    source.close();
  }
}

function roomSend(msg) {
  roomOut.push(msg);
  if (roomTimer) return;
  roomTimer = window.setTimeout(flushRoom, 40);
}

function flushRoom() {
  roomTimer = 0;
  if (!roomReady || !roomOut.length) return;
  const batch = roomOut.splice(0, roomOut.length);
  for (let i = 0; i < batch.length; i += 1) {
    const msg = batch[i];
    if (roomSocket && roomSocket.readyState === 1) {
      roomSocket.send(JSON.stringify(msg));
      continue;
    }
    if (roomEvents && roomConn) {
      void fetch(`/api/eoschool/curriculum/homework/ink?${roomQuery()}`, {
        method: "POST",
        credentials: "include",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ ...msg, conn: roomConn }),
      }).catch(() => {});
      continue;
    }
    roomOut.unshift(...batch.slice(i));
    break;
  }
}

function rememberRoomSeq(seq) {
  if (!Number.isFinite(seq) || seq < roomSeq) return;
  roomSeq = seq;
  if (!roomKey) return;
  try {
    sessionStorage.setItem(`hs-ink:${roomKey}`, String(roomSeq));
  } catch {
    /* the room still runs in this visit */
  }
}

function acceptInk(raw) {
  let msg;
  try {
    msg = JSON.parse(raw);
  } catch {
    return;
  }
  rememberRoomSeq(Number(msg.seq));
  if (msg.op === "hello") {
    roomConn = msg.conn || roomConn;
    roomReady = true;
    roomOpen = true;
    if (msg.svg) applyInkSnap(msg.svg);
    else if (msg.reload) void reloadInkSnap();
    flushRoom();
    return;
  }
  if (msg.op === "ack") {
    const wait = roomAck.get(msg.id);
    if (wait) {
      window.clearTimeout(wait);
      roomAck.delete(msg.id);
    }
    return;
  }
  if (msg.op === "begin") remoteBegin(msg);
  else if (msg.op === "points") remotePoints(msg);
  else if (msg.op === "end") remoteEnd(msg);
  else if (msg.op === "drop") remoteDrop(msg.id);
  else if (msg.op === "erase") remoteErase(msg);
}

function armRoomAck(id) {
  if (!roomReady || !id) return;
  const previous = roomAck.get(id);
  if (previous) window.clearTimeout(previous);
  roomAck.set(id, window.setTimeout(() => {
    roomAck.delete(id);
    roomForceSave = true;
    scheduleSave(state.layers, state.sheetIndex);
  }, 2000));
}

function roomNoteDraft() {
  const draft = state.draft;
  if (!draft || state.tool !== "draw") return;
  if (!draft.id) {
    const bytes = new Uint8Array(8);
    crypto.getRandomValues(bytes);
    draft.id = `s${[...bytes].map((byte) => byte.toString(16).padStart(2, "0")).join("")}`;
    draft.sent = 0;
    roomSend({
      op: "begin",
      id: draft.id,
      color: draft.color || state.inkColor,
      width: draft.width || strokeWidth(),
      theme: sheetTheme(),
    });
  }
  const from = draft.sent || 0;
  const fresh = draft.points.slice(from, from + 48);
  if (!fresh.length) return;
  draft.sent = from + fresh.length;
  roomSend({
    op: "points",
    id: draft.id,
    pts: fresh.map((point) => [Math.round(point.x * 100) / 100, Math.round(point.y * 100) / 100]),
  });
}

function mergeSnapLayers(incoming) {
  const kept = [];
  const seen = new Set();
  const snapD = new Set();
  for (const path of incoming?.original || []) {
    kept.push(path);
    if (path.strokeId) seen.add(path.strokeId);
    if (path.d) snapD.add(path.d);
  }
  for (const path of state.layers?.original || []) {
    if (path.strokeId) {
      if (seen.has(path.strokeId)) continue;
      seen.add(path.strokeId);
      kept.push(path);
      continue;
    }
    if (path.d && !snapD.has(path.d)) kept.push(path);
  }
  return { original: kept };
}

function applyInkSnap(svg) {
  if (!svg || !svg.includes("<svg")) return;
  state.layers = mergeSnapLayers(layersFromInk(svg));
  remoteStrokes.clear();
  inkRemote?.replaceChildren();
  zoomRemote?.replaceChildren();
  zoomFigureRemote?.replaceChildren();
  const kept = inkSvgFromLayers(state.layers);
  rememberSheetInk(planDay, section, state.sheetIndex, kept);
  noteInkCopy(`sala hoja ${state.sheetIndex} trazos ${inkPathCount(kept)}`);
  paintInk();
}

async function reloadInkSnap() {
  const res = await fetch(`/api/eoschool/curriculum/homework/ink?${roomQuery()}&snap=1`, { credentials: "include" });
  if (!res.ok) return;
  const data = await res.json();
  rememberRoomSeq(Number(data.seq));
  if (data.svg) applyInkSnap(data.svg);
}

function remoteEntry(id) {
  let entry = remoteStrokes.get(id);
  if (entry) return entry;
  const node = document.createElementNS(SVG_NS, "path");
  node.setAttribute("fill", "none");
  node.setAttribute("stroke-linecap", "round");
  node.setAttribute("stroke-linejoin", "round");
  node.setAttribute("data-stroke", id);
  entry = { node, pts: [], color: "#444444", width: strokeWidth(), theme: sheetTheme() };
  remoteStrokes.set(id, entry);
  ensureInkGroups();
  inkRemote?.append(node);
  return entry;
}

function paintRemoteEntry(entry) {
  const shown = entry.pts.length === 1 ? entry.pts.concat([[entry.pts[0][0] + 0.02, entry.pts[0][1]]]) : entry.pts;
  const d = smoothD(shown.map(([x, y]) => ({ x, y })));
  entry.node.setAttribute("d", d);
  entry.node.setAttribute("stroke", entry.color);
  entry.node.setAttribute("stroke-width", String(entry.width));
  entry.node.setAttribute("data-theme", entry.theme);
  if (entry.theme !== sheetTheme()) entry.node.setAttribute("data-theme-flip", "1");
  else entry.node.removeAttribute("data-theme-flip");
  mirrorRemoteStroke(zoomRemote, entry, d);
  mirrorRemoteStroke(zoomFigureRemote, entry, d);
}

function mirrorRemoteStroke(layer, entry, d) {
  if (!layer) return;
  let copy = layer.querySelector(`[data-stroke="${entry.node.getAttribute("data-stroke")}"]`);
  if (!copy) {
    copy = entry.node.cloneNode(false);
    layer.append(copy);
  }
  copy.setAttribute("d", d);
  copy.setAttribute("stroke", entry.color);
  copy.setAttribute("stroke-width", String(entry.width));
  copy.setAttribute("data-theme", entry.theme);
  if (entry.theme !== sheetTheme()) copy.setAttribute("data-theme-flip", "1");
  else copy.removeAttribute("data-theme-flip");
}

function remoteBegin(msg) {
  if (!msg.id) return;
  const entry = remoteEntry(msg.id);
  entry.color = msg.color || entry.color;
  entry.width = Number(msg.width) > 0 ? Number(msg.width) : entry.width;
  entry.theme = msg.theme === "dark" ? "dark" : "light";
}

function remotePoints(msg) {
  if (!msg.id || !Array.isArray(msg.pts)) return;
  const entry = remoteEntry(msg.id);
  for (const pt of msg.pts) {
    if (Array.isArray(pt) && Number.isFinite(pt[0]) && Number.isFinite(pt[1])) entry.pts.push(pt);
  }
  paintRemoteEntry(entry);
}

function remoteDrop(id) {
  const entry = remoteStrokes.get(id);
  if (!entry) return;
  entry.node.remove();
  zoomRemote?.querySelector(`[data-stroke="${id}"]`)?.remove();
  remoteStrokes.delete(id);
}

function remoteEnd(msg) {
  const entry = remoteStrokes.get(msg.id);
  const raw = Array.isArray(msg.pts) && msg.pts.length ? msg.pts : entry?.pts || [];
  const points = raw.filter((pt) => Array.isArray(pt) && Number.isFinite(pt[0]) && Number.isFinite(pt[1])).map(([x, y]) => ({ x, y }));
  remoteDrop(msg.id);
  if (points.length < 1) return;
  const layer = state.layers.original || (state.layers.original = []);
  if (layer.some((path) => path.strokeId === msg.id)) return;
  const drawnRaw = points.length === 1 ? [points[0], { x: points[0].x + 0.02, y: points[0].y }] : points;
  const drawn = drawnRaw.length > 2 ? simplifyPoints(drawnRaw) : drawnRaw;
  const path = {
    d: pathFromPoints(drawn),
    width: Number(msg.width) > 0 ? Number(msg.width) : entry?.width || strokeWidth(),
    color: msg.color || entry?.color || "#444444",
    opacity: 1,
    points: drawn,
    theme: msg.theme === "dark" ? "dark" : "light",
    strokeId: msg.id,
  };
  layer.push(path);
  appendCommitted([path]);
  rememberSheetInk(planDay, section, state.sheetIndex, inkSvgFromLayers(state.layers));
}

function remoteErase(msg) {
  const hits = Array.isArray(msg.pts) ? msg.pts : [];
  const radius = (Number(msg.radius) > 0 ? Number(msg.radius) : 2.5) ** 2;
  const near = (points) => (points || []).some((point) => hits.some((hit) => {
    const x = point.x ?? point[0];
    const y = point.y ?? point[1];
    const dx = x - hit[0];
    const dy = y - hit[1];
    return dx * dx + dy * dy <= radius;
  }));
  for (const [id, entry] of [...remoteStrokes]) {
    if (near(entry.pts.map(([x, y]) => ({ x, y })))) remoteDrop(id);
  }
  let changed = false;
  for (const id of HOMEWORK_LAYER_IDS) {
    const next = (state.layers[id] || []).filter((path) => !near(path.points));
    if (next.length !== (state.layers[id] || []).length) changed = true;
    state.layers[id] = next;
  }
  if (!changed) return;
  if (!state.draft) paintInk();
  else {
    ensureInkGroups();
    for (const id of HOMEWORK_LAYER_IDS) {
      const nodes = [];
      for (const path of state.layers[id] || []) {
        for (const shape of brushShapes(path)) nodes.push(shapeNode(shape, path));
      }
      layerGroup(id)?.replaceChildren(...nodes);
    }
    paintZoomInk();
  }
  rememberSheetInk(planDay, section, state.sheetIndex, inkSvgFromLayers(state.layers));
}

function publishTouched(points) {
  if (!planDay || !section || locked()) return;
  const hits = (points || []).filter((point) => Number.isFinite(point?.x) && Number.isFinite(point?.y));
  if (!hits.length) return;
  for (const region of sheetRegions()) {
    if (!region.id) continue;
    const inside = hits.some((point) => point.x >= region.x && point.x <= region.x + region.w && point.y >= region.y && point.y <= region.y + region.h);
    if (inside) void putAnswer(region);
  }
}

async function putAnswer(region) {
  answerBusy.add(region.id);
  try {
    const res = await apiSend("/eoschool/curriculum/homework/answer", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        studentKey,
        planDay,
        section,
        sheet: state.sheetIndex,
        id: region.id,
        svg: answerMarkup(region),
      }),
    });
    if (res.status >= 200 && res.status < 300 && Number.isFinite(res.data?.rev)) sentAnswers.set(region.id, res.data.rev);
  } finally {
    window.setTimeout(() => answerBusy.delete(region.id), 1500);
  }
}

function showAnswerUpdate(message = "update available") {
  if (!stage) return;
  let node = stage.querySelector("[data-answer-update]");
  if (!node) {
    node = el("p", { class: "homework-task__update", "data-answer-update": "" }, message);
    stage.prepend(node);
  }
  node.hidden = false;
  node.textContent = message;
  window.clearTimeout(showAnswerUpdate.timer);
  showAnswerUpdate.timer = window.setTimeout(() => { node.hidden = true; }, 4000);
}

function regionBox(sheetIndex, id) {
  const page = (state.payload?.sheets || []).find((item) => item.index === sheetIndex);
  const region = (page?.regions || []).find((item) => String(item?.id || "") === String(id));
  if (!region) return null;
  const x = Number(region.x);
  const y = Number(region.y);
  const w = Number(region.w);
  const h = Number(region.h);
  if (![x, y, w, h].every(Number.isFinite) || w <= 0 || h <= 0) return null;
  return { id: String(id), x, y, w, h };
}

async function applyAnswer(note) {
  if (sentAnswers.get(note.unitId) === note.rev) return;
  showAnswerUpdate();
  let svg = String(note.svg || "");
  if (!svg.includes("<path")) {
    const query = new URLSearchParams({ planDay: String(planDay), section, studentKey, id: note.unitId });
    const res = await fetch(`/api/eoschool/curriculum/homework/answer?${query}`, { credentials: "include" });
    if (res.ok) {
      const row = await res.json();
      if (row?.svg && String(row.svg).includes("<path")) svg = row.svg;
    }
  }
  if (!svg.includes("<path")) return;
  const incoming = layersFromInk(svg).original || [];
  if (!incoming.length) return;
  const box = regionBox(note.sheet, note.unitId);
  const whole = note.unitId === "hoja";
  const drop = (path) => whole || (path.region && path.region === String(note.unitId)) || (box && pathHitsBox(path, box));
  const write = (layers) => {
    if (whole) {
      layers.original = incoming;
      for (const id of HOMEWORK_LAYER_IDS) {
        if (id !== "original") layers[id] = [];
      }
      return layers;
    }
    for (const id of HOMEWORK_LAYER_IDS) layers[id] = (layers[id] || []).filter((path) => !drop(path));
    layers.original.push(...incoming);
    return layers;
  };
  if (Number(note.sheet) === Number(state.sheetIndex) && !state.savedView) {
    const next = write(cloneLayers(state.layers));
    state.layers = next;
    rememberSheetInk(planDay, section, note.sheet, inkSvgFromLayers(next));
    paintInk();
    syncInkFlip();
  } else {
    const saved = readLocalInk(planDay, section, note.sheet) || (state.payload?.inks || []).find((item) => item.index === note.sheet)?.svg || "";
    const layers = write(layersFromInk(saved));
    rememberSheetInk(planDay, section, note.sheet, inkSvgFromLayers(layers));
  }
}

function watchUnits() {
  if (unitSource) {
    unitSource.onerror = null;
    unitSource.close();
    unitSource = null;
  }
  if (planDay < 1 || !section || !studentKey) return;
  const query = new URLSearchParams({ planDay: String(planDay), section, studentKey });
  const source = new EventSource(`/api/eoschool/curriculum/homework/units/events?${query}`);
  unitSource = source;
  source.onerror = () => {
    if (unitSource !== source) return;
    source.onerror = null;
    source.close();
    unitSource = null;
    window.clearTimeout(watchUnits.timer);
    watchUnits.timer = window.setTimeout(async () => {
      try { await refreshSession(); } catch { /* the next open retries */ }
      if (!unitSource) watchUnits();
    }, 1500);
  };
  source.onmessage = async (event) => {
    let note = null;
    try { note = JSON.parse(event.data); } catch { return; }
    if (!note || Number(note.day) !== Number(planDay) || note.section !== section || !note.unitId) return;
    if (note.kind === "answer") {
      await applyAnswer(note);
      return;
    }
    if (planDay !== 49) return;
    const page = (state.payload?.sheets || []).find((item) => item.index === note.sheet);
    const row = page?.units?.find((item) => item.id === note.unitId);
    if (!row || row.rev === note.rev) return;
    const res = await fetch(`/api/eoschool/curriculum/homework/unit?${query}&id=${encodeURIComponent(note.unitId)}`, { credentials: "include" });
    if (!res.ok) return;
    const unit = await res.json();
    if (!unit?.svg) return;
    row.svg = unit.svg;
    row.rev = unit.rev;
    if (state.sheetIndex === note.sheet) paintBackground();
  };
}

function paintBackground() {
  const page = sheet();
  const composed = Array.isArray(page?.units) && page.units.length ? composeUnits(page.units) : "";
  bg.innerHTML = drawingPhoto(state.sheetIndex) || composed || page?.backgroundSvg || "";
  const svg = bg.querySelector("svg");
  if (svg) {
    svg.setAttribute("width", "100%");
    svg.setAttribute("height", "100%");
    svg.setAttribute("preserveAspectRatio", "none");
  }
  if (bg.querySelector("image")) bg.dataset.photo = "true";
  else delete bg.dataset.photo;
  paintPhotoLayer();
  paintZoomHits();
}

function ensureInkGroups() {
  if (!ink) return;
  if (inkCommitted && inkRemote && inkLive && ink.contains(inkCommitted) && ink.contains(inkRemote) && ink.contains(inkLive)) return;
  inkCommitted = document.createElementNS(SVG_NS, "g");
  for (const id of HOMEWORK_LAYER_IDS) {
    const layer = document.createElementNS(SVG_NS, "g");
    layer.setAttribute("data-layer", id);
    inkCommitted.append(layer);
  }
  inkRemote = document.createElementNS(SVG_NS, "g");
  inkLive = document.createElementNS(SVG_NS, "g");
  ink.replaceChildren(inkCommitted, inkRemote, inkLive);
  for (const entry of remoteStrokes.values()) inkRemote.append(entry.node);
  livePath = null;
}

function layerGroup(id) {
  return inkCommitted?.querySelector(`[data-layer="${id}"]`);
}

function sheetTheme() {
  return document.documentElement.dataset.theme === "dark" ? "dark" : "light";
}

function shapeNode(shape, path) {
  const node = document.createElementNS(SVG_NS, "path");
  node.setAttribute("d", shape.draw || shape.d);
  node.setAttribute("fill", shape.fill);
  node.setAttribute("stroke", shape.stroke);
  node.setAttribute("fill-opacity", String(shape.fill === "none" ? 1 : shape.opacity));
  node.setAttribute("stroke-opacity", String(shape.stroke === "none" ? 1 : shape.opacity));
  node.setAttribute("stroke-width", String(shape.width || 0));
  node.setAttribute("stroke-linecap", "round");
  node.setAttribute("stroke-linejoin", "round");
    if (path) {
    const theme = path.theme === "dark" ? "dark" : "light";
    node.setAttribute("data-theme", theme);
    if (theme !== sheetTheme()) node.setAttribute("data-theme-flip", "1");
    if (/^s[a-z0-9]{8,40}$/.test(path.strokeId || "")) node.setAttribute("data-stroke", path.strokeId);
  }
  return node;
}

function syncInkFlip() {
  if (!ink) return;
  const now = sheetTheme();
  for (const node of ink.querySelectorAll("path")) {
    const marked = node.getAttribute("data-theme");
    if (inkLive?.contains(node) && marked !== "dark" && marked !== "light") continue;
    const theme = marked === "dark" ? "dark" : "light";
    if (theme !== now) node.setAttribute("data-theme-flip", "1");
    else node.removeAttribute("data-theme-flip");
  }
}

function paintSavedDrawing(svg) {
  const inner = String(svg || "").replace(/^[\s\S]*?<svg\b[^>]*>/i, "").replace(/<\/svg>\s*$/i, "");
  ink.innerHTML = inner;
  inkCommitted = null;
  inkLive = null;
  syncInkFlip();
}

function paintInk() {
  try {
    clearLive();
    if (state.savedView?.kind === "drawing") {
      if (drawingPhoto(state.sheetIndex)) {
        ink.replaceChildren();
        inkCommitted = null;
        inkLive = null;
        return;
      }
      const saved = (state.savedView.inks || []).find((item) => item.index === state.sheetIndex);
      paintSavedDrawing(saved?.svg || "");
      return;
    }
    ensureInkGroups();
    if (!inkCommitted) return;
    if (state.reviewOn || state.savedView?.kind === "reprint") {
      for (const id of HOMEWORK_LAYER_IDS) layerGroup(id)?.replaceChildren();
      return;
    }
    for (const id of HOMEWORK_LAYER_IDS) {
      const nodes = [];
      for (const path of state.layers[id] || []) {
        for (const shape of brushShapes(path)) nodes.push(shapeNode(shape, path));
      }
      layerGroup(id)?.replaceChildren(...nodes);
    }
  } finally {
    paintZoomInk();
  }
}

function appendCommitted(paths) {
  ensureInkGroups();
  const frag = document.createDocumentFragment();
  for (const path of paths) {
    for (const shape of brushShapes(path)) frag.append(shapeNode(shape, path));
  }
  layerGroup(state.layerId)?.append(frag);
}

function clearLive() {
  if (liveFrame) {
    window.cancelAnimationFrame(liveFrame);
    liveFrame = 0;
  }
  pendingMoves = [];
  livePath = null;
  inkLive?.replaceChildren();
  zoomLive?.replaceChildren();
  zoomFigureLive?.replaceChildren();
}

function scheduleLive() {
  if (liveFrame) return;
  liveFrame = window.requestAnimationFrame(paintFrame);
}

function drawTarget() {
  if (zoomSurface) return zoomSurface;
  return state.zoomRegion && zoomInk ? zoomInk : ink;
}

function readInkRect() {
  const node = drawTarget();
  inkRect = node ? node.getBoundingClientRect() : null;
}

function pointFromClient(clientX, clientY) {
  const node = drawTarget();
  if (!inkRect || !inkRect.width || !inkRect.height || !node) return null;
  const view = (node.getAttribute("viewBox") || "").trim().split(/[\s,]+/).map(Number);
  if (view.length !== 4 || view.some((n) => !Number.isFinite(n)) || !view[2] || !view[3]) return null;
  const point = {
    x: view[0] + ((clientX - inkRect.left) / inkRect.width) * view[2],
    y: view[1] + ((clientY - inkRect.top) / inkRect.height) * view[3],
  };
  const region = state.zoomRegion;
  if (!region) return point;
  const limit = inkLimit(region);
  if (
    inkStopped
    || point.x < limit.x
    || point.x > limit.x + limit.w
    || point.y < limit.y
    || point.y > limit.y + limit.h
  ) {
    inkStopped = true;
    return null;
  }
  return point;
}

function copyClients(list) {
  const out = [];
  for (const sample of list) {
    if (Number.isFinite(sample.clientX) && Number.isFinite(sample.clientY)) {
      out.push({ clientX: sample.clientX, clientY: sample.clientY });
    }
  }
  return out;
}

function coalescedClients(event) {
  if (typeof event.getCoalescedEvents === "function") {
    const list = event.getCoalescedEvents();
    if (list && list.length) return copyClients(list);
  }
  return copyClients([event]);
}

function predictedClients(event) {
  if (typeof event.getPredictedEvents !== "function") return [];
  const list = event.getPredictedEvents();
  return list && list.length ? copyClients(list) : [];
}

function pushClientPoint(target, sample) {
  const point = pointFromClient(sample.clientX, sample.clientY);
  if (!point) return;
  if (target.length > 0 && state.tool === "draw" && state.brush !== "aspersor") {
    const prev = target[target.length - 1];
    const dx = point.x - prev.x;
    const dy = point.y - prev.y;
    if (dx * dx + dy * dy < 0.0009) return;
  }
  target.push(point);
}

function flushMoves() {
  const draft = state.draft;
  if (!draft) {
    pendingMoves = [];
    return;
  }
  readInkRect();
  let predicted = [];
  for (const batch of pendingMoves) {
    for (const sample of batch.samples) pushClientPoint(draft.points, sample);
    predicted = batch.predicted;
  }
  pendingMoves = [];
  draft.predicted = [];
  if (state.tool === "draw") {
    for (const sample of predicted) pushClientPoint(draft.predicted, sample);
  }
}

function paintShapeList(layer, shapes) {
  if (!layer) return;
  const nodes = layer.childNodes;
  if (nodes.length !== shapes.length) {
    const frag = document.createDocumentFragment();
    for (const shape of shapes) frag.append(shapeNode(shape));
    layer.replaceChildren(frag);
    return;
  }
  for (let i = 0; i < shapes.length; i += 1) {
    const node = nodes[i];
    const shape = shapes[i];
    node.setAttribute("d", shape.draw || shape.d);
    node.setAttribute("fill", shape.fill);
    node.setAttribute("stroke", shape.stroke);
    node.setAttribute("fill-opacity", String(shape.fill === "none" ? 1 : shape.opacity));
    node.setAttribute("stroke-opacity", String(shape.stroke === "none" ? 1 : shape.opacity));
    node.setAttribute("stroke-width", String(shape.width || 0));
  }
}

function paintLivePath() {
  const draft = state.draft;
  if (!draft || state.tool !== "draw" || !draft.points.length) return;
  const extra = draft.predicted || [];
  const points = extra.length ? draft.points.concat(extra) : draft.points;
  const tip = points[0];
  const shown = points.length === 1 ? [tip, { x: tip.x + 0.02, y: tip.y }] : points;
  ensureInkGroups();
  const shapes = brushShapes({
    points: shown,
    width: draft.width,
    color: draft.color,
    opacity: draft.opacity,
    brush: draft.brush,
  });
  paintShapeList(inkLive, shapes);
  paintShapeList(zoomLive, shapes);
  paintShapeList(zoomFigureLive, shapes);
}

function paintFrame() {
  liveFrame = 0;
  flushMoves();
  paintLivePath();
  roomNoteDraft();
}

function railButton(title, onClick, opts = {}) {
  const button = el("button", { type: "button", title, "aria-label": opts.label || title });
  if (opts.icon) {
    button.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, opts.icon));
  } else {
    button.append(document.createTextNode(opts.mark || ""));
  }
  if (opts.pressed !== undefined) button.setAttribute("aria-pressed", String(opts.pressed));
  if (opts.ink) button.dataset.ink = opts.ink;
  if (opts.className) button.classList.add(opts.className);
  button.disabled = Boolean(opts.disabled);
  button.addEventListener("click", onClick);
  return button;
}

function pencilControl(onPencil) {
  const wrap = el("span", { class: "site-rail__pencil-wrap" });
  const off = locked();
  const pencil = railButton("Lápiz", onPencil, {
    icon: "draw",
    className: "site-rail__pencil",
    pressed: state.tool === "draw",
    disabled: off,
  });
  const toErase = state.tool !== "erase";
  const nub = railButton(toErase ? "Borrador" : "Lápiz", (event) => {
    event.stopPropagation();
    setTool(toErase ? "erase" : "draw");
  }, {
    icon: toErase ? "ink_eraser" : "draw",
    className: "site-rail__pencil-nub",
    ink: toErase ? "erase" : "",
    disabled: off,
  });
  wrap.append(pencil, nub);
  return wrap;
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

function paintWheel(canvas) {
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
      const [r, g, b] = hsvToRgb(hue, dist, state.inkV);
      img.data[i] = r;
      img.data[i + 1] = g;
      img.data[i + 2] = b;
      img.data[i + 3] = 255;
    }
  }
  ctx.clearRect(0, 0, size, size);
  ctx.putImageData(img, 0, 0);
  const ang = (state.inkH * Math.PI) / 180;
  ctx.beginPath();
  ctx.arc(cx + Math.cos(ang) * state.inkS * cx, cx + Math.sin(ang) * state.inkS * cx, size * 0.035, 0, Math.PI * 2);
  ctx.strokeStyle = state.inkV > 0.55 ? "#111111" : "#ffffff";
  ctx.lineWidth = Math.max(2, size * 0.012);
  ctx.stroke();
}

function paintValueBar(canvas) {
  const w = canvas.width;
  const h = canvas.height;
  const ctx = canvas.getContext("2d");
  const img = ctx.createImageData(w, h);
  for (let y = 0; y < h; y++) {
    const [r, g, b] = hsvToRgb(state.inkH, state.inkS, 1 - y / (h - 1));
    for (let x = 0; x < w; x++) {
      const i = (y * w + x) * 4;
      img.data[i] = r;
      img.data[i + 1] = g;
      img.data[i + 2] = b;
      img.data[i + 3] = 255;
    }
  }
  ctx.putImageData(img, 0, 0);
  const y = (1 - state.inkV) * (h - 1);
  ctx.lineWidth = 2;
  ctx.strokeStyle = "#111111";
  ctx.strokeRect(1, y - 4, w - 2, 8);
  ctx.strokeStyle = "#ffffff";
  ctx.strokeRect(2, y - 2, w - 4, 4);
}

function paintColorUi() {
  if (colorWheel) paintWheel(colorWheel);
  if (colorValue) paintValueBar(colorValue);
  colorModal?.querySelectorAll("[data-ink-color]").forEach((node) => {
    node.setAttribute("aria-pressed", String(node.getAttribute("data-ink-color") === state.inkColor));
  });
}

function syncSwatch() {
  document.querySelectorAll(".homework-task__swatch").forEach((swatch) => {
    swatch.style.background = state.inkColor;
  });
}

function setInkFromHsv(arm) {
  const [r, g, b] = hsvToRgb(state.inkH, state.inkS, state.inkV);
  state.inkColor = rgbToHex(r, g, b);
  rememberInkColor();
  paintColorUi();
  syncSwatch();
  if (!arm) return;
  state.tool = "draw";
  paintRail();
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
  state.inkH = hue;
  state.inkS = Math.min(1, Math.hypot(dx, dy) / cx);
}

function readValue(event) {
  const rect = colorValue.getBoundingClientRect();
  state.inkV = 1 - Math.min(1, Math.max(0, (event.clientY - rect.top) / rect.height));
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

function openColorModal() {
  if (!colorModal) return;
  if (brushModal) brushModal.hidden = true;
  if (strokeModal) strokeModal.hidden = true;
  paintColorUi();
  colorModal.hidden = false;
  paintRail();
  paintZoomChrome();
  colorWheel?.focus();
}

function closeColorModal() {
  if (!colorModal) return;
  colorModal.hidden = true;
  paintRail();
  paintZoomChrome();
}

function pickSwatch(color) {
  const hsv = hexToHsv(color);
  state.inkH = hsv.h;
  state.inkS = hsv.s;
  state.inkV = hsv.v;
  state.inkColor = color;
  rememberInkColor();
  state.tool = "draw";
  paintColorUi();
  syncSwatch();
  paintRail();
  paintZoomChrome();
}

function brushMeta(id) {
  return BRUSHES.find((item) => item[0] === id) || BRUSHES[0];
}

function brushButton() {
  const [, label, icon] = brushMeta(state.brush);
  return railButton(label, openBrushModal, {
    icon,
    pressed: brushModal ? !brushModal.hidden : false,
    disabled: locked(),
  });
}

function strokeButton() {
  const text = strokeMmText(strokeWidth());
  const button = railButton(`Grosor ${text} mm`, openStrokeModal, {
    icon: "line_weight",
    pressed: strokeModal ? !strokeModal.hidden : false,
    disabled: locked(),
  });
  button.dataset.strokeWidth = "";
  return button;
}

function openStrokeModal() {
  if (!strokeModal || locked()) return;
  if (colorModal) colorModal.hidden = true;
  if (brushModal) brushModal.hidden = true;
  paintStrokeWidths(strokeModal.querySelector("[data-stroke-widths]"));
  strokeModal.hidden = false;
  paintRail();
  paintZoomChrome();
  strokeModal.querySelector("input")?.focus();
}

function closeStrokeModal() {
  if (!strokeModal) return;
  strokeModal.hidden = true;
  paintRail();
  paintZoomChrome();
}

function openBrushModal() {
  if (!brushModal) return;
  if (colorModal) colorModal.hidden = true;
  if (strokeModal) strokeModal.hidden = true;
  brushModal.querySelectorAll("[data-brush]").forEach((node) => {
    node.setAttribute("aria-pressed", String(node.getAttribute("data-brush") === state.brush));
  });
  brushModal.hidden = false;
  paintRail();
  paintZoomChrome();
  brushModal.querySelector(`[data-brush="${state.brush}"]`)?.focus();
}

function closeBrushModal() {
  if (!brushModal) return;
  brushModal.hidden = true;
  paintRail();
  paintZoomChrome();
}

function pickBrush(id) {
  state.brush = id;
  state.inkOpacity = 1;
  state.tool = "draw";
  rememberChoice(BRUSH_KEY, state.brush);
  closeBrushModal();
}

function inkForSheet(index) {
  if (index === state.sheetIndex && state.inkReady) return inkSvgFromLayers(state.layers);
  const saved = (state.payload?.inks || []).find((item) => item.index === index);
  return readLocalInk(planDay, section, index) || saved?.svg || "";
}

function composedSheetSvg(backgroundSvg, inkSvg) {
  const html = printSvgDocument(backgroundSvg, inkSvg);
  const match = html.match(/<svg[\s\S]*<\/svg>/i);
  return match ? match[0] : backgroundSvg;
}

function rasterSvg(svg, crop, opts = {}) {
  return new Promise((resolve, reject) => {
    const img = new Image();
    let source = svg;
    if (crop && Number(crop.w) > 0 && Number(crop.h) > 0) {
      source = source.replace(/viewBox="[^"]*"/, `viewBox="${crop.x} ${crop.y} ${crop.w} ${crop.h}"`);
    }
    const url = URL.createObjectURL(new Blob([source], { type: "image/svg+xml;charset=utf-8" }));
    img.onload = () => {
      const cap = Number(opts.max) > 0 ? Number(opts.max) : 0;
      let width = cap || 1200;
      let height = Math.round((width * HOMEWORK_PAGE_H) / HOMEWORK_PAGE_W);
      if (crop && Number(crop.w) > 0 && Number(crop.h) > 0) {
        const scale = 1200 / HOMEWORK_PAGE_W;
        width = Math.max(1, Math.round(crop.w * scale));
        height = Math.max(1, Math.round(crop.h * scale));
        const short = Math.min(width, height);
        if (short < 64) {
          const grow = 64 / short;
          width = Math.max(1, Math.round(width * grow));
          height = Math.max(1, Math.round(height * grow));
        }
        if (cap > 0 && (width > cap || height > cap)) {
          const fit = cap / Math.max(width, height);
          width = Math.max(1, Math.round(width * fit));
          height = Math.max(1, Math.round(height * fit));
        }
      }
      const canvas = document.createElement("canvas");
      canvas.width = width;
      canvas.height = height;
      const ctx = canvas.getContext("2d");
      if (!ctx) {
        URL.revokeObjectURL(url);
        reject(new Error("imagen"));
        return;
      }
      ctx.fillStyle = "#ffffff";
      ctx.fillRect(0, 0, width, height);
      ctx.drawImage(img, 0, 0, width, height);
      URL.revokeObjectURL(url);
      const type = opts.type || "image/png";
      canvas.toBlob((blob) => (blob ? resolve(blob) : reject(new Error("imagen"))), type, opts.quality);
    };
    img.onerror = () => {
      URL.revokeObjectURL(url);
      reject(new Error("imagen"));
    };
    img.src = url;
  });
}

function openReviewDialog(transcript, pdfBase64, filename, attempt, score, items, workflow) {
  const host = el("div", { class: "homework-task__modal homework-task__modal--grade" });
  const dialog = el("div", {
    class: "homework-task__dialog homework-task__dialog--grade",
    role: "dialog",
    "aria-modal": "true",
    "aria-labelledby": "homework-review-title",
  });
  const head = el("div", { class: "homework-task__dialog-head" });
  const mean = reviewMean(score, items);
  const band = scoreBand(mean);
  const verdict = scoreVerdict(mean);
  const titleText = Number.isFinite(mean) ? `Revisión · ${mean}` : "Lo que escribió";
  const title = el("p", { class: "homework-task__dialog-title", id: "homework-review-title" }, titleText);
  const close = el("button", { type: "button", title: "Cerrar", "aria-label": "Cerrar" });
  close.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "close"));
  const closeHost = () => host.remove();
  close.addEventListener("click", closeHost);
  head.append(title, close);
  const body = el("div", { class: "homework-task__transcript" });
  const verdictLine = verdict ? el("p", {
    class: "homework-task__verdict",
    "data-mark": band,
  }, `Saliste ${verdict}.`) : null;
  if (Array.isArray(items) && items.length) {
    for (const item of items) {
      const block = el("article", { class: "homework-task__transcript-item" });
      const ask = el("p", { class: "homework-task__transcript-ask" });
      const correct = item.correct === true;
      const missed = item.correct === false;
      if (correct || missed) {
        ask.append(el("span", {
          class: "material-symbols-outlined homework-task__mark",
          "data-mark": correct ? "ok" : "bad",
          "aria-label": correct ? "Bien" : "Mal",
        }, correct ? "check" : "close"));
      }
      ask.append(el("strong", {}, String(item.prompt || "").trim() || "Pregunta"));
      block.append(ask);
      for (const line of reviewStoryLines(item)) block.append(el("p", {}, line));
      if (item.image) {
        block.append(el("img", { alt: "El dibujo", src: `data:image/png;base64,${item.image}` }));
      }
      body.append(block);
    }
  } else {
    body.append(el("p", {}, transcript || ""));
  }
  const cartoon = verdictCartoon(band);
  const art = cartoon ? el("img", {
    class: "homework-task__verdict-art",
    src: cartoon.src,
    alt: cartoon.alt,
  }) : null;
  const side = el("aside", { class: "homework-task__grade-side" });
  if (verdictLine) side.append(verdictLine);
  if (art) side.append(art);
  const copy = copyProcessButton(workflow);
  copy.textContent = "Copiar";
  const pass = band !== "mid" && band !== "bad";
  const again = el("button", {
    type: "button",
    class: "button",
    title: pass ? "Continuar" : "Repetir",
  }, pass ? "Continuar" : "Repetir");
  again.addEventListener("click", () => {
    closeHost();
    if (!pass) setTool("draw");
  });
  const actions = el("div", { class: "homework-task__grade-actions" });
  actions.append(copy, again);
  const main = el("div", { class: "homework-task__grade-main" });
  main.append(body, actions);
  const split = el("div", { class: "homework-task__grade-split" });
  split.append(side, main);
  dialog.append(head, split);
  host.append(dialog);
  host.addEventListener("click", (event) => {
    if (event.target === host) closeHost();
  });
  document.body.append(host);
  close.focus();
}

function reviewStoryLines(item) {
  const ask = String(item.prompt || "").trim();
  const raw = String(item.cuento || "").trim();
  const lines = raw
    ? raw.split(/\n+/).map((line) => line.trim()).filter(Boolean)
    : [];
  if (lines.length) {
    return lines.filter((line) => line !== ask);
  }
  const wrote = String(item.answer || "").trim();
  const story = [
    wrote
      ? `Tú escribiste «${wrote}».`
      : "La raya quedó vacía. No se leyó lo que escribiste.",
  ];
  if (item.correct) story.push("Lo que escribiste es el dato que la clase pide en esa pregunta.");
  else story.push(String(item.narration || "").trim() || "Falta el hecho que la clase cuenta para esta pregunta. Vuelve a leer esa parte y escribe ese dato.");
  return story;
}

function closeTutorGrade() {
  document.removeEventListener("keydown", onTutorGradeKey);
  if (!gradeHost) return;
  gradeHost.remove();
  gradeHost = null;
  paintTime();
}

function onTutorGradeKey(event) {
  if (event.key === "Escape") closeTutorGrade();
}

function openTutorGrade() {
  closeTutorGrade();
  const host = el("div", { class: "homework-task__modal" });
  const dialog = el("div", {
    class: "homework-task__dialog",
    role: "dialog",
    "aria-modal": "true",
    "aria-labelledby": "homework-grade-title",
  });
  const head = el("div", { class: "homework-task__dialog-head" });
  const title = el("p", { class: "homework-task__dialog-title", id: "homework-grade-title" }, "Nota");
  const close = el("button", { type: "button", title: "Cerrar", "aria-label": "Cerrar" });
  close.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "close"));
  close.addEventListener("click", closeTutorGrade);
  head.append(title, close);
  const form = el("form", { class: "homework-task__grade" });
  const scoreLabel = el("label");
  scoreLabel.append(document.createTextNode("Nota"));
  const scoreInput = el("input", {
    type: "number",
    name: "score",
    min: "0",
    max: "100",
    step: "1",
    inputmode: "numeric",
    required: "",
    "aria-label": "Nota",
  });
  const known = gradedAttempt(state.attempts?.[`d${planDay}:${section}`])?.score;
  const stored = state.scores?.[`d${planDay}:${section}`];
  const current = Number.isInteger(known) ? known : stored;
  if (Number.isInteger(current)) scoreInput.value = String(current);
  scoreLabel.append(scoreInput);
  const passwordLabel = el("label");
  passwordLabel.append(document.createTextNode("Contraseña"));
  const passwordInput = el("input", {
    type: "password",
    name: "password",
    autocomplete: "new-password",
    required: "",
    "aria-label": "Contraseña",
  });
  passwordLabel.append(passwordInput);
  const submit = el("button", { type: "submit" }, "Guardar la nota");
  form.append(scoreLabel, passwordLabel, submit);
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    void saveTutorGrade(scoreInput, passwordInput, submit);
  });
  dialog.append(head, form);
  host.append(dialog);
  host.addEventListener("click", (event) => {
    if (event.target === host) closeTutorGrade();
  });
  document.addEventListener("keydown", onTutorGradeKey);
  document.body.append(host);
  gradeHost = host;
  paintTime();
  scoreInput.focus();
}

async function saveTutorGrade(scoreInput, passwordInput, submit) {
  const rawScore = scoreInput.value.trim();
  const score = Number(rawScore);
  if (!/^\d{1,3}$/.test(rawScore) || !Number.isInteger(score) || score > 100) {
    showErrorModal({ message: "La nota es un número del 0 al 100.", local: true });
    return;
  }
  const password = passwordInput.value;
  passwordInput.value = "";
  if (!password) {
    showErrorModal({ message: "Escribe la contraseña.", local: true });
    return;
  }
  submit.disabled = true;
  try {
    const res = await apiSend("/eoschool/curriculum/activities/score", {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        studentKey,
        dayId: `d${planDay}`,
        sectionId: section,
        score,
        key: password,
      }),
    });
    if (res.status === 403) {
      showErrorModal({ message: "La contraseña no es válida.", requestId: res.requestId });
      return;
    }
    if (res.status < 200 || res.status >= 300) {
      showErrorModal({
        message: res.data?.message || "No se pudo guardar la nota.",
        requestId: res.requestId,
      });
      return;
    }
    forgetScores();
    if (dayPassed(planDay)) {
      if (state.payload) {
        state.payload.readOnly = true;
        state.payload.locked = true;
      }
      timeStopped = true;
      timeAnchor = 0;
      paintTime();
    }
    paintRail();
    closeTutorGrade();
    void flushTime();
  } catch (err) {
    showErrorModal({ message: err instanceof Error ? err.message : "No se pudo guardar la nota." });
  } finally {
    submit.disabled = false;
  }
}

function wait(ms) {
  return new Promise((resolve) => window.setTimeout(resolve, ms));
}

function applyReviewResult(data) {
  const score = Number(data?.score);
  placeReviewedItems(data?.items);
  paintZoomHits();
  forgetScores();
  rememberReviewScore(score);
  openReviewDialog(data.transcript, data.pdf_base64, data.filename, data.attempt, data.score, data.items, data.workflow);
  void loadScores().then(() => {
    rememberReviewScore(score);
    seedRegionScores();
    paintZoomHits();
  }).catch(() => {});
}

let reviewWatch = null;

function openReviewProgress(title) {
  closeReviewProgress();
  const host = el("div", {
    class: "homework-review-progress",
    role: "dialog",
    "aria-modal": "true",
    "aria-labelledby": "homework-review-progress-title",
  });
  const box = el("div", { class: "homework-task__dialog" });
  const step = el("p", { class: "homework-review-progress__step" }, "Preparando la revisión");
  const waitLine = el("p", { class: "homework-review-progress__wait" }, "En este paso desde hace 0 s");
  const track = el("div", { class: "homework-review-progress__track" });
  const fill = el("div", { class: "homework-review-progress__fill" });
  track.append(fill);
  const count = el("p", { class: "homework-review-progress__count" }, "");
  const cancel = el("button", { type: "button", class: "button" }, "Cancelar");
  box.append(
    el("p", { class: "homework-task__dialog-title", id: "homework-review-progress-title" }, title),
    step,
    waitLine,
    track,
    count,
    cancel,
  );
  host.append(box);
  document.body.append(host);
  holdOverlayClick(host);
  reviewWatch = { host, step, waitLine, fill, count, cancelled: false, stepText: "", stepAt: Date.now(), id: "" };
  cancel.addEventListener("click", () => { void cancelReviewWatch(); });
  reviewWatch.timer = window.setInterval(paintReviewWait, 1000);
}

function paintReviewProgress(done, total, step) {
  const watch = reviewWatch;
  if (!watch || watch.cancelled) return;
  const text = String(step || "").trim() || "Preparando la revisión";
  if (text !== watch.stepText) {
    watch.stepText = text;
    watch.stepAt = Date.now();
    watch.step.textContent = text;
  }
  const ratio = total > 0 ? Math.max(0, Math.min(1, done / total)) : 0;
  watch.fill.style.transform = `scaleX(${ratio})`;
  watch.count.textContent = total > 0 ? `${done} de ${total}` : "";
  paintReviewWait();
}

function paintReviewWait() {
  const watch = reviewWatch;
  if (!watch) return;
  const seconds = Math.max(0, Math.round((Date.now() - watch.stepAt) / 1000));
  watch.waitLine.textContent = `En este paso desde hace ${seconds} s`;
}

function closeReviewProgress() {
  const watch = reviewWatch;
  if (!watch) return;
  window.clearInterval(watch.timer);
  watch.host.remove();
  reviewWatch = null;
}

function reviewStopped() {
  return !reviewWatch || reviewWatch.cancelled;
}

async function cancelReviewWatch() {
  const watch = reviewWatch;
  if (!watch || watch.cancelled) return;
  watch.cancelled = true;
  const id = watch.id;
  if (id) {
    await apiSend("/eoschool/curriculum/homework/review-cancel", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ id }),
    }, { timeoutMs: 15000 });
  }
  if (reviewWatch === watch) closeReviewProgress();
}

function reviewPollFailed(status) {
  return status === 0 || status === 502 || status === 503 || status === 504;
}

async function watchReview(id) {
  if (reviewWatch) reviewWatch.id = id;
  const deadline = Date.now() + (20 * 60 * 1000);
  while (Date.now() < deadline) {
    if (reviewStopped()) return { cancelled: true };
    await wait(400);
    if (reviewStopped()) return { cancelled: true };
    const st = await apiSend(
      `/eoschool/curriculum/homework/review?id=${encodeURIComponent(id)}`,
      { method: "GET" },
      { timeoutMs: 20000 },
    );
    if (reviewStopped()) return { cancelled: true };
    if (reviewPollFailed(st.status)) continue;
    if (st.status < 200 || st.status >= 300) {
      return { error: st.data?.message || "La revisión se interrumpió.", requestId: st.requestId };
    }
    const done = Number(st.data.done) || 0;
    const total = Number(st.data.total) || 0;
    paintReviewProgress(done, total, st.data.step);
    state.reviewProgress = total > 0 ? `${done}/${total}` : "…";
    paintSheetRail();
    if (st.data.status === "cancelled") return { cancelled: true };
    if (st.data.status === "error") {
      return { error: st.data.message || "No se pudo revisar.", requestId: st.requestId };
    }
    if (st.data.status === "done") return { data: st.data };
  }
  return { error: "La revisión tardó demasiado." };
}

async function reviewTask() {
  if (state.reviewing || reviewClosed()) return;
  commitDraft();
  state.reviewing = true;
  state.reviewProgress = "…";
  openReviewProgress("Revisando la clase");
  paintReviewProgress(0, 0, "Armando las hojas");
  paintSheetRail();
  try {
    const fd = new FormData();
    fd.append("studentKey", studentKey);
    fd.append("planDay", String(planDay));
    fd.append("section", section);
    const rasters = await Promise.all(state.payload.sheets.map(async (item) => {
      if (evidenceSheet(item)) return null;
      const svg = composedSheetSvg(item.backgroundSvg || "", inkForSheet(item.index));
      const blob = await rasterSvg(svg);
      return { index: item.index, blob };
    }));
    for (const item of rasters) {
      if (!item) continue;
      fd.append("images", item.blob, `hoja-${item.index}.png`);
    }
    if (reviewStopped()) return;
    const res = await apiSend(
      "/eoschool/curriculum/homework/review",
      { method: "POST", body: fd },
      { timeoutMs: 60000 },
    );
    if (reviewStopped()) return;
    if (res.status < 200 || res.status >= 300) {
      closeReviewProgress();
      showErrorModal({
        message: res.data?.message || "No se pudo revisar la tarea.",
        requestId: res.requestId,
      });
      return;
    }
    const id = res.data?.id;
    if (!id) {
      closeReviewProgress();
      showErrorModal({ message: "No se pudo revisar la tarea.", requestId: res.requestId });
      return;
    }
    const watched = await watchReview(id);
    if (watched.cancelled || reviewStopped()) return;
    closeReviewProgress();
    if (watched.error) {
      showErrorModal({ message: watched.error, requestId: watched.requestId });
      return;
    }
    applyReviewResult(watched.data);
  } catch (err) {
    closeReviewProgress();
    showErrorModal({ message: err instanceof Error ? err.message : "No se pudo revisar la tarea." });
  } finally {
    closeReviewProgress();
    state.reviewing = false;
    state.reviewProgress = "";
    paintRail();
  }
}

function emptyEvidenceSheet() {
  return evidenceSheet(sheet()) && photoCount() === 0;
}

async function printSheet() {
  if (emptyEvidenceSheet()) return;
  let background = sheet()?.backgroundSvg || "";
  if (evidenceSheet(sheet())) {
    background = svgWithPhotoData(background, await photoDataURLs(photosOnSheet(sheet())));
  }
  const inkSvg = state.reviewOn || evidenceSheet(sheet()) ? "" : inkSvgFromLayers(state.layers);
  const html = printSvgDocument(background, inkSvg);
  const frame = window.open("", "tarea-print");
  if (!frame) {
    showErrorModal({ message: "El navegador bloqueó la ventana de impresión.", local: true });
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

function strokeWidth() {
  const mm = Number(state.strokeMm);
  if (mm >= STROKE_MIN && mm <= STROKE_MAX) return Math.round(mm * 100) / 100;
  return 0.125;
}

function strokeMmText(mm) {
  return mm.toFixed(2).replace(/0+$/, "").replace(/\.$/, "").replace(".", ",");
}

function paintStrokeWidths(host) {
  if (!host) return;
  const label = el("span", {});
  const input = el("input", {
    type: "range",
    min: String(STROKE_MIN),
    max: String(STROKE_MAX),
    step: "0.01",
    value: String(strokeWidth()),
    "aria-label": "Grosor del trazo",
  });
  const show = (mm) => {
    label.textContent = `${strokeMmText(mm)} mm`;
    input.value = String(mm);
    input.title = `Grosor ${strokeMmText(mm)} mm`;
  };
  input.addEventListener("input", () => {
    state.strokeMm = Math.round(Number(input.value) * 100) / 100;
    rememberStroke();
    document.querySelectorAll(".homework-task__widths").forEach((row) => {
      const range = row.querySelector("input");
      const text = row.querySelector("span");
      if (range && range !== input) range.value = String(state.strokeMm);
      if (text) text.textContent = `${strokeMmText(state.strokeMm)} mm`;
    });
    show(state.strokeMm);
    const button = document.querySelector("[data-stroke-width]");
    if (button) {
      const label = `Grosor ${strokeMmText(state.strokeMm)} mm`;
      button.title = label;
      button.setAttribute("aria-label", label);
    }
  });
  host.replaceChildren(label, input);
  show(strokeWidth());
}

function strokeGauge() {
  const text = strokeMmText(strokeWidth());
  const gauge = el("span", {
    class: "homework-task__stroke",
    title: `Grosor ${text} mm`,
    "aria-label": `Grosor ${text} milímetros`,
  });
  gauge.append(document.createTextNode(text), el("span", {}, "mm"));
  return gauge;
}

function latestAttempt(attempts) {
  if (!Array.isArray(attempts)) return null;
  let best = null;
  for (const item of attempts) {
    if (!item || !Number.isInteger(item.n)) continue;
    if (!Array.isArray(item.items) || item.items.length === 0) continue;
    if (!best || item.n > best.n) best = item;
  }
  return best;
}

function attemptCarriesGrade(item) {
  if (!item || !Number.isInteger(item.n) || item.n < 1) return false;
  if (Number.isInteger(item.score) && item.score > 0) return true;
  const rows = Array.isArray(item.items) ? item.items : [];
  if (rows.some((row) => row && (row.correct === true || row.correct === false))) return true;
  return typeof item.summary === "string" && item.summary.trim() !== "" && rows.length > 0 && Number.isInteger(item.score);
}

function gradedAttempt(attempts) {
  if (!Array.isArray(attempts)) return null;
  let best = null;
  for (const item of attempts) {
    if (!attemptCarriesGrade(item)) continue;
    if (!best || item.n > best.n) best = item;
  }
  return best;
}

function gradeItems(record, attempts) {
  const latest = latestAttempt(attempts);
  const items = latest?.items || record?.items || [];
  return { summary: latest?.summary || record?.summary || "", items, score: latest?.score };
}

function openGrade(label, score, record, attempts) {
  const read = gradeItems(record, attempts);
  const host = el("div", { class: "homework-task__modal" });
  const dialog = el("div", {
    class: "homework-task__dialog",
    role: "dialog",
    "aria-modal": "true",
    "aria-labelledby": "homework-grade-title",
  });
  const head = el("div", { class: "homework-task__dialog-head" });
  const shown = Number.isInteger(read.score) ? read.score : score;
  const title = el("p", { class: "homework-task__dialog-title", id: "homework-grade-title" }, `${label} · ${shown}`);
  const close = el("button", { type: "button", title: "Cerrar", "aria-label": "Cerrar" });
  close.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "close"));
  const closeHost = () => host.remove();
  close.addEventListener("click", closeHost);
  head.append(title, close);
  const body = el("div", { class: "homework-task__transcript" });
  body.append(el("p", {}, read.summary || "Este puntaje no tiene una explicación."));
  for (const item of read.items) {
    const row = el("article", { class: "eoschool-curriculum-activity__answer" });
    const correct = item.correct === true;
    const missed = item.correct === false;
    if (correct || missed) {
      row.dataset.curriculumScoreMark = correct ? "ok" : "bad";
      const mark = el("span", {
        class: "eoschool-curriculum-activity__mark",
        "data-curriculum-score-mark": correct ? "ok" : "bad",
        "aria-label": correct ? "Bien" : "Mal",
      });
      mark.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, correct ? "check" : "close"));
      row.append(mark);
    }
    const copy = el("div", { class: "eoschool-curriculum-activity__answer-copy" });
    if (item.prompt) copy.append(el("p", {}, item.prompt));
    copy.append(el("p", {}, item.answer ? item.answer : "En blanco"));
    if (missed && item.note) copy.append(el("p", {}, item.note));
    row.append(copy);
    body.append(row);
  }
  dialog.append(head, body);
  host.append(dialog);
  host.addEventListener("click", (event) => {
    if (event.target === host) closeHost();
  });
  document.body.append(host);
  close.focus();
}

async function openAttempts() {
  if (!planDay || !section) {
    showErrorModal({ message: "Abre una materia para ver sus intentos.", local: true });
    return;
  }
  const q = new URLSearchParams({ studentKey, planDay: String(planDay), section });
  const res = await apiSend(`/eoschool/curriculum/homework/attempts?${q}`, { cache: "no-store" });
  if (res.status < 200 || res.status >= 300) {
    showErrorModal({ message: res.data?.message || "No se pudieron leer los intentos.", requestId: res.requestId });
    return;
  }
  const host = el("div", { class: "homework-task__modal" });
  const dialog = el("div", {
    class: "homework-task__dialog",
    role: "dialog",
    "aria-modal": "true",
    "aria-labelledby": "homework-attempts-title",
  });
  const head = el("div", { class: "homework-task__dialog-head" });
  const title = el("p", { class: "homework-task__dialog-title", id: "homework-attempts-title" }, "Intentos");
  const close = el("button", { type: "button", title: "Cerrar", "aria-label": "Cerrar" });
  close.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "close"));
  const closeHost = () => host.remove();
  close.addEventListener("click", closeHost);
  head.append(title, close);
  const body = el("div", { class: "homework-task__transcript" });
  const attempts = res.data.attempts || [];
  if (!attempts.length) body.append(el("p", {}, "Todavía no hay un intento corregido."));
  for (const attempt of attempts) {
    const block = el("article", {});
    block.append(el("p", {}, `Intento ${attempt.n} · ${attempt.score}`));
    if (attempt.summary) block.append(el("p", {}, attempt.summary));
    body.append(block);
  }
  dialog.append(head, body);
  for (const attempt of attempts) {
    if (attempt.n === 2) continue;
    const view = el("button", { type: "button" }, `Ver intento ${attempt.n}`);
    view.addEventListener("click", () => { void showSavedAttempt(attempt.n, closeHost); });
    dialog.append(view);
  }
  if (attempts.length) {
    const reprint = el("button", { type: "button" }, "Ver intento 2");
    reprint.addEventListener("click", () => { void showSavedAttempt(2, closeHost); });
    dialog.append(reprint);
  }
  if (canLock() && Number.isInteger(res.data.next) && res.data.next >= 2) {
    const start = el("button", { type: "button" }, res.data.next === 3 ? "Escribir las que faltan" : `Hacer intento ${res.data.next}`);
    start.addEventListener("click", () => { void startAttempt(res.data.next, closeHost); });
    dialog.append(start);
  }
  host.append(dialog);
  host.addEventListener("click", (event) => {
    if (event.target === host) closeHost();
  });
  root.append(host);
  close.focus();
}

async function showSavedAttempt(n, closeHost) {
  const q = new URLSearchParams({ studentKey, planDay: String(planDay), section, n: String(n) });
  const res = await apiSend(`/eoschool/curriculum/homework/attempts?${q}`, { cache: "no-store" });
  const sheets = (res.data?.sheets || []).map((item) => ({
    index: item.index,
    backgroundSvg: item.backgroundSvg,
    kind: item.kind || "",
  }));
  if (res.status < 200 || res.status >= 300 || !sheets.length) {
    showErrorModal({ message: res.data?.message || "No se pudo abrir ese intento.", requestId: res.requestId });
    return;
  }
  state.savedView = {
    kind: res.data.kind === "drawing" ? "drawing" : "reprint",
    sheets,
    inks: res.data.inks || [],
    photos: res.data.photos || [],
  };
  state.reviewOn = false;
  state.reviewSheets = null;
  state.sheetIndex = sheets[0].index;
  closeHost();
  closeClassRead();
  paintBackground();
  paintInk();
  paintRail();
  applyScale();
}

async function startAttempt(n, closeHost) {
  const res = await apiSend("/eoschool/curriculum/homework/attempt", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ studentKey, planDay, section }),
  });
  if (res.status < 200 || res.status >= 300) {
    showErrorModal({ message: res.data?.message || "No se pudo abrir el intento.", requestId: res.requestId });
    return;
  }
  await forgetSection(planDay, section);
  sheetCache.delete(sheetKey(planDay, section));
  state.reviewOn = false;
  state.reviewSheets = null;
  state.savedView = null;
  state.undo = [];
  closeHost();
  await showSection(section, 1);
}

function sheetRegions() {
  const rows = sheet()?.regions;
  if (!Array.isArray(rows)) return [];
  const out = [];
  for (const region of rows) {
    const x = Number(region?.x);
    const y = Number(region?.y);
    const w = Number(region?.w);
    const h = Number(region?.h);
    if (!Number.isFinite(x) || !Number.isFinite(y) || !Number.isFinite(w) || !Number.isFinite(h) || w <= 0 || h <= 0) continue;
    const promptH = Number(region?.promptH);
    const inkW = Number(region?.inkW);
    const inkH = Number(region?.inkH);
    const row = {
      id: String(region.id || ""),
      sheet: state.sheetIndex,
      x, y, w, h,
      promptH: Number.isFinite(promptH) && promptH > 0 ? promptH : h,
    };
    if (Number.isFinite(inkW) && inkW > 0 && Number.isFinite(inkH) && inkH > 0) {
      row.inkX = Number(region.inkX);
      row.inkY = Number(region.inkY);
      row.inkW = inkW;
      row.inkH = inkH;
    }
    if (region.exercise) row.exercise = String(region.exercise);
    if (Number.isFinite(Number(region.a))) row.a = Number(region.a);
    if (Number.isFinite(Number(region.b))) row.b = Number(region.b);
    if (region.dictate) {
      row.dictate = true;
      row.dict = Number(region.dict) || 0;
      row.lines = (Array.isArray(region.lines) ? region.lines : []).map((line) => ({
        i: Number(line?.i),
        x: Number(line?.x),
        y: Number(line?.y),
        w: Number(line?.w),
        h: Number(line?.h),
      })).filter((line) => Number.isFinite(line.i) && line.w > 0 && line.h > 0);
    }
    out.push(row);
  }
  return out;
}

function scoreBand(score) {
  const n = Number(score);
  if (!Number.isFinite(n)) return "";
  if (n > 70) return "ok";
  if (n >= 50) return "mid";
  return "bad";
}

function scoreVerdict(score) {
  const band = scoreBand(score);
  if (band === "ok") return "aprobado";
  if (band === "mid") return "golpeado";
  if (band === "bad") return "raspado";
  return "";
}

function verdictCartoon(band) {
  if (band === "ok") return { src: "/img/verdict-aprobado.jpg", alt: "Caricatura contenta" };
  if (band === "mid") return { src: "/img/verdict-golpeado.jpg", alt: "Caricatura golpeada" };
  if (band === "bad") return { src: "/img/verdict-raspado.jpg", alt: "Caricatura embromada" };
  return null;
}

function reviewMean(score, items) {
  const n = Number(score);
  if (Number.isFinite(n) && n >= 0 && n <= 100) return Math.round(n);
  if (!Array.isArray(items)) return null;
  const nums = [];
  for (const item of items) {
    const value = itemScore(item);
    if (Number.isInteger(value)) nums.push(value);
  }
  if (!nums.length) return null;
  return Math.round(nums.reduce((sum, value) => sum + value, 0) / nums.length);
}

function itemScore(item) {
  if (!item || item.score == null || item.score === "") {
    if (item?.correct === true) return 100;
    if (item?.correct === false) return 0;
    return null;
  }
  const n = Number(item.score);
  if (!Number.isInteger(n) || n < 0 || n > 100) return null;
  return n;
}

function normPrompt(text) {
  return String(text || "").replace(/\s+/g, " ").trim();
}

function unitPlain(unit) {
  const parts = [];
  const re = /<text\b[^>]*>([^<]*)<\/text>/g;
  let match;
  const svg = String(unit?.svg || "");
  while ((match = re.exec(svg))) {
    const line = match[1].replace(/&amp;/g, "&").replace(/&lt;/g, "<").replace(/&gt;/g, ">").trim();
    if (line) parts.push(line);
  }
  return normPrompt(parts.join(" "));
}

function scoreSlot(page, id) {
  return `${planDay}:${section}:${page}:${id}`;
}

function rememberScore(page, id, prompt, saved) {
  if (!saved || !Number.isInteger(saved.score)) return;
  if (page && id) {
    const slot = scoreSlot(page, id);
    if (!regionScores.has(slot)) regionScores.set(slot, saved);
  }
  if (id && !regionScores.has(`${planDay}:${section}:id:${id}`)) {
    regionScores.set(`${planDay}:${section}:id:${id}`, saved);
  }
  const key = normPrompt(prompt);
  if (key) scoreByPrompt.set(`${planDay}:${section}:${key}`, saved);
}

function reviewedItems() {
  const key = `d${planDay}:${section}`;
  const attempt = latestAttempt(state.attempts?.[key]);
  return attempt?.items || state.records?.[key]?.items || [];
}

function scoreSaved(item) {
  const score = itemScore(item);
  if (!Number.isInteger(score)) return null;
  return {
    score,
    correct: item.correct === true,
    prompt: item.prompt || "",
    answer: item.answer || "",
    narration: item.note || item.narration || "",
    cuento: item.cuento || "",
  };
}

function seedRegionScores() {
  const questions = classQuestions();
  reviewedItems().forEach((item, index) => {
    const saved = scoreSaved(item);
    if (!saved) return;
    const page = Number(item.page) || questions[index]?.sheet || 0;
    const id = String(item.region || questions[index]?.id || "");
    rememberScore(page, id, saved.prompt, saved);
  });
}

function placeReviewedItems(items) {
  if (!Array.isArray(items)) return;
  const questions = classQuestions();
  items.forEach((item, index) => {
    const saved = scoreSaved(item);
    if (!saved) return;
    const page = Number(item.page) || questions[index]?.sheet || state.sheetIndex;
    const id = String(item.region || questions[index]?.id || "");
    rememberScore(page, id, saved.prompt || item.prompt, saved);
  });
}

function rememberReviewScore(score) {
  const n = Number(score);
  const key = `d${planDay}:${section}`;
  if (!planDay || !section || !Number.isInteger(n)) return;
  if (!state.scores) state.scores = {};
  state.scores[key] = n;
}

function savedForRegion(region, index, regions) {
  const direct = regionScores.get(regionScoreKey(region))
    || (region.id ? regionScores.get(`${planDay}:${section}:id:${region.id}`) : null);
  if (direct) return direct;
  const unit = (sheet()?.units || []).find((item) => String(item?.id || "") === region.id);
  const prompt = unitPlain(unit);
  if (prompt) {
    const hit = scoreByPrompt.get(`${planDay}:${section}:${prompt}`);
    if (hit) return hit;
  }
  const items = reviewedItems();
  if (items.length === regions.length) {
    const saved = scoreSaved(items[index]);
    if (saved) return saved;
  }
  return null;
}

function appendScoreBadge(parent, region, saved) {
  if (!parent) return;
  const badge = document.createElementNS(SVG_NS, "g");
  if (parent === zoomInk) badge.setAttribute("class", "homework-task__dictate-score");
  badge.setAttribute("pointer-events", "none");
  const mark = document.createElementNS(SVG_NS, "rect");
  const boxW = Math.min(8, region.w);
  const boxH = Math.min(4.2, region.h);
  const band = scoreBand(saved.score);
  mark.setAttribute("class", "homework-task__score-box");
  mark.setAttribute("data-mark", band);
  mark.setAttribute("x", String(region.x + region.w - boxW));
  mark.setAttribute("y", String(region.y));
  mark.setAttribute("width", String(boxW));
  mark.setAttribute("height", String(boxH));
  const text = document.createElementNS(SVG_NS, "text");
  text.setAttribute("x", String(region.x + region.w - boxW / 2));
  text.setAttribute("y", String(region.y + boxH * 0.75));
  text.setAttribute("text-anchor", "middle");
  text.setAttribute("font-size", String(Math.min(2.4, boxH * 0.62)));
  text.setAttribute("fill", band === "bad" ? "#f8fafc" : "#14281a");
  text.textContent = String(saved.score);
  badge.append(mark, text);
  parent.append(badge);
}

function paintScoreBadge(region, saved) {
  appendScoreBadge(zoomHits, region, saved);
}

function paintZoomHits() {
  if (!zoomHits) return;
  zoomHits.replaceChildren();
  seedRegionScores();
  if (!activitySheet()) return;
  const regions = sheetRegions();
  const open = !locked() && activitySheet();
  if (open) {
    for (const region of regions) {
      const rect = document.createElementNS(SVG_NS, "rect");
      rect.setAttribute("x", String(region.x));
      rect.setAttribute("y", String(region.y));
      rect.setAttribute("width", String(region.w));
      rect.setAttribute("height", String(region.promptH || region.h));
      rect.addEventListener("pointerdown", (event) => {
        event.preventDefault();
        event.stopPropagation();
        openZoom(region);
      });
      zoomHits.append(rect);
    }
  }
  if (!activitySheet()) return;
  regions.forEach((region, index) => {
    if (region.dictate && region.lines?.length) {
      for (const line of region.lines) {
        const saved = dictateScores.get(dictateScoreKey(region.dict, line.i));
        if (saved && Number.isInteger(saved.score)) paintScoreBadge(line, saved);
      }
      return;
    }
    const saved = savedForRegion(region, index, regions);
    if (saved && Number.isInteger(saved.score)) paintScoreBadge(region, saved);
  });
}

function regionScoreKey(region) {
  if (!region) return "";
  const page = region.sheet || state.sheetIndex;
  return `${planDay}:${section}:${page}:${region.id}`;
}

function stepRegionZoom(factor) {
  state.regionZoom = clampZoom((state.regionZoom || 1) * factor);
  paintRegionZoom(true);
}

function paintRegionZoom(keep) {
  const body = zoomModal?.querySelector(".homework-task__zoom-body");
  const stage = zoomModal?.querySelector(".homework-task__zoom-stage");
  if (!body || !stage || !zoomInk || !state.zoomRegion) return;
  const region = state.zoomRegion;
  const frame = zoomView(region);
  const style = getComputedStyle(body);
  const availW = body.clientWidth - (parseFloat(style.paddingLeft) || 0) - (parseFloat(style.paddingRight) || 0);
  const availH = body.clientHeight - (parseFloat(style.paddingTop) || 0) - (parseFloat(style.paddingBottom) || 0);
  if (availW <= 0 || availH <= 0 || frame.w <= 0 || frame.h <= 0) return;
  const prevW = Math.max(body.scrollWidth, 1);
  const prevH = Math.max(body.scrollHeight, 1);
  const fitWidth = Boolean(region.dictate);
  const cx = keep ? (body.scrollLeft + body.clientWidth / 2) / prevW : 0.5;
  const cy = keep ? (body.scrollTop + body.clientHeight / 2) / prevH : (fitWidth ? 0 : 0.5);
  stage.style.minWidth = `${availW}px`;
  stage.style.minHeight = `${availH}px`;
  const zoom = state.regionZoom || 1;
  if (zoomFigure && zoomFigureBox && zoomFigureBox.w > 0 && zoomFigureBox.h > 0) {
    const gap = parseFloat(getComputedStyle(stage).rowGap) || 0;
    const qAspect = frame.h / frame.w;
    const fAspect = zoomFigureBox.h / zoomFigureBox.w;
    const width = Math.min(availW, Math.max(1, (availH - gap) / (qAspect + fAspect))) * zoom;
    zoomInk.style.width = `${Math.max(width, 1)}px`;
    zoomInk.style.height = `${Math.max(width * qAspect, 1)}px`;
    zoomFigure.style.width = `${Math.max(width, 1)}px`;
    zoomFigure.style.height = `${Math.max(width * fAspect, 1)}px`;
  } else {
    const scale = (fitWidth ? availW / frame.w : Math.min(availW / frame.w, availH / frame.h)) * zoom;
    zoomInk.style.width = `${Math.max(frame.w * scale, 1)}px`;
    zoomInk.style.height = `${Math.max(frame.h * scale, 1)}px`;
  }
  window.requestAnimationFrame(() => {
    body.scrollLeft = cx * body.scrollWidth - body.clientWidth / 2;
    body.scrollTop = cy * body.scrollHeight - body.clientHeight / 2;
    paintZoomScroll();
  });
}

function zoomScaleButton(icon, label, factor) {
  const button = el("button", { type: "button", title: label, "aria-label": label });
  button.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, icon));
  button.addEventListener("click", () => stepRegionZoom(factor));
  return button;
}

function zoomScrollButton(icon, label, dir) {
  const button = el("button", { type: "button", title: label, "aria-label": label });
  button.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, icon));
  button.addEventListener("click", () => scrollZoom(dir));
  return button;
}

function bindZoomPinch(body) {
  const fingers = new Map();
  let pinch = null;
  const place = (event) => fingers.set(event.pointerId, { x: event.clientX, y: event.clientY });
  body.addEventListener("pointerdown", (event) => {
    place(event);
    if (fingers.size === 2) {
      const [a, b] = [...fingers.values()];
      pinch = { dist: Math.hypot(a.x - b.x, a.y - b.y) || 1, zoom: state.regionZoom || 1 };
    }
  });
  body.addEventListener("pointermove", (event) => {
    if (!fingers.has(event.pointerId)) return;
    place(event);
    if (fingers.size < 2 || !pinch?.dist) return;
    const [a, b] = [...fingers.values()];
    const dist = Math.hypot(a.x - b.x, a.y - b.y);
    state.regionZoom = clampZoom(pinch.zoom * (dist / pinch.dist));
    paintRegionZoom(true);
  });
  const drop = (event) => {
    fingers.delete(event.pointerId);
    if (fingers.size < 2) pinch = null;
  };
  body.addEventListener("pointerup", drop);
  body.addEventListener("pointercancel", drop);
}

function scrollZoom(dir) {
  const body = zoomModal?.querySelector(".homework-task__zoom-body");
  if (!body) return;
  const step = Math.max(body.clientHeight * 0.35, 0);
  body.scrollBy({ top: dir * step, behavior: "smooth" });
}

function paintZoomScroll() {
  const body = zoomModal?.querySelector(".homework-task__zoom-body");
  const up = zoomModal?.querySelector("[data-zoom-scroll='-1']");
  const down = zoomModal?.querySelector("[data-zoom-scroll='1']");
  if (!body || !up || !down) return;
  const max = body.scrollHeight - body.clientHeight;
  up.disabled = body.scrollTop <= 1;
  down.disabled = max <= 1 || body.scrollTop >= max - 1;
}

function revealDot(dots) {
  const current = dots?.querySelector("[aria-current='true']");
  if (!current || !dots) return;
  window.requestAnimationFrame(() => {
    const scroller = dots.closest(".homework-progress-rail__dots");
    if (scroller) {
      const top = current.getBoundingClientRect().top - scroller.getBoundingClientRect().top + scroller.scrollTop;
      scroller.scrollTop = Math.max(0, top - (scroller.clientHeight - current.offsetHeight) / 2);
      return;
    }
    const left = current.offsetLeft - (dots.clientWidth - current.offsetWidth) / 2;
    dots.scrollLeft = Math.max(0, left);
  });
}

function ensureProgressRail() {
  if (progressRail) return;
  progressRail = el("aside", { class: "homework-progress-rail", "aria-label": "Progreso" });
  progressDots = el("div", { class: "homework-progress-rail__dots" });
  progressNav = el("div", { class: "homework-progress-rail__nav" });
  progressRail.append(progressDots, progressNav);
  document.body.append(progressRail);
}

function ensurePairRail() {
  if (pairRail) return;
  pairRail = el("aside", { class: "homework-progress-rail homework-pair-rail", "aria-label": "Preguntas" });
  pairDots = el("div", { class: "homework-progress-rail__dots" });
  pairNav = el("div", { class: "homework-progress-rail__nav" });
  pairRail.append(pairDots, pairNav);
  document.body.append(pairRail);
}

function parkZoomProgress() {
  if (!zoomPager || !zoomHead || !zoomPrev || !zoomCount || !zoomNext || !zoomDots) return;
  zoomPager.replaceChildren(zoomPrev, zoomCount, zoomNext);
  zoomHead.append(zoomDots);
}

function parkReadProgress() {
  if (!readPager || !readHead || !readPrev || !readCount || !readNext || !readDots) return;
  readPager.replaceChildren(readPrev, readCount, readNext);
  readHead.append(readDots);
}

function syncProgressRail() {
  ensureProgressRail();
  ensurePairRail();
  if (planningOpen()) {
    document.body.classList.remove(
      "homework-zoom-rail-on",
      "homework-progress-rail-on",
      "homework-pair-rail-on",
      "homework-dictate-rail-on",
    );
    return;
  }
  const zoomOn = Boolean(zoomModal && !zoomModal.hidden);
  const readOn = Boolean(classRead && !classRead.hidden);
  const pair = zoomOn && readOn;
  document.body.classList.toggle("homework-zoom-rail-on", zoomOn);
  document.body.classList.toggle("homework-progress-rail-on", zoomOn || readOn);
  document.body.classList.toggle("homework-pair-rail-on", pair);
  if (progressRail) progressRail.setAttribute("aria-label", zoomOn && !readOn ? "Preguntas" : "Clase");
  if (pair && zoomDots && zoomPrev && zoomNext && readDots && readPrev && readNext) {
    progressDots.replaceChildren(readDots);
    progressNav.replaceChildren(...[readSpeak, readPrev, readNext].filter(Boolean));
    pairDots.replaceChildren(zoomDots);
    pairNav.replaceChildren(...[dictateControl(), zoomPrev, zoomNext].filter(Boolean));
    revealDot(readDots);
    revealDot(zoomDots);
    syncDictateRail();
    return;
  }
  pairDots.replaceChildren();
  pairNav.replaceChildren();
  if (zoomOn && zoomDots && zoomPrev && zoomCount && zoomNext) {
    parkReadProgress();
    progressDots.replaceChildren(zoomDots);
    progressNav.replaceChildren(...[dictateControl(), zoomPrev, zoomNext].filter(Boolean));
    revealDot(zoomDots);
    syncDictateRail();
    return;
  }
  parkZoomProgress();
  if (readOn && readDots && readPrev && readCount && readNext) {
    progressDots.replaceChildren(readDots);
    progressNav.replaceChildren(...[readSpeak, readPrev, readNext].filter(Boolean));
    revealDot(readDots);
    syncDictateRail();
    return;
  }
  parkReadProgress();
  progressDots.replaceChildren();
  progressNav.replaceChildren();
  syncDictateRail();
}

function syncZoomRail() {
  syncProgressRail();
}

function buildZoomModal() {
  if (!zoomRail) {
    zoomRail = el("aside", { class: "homework-zoom-rail", "aria-label": "Actividad" });
    zoomTools = el("div", { class: "homework-task__zoom-tools" });
    zoomRail.append(zoomTools);
    document.body.append(zoomRail);
  }
  zoomModal = el("div", { class: "homework-task__zoom", hidden: "" });
  zoomHead = el("div", { class: "homework-task__zoom-head" });
  zoomPrev = el("button", {
    type: "button",
    class: "homework-task__zoom-prev",
    "data-zoom": "anterior",
    title: "Anterior",
    "aria-label": "Anterior",
  });
  zoomPrev.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "chevron_left"));
  zoomPrev.addEventListener("click", () => stepZoomBack());
  zoomNext = el("button", {
    type: "button",
    class: "homework-task__zoom-next",
    "data-zoom": "continuar",
    title: "continuar",
    "aria-label": "continuar",
  });
  zoomNext.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "chevron_right"));
  zoomNext.addEventListener("click", () => stepZoomQuestion());
  zoomCount = el("span", { class: "homework-task__zoom-count" });
  zoomPager = el("div", { class: "homework-task__zoom-pager" });
  zoomPager.append(zoomPrev, zoomCount, zoomNext);
  zoomDots = el("div", {
    class: "homework-task__zoom-dots",
    role: "group",
    "aria-label": "Preguntas",
  });
  zoomHead.append(zoomPager, zoomDots);
  dictateBar = el("div", {
    class: "homework-task__dictate",
    hidden: "",
    role: "group",
    "aria-label": "Oraciones del dictado",
  });
  dictateNote = el("p", { class: "homework-task__dictate-note", hidden: "" });
  const body = el("div", { class: "homework-task__zoom-body" });
  body.addEventListener("scroll", paintZoomScroll);
  body.addEventListener("wheel", (event) => {
    if (!state.zoomRegion) return;
    event.preventDefault();
    stepRegionZoom(event.deltaY > 0 ? 0.9 : 1.1);
  }, { passive: false });
  bindZoomPinch(body);
  new ResizeObserver(() => paintRegionZoom(true)).observe(body);
  zoomInk = document.createElementNS(SVG_NS, "svg");
  zoomInk.setAttribute("class", "homework-task__zoom-sheet");
  zoomInk.addEventListener("pointerdown", onPointerDown);
  zoomInk.addEventListener("pointermove", onPointerMove);
  zoomInk.addEventListener("pointerup", onPointerUp);
  zoomInk.addEventListener("pointercancel", onPointerUp);
  zoomInk.addEventListener("selectstart", (event) => event.preventDefault());
  zoomInk.addEventListener("dragstart", (event) => event.preventDefault());
  zoomInk.addEventListener("contextmenu", (event) => event.preventDefault());
  zoomScore = el("button", {
    type: "button",
    class: "homework-task__zoom-score",
    hidden: "",
    title: "Revisión por IA",
    "aria-label": "Ver la revisión por IA",
  });
  zoomScore.addEventListener("click", () => {
    const saved = regionScores.get(regionScoreKey(state.zoomRegion));
    if (saved) openRegionReviewDialog(saved);
  });
  const stage = el("div", { class: "homework-task__zoom-stage" });
  stage.append(zoomInk);
  body.append(zoomScore, stage);
  zoomReview = el("button", {
    type: "button",
    class: "homework-task__zoom-review",
    title: "revisar",
    "aria-label": "revisar",
  });
  zoomReview.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "fact_check"));
  zoomReview.addEventListener("click", () => { void reviewRegion(); });
  zoomModal.append(zoomHead, dictateBar, dictateNote, body);
  root.append(zoomModal);
}

function paintZoomInk() {
  if (!state.zoomRegion || !zoomCommitted) return;
  const nodes = [];
  for (const id of HOMEWORK_LAYER_IDS) {
    for (const path of state.layers[id] || []) {
      for (const shape of brushShapes(path)) nodes.push(shapeNode(shape, path));
    }
  }
  zoomCommitted.replaceChildren(...nodes);
  if (zoomFigureCommitted) zoomFigureCommitted.replaceChildren(...nodes.map((node) => node.cloneNode(true)));
}

function limitRect(box) {
  const limit = document.createElementNS(SVG_NS, "rect");
  limit.setAttribute("class", "homework-task__zoom-limit");
  const pad = 0.12;
  limit.setAttribute("x", String(box.x + pad));
  limit.setAttribute("y", String(box.y + pad));
  limit.setAttribute("width", String(Math.max(0.2, box.w - pad * 2)));
  limit.setAttribute("height", String(Math.max(0.2, box.h - pad * 2)));
  return limit;
}

function zoomBackground() {
  const frame = document.createElementNS(SVG_NS, "g");
  frame.setAttribute("class", "homework-task__zoom-bg");
  if (bg?.dataset.photo === "true") frame.dataset.photo = "true";
  const source = bg?.querySelector("svg");
  if (source) {
    const copy = source.cloneNode(true);
    copy.setAttribute("x", "0");
    copy.setAttribute("y", "0");
    copy.setAttribute("width", String(HOMEWORK_PAGE_W));
    copy.setAttribute("height", String(HOMEWORK_PAGE_H));
    frame.append(copy);
  }
  return frame;
}

function mountZoomSurface(svg, view, box) {
  svg.setAttribute("viewBox", `${view.x} ${view.y} ${view.w} ${view.h}`);
  svg.style.aspectRatio = `${view.w} / ${view.h}`;
  const committed = document.createElementNS(SVG_NS, "g");
  const remote = document.createElementNS(SVG_NS, "g");
  const live = document.createElementNS(SVG_NS, "g");
  svg.replaceChildren(zoomBackground(), committed, remote, live, limitRect(box));
  return { committed, remote, live };
}

function bindZoomSurface(svg) {
  svg.setAttribute("class", "homework-task__zoom-sheet");
  svg.addEventListener("pointerdown", onPointerDown);
  svg.addEventListener("pointermove", onPointerMove);
  svg.addEventListener("pointerup", onPointerUp);
  svg.addEventListener("pointercancel", onPointerUp);
  svg.addEventListener("selectstart", (event) => event.preventDefault());
  svg.addEventListener("dragstart", (event) => event.preventDefault());
  svg.addEventListener("contextmenu", (event) => event.preventDefault());
  markInkTool();
}

function dropZoomFigure() {
  const node = zoomFigure;
  zoomFigure = null;
  zoomFigureRemote = null;
  zoomFigureLive = null;
  zoomFigureCommitted = null;
  zoomFigureBox = null;
  if (zoomSurface === node) zoomSurface = null;
  node?.remove();
}

function figureForQuestion(region) {
  const page = (state.payload?.sheets || []).find((item) => item?.kind === "actividad" && item.index === region?.sheet);
  const unit = (page?.units || []).find((item) => item?.kind === "figure");
  if (!unit) return null;
  const first = classQuestions().find((item) => item.sheet === region.sheet);
  if (!first || first.id !== region.id) return null;
  const box = { x: Number(unit.x), y: Number(unit.y), w: Number(unit.w), h: Number(unit.h) };
  if (![box.x, box.y, box.w, box.h].every((n) => Number.isFinite(n)) || box.w <= 0 || box.h <= 0) return null;
  return box;
}

function fillZoomSheet(region) {
  state.regionZoom = 1;
  zoomSurface = null;
  const view = zoomView(region);
  const layers = mountZoomSurface(zoomInk, view, inkLimit(region));
  zoomCommitted = layers.committed;
  zoomRemote = layers.remote;
  zoomLive = layers.live;
  const figure = figureForQuestion(region);
  if (figure) {
    if (!zoomFigure) {
      zoomFigure = document.createElementNS(SVG_NS, "svg");
      bindZoomSurface(zoomFigure);
      zoomInk.parentElement?.append(zoomFigure);
    }
    const figLayers = mountZoomSurface(zoomFigure, figure, figure);
    zoomFigureCommitted = figLayers.committed;
    zoomFigureRemote = figLayers.remote;
    zoomFigureLive = figLayers.live;
    zoomFigureBox = figure;
  } else {
    dropZoomFigure();
  }
  paintZoomInk();
  for (const entry of remoteStrokes.values()) paintRemoteEntry(entry);
  paintDictateMark();
  window.requestAnimationFrame(() => paintRegionZoom(false));
}

function questionIndex(region) {
  if (!region) return -1;
  const page = region.sheet || state.sheetIndex;
  return classQuestions().findIndex((item) => item.sheet === page && item.id === region.id);
}

function openZoom(region) {
  if (!zoomModal || !region) return;
  const at = questionIndex(region);
  if (at >= 0) {
    showZoomQuestion(at);
    return;
  }
  state.immerseOn = false;
  state.zoomRegion = region;
  syncDictateFocus(region);
  fillZoomSheet(region);
  paintZoomChrome();
  zoomModal.hidden = false;
  syncZoomRail();
}

function paintZoomChrome() {
  if (zoomReview) {
    zoomReview.hidden = !state.payload;
    zoomReview.disabled = state.regionReviewing || !state.zoomRegion || reviewClosed();
    zoomReview.title = state.regionReviewing ? "revisando" : "revisar";
    zoomReview.setAttribute("aria-label", zoomReview.title);
  }
  const questions = state.immerseOn ? classQuestions() : [];
  if (zoomTools) {
    const off = locked();
    const tools = [
      pencilControl(() => setTool("draw")),
      colorButton(),
      railButton("Goma", () => setTool("erase"), { icon: "ink_eraser", ink: "erase", pressed: state.tool === "erase", disabled: off }),
      brushButton(),
      strokeButton(),
      railButton("Deshacer", undoLast, { icon: "undo", disabled: off || state.undo.length === 0 }),
    ];
    if (state.zoomRegion?.dictate) {
      const busy = state.dictateBusy || off || Boolean(state.payload?.readOnly);
      tools.push(railButton("Revisar el dictado", () => { void checkDictateAll(); }, {
        icon: "fact_check",
        disabled: busy,
      }));
    } else {
      tools.push(zoomReview);
      if (state.immerseOn) {
        tools.push(railButton("Chat", () => toggleImmerseChat(), {
          icon: "forum",
          pressed: Boolean(immerseChat?.isOpen()),
        }));
      }
    }
    zoomTools.replaceChildren(...tools);
  }
  paintDictateBar();
  if (zoomCount) zoomCount.textContent = questions.length ? `${state.immerseAt + 1} de ${questions.length}` : "";
  const dots = zoomDots;
  if (dots) {
    dots.hidden = questions.length === 0;
    dots.replaceChildren(...questions.map((q, index) => {
      const saved = regionScores.get(regionScoreKey(q));
      const button = el("button", {
        type: "button",
        class: "homework-task__zoom-dot",
        title: `Pregunta ${index + 1}`,
        "aria-label": `Pregunta ${index + 1}`,
      }, String(index + 1));
      if (index === state.immerseAt) button.setAttribute("aria-current", "true");
      if (saved && Number.isInteger(saved.score)) button.dataset.mark = scoreBand(saved.score);
      button.addEventListener("click", () => showZoomQuestion(index));
      return button;
    }));
    revealDot(dots);
  }
  const prev = zoomPrev;
  if (prev) {
    prev.hidden = questions.length === 0;
    prev.disabled = state.immerseAt <= 0;
  }
  const next = zoomNext;
  if (next) {
    const last = !questions.length || state.immerseAt >= questions.length - 1;
    next.hidden = questions.length === 0;
    const label = last ? "terminar" : "continuar";
    next.title = label;
    next.setAttribute("aria-label", label);
    const icon = next.querySelector(".material-symbols-outlined");
    if (icon) icon.textContent = last ? "check" : "chevron_right";
  }
  if (!zoomScore) return;
  const saved = regionScores.get(regionScoreKey(state.zoomRegion));
  if (!saved || !Number.isInteger(saved.score)) {
    zoomScore.hidden = true;
    return;
  }
  zoomScore.hidden = false;
  zoomScore.textContent = String(saved.score);
  zoomScore.dataset.mark = scoreBand(saved.score);
}

function syncDictateFocus(region) {
  if (!region?.dictate) {
    state.dictateAt = 0;
    return;
  }
  const lines = region.lines || [];
  if (!lines.some((line) => line.i === state.dictateAt)) {
    state.dictateAt = lines.length ? lines[0].i : 0;
  }
}

function dictateScoreKey(dict, index) {
  return `${planDay}:${section}:${dict || 0}:${index}`;
}

function dictateKey(index) {
  const region = state.zoomRegion;
  return dictateScoreKey(region?.dict || dictateHost(index)?.dict, index);
}

function dictateLines() {
  const region = state.zoomRegion;
  if (!region?.dictate) return [];
  return (region.lines || []).filter((line) => Number.isFinite(line.i));
}

function dictatePieces() {
  const region = state.zoomRegion;
  if (!region?.dictate) return [];
  return classQuestions().filter((item) => item.dictate && item.dict === region.dict);
}

function dictateHost(index) {
  return dictatePieces().find((item) => (item.lines || []).some((line) => line.i === index)) || null;
}

function sheetAt(index) {
  const saved = state.savedView?.sheets || [];
  const sheets = saved.length ? saved : (state.reviewOn && state.reviewSheets?.length ? state.reviewSheets : state.payload?.sheets || []);
  return sheets.find((item) => item.index === index) || null;
}

function abortDictateFetch() {
  if (!dictateFetch) return;
  dictateFetch.abort();
  dictateFetch = null;
}

function releaseDictateVoice() {
  if (!dictateVoice) return;
  dictateVoice.pause();
}

function stopDictate() {
  dictateToken += 1;
  dictatePlaying = -1;
  abortDictateFetch();
  releaseDictateVoice();
}

function dictateControl() {
  if (!state.zoomRegion?.dictate) return null;
  ensureDictateSpeak();
  return dictateSpeak;
}

function ensureDictateSpeak() {
  if (dictateSpeak) return;
  dictateSpeak = el("button", {
    type: "button",
    title: "Dictador",
    "aria-label": "Dictador",
    "aria-pressed": "false",
  });
  const voice = el("span", { class: "homework-progress-rail__voice", "aria-hidden": "true" });
  voice.append(el("span"), el("span"), el("span"));
  dictateSpeak.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "volume_up"), voice);
  dictateSpeak.addEventListener("click", () => { void toggleDictateVoice(); });
}

function stopDictateRun() {
  dictateRun += 1;
  stopDictate();
  dictateSpeak?.setAttribute("aria-pressed", "false");
  paintDictateRail();
}

function waitDictate(ms, token) {
  return new Promise((resolve) => {
    let done = false;
    const finish = () => {
      if (done) return;
      done = true;
      clearTimeout(timer);
      clearInterval(watch);
      resolve();
    };
    const timer = setTimeout(finish, ms);
    const watch = setInterval(() => {
      if (token !== dictateRun) finish();
    }, 250);
  });
}

function waitDictateEnd(token) {
  return new Promise((resolve) => {
    const audio = dictateVoice;
    if (!audio || token !== dictateRun) {
      resolve();
      return;
    }
    let done = false;
    let watch = 0;
    let cap = 0;
    const finish = () => {
      if (done) return;
      done = true;
      clearInterval(watch);
      clearTimeout(cap);
      audio.removeEventListener("ended", finish);
      audio.removeEventListener("error", finish);
      resolve();
    };
    if (audio.ended || audio.error) {
      finish();
      return;
    }
    audio.addEventListener("ended", finish);
    audio.addEventListener("error", finish);
    cap = setTimeout(finish, 45000);
    watch = setInterval(() => {
      if (token !== dictateRun || audio.ended || audio.error) {
        finish();
        return;
      }
      const duration = audio.duration;
      if (Number.isFinite(duration) && duration > 0 && audio.currentTime >= duration - 0.05) finish();
    }, 250);
  });
}

async function toggleDictateVoice() {
  if (dictateSpeak?.getAttribute("aria-pressed") === "true") {
    stopDictateRun();
    return;
  }
  const region = state.zoomRegion;
  const lines = dictateLines();
  if (!region?.dictate || !lines.length) return;
  stopClassVoice();
  const token = dictateRun + 1;
  dictateRun = token;
  dictateSpeak?.setAttribute("aria-pressed", "true");
  let at = lines.findIndex((line) => line.i === state.dictateAt);
  if (at < 0) at = 0;
  for (; at < lines.length; at += 1) {
    if (token !== dictateRun) return;
    const index = lines[at].i;
    state.dictateAt = index;
    paintDictateMark();
    paintDictateRail();
    const started = await playDictate(index);
    if (!started || token !== dictateRun) {
      if (token === dictateRun) dictateSpeak?.setAttribute("aria-pressed", "false");
      return;
    }
    await waitDictateEnd(token);
    if (token !== dictateRun) return;
    await waitDictate(dictateWriteMs, token);
  }
  if (token === dictateRun) dictateSpeak?.setAttribute("aria-pressed", "false");
}

function paintDictateMark() {
  const old = zoomInk?.querySelector(".homework-task__dictate-line");
  old?.remove();
  const region = state.zoomRegion;
  if (!region?.dictate || !zoomInk) return;
  const line = (region.lines || []).find((item) => item.i === state.dictateAt);
  if (!line) return;
  const rect = document.createElementNS(SVG_NS, "rect");
  rect.setAttribute("class", "homework-task__dictate-line");
  rect.setAttribute("x", String(line.x));
  rect.setAttribute("y", String(line.y));
  rect.setAttribute("width", String(line.w));
  rect.setAttribute("height", String(line.h));
  zoomInk.append(rect);
  paintDictateScores();
}

function paintDictateScores() {
  zoomInk?.querySelectorAll(".homework-task__dictate-score").forEach((node) => node.remove());
  const region = state.zoomRegion;
  if (!region?.dictate || !zoomInk) return;
  for (const line of region.lines || []) {
    const saved = dictateScores.get(dictateScoreKey(region.dict, line.i));
    if (!saved || !Number.isInteger(saved.score)) continue;
    appendScoreBadge(zoomInk, line, saved);
  }
}

function ensureDictateRail() {
  if (dictateRail) return;
  dictateRail = el("aside", { class: "homework-dictate-rail", "aria-label": "Dictado" });
  dictateRailList = el("div", { class: "homework-dictate-rail__list" });
  dictateRail.append(dictateRailList);
  document.body.append(dictateRail);
}

function syncDictateRail() {
  ensureDictateRail();
  if (planningOpen()) {
    document.body.classList.remove("homework-dictate-rail-on");
    return;
  }
  const on = Boolean(zoomModal && !zoomModal.hidden && state.zoomRegion?.dictate);
  document.body.classList.toggle("homework-dictate-rail-on", on);
  paintDictateRail();
}

function paintDictateRail() {
  if (dictateBar) {
    dictateBar.hidden = true;
    dictateBar.replaceChildren();
  }
  if (!dictateRailList) return;
  const lines = dictateLines();
  const busy = state.dictateBusy || Boolean(state.payload?.readOnly);
  dictateRailList.replaceChildren(...lines.map((line) => {
    const label = `Oración ${line.i + 1}`;
    const row = el("div", { class: "homework-dictate-rail__row" });
    row.append(el("span", { class: "homework-dictate-rail__n" }, String(line.i + 1)));
    const speak = el("button", {
      type: "button",
      class: "homework-dictate-rail__speak",
      title: label,
      "aria-label": label,
      "aria-pressed": dictatePlaying === line.i ? "true" : "false",
    });
    if (line.i === state.dictateAt) speak.setAttribute("aria-current", "true");
    const voice = el("span", { class: "homework-progress-rail__voice", "aria-hidden": "true" });
    voice.append(el("span"), el("span"), el("span"));
    speak.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "volume_up"), voice);
    speak.addEventListener("click", () => { void openDictateSentence(line.i); });
    const review = el("button", {
      type: "button",
      title: `Revisar ${label}`,
      "aria-label": `Revisar ${label}`,
    });
    review.disabled = busy;
    review.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "fact_check"));
    review.addEventListener("click", () => { void checkDictateLine(line.i); });
    row.append(speak, review);
    return row;
  }));
  const current = dictateRailList.querySelector("[aria-current='true']");
  if (current) {
    window.requestAnimationFrame(() => {
      const scroller = dictateRailList;
      if (!scroller || !current.isConnected) return;
      const top = current.getBoundingClientRect().top - scroller.getBoundingClientRect().top + scroller.scrollTop;
      scroller.scrollTop = Math.max(0, top - (scroller.clientHeight - current.offsetHeight) / 2);
    });
  }
}

function paintDictateBar() {
  paintDictateRail();
}

function setDictateNote(text) {
  if (!dictateNote) return;
  const line = String(text || "").trim();
  dictateNote.hidden = line === "";
  dictateNote.textContent = line;
}

async function openDictateSentence(index) {
  stopDictateRun();
  const region = state.zoomRegion;
  const host = dictateHost(index);
  if (!region?.dictate || !host) return;
  state.dictateAt = index;
  if (host.sheet !== region.sheet || host.id !== region.id) {
    const at = classQuestions().findIndex((item) => item.sheet === host.sheet && item.id === host.id);
    if (at >= 0) showZoomQuestion(at, { keepDictate: true });
  } else {
    paintDictateMark();
    paintDictateRail();
  }
  await playDictate(index);
}

async function playDictate(index) {
  const region = state.zoomRegion;
  if (!region?.dictate) return false;
  const token = dictateToken + 1;
  dictateToken = token;
  releaseDictateVoice();
  const key = dictateKey(index);
  preferWarm(`dict:${key}`);
  const url = await fetchDictateVoice(region, index);
  if (token !== dictateToken) return false;
  if (!url) {
    showErrorModal({ message: "No se pudo dictar." });
    return false;
  }
  if (!dictateVoice) dictateVoice = new Audio();
  const audio = dictateVoice;
  const replay = audio.getAttribute("src") === url;
  audio.src = url;
  if (replay) {
    try {
      audio.currentTime = 0;
    } catch {
      /* el audio guardado todavía no tiene duración */
    }
  }
  try {
    await audio.play();
  } catch {
    if (token === dictateToken) {
      showErrorModal({ message: "No se pudo dictar." });
    }
    return false;
  }
  if (token !== dictateToken || dictateVoice !== audio) return false;
  dictatePlaying = index;
  paintDictateRail();
  return true;
}

async function dictateImage(scope) {
  const region = state.zoomRegion;
  if (scope === "esta") {
    const host = dictateHost(state.dictateAt) || region;
    const line = (host.lines || []).find((item) => item.i === state.dictateAt);
    const page = sheetAt(host.sheet);
    const svg = composedSheetSvg(page?.backgroundSvg || "", inkForSheet(host.sheet));
    return rasterSvg(svg, line || host);
  }
  const parts = dictatePieces();
  const blobs = [];
  for (const part of parts) {
    const page = sheetAt(part.sheet);
    const svg = composedSheetSvg(page?.backgroundSvg || "", inkForSheet(part.sheet));
    blobs.push(await rasterSvg(svg, part));
  }
  if (blobs.length <= 1) return blobs[0];
  return stitchBlobs(blobs);
}

function stitchBlobs(blobs) {
  const urls = blobs.map((blob) => URL.createObjectURL(blob));
  const images = urls.map((url) => {
    const img = new Image();
    img.src = url;
    return img;
  });
  return Promise.all(images.map((img) => img.decode().then(() => img))).then((loaded) => {
    const width = loaded.reduce((max, img) => Math.max(max, img.naturalWidth), 1);
    const height = loaded.reduce((sum, img) => sum + img.naturalHeight, 0);
    const canvas = document.createElement("canvas");
    canvas.width = width;
    canvas.height = Math.max(height, 1);
    const ctx = canvas.getContext("2d");
    if (!ctx) throw new Error("imagen");
    ctx.fillStyle = "#ffffff";
    ctx.fillRect(0, 0, canvas.width, canvas.height);
    let y = 0;
    for (const img of loaded) {
      ctx.drawImage(img, 0, y);
      y += img.naturalHeight;
    }
    urls.forEach((url) => URL.revokeObjectURL(url));
    return new Promise((resolve, reject) => {
      canvas.toBlob((blob) => (blob ? resolve(blob) : reject(new Error("imagen"))), "image/png");
    });
  }).catch((err) => {
    urls.forEach((url) => URL.revokeObjectURL(url));
    throw err;
  });
}

async function checkDictateLine(index) {
  if (state.dictateBusy || state.payload?.readOnly) return;
  state.dictateAt = index;
  paintDictateMark();
  paintDictateRail();
  await checkDictate("esta");
}

async function checkDictateAll() {
  const lines = dictateLines();
  for (const line of lines) {
    if (!state.zoomRegion?.dictate) return;
    await checkDictateLine(line.i);
  }
}

async function checkDictate(scope) {
  const region = state.zoomRegion;
  if (!region?.dictate || state.dictateBusy || state.payload?.readOnly) return;
  const host = scope === "esta" ? (dictateHost(state.dictateAt) || region) : region;
  commitDraft();
  state.dictateBusy = true;
  setDictateNote("Revisando");
  paintZoomChrome();
  try {
    const blob = await dictateImage(scope);
    if (!blob) throw new Error("imagen");
    const fd = new FormData();
    fd.append("studentKey", studentKey);
    fd.append("planDay", String(planDay));
    fd.append("section", section);
    fd.append("region", host.id || "");
    fd.append("index", String(state.dictateAt));
    fd.append("scope", scope);
    fd.append("image", blob, "dictado.png");
    const res = await apiSend("/chat/dictate/check", { method: "POST", body: fd }, { timeoutMs: 60000 });
    if (res.status < 200 || res.status >= 300) {
      setDictateNote("");
      showErrorModal({
        message: res.data?.message || "No se pudo revisar el dictado.",
        requestId: res.requestId,
      });
      return;
    }
    const copied = Boolean(res.data?.ok);
    const score = copied ? 100 : 0;
    dictateScores.set(dictateScoreKey(host.dict, state.dictateAt), {
      score,
      text: res.data?.text || "",
    });
    setDictateNote(res.data?.text || (copied ? "Copiaste esta parte." : "Falta algo. Escucha otra vez."));
    paintDictateScores();
    paintZoomHits();
  } catch (err) {
    setDictateNote("");
    showErrorModal({ message: err instanceof Error ? err.message : "No se pudo revisar el dictado." });
  } finally {
    state.dictateBusy = false;
    paintZoomChrome();
  }
}

function subjectGraded() {
  const key = `d${planDay}:${section}`;
  if (gradedAttempt(state.attempts?.[key])) return true;
  return typeof state.scores?.[key] === "number";
}

function reviewClosed() {
  if (!state.payload?.sheets?.length) return true;
  if (!state.payload.readOnly) return false;
  if (!state.scores && !state.attempts) return true;
  return subjectGraded();
}

async function reviewRegion() {
  const region = state.zoomRegion;
  if (!region || state.regionReviewing || reviewClosed()) return;
  commitDraft();
  state.regionReviewing = true;
  openReviewProgress("Revisando la pregunta");
  paintReviewProgress(0, 1, "Preparando la pregunta");
  paintZoomChrome();
  try {
    const item = sheet();
    const svg = composedSheetSvg(item?.backgroundSvg || "", inkForSheet(state.sheetIndex));
    const blob = await rasterSvg(svg, region);
    if (reviewStopped()) return;
    const fd = new FormData();
    fd.append("studentKey", studentKey);
    fd.append("planDay", String(planDay));
    fd.append("section", section);
    fd.append("page", String(region.sheet || state.sheetIndex));
    fd.append("region", region.id || "");
    fd.append("image", blob, "pregunta.png");
    const res = await apiSend(
      "/eoschool/curriculum/homework/review-region",
      { method: "POST", body: fd },
      { timeoutMs: 60000 },
    );
    if (reviewStopped()) return;
    if (res.status < 200 || res.status >= 300) {
      closeReviewProgress();
      showErrorModal({
        message: res.data?.message || "No se pudo revisar la pregunta.",
        requestId: res.requestId,
      });
      return;
    }
    const id = res.data?.id;
    if (!id) {
      closeReviewProgress();
      showErrorModal({ message: "No se pudo revisar la pregunta.", requestId: res.requestId });
      return;
    }
    const watched = await watchReview(id);
    if (watched.cancelled || reviewStopped()) return;
    closeReviewProgress();
    if (watched.error) {
      showErrorModal({ message: watched.error, requestId: watched.requestId });
      return;
    }
    const data = watched.data || {};
    const score = Number(data.score);
    const row = {
      prompt: data.prompt || "",
      answer: data.answer || "",
      correct: Boolean(data.correct),
      narration: data.narration || "",
      cuento: data.cuento || "",
      score: Number.isInteger(score) ? score : (data.correct ? 100 : 0),
      image: data.image || "",
      steps: data.workflow || "",
    };
    regionScores.set(regionScoreKey(region), row);
    paintZoomHits();
    paintZoomChrome();
    openRegionReviewDialog(row);
    forgetScores();
    void paintSavedScores().catch(() => {});
  } catch (err) {
    closeReviewProgress();
    showErrorModal({ message: err instanceof Error ? err.message : "No se pudo revisar la pregunta." });
  } finally {
    closeReviewProgress();
    state.regionReviewing = false;
    paintZoomChrome();
    ensureDeepSeekBalance(true);
  }
}

function kidLines(row) {
  const raw = String(row.cuento || "").trim();
  if (raw) return raw.split(/\n+/).map((line) => line.trim()).filter(Boolean);
  const ask = String(row.prompt || "").trim() || "esta pregunta";
  const wrote = String(row.answer || "").trim();
  const lines = [`La pregunta pedía esto: ${ask}`];
  lines.push(wrote ? `Tú escribiste: «${wrote}».` : "No se leyó lo que escribiste.");
  if (row.correct) lines.push("Eso trae el dato que la pregunta pedía.");
  else lines.push(String(row.narration || "").trim() || "Falta el dato concreto que pide la pregunta.");
  return lines;
}

function scoreMark(score) {
  const n = Number(score);
  if (n >= 100) return { icon: "check_circle", tone: "bien", label: "Bien" };
  if (n < 35) return { icon: "error", tone: "raspado", label: "Raspado" };
  if (n < 66) return { icon: "warning", tone: "atropellado", label: "Atropellado" };
  return null;
}

function reviewReport(row, onClose) {
  const report = el("div", { class: "homework-task__report" });
  const kid = el("section", { class: "homework-task__report-kid" });
  const score = el("p", { class: "homework-task__report-score" });
  const mark = scoreMark(row.score);
  if (mark) {
    score.append(el("span", {
      class: `material-symbols-outlined homework-task__report-mark homework-task__report-mark--${mark.tone}`,
      "aria-label": mark.label,
    }, mark.icon));
  }
  score.append(el("span", {}, `Te quedó en ${row.score ?? 0}`), el("span", { class: "homework-task__report-of" }, " de 100"));
  kid.append(score, el("p", {}, "100 quiere decir que está todo lo que la pregunta pide."));
  for (const line of kidLines(row)) kid.append(el("p", {}, line));
  if (row.image) {
    kid.append(
      el("p", {}, "Este es el dibujo que se miró."),
      el("img", { alt: "El dibujo", src: `data:image/png;base64,${row.image}` }),
    );
  }
  const actions = el("div", { class: "homework-task__report-actions" });
  actions.append(copyProcessButton(row.steps));
  const scoreN = Number(row.score);
  const questions = classQuestions();
  const hasNext = state.immerseOn && questions.length > 0 && state.immerseAt < questions.length - 1;
  if (scoreN > 66 && hasNext) {
    const next = el("button", {
      type: "button",
      class: "button",
      title: "Siguiente",
    }, "Siguiente");
    next.addEventListener("click", () => {
      if (onClose) onClose();
      showZoomQuestion(state.immerseAt + 1);
    });
    actions.append(next);
  } else if (scoreN < 66) {
    const again = el("button", {
      type: "button",
      class: "button",
      title: "Repetir",
    }, "Repetir");
    again.addEventListener("click", () => {
      if (onClose) onClose();
      setTool("draw");
    });
    actions.append(again);
  }
  report.append(kid, actions);
  return report;
}

function copyProcessButton(text) {
  const copy = el("button", {
    type: "button",
    class: "button homework-task__report-copy",
    title: "Copiar el proceso completo",
  }, "Copiar el proceso");
  copy.addEventListener("click", async () => {
    const log = String(text || "").trim() || "No hay pasos guardados de esta revisión.";
    try {
      await navigator.clipboard.writeText(log);
      copy.textContent = "Copiado";
    } catch {
      copy.textContent = "No se pudo copiar";
    }
  });
  return copy;
}

function openRegionReviewDialog(row) {
  const host = el("div", { class: "homework-task__modal homework-task__modal--report" });
  const dialog = el("div", {
    class: "homework-task__dialog homework-task__dialog--report",
    role: "dialog",
    "aria-modal": "true",
    "aria-labelledby": "homework-region-title",
  });
  const head = el("div", { class: "homework-task__dialog-head" });
  const title = el("p", { class: "homework-task__dialog-title", id: "homework-region-title" }, "Revisión por IA");
  const close = el("button", { type: "button", title: "Cerrar", "aria-label": "Cerrar" });
  close.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "close"));
  const closeHost = () => host.remove();
  close.addEventListener("click", (event) => {
    event.stopPropagation();
    closeHost();
  });
  head.append(title, close);
  dialog.append(head, reviewReport(row, closeHost));
  host.append(dialog);
  document.body.append(host);
  holdOverlayClick(host);
  dialog.tabIndex = -1;
  dialog.focus();
}

function zoomChatContext() {
  const region = state.zoomRegion;
  if (!region?.id) return null;
  return {
    studentKey,
    planDay,
    section,
    page: region.sheet || state.sheetIndex,
    region: region.id,
  };
}

async function captureZoomShot() {
  const region = state.zoomRegion;
  if (!region || !zoomInk) return null;
  if (state.draft) commitDraft();
  const clone = zoomInk.cloneNode(true);
  clone.querySelector(".homework-task__zoom-limit")?.remove();
  clone.setAttribute("xmlns", SVG_NS);
  if (!zoomFigure || !zoomFigureBox) {
    const xml = new XMLSerializer().serializeToString(clone);
    return rasterSvg(xml, zoomView(region), { max: 800, type: "image/jpeg", quality: 0.7 });
  }
  const q = zoomView(region);
  const gap = 4;
  const width = Math.max(q.w, zoomFigureBox.w);
  const qh = q.h * (width / q.w);
  const fh = zoomFigureBox.h * (width / zoomFigureBox.w);
  const height = qh + gap + fh;
  clone.setAttribute("x", "0");
  clone.setAttribute("y", "0");
  clone.setAttribute("width", String(width));
  clone.setAttribute("height", String(qh));
  const fig = zoomFigure.cloneNode(true);
  fig.querySelector(".homework-task__zoom-limit")?.remove();
  fig.setAttribute("x", "0");
  fig.setAttribute("y", String(qh + gap));
  fig.setAttribute("width", String(width));
  fig.setAttribute("height", String(fh));
  const wrap = document.createElementNS(SVG_NS, "svg");
  wrap.setAttribute("xmlns", SVG_NS);
  wrap.setAttribute("viewBox", `0 0 ${width} ${height}`);
  wrap.append(clone, fig);
  const xml = new XMLSerializer().serializeToString(wrap);
  return rasterSvg(xml, { x: 0, y: 0, w: width, h: height }, { max: 800, type: "image/jpeg", quality: 0.7 });
}

function ensureImmerseChat() {
  if (immerseChat) return immerseChat;
  immerseChat = createChatTray(() => {
    immerseChat.close();
    paintZoomChrome();
  }, {
    immerse: true,
    capture: captureZoomShot,
    context: zoomChatContext,
  });
  document.body.append(immerseChat.tray);
  return immerseChat;
}

function toggleImmerseChat() {
  if (!state.immerseOn) return;
  const chat = ensureImmerseChat();
  if (chat.isOpen()) chat.close();
  else chat.open();
  paintZoomChrome();
}

function closeZoomModal() {
  if (state.draft) commitDraft();
  immerseChat?.close();
  stopDictateRun();
  setDictateNote("");
  state.zoomRegion = null;
  state.immerseOn = false;
  writePlace();
  zoomLive = null;
  zoomRemote = null;
  zoomCommitted = null;
  dropZoomFigure();
  if (zoomInk) zoomInk.replaceChildren();
  if (zoomModal) zoomModal.hidden = true;
  syncZoomRail();
  syncPair();
  paintInk();
  paintRail();
}

function inkLimit(region) {
  if (zoomSurface === zoomFigure && zoomFigureBox) return zoomFigureBox;
  const inkW = Number(region?.inkW);
  const inkH = Number(region?.inkH);
  if (Number.isFinite(inkW) && inkW > 0 && Number.isFinite(inkH) && inkH > 0) {
    return { x: Number(region.inkX), y: Number(region.inkY), w: inkW, h: inkH };
  }
  return { x: Number(region?.x), y: Number(region?.y), w: Number(region?.w), h: Number(region?.h) };
}

function zoomView(region) {
  return {
    x: Number(region.x),
    y: Number(region.y),
    w: Number(region.w),
    h: Number(region.h),
  };
}

function classQuestions() {
  const sheets = state.payload?.sheets || [];
  const out = [];
  for (const item of sheets) {
    if (item?.kind !== "actividad" || !Array.isArray(item.regions)) continue;
    for (const region of item.regions) {
      const x = Number(region?.x);
      const y = Number(region?.y);
      const w = Number(region?.w);
      const h = Number(region?.h);
      if (!Number.isFinite(x) || !Number.isFinite(y) || !Number.isFinite(w) || !Number.isFinite(h) || w <= 0 || h <= 0) continue;
      const row = { sheet: item.index, id: String(region.id || ""), x, y, w, h };
      const promptH = Number(region?.promptH);
      if (Number.isFinite(promptH) && promptH > 0) row.promptH = promptH;
      const inkW = Number(region?.inkW);
      const inkH = Number(region?.inkH);
      if (Number.isFinite(inkW) && inkW > 0 && Number.isFinite(inkH) && inkH > 0) {
        row.inkX = Number(region.inkX);
        row.inkY = Number(region.inkY);
        row.inkW = inkW;
        row.inkH = inkH;
      }
      if (region?.exercise) row.exercise = String(region.exercise);
      if (Number.isFinite(Number(region?.a))) row.a = Number(region.a);
      if (Number.isFinite(Number(region?.b))) row.b = Number(region.b);
      if (region?.dictate) {
        row.dictate = true;
        row.dict = Number(region.dict) || 0;
        row.count = Number(region.count) || 0;
        row.lines = (Array.isArray(region.lines) ? region.lines : []).map((line) => ({
          i: Number(line?.i),
          x: Number(line?.x),
          y: Number(line?.y),
          w: Number(line?.w),
          h: Number(line?.h),
        })).filter((line) => Number.isFinite(line.i) && line.w > 0 && line.h > 0);
      }
      out.push(row);
    }
  }
  return out;
}

function showZoomQuestion(index, opts = {}) {
  if (!opts.keepDictate) stopDictateRun();
  const questions = classQuestions();
  if (!questions.length || !zoomModal) return;
  const keepRead = Boolean(opts.keepRead) || (state.classReadOn && !zoomModal.hidden);
  if (state.classReadOn && !keepRead) closeClassRead();
  if (!state.immerseOn) setTool("draw");
  const at = Math.min(Math.max(index, 0), questions.length - 1);
  state.immerseOn = true;
  state.immerseAt = at;
  const q = questions[at];
  state.zoomRegion = q;
  if (q.dictate) immerseChat?.close();
  syncDictateFocus(q);
  if (q.sheet !== state.sheetIndex) showSheet(q.sheet, { keepZoom: true, keepRead: true });
  fillZoomSheet(q);
  paintZoomChrome();
  zoomModal.hidden = false;
  syncZoomRail();
  syncPair();
  paintRail();
  writePlace();
}

function stepZoomBack() {
  if (!state.immerseOn || state.immerseAt <= 0) return;
  showZoomQuestion(state.immerseAt - 1);
}

function stepZoomQuestion() {
  const questions = classQuestions();
  if (!state.immerseOn || !questions.length || state.immerseAt >= questions.length - 1) {
    closeZoomModal();
    return;
  }
  showZoomQuestion(state.immerseAt + 1);
}

function toggleImmerse() {
  if (state.immerseOn) {
    closeZoomModal();
    return;
  }
  if (!classQuestions().length) return;
  showZoomQuestion(0);
}

function openPencil() {
  if (!classQuestions().length) return;
  if (state.immerseOn && zoomModal && !zoomModal.hidden) {
    setTool("draw");
    return;
  }
  showZoomQuestion(0);
}

function paintInkRail() {
  const balance = railBalance();
  if (!balance) return;
  if (canLock() && !planningOpen()) {
    balance.hidden = false;
    paintProviderBalances();
    ensureDeepSeekBalance(false);
  } else {
    balance.hidden = true;
  }
}

let deepSeekBalanceText = "";
let elevenBalanceText = "";
let deepSeekBalanceAt = 0;

function countLabel(value) {
  const n = Number(value);
  if (!Number.isFinite(n)) return "—";
  return new Intl.NumberFormat("es-VE").format(n);
}

function paintProviderBalances() {
  const node = document.querySelector("[data-site-rail-balance]");
  if (!node || node.hidden) return;
  const deep = node.querySelector("[data-balance-deep]");
  const eleven = node.querySelector("[data-balance-eleven]");
  if (deep) deep.textContent = deepSeekBalanceText || "DpSk\n…";
  if (eleven) eleven.textContent = elevenBalanceText || "Elvn\n0";
}

function holdOverlayClick(node) {
  node.style.pointerEvents = "none";
  let done = false;
  const finish = () => {
    if (done) return;
    done = true;
    node.style.pointerEvents = "";
    window.removeEventListener("click", swallow, true);
  };
  const swallow = (event) => {
    event.preventDefault();
    event.stopPropagation();
    finish();
  };
  window.addEventListener("click", swallow, true);
  window.setTimeout(finish, 700);
}

function ensureDeepSeekBalance(force) {
  if (!canLock()) return;
  const now = Date.now();
  if (!force && deepSeekBalanceText && elevenBalanceText && now - deepSeekBalanceAt < 45000) return;
  deepSeekBalanceAt = now;
  void apiSend("/eoschool/curriculum/homework/deepseek-balance").then((res) => {
    const ok = res.status >= 200 && res.status < 300;
    const total = String(res.data?.total || "").trim();
    deepSeekBalanceText = ok && total ? `DpSk\n${total}` : "DpSk\n—";
    const left = Number(res.data?.elevenRemaining);
    elevenBalanceText = `Elvn\n${ok && Number.isFinite(left) ? countLabel(Math.max(0, left)) : "0"}`;
    paintProviderBalances();
  });
}

async function saveLocalNow() {
  if (savingLocal) return;
  savingLocal = true;
  paintRail();
  try {
    commitDraft();
    await flushSave();
    await flushOutbox();
  } finally {
    savingLocal = false;
    paintTime();
    paintRail();
  }
}

function sheetDock() {
  const siteRail = document.querySelector("[data-site-rail]");
  if (!siteRail) return null;
  let scroll = siteRail.querySelector(".site-rail__scroll");
  if (!scroll) {
    scroll = el("div", { class: "site-rail__scroll" });
    const menu = siteRail.querySelector("[data-site-menu]");
    const tools = siteRail.querySelector("[data-site-rail-tools]");
    if (menu) scroll.append(menu);
    if (tools) scroll.append(tools);
    siteRail.prepend(scroll);
  }
  let dock = siteRail.querySelector("[data-site-rail-dock]");
  if (!dock) {
    dock = el("div", { class: "site-rail__dock", role: "group", "aria-label": "Clase" });
    dock.dataset.siteRailDock = "";
    siteRail.append(dock);
  }
  let gap = siteRail.querySelector("[data-site-rail-gap]");
  if (!gap) {
    gap = el("div", { class: "site-rail__gap" });
    gap.dataset.siteRailGap = "";
  }
  siteRail.insertBefore(gap, dock);
  return dock;
}

function railBalance() {
  const siteRail = document.querySelector("[data-site-rail]");
  if (!siteRail) return null;
  let node = siteRail.querySelector("[data-site-rail-balance]");
  if (!node) {
    node = el("div", {
      class: "site-rail__balance",
      title: "Saldo de DeepSeek y de Eleven Labs",
      hidden: "",
    });
    node.dataset.siteRailBalance = "";
    node.append(
      el("p", { "data-balance-deep": "" }, "DpSk\n…"),
      el("p", { "data-balance-eleven": "" }, "Elvn\n…"),
    );
  }
  return node;
}

function criteriaDialog(id, heading) {
  const host = el("div", { class: "homework-task__modal" });
  const dialog = el("div", {
    class: "homework-task__dialog",
    role: "dialog",
    "aria-modal": "true",
    "aria-labelledby": id,
  });
  const head = el("div", { class: "homework-task__dialog-head" });
  const title = el("p", { class: "homework-task__dialog-title", id }, heading);
  const close = el("button", { type: "button", title: "Cerrar", "aria-label": "Cerrar" });
  close.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "close"));
  const closeHost = () => {
    document.removeEventListener("keydown", onKey);
    host.remove();
  };
  const onKey = (event) => {
    if (event.key === "Escape") closeHost();
  };
  close.addEventListener("click", closeHost);
  head.append(title, close);
  dialog.append(head);
  host.append(dialog);
  host.addEventListener("click", (event) => {
    if (event.target === host) closeHost();
  });
  document.addEventListener("keydown", onKey);
  (root || document.body).append(host);
  close.focus();
  return dialog;
}

function paintCriteriaLines(list, lines, persist) {
  list.replaceChildren();
  if (!persist) {
    for (const line of lines.length ? lines : ["Ninguno."]) {
      const item = el("li");
      item.append(el("p", {}, line));
      list.append(item);
    }
    return;
  }
  lines.forEach((line, index) => {
    const item = el("li");
    const input = el("input", { type: "text", value: line, maxlength: "400", "aria-label": `Criterio ${index + 1}` });
    input.addEventListener("change", () => {
      const value = input.value.trim();
      if (!value) lines.splice(index, 1);
      else lines[index] = value;
      void persist();
    });
    const trash = railButton("Quitar criterio", () => {
      lines.splice(index, 1);
      void persist();
    }, { icon: "delete" });
    item.append(input, trash);
    list.append(item);
  });
}

function addCriterionButton(list, lines, repaint) {
  return railButton("Añadir criterio", () => {
    const rows = lines();
    if (!rows) return;
    rows.push("");
    repaint();
    const fields = list.querySelectorAll("input");
    fields[fields.length - 1]?.focus();
  }, { icon: "add" });
}

function openGeneralCriteria() {
  if (!section) return;
  const editable = canLock();
  const label = SUBJECTS.find((row) => row[0] === section)?.[1] || section;
  const dialog = criteriaDialog("general-criteria-title", "Criterios generales");
  let doc = null;
  const lists = [
    { heading: "Todas las materias", list: el("ol", { class: "agent-criteria" }), lines: () => doc.global },
    { heading: label, list: el("ol", { class: "agent-criteria" }), lines: () => doc.sections[section] },
  ];
  const persist = () => apiSend("/eoschool/curriculum/review-criteria", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      grade: doc.grade,
      global: doc.global.map((line) => line.trim()).filter(Boolean),
      sections: Object.fromEntries(Object.entries(doc.sections).map(([id, rows]) => [id, rows.map((line) => line.trim()).filter(Boolean)])),
    }),
  }).then((res) => {
    if (res.status < 200 || res.status >= 300) {
      showErrorModal({ message: res.data?.message || "No se guardaron los criterios generales.", requestId: res.requestId });
      return;
    }
    load(res.data);
  });
  const paint = () => {
    for (const row of lists) paintCriteriaLines(row.list, row.lines(), editable ? persist : null);
  };
  const load = (data) => {
    const sections = {};
    for (const [id, rows] of Object.entries(data?.sections || {})) sections[id] = Array.isArray(rows) ? rows.slice() : [];
    if (!sections[section]) sections[section] = [];
    doc = { grade: data?.grade, global: Array.isArray(data?.global) ? data.global.slice() : [], sections };
    paint();
  };
  for (const row of lists) {
    dialog.append(el("p", { class: "homework-task__dialog-title" }, row.heading), row.list);
    if (editable) dialog.append(addCriterionButton(row.list, () => doc && row.lines(), paint));
  }
  void apiSend(`/eoschool/curriculum/review-criteria?grade=${CURRICULUM_LEVEL}`).then((res) => {
    if (res.status < 200 || res.status >= 300) {
      showErrorModal({ message: res.data?.message || "No se pudieron cargar los criterios generales.", requestId: res.requestId });
      return;
    }
    load(res.data);
  });
}

function openClassCriteria() {
  if (!planDay || !section) return;
  const editable = canLock();
  const dialog = criteriaDialog("class-criteria-title", "Criterios de esta clase");
  const list = el("ol", { class: "agent-criteria" });
  let lines = [];
  const paintLines = () => paintCriteriaLines(list, lines, editable ? persist : null);
  const persist = () => apiSend("/eoschool/curriculum/review-class-criteria", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      day: planDay,
      section,
      lines: lines.map((line) => line.trim()).filter(Boolean),
    }),
  }).then((res) => {
    if (res.status < 200 || res.status >= 300) {
      showErrorModal({
        message: res.data?.message || "No se guardaron los criterios de esta clase.",
        requestId: res.requestId,
      });
      return;
    }
    lines = Array.isArray(res.data.lines) ? res.data.lines.slice() : [];
    paintLines();
  });
  dialog.append(list);
  if (editable) dialog.append(addCriterionButton(list, () => lines, paintLines));
  void apiSend(`/eoschool/curriculum/review-class-criteria?day=${planDay}&section=${encodeURIComponent(section)}`).then((res) => {
    if (res.status < 200 || res.status >= 300) {
      showErrorModal({
        message: res.data?.message || "No se pudieron cargar los criterios de esta clase.",
        requestId: res.requestId,
      });
      return;
    }
    lines = Array.isArray(res.data.lines) ? res.data.lines.slice() : [];
    paintLines();
  });
}

function sheetRailLabel(item) {
  const kind = item.kind === "clase" || item.kind === "actividad" || item.kind === "evidencia" ? item.kind : "hoja";
  return `Hoja ${item.index}, ${kind}`;
}

function paintSheetRail() {
  if (!sheetRail) return;
  if (planningOpen()) {
    sheetRail.replaceChildren();
    return;
  }
  const nodes = [];
  if (planDay && section) {
    nodes.push(railButton("Criterios de esta clase", () => { void openClassCriteria(); }, { icon: "smart_toy" }));
  }
  nodes.push(
    railButton("Clases", () => openLastPlace(), {
      icon: "calendar_view_week",
      className: "site-rail__classes",
      pressed: modal ? !modal.hidden : false,
    }),
    railButton("Comparación", () => { void openCompare(); }, {
      icon: "compare",
      pressed: compareModal ? !compareModal.hidden : false,
    }),
  );
  sheetRail.replaceChildren(...nodes);
  if (state.payload) {
    const progress = state.reviewing ? (state.reviewProgress || "…") : "";
    const button = el("button", {
      type: "button",
      class: "site-rail__review",
      title: reviewClosed() ? (dayPassed(planDay) && subjectGraded() ? "Este día ya pasó." : "El intento ya está corregido.") : (progress || "revisar"),
      "aria-label": progress ? `revisar ${progress}` : "revisar",
    });
    button.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "fact_check"));
    button.disabled = state.reviewing || reviewClosed();
    button.addEventListener("click", () => { void reviewTask(); });
    sheetRail.append(button);
  }
  const balance = railBalance();
  if (balance) sheetRail.append(balance);
}

let syncButton = null;

// One rail button that tells the child whether the ink reached the server; it opens the save progress.
function paintSync() {
  if (!syncButton) {
    syncButton = railButton("Sincronización", openSaveProgress, { icon: "cloud", className: "homework-task__sync" });
    window.setInterval(paintSync, 1000);
    window.addEventListener("online", paintSync);
    window.addEventListener("offline", paintSync);
  }
  const pending = dirtySet.size + roomAck.size + roomOut.length + (saveJob ? 1 : 0);
  let kind = "wait";
  let icon = "cloud";
  let label = "Conectando con el servidor.";
  if (!navigator.onLine || (pending && !roomReady && !flushRun)) {
    kind = "off";
    icon = "cloud_off";
    label = pending
      ? `Sin conexión. ${pending} cambio(s) esperan en este aparato y salen solos al volver la red.`
      : "Sin conexión. Lo que dibujes queda en este aparato.";
  } else if (pending) {
    kind = "busy";
    icon = "cloud_sync";
    label = `Enviando ${pending} cambio(s) al servidor.`;
  } else if (roomReady) {
    kind = "live";
    icon = "cloud_done";
    label = "Todo guardado en el servidor.";
  }
  const mark = syncButton.querySelector(".material-symbols-outlined");
  if (mark && mark.textContent !== icon) mark.textContent = icon;
  if (syncButton.dataset.sync !== kind) syncButton.dataset.sync = kind;
  if (pending) syncButton.dataset.count = pending > 99 ? "99" : String(pending);
  else delete syncButton.dataset.count;
  if (syncButton.title !== label) {
    syncButton.title = label;
    syncButton.setAttribute("aria-label", label);
  }
  return syncButton;
}

function decodeXmlText(value) {
  return String(value || "")
    .replace(/&lt;/g, "<")
    .replace(/&gt;/g, ">")
    .replace(/&amp;/g, "&");
}

function unitPlainText(unit) {
  const svg = String(unit?.svg || "");
  const lines = [];
  const re = /<text\b[^>]*>([\s\S]*?)<\/text>/gi;
  let match;
  while ((match = re.exec(svg))) {
    const line = decodeXmlText(match[1].replace(/<[^>]+>/g, "")).replace(/\s+/g, " ").trim();
    if (line) lines.push(line);
  }
  return lines.join(" ");
}

function classParagraphs() {
  const out = [];
  let heading = "";
  let headingId = "";
  let headingShown = false;
  let pendingFigure = null;
  const flushHeading = () => {
    if (!heading || headingShown) return;
    out.push({ heading, text: "", id: headingId, figure: pendingFigure });
    pendingFigure = null;
    headingShown = true;
  };
  for (const item of state.payload?.sheets || []) {
    if (item?.kind !== "clase" || !Array.isArray(item.units)) continue;
    for (const unit of item.units) {
      if (unit?.kind === "figure") {
        pendingFigure = unit;
        continue;
      }
      if (unit?.kind === "heading") {
        flushHeading();
        heading = unitPlainText(unit);
        headingId = String(unit.id || "");
        headingShown = false;
        continue;
      }
      if (unit?.kind !== "paragraph") continue;
      const text = unitPlainText(unit);
      if (!text) continue;
      out.push({ heading, text, id: String(unit.id || ""), figure: pendingFigure });
      pendingFigure = null;
      headingShown = true;
    }
  }
  flushHeading();
  return out;
}

function buildClassRead() {
  classRead = el("div", {
    class: "homework-task__zoom homework-task__read",
    hidden: "",
    role: "region",
    "aria-label": "Clase inmersiva",
  });
  readHead = el("div", { class: "homework-task__zoom-head" });
  readPrev = el("button", {
    type: "button",
    class: "homework-task__zoom-prev",
    "data-read": "anterior",
    title: "Anterior",
    "aria-label": "Anterior",
  });
  readPrev.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "chevron_left"));
  readPrev.addEventListener("click", () => stepClassRead(-1));
  readNext = el("button", {
    type: "button",
    class: "homework-task__zoom-next",
    "data-read": "continuar",
    title: "Siguiente",
    "aria-label": "Siguiente",
  });
  readNext.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "chevron_right"));
  readNext.addEventListener("click", () => stepClassRead(1));
  readCount = el("span", { class: "homework-task__zoom-count" });
  readPager = el("div", { class: "homework-task__zoom-pager" });
  readPager.append(readPrev, readCount, readNext);
  readDots = el("div", {
    class: "homework-task__zoom-dots",
    "data-read": "puntos",
    role: "group",
    "aria-label": "Ir a una parte",
  });
  readHead.append(readPager, readDots);
  readSpeak = el("button", {
    type: "button",
    title: "Dictador",
    "aria-label": "Dictador",
    "aria-pressed": "false",
  });
  const voice = el("span", { class: "homework-progress-rail__voice", "aria-hidden": "true" });
  voice.append(el("span"), el("span"), el("span"));
  readSpeak.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "volume_up"), voice);
  readSpeak.addEventListener("click", () => { void toggleClassVoice(); });
  const body = el("div", { class: "homework-task__read-body" });
  body.append(el("div", { class: "homework-task__read-block" }));
  classRead.append(readHead, body);
  root.append(classRead);
}

function paintClassRead() {
  if (!classRead) return;
  const items = classParagraphs();
  const at = Math.min(Math.max(state.classReadAt, 0), Math.max(items.length - 1, 0));
  state.classReadAt = at;
  const item = items[at];
  if (readCount) readCount.textContent = items.length ? `${at + 1} de ${items.length}` : "";
  if (readPrev) readPrev.disabled = at <= 0;
  if (readNext) readNext.disabled = !items.length || at >= items.length - 1;
  const dots = readDots;
  if (dots) {
    dots.hidden = items.length === 0;
    dots.replaceChildren(...items.map((part, index) => {
      const tip = classReadTip(part, index);
      const button = el("button", {
        type: "button",
        class: "homework-task__zoom-dot",
        title: tip,
        "aria-label": tip,
      }, String(index + 1));
      if (index === at) button.setAttribute("aria-current", "true");
      button.addEventListener("click", () => goClassRead(index));
      return button;
    }));
    revealDot(dots);
  }
  const block = classRead.querySelector(".homework-task__read-block");
  if (!block) return;
  block.replaceChildren();
  if (!item) return;
  if (item.heading) block.append(el("p", { class: "homework-task__read-title" }, item.heading));
  const href = figureHref(item.figure?.svg);
  if (href) {
    const fig = el("div", { class: "homework-task__read-figure" });
    fig.append(el("img", { src: href, alt: "Mapa de Egipto" }));
    block.append(fig);
  } else if (item.figure?.svg) {
    const fig = el("div", { class: "homework-task__read-figure" });
    const parsed = new DOMParser().parseFromString(item.figure.svg, "image/svg+xml");
    const svg = parsed.documentElement;
    if (svg && svg.localName === "svg" && !parsed.querySelector("parsererror")) {
      fig.append(document.importNode(svg, true));
    }
    block.append(fig);
  }
  if (item.text) block.append(el("p", { class: "homework-task__read-text" }, item.text));
}

function figureHref(svg) {
  const match = String(svg || "").match(/\bhref="([^"]+)"/);
  if (!match) return "";
  const href = match[1];
  if (href.startsWith("/") || href.startsWith("https://")) return href;
  return "";
}

function slideTextOf(item) {
  const heading = String(item?.heading || "").replace(/\s+/g, " ").trim();
  const text = String(item?.text || "").replace(/\s+/g, " ").trim();
  if (heading && text) return /[.!?…]$/.test(heading) ? `${heading} ${text}` : `${heading}. ${text}`;
  return heading || text;
}

function classSlideText() {
  return slideTextOf(classParagraphs()[state.classReadAt]);
}

function audioUrlFromBase64(clip) {
  const binary = atob(clip);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i += 1) bytes[i] = binary.charCodeAt(i);
  return URL.createObjectURL(new Blob([bytes], { type: "audio/mpeg" }));
}

function fetchClassVoice(text) {
  if (!text) return Promise.resolve("");
  const saved = classVoiceAudio.get(text);
  if (saved) return Promise.resolve(saved);
  const pending = classVoiceJobs.get(text);
  if (pending) return pending;
  const job = (async () => {
    const res = await apiSend("/chat/speak", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ text }),
    }, { timeoutMs: 45000, retries: 0 });
    const audio = String(res.data?.audio || "");
    if (res.status < 200 || res.status >= 300 || !audio) return "";
    const url = audioUrlFromBase64(audio);
    classVoiceAudio.set(text, url);
    return url;
  })().finally(() => {
    if (classVoiceJobs.get(text) === job) classVoiceJobs.delete(text);
  });
  classVoiceJobs.set(text, job);
  return job;
}

function fetchDictateVoice(region, index) {
  const key = dictateScoreKey(region?.dict, index);
  const saved = dictateAudio.get(key);
  if (saved) return Promise.resolve(saved);
  const pending = dictateJobs.get(key);
  if (pending) return pending;
  const job = (async () => {
    const fd = new FormData();
    fd.append("studentKey", studentKey);
    fd.append("planDay", String(planDay));
    fd.append("section", section);
    fd.append("region", region?.id || "");
    fd.append("index", String(index));
    const res = await apiSend("/chat/dictate/speak", { method: "POST", body: fd }, { timeoutMs: 45000, retries: 0 });
    const clip = String(res.data?.audio || "");
    if (res.status < 200 || res.status >= 300 || !clip) return "";
    const url = audioUrlFromBase64(clip);
    dictateAudio.set(key, url);
    return url;
  })().finally(() => {
    if (dictateJobs.get(key) === job) dictateJobs.delete(key);
  });
  dictateJobs.set(key, job);
  return job;
}

function pumpWarm() {
  while (warmRunning < 1 && warmQueue.length) {
    const job = warmQueue.shift();
    if (job.token !== warmToken) continue;
    warmRunning += 1;
    Promise.resolve()
      .then(job.run)
      .catch(() => {})
      .finally(() => {
        warmRunning -= 1;
        pumpWarm();
      });
  }
}

function preferWarm(key) {
  const at = warmQueue.findIndex((job) => job.token === warmToken && job.key === key);
  if (at <= 0) return;
  const [job] = warmQueue.splice(at, 1);
  warmQueue.unshift(job);
  pumpWarm();
}

function warmClassAudio() {
  warmToken += 1;
  const token = warmToken;
  warmQueue.length = 0;
  const slides = [];
  const seenText = new Set();
  for (const item of classParagraphs()) {
    const text = slideTextOf(item);
    if (!text || seenText.has(text)) continue;
    seenText.add(text);
    slides.push(text);
  }
  const at = Math.min(Math.max(state.classReadAt, 0), Math.max(slides.length - 1, 0));
  if (slides.length > 1 && at > 0) {
    const [current] = slides.splice(at, 1);
    slides.unshift(current);
  }
  for (const text of slides) {
    warmQueue.push({ token, key: `slide:${text}`, run: () => fetchClassVoice(text) });
  }
  const seenLine = new Set();
  for (const region of classQuestions()) {
    if (!region.dictate) continue;
    for (const line of region.lines || []) {
      const key = dictateScoreKey(region.dict, line.i);
      if (seenLine.has(key)) continue;
      seenLine.add(key);
      warmQueue.push({
        token,
        key: `dict:${key}`,
        run: () => fetchDictateVoice(region, line.i),
      });
    }
  }
  pumpWarm();
}

function stopClassVoice() {
  classVoiceToken += 1;
  if (classVoice) classVoice.pause();
  if (readSpeak) readSpeak.setAttribute("aria-pressed", "false");
}

async function toggleClassVoice() {
  if (readSpeak?.getAttribute("aria-pressed") === "true") {
    stopClassVoice();
    return;
  }
  const text = classSlideText();
  if (!text || !state.classReadOn) return;
  const token = classVoiceToken + 1;
  classVoiceToken = token;
  readSpeak?.setAttribute("aria-pressed", "true");
  preferWarm(`slide:${text}`);
  const url = await fetchClassVoice(text);
  if (token !== classVoiceToken) return;
  if (!url) {
    readSpeak?.setAttribute("aria-pressed", "false");
    showErrorModal({ message: "No se pudo leer la diapositiva." });
    return;
  }
  if (!classVoice) classVoice = new Audio();
  classVoice.onended = () => {
    if (token === classVoiceToken) readSpeak?.setAttribute("aria-pressed", "false");
  };
  classVoice.src = url;
  try {
    classVoice.currentTime = 0;
  } catch {
    /* el audio nuevo todavía no tiene duración */
  }
  try {
    await classVoice.play();
  } catch {
    if (token === classVoiceToken) {
      readSpeak?.setAttribute("aria-pressed", "false");
      showErrorModal({ message: "No se pudo leer la diapositiva." });
    }
  }
}

function openClassRead(index) {
  const items = classParagraphs();
  if (!items.length || !classRead) {
    closeClassRead();
    return;
  }
  if (state.zoomRegion) closeZoomModal();
  state.classReadOn = true;
  state.classReadAt = Math.min(Math.max(index, 0), items.length - 1);
  classRead.hidden = false;
  paintClassRead();
  syncProgressRail();
  syncPair();
  paintRail();
  writePlace();
  const text = classSlideText();
  if (text) preferWarm(`slide:${text}`);
}

function closeClassRead() {
  const was = state.classReadOn || (classRead && !classRead.hidden);
  stopClassVoice();
  state.classReadOn = false;
  if (classRead) classRead.hidden = true;
  syncProgressRail();
  syncPair();
  writePlace();
  if (was) {
    paintRail();
    if (state.zoomRegion) paintRegionZoom(false);
  }
}

function syncPair() {
  const pair = Boolean(state.classReadOn && state.zoomRegion && classRead && !classRead.hidden && zoomModal && !zoomModal.hidden);
  classRead?.classList.toggle("homework-task--pair", pair);
  zoomModal?.classList.toggle("homework-task--pair", pair);
}

function openActivity() {
  if (!classQuestions().length) return;
  if (state.classReadOn) closeClassRead();
  if (state.zoomRegion && zoomModal && !zoomModal.hidden) {
    paintRail();
    return;
  }
  showZoomQuestion(0);
}

function openPair() {
  const items = classParagraphs();
  const questions = classQuestions();
  if (!items.length || !questions.length || !classRead || !zoomModal) return;
  state.classReadOn = true;
  state.classReadAt = Math.min(Math.max(state.classReadAt, 0), items.length - 1);
  classRead.hidden = false;
  paintClassRead();
  showZoomQuestion(state.immerseOn ? state.immerseAt : 0, { keepRead: true });
}

function classReadTip(item, index) {
  const heading = String(item?.heading || "").replace(/\s+/g, " ").trim();
  const text = String(item?.text || "").replace(/\s+/g, " ").trim();
  const clip = text.length > 72 ? `${text.slice(0, 72).trim()}…` : text;
  const parts = [];
  if (heading) parts.push(heading);
  if (clip && clip !== heading) parts.push(clip);
  let tip = `${index + 1}. ${parts.join(". ") || "Parte"}`;
  if (tip.length > 96) tip = `${tip.slice(0, 96).trim()}…`;
  return tip;
}

function goClassRead(index) {
  if (!state.classReadOn) return;
  const items = classParagraphs();
  if (index < 0 || index >= items.length || index === state.classReadAt) return;
  stopClassVoice();
  state.classReadAt = index;
  paintClassRead();
  writePlace();
  const text = classSlideText();
  if (text) preferWarm(`slide:${text}`);
}

function stepClassRead(dir) {
  if (!state.classReadOn) return;
  goClassRead(state.classReadAt + dir);
}

function planningOpen() {
  return Boolean(modal && !modal.hidden);
}

function syncPlanRail() {
  const plan = planningOpen();
  document.body.classList.toggle("homework-plan-sheet", plan);
  if (inkRail) inkRail.hidden = plan;
  syncProgressRail();
  return plan;
}

function sheetButtons() {
  return (state.payload?.sheets || []).map((item) => railButton(sheetRailLabel(item), () => showSheet(item.index), {
    mark: `h${item.index}`,
    pressed: state.sheetIndex === item.index,
  }));
}

function paintDrawRail() {
  if (!inkRail) return;
  if (syncPlanRail()) {
    inkRail.replaceChildren();
    return;
  }
  const off = locked();
  const modes = el("div", { class: "homework-ink-rail__modes", role: "group", "aria-label": "Modo de la clase" });
  const readable = classParagraphs().length > 0;
  const asking = classQuestions().length > 0;
  const pair = Boolean(state.classReadOn && state.zoomRegion);
  modes.append(
    railButton("Clase inmersiva", () => openClassRead(state.classReadAt), {
      icon: "auto_stories",
      pressed: state.classReadOn && !state.zoomRegion,
      disabled: !readable,
    }),
    railButton("Par inmersivo", () => openPair(), {
      icon: "vertical_split",
      pressed: pair,
      disabled: !readable || !asking,
    }),
    railButton("Actividad inmersiva", () => openActivity(), {
      icon: "quiz",
      pressed: Boolean(state.zoomRegion) && !state.classReadOn,
      disabled: !asking,
    }),
    railButton("Hoja", () => {
      if (state.zoomRegion) closeZoomModal();
      closeClassRead();
    }, {
      icon: "description",
      pressed: !state.classReadOn && !state.zoomRegion,
    }),
  );
  const tools = el("div", { class: "homework-ink-rail__tools" });
  const sheetSurface = !state.classReadOn && !(zoomModal && !zoomModal.hidden);
  const nodes = [
    railButton("Mover", () => setTool("pan"), { icon: "pan_tool", pressed: state.tool === "pan" }),
  ];
  if (sheetSurface) {
    nodes.push(
      pencilControl(() => {
        if (classQuestions().length) openPencil();
        else setTool("draw");
      }),
      colorButton(),
      railButton("Goma", () => setTool("erase"), { icon: "ink_eraser", ink: "erase", pressed: state.tool === "erase", disabled: off }),
      brushButton(),
      strokeButton(),
    );
  }
  tools.append(...nodes);
  const sheets = el("div", { class: "homework-ink-rail__sheets", role: "group", "aria-label": "Hojas" });
  sheets.append(...sheetButtons());
  inkRail.replaceChildren(modes, tools, sheets);
}

function paintRail() {
  paintSheetRail();
  paintDrawRail();
  if (!rail) return;
  const fullscreen = railButton(document.fullscreenElement ? "Salir de pantalla completa" : "Pantalla completa", toggleFullscreen, {
    icon: document.fullscreenElement ? "fullscreen_exit" : "fullscreen",
    pressed: Boolean(document.fullscreenElement),
  });
  if (planningOpen()) {
    rail.replaceChildren(fullscreen);
    const gap = document.querySelector("[data-site-rail-gap]");
    if (gap) gap.replaceChildren();
    paintInkRail();
    return;
  }
  const nodes = [
    fullscreen,
    railButton("Imprimir", printSheet, { icon: "print", disabled: emptyEvidenceSheet() }),
  ];
  if (planDay && section) {
    nodes.push(railButton("Criterios generales", () => { void openGeneralCriteria(); }, { icon: "rule" }));
    nodes.push(paintSync());
    nodes.push(railButton("Subir", () => { void confirmUpload(); }, { icon: "cloud_upload" }));
  }
  if (state.reviewOn || state.savedView) {
    nodes.push(railButton("Tarea del niño", () => {
      state.reviewOn = false;
      state.reviewSheets = null;
      state.savedView = null;
      paintBackground();
      paintInk();
      paintRail();
    }, { icon: "draw" }));
  }
  rail.replaceChildren(...nodes);
  const gap = document.querySelector("[data-site-rail-gap]");
  if (gap) gap.replaceChildren();
  paintInkRail();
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
  state.drawPointer = null;
  state.drawKind = "";
  state.panFrom = null;
  state.zoomDrag = null;
  stopSpray();
  clearLive();
  markInkTool();
  paintRail();
  paintZoomChrome();
}

function undoLast() {
  const prev = state.undo.pop();
  if (!prev) return;
  const kept = new Set();
  for (const id of HOMEWORK_LAYER_IDS) {
    for (const path of prev[id] || []) {
      if (path.strokeId) kept.add(path.strokeId);
    }
  }
  const gone = [];
  for (const id of HOMEWORK_LAYER_IDS) {
    for (const path of state.layers[id] || []) {
      if (path.strokeId && !kept.has(path.strokeId)) gone.push(path.strokeId);
    }
  }
  state.layers = prev;
  scheduleSave(prev, state.sheetIndex);
  for (const id of gone) {
    roomSend({ op: "drop", id });
    armRoomAck(id);
  }
  paintInk();
  paintRail();
  paintZoomChrome();
}

const payloadMemory = new Map();
const inkMemory = new Map();
const dirtySet = new Set();
const keepaliveBodies = new Map();
const retryAttempts = new Map();
const RETRY_MS = [1000, 3000, 8000, 20000, 45000, 60000];
let retryTimer = 0;
let nextRetryAt = 0;
let retryStartedAt = 0;
let retryWindowMs = 0;
let flushRun = null;
let flushAgain = false;
let hardWarned = false;
let legacyAbsorbed = false;
let saveProgressModal;
let saveProgressBody;
let saveProgressTick = 0;
let serverSavePoll = 0;
let lastSaveNote = "Sin envíos todavía.";
let sendBatch = { total: 0, done: 0, current: "", active: false };
let sendPhase = "";
let sendPhaseAt = 0;
/** @type {Map<string, { stage: string, message: string, day: number, section: string, sheet: number }>} */
const serverSaveByKey = new Map();

function payloadSnapshot(day, sectionId, payload) {
  if (!payload || !Array.isArray(payload.sheets) || !payload.sheets.length) return null;
  return {
    sheets: payload.sheets,
    photos: Array.isArray(payload.photos) ? payload.photos : [],
    inks: payload.inks || [],
    locked: Boolean(payload.locked),
    readOnly: Boolean(payload.readOnly),
    columns: payload.columns || [],
    canLock: Boolean(payload.canLock),
    canGrade: Boolean(payload.canGrade),
    elapsedSeconds: timeDay === day && timeSection === sectionId ? Math.floor(timeSeconds) : Number(payload.elapsedSeconds) || 0,
  };
}

function rememberPayload(day, sectionId, payload) {
  const body = payloadSnapshot(day, sectionId, payload);
  if (!body || !studentKey) return;
  payloadMemory.set(homeworkSheetKey(studentKey, day, sectionId), body);
  void writePayload(studentKey, day, sectionId, body).catch(() => {});
}

function readLocalInk(day, sectionId, index) {
  return inkMemory.get(homeworkInkKey(studentKey, day, sectionId, index)) || "";
}

function svgHasInk(svg) {
  return String(svg || "").includes("<path");
}

function inkPathCount(svg) {
  const parts = String(svg || "").split("<path");
  return Math.max(0, parts.length - 1);
}

function payloadHasInk(payload) {
  return (payload?.inks || []).some((item) => svgHasInk(item.svg));
}

function memoryHasInk(day, sectionId) {
  const prefix = `${homeworkSheetKey(studentKey, day, sectionId)}|`;
  for (const [key, svg] of inkMemory) {
    if (key.startsWith(prefix) && svgHasInk(svg)) return true;
  }
  return payloadHasInk(payloadMemory.get(homeworkSheetKey(studentKey, day, sectionId)));
}

function sectionDirty(day, sectionId) {
  const prefix = `${homeworkSheetKey(studentKey, day, sectionId)}|`;
  for (const key of dirtySet) {
    if (key.startsWith(prefix)) return true;
  }
  return false;
}

function applyInk(payload, index, svg) {
  if (!payload) return;
  const inks = Array.isArray(payload.inks) ? payload.inks : [];
  const found = inks.find((item) => item.index === index);
  if (found) found.svg = svg;
  else inks.push({ index, svg });
  payload.inks = inks;
}

async function prepareLocal(day, sectionId) {
  if (!studentKey || !day || !sectionId) return;
  try {
    if (!legacyAbsorbed) {
      await absorbLegacyInk();
      legacyAbsorbed = true;
    }
    const loaded = await loadSection(studentKey, day, sectionId);
    const key = homeworkSheetKey(studentKey, day, sectionId);
    if (loaded.openAt) openMemory.set(key, loaded.openAt);
    for (const row of loaded.outbox) {
      dirtySet.add(row.key);
      if (row.body && row.stop !== "locked") keepaliveBodies.set(row.key, row.body);
    }
    const payload = loaded.payload ? payloadSnapshot(day, sectionId, loaded.payload) : null;
    for (const row of loaded.inks) {
      inkMemory.set(homeworkInkKey(studentKey, day, sectionId, row.index), row.svg);
      if (payload) applyInk(payload, row.index, row.svg);
    }
    if (payload) payloadMemory.set(key, payload);
  } catch {
    /* this visit still keeps strokes in memory */
  }
}

async function forgetSection(day, sectionId) {
  const prefix = `${homeworkSheetKey(studentKey, day, sectionId)}|`;
  payloadMemory.delete(homeworkSheetKey(studentKey, day, sectionId));
  for (const key of [...inkMemory.keys()]) {
    if (key.startsWith(prefix)) inkMemory.delete(key);
  }
  for (const key of [...dirtySet]) {
    if (!key.startsWith(prefix)) continue;
    dirtySet.delete(key);
    keepaliveBodies.delete(key);
    retryAttempts.delete(key);
  }
  try {
    await clearSection(studentKey, day, sectionId);
  } catch {
    /* the server attempt is already open */
  }
}

function timeStoreKey(day, sectionId) {
  return `hs-time:${studentKey}:${day}:${sectionId}`;
}

function readLocalTime(day, sectionId) {
  try {
    const n = Number(localStorage.getItem(timeStoreKey(day, sectionId)));
    return Number.isFinite(n) && n > 0 ? Math.floor(n) : 0;
  } catch {
    return 0;
  }
}

function writeLocalTime(day, sectionId, seconds) {
  try { localStorage.setItem(timeStoreKey(day, sectionId), String(Math.floor(seconds))); } catch { /* the server copy still receives the flush */ }
}

function clearLocalTime(day, sectionId) {
  try { localStorage.removeItem(timeStoreKey(day, sectionId)); } catch { /* already gone */ }
}

function formatTime(total) {
  const s = Math.max(0, Math.floor(total));
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const sec = s % 60;
  const pad = (n) => String(n).padStart(2, "0");
  return h ? `${h}:${pad(m)}:${pad(sec)}` : `${m}:${pad(sec)}`;
}

function timeLabel(total) {
  const s = Math.max(0, Math.floor(total));
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const sec = s % 60;
  const parts = [];
  if (h) parts.push(`${h} h`);
  parts.push(`${m} min`, `${sec} s`);
  return `Tiempo efectivo ${parts.join(" ")}`;
}

function paintTime() {
  if (!clock || !clockMark) return;
  const unsaved = Boolean(planDay && section && sectionDirty(planDay, section));
  if (!timeDay || !timeSection) clock.hidden = !unsaved;
  else clock.hidden = false;
  clock.dataset.stopped = timeStopped ? "true" : "false";
  if (unsaved) clock.dataset.unsaved = "true";
  else delete clock.dataset.unsaved;
  if (clockPending) clockPending.hidden = !unsaved;
  const text = formatTime(timeSeconds);
  if (clockMark.textContent !== text) clockMark.textContent = text;
  const label = unsaved ? `${timeLabel(timeSeconds)}. Sin guardar` : timeLabel(timeSeconds);
  clock.title = label;
  clock.setAttribute("aria-label", label);
}

function sheetIsEditing() {
  return Boolean(state.inkReady && state.payload && planDay && section)
    && !locked()
    && !timeStopped
    && !state.reviewOn
    && !state.savedView
    && document.visibilityState === "visible"
    && !(modal && !modal.hidden)
    && !(colorModal && !colorModal.hidden)
    && !(brushModal && !brushModal.hidden)
    && !gradeHost;
}

function tickTime() {
  const now = Date.now();
  if (sheetIsEditing() && timeDay === planDay && timeSection === section) {
    if (timeAnchor) {
      const delta = now - timeAnchor;
      if (delta > 0 && delta < 5000) timeSeconds += delta / 1000;
    }
    timeAnchor = now;
    writeLocalTime(timeDay, timeSection, timeSeconds);
    if (Math.floor(timeSeconds) > 0 && Math.floor(timeSeconds) % 15 === 0) void flushTime();
  } else {
    timeAnchor = 0;
  }
  paintTime();
}

function timeBody() {
  if (!timeDay || !timeSection) return "";
  const seconds = Math.floor(timeSeconds);
  if (seconds < 1) return "";
  return JSON.stringify({ studentKey, planDay: timeDay, section: timeSection, seconds });
}

async function flushTime() {
  const body = timeBody();
  if (!body || timeFlushing) return;
  const day = timeDay;
  const sectionId = timeSection;
  const sent = Math.floor(timeSeconds);
  timeFlushing = true;
  try {
    const { status, data } = await apiSend("/eoschool/curriculum/homework/time", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body,
    });
    if (status < 200 || status >= 300) return;
    const stored = Number(data.seconds);
    if (Number.isFinite(stored)) {
      if (timeDay === day && timeSection === sectionId) {
        timeSeconds = Math.max(timeSeconds, stored);
        if (data.stopped) {
          timeStopped = true;
          timeSeconds = stored;
          timeAnchor = 0;
          if (state.payload && planDay === day && section === sectionId) {
            state.payload.readOnly = true;
            state.payload.elapsedSeconds = stored;
            state.payload.locked = true;
            paintRail();
          }
        }
      }
      if (stored >= sent) clearLocalTime(day, sectionId);
    }
    paintTime();
  } catch {
    /* the local copy keeps the seconds until the next flush */
  } finally {
    timeFlushing = false;
  }
}

function adoptTime(day, sectionId, serverSeconds, stopped) {
  if (!day || !sectionId) return;
  if (timeDay !== day || timeSection !== sectionId) void flushTime();
  const local = readLocalTime(day, sectionId);
  const server = Number(serverSeconds) || 0;
  const next = Math.max(server, local);
  if (timeDay === day && timeSection === sectionId) timeSeconds = Math.max(timeSeconds, next);
  else {
    timeSeconds = next;
    timeAnchor = 0;
  }
  timeDay = day;
  timeSection = sectionId;
  timeStopped = Boolean(stopped);
  paintTime();
  if (!timeStopped && local > server) void flushTime();
}

function noteHard(message) {
  paintTime();
  if (hardWarned) return;
  hardWarned = true;
  showErrorModal({ message, local: true });
}

function formatRetryWait(ms) {
  const total = Math.max(0, Math.ceil(ms / 1000));
  if (total < 60) return `${total} s`;
  const m = Math.floor(total / 60);
  const s = total % 60;
  return s ? `${m} min ${s} s` : `${m} min`;
}

function formatBytes(n) {
  const size = Math.max(0, Number(n) || 0);
  if (size < 1024) return `${size} B`;
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`;
  return `${(size / (1024 * 1024)).toFixed(1)} MB`;
}

function parseOutboxKey(key) {
  const parts = String(key || "").split("|");
  if (parts.length < 4) return null;
  const sheet = Number(parts[parts.length - 1]);
  const sectionId = parts[parts.length - 2] || "";
  const day = Number(parts[parts.length - 3]);
  if (!(day > 0) || !sectionId || !(sheet > 0)) return null;
  return { day, sectionId, sheet };
}

function pendingPartRows() {
  const rows = [];
  for (const key of dirtySet) {
    const parsed = parseOutboxKey(key);
    if (!parsed) continue;
    const body = keepaliveBodies.get(key) || "";
    rows.push({
      key,
      day: parsed.day,
      sectionId: parsed.sectionId,
      sheet: parsed.sheet,
      bytes: body.length,
      tries: retryAttempts.get(key) || 0,
      current: sendBatch.active && sendBatch.current === key,
    });
  }
  rows.sort((a, b) => a.day - b.day || a.sectionId.localeCompare(b.sectionId) || a.sheet - b.sheet);
  return rows;
}

function closeSaveProgress() {
  if (!saveProgressModal) return;
  saveProgressModal.hidden = true;
  if (saveProgressTick) {
    window.clearInterval(saveProgressTick);
    saveProgressTick = 0;
  }
  if (serverSavePoll) {
    window.clearInterval(serverSavePoll);
    serverSavePoll = 0;
  }
  paintRail();
}

function setBarFill(fill, ratio) {
  if (!(fill instanceof HTMLElement)) return;
  const clamped = Math.max(0, Math.min(1, ratio));
  fill.style.transform = `scaleX(${clamped})`;
  fill.parentElement?.setAttribute("aria-valuenow", String(Math.round(clamped * 100)));
}

function rememberServerSave(key, day, sectionId, sheet, server) {
  if (!key || !server || typeof server !== "object") return;
  const stage = String(server.stage || "").trim();
  const message = String(server.message || "").trim();
  if (!stage && !message) return;
  serverSaveByKey.set(key, {
    stage: stage || "idle",
    message: message || "Sin mensaje del servidor.",
    day: Number(day) || 0,
    section: String(sectionId || ""),
    sheet: Number(sheet) || 0,
  });
  if (message) lastSaveNote = message;
}

function serverSaveLabel(entry) {
  if (!entry) return "";
  const stage = String(entry.stage || "");
  if (stage === "ink") return "dibujo guardado";
  if (stage === "queued") return "foto en cola";
  if (stage === "raster") return "dibujando foto";
  if (stage === "upload") return "subiendo foto";
  if (stage === "done") return "listo en servidor";
  if (stage === "error") return "foto falló";
  if (stage === "idle") return "sin trabajo";
  return stage || "servidor";
}

async function refreshServerSaves() {
  if (!studentKey || !serverSaveByKey.size) return;
  const open = [...serverSaveByKey.entries()].filter(([, row]) => {
    const stage = String(row?.stage || "");
    return stage && stage !== "done" && stage !== "error" && stage !== "idle";
  });
  for (const [key, row] of open) {
    if (!row?.day || !row.section || !row.sheet) continue;
    const q = new URLSearchParams({
      studentKey,
      planDay: String(row.day),
      section: row.section,
      sheet: String(row.sheet),
    });
    try {
      const { status, data } = await apiSend(`/eoschool/curriculum/homework/save?${q}`, {
        cache: "no-store",
      }, { retries: 0, timeoutMs: 8000 });
      if (status >= 200 && status < 300 && data?.server) {
        rememberServerSave(key, row.day, row.section, row.sheet, data.server);
        paintSaveProgress();
      }
    } catch {
      /* keep the last known stage */
    }
  }
}

function paintSaveProgress() {
  if (!saveProgressBody || saveProgressModal?.hidden) return;
  const pending = dirtySet.size;
  const parts = pendingPartRows();
  const retries = [...retryAttempts.values()];
  const maxTry = retries.length ? Math.max(...retries) : 0;
  const sending = Boolean(flushRun) || sendBatch.active;
  const note = saveProgressBody.querySelector("[data-save-note]");
  const serverNote = saveProgressBody.querySelector("[data-save-server]");
  const sendLabel = saveProgressBody.querySelector("[data-save-send-label]");
  const sendFill = saveProgressBody.querySelector("[data-save-send-fill]");
  const retryLabel = saveProgressBody.querySelector("[data-save-retry-label]");
  const retryFill = saveProgressBody.querySelector("[data-save-retry-fill]");
  const loader = saveProgressBody.querySelector("[data-save-loader]");
  const list = saveProgressBody.querySelector("[data-save-parts]");
  if (note) {
    let text = lastSaveNote;
    if (sending && sendPhaseAt) {
      const secs = Math.max(0, Math.floor((Date.now() - sendPhaseAt) / 1000));
      text = `${lastSaveNote} (${secs} s)`;
    }
    note.textContent = text;
  }
  if (serverNote) {
    const currentServer = sendBatch.current ? serverSaveByKey.get(sendBatch.current) : null;
    const openServer = [...serverSaveByKey.values()].find((row) => {
      const stage = String(row?.stage || "");
      return stage && stage !== "done" && stage !== "error" && stage !== "idle";
    });
    const latest = [...serverSaveByKey.values()].at(-1);
    const shown = currentServer || openServer || latest;
    if (shown?.message) {
      serverNote.textContent = `Servidor: ${shown.message}`;
    } else {
      serverNote.textContent = "Servidor: aún no reporta etapas de esta hoja.";
    }
  }
  if (loader) loader.hidden = !sending;
  if (sendLabel) {
    if (sending && sendBatch.total > 0) {
      sendLabel.textContent = `Envío ${Math.min(sendBatch.done + 1, sendBatch.total)} de ${sendBatch.total}.`;
    } else if (pending) {
      sendLabel.textContent = `Pendientes de enviar: ${pending}.`;
    } else {
      sendLabel.textContent = "No hay hojas pendientes de enviar.";
    }
  }
  if (sendFill) {
    const ratio = sendBatch.total > 0
      ? (sending ? sendBatch.done / sendBatch.total : 1)
      : (pending ? 0 : 1);
    setBarFill(sendFill, ratio);
  }
  const waitLeft = nextRetryAt - Date.now();
  if (retryLabel) {
    if (waitLeft > 0) {
      retryLabel.textContent = `Próximo envío en ${formatRetryWait(waitLeft)}.`;
    } else if (sending) {
      retryLabel.textContent = "Enviando ahora.";
    } else if (pending) {
      retryLabel.textContent = "El próximo envío sale al fallar uno, o al volver la red.";
    } else {
      retryLabel.textContent = "No hay reintento programado.";
    }
  }
  if (retryFill) {
    if (waitLeft > 0 && retryWindowMs > 0) {
      const elapsed = Date.now() - retryStartedAt;
      setBarFill(retryFill, elapsed / retryWindowMs);
    } else {
      setBarFill(retryFill, sending || !pending ? 1 : 0);
    }
  }
  if (list) {
    list.replaceChildren();
    if (!parts.length) {
      list.append(el("p", { class: "homework-save-progress__empty" }, "Sin partes en cola."));
    } else {
      for (const part of parts) {
        const row = el("div", {
          class: part.current ? "homework-save-progress__part is-current" : "homework-save-progress__part",
        });
        const server = serverSaveByKey.get(part.key);
        const mark = el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, part.current ? "cloud_upload" : "description");
        const copy = el("div", { class: "homework-save-progress__part-copy" });
        copy.append(
          el("p", {}, `D${part.day} · ${subjectLabel(part.sectionId)} · hoja ${part.sheet}`),
          el("p", { class: "homework-save-progress__meta" }, [
            formatBytes(part.bytes),
            part.tries ? `reintento ${part.tries}` : "sin reintento",
            part.current ? "enviando" : "en cola",
            server ? serverSaveLabel(server) : null,
          ].filter(Boolean).join(" · ")),
        );
        if (server?.message) {
          copy.append(el("p", { class: "homework-save-progress__meta" }, server.message));
        }
        row.append(mark, copy);
        list.append(row);
      }
    }
    for (const [key, server] of serverSaveByKey) {
      if (parts.some((part) => part.key === key)) continue;
      if (!server?.day || !server.section || !server.sheet) continue;
      const row = el("div", { class: "homework-save-progress__part" });
      const mark = el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "cloud_done");
      const copy = el("div", { class: "homework-save-progress__part-copy" });
      copy.append(
        el("p", {}, `D${server.day} · ${subjectLabel(server.section)} · hoja ${server.sheet}`),
        el("p", { class: "homework-save-progress__meta" }, serverSaveLabel(server)),
      );
      if (server.message) {
        copy.append(el("p", { class: "homework-save-progress__meta" }, server.message));
      }
      row.append(mark, copy);
      list.append(row);
    }
  }
  if (maxTry && note && !lastSaveNote.includes("reintent")) {
    /* the note already carries the last server result */
  }
}

function openSaveProgress() {
  if (!saveProgressModal) buildSaveProgressModal();
  saveProgressModal.hidden = false;
  paintSaveProgress();
  paintRail();
  if (saveProgressTick) window.clearInterval(saveProgressTick);
  saveProgressTick = window.setInterval(paintSaveProgress, 250);
  if (serverSavePoll) window.clearInterval(serverSavePoll);
  serverSavePoll = window.setInterval(() => { void refreshServerSaves(); }, 750);
  void refreshServerSaves();
  void flushOutbox();
}

function buildSaveProgressModal() {
  if (saveProgressModal) return;
  saveProgressModal = el("div", { class: "homework-task__modal", hidden: "" });
  const dialog = el("div", {
    class: "homework-task__dialog homework-task__dialog--save-progress",
    role: "dialog",
    "aria-modal": "true",
    "aria-labelledby": "homework-save-progress-title",
  });
  const head = el("div", { class: "homework-task__dialog-head" });
  const title = el("p", {
    class: "homework-task__dialog-title",
    id: "homework-save-progress-title",
  }, "Progreso de guardado");
  const close = el("button", { type: "button", title: "Cerrar", "aria-label": "Cerrar" });
  close.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "close"));
  close.addEventListener("click", closeSaveProgress);
  head.append(title, close);
  saveProgressBody = el("div", { class: "homework-save-progress" });
  const note = el("p", { "data-save-note": "" }, lastSaveNote);
  const server = el("p", {
    "data-save-server": "",
    class: "homework-save-progress__server",
  }, "Servidor: aún no reporta etapas de esta hoja.");
  const loader = el("div", {
    class: "homework-save-progress__loading",
    "data-save-loader": "",
    role: "status",
    hidden: "",
  });
  loader.append(
    el("span", { class: "homework-task__spinner", "aria-hidden": "true" }),
    el("span", {}, "Enviando"),
  );
  const sendBlock = el("div", { class: "homework-save-progress__block" });
  const sendBar = el("div", {
    class: "homework-save-progress__bar",
    role: "progressbar",
    "aria-valuemin": "0",
    "aria-valuemax": "100",
    "aria-valuenow": "0",
    "aria-label": "Avance del envío",
  });
  sendBar.append(el("div", { class: "homework-save-progress__fill", "data-save-send-fill": "" }));
  sendBlock.append(el("p", { "data-save-send-label": "" }, "No hay hojas pendientes de enviar."), sendBar);
  const retryBlock = el("div", { class: "homework-save-progress__block" });
  const retryBar = el("div", {
    class: "homework-save-progress__bar",
    role: "progressbar",
    "aria-valuemin": "0",
    "aria-valuemax": "100",
    "aria-valuenow": "0",
    "aria-label": "Cuenta para el próximo envío",
  });
  retryBar.append(el("div", {
    class: "homework-save-progress__fill homework-save-progress__fill--retry",
    "data-save-retry-fill": "",
  }));
  retryBlock.append(el("p", { "data-save-retry-label": "" }, "No hay reintento programado."), retryBar);
  const parts = el("div", { class: "homework-save-progress__parts", "data-save-parts": "" });
  saveProgressBody.append(
    note,
    server,
    loader,
    sendBlock,
    retryBlock,
    el("p", { class: "homework-save-progress__parts-title" }, "Partes de la respuesta"),
    parts,
  );
  dialog.append(head, saveProgressBody);
  saveProgressModal.append(dialog);
  saveProgressModal.addEventListener("click", (event) => {
    if (event.target === saveProgressModal) closeSaveProgress();
  });
  root.append(saveProgressModal);
}

function armRetry(key) {
  const count = (retryAttempts.get(key) || 0) + 1;
  retryAttempts.set(key, count);
  const wait = RETRY_MS[Math.min(count - 1, RETRY_MS.length - 1)];
  const due = Date.now() + wait;
  if (!nextRetryAt || due < nextRetryAt) {
    nextRetryAt = due;
    retryStartedAt = Date.now();
    retryWindowMs = wait;
  }
  paintSaveProgress();
  if (retryTimer) return;
  retryTimer = window.setTimeout(() => {
    retryTimer = 0;
    nextRetryAt = 0;
    retryStartedAt = 0;
    retryWindowMs = 0;
    lastSaveNote = "Reintentando el envío ahora.";
    paintSaveProgress();
    void flushOutbox();
  }, wait);
}

async function gzipText(text) {
  if (typeof CompressionStream !== "function") return null;
  const stream = new Blob([text]).stream().pipeThrough(new CompressionStream("gzip"));
  return new Uint8Array(await new Response(stream).arrayBuffer());
}

async function sendOutboxRow(row) {
  try {
    const parsed = JSON.parse(row.body);
    const previous = readLocalInk(row.day, row.section, row.sheet)
      || (row.day === planDay && row.section === section
        ? ((state.payload?.inks || []).find((item) => item.index === row.sheet)?.svg || "")
        : "");
    if (!svgHasInk(parsed?.svg) && svgHasInk(previous)) {
      const removed = await ackOutbox(row.key, row.body);
      if (removed) {
        dirtySet.delete(row.key);
        keepaliveBodies.delete(row.key);
        retryAttempts.delete(row.key);
        lastSaveNote = "Se descartó un envío vacío para no borrar la tarea.";
        paintSaveProgress();
      }
      return;
    }
  } catch {
    /* the body still goes to the server */
  }
  let payload = row.body;
  const headers = { "Content-Type": "application/json" };
  let packed = false;
  sendPhase = "pack";
  sendPhaseAt = Date.now();
  lastSaveNote = `Preparando D${row.day} · ${subjectLabel(row.section)} · hoja ${row.sheet}.`;
  paintSaveProgress();
  if (payload.length > 700000) {
    const gzipped = await gzipText(payload);
    if (gzipped && gzipped.byteLength < 900000) {
      payload = gzipped;
      headers["Content-Encoding"] = "gzip";
      packed = true;
    } else {
      const compact = compactOutboxBody(row.body);
      if (compact !== row.body) {
        const updated = await replaceOutboxBody(row.key, row.body, compact);
        if (!updated) return;
        row.body = compact;
        keepaliveBodies.set(row.key, compact);
        payload = compact;
        const packedCompact = await gzipText(payload);
        if (packedCompact && packedCompact.byteLength < 900000) {
          payload = packedCompact;
          headers["Content-Encoding"] = "gzip";
          packed = true;
        }
      }
    }
  }
  sendPhase = "put";
  sendPhaseAt = Date.now();
  lastSaveNote = `Esperando respuesta del servidor · hoja ${row.sheet}.`;
  paintSaveProgress();
  const { status, data } = await apiSend("/eoschool/curriculum/homework", {
    method: "PUT",
    headers,
    body: payload,
  }, { retries: 0, timeoutMs: 25000 });
  sendPhase = "";
  if (status >= 200 && status < 300) {
    const removed = await ackOutbox(row.key, row.body);
    if (!removed) return;
    dirtySet.delete(row.key);
    keepaliveBodies.delete(row.key);
    retryAttempts.delete(row.key);
    if (!retryAttempts.size) nextRetryAt = 0;
    sheetCache.delete(sheetKey(row.day, row.section));
    if (row.day === planDay && row.section === section) rememberPayload(row.day, row.section, state.payload);
    rememberServerSave(row.key, row.day, row.section, row.sheet, data?.server);
    if (!data?.server?.message) {
      lastSaveNote = `Guardado en el servidor · hoja ${row.sheet || "?"} · ${new Date().toLocaleTimeString("es-VE", { hour: "2-digit", minute: "2-digit", second: "2-digit" })}.`;
    }
    paintTime();
    paintSaveProgress();
    void (async () => {
      for (let i = 0; i < 40; i += 1) {
        const entry = serverSaveByKey.get(row.key);
        const stage = String(entry?.stage || "");
        if (!entry || stage === "done" || stage === "error" || stage === "idle") break;
        await new Promise((resolve) => window.setTimeout(resolve, 750));
        await refreshServerSaves();
      }
    })();
    return;
  }
  if (status === 409) {
    const message = String(data?.message || "");
    if (message.includes("Este día ya pasó")) {
      lastSaveNote = "El día ya pasó y la hoja sigue en este aparato. Se reintenta el envío.";
      armRetry(row.key);
      return;
    }
    await stopOutbox(row.key, "locked");
    keepaliveBodies.delete(row.key);
    if (row.day === planDay && row.section === section && state.payload) state.payload.locked = true;
    paintRail();
    lastSaveNote = message || "La hoja está cerrada.";
    noteHard(message || "La hoja está cerrada. El dibujo sigue en este aparato.");
    return;
  }
  if (status === 400 || status === 413) {
    await stopOutbox(row.key, status === 413 && packed ? "stuck" : "invalid");
    keepaliveBodies.delete(row.key);
    lastSaveNote = status === 413 ? "El dibujo no cabe en el servidor." : "El servidor rechazó el dibujo.";
    noteHard(status === 413
      ? "El dibujo no cabe en el servidor. Sigue en este aparato."
      : (data?.message || "No se pudo guardar en el servidor. El dibujo sigue en este aparato."));
    return;
  }
  if (data?.error === "timeout") {
    lastSaveNote = "El servidor tardó más de 25 s. Se reintenta el envío.";
  } else if (status === 0) {
    lastSaveNote = "No hubo respuesta de red. Se reintenta el envío.";
  } else {
    lastSaveNote = `El servidor respondió ${status}. Se reintenta el envío.`;
  }
  armRetry(row.key);
}

let uploadHost = null;
let uploadKey = null;

function closeUploadConfirm() {
  if (uploadKey) {
    document.removeEventListener("keydown", uploadKey);
    uploadKey = null;
  }
  if (!uploadHost) return;
  uploadHost.remove();
  uploadHost = null;
}

function releaseRetryWait() {
  if (retryTimer) {
    window.clearTimeout(retryTimer);
    retryTimer = 0;
  }
  nextRetryAt = 0;
  retryStartedAt = 0;
  retryWindowMs = 0;
}

async function sheetsToUpload() {
  const rows = (await uploadOutbox()).filter((row) => row.key && row.body);
  const seen = new Set(rows.map((row) => row.key));
  const add = (day, sectionId, sheet, svg) => {
    if (!svgHasInk(svg)) return;
    const key = homeworkInkKey(studentKey, day, sectionId, sheet);
    if (seen.has(key)) return;
    seen.add(key);
    rows.push({
      key,
      body: homeworkInkBody(studentKey, day, sectionId, sheet, svg, true),
      day,
      section: sectionId,
      sheet,
      stop: "",
    });
  };
  if (planDay) {
    for (const ink of await listDayInk(studentKey, planDay)) add(ink.day, ink.section, ink.sheet, ink.svg);
  }
  if (planDay && section && state.inkReady) add(planDay, section, state.sheetIndex, inkSvgFromLayers(state.layers));
  rows.sort((a, b) => a.day - b.day || String(a.section).localeCompare(String(b.section)) || a.sheet - b.sheet);
  return rows;
}

async function confirmUpload() {
  const rows = await sheetsToUpload();
  closeUploadConfirm();
  const host = el("div", {
    class: "error-modal",
    role: "dialog",
    "aria-modal": "true",
    "aria-labelledby": "homework-upload-title",
  });
  const dialog = el("div", { class: "error-modal-dialog" });
  const top = el("div", { class: "error-modal-top" });
  top.append(el("h2", { id: "homework-upload-title" }, "Subir"));
  const close = el("button", { type: "button", class: "error-modal-close", "aria-label": "Cancelar" });
  close.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "close"));
  close.addEventListener("click", closeUploadConfirm);
  top.append(close);
  const body = el("div", { class: "error-modal-body" });
  if (!rows.length) {
    body.append(el("p", {}, "No hay hojas pendientes en este aparato."));
  } else {
    body.append(el("p", {}, "Estas hojas se guardan como están. No se califican."));
    for (const row of rows) {
      body.append(el("p", {}, `D${row.day} · ${subjectLabel(row.section)} · hoja ${row.sheet}`));
    }
  }
  const actions = el("div", { class: "error-modal-actions" });
  const cancel = el("button", { type: "button" }, "Cancelar");
  cancel.addEventListener("click", closeUploadConfirm);
  actions.append(cancel);
  let go = null;
  if (rows.length) {
    go = el("button", { type: "button" }, "Subir");
    go.addEventListener("click", () => {
      closeUploadConfirm();
      void startUpload(rows);
    });
    actions.append(go);
  }
  dialog.append(top, body, actions);
  host.append(dialog);
  host.addEventListener("click", (event) => {
    if (event.target === host) closeUploadConfirm();
  });
  uploadKey = (event) => {
    if (event.key !== "Escape") return;
    closeUploadConfirm();
  };
  document.addEventListener("keydown", uploadKey);
  root.append(host);
  uploadHost = host;
  const focus = go || cancel;
  if (focus instanceof HTMLElement) focus.focus();
}

async function sheetUploadBody(row) {
  let queued = "";
  try {
    queued = JSON.parse(row.body)?.svg || "";
  } catch {
    queued = "";
  }
  const stored = await readInk(studentKey, row.day, row.section, row.sheet);
  const svg = inkPathCount(stored) > inkPathCount(queued) ? stored : queued;
  if (!svgHasInk(svg)) return row.body;
  return homeworkInkBody(studentKey, row.day, row.section, row.sheet, svg, true);
}

async function startUpload(rows) {
  for (const row of rows) {
    const body = await sheetUploadBody(row);
    const replaced = await replaceOutboxBody(row.key, row.body, body);
    if (replaced) row.body = body;
    else {
      let svg = "";
      try {
        svg = JSON.parse(body)?.svg || "";
      } catch {
        svg = "";
      }
      if (svgHasInk(svg)) {
        const saved = await saveInk(studentKey, row.day, row.section, row.sheet, svg, true);
        row.body = saved.body;
      }
    }
    if (row.stop) await stopOutbox(row.key, "");
    dirtySet.add(row.key);
    if (row.body) keepaliveBodies.set(row.key, row.body);
  }
  releaseRetryWait();
  lastSaveNote = "Subiendo las hojas de este aparato.";
  openSaveProgress();
  void flushOutbox();
}

function flushOutbox() {
  if (flushRun) {
    flushAgain = true;
    return flushRun;
  }
  flushRun = (async () => {
    try {
      const rows = (await pendingOutbox()).filter((row) => row.key && row.body);
      sendBatch = { total: rows.length, done: 0, current: "", active: rows.length > 0 };
      paintSaveProgress();
      for (const row of rows) {
        dirtySet.add(row.key);
        keepaliveBodies.set(row.key, row.body);
        sendBatch.current = row.key;
        paintSaveProgress();
        await sendOutboxRow(row);
        sendBatch.done += 1;
        sendBatch.current = "";
        paintSaveProgress();
      }
    } catch {
      lastSaveNote = "Falló la cola de envío. Se reintenta.";
      armRetry("outbox");
    } finally {
      flushRun = null;
      sendPhase = "";
      sendBatch = { total: 0, done: 0, current: "", active: false };
      paintTime();
      paintSaveProgress();
      if (flushAgain) {
        flushAgain = false;
        void flushOutbox();
      }
    }
  })();
  return flushRun;
}

function rememberSheetInk(day, sectionId, index, svg) {
  inkMemory.set(homeworkInkKey(studentKey, day, sectionId, index), svg);
  if (day === planDay && sectionId === section) applyInk(state.payload, index, svg);
  const key = sheetKey(day, sectionId);
  let cached = sheetCache.get(key);
  if (!cached && state.payload && day === planDay && sectionId === section) {
    sheetCache.set(key, state.payload);
    cached = state.payload;
  }
  if (cached && cached !== state.payload) applyInk(cached, index, svg);
  rememberPayload(day, sectionId, day === planDay && sectionId === section ? state.payload : cached);
  noteInk(day, sectionId, index, svg);
  if (studentKey && svg) void writeInk(studentKey, day, sectionId, index, svg).catch(() => {});
}

async function flushSave() {
  saveQueued = false;
  const job = saveJob;
  saveJob = null;
  if (!job) return;
  const svg = inkSvgFromLayers(job.layers);
  const previous = readLocalInk(job.day, job.sectionId, job.index)
    || (state.payload?.inks || []).find((item) => item.index === job.index)?.svg
    || "";
  // An empty open must not queue a wipe over a drawing that already has strokes.
  if (!svgHasInk(svg) && svgHasInk(previous) && !job.cleared) {
    lastSaveNote = "Se omitió un guardado vacío para no borrar la tarea.";
    paintSaveProgress();
    return;
  }
  rememberSheetInk(job.day, job.sectionId, job.index, svg);
  if (roomReady && !roomForceSave) {
    lastSaveNote = "En vivo.";
    paintSaveProgress();
    noteInkCopy(`guardar hoja ${job.index} en vivo trazos ${inkPathCount(svg)}`);
    return;
  }
  const merge = roomForceSave && !job.cleared;
  roomForceSave = false;
  const key = homeworkInkKey(studentKey, job.day, job.sectionId, job.index);
  const body = homeworkInkBody(studentKey, job.day, job.sectionId, job.index, svg, merge);
  dirtySet.add(key);
  keepaliveBodies.set(key, body);
  lastSaveNote = "Guardando en este aparato…";
  paintSaveProgress();
  try {
    const row = await saveInk(studentKey, job.day, job.sectionId, job.index, svg, merge);
    if (row.stop === "locked") keepaliveBodies.delete(key);
    else keepaliveBodies.set(key, row.body);
    lastSaveNote = "En cola para el servidor.";
  } catch {
    noteHard("No se pudo guardar en este aparato. El dibujo sigue en esta visita.");
    lastSaveNote = "Falló el guardado en este aparato.";
  }
  paintTime();
  paintSaveProgress();
  void flushOutbox();
}

function scheduleSave(next, index, cleared = false) {
  if (!state.inkReady || locked() || !planDay || !section) return;
  saveJob = {
    layers: next,
    index,
    day: planDay,
    sectionId: section,
    cleared: Boolean(cleared) || Boolean(saveJob?.cleared),
  };
  if (saveQueued) return;
  saveQueued = true;
  window.setTimeout(() => { void flushSave(); }, 0);
}

function syncUndoButton() {
  const off = locked() || state.undo.length === 0;
  const zoomButton = zoomModal?.querySelector('[aria-label="Deshacer"]');
  if (zoomButton) zoomButton.disabled = off;
  const railButtonUndo = inkRail?.querySelector('[aria-label="Deshacer"]');
  if (railButtonUndo) railButtonUndo.disabled = off;
}

window.addEventListener("pagehide", () => {
  const job = saveJob;
  if (job) {
    saveJob = null;
    saveQueued = false;
    const svg = inkSvgFromLayers(job.layers);
    const previous = readLocalInk(job.day, job.sectionId, job.index) || "";
    if (!svgHasInk(svg) && svgHasInk(previous) && !job.cleared) {
      /* keep the drawing that already has strokes */
    } else {
      rememberSheetInk(job.day, job.sectionId, job.index, svg);
      const key = homeworkInkKey(studentKey, job.day, job.sectionId, job.index);
      const body = homeworkInkBody(studentKey, job.day, job.sectionId, job.index, svg);
      keepaliveBodies.set(key, body);
      void saveInk(studentKey, job.day, job.sectionId, job.index, svg);
    }
  }
  for (const body of keepaliveBodies.values()) sendKeepalive("/eoschool/curriculum/homework", body);
});

function remember(next) {
  const previous = inkSvgFromLayers(state.layers);
  const upcoming = inkSvgFromLayers(next);
  state.undo = [...state.undo.slice(-30), cloneLayers(state.layers)];
  state.layers = next;
  scheduleSave(next, state.sheetIndex, svgHasInk(previous) && !svgHasInk(upcoming));
  syncUndoButton();
}

function writingTool() {
  return state.tool === "draw" || state.tool === "erase";
}

let sprayTimer = 0;

function stopSpray() {
  if (!sprayTimer) return;
  window.clearInterval(sprayTimer);
  sprayTimer = 0;
}

function onZoomSheet(event) {
  return event.currentTarget === zoomInk || event.currentTarget === zoomFigure;
}

function penBarrel(event) {
  if (event.pointerType !== "pen" || event.button !== 2) return false;
  return (event.buttons & 1) === 0 && (event.buttons & 32) === 0;
}

function penEraserTip(event) {
  if (event.pointerType !== "pen") return false;
  return event.button === 5 || (event.buttons & 32) !== 0;
}

let inkCursor = null;

function cursorMark(kind) {
  const svg = document.createElementNS(SVG_NS, "svg");
  svg.setAttribute("viewBox", "0 0 32 32");
  svg.setAttribute("class", kind === "draw" ? "homework-ink-cursor__draw" : "homework-ink-cursor__erase");
  const add = (d, fill) => {
    const path = document.createElementNS(SVG_NS, "path");
    path.setAttribute("d", d);
    path.setAttribute("fill", fill);
    path.setAttribute("stroke", "#ffffff");
    path.setAttribute("stroke-width", "1.5");
    path.setAttribute("stroke-linejoin", "round");
    svg.append(path);
  };
  if (kind === "draw") {
    add("M0 32 L9 23 L18 14 L22 18 L13 27 Z", "#1c1917");
    add("M18 14 L22 10 L26 14 L22 18 Z", "#e7c27a");
    add("M22 10 L26 6 L29 9 L25 13 Z", "#f9a8d4");
  } else {
    add("M0 32 L4 22 L18 22 L14 32 Z", "#f9a8d4");
    add("M4 22 L8 16 L22 16 L18 22 Z", "#f472b6");
  }
  return svg;
}

function ensureInkCursor() {
  if (inkCursor) return inkCursor;
  inkCursor = el("div", { class: "homework-ink-cursor", "aria-hidden": "true", hidden: "" });
  inkCursor.append(cursorMark("draw"), cursorMark("erase"));
  document.body.append(inkCursor);
  return inkCursor;
}

function markInkTool() {
  const tool = writingTool() ? state.tool : "";
  for (const node of document.querySelectorAll(".homework-task__ink, .homework-task__zoom-sheet")) {
    if (tool) node.dataset.tool = tool;
    else delete node.dataset.tool;
  }
  const cursor = ensureInkCursor();
  cursor.dataset.tool = tool;
  if (!tool) cursor.hidden = true;
}

function overInkSurface(event) {
  const node = event.target;
  return node instanceof Element && Boolean(node.closest(".homework-task__ink, .homework-task__zoom-sheet"));
}

function placeInkCursor(event) {
  const cursor = ensureInkCursor();
  const tool = writingTool() ? state.tool : "";
  cursor.dataset.tool = tool;
  const drawing = state.draft != null || state.drawPointer != null;
  if (!tool || (!overInkSurface(event) && !drawing)) {
    cursor.hidden = true;
    return;
  }
  if (!Number.isFinite(event.clientX) || !Number.isFinite(event.clientY)) return;
  cursor.hidden = false;
  cursor.style.transform = `translate(${event.clientX}px, ${event.clientY}px) translate(0, -100%)`;
}

function bindInkCursor() {
  ensureInkCursor();
  document.addEventListener("pointerover", placeInkCursor, true);
  document.addEventListener("pointerdown", (event) => {
    if (penBarrel(event)) {
      const control = event.target instanceof Element && event.target.closest("input, textarea, button, a");
      if (!control) {
        event.preventDefault();
        event.stopPropagation();
        setTool(state.tool === "erase" ? "draw" : "erase");
      }
    } else if (penEraserTip(event) && state.tool !== "erase") {
      setTool("erase");
    }
    placeInkCursor(event);
  }, true);
  document.addEventListener("pointermove", placeInkCursor, true);
  document.addEventListener("pointerup", placeInkCursor, true);
  document.addEventListener("contextmenu", (event) => {
    if (overInkSurface(event)) event.preventDefault();
  }, true);
}

function onPointerDown(event) {
  if (onZoomSheet(event) && state.tool === "pan") {
    event.preventDefault();
    state.zoomDrag = { id: event.pointerId, x: event.clientX, y: event.clientY };
    event.currentTarget.setPointerCapture(event.pointerId);
    return;
  }
  if (onZoomSheet(event)) event.preventDefault();
  if (!state.inkReady || locked() || !writingTool() || evidenceSheet(sheet())) return;
  inkStopped = false;
  if (state.tool === "draw") {
    if (event.pointerType === "pen") state.penSeen = true;
    if (restingFinger(event) || state.drawPointer != null) return;
  } else if (state.fingers.size > 1) return;
  if (onZoomSheet(event)) zoomSurface = event.currentTarget;
  readInkRect();
  const point = pointFromClient(event.clientX, event.clientY);
  if (!point || !homeworkInkAllowed(point.x, point.y)) return;
  if (state.tool === "draw") {
    state.drawPointer = event.pointerId;
    state.drawKind = event.pointerType;
  }
  const surface = drawTarget();
  surface.setPointerCapture(event.pointerId);
  stopSpray();
  if (state.tool === "draw" && state.brush === "aspersor") {
    sprayTimer = window.setInterval(() => {
      const current = state.draft;
      if (!current || current.points.length > 280) return;
      const last = current.points[current.points.length - 1];
      if (!last) return;
      current.points.push({ x: last.x, y: last.y });
      scheduleLive();
    }, 80);
  }
  state.draft = {
    d: "",
    width: strokeWidth(),
    color: state.inkColor,
    opacity: state.inkOpacity,
    brush: state.brush,
    points: [point],
    predicted: [],
  };
  scheduleLive();
}

function onPointerMove(event) {
  if (state.zoomDrag && event.pointerId === state.zoomDrag.id) {
    const body = zoomModal?.querySelector(".homework-task__zoom-body");
    if (body) {
      body.scrollLeft -= event.clientX - state.zoomDrag.x;
      body.scrollTop -= event.clientY - state.zoomDrag.y;
    }
    state.zoomDrag.x = event.clientX;
    state.zoomDrag.y = event.clientY;
    return;
  }
  if (onZoomSheet(event)) event.preventDefault();
  if (!writingTool()) {
    state.draft = null;
    clearLive();
    return;
  }
  if (state.tool === "draw" && (restingFinger(event) || event.pointerId !== state.drawPointer)) return;
  if (!state.draft) return;
  pendingMoves.push({ samples: coalescedClients(event), predicted: predictedClients(event) });
  scheduleLive();
}

function onPointerUp(event) {
  if (state.zoomDrag && event.pointerId === state.zoomDrag.id) {
    state.zoomDrag = null;
    return;
  }
  if (state.tool === "draw" && (restingFinger(event) || event.pointerId !== state.drawPointer)) return;
  state.drawPointer = null;
  state.drawKind = "";
  stopSpray();
  if (liveFrame) {
    window.cancelAnimationFrame(liveFrame);
    liveFrame = 0;
  }
  if (Number.isFinite(event.clientX)) pendingMoves.push({ samples: [{ clientX: event.clientX, clientY: event.clientY }], predicted: [] });
  flushMoves();
  zoomSurface = null;
  roomNoteDraft();
  const current = state.draft;
  state.draft = null;
  clearLive();
  if (!current || locked() || !writingTool()) return;
  if (state.tool === "erase") {
    const next = cloneLayers(state.layers);
    const radius = ERASER_RADIUS * ERASER_RADIUS;
    next[state.layerId] = next[state.layerId].filter(
      (path) => !path.points.some((point) => current.points.some((hit) => {
        const dx = point.x - hit.x;
        const dy = point.y - hit.y;
        return dx * dx + dy * dy <= radius;
      })),
    );
    remember(next);
    paintInk();
    const hits = simplifyPoints(current.points, 0.3).map((point) => [Math.round(point.x * 100) / 100, Math.round(point.y * 100) / 100]);
    if (hits.length) {
      roomSend({ op: "erase", pts: hits, radius: ERASER_RADIUS });
      armRoomAck("erase");
    }
    if (!roomReady) publishTouched(current.points);
    return;
  }
  const reduced = current.points.length > 2 ? simplifyPoints(current.points) : current.points.slice();
  if (!reduced.length) return;
  const runs = reduced.length >= 2
    ? clipStroke(reduced)
    : [[reduced[0], { x: reduced[0].x + 0.02, y: reduced[0].y }]];
  if (!runs.length) return;
  const added = runs.map((run) => ({
    d: pathFromPoints(run),
    width: current.width,
    color: current.color || state.inkColor,
    opacity: current.opacity ?? 1,
    brush: current.brush || state.brush,
    points: run,
    theme: sheetTheme(),
    strokeId: current.id || "",
  }));
  const next = cloneLayers(state.layers);
  next[state.layerId].push(...added);
  appendCommitted(added);
  remember(next);
  paintZoomInk();
  if (current.id) {
    roomSend({
      op: "end",
      id: current.id,
      color: current.color || state.inkColor,
      width: current.width || strokeWidth(),
      theme: sheetTheme(),
      pts: reduced.map((point) => [Math.round(point.x * 100) / 100, Math.round(point.y * 100) / 100]),
    });
    armRoomAck(current.id);
  }
  if (!roomReady) publishTouched(reduced);
}

function commitDraft() {
  if (!state.draft) {
    state.drawPointer = null;
    stopSpray();
    return;
  }
  if (state.drawPointer == null) state.drawPointer = -1;
  onPointerUp({ pointerId: state.drawPointer });
}

function showSheet(index, opts = {}) {
  if (state.zoomRegion && !opts.keepZoom) closeZoomModal();
  if (state.classReadOn && !opts.keepRead) closeClassRead();
  if (state.savedView) {
    state.sheetIndex = index;
    rememberSheet(planDay, section, index);
    paintBackground();
    paintInk();
    paintRail();
    applyScale();
    return;
  }
  if (index !== state.sheetIndex) commitDraft();
  state.inkReady = false;
  state.sheetIndex = index;
  rememberSheet(planDay, section, index);
  writePlace();
  const saved = (state.payload?.inks || []).find((item) => item.index === index);
  const serverSvg = saved?.svg || "";
  const localSvg = readLocalInk(planDay, section, index);
  const svg = readLocalInk(planDay, section, index) || serverSvg || localSvg;
  state.layers = svgHasInk(svg) ? layersFromInk(svg) : emptyHomeworkLayers();
  state.inkReady = true;
  state.undo = [];
  state.draft = null;
  paintBackground();
  paintInk();
  paintRail();
  applyScale();
  joinInkRoom();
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
  if (next) {
    timeAnchor = 0;
    void flushTime();
  }
  paintRail();
  paintTime();
}

function closeModal() {
  if (!modal) return;
  modal.hidden = true;
  state.modalWeek = 0;
  paintRail();
}

const PLACE_KEY = "hs-last-place";

function weekStorageKey() {
  return `hs-last-week:${studentKey}`;
}

function storedWeek() {
  const stored = Number(localStorage.getItem(weekStorageKey()));
  return stored >= 1 && stored <= WEEK_COUNT ? stored : 0;
}

function savedWeek() {
  const stored = storedWeek();
  if (stored) return stored;
  const fromDay = Math.ceil(planDay / 5);
  return fromDay >= 1 && fromDay <= WEEK_COUNT ? fromDay : 1;
}

function currentSchoolWeek() {
  const today = todayStamp();
  let matched = 1;
  const last = WEEK_COUNT * 5;
  for (let day = 1; day <= last; day += 1) {
    if (dayDate(day) <= today) matched = day;
    else break;
  }
  return Math.min(WEEK_COUNT, Math.max(1, Math.ceil(matched / 5)));
}

async function gradeForStudent() {
  if (nivel && LEVELS.some(([id]) => id === nivel)) return true;
  const res = await apiSend("/eoschool/curriculum/students");
  if (res.status < 200 || res.status >= 300) return false;
  const row = (res.data.students || []).find((item) => item.studentKey === studentKey);
  if (!row?.studentKey) return false;
  rememberStudent(row);
  nivel = slugForGrade(row.grade);
  return true;
}

async function openProgramWeek(week) {
  const number = week >= 1 && week <= WEEK_COUNT ? week : currentSchoolWeek();
  if (!(await gradeForStudent())) {
    await openStudents();
    return;
  }
  await showWeek(number);
}

function readPlace() {
  try {
    const raw = JSON.parse(localStorage.getItem(PLACE_KEY) || "null");
    const week = Number(raw?.week);
    const student = String(raw?.student || "");
    const grade = String(raw?.nivel || "");
    if (!student || !LEVELS.some(([id]) => id === grade)) return null;
    if (!(week >= 1 && week <= WEEK_COUNT)) return null;
    return { student, nivel: grade, week };
  } catch {
    return null;
  }
}

function rememberOpenedClass(day, sectionId) {
  const grade = nivel || LEVELS[0][0];
  const week = Math.ceil(day / 5);
  if (!studentKey || !sectionId || !(day > 0) || !(week >= 1 && week <= WEEK_COUNT)) return;
  const path = clasesPath(studentKey, [grade, String(week), String(day), sectionId]);
  const me = currentSession();
  if (me) me.lastClass = path;
  void apiSend("/auth/last-class", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ path }),
  }, { retries: 0, timeoutMs: 8000, report: false });
}

function rememberWeek(week) {
  const grade = nivel || LEVELS[0][0];
  if (!studentKey || !(week >= 1 && week <= WEEK_COUNT)) return;
  try {
    localStorage.setItem(weekStorageKey(), String(week));
    localStorage.setItem(PLACE_KEY, JSON.stringify({ student: studentKey, nivel: grade, week }));
  } catch {
    /* a full or private store still lets the week open this time */
  }
}

function resetSheet() {
  sheetCache.clear();
  sheetLoads.clear();
  state.days = [];
  state.scores = null;
  state.dayPlans.clear();
  state.payload = null;
  state.undo = [];
  state.layers = emptyHomeworkLayers();
  state.draft = null;
  section = "";
  planDay = 0;
  nivel = "";
  viewTicket += 1;
  paintBackground();
  paintInk();
}

async function openLastPlace() {
  if (!(await adoptStudentLevel())) {
    modalStep = "weeks";
    modal.hidden = false;
    modalTitle.textContent = "Semanas";
    setBack("", true);
    modalBody.className = "homework-task__weeks";
    modalBody.replaceChildren(el("p", { class: "homework-task__empty" }, "Todavía no tienes un nivel asignado."));
    paintRail();
    return;
  }
  if (!seesClassFilters()) {
    history.replaceState(null, "", clasesPath(studentKey, [nivel]));
    openWeeks();
    return;
  }
  const place = readPlace();
  if (!place) {
    await openStudents();
    return;
  }
  if (place.student !== studentKey) {
    studentKey = place.student;
    resetSheet();
  }
  nivel = place.nivel;
  history.replaceState(null, "", clasesPath(studentKey, [nivel]));
  await showWeek(place.week);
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

let holdPlace = false;

function writePlace() {
  if (holdPlace || !(planDay > 0) || !section || state.savedView) return;
  const grade = nivel || LEVELS[0][0];
  const url = clasesPath(studentKey, [grade, String(Math.ceil(planDay / 5)), String(planDay), section]);
  const params = new URLSearchParams();
  if (state.sheetIndex > 1) params.set("hoja", String(state.sheetIndex));
  if (state.classReadOn) {
    const item = classParagraphs()[state.classReadAt];
    params.set("clase", item?.id || String(state.classReadAt + 1));
  }
  if (state.immerseOn && state.zoomRegion) {
    params.set("actividad", state.zoomRegion.id || String(state.immerseAt + 1));
  }
  const q = params.toString();
  history.replaceState(null, "", q ? `${url}?${q}` : url);
}

function placeIndex(token, rows, idOf) {
  const key = String(token || "");
  if (!key) return -1;
  const byId = rows.findIndex((item) => idOf(item) === key);
  if (byId >= 0) return byId;
  const n = Number(key);
  if (Number.isInteger(n) && n >= 1 && n <= rows.length) return n - 1;
  return -1;
}

function restorePlace(params) {
  const query = params instanceof URLSearchParams ? params : new URLSearchParams(location.search);
  const act = placeIndex(query.get("actividad"), classQuestions(), (item) => item.id);
  const read = placeIndex(query.get("clase"), classParagraphs(), (item) => item.id);
  if (read >= 0 && act >= 0) {
    const items = classParagraphs();
    if (items.length && classRead) {
      state.classReadOn = true;
      state.classReadAt = read;
      classRead.hidden = false;
      paintClassRead();
    }
    if (classQuestions().length) showZoomQuestion(act, { keepRead: true });
    return;
  }
  if (act >= 0 && classQuestions().length) showZoomQuestion(act);
  else if (read >= 0) openClassRead(read);
  const text = classSlideText();
  if (text) preferWarm(`slide:${text}`);
}

const studentNames = new Map();
let namesAsked = false;
let planCrumb = "";

function rememberStudent(row) {
  if (row?.studentKey) studentNames.set(row.studentKey, row.displayName || row.studentKey);
}

function studentCrumbLabel() {
  return studentNames.get(studentKey) || studentKey || "Estudiante";
}

async function ensureStudentNames() {
  if (!studentKey || studentNames.has(studentKey) || namesAsked) return;
  namesAsked = true;
  const res = await apiSend("/eoschool/curriculum/students");
  if (res.status >= 200 && res.status < 300) {
    for (const row of res.data.students || []) rememberStudent(row);
  }
  if (modal && !modal.hidden) paintCrumbs();
}

function crumbItems() {
  const canPick = seesClassFilters();
  const student = { label: studentCrumbLabel(), go: canPick ? () => { void openStudents(); } : null };
  const level = { label: levelTitle(), go: canPick ? openLevels : null };
  const weeks = { label: "Semanas", go: openWeeks };
  const week = { label: `S${state.modalWeek}`, go: () => { void showWeek(state.modalWeek); } };
  if (modalStep === "students") return [{ label: "Estudiante", current: true }];
  if (modalStep === "levels") return [student, { label: "Nivel", current: true }];
  if (modalStep === "weeks") return [student, level, { label: "Semanas", current: true }];
  if (modalStep === "days") return [student, level, weeks, { label: `S${state.modalWeek}`, current: true }];
  if (modalStep === "plan") return [student, level, weeks, week, { label: planCrumb || "Plan", current: true }];
  return [{ label: "Clases", current: true }];
}

function paintCrumbs() {
  if (!modalTitle) return;
  modalTitle.replaceChildren();
  crumbItems().forEach((item, index) => {
    if (index > 0) modalTitle.append(el("span", { class: "homework-task__crumb-sep", "aria-hidden": "true" }, "/"));
    if (item.go && !item.current) {
      const button = el("button", { type: "button" }, item.label);
      button.addEventListener("click", item.go);
      modalTitle.append(button);
      return;
    }
    modalTitle.append(el("span", item.current ? { "aria-current": "page" } : {}, item.label));
  });
  void ensureStudentNames();
}

function setBack(label, hidden) {
  modalBack.hidden = hidden;
  if (!hidden) {
    modalBack.title = label;
    modalBack.setAttribute("aria-label", label);
  }
  paintCrumbs();
}

async function openStudents() {
  modalStep = "students";
  state.modalWeek = 0;
  modal.hidden = false;
  modalTitle.textContent = "Estudiante";
  if (modalDownload) modalDownload.hidden = true;
  setBack("", true);
  modalBody.className = "homework-task__levels";
  modalBody.replaceChildren(el("p", { class: "homework-task__empty" }, "Cargando"));
  paintRail();
  const res = await apiSend("/eoschool/curriculum/students");
  if (modalStep !== "students") return;
  if (res.status < 200 || res.status >= 300) {
    showErrorModal({ message: res.data?.message || "No se pudieron cargar los estudiantes.", requestId: res.requestId });
    modalBody.replaceChildren(el("p", { class: "homework-task__empty" }, "Sin estudiantes"));
    return;
  }
  const rows = res.data.students || [];
  if (!rows.length) {
    modalBody.replaceChildren(el("p", { class: "homework-task__empty" }, "Sin estudiantes"));
    return;
  }
  modalBody.replaceChildren(
    ...rows.map((student) => {
      const key = student.studentKey;
      rememberStudent(student);
      const button = el("button", {
        type: "button",
        "aria-pressed": String(key === studentKey),
      }, student.displayName || key);
      button.addEventListener("click", () => chooseStudent(key));
      return button;
    }),
  );
}

function chooseStudent(key) {
  if (key !== studentKey) {
    studentKey = key;
    resetSheet();
  }
  history.replaceState(null, "", clasesPath(studentKey));
  openLevels();
}

function pairHasInk(pair) {
  if (Array.isArray(pair.ink) && pair.ink.length > 0) return true;
  return memoryHasInk(pair.day, pair.section);
}

async function daySections(day) {
  const listed = dayRow(day)?.sections || [];
  if (listed.length) return listed;
  const result = await apiSend(`/eoschool/curriculum/homework?${new URLSearchParams({ studentKey, planDay: String(day) })}`, { cache: "no-store" });
  const sections = result.status >= 200 && result.status < 300 && Array.isArray(result.data?.sections) ? result.data.sections : [];
  if (!sections.length) return [];
  const row = (state.days || []).find((item) => Number(item.planDay) === Number(day));
  if (row) row.sections = sections;
  else state.days.push({ planDay: Number(day), sections });
  return sections;
}

async function downloadBase(days) {
  await loadCatalog().catch(() => {});
  const pairs = [];
  for (const day of days) {
    const sections = await daySections(day);
    for (const item of sections) {
      if (item?.id) pairs.push({ day, section: item.id, ink: item.ink });
    }
  }
  if (!pairs.length) {
    showErrorModal({ message: "Este día no tiene hojas.", local: true });
    return;
  }
  for (const pair of pairs) {
    if (pairHasInk(pair)) continue;
    const result = await fetchHomework(pair.day, pair.section, { fresh: true });
    if (result.status < 200 || result.status >= 300 || !Array.isArray(result.data?.sheets)) continue;
    applyBasePdf(pair.day, pair.section, result.data);
  }
  if (state.modalWeek) {
    const first = (state.modalWeek - 1) * 5 + 1;
    paintWeek([0, 1, 2, 3, 4].map((index) => first + index));
  }
}

function applyBasePdf(day, sectionId, server) {
  const sheets = (server.sheets || []).map((item) => ({
    index: item.index,
    backgroundSvg: item.backgroundSvg || "",
    kind: item.kind || "",
    regions: Array.isArray(item.regions) ? item.regions : [],
    units: item.units,
  }));
  if (!sheets.length) return;
  const key = homeworkSheetKey(studentKey, day, sectionId);
  const local = payloadMemory.get(key);
  if (local) rememberPayload(day, sectionId, { ...local, sheets });
  sheetCache.delete(sheetKey(day, sectionId));
  if (day === planDay && sectionId === section && state.payload) {
    state.payload = { ...state.payload, sheets };
    paintBackground();
    paintZoomHits();
  }
}

async function downloadWeek(week) {
  const number = Number(week);
  if (!(number >= 1)) return;
  const first = (number - 1) * 5 + 1;
  await downloadBase([0, 1, 2, 3, 4].map((index) => first + index));
}

async function downloadLevel() {
  if ((nivel || CURRICULUM_LEVEL) !== CURRICULUM_LEVEL) {
    showErrorModal({ message: "Este nivel todavía no tiene clases.", local: true });
    return;
  }
  await loadCatalog().catch(() => {});
  const days = (state.days || []).map((item) => Number(item.planDay)).filter((day) => day >= 1);
  await downloadBase(days);
}

function openLevels() {
  modalStep = "levels";
  state.modalWeek = 0;
  modal.hidden = false;
  modalTitle.textContent = "Nivel";
  if (modalDownload) modalDownload.hidden = true;
  setBack("Estudiante", false);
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
  if (modalDownload) modalDownload.hidden = true;
  setBack("Nivel", !seesClassFilters());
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

async function loadDayPlans(days) {
  await Promise.all(days.map(async (day) => {
    if (state.dayPlans.has(day)) return;
    try {
      const res = await fetch(`/eoschool/requirements/curriculum/day-sheets/d${day}.mppe-day.json`);
      if (!res.ok) return;
      const doc = await res.json();
      if (Array.isArray(doc?.sections)) {
        state.dayPlans.set(day, { ...doc, sections: doc.sections.filter((item) => item?.id) });
      }
    } catch {
      /* Las hojas del catálogo siguen disponibles. Al volver a la semana se reintenta. */
    }
  }));
}

function showDayPlan(day, doc) {
  modalStep = "plan";
  planCrumb = doc.title || `Día ${day}`;
  setBack("Volver a la semana", false);
  modalBody.className = "item-list";
  modalBody.replaceChildren();
  if (doc.weekProject) modalBody.append(el("strong", {}, `Proyecto de la semana: ${doc.weekProject}`));
  if (doc.phase) modalBody.append(el("span", {}, `Fase: ${doc.phase}`));
  for (const item of doc.sections) {
    const card = el("article", { class: "product-dash__card" });
    const time = item.minutesEstimate ? ` · ${item.minutesEstimate} min` : "";
    card.append(el("h3", { class: "product-dash__card-title" }, `${item.label || item.id}${time}`));
    for (const [label, text] of [
      ["Tema", item.topicShort], ["Objetivo", item.objective],
      ["Aprendizaje", item.learning], ["Al terminar", item.canDo],
    ]) {
      if (text) card.append(el("span", {}, `${label}: ${text}`));
    }
    for (const [label, entries] of [["Actividades", item.activities], ["Referencias", item.references]]) {
      if (!entries?.length) continue;
      card.append(el("strong", {}, label));
      entries.forEach((text, index) => card.append(el("span", {}, `${index + 1}. ${text}`)));
    }
    modalBody.append(card);
  }
  const back = el("button", { class: "btn", type: "button" }, "Volver a la semana");
  back.addEventListener("click", () => showWeek(state.modalWeek));
  modalBody.append(back);
  modalBack.focus();
  modalBody.parentElement.scrollTo(0, 0);
  paintRail();
}

function forgetScores() {
  state.scores = null;
  state.records = null;
  state.attempts = null;
}

async function paintSavedScores() {
  if (planDay <= 0 || !section) return;
  try {
    await loadScores();
  } catch {
    /* the sheet still opens if the progress read fails */
  }
  seedRegionScores();
  paintZoomHits();
}

async function paintClassTreat() {
  if (planDay <= 0 || !section) return;
  await paintSavedScores();
  if (!classTreat) return;
  const key = `d${planDay}:${section}`;
  const earned = (state.sectionsDone || []).includes(key) || rememberedTreats(studentKey).includes(key);
  if (!earned) {
    classTreat.hidden = true;
    classTreat.textContent = "";
    return;
  }
  const treat = await getCurriculumTreat(`d${planDay}`, section);
  classTreat.textContent = treatText(treat);
  classTreat.hidden = false;
  rememberTreats(studentKey, [key]);
}

async function loadScores() {
  if (state.scores && state.records && state.sectionsDone) return;
  const { status, data } = await apiSend(`/eoschool/curriculum/progress?${new URLSearchParams({ studentKey })}`, { cache: "no-store" });
  const ok = status >= 200 && status < 300;
  state.scores = ok ? data.activityScores || {} : {};
  state.records = ok ? data.activityRecords || {} : {};
  state.attempts = ok ? data.homeworkAttempts || {} : {};
  state.sectionsDone = ok ? data.sectionsDone || [] : state.sectionsDone || [];
}

async function showWeek(week) {
  modalStep = "days";
  planCrumb = "";
  rememberWeek(week);
  state.modalWeek = week;
  modal.hidden = false;
  const grade = nivel || CURRICULUM_LEVEL;
  if (studentKey) history.replaceState(null, "", clasesPath(studentKey, [grade, String(week)]));
  setBack("Semanas", false);
  modalBody.className = "homework-task__days";
  if ((nivel || CURRICULUM_LEVEL) !== CURRICULUM_LEVEL) {
    modalBody.replaceChildren(el("p", { class: "homework-task__empty" }, "Este nivel todavía no tiene materias."));
    paintRail();
    return;
  }
  const first = (week - 1) * 5 + 1;
  const days = [0, 1, 2, 3, 4].map((index) => first + index);
  modalBody.replaceChildren(el("p", { class: "homework-task__empty" }, "Cargando…"));
  await Promise.all([
    loadDayPlans(days),
    loadScores().catch(() => {}),
    loadCatalog().catch(() => {}),
  ]);
  if (state.modalWeek !== week) return;
  paintWeek(days);
  paintRail();
}

function paintWeek(days) {
  if (modalStep !== "days") return;
  const cards = days.map((day) => dayCard(day));
  if (days[0] < 51) {
    modalBody.replaceChildren(...cards);
    return;
  }
  const row = el("div", { class: "homework-task__days" });
  row.style.gridTemplateColumns = "repeat(5, minmax(14rem, 1fr))";
  row.append(...cards);
  modalBody.className = "item-list";
  modalBody.replaceChildren(row);
}

function archiveStampLabel(stamp) {
  const match = /^(\d{4})(\d{2})(\d{2})t(\d{2})(\d{2})(\d{2})z$/.exec(stamp);
  if (!match) return stamp;
  const date = new Date(Date.UTC(+match[1], +match[2] - 1, +match[3], +match[4], +match[5], +match[6]));
  return date.toLocaleString("es", { dateStyle: "medium", timeStyle: "short" });
}

function downloadBlob(blob, name) {
  const url = URL.createObjectURL(blob);
  const link = el("a", { href: url, download: name });
  document.body.append(link);
  link.click();
  link.remove();
  URL.revokeObjectURL(url);
}

async function pullArchive(day, stamp, kind) {
  const params = new URLSearchParams({ studentKey, planDay: String(day), at: stamp, kind });
  const result = await apiBinary(`/eoschool/curriculum/archive?${params}`);
  if (!result.blob) {
    showErrorModal({
      message: result.data?.message || "No se pudo bajar el archivo.",
      requestId: result.requestId,
    });
    return;
  }
  downloadBlob(result.blob, result.filename || `dia-${day}.${kind}`);
}

async function fillDayArchive(day, box) {
  box.replaceChildren(el("p", { class: "hint" }, "Cargando…"));
  const params = new URLSearchParams({ studentKey, planDay: String(day) });
  const { status, data, requestId } = await apiSend(`/eoschool/curriculum/archive?${params}`, { cache: "no-store" });
  if (status < 200 || status >= 300) {
    box.replaceChildren(el("p", { class: "hint" }, "No se pudo cargar el archivo."));
    showErrorModal({ message: data?.message || "No se pudo cargar el archivo.", requestId });
    return;
  }
  const copies = Array.isArray(data.copies) ? data.copies : [];
  if (!copies.length) {
    box.replaceChildren(el("p", { class: "hint" }, "Todavía no hay copias de este día."));
    return;
  }
  box.replaceChildren();
  for (const copy of copies) {
    const stamp = String(copy?.at || "");
    if (!stamp) continue;
    const row = el("div", { class: "homework-task__archive-row" });
    const pdf = el("button", { type: "button", class: "btn" }, archiveStampLabel(stamp));
    pdf.addEventListener("click", () => { void pullArchive(day, stamp, "pdf"); });
    const zip = el("button", {
      type: "button",
      class: "homework-task__day-download",
      title: "Bajar las piezas",
      "aria-label": `Bajar las piezas del ${archiveStampLabel(stamp)}`,
    });
    zip.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "folder_zip"));
    zip.addEventListener("click", () => { void pullArchive(day, stamp, "zip"); });
    row.append(pdf, zip);
    box.append(row);
  }
}

async function toggleDayArchive(day, box) {
  if (!box.hidden) {
    box.hidden = true;
    return;
  }
  box.hidden = false;
  await fillDayArchive(day, box);
}

let archiveWatch = null;

function openArchiveProgress(title) {
  closeArchiveProgress();
  const host = el("div", {
    class: "homework-review-progress",
    role: "dialog",
    "aria-modal": "true",
    "aria-labelledby": "homework-archive-progress-title",
  });
  const box = el("div", { class: "homework-task__dialog" });
  const step = el("p", { class: "homework-review-progress__step" }, "Preparando el día");
  const waitLine = el("p", { class: "homework-review-progress__wait" }, "En este paso desde hace 0 s");
  const track = el("div", { class: "homework-review-progress__track" });
  const fill = el("div", { class: "homework-review-progress__fill" });
  track.append(fill);
  const count = el("p", { class: "homework-review-progress__count" }, "");
  const cancel = el("button", { type: "button", class: "button" }, "Cancelar");
  box.append(
    el("p", { class: "homework-task__dialog-title", id: "homework-archive-progress-title" }, title),
    step,
    waitLine,
    track,
    count,
    cancel,
  );
  host.append(box);
  document.body.append(host);
  holdOverlayClick(host);
  archiveWatch = { host, step, waitLine, fill, count, cancelled: false, failed: false, stepText: "Preparando el día", stepAt: Date.now(), id: "" };
  cancel.addEventListener("click", () => {
    if (archiveWatch?.failed) {
      closeArchiveProgress();
      return;
    }
    void cancelArchiveWatch();
  });
  archiveWatch.timer = window.setInterval(paintArchiveWait, 1000);
}

function paintArchiveProgress(done, total, step) {
  const watch = archiveWatch;
  if (!watch || watch.cancelled || watch.failed) return;
  const text = String(step || "").trim() || "Preparando el día";
  if (text !== watch.stepText) {
    watch.stepText = text;
    watch.stepAt = Date.now();
    watch.step.textContent = text;
  }
  const ratio = total > 0 ? Math.max(0, Math.min(1, done / total)) : 0;
  watch.fill.style.transform = `scaleX(${ratio})`;
  watch.count.textContent = total > 0 ? `${done} de ${total}` : "";
  paintArchiveWait();
}

function paintArchiveWait() {
  const watch = archiveWatch;
  if (!watch) return;
  const seconds = Math.max(0, Math.round((Date.now() - watch.stepAt) / 1000));
  watch.waitLine.textContent = `En este paso desde hace ${seconds} s`;
}

function closeArchiveProgress() {
  const watch = archiveWatch;
  if (!watch) return;
  window.clearInterval(watch.timer);
  watch.host.remove();
  archiveWatch = null;
}

function failArchiveProgress(message) {
  const watch = archiveWatch;
  if (!watch) return;
  watch.failed = true;
  watch.step.textContent = message;
  const button = watch.host.querySelector("button");
  if (button) button.textContent = "Cerrar";
}

async function cancelArchiveWatch() {
  const watch = archiveWatch;
  if (!watch || watch.cancelled) return;
  watch.cancelled = true;
  const id = watch.id;
  closeArchiveProgress();
  if (!id) return;
  await apiSend("/eoschool/curriculum/archive/cancel", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ id }),
  }, { timeoutMs: 15000 });
}

async function watchArchive(id) {
  const deadline = Date.now() + (4 * 60 * 1000);
  while (Date.now() < deadline) {
    if (!archiveWatch || archiveWatch.cancelled) return { cancelled: true };
    await wait(400);
    if (!archiveWatch || archiveWatch.cancelled) return { cancelled: true };
    const st = await apiSend(
      `/eoschool/curriculum/archive?id=${encodeURIComponent(id)}`,
      { method: "GET" },
      { timeoutMs: 20000 },
    );
    if (!archiveWatch || archiveWatch.cancelled) return { cancelled: true };
    if (st.status === 0 || st.status === 502 || st.status === 503 || st.status === 504) continue;
    if (st.status < 200 || st.status >= 300) {
      return { error: st.data?.message || "No se pudo guardar el archivo.", requestId: st.requestId };
    }
    paintArchiveProgress(Number(st.data.done) || 0, Number(st.data.total) || 0, st.data.step);
    if (st.data.status === "cancelled") return { cancelled: true };
    if (st.data.status === "error") {
      return { error: st.data.message || "No se pudo guardar el archivo.", requestId: st.requestId };
    }
    if (st.data.status === "done") return { stamp: st.data.stamp };
  }
  return { error: "El archivo está tardando. Inténtalo otra vez." };
}

async function saveDayArchive(day, button) {
  if (!window.confirm(`¿Guardar una copia del día ${day} con las respuestas y los puntajes? Queda en el archivo y se baja el PDF.`)) return;
  button.disabled = true;
  const previous = button.title;
  button.title = "Guardando…";
  openArchiveProgress(`Archivo del día ${day}`);
  try {
    const start = await apiSend("/eoschool/curriculum/archive", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ studentKey, planDay: day }),
    }, { timeoutMs: 20000 });
    if (!archiveWatch || archiveWatch.cancelled) {
      if (start.data?.id) {
        await apiSend("/eoschool/curriculum/archive/cancel", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ id: start.data.id }),
        }, { timeoutMs: 15000 });
      }
      return;
    }
    if (start.status < 200 || start.status >= 300 || !start.data?.id) {
      failArchiveProgress(start.data?.message || "No se pudo guardar el archivo.");
      return;
    }
    archiveWatch.id = start.data.id;
    const watched = await watchArchive(start.data.id);
    if (!archiveWatch || watched.cancelled || archiveWatch.cancelled) return;
    if (watched.error) {
      failArchiveProgress(watched.error);
      return;
    }
    paintArchiveProgress(1, 1, "Bajando el PDF");
    const params = new URLSearchParams({ studentKey, planDay: String(day), at: watched.stamp, kind: "pdf" });
    const result = await apiBinary(`/eoschool/curriculum/archive?${params}`, {}, { timeoutMs: 60000 });
    if (!archiveWatch || archiveWatch.cancelled) return;
    if (!result.blob) {
      failArchiveProgress("La copia quedó guardada. No se pudo bajar el PDF.");
      return;
    }
    downloadBlob(result.blob, result.filename || `dia-${day}.pdf`);
    closeArchiveProgress();
    const box = button.closest("article")?.querySelector(".homework-task__archive");
    if (box && !box.hidden) await fillDayArchive(day, box);
  } finally {
    button.disabled = false;
    button.title = previous;
  }
}

function dayCard(day) {
  const past = dayPassed(day);
  const card = el("article", {
    class: `product-dash__card eoschool-curriculum__day-card${past ? " eoschool-curriculum__day-card--past" : ""}`,
    "data-plan-day": String(day),
  });
  const body = el("div", { class: "eoschool-curriculum__day-body" });
  const head = el("div", { class: "homework-task__day-head" });
  const bubble = el("button", {
    type: "button",
    class: "homework-task__day-num",
    title: `Día ${day}`,
    "aria-label": `Día ${day}`,
  }, String(day));
  const downloadDay = el("button", {
    type: "button",
    class: "homework-task__day-download",
    title: "Archivar el día",
    "aria-label": `Archivar el día ${day}`,
  });
  downloadDay.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "cloud_download"));
  downloadDay.addEventListener("click", () => { void saveDayArchive(day, downloadDay); });
  const viewArchive = el("button", {
    type: "button",
    class: "homework-task__day-download",
    title: "Ver el archivo",
    "aria-label": `Ver el archivo del día ${day}`,
  });
  viewArchive.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "folder_open"));
  const archiveList = el("div", { class: "homework-task__archive", hidden: "" });
  viewArchive.addEventListener("click", () => { void toggleDayArchive(day, archiveList); });
  const sections = dayRow(day)?.sections || [];
  const known = new Map(sections.map((item) => [item.id, item]));
  head.append(el("p", { class: "homework-task__day-date" }, dayDate(day)));
  if (day <= 55 || known.size) head.append(downloadDay, viewArchive);
  head.append(bubble);
  body.append(head);
  if (day <= 55 || known.size) body.append(archiveList);
  const doc = state.dayPlans.get(day);
  const topics = new Map((doc?.sections || []).map((item) => [item.id, item]));
  if (day >= 51) {
    if (!doc) body.append(el("p", { class: "hint" }, "No se pudo cargar el plan."));
    if (doc?.dayKind === "holiday") body.append(el("strong", {}, doc.title));
    if (doc?.phase) body.append(el("strong", { class: "product-dash__card-title" }, `Fase: ${doc.phase}`));
    if (topics.size) {
      const plan = el("button", { type: "button", class: "btn", "aria-label": `Ver plan del día ${day}` }, "Ver plan");
      plan.addEventListener("click", () => showDayPlan(day, doc));
      body.append(plan);
    }
  }
  // Desde la semana 11 solo el catálogo de hojas habilita abrir materias y ver notas.
  const rows = SUBJECTS.filter(([id]) => known.has(id) || (day < 51 && topics.get(id)?.learning));
  if (day < 51 && !rows.length) body.append(el("p", { class: "homework-task__empty" }, "Sin hoja"));
  for (const [id, label] of rows) {
    const scoreKey = `d${day}:${id}`;
    const fromAttempt = gradedAttempt(state.attempts?.[scoreKey])?.score;
    const score = Number.isInteger(fromAttempt) ? fromAttempt : state.scores?.[scoreKey];
    const row = el("button", {
      type: "button",
      class: "eoschool-curriculum__subject",
      "data-curriculum-section": id,
    }, label);
    const scoreEl = el("span", {
      class: "eoschool-curriculum__subject-score",
      role: "button",
      tabindex: "0",
      title: `Ver el puntaje de ${label}`,
      "aria-label": typeof score === "number" ? `Puntaje de ${label}: ${score}` : `Puntaje de ${label}`,
      "data-curriculum-subject-score": "",
    }, typeof score === "number" ? String(score) : "");
    const open = (event) => {
      event.stopPropagation();
      event.preventDefault();
      openGrade(label, score, state.records?.[scoreKey], state.attempts?.[scoreKey]);
    };
    scoreEl.addEventListener("click", open);
    scoreEl.addEventListener("keydown", (event) => {
      if (event.key !== "Enter" && event.key !== " ") return;
      open(event);
    });
    row.append(scoreEl);
    row.addEventListener("click", (event) => {
      if (event.target.closest("[data-curriculum-subject-score]")) return;
      openSheet(day, id);
    });
    const group = el("div", { class: "homework-task__subject-row" });
    group.append(row);
    const topic = topics.get(id)?.topicShort;
    if (day >= 51 && topic) group.append(el("p", { class: "hint" }, topic));
    body.append(group);
  }
  if (day >= 51) {
    for (const [id, item] of topics) {
      if (known.has(id)) continue;
      body.append(el("p", { class: "hint" }, `${item.label || id}: ${item.topicShort || item.learning}`));
    }
  }
  const openable = rows.find(([id]) => known.has(id));
  bubble.addEventListener("click", () => {
    if (openable) openSheet(day, openable[0]);
  });
  bubble.disabled = !openable;
  card.append(body);
  return card;
}

function openSheet(day, sectionId, sheetIndex) {
  closeModal();
  commitDraft();
  if (!nivel) nivel = LEVELS[0][0];
  const index = Number(sheetIndex) > 0 ? Number(sheetIndex) : (storedSheetIndex(day, sectionId) || 1);
  const same = day === planDay && sectionId === section && state.payload;
  planDay = day;
  history.replaceState(null, "", sheetUrl(day, sectionId, index));
  if (same) {
    showSheet(index);
    return;
  }
  void showSection(sectionId, index);
}

async function loadCatalog() {
  if (state.days.length) return;
  const catalog = await apiSend(`/eoschool/curriculum/homework?${new URLSearchParams({ studentKey })}`, { cache: "no-store" });
  if (catalog.status >= 200 && catalog.status < 300) state.days = catalog.data.days || [];
}

function sheetKey(day, sectionId) {
  return `${day}/${sectionId}`;
}

async function fetchHomework(day, sectionId, opts = {}) {
  const key = sheetKey(day, sectionId);
  if (!opts.fresh && sheetCache.has(key)) return { status: 200, data: sheetCache.get(key), requestId: "" };
  if (!opts.fresh && sheetLoads.has(key)) return sheetLoads.get(key);
  const job = (async () => {
    try {
      const q = new URLSearchParams({ studentKey, planDay: String(day), section: sectionId });
      const result = await apiSend(`/eoschool/curriculum/homework?${q}`, { cache: "no-store" });
      if (result.status >= 200 && result.status < 300 && sheetLoads.get(key) === job && !sheetCache.has(key)) {
        sheetCache.set(key, result.data);
      }
      return result;
    } finally {
      if (sheetLoads.get(key) === job) sheetLoads.delete(key);
    }
  })();
  sheetLoads.set(key, job);
  return job;
}

function prefetchDay(day, except) {
  const ids = (dayRow(day)?.sections || []).map((item) => item.id).filter((id) => id && id !== except);
  for (const id of ids) void fetchHomework(day, id).catch(() => {});
}

function applySheet(sectionId, data, sheetIndex, opts = {}) {
  section = sectionId;
  state.payload = data;
  adoptTime(planDay, sectionId, data.elapsedSeconds, Boolean(data.readOnly));
  const first = data.sheets?.[0]?.index ?? 1;
  const pick = (data.sheets || []).some((item) => item.index === sheetIndex) ? sheetIndex : first;
  showSheet(pick);
  void flushOutbox();
  void paintSavedScores().finally(() => {
    paintSheetRail();
    paintZoomChrome();
  });
  if (!opts.keepPlace) openClassRead(0);
  warmClassAudio();
}

const inkCopyLog = [];

function noteInkCopy(line) {
  const text = String(line || "").trim();
  if (!text) return;
  inkCopyLog.push(text);
  if (inkCopyLog.length > 40) inkCopyLog.shift();
}

function sheetAreas(page) {
  const areas = [];
  const regions = Array.isArray(page?.regions) ? page.regions : [];
  regions.forEach((region, index) => {
    const id = String(region?.id || `p${index + 1}`);
    const x = Number(region?.x);
    const y = Number(region?.y);
    const w = Number(region?.w);
    const h = Number(region?.h);
    if (![x, y, w, h].every(Number.isFinite) || w <= 0 || h <= 0) return;
    const promptH = Number(region?.promptH);
    const questionH = Number.isFinite(promptH) && promptH > 0 ? promptH : h;
    const inkW = Number(region?.inkW);
    const inkH = Number(region?.inkH);
    const hasInkBox = Number.isFinite(inkW) && inkW > 0 && Number.isFinite(inkH) && inkH > 0;
    const answer = hasInkBox
      ? { x: Number(region.inkX), y: Number(region.inkY), w: inkW, h: inkH }
      : { x, y, w, h };
    const sameBox = answer.x === x && answer.y === y && answer.w === w && answer.h === questionH;
    if (!sameBox) {
      areas.push({ id: `${id}:pregunta`, region: id, kind: "pregunta", label: `Pregunta ${index + 1}`, x, y, w, h: questionH });
    }
    if (region?.dictate && Array.isArray(region.lines) && region.lines.length) {
      region.lines.forEach((line) => {
        const lx = Number(line?.x);
        const ly = Number(line?.y);
        const lw = Number(line?.w);
        const lh = Number(line?.h);
        if (![lx, ly, lw, lh].every(Number.isFinite) || lw <= 0 || lh <= 0) return;
        areas.push({
          id: `${id}:r${line.i}`,
          region: id,
          kind: "respuesta",
          label: `Respuesta ${index + 1}.${line.i}`,
          x: lx,
          y: ly,
          w: lw,
          h: lh,
        });
      });
      return;
    }
    areas.push({
      id: `${id}:respuesta`,
      region: id,
      kind: "respuesta",
      label: `Respuesta ${index + 1}`,
      ...answer,
    });
  });
  areas.push({
    id: "fuera",
    region: "",
    kind: "fuera",
    label: "Fuera de las preguntas",
    x: 0,
    y: 0,
    w: HOMEWORK_PAGE_W,
    h: HOMEWORK_PAGE_H,
  });
  return areas;
}

function pathKey(path) {
  if (path?.strokeId) return `id:${path.strokeId}`;
  return `d:${String(path?.d || "")}`;
}

function areaPaths(svg, areas) {
  const paths = layersFromInk(String(svg || "")).original || [];
  const buckets = new Map(areas.map((area) => [area.id, []]));
  for (const path of paths) {
    let hit = "";
    for (const area of areas) {
      if (area.kind !== "respuesta") continue;
      if (pathHitsBox(path, area)) {
        hit = area.id;
        break;
      }
    }
    if (!hit) {
      for (const area of areas) {
        if (area.kind !== "pregunta") continue;
        if (pathHitsBox(path, area)) {
          hit = area.id;
          break;
        }
      }
    }
    if (!hit) hit = "fuera";
    buckets.get(hit)?.push(path);
  }
  return buckets;
}

function samePathSet(left, right) {
  if (left.length !== right.length) return false;
  const keys = new Set(left.map(pathKey));
  return right.every((path) => keys.has(pathKey(path)));
}

function sheetBackground(page) {
  if (Array.isArray(page?.units) && page.units.length) return composeUnits(page.units);
  return page?.backgroundSvg || "";
}

function inkFromBuckets(areas, chosen) {
  const paths = [];
  const seen = new Set();
  for (const area of areas) {
    for (const path of chosen.get(area.id) || []) {
      const key = pathKey(path);
      if (seen.has(key)) continue;
      seen.add(key);
      paths.push(path);
    }
  }
  const layers = emptyHomeworkLayers();
  layers.original = paths;
  return inkSvgFromLayers(layers);
}

async function askInkRace(race, at, total) {
  const host = el("div", { class: "homework-task__modal" });
  const dialog = el("div", {
    class: "homework-task__dialog homework-task__dialog--ink-race",
    role: "dialog",
    "aria-modal": "true",
    "aria-labelledby": "homework-ink-race-title",
  });
  const title = el("p", { class: "homework-task__dialog-title", id: "homework-ink-race-title" }, `${race.label} · ${at} de ${total}`);
  dialog.append(title);
  const pair = el("div", { class: "homework-task__ink-race" });
  const crop = { x: race.x, y: race.y, w: race.w, h: race.h };
  for (const side of [
    { name: "Este aparato", svg: race.localSvg },
    { name: "Servidor", svg: race.serverSvg },
  ]) {
    const figure = el("figure");
    figure.append(el("figcaption", {}, side.name));
    try {
      const blob = await rasterSvg(composedSheetSvg(race.background, side.svg), crop, { max: 800, type: "image/jpeg", quality: 0.7 });
      const img = document.createElement("img");
      img.alt = side.name;
      img.src = URL.createObjectURL(blob);
      figure.append(img);
    } catch {
      figure.append(el("p", {}, "No se pudo mostrar esta copia."));
    }
    pair.append(figure);
  }
  dialog.append(pair);
  const log = el("p", { class: "homework-task__ink-log" }, inkCopyLog.slice(-8).join(" · "));
  dialog.append(log);
  const actions = el("div", { class: "homework-task__ink-race-actions" });
  const choice = await new Promise((resolve) => {
    for (const [label, value] of [["Este aparato", "local"], ["Servidor", "server"]]) {
      const button = el("button", { class: "btn", type: "button" }, label);
      button.addEventListener("click", () => resolve(value));
      actions.append(button);
    }
    dialog.append(actions);
    host.append(dialog);
    document.body.append(host);
    holdOverlayClick(host);
    dialog.tabIndex = -1;
    dialog.focus();
  });
  for (const img of dialog.querySelectorAll("img")) URL.revokeObjectURL(img.src);
  host.remove();
  noteInkCopy(`elige ${race.label} ${choice === "server" ? "servidor" : "aparato"}`);
  return choice;
}

async function reconcileSheetInk(day, sectionId, page, localSvg, serverSvg) {
  const areas = sheetAreas(page);
  const localBuckets = areaPaths(localSvg, areas);
  const serverBuckets = areaPaths(serverSvg, areas);
  const chosen = new Map();
  const races = [];
  for (const area of areas) {
    const localPaths = localBuckets.get(area.id) || [];
    const serverPaths = serverBuckets.get(area.id) || [];
    noteInkCopy(`hoja ${page.index} ${area.label} aparato ${localPaths.length} servidor ${serverPaths.length}`);
    if (!localPaths.length && !serverPaths.length) {
      chosen.set(area.id, []);
      continue;
    }
    if (localPaths.length && !serverPaths.length) {
      chosen.set(area.id, localPaths);
      continue;
    }
    if (!localPaths.length && serverPaths.length) {
      chosen.set(area.id, serverPaths);
      continue;
    }
    if (samePathSet(localPaths, serverPaths)) {
      chosen.set(area.id, localPaths);
      continue;
    }
    races.push({
      ...area,
      localPaths,
      serverPaths,
      localSvg,
      serverSvg,
      background: sheetBackground(page),
    });
  }
  for (let i = 0; i < races.length; i += 1) {
    const race = races[i];
    const side = await askInkRace(race, i + 1, races.length);
    chosen.set(race.id, side === "server" ? race.serverPaths : race.localPaths);
  }
  const svg = inkFromBuckets(areas, chosen);
  if (!svgHasInk(svg) && (svgHasInk(localSvg) || svgHasInk(serverSvg))) {
    return svgHasInk(localSvg) ? localSvg : serverSvg;
  }
  if (svg !== serverSvg && svgHasInk(svg)) {
    try {
      const row = await saveInk(studentKey, day, sectionId, page.index, svg, false);
      if (row?.body) keepaliveBodies.set(homeworkInkKey(studentKey, day, sectionId, page.index), row.body);
      dirtySet.add(homeworkInkKey(studentKey, day, sectionId, page.index));
    } catch {
      /* the composed sheet still stays on this device */
    }
  } else if (svgHasInk(svg)) {
    try {
      await writeInk(studentKey, day, sectionId, page.index, svg);
    } catch {
      /* memory still holds the sheet */
    }
  }
  inkMemory.set(homeworkInkKey(studentKey, day, sectionId, page.index), svg);
  return svg;
}

async function resolveHomework(day, sectionId) {
  await prepareLocal(day, sectionId);
  let result;
  try {
    result = await fetchHomework(day, sectionId, { fresh: true });
  } catch {
    result = { status: 0, data: {} };
  }
  const localKey = homeworkSheetKey(studentKey, day, sectionId);
  const local = payloadMemory.get(localKey) || null;
  const serverOk = result.status >= 200 && result.status < 300 && Array.isArray(result.data?.sheets) && result.data.sheets.length;
  if (!serverOk) return local;
  const shown = local ? withServerSheets(local, result.data) : { ...result.data };
  shown.inks = [];
  const indexes = new Set();
  for (const page of result.data.sheets || []) indexes.add(page.index);
  for (const item of result.data.inks || []) indexes.add(item.index);
  for (const item of local?.inks || []) indexes.add(item.index);
  for (const index of indexes) {
    if (!Number.isFinite(index) || index < 1) continue;
    const page = (result.data.sheets || []).find((item) => item.index === index) || { index, regions: [] };
    const localSvg = readLocalInk(day, sectionId, index) || (local?.inks || []).find((item) => item.index === index)?.svg || "";
    const serverSvg = (result.data.inks || []).find((item) => item.index === index)?.svg || "";
    noteInkCopy(`abrir hoja ${index} aparato ${inkPathCount(localSvg)} servidor ${inkPathCount(serverSvg)}`);
    const svg = await reconcileSheetInk(day, sectionId, page, localSvg, serverSvg);
    if (svgHasInk(svg)) shown.inks.push({ index, svg });
    applyInk(shown, index, svg);
  }
  rememberPayload(day, sectionId, shown);
  sheetCache.set(sheetKey(day, sectionId), shown);
  void flushOutbox();
  return shown;
}

function withServerSheets(local, server) {
  const sheets = (server.sheets || []).map((item) => ({
    index: item.index,
    backgroundSvg: item.backgroundSvg || "",
    kind: item.kind || "",
    regions: Array.isArray(item.regions) ? item.regions : [],
    units: Array.isArray(item.units) ? item.units : [],
  }));
  return {
    ...local,
    sheets: sheets.length ? sheets : local.sheets,
    photos: Array.isArray(server.photos) ? server.photos : (local.photos || []),
  };
}

function setSheetLoading(on) {
  if (!sheetLoader) return;
  sheetLoader.hidden = !on;
  if (on && fit) delete fit.dataset.scaled;
}

function sheetImagesReady() {
  const nodes = bg ? [...bg.querySelectorAll("image")] : [];
  return Promise.all(nodes.map((node) => {
    const href = node.getAttribute("href") || node.getAttributeNS("http://www.w3.org/1999/xlink", "href") || "";
    if (!href) return Promise.resolve();
    return new Promise((resolve) => {
      const img = new Image();
      img.onload = () => resolve();
      img.onerror = () => resolve();
      img.src = href;
    });
  }));
}

async function sheetPainted() {
  await sheetImagesReady();
  await new Promise((resolve) => {
    requestAnimationFrame(() => requestAnimationFrame(resolve));
  });
}

async function showSection(sectionId, sheetIndex) {
  state.reviewOn = false;
  state.reviewSheets = null;
  state.savedView = null;
  state.inkReady = false;
  const ticket = ++viewTicket;
  setSheetLoading(true);
  try {
    const data = await resolveHomework(planDay, sectionId);
    if (ticket !== viewTicket) return;
    if (!data) {
      // void paintClassTreat();
      return;
    }
    history.replaceState(null, "", sheetUrl(planDay, sectionId, sheetIndex));
    applySheet(sectionId, data, sheetIndex);
    watchUnits();
    await sheetPainted();
    if (ticket !== viewTicket) return;
    prefetchDay(planDay, sectionId);
    // void paintClassTreat();
  } finally {
    if (ticket === viewTicket) setSheetLoading(false);
  }
}

function subjectLabel(id) {
  return SUBJECTS.find((row) => row[0] === id)?.[1] || id;
}

function closeCompare() {
  if (!compareModal) return;
  compareModal.hidden = true;
  paintRail();
}

let compareTicket = 0;

function compareNote(host, text) {
  if (!host) return;
  host.replaceChildren(el("p", { class: "eoschool-curriculum-modal__copy" }, text));
}

function setCompareLoading(on) {
  const dialog = compareModal?.querySelector(".homework-task__dialog--compare");
  if (!dialog) return;
  if (on) dialog.dataset.loading = "true";
  else delete dialog.dataset.loading;
}

function showCompareLoader(host) {
  if (!host) return;
  const loader = el("div", {
    class: "homework-task__loading homework-task__loading--inline",
    role: "status",
    "aria-live": "polite",
  });
  loader.append(
    el("span", { class: "homework-task__spinner", "aria-hidden": "true" }),
    el("span", {}, "Cargando"),
  );
  host.replaceChildren(loader);
}

async function openCompare() {
  if (!compareModal) return;
  const ticket = ++compareTicket;
  const day = planDay;
  const id = section;
  const title = compareModal.querySelector("[data-compare-title]");
  const host = compareModal.querySelector("[data-compare-row]");
  if (title) title.textContent = day > 0 ? `Día ${day} · ${subjectLabel(id)}` : "Comparar";
  setCompareLoading(true);
  showCompareLoader(host);
  compareModal.hidden = false;
  paintRail();
  if (!day || !id) {
    setCompareLoading(false);
    compareNote(host, "Abre una clase primero.");
    return;
  }
  try {
    const row = await loadComparisonClass(day, id);
    if (ticket !== compareTicket) return;
    const places = Array.isArray(row?.places) ? row.places : [];
    if (!row || !places.length) {
      compareNote(host, "Sin comparación para esta clase.");
      return;
    }
    paintComparisonRow(host, row);
  } catch {
    if (ticket !== compareTicket) return;
    compareNote(host, "No se pudo cargar la comparación.");
  } finally {
    if (ticket === compareTicket) setCompareLoading(false);
  }
}

function buildCompareModal() {
  compareModal = el("div", { class: "homework-task__modal", hidden: "" });
  const dialog = el("div", {
    class: "homework-task__dialog homework-task__dialog--compare",
    role: "dialog",
    "aria-modal": "true",
    "aria-labelledby": "homework-compare-title",
  });
  const head = el("div", { class: "homework-task__dialog-head" });
  const title = el("p", {
    class: "homework-task__dialog-title",
    id: "homework-compare-title",
    "data-compare-title": "",
  }, "Comparar");
  const close = el("button", { type: "button", title: "Cerrar", "aria-label": "Cerrar" });
  close.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "close"));
  close.addEventListener("click", closeCompare);
  head.append(title, close);
  const body = el("div", { class: "homework-task__compare", "data-compare-row": "" });
  dialog.append(head, body);
  compareModal.append(dialog);
  compareModal.addEventListener("click", (event) => {
    if (event.target === compareModal) closeCompare();
  });
  root.append(compareModal);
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
    if (modalStep === "plan") void showWeek(state.modalWeek);
    else if (modalStep === "days") openWeeks();
    else if (modalStep === "weeks" && seesClassFilters()) openLevels();
    else if (seesClassFilters()) void openStudents();
  });
  modalTitle = el("nav", { class: "homework-task__dialog-title homework-task__crumbs", id: "homework-week-title", "aria-label": "Ruta" });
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
    if (compareModal && !compareModal.hidden) {
      closeCompare();
      return;
    }
    if (saveProgressModal && !saveProgressModal.hidden) {
      closeSaveProgress();
      return;
    }
    if (strokeModal && !strokeModal.hidden) {
      closeStrokeModal();
      return;
    }
    if (brushModal && !brushModal.hidden) {
      closeBrushModal();
      return;
    }
    if (colorModal && !colorModal.hidden) {
      closeColorModal();
      return;
    }
    if (modal && !modal.hidden && modalStep === "plan") void showWeek(state.modalWeek);
    else if (modal && !modal.hidden) closeModal();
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
    swatch.addEventListener("click", () => pickSwatch(color));
    palette.append(swatch);
  }
  const picker = el("div", { class: "homework-task__picker" });
  colorWheel = el("canvas", {
    class: "homework-task__wheel",
    width: "256",
    height: "256",
    "aria-label": "Círculo de color",
    tabindex: "0",
  });
  colorValue = el("canvas", {
    class: "homework-task__value",
    width: "32",
    height: "256",
    "aria-label": "Intensidad",
    tabindex: "0",
  });
  bindPicker(colorWheel, readWheel);
  bindPicker(colorValue, readValue);
  picker.append(colorWheel, colorValue);
  dialog.append(head, palette, picker);
  colorModal.append(dialog);
  colorModal.addEventListener("click", (event) => {
    if (event.target === colorModal) closeColorModal();
  });
  root.append(colorModal);
}

function buildBrushModal() {
  brushModal = el("div", { class: "homework-task__modal", hidden: "" });
  const dialog = el("div", {
    class: "homework-task__dialog",
    role: "dialog",
    "aria-modal": "true",
    "aria-labelledby": "homework-brush-title",
  });
  const head = el("div", { class: "homework-task__dialog-head" });
  const title = el("p", { class: "homework-task__dialog-title", id: "homework-brush-title" }, "Pluma");
  const close = el("button", { type: "button", title: "Cerrar", "aria-label": "Cerrar" });
  close.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "close"));
  close.addEventListener("click", closeBrushModal);
  head.append(title, close);
  const list = el("div", { class: "homework-task__brushes" });
  for (const [id, label, icon] of BRUSHES) {
    const button = el("button", { type: "button", "data-brush": id, "aria-label": label });
    button.append(
      el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, icon),
      el("span", {}, label),
    );
    button.addEventListener("click", () => pickBrush(id));
    list.append(button);
  }
  dialog.append(head, list);
  brushModal.append(dialog);
  brushModal.addEventListener("click", (event) => {
    if (event.target === brushModal) closeBrushModal();
  });
  root.append(brushModal);
}

function buildStrokeModal() {
  strokeModal = el("div", { class: "homework-task__modal", hidden: "" });
  const dialog = el("div", {
    class: "homework-task__dialog",
    role: "dialog",
    "aria-modal": "true",
    "aria-labelledby": "homework-stroke-title",
  });
  const head = el("div", { class: "homework-task__dialog-head" });
  const title = el("p", { class: "homework-task__dialog-title", id: "homework-stroke-title" }, "Grosor");
  const close = el("button", { type: "button", title: "Cerrar", "aria-label": "Cerrar" });
  close.append(el("span", { class: "material-symbols-outlined", "aria-hidden": "true" }, "close"));
  close.addEventListener("click", closeStrokeModal);
  head.append(title, close);
  const widths = el("div", {
    class: "homework-task__widths",
    role: "group",
    "aria-label": "Grosor del trazo",
    "data-stroke-widths": "",
  });
  dialog.append(head, widths);
  strokeModal.append(dialog);
  strokeModal.addEventListener("click", (event) => {
    if (event.target === strokeModal) closeStrokeModal();
  });
  root.append(strokeModal);
}

async function loadSheet() {
  if (!Number.isFinite(planDay) || planDay < 1 || !section) return;
  const ticket = ++viewTicket;
  setSheetLoading(true);
  const catalogPromise = apiSend(`/eoschool/curriculum/homework?${new URLSearchParams({ studentKey })}`, { cache: "no-store" });
  catalogPromise.then((catalog) => {
    if (catalog.status === 200) state.days = catalog.data.days || [];
    prefetchDay(planDay, section);
  }).catch(() => {});
  try {
    const data = await resolveHomework(planDay, section);
    if (ticket !== viewTicket || !data) return;
    rememberWeek(Math.ceil(planDay / 5));
    rememberOpenedClass(planDay, section);
    const params = new URLSearchParams(location.search);
    const asked = Number(params.get("hoja"));
    const stored = storedSheetIndex(planDay, section);
    const first = data.sheets?.[0]?.index ?? 1;
    const wanted = params.has("hoja") ? asked : (stored || first);
    const pick = (data.sheets || []).some((item) => item.index === wanted) ? wanted : first;
    const hasPlace = params.has("actividad") || params.has("clase") || params.has("hoja");
    holdPlace = true;
    applySheet(section, data, pick, { keepPlace: hasPlace });
    await sheetPainted();
    holdPlace = false;
    if (ticket === viewTicket && (params.has("actividad") || params.has("clase"))) restorePlace(params);
  } finally {
    holdPlace = false;
    if (ticket === viewTicket) setSheetLoading(false);
  }
}

document.documentElement.addEventListener("hs-theme", () => {
  syncInkFlip();
});

if (root instanceof HTMLElement && (await shellReady)) {
  if (location.pathname.includes("/app/actividades")) {
    const [rawDay = "", rawSection = ""] = routeTail();
    const day = Number(rawDay);
    const tail = [LEVELS[0][0]];
    if (day > 0 && rawSection) tail.push(String(Math.ceil(day / 5)), String(day), rawSection);
    location.replace(studentKey ? clasesPath(studentKey, tail) : "/app/clases");
  } else if (!studentKey) {
    build();
    paintRail();
    await openLastPlace();
  } else if (!seesClassFilters() && !(planDay > 0 && section)) {
    build();
    paintRail();
    const week = opened.week >= 1 && opened.week <= WEEK_COUNT ? opened.week : currentSchoolWeek();
    await openProgramWeek(week);
  } else if (Number.isFinite(planDay) && planDay > 0 && section && (nivel || !seesClassFilters())) {
    build();
    paintRail();
    const asked = studentKey;
    if (!seesClassFilters() && (!(await adoptStudentLevel()) || studentKey !== asked)) {
      await openLastPlace();
    } else {
      paintInk();
      await loadSheet();
    }
  } else {
    build();
    paintRail();
    if (nivel && opened.week >= 1 && opened.week <= WEEK_COUNT) await showWeek(opened.week);
    else if (nivel && storedWeek()) await showWeek(storedWeek());
    else if (nivel) openWeeks();
    else {
      await openProgramWeek(currentSchoolWeek());
    }
  }
}
