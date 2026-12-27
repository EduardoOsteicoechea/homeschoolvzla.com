import { shellReady } from "/js/app.js?v=3";
if (!(await shellReady)) await new Promise(() => {});
import { apiSend, apiUrl, uploadFileWithProgress } from "/js/lib/api.js";
import { isPlatformAdmin, refreshAuthSession } from "/js/lib/auth.js";
import { showErrorModal } from "/js/lib/error-modal.js";
import { onAstroPageLoad, requireService, setHidden } from "/js/lib/productGate.js";
import { setBanner } from "/js/lib/page-loader.js";

const SVG = "http://www.w3.org/2000/svg";
const PAGE_W = 279.4;
const PAGE_H = 215.9;
const MARGIN = 6;
const CALENDAR = [[10, [49]], [11, [51, 52, 53, 54, 55]]];
const SUBJECTS = [
  ["bib", "Biblia"],
  ["ide", "Identidad"],
  ["len", "Lenguaje"],
  ["mat", "Matemática"],
  ["cie", "Ciencias"],
  ["eng", "Inglés"],
  ["ia", "IA"],
];

const state = {
  week: 11,
  day: 51,
  section: "len",
  lattice: null,
  items: [],
  svg: "",
  classSvg: "",
  activitySvg: [],
  sheets: [],
  rects: [],
  sheet: 0,
  selected: "",
  grid: false,
  draw: false,
  placeAnswer: false,
  hideText: false,
  clean: false,
  busy: false,
};

let row = 3;
let gap = 1;
let contentTop = 0;
let previewTimer = 0;
let drag = null;
let loadTicket = 0;

const picker = document.createElement("input");
picker.type = "file";
picker.accept = "image/png,image/jpeg,image/webp";
let pickTarget = null;
picker.addEventListener("change", () => {
  const file = picker.files && picker.files[0];
  picker.value = "";
  if (file && pickTarget) pickTarget(file);
  pickTarget = null;
});

function note(text) {
  const banner = document.querySelector("[data-banner]");
  if (banner) setBanner(banner, text || "");
}

function fail(res, fallback) {
  showErrorModal({ message: res?.data?.message || fallback, requestId: res?.requestId || "" });
}

function round(n) {
  return Math.round(Number(n) * 100) / 100;
}

function block(n) {
  return n * row + (n - 1) * gap;
}

function bandCount(height) {
  return Math.max(1, Math.round((height + gap) / (row + gap)));
}

function currentSheet() {
  return state.sheets[state.sheet] || null;
}

function currentKind() {
  return currentSheet()?.kind || "preguntas";
}

function currentId() {
  return currentSheet()?.id || "1";
}

function questionsOpen() {
  return currentKind() === "preguntas";
}

function svgEl(name, attrs) {
  const node = document.createElementNS(SVG, name);
  Object.entries(attrs || {}).forEach(([key, value]) => node.setAttribute(key, String(value)));
  return node;
}

function iconButton(label, icon, pressed) {
  const button = document.createElement("button");
  button.type = "button";
  button.className = "prep__icon";
  button.title = label;
  button.setAttribute("aria-label", label);
  if (pressed) button.setAttribute("aria-pressed", "true");
  const mark = document.createElement("span");
  mark.className = "material-symbols-outlined";
  mark.setAttribute("aria-hidden", "true");
  mark.textContent = icon;
  button.append(mark);
  return button;
}

function selectBox(label, value, options, onChange) {
  const select = document.createElement("select");
  select.title = label;
  select.setAttribute("aria-label", label);
  options.forEach((option) => {
    const node = document.createElement("option");
    node.value = option[0];
    node.textContent = option[1];
    select.append(node);
  });
  select.value = value;
  select.addEventListener("change", onChange);
  return select;
}

function moduleXs() {
  const cols = state.lattice?.columns || [];
  if (!cols.length || row <= 0) return [];
  const step = row + gap;
  const right = cols[cols.length - 1][1];
  const list = [];
  for (let x = cols[0][0]; x + row <= right + 0.02; x += step) list.push(x);
  return list;
}

function contentTops() {
  return (state.lattice?.bandTops || []).filter((top) => top + 0.01 >= contentTop);
}

function nearest(marks, value) {
  let best = 0;
  let dist = Infinity;
  marks.forEach((mark, index) => {
    const delta = Math.abs(mark - value);
    if (delta < dist) {
      dist = delta;
      best = index;
    }
  });
  return best;
}

function overlappingColumns(x, w) {
  const right = x + w;
  const got = [];
  (state.lattice?.columns || []).forEach((pair, index) => {
    if (x < pair[1] - 0.02 && pair[0] < right - 0.02) got.push(index + 1);
  });
  return got;
}

function columnSpan(start, count) {
  const cols = state.lattice?.columns || [];
  const indexes = [];
  for (let i = 0; i < count; i += 1) indexes.push(start + i + 1);
  return { x: cols[start][0], w: cols[start + count - 1][1] - cols[start][0], cols: indexes };
}

function overlap(a, b) {
  return a.x < b.x + b.w - 0.02 && b.x < a.x + a.w - 0.02 && a.y < b.y + b.h - 0.02 && b.y < a.y + a.h - 0.02;
}

function hitsOther(box, skipId) {
  const sheet = box.sheet || currentId();
  return state.rects.some((other) => other.id !== skipId && (other.sheet || sheet) === sheet && overlap(box, other));
}

function onSheet(box) {
  if (!box || currentKind() === "evidencias") return false;
  if (box.sheet && box.sheet !== currentId()) return false;
  if (currentKind() === "clase" && (box.type === "pregunta" || box.type === "escribe" || box.type === "imagen")) return false;
  return true;
}

function chosen() {
  const box = state.rects.find((item) => item.id === state.selected);
  return box && onSheet(box) ? box : null;
}

function inContent(point) {
  const xs = moduleXs();
  const ys = contentTops();
  if (!xs.length || !ys.length) return false;
  return point.x >= xs[0] - 0.8 && point.x <= xs[xs.length - 1] + row + 0.8 && point.y >= ys[0] - 0.8 && point.y <= ys[ys.length - 1] + row + 0.8;
}

function spanMarks(xs, ys, a, b) {
  if (!xs.length || !ys.length) return null;
  const x0 = Math.min(nearest(xs, a.x), nearest(xs, b.x));
  const x1 = Math.max(nearest(xs, a.x), nearest(xs, b.x));
  const y0 = Math.min(nearest(ys, a.y), nearest(ys, b.y));
  const y1 = Math.max(nearest(ys, a.y), nearest(ys, b.y));
  const box = { x: xs[x0], y: ys[y0], w: block(x1 - x0 + 1), h: block(y1 - y0 + 1) };
  if (box.x + box.w > PAGE_W - MARGIN + 0.05 || box.y + box.h > PAGE_H - MARGIN + 0.05) return null;
  return box;
}

function spanCells(a, b) {
  return spanMarks(moduleXs(), contentTops(), a, b);
}

function spanInside(host, a, b) {
  const xs = moduleXs().filter((x) => x >= host.x - 0.2 && x + row <= host.x + host.w + 0.2);
  const ys = contentTops().filter((y) => y >= host.y - 0.2 && y + row <= host.y + host.h + 0.2);
  const box = spanMarks(xs, ys, a, b);
  if (!box) return null;
  if (box.x + box.w > host.x + host.w + 0.2 || box.y + box.h > host.y + host.h + 0.2) return null;
  return box;
}

function insideBox(point, host) {
  return point.x >= host.x - 0.8 && point.x <= host.x + host.w + 0.8 && point.y >= host.y - 0.8 && point.y <= host.y + host.h + 0.8;
}

function photoFrames() {
  const margin = 10;
  const gutter = 20;
  const space = 4;
  const bodyY = 18;
  const colW = (PAGE_W - 2 * margin - gutter) / 2;
  const rowH = (PAGE_H - margin - bodyY - space * 2) / 3;
  const right = margin + colW + gutter;
  const frames = [];
  [margin, right].forEach((x) => {
    for (let i = 0; i < 3; i += 1) frames.push({ x, y: bodyY + i * (rowH + space), w: colW, h: rowH });
  });
  return frames;
}

function readGeom(box) {
  return { x: box.x, y: box.y, w: box.w, h: box.h, cols: (box.cols || []).slice(), promptH: box.promptH || 0, answerH: box.answerH || 0 };
}

function writeGeom(box, geom) {
  box.x = geom.x;
  box.y = geom.y;
  box.w = geom.w;
  box.h = geom.h;
  box.cols = geom.cols.slice();
  box.promptH = geom.promptH || 0;
  box.answerH = geom.answerH || 0;
}

function nextLibre() {
  let n = 1;
  while (state.rects.some((box) => box.id === `libre-${n}`)) n += 1;
  return `libre-${n}`;
}

function blankSheet(id, kind) {
  return { id, kind: kind || "preguntas", photos: ["", "", "", "", "", ""], urls: [null, null, null, null, null, null], files: [null, null, null, null, null, null], sizes: Array.from({ length: 6 }, () => null) };
}

function dropUrls() {
  state.rects.forEach((box) => (box.parts || []).forEach((part) => {
    if (part.url && part.url.startsWith("blob:")) URL.revokeObjectURL(part.url);
  }));
  state.sheets.forEach((sheet) => (sheet.urls || []).forEach((url) => {
    if (url && url.startsWith("blob:")) URL.revokeObjectURL(url);
  }));
}

function freshPart(kind) {
  return { kind, body: "", local: "", x: 0, y: 0, w: 0, h: 0, panX: 0, panY: 0, scale: 1, url: "", nw: 0, nh: 0, file: null };
}

function renderedKinds() {
  const kinds = [];
  if (state.classSvg) kinds.push("clase");
  state.activitySvg.forEach(() => kinds.push("preguntas"));
  if (!kinds.length) kinds.push("preguntas");
  return kinds;
}

function sheetsCover(stored, kinds) {
  const have = {};
  stored.forEach((sheet) => { have[sheet.kind] = (have[sheet.kind] || 0) + 1; });
  const need = {};
  kinds.forEach((kind) => { need[kind] = (need[kind] || 0) + 1; });
  return Object.keys(need).every((kind) => (have[kind] || 0) >= need[kind]);
}

function takeSheet(pool, kind, id) {
  const prev = (pool[kind] || []).shift();
  const next = blankSheet(id, kind);
  (prev?.photos || []).slice(0, 6).forEach((photo, slot) => { next.photos[slot] = photo || ""; });
  return { next, from: prev?.id || "" };
}

function alignSheets(stored, explicit) {
  const kinds = renderedKinds();
  if (explicit || sheetsCover(stored, kinds)) {
    return {
      sheets: stored.map((sheet, index) => {
        const next = blankSheet(sheet.id || String(index + 1), sheet.kind);
        (sheet.photos || []).slice(0, 6).forEach((photo, slot) => { next.photos[slot] = photo || ""; });
        return next;
      }),
      remap: new Map(),
    };
  }
  const pool = { clase: [], preguntas: [], evidencias: [] };
  stored.forEach((sheet) => {
    const kind = pool[sheet.kind] ? sheet.kind : "preguntas";
    pool[kind].push(sheet);
  });
  const sheets = [];
  const remap = new Map();
  const push = (kind) => {
    const id = String(sheets.length + 1);
    const got = takeSheet(pool, kind, id);
    if (got.from && got.from !== id) remap.set(got.from, id);
    sheets.push(got.next);
  };
  kinds.forEach(push);
  ["clase", "preguntas", "evidencias"].forEach((kind) => {
    while ((pool[kind] || []).length) push(kind);
  });
  return { sheets, remap };
}

function payload() {
  return {
    grid: "day49",
    w: PAGE_W,
    h: PAGE_H,
    hideText: state.week >= 11 && state.hideText,
    sheetsSet: true,
    sheets: state.sheets.map((sheet) => ({
      id: sheet.id,
      kind: sheet.kind,
      photos: sheet.photos.map((photo) => photo || ""),
    })),
    rects: state.rects.map((box) => {
      const item = {
        id: box.id,
        type: box.type,
        x: round(box.x),
        y: round(box.y),
        w: round(box.w),
        h: round(box.h),
        promptH: round(box.promptH || 0),
        cols: box.cols || [],
      };
      if (box.sheet) item.sheet = box.sheet;
      if (box.type !== "libre") return item;
      item.heading = box.heading || "";
      if (box.answerH > 0) item.answerH = round(box.answerH);
      item.parts = (box.parts || []).map((part) => {
        const row = { kind: part.kind, body: part.body || "", local: part.local || "" };
        if (part.kind === "respuesta") {
          row.x = round(part.x);
          row.y = round(part.y);
          row.w = round(part.w);
          row.h = round(part.h);
        }
        if (part.kind === "imagen") {
          if (Math.abs(part.panX || 0) > 0.001) row.panX = part.panX;
          if (Math.abs(part.panY || 0) > 0.001) row.panY = part.panY;
          if (part.scale > 0 && Math.abs(part.scale - 1) > 0.001) row.scale = part.scale;
        }
        return row;
      });
      return item;
    }),
  };
}

function rememberSize(holder, url) {
  const image = new Image();
  image.onload = () => {
    holder.nw = image.naturalWidth;
    holder.nh = image.naturalHeight;
    paintSheet();
  };
  image.src = url;
}

function attachFile(part, file) {
  if (part.url && part.url.startsWith("blob:")) URL.revokeObjectURL(part.url);
  part.file = file;
  part.body = file.name;
  part.url = URL.createObjectURL(file);
  rememberSize(part, part.url);
  paintSheet();
}

async function fetchImage(key) {
  const response = await fetch(apiUrl(`/eoschool/curriculum/sheet-layout/image?key=${encodeURIComponent(key)}`), { credentials: "include" });
  if (!response.ok) return null;
  return response.blob();
}

async function hydrate() {
  const ticket = loadTicket;
  const jobs = [];
  state.rects.forEach((box) => (box.parts || []).forEach((part) => {
    if (part.kind === "imagen" && String(part.local || "").startsWith("app/clase_") && !part.url) {
      jobs.push(fetchImage(part.local).then((blob) => {
        if (!blob) return;
        part.url = URL.createObjectURL(blob);
        rememberSize(part, part.url);
      }));
    }
  }));
  state.sheets.forEach((sheet) => sheet.photos.forEach((photo, index) => {
    if (String(photo || "").startsWith("app/clase_") && !sheet.urls[index]) {
      jobs.push(fetchImage(photo).then((blob) => {
        if (!blob) return;
        sheet.urls[index] = URL.createObjectURL(blob);
        const holder = { nw: 0, nh: 0 };
        sheet.sizes[index] = holder;
        rememberSize(holder, sheet.urls[index]);
      }));
    }
  }));
  await Promise.all(jobs);
  if (ticket !== loadTicket) return;
  paintSheet();
}

function rememberPages(data) {
  state.svg = typeof data?.svg === "string" ? data.svg : "";
  state.classSvg = typeof data?.classSvg === "string" ? data.classSvg : "";
  state.activitySvg = Array.isArray(data?.activitySvg) ? data.activitySvg : [];
}

function backgroundSvg() {
  if (currentKind() === "clase") return state.classSvg;
  if (currentKind() !== "preguntas") return "";
  if (state.week >= 11 && state.hideText && !state.clean) return "";
  const pages = [];
  state.sheets.forEach((sheet, index) => {
    if (sheet.kind === "preguntas") pages.push(index);
  });
  const at = pages.indexOf(state.sheet);
  if (at >= 0 && typeof state.activitySvg[at] === "string") return state.activitySvg[at];
  return state.svg;
}

function applyView(data, keepDraft) {
  state.lattice = data.lattice || null;
  state.items = Array.isArray(data.items) ? data.items : [];
  rememberPages(data);
  row = Number(state.lattice?.row) > 0 ? Number(state.lattice.row) : 3;
  gap = Number(state.lattice?.gap) >= 0 ? Number(state.lattice.gap) : 1;
  contentTop = Number(state.lattice?.contentTop) || 0;
  if (keepDraft) {
    paintSheet();
    return;
  }
  dropUrls();
  const layout = data.layout;
  const stored = Array.isArray(layout?.sheets) ? layout.sheets : [];
  const aligned = alignSheets(stored, Boolean(layout?.sheetsSet));
  state.sheets = aligned.sheets;
  const home = state.sheets.find((sheet) => sheet.kind === "preguntas")?.id || state.sheets[0]?.id || "1";
  const open = state.sheets.findIndex((sheet) => sheet.kind === "preguntas");
  state.sheet = open >= 0 ? open : 0;
  const textStored = layout != null && Object.prototype.hasOwnProperty.call(layout, "hideText");
  state.hideText = state.week >= 11 && (textStored ? Boolean(layout.hideText) : true);
  state.clean = textStored && state.hideText;
  state.rects = (layout?.rects || []).map((box) => ({
    id: box.id,
    type: box.type,
    x: Number(box.x) || 0,
    y: Number(box.y) || 0,
    w: Number(box.w) || 0,
    h: Number(box.h) || 0,
    promptH: Number(box.promptH) || 0,
    cols: Array.isArray(box.cols) ? box.cols.map(Number) : [],
    sheet: aligned.remap.get(box.sheet || "") || box.sheet || home,
    heading: box.heading || "",
    answerH: Number(box.answerH) || 0,
    parts: (box.parts || []).map((part) => ({
      kind: part.kind,
      body: part.body || "",
      local: part.local || "",
      x: Number(part.x) || 0,
      y: Number(part.y) || 0,
      w: Number(part.w) || 0,
      h: Number(part.h) || 0,
      panX: Number(part.panX) || 0,
      panY: Number(part.panY) || 0,
      scale: Number(part.scale) > 0 ? Number(part.scale) : 1,
      url: "",
      nw: 0,
      nh: 0,
      file: null,
    })),
  }));
  state.selected = "";
  state.placeAnswer = false;
  paintChrome();
  paintSheet();
  paintSide();
  if (state.week >= 11 && state.hideText && !state.clean) queuePreview();
  void hydrate();
}

async function load() {
  const ticket = ++loadTicket;
  note("Cargando…");
  const res = await apiSend(`/eoschool/curriculum/sheet-layout?day=${state.day}&section=${state.section}`);
  if (ticket !== loadTicket) return;
  if (res.status < 200 || res.status >= 300) {
    note(res.data?.message || "Esa clase no está.");
    fail(res, "Esa clase no está.");
    paintChrome();
    return;
  }
  note("");
  if (ticket !== loadTicket) return;
  applyView(res.data, false);
}

function queuePreview() {
  window.clearTimeout(previewTimer);
  previewTimer = window.setTimeout(() => { void preview(); }, 400);
}

async function preview() {
  const res = await apiSend(`/eoschool/curriculum/sheet-layout/preview?day=${state.day}&section=${state.section}`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload()),
  });
  if (res.status < 200 || res.status >= 300) {
    if (res.data?.message) note(res.data.message);
    return;
  }
  if (typeof res.data?.svg === "string" || typeof res.data?.classSvg === "string") {
    rememberPages(res.data);
    state.clean = state.week >= 11 && state.hideText;
    paintSheet();
  }
}

async function upload(file) {
  const res = await uploadFileWithProgress(`/eoschool/curriculum/sheet-layout/image?day=${state.day}&section=${state.section}`, file);
  if (res.status < 200 || res.status >= 300 || !res.data?.key) {
    fail(res, "La imagen no se pudo guardar.");
    return "";
  }
  return res.data.key;
}

function askSave() {
  if (state.busy) return;
  const box = document.querySelector("[data-confirm]");
  const text = document.querySelector("[data-confirm-text]");
  if (!box || !text) {
    void save();
    return;
  }
  text.textContent = state.day >= 51
    ? `Al publicar, la clase del día ${state.day} que abre el editor queda con esta hoja.`
    : "El editor de clases empieza en el día 51. Esta hoja se guarda y no cambia esas clases.";
  box.hidden = false;
}

function closeConfirm() {
  const box = document.querySelector("[data-confirm]");
  if (box) box.hidden = true;
}

async function save() {
  closeConfirm();
  if (state.busy) return;
  state.busy = true;
  note("Guardando…");
  try {
    for (const sheet of state.sheets) {
      for (let slot = 0; slot < 6; slot += 1) {
        if (!sheet.files[slot]) continue;
        const key = await upload(sheet.files[slot]);
        if (!key) return;
        sheet.photos[slot] = key;
        sheet.files[slot] = null;
      }
    }
    for (const box of state.rects) {
      for (const part of box.parts || []) {
        if (part.kind !== "imagen" || !part.file) continue;
        const key = await upload(part.file);
        if (!key) return;
        part.local = key;
        part.file = null;
      }
    }
    const res = await apiSend(`/eoschool/curriculum/sheet-layout?day=${state.day}&section=${state.section}`, {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload()),
    });
    if (res.status < 200 || res.status >= 300) {
      note(res.data?.message || "No se pudo guardar.");
      fail(res, "No se pudo guardar.");
      return;
    }
    note("La clase del día quedó publicada.");
    applyView(res.data, false);
  } finally {
    state.busy = false;
    paintChrome();
  }
}

function askFile(done) {
  pickTarget = done;
  picker.click();
}

function addNext(first, second, empty) {
  if (!questionsOpen()) {
    note("Esta hoja no acepta preguntas.");
    return;
  }
  const item = state.items.find((row) => (row.type === first || row.type === second) && state.rects.every((box) => box.id !== row.id));
  if (!item) {
    note(empty);
    return;
  }
  const promptBands = item.type === "imagen" ? 0 : Math.max(1, item.lines || 1);
  const bands = item.type === "imagen" ? Math.max(1, item.lines || 1) : promptBands + 2;
  const slot = freeSlot(bands, 1);
  if (!slot) {
    note(empty);
    return;
  }
  state.rects.push({
    id: item.id,
    type: item.type,
    x: slot.x,
    y: slot.y,
    w: slot.w,
    h: slot.h,
    promptH: item.type === "imagen" ? 0 : block(promptBands),
    cols: slot.cols,
    sheet: currentId(),
    heading: "",
    answerH: 0,
    parts: [],
  });
  state.selected = item.id;
  note("");
  paintSheet();
  paintSide();
  queuePreview();
}

function freeSlot(bands, span) {
  const cols = state.lattice?.columns || [];
  const tops = state.lattice?.bandTops || [];
  if (span < 1 || bands < 1 || cols.length < span) return null;
  for (let col = 0; col <= cols.length - span; col += 1) {
    const placed = columnSpan(col, span);
    for (let band = 0; band <= tops.length - bands; band += 1) {
      if (tops[band] + 0.01 < contentTop) continue;
      const box = { id: "", x: placed.x, y: tops[band], w: placed.w, h: block(bands) };
      if (!hitsOther(box, "")) return { ...placed, y: tops[band], h: block(bands) };
    }
  }
  return null;
}

function clientPoint(event) {
  const svg = document.querySelector("[data-overlay]");
  const matrix = svg?.getScreenCTM();
  if (!svg || !matrix) return { x: 0, y: 0 };
  const point = svg.createSVGPoint();
  point.x = event.clientX;
  point.y = event.clientY;
  const mapped = point.matrixTransform(matrix.inverse());
  return { x: mapped.x, y: mapped.y };
}

function trashZone(box) {
  return { x: box.x + box.w - 4.2, y: box.y + 0.5, w: 3.6, h: 3.6 };
}

function hitTrash(point, box) {
  const zone = trashZone(box);
  return point.x >= zone.x && point.x <= zone.x + zone.w && point.y >= zone.y && point.y <= zone.y + zone.h;
}

function moveLibre(origin, dx, dy) {
  const xs = moduleXs().filter((mark) => mark + origin.w <= PAGE_W - MARGIN + 0.05);
  const ys = contentTops().filter((mark) => mark + origin.h <= PAGE_H - MARGIN + 0.05);
  const x = xs.length ? xs[nearest(xs, origin.x + dx)] : origin.x;
  const y = ys.length ? ys[nearest(ys, origin.y + dy)] : origin.y;
  return { x, y };
}

function resizeLibreWidth(origin, pointerX) {
  const xs = moduleXs();
  const start = nearest(xs, origin.x);
  let best = origin.w;
  let dist = Infinity;
  for (let index = start; index < xs.length; index += 1) {
    const width = block(index - start + 1);
    if (origin.x + width > PAGE_W - MARGIN + 0.05) break;
    const delta = Math.abs(origin.x + width - pointerX);
    if (delta < dist) {
      dist = delta;
      best = width;
    }
  }
  return best;
}

function resizeHeight(origin, pointerY, minBands) {
  const tops = state.lattice?.bandTops || [];
  const start = nearest(tops, origin.y);
  let best = origin.h;
  let dist = Infinity;
  for (let index = start + minBands - 1; index < tops.length; index += 1) {
    const height = block(index - start + 1);
    if (origin.y + height > PAGE_H - MARGIN + 0.05) break;
    const delta = Math.abs(origin.y + height - pointerY);
    if (delta < dist) {
      dist = delta;
      best = height;
    }
  }
  return best;
}

function pointerDown(event) {
  const point = clientPoint(event);
  const sheet = currentSheet();
  if (currentKind() === "evidencias" && sheet) {
    photoFrames().forEach((frame, index) => {
      const size = 8;
      const x = frame.x + frame.w / 2 - size / 2;
      const y = frame.y + frame.h / 2 - size / 2;
      if (point.x < x || point.x > x + size || point.y < y || point.y > y + size) return;
      askFile((file) => {
        if (sheet.urls[index] && sheet.urls[index].startsWith("blob:")) URL.revokeObjectURL(sheet.urls[index]);
        sheet.files[index] = file;
        sheet.urls[index] = URL.createObjectURL(file);
        const holder = { nw: 0, nh: 0 };
        sheet.sizes[index] = holder;
        rememberSize(holder, sheet.urls[index]);
        paintSheet();
      });
    });
    return;
  }
  const selected = chosen();
  if (selected && hitTrash(point, selected)) {
    state.rects = state.rects.filter((box) => box.id !== selected.id);
    state.selected = "";
    paintSheet();
    paintSide();
    queuePreview();
    return;
  }
  if (state.placeAnswer && selected && selected.type === "libre" && insideBox(point, selected)) {
    const ink = spanInside(selected, point, point);
    drag = { mode: "answer", down: point, origin: readGeom(selected), draft: ink };
    paintSheet();
    return;
  }
  if (state.placeAnswer) {
    state.placeAnswer = false;
    paintChrome();
  }
  if (state.draw && questionsOpen() && inContent(point)) {
    drag = { mode: "draft", down: point, draft: spanCells(point, point) };
    paintSheet();
    return;
  }
  const stack = state.rects.filter(onSheet);
  for (let index = stack.length - 1; index >= 0; index -= 1) {
    const box = stack[index];
    if (!insideBox(point, box)) continue;
    state.selected = box.id;
    const mode = edgeMode(point, box);
    drag = { mode, down: point, origin: readGeom(box), id: box.id };
    paintSheet();
    paintSide();
    return;
  }
  state.selected = "";
  paintSheet();
  paintSide();
}

function edgeMode(point, box) {
  if (Math.abs(point.x - (box.x + box.w)) <= 2 && point.y >= box.y && point.y <= box.y + box.h) return "right";
  if (Math.abs(point.y - (box.y + box.h)) <= 2 && point.x >= box.x && point.x <= box.x + box.w) return "bottom";
  return "move";
}

function pointerMove(event) {
  if (!drag) return;
  const point = clientPoint(event);
  if (drag.mode === "draft") {
    drag.draft = spanCells(drag.down, point);
    paintSheet();
    return;
  }
  if (drag.mode === "answer") {
    const host = chosen();
    drag.draft = host ? spanInside(host, drag.down, point) : null;
    paintSheet();
    return;
  }
  const box = state.rects.find((item) => item.id === drag.id);
  if (!box) return;
  const origin = drag.origin;
  if (drag.mode === "right" && box.type === "libre") {
    box.w = resizeLibreWidth(origin, point.x);
    box.cols = overlappingColumns(box.x, box.w);
  } else if (drag.mode === "right") {
    const cols = state.lattice?.columns || [];
    const start = Math.max(0, (origin.cols[0] || 1) - 1);
    let end = start;
    let dist = Infinity;
    for (let index = start; index < cols.length; index += 1) {
      const delta = Math.abs(cols[index][1] - point.x);
      if (delta < dist) {
        dist = delta;
        end = index;
      }
    }
    const placed = columnSpan(start, end - start + 1);
    box.x = placed.x;
    box.w = placed.w;
    box.cols = placed.cols;
  } else if (drag.mode === "bottom") {
    const minBands = box.type === "imagen" ? 1 : Math.max(1, bandCount(origin.promptH) + (box.type === "libre" ? 0 : 1));
    box.h = resizeHeight(origin, point.y, box.type === "libre" ? 1 : minBands);
  } else if (box.type === "libre") {
    const shifted = moveLibre(origin, point.x - drag.down.x, point.y - drag.down.y);
    box.x = shifted.x;
    box.y = shifted.y;
    box.cols = overlappingColumns(box.x, box.w);
  } else {
    const cols = state.lattice?.columns || [];
    const tops = contentTops();
    const span = Math.max(1, origin.cols.length);
    let start = 0;
    let dist = Infinity;
    for (let index = 0; index <= cols.length - span; index += 1) {
      const delta = Math.abs(cols[index][0] - (origin.x + point.x - drag.down.x));
      if (delta < dist) {
        dist = delta;
        start = index;
      }
    }
    const placed = columnSpan(start, span);
    const bands = bandCount(origin.h);
    let top = 0;
    dist = Infinity;
    for (let index = 0; index <= tops.length - bands; index += 1) {
      const delta = Math.abs(tops[index] - (origin.y + point.y - drag.down.y));
      if (delta < dist) {
        dist = delta;
        top = index;
      }
    }
    box.x = placed.x;
    box.y = tops[top];
    box.w = placed.w;
    box.h = block(bands);
    box.cols = placed.cols;
  }
  paintSheet();
}

function pointerUp() {
  if (!drag) return;
  const mode = drag.mode;
  const draft = drag.draft;
  const id = drag.id;
  const origin = drag.origin;
  drag = null;
  if (mode === "answer") {
    state.placeAnswer = false;
    const host = chosen();
    if (draft && host && host.type === "libre" && draft.w >= row - 0.01 && draft.h >= row - 0.01) {
      host.parts = (host.parts || []).filter((part) => part.kind !== "respuesta");
      const part = freshPart("respuesta");
      part.x = draft.x;
      part.y = draft.y;
      part.w = draft.w;
      part.h = draft.h;
      host.parts.push(part);
    }
    paintChrome();
    paintSheet();
    paintSide();
    queuePreview();
    return;
  }
  if (mode === "draft") {
    if (!draft || draft.w < row - 0.01 || draft.h < row - 0.01) {
      paintSheet();
      return;
    }
    if (hitsOther(draft, "")) {
      note("Ese rectángulo tapa otra respuesta.");
      paintSheet();
      return;
    }
    const box = {
      id: nextLibre(),
      type: "libre",
      x: draft.x,
      y: draft.y,
      w: draft.w,
      h: draft.h,
      promptH: 0,
      cols: overlappingColumns(draft.x, draft.w),
      sheet: currentId(),
      heading: "",
      answerH: questionsOpen() && bandCount(draft.h) >= 3 ? block(1) : 0,
      parts: [],
    };
    state.rects.push(box);
    state.selected = box.id;
    note("");
    paintSheet();
    paintSide();
    queuePreview();
    return;
  }
  const box = state.rects.find((item) => item.id === id);
  if (box && hitsOther(box, box.id)) {
    writeGeom(box, origin);
    note("Ese rectángulo tapa otra respuesta.");
    paintSheet();
    return;
  }
  note("");
  queuePreview();
}

function shownParts(box) {
  return (box.parts || []).filter((part) => {
    if (part.kind === "respuesta") return false;
    if (part.kind === "imagen") return Boolean(part.url);
    return Boolean(String(part.body || "").trim());
  });
}

function imageFrame(area, part, nw, nh) {
  const aspect = nw / Math.max(1, nh);
  const boxAspect = area.w / Math.max(0.01, area.h);
  let fitW;
  let fitH;
  if (aspect > boxAspect) {
    fitW = area.w;
    fitH = area.w / aspect;
  } else {
    fitH = area.h;
    fitW = area.h * aspect;
  }
  const zoom = part.scale > 0 ? part.scale : 1;
  fitW *= zoom;
  fitH *= zoom;
  return {
    x: (area.w - fitW) / 2 + (part.panX || 0) * area.w,
    y: (area.h - fitH) / 2 + (part.panY || 0) * area.h,
    w: fitW,
    h: fitH,
  };
}

function paintImage(parent, area, href, frame) {
  const clip = svgEl("svg", { x: area.x, y: area.y, width: area.w, height: area.h, viewBox: `0 0 ${area.w} ${area.h}`, overflow: "hidden" });
  clip.append(svgEl("image", { href, x: frame.x, y: frame.y, width: frame.w, height: frame.h }));
  parent.append(clip);
}

function paintSheet() {
  const host = document.querySelector("[data-sheet]");
  if (!host) return;
  host.replaceChildren();
  const bg = svgEl("svg", { viewBox: `0 0 ${PAGE_W} ${PAGE_H}`, "pointer-events": "none" });
  if (currentKind() !== "evidencias" && backgroundSvg().includes("<svg")) {
    const doc = new DOMParser().parseFromString(backgroundSvg(), "image/svg+xml");
    [...doc.documentElement.childNodes].forEach((node) => bg.append(document.importNode(node, true)));
  } else {
    bg.append(svgEl("rect", { width: PAGE_W, height: PAGE_H, fill: "#ffffff" }));
  }
  const overlay = svgEl("svg", { viewBox: `0 0 ${PAGE_W} ${PAGE_H}` });
  overlay.dataset.overlay = "";
  overlay.append(svgEl("rect", { x: 0, y: 0, width: PAGE_W, height: PAGE_H, fill: "#ffffff", "fill-opacity": "0", "pointer-events": "all" }));
  if (state.grid && currentKind() !== "evidencias") {
    const xs = moduleXs();
    const ys = contentTops();
    if (xs.length && ys.length) {
      const group = svgEl("g", { stroke: "#c4a574", "stroke-opacity": "0.45", "stroke-width": "0.15", "pointer-events": "none" });
      const left = xs[0];
      const right = xs[xs.length - 1] + row;
      const y0 = ys[0];
      const y1 = ys[ys.length - 1] + row;
      ys.forEach((top) => {
        group.append(svgEl("line", { x1: left, y1: top, x2: right, y2: top }));
        group.append(svgEl("line", { x1: left, y1: top + row, x2: right, y2: top + row }));
      });
      xs.forEach((x) => {
        group.append(svgEl("line", { x1: x, y1: y0, x2: x, y2: y1 }));
        group.append(svgEl("line", { x1: x + row, y1: y0, x2: x + row, y2: y1 }));
      });
      overlay.append(group);
    }
  }
  if (currentKind() === "evidencias") {
    const sheet = currentSheet();
    photoFrames().forEach((frame, index) => {
      overlay.append(svgEl("rect", { x: frame.x, y: frame.y, width: frame.w, height: frame.h, fill: "#ffffff", stroke: "#bbbbbb", "stroke-width": "0.3" }));
      const size = sheet?.sizes?.[index];
      if (sheet?.urls?.[index] && size?.nw) {
        const fitted = imageFrame({ w: frame.w, h: frame.h }, { panX: 0, panY: 0, scale: 1 }, size.nw, size.nh);
        paintImage(overlay, frame, sheet.urls[index], fitted);
      }
      const button = 8;
      const x = frame.x + frame.w / 2 - button / 2;
      const y = frame.y + frame.h / 2 - button / 2;
      overlay.append(svgEl("rect", { x, y, width: button, height: button, fill: "#ffffff", stroke: "#222222", "stroke-width": "0.3" }));
      const mark = svgEl("text", { x: x + button / 2, y: y + 5.4, "text-anchor": "middle", "font-size": "5", "font-family": "Raleway, sans-serif" });
      mark.textContent = "+";
      overlay.append(mark);
    });
  } else {
    state.rects.filter(onSheet).forEach((box) => paintBox(overlay, box, box.id === state.selected));
    if (drag?.draft && drag.mode === "answer") paintGuide(overlay, drag.draft);
    else if (drag?.draft && drag.mode === "draft") paintBox(overlay, { ...drag.draft, type: "libre", heading: "", parts: [], answerH: 0 }, true);
  }
  host.append(bg, overlay);
  if (currentSheet()) host.append(deleteSheetButton());
}

function deleteSheetButton() {
  const button = iconButton("Quitar esta hoja", "delete", false);
  button.classList.add("prep__delete");
  button.addEventListener("pointerdown", (event) => {
    event.stopPropagation();
  });
  button.addEventListener("click", (event) => {
    event.stopPropagation();
    event.preventDefault();
    const sheet = currentSheet();
    if (!sheet) return;
    if (!window.confirm("¿Quitas esta hoja?")) return;
    (sheet.urls || []).forEach((url) => {
      if (url && url.startsWith("blob:")) URL.revokeObjectURL(url);
    });
    const id = sheet.id;
    state.rects = state.rects.filter((box) => box.sheet !== id);
    state.sheets.splice(state.sheet, 1);
    if (state.sheet >= state.sheets.length) state.sheet = Math.max(0, state.sheets.length - 1);
    state.selected = "";
    state.placeAnswer = false;
    state.draw = false;
    paintChrome();
    paintSheet();
    paintSide();
  });
  return button;
}

function bindSheet() {
  const host = document.querySelector("[data-sheet]");
  if (!host || host.dataset.bound) return;
  host.dataset.bound = "1";
  host.addEventListener("pointerdown", (event) => {
    host.setPointerCapture(event.pointerId);
    pointerDown(event);
  });
  host.addEventListener("pointermove", pointerMove);
  host.addEventListener("pointerup", pointerUp);
  host.addEventListener("pointercancel", pointerUp);
}

bindSheet();

function paintGuide(overlay, box) {
  overlay.append(svgEl("rect", {
    x: box.x, y: box.y, width: box.w, height: box.h, fill: "none", stroke: "#222222", "stroke-width": "0.35", "stroke-dasharray": "1.2 0.8",
  }));
}

function paintBox(overlay, box, selected) {
  overlay.append(svgEl("rect", {
    x: box.x,
    y: box.y,
    width: box.w,
    height: box.h,
    fill: box.type === "libre" ? "#ffffff" : "none",
    stroke: selected ? "#111111" : "#222222",
    "stroke-width": selected ? "0.45" : "0.25",
  }));
  if (box.type === "libre") {
    if (box.heading) {
      const title = svgEl("text", { x: box.x + 1, y: box.y + 2.4, "font-size": "2.4", "font-family": "Raleway, sans-serif" });
      title.textContent = box.heading;
      overlay.append(title);
    }
    (box.parts || []).forEach((part) => {
      if (part.kind !== "respuesta" || part.w <= 0 || part.h <= 0) return;
      paintGuide(overlay, part);
    });
    const parts = shownParts(box);
    const bodyTop = box.y + (row + gap) * 2;
    const bodyBottom = box.y + box.h - (box.answerH || 0);
    if (parts.length && bodyBottom - bodyTop > 1) {
      const slot = (bodyBottom - bodyTop) / parts.length;
      const inner = Math.max(4, box.w - 2);
      parts.forEach((part, index) => {
        const area = { x: box.x + 1, y: bodyTop + index * slot, w: inner, h: Math.max(1, slot - 0.4) };
        if (part.kind === "imagen" && part.url && part.nw) {
          paintImage(overlay, area, part.url, imageFrame(area, part, part.nw, part.nh));
          return;
        }
        const text = svgEl("text", { x: area.x, y: area.y + 2.6, "font-size": "2.2", "font-family": "Raleway, sans-serif" });
        text.textContent = part.body || "";
        overlay.append(text);
      });
    }
  }
  const zone = trashZone(box);
  overlay.append(svgEl("rect", { x: zone.x, y: zone.y, width: zone.w, height: zone.h, fill: "#ffffff", stroke: "#222222", "stroke-width": "0.2" }));
  const mark = svgEl("text", { x: zone.x + zone.w / 2, y: zone.y + 2.7, "text-anchor": "middle", "font-size": "2.6", "font-family": "Raleway, sans-serif" });
  mark.textContent = "×";
  overlay.append(mark);
}

function nudge(part, dx, dy, factor) {
  part.panX = Math.min(2, Math.max(-2, (part.panX || 0) + dx));
  part.panY = Math.min(2, Math.max(-2, (part.panY || 0) + dy));
  const scale = part.scale > 0 ? part.scale : 1;
  if (Math.abs(factor - 1) > 0.001) part.scale = Math.min(8, Math.max(0.25, scale * factor));
  paintSheet();
}

function paintSide() {
  const side = document.querySelector("[data-side]");
  if (!side) return;
  const box = chosen();
  if (!box || box.type !== "libre" || currentKind() === "evidencias") {
    side.hidden = true;
    side.replaceChildren();
    return;
  }
  side.hidden = false;
  side.replaceChildren();
  const heading = document.createElement("input");
  heading.value = box.heading || "";
  heading.title = "Encabezado";
  heading.setAttribute("aria-label", "Encabezado");
  heading.addEventListener("input", () => {
    box.heading = heading.value;
    paintSheet();
  });
  side.append(heading);
  (box.parts || []).forEach((part, index) => {
    const row = document.createElement("div");
    row.className = "prep__tools";
    const remove = iconButton("Quitar campo", "close", false);
    remove.addEventListener("click", () => {
      box.parts.splice(index, 1);
      paintSheet();
      paintSide();
    });
    if (part.kind === "imagen") {
      const name = document.createElement("p");
      name.className = "hint";
      name.textContent = part.body || "Imagen";
      const tools = document.createElement("div");
      tools.className = "prep__tools";
      [
        ["Izquierda", "arrow_back", -0.08, 0, 1],
        ["Arriba", "arrow_upward", 0, -0.08, 1],
        ["Derecha", "arrow_forward", 0.08, 0, 1],
        ["Abajo", "arrow_downward", 0, 0.08, 1],
        ["Agrandar", "zoom_in", 0, 0, 1.2],
        ["Reducir", "zoom_out", 0, 0, 1 / 1.2],
      ].forEach(([label, icon, dx, dy, factor]) => {
        const button = iconButton(label, icon, false);
        button.addEventListener("click", () => nudge(part, dx, dy, factor));
        tools.append(button);
      });
      const stack = document.createElement("div");
      stack.append(name, tools);
      row.append(remove, stack);
    } else if (part.kind === "respuesta") {
      const label = document.createElement("p");
      label.className = "hint";
      label.textContent = "Espacio de respuesta";
      row.append(remove, label);
    } else {
      const text = document.createElement("textarea");
      text.value = part.body || "";
      text.setAttribute("aria-label", "Texto");
      text.addEventListener("input", () => {
        part.body = text.value;
        paintSheet();
      });
      row.append(remove, text);
    }
    side.append(row);
  });
  const actions = document.createElement("div");
  actions.className = "prep__tools";
  const text = document.createElement("button");
  text.type = "button";
  text.textContent = "Texto";
  text.addEventListener("click", () => {
    box.parts.push(freshPart("texto"));
    paintSide();
  });
  actions.append(text);
  if (questionsOpen()) {
    const answer = document.createElement("button");
    answer.type = "button";
    answer.textContent = "Respuesta";
    answer.title = "Espacio de respuesta";
    answer.addEventListener("click", () => {
      state.draw = false;
      state.placeAnswer = true;
      note("Marca el espacio de respuesta dentro del rectángulo.");
      paintChrome();
    });
    actions.append(answer);
  }
  const image = document.createElement("button");
  image.type = "button";
  image.textContent = "Imagen";
  image.addEventListener("click", () => {
    askFile((file) => {
      const part = freshPart("imagen");
      box.parts.push(part);
      attachFile(part, file);
      paintSide();
    });
  });
  actions.append(image);
  side.append(actions);
}

function paintChrome() {
  const bar = document.querySelector("[data-bar]");
  const drawHost = document.querySelector("[data-draw]");
  const sheetsHost = document.querySelector("[data-sheets]");
  if (!bar || !drawHost || !sheetsHost) return;
  const days = CALENDAR.find((pair) => pair[0] === state.week)?.[1] || [];
  bar.replaceChildren(
    selectBox("Nivel", "3er grado", [["3er grado", "3er grado"]], () => {}),
    selectBox("Semana", String(state.week), CALENDAR.map((pair) => [String(pair[0]), `Semana ${pair[0]}`]), (event) => {
      state.week = Number(event.target.value);
      const next = CALENDAR.find((pair) => pair[0] === state.week)?.[1] || [];
      if (!next.includes(state.day)) state.day = next[0];
      void load();
    }),
    selectBox("Día", String(state.day), days.map((day) => [String(day), `Día ${day}`]), (event) => {
      state.day = Number(event.target.value);
      void load();
    }),
    selectBox("Clase", state.section, SUBJECTS, (event) => {
      state.section = event.target.value;
      void load();
    }),
    selectBox("Tipo", currentKind(), [["clase", "clase"], ["preguntas", "preguntas"], ["evidencias", "evidencias"]], (event) => {
      const sheet = currentSheet();
      if (!sheet) return;
      sheet.kind = event.target.value;
      if (sheet.kind !== "preguntas") state.placeAnswer = false;
      note("");
      paintChrome();
      paintSheet();
      paintSide();
    }),
  );
  const grid = iconButton("Ver cuadrícula", "grid_on", state.grid);
  grid.addEventListener("click", () => {
    state.grid = !state.grid;
    paintChrome();
    paintSheet();
  });
  const addBox = iconButton("Agregar rectángulo", "rectangle", false);
  addBox.disabled = !questionsOpen();
  addBox.addEventListener("click", () => addNext("pregunta", "escribe", "No queda una pregunta sin caja."));
  const addImage = iconButton("Agregar imagen", "image", false);
  addImage.disabled = !questionsOpen();
  addImage.addEventListener("click", () => addNext("imagen", "", "No queda una imagen sin caja."));
  const save = iconButton("Guardar", "save", false);
  save.classList.add("prep__icon--action");
  save.disabled = state.busy;
  save.addEventListener("click", () => { askSave(); });

  drawHost.replaceChildren(grid, addBox, addImage, save);

  sheetsHost.replaceChildren();
  const add = iconButton("Añadir hoja", "add", false);
  add.addEventListener("click", () => {
    const id = String(state.sheets.reduce((max, sheet) => Math.max(max, Number(sheet.id) || 0), 0) + 1);
    state.sheets.push(blankSheet(id, "preguntas"));
    state.sheet = state.sheets.length - 1;
    state.selected = "";
    paintChrome();
    paintSheet();
    paintSide();
  });
  sheetsHost.append(add);
  state.sheets.forEach((sheet, index) => {
    const button = iconButton(`Hoja ${sheet.id}`, "description", index === state.sheet);
    button.textContent = "";
    const mark = document.createElement("span");
    mark.textContent = sheet.id;
    button.append(mark);
    button.addEventListener("click", () => {
      state.sheet = index;
      state.selected = "";
      state.placeAnswer = false;
      paintChrome();
      paintSheet();
      paintSide();
    });
    sheetsHost.append(button);
  });
}

onAstroPageLoad("preparacion", async () => {
  const confirmBox = document.querySelector("[data-confirm]");
  confirmBox?.addEventListener("click", (event) => {
    if (event.target === confirmBox) closeConfirm();
  });
  document.querySelector("[data-confirm-close]")?.addEventListener("click", closeConfirm);
  document.querySelector("[data-confirm-cancel]")?.addEventListener("click", closeConfirm);
  document.querySelector("[data-confirm-ok]")?.addEventListener("click", () => { void save(); });
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && confirmBox && !confirmBox.hidden) closeConfirm();
  });
  const root = document.querySelector("[data-prep]");
  const gate = root?.querySelector("[data-gate]");
  const work = root?.querySelector("[data-work]");
  const access = await requireService();
  await refreshAuthSession();
  if (!access.sessionOk || !isPlatformAdmin()) {
    note(!access.sessionOk ? "Inicia sesión para continuar." : "Solo el administrador compone la hoja.");
    setHidden(gate, false);
    return;
  }
  setHidden(gate, true);
  setHidden(work, false);
  await load();
});
