const PAGE_W = 279.4;
const PAGE_H = 215.9;
const MARGIN = 6;
const ROW = 3;
const GAP = 1;
const CELL = 3;
const CONTENT_Y = 14;
const LINE = 6;
const LINE_PAD = 1.5;
const CALLI_ABOVE_BASE = 1.75;
const CALLI_DASH = "0.9 0.6";
const CALLI_STROKE = "#cdcdd0";
const GRID_STEP = 1.75;
const GRID_STROKE = "#d8d8d8";
const GRID_WIDTH = "0.1";

export function mm(n) {
  return `${n}mm`;
}

export function drawLattice(svg) {
  const ns = "http://www.w3.org/2000/svg";
  let y = MARGIN;
  while (y + ROW <= PAGE_H - MARGIN + 0.001) {
    const line = document.createElementNS(ns, "rect");
    line.setAttribute("x", String(MARGIN));
    line.setAttribute("y", String(y));
    line.setAttribute("width", String(PAGE_W - 2 * MARGIN));
    line.setAttribute("height", String(ROW));
    line.setAttribute("fill", "none");
    line.setAttribute("stroke", "#e4e4e7");
    line.setAttribute("stroke-width", "0.15");
    svg.appendChild(line);
    y += ROW + GAP;
  }
}

function drawGuideLine(svg, x1, y1, x2, y2, dash) {
  const ns = "http://www.w3.org/2000/svg";
  const line = document.createElementNS(ns, "line");
  line.setAttribute("x1", String(x1));
  line.setAttribute("y1", String(y1));
  line.setAttribute("x2", String(x2));
  line.setAttribute("y2", String(y2));
  line.setAttribute("stroke", dash ? CALLI_STROKE : "#e4e4e7");
  line.setAttribute("stroke-width", "0.15");
  if (dash) line.setAttribute("stroke-dasharray", CALLI_DASH);
  svg.appendChild(line);
}

function drawCalligraphyDash(svg, x1, x2, y) {
  drawGuideLine(svg, x1, y, x2, y, true);
}

function drawBandBaseline(svg, x1, x2, y) {
  drawGuideLine(svg, x1, y, x2, y, true);
}

function linesBlockBottom(startY, limitY) {
  let y = startY;
  while (y + LINE <= limitY + 0.001) y += LINE;
  return y;
}

function drawWritingVerticals(svg, x0, x1, y0, y1) {
  const ns = "http://www.w3.org/2000/svg";
  for (let x = x0 + GRID_STEP; x < x1 - 0.001; x += GRID_STEP) {
    const line = document.createElementNS(ns, "line");
    line.setAttribute("x1", String(x));
    line.setAttribute("y1", String(y0));
    line.setAttribute("x2", String(x));
    line.setAttribute("y2", String(y1));
    line.setAttribute("stroke", GRID_STROKE);
    line.setAttribute("stroke-width", GRID_WIDTH);
    line.setAttribute("stroke-dasharray", CALLI_DASH);
    svg.appendChild(line);
  }
}

export function drawLines(svg) {
  const ns = "http://www.w3.org/2000/svg";
  drawWritingVerticals(svg, MARGIN, PAGE_W - MARGIN, CONTENT_Y, linesBlockBottom(CONTENT_Y, PAGE_H - MARGIN));
  let y = CONTENT_Y;
  while (y + LINE <= PAGE_H - MARGIN + 0.001) {
    const row = document.createElementNS(ns, "rect");
    row.setAttribute("x", String(MARGIN));
    row.setAttribute("y", String(y));
    row.setAttribute("width", String(PAGE_W - 2 * MARGIN));
    row.setAttribute("height", String(LINE));
    row.setAttribute("fill", "none");
    row.setAttribute("stroke", "#e4e4e7");
    row.setAttribute("stroke-width", "0.15");
    svg.appendChild(row);
    drawCalligraphyDash(svg, MARGIN, PAGE_W - MARGIN, y + LINE_PAD + ROW - CALLI_ABOVE_BASE);
    drawBandBaseline(svg, MARGIN, PAGE_W - MARGIN, y + LINE_PAD + ROW);
    y += LINE;
  }
}

const MATH_GAPS = new Set([9, 19, 20, 21, 22, 30, 43, 44, 45, 46, 56, 66, 67, 68, 69]);
const MATH_GAPS_DAY58 = new Set([43, 44, 45, 46, 66, 67, 68, 69]);
const MATH_COLS = 89;
const MATH_ROWS = 68;
const MATH_GRID_ROW = 2;

export function drawGrid(svg, day) {
  const ns = "http://www.w3.org/2000/svg";
  const gaps = Number(day) === 58 ? MATH_GAPS_DAY58 : MATH_GAPS;
  const yTop = MARGIN + MATH_GRID_ROW * CELL;
  const yBot = MARGIN + MATH_ROWS * CELL;
  for (let c = 0; c <= MATH_COLS; c += 1) {
    const leftGap = c > 0 && gaps.has(c - 1);
    const rightGap = c < MATH_COLS && gaps.has(c);
    if (leftGap && rightGap) continue;
    const line = document.createElementNS(ns, "line");
    const x = MARGIN + c * CELL;
    line.setAttribute("x1", String(x));
    line.setAttribute("y1", String(yTop));
    line.setAttribute("x2", String(x));
    line.setAttribute("y2", String(yBot));
    line.setAttribute("stroke", "#f0f0f0");
    line.setAttribute("stroke-width", "0.13");
    svg.appendChild(line);
  }
  for (let r = MATH_GRID_ROW; r <= MATH_ROWS; r += 1) {
    const y = MARGIN + r * CELL;
    let c = 0;
    while (c < MATH_COLS) {
      if (gaps.has(c)) {
        c += 1;
        continue;
      }
      const start = c;
      while (c < MATH_COLS && !gaps.has(c)) c += 1;
      const line = document.createElementNS(ns, "line");
      line.setAttribute("x1", String(MARGIN + start * CELL));
      line.setAttribute("y1", String(y));
      line.setAttribute("x2", String(MARGIN + c * CELL));
      line.setAttribute("y2", String(y));
      line.setAttribute("stroke", "#f0f0f0");
      line.setAttribute("stroke-width", "0.13");
      svg.appendChild(line);
    }
  }
}

export function sheetLattice(section, lattice) {
  if (lattice === "grid" || lattice === "rows" || lattice === "lines") return lattice;
  return section === "mat" ? "grid" : "rows";
}

function guideRect(svg, x, y, w, h, stroke) {
  const ns = "http://www.w3.org/2000/svg";
  const line = document.createElementNS(ns, "rect");
  line.setAttribute("x", String(x));
  line.setAttribute("y", String(y));
  line.setAttribute("width", String(w));
  line.setAttribute("height", String(h));
  line.setAttribute("fill", "none");
  line.setAttribute("stroke", stroke);
  line.setAttribute("stroke-width", "0.15");
  svg.appendChild(line);
}

function guideLine(svg, x1, y1, x2, y2) {
  const ns = "http://www.w3.org/2000/svg";
  const line = document.createElementNS(ns, "line");
  line.setAttribute("x1", String(x1));
  line.setAttribute("y1", String(y1));
  line.setAttribute("x2", String(x2));
  line.setAttribute("y2", String(y2));
  line.setAttribute("stroke", "#f0f0f0");
  line.setAttribute("stroke-width", "0.13");
  svg.appendChild(line);
}

export function drawAnswerGuides(box, item, lattice) {
  if (!box || !item || !(item.w > 0) || !(item.h > 0)) return;
  if (item.kind === "foto" || item.kind === "dictado-respuesta") return;
  const ns = "http://www.w3.org/2000/svg";
  const svg = document.createElementNS(ns, "svg");
  svg.setAttribute("class", "v2-item__guides");
  svg.setAttribute("viewBox", `0 0 ${item.w} ${item.h}`);
  svg.setAttribute("preserveAspectRatio", "none");
  svg.setAttribute("aria-hidden", "true");
  const kind = lattice === "grid" || item.kind === "mat-respuesta" ? "grid" : lattice === "lines" ? "lines" : "rows";
  if (kind === "grid") {
    for (let x = 0; x <= item.w + 0.001; x += CELL) guideLine(svg, x, 0, x, item.h);
    for (let y = 0; y <= item.h + 0.001; y += CELL) guideLine(svg, 0, y, item.w, y);
  } else if (kind === "lines") {
    drawWritingVerticals(svg, 0, item.w, 0, linesBlockBottom(0, item.h));
    let y = 0;
    while (y + LINE <= item.h + 0.001) {
      guideRect(svg, 0, y, item.w, LINE, "#e4e4e7");
      const bandTop = y + LINE_PAD;
      const bandBottom = y + LINE_PAD + ROW;
      drawGuideLine(svg, 0, bandTop, item.w, bandTop, false);
      drawGuideLine(svg, 0, bandTop, 0, bandBottom, false);
      drawGuideLine(svg, item.w, bandTop, item.w, bandBottom, false);
      drawCalligraphyDash(svg, 0, item.w, bandBottom - CALLI_ABOVE_BASE);
      drawBandBaseline(svg, 0, item.w, bandBottom);
      y += LINE;
    }
  } else {
    let y = 0;
    while (y + ROW <= item.h + 0.001) {
      guideRect(svg, 0, y, item.w, ROW, "#e4e4e7");
      y += ROW + GAP;
    }
  }
  box.insertBefore(svg, box.firstChild);
}

export function blankSheetSVG(header, showLattice, day) {
  const ns = "http://www.w3.org/2000/svg";
  const svg = document.createElementNS(ns, "svg");
  svg.setAttribute("viewBox", `0 0 ${PAGE_W} ${PAGE_H}`);
  svg.setAttribute("class", "v2-sheet__bg");
  const bg = document.createElementNS(ns, "rect");
  bg.setAttribute("width", String(PAGE_W));
  bg.setAttribute("height", String(PAGE_H));
  bg.setAttribute("fill", "#ffffff");
  svg.appendChild(bg);
  if (showLattice === "grid") drawGrid(svg, day);
  else if (showLattice === "lines") drawLines(svg);
  else if (showLattice) drawLattice(svg);
  const text = document.createElementNS(ns, "text");
  text.setAttribute("x", String(MARGIN));
  text.setAttribute("y", "8.4");
  text.setAttribute("font-size", "2.4");
  text.setAttribute("font-family", "Raleway, sans-serif");
  text.textContent = header || "";
  svg.appendChild(text);
  return svg;
}

export function itemIsAnswer(kind) {
  return kind === "respuesta" || kind === "mat-respuesta" || kind === "dictado-respuesta" || kind === "foto";
}

export function itemIsRead(kind) {
  return kind === "unidad" || kind === "pregunta" || kind === "mat" || kind === "dictado" || kind === "titulo" || kind === "parrafo" || kind === "tabla" || kind === "multiplicacion" || kind === "division" || kind === "redondeo" || kind === "iframe";
}

export function placeItem(host, item, opts) {
  const box = document.createElement("div");
  box.className = "v2-item";
  box.dataset.item = item.id;
  box.dataset.kind = item.kind;
  const pageW = opts?.pageW || PAGE_W;
  const pageH = opts?.pageH || PAGE_H;
  box.style.left = `${(item.x / pageW) * 100}%`;
  box.style.top = `${(item.y / pageH) * 100}%`;
  box.style.width = `${(item.w / pageW) * 100}%`;
  box.style.height = `${(item.h / pageH) * 100}%`;
  if (item.kind === "blanco") box.classList.add("v2-item--blank");
  if (opts?.selected === item.id) box.classList.add("v2-item--on");
  if (item.kind === "iframe" && item.frame) {
    const frame = document.createElement("iframe");
    frame.className = "v2-item__frame";
    frame.src = item.frame;
    frame.title = item.text || "Documento";
    frame.referrerPolicy = "no-referrer-when-downgrade";
    box.appendChild(frame);
  } else if (item.svg) {
    const wrap = document.createElement("div");
    wrap.className = "v2-item__svg";
    wrap.innerHTML = item.svg;
    box.appendChild(wrap);
  } else if (item.text && item.kind !== "mat") {
    const p = document.createElement("p");
    p.className = "v2-item__text";
    p.textContent = item.text;
    const lines = opts?.lattice === "lines";
    p.style.overflow = lines ? "visible" : "hidden";
    if (lines) {
      box.style.overflow = "visible";
      p.style.position = "relative";
      p.style.top = "0.067em";
    }
    if (item.promptH > 0 && item.h > 0) {
      const textH = item.kind === "pregunta" ? item.promptH + (lines ? 0 : GAP) : item.promptH;
      p.style.height = `${(textH / item.h) * 100}%`;
    } else {
      p.style.height = "100%";
    }
    box.appendChild(p);
  }
  if (item.kind === "foto") {
    const img = document.createElement("img");
    img.className = "v2-item__photo";
    img.alt = "";
    if (opts?.photoUrl) img.src = opts.photoUrl;
    box.appendChild(img);
    if (opts?.onPhoto) {
      const input = document.createElement("input");
      input.type = "file";
      input.accept = "image/*";
      input.addEventListener("change", () => {
        if (input.files?.[0]) opts.onPhoto(item, input.files[0]);
      });
      box.appendChild(input);
    }
  }
  if (itemIsAnswer(item.kind) && item.kind !== "foto" && opts?.ink !== false) {
    const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    svg.setAttribute("class", "v2-item__ink");
    svg.setAttribute("viewBox", `0 0 ${item.w} ${item.h}`);
    svg.setAttribute("preserveAspectRatio", "none");
    if (opts?.svg) svg.innerHTML = innerSVG(opts.svg);
    box.appendChild(svg);
    if (opts?.draw) bindInk(svg, item, opts);
  }
  if (opts?.score != null && opts.score !== "") {
    const mark = document.createElement("button");
    mark.type = "button";
    mark.className = "v2-item__score";
    const n = Number(opts.score);
    mark.dataset.mark = n > 70 ? "ok" : n >= 50 ? "mid" : "bad";
    mark.textContent = String(opts.score);
    mark.title = "Ver por qué quedó esta nota";
    mark.setAttribute("aria-label", `Puntaje ${opts.score}. Ver la explicación`);
    mark.addEventListener("pointerdown", (event) => event.stopPropagation());
    mark.addEventListener("click", (event) => {
      event.preventDefault();
      event.stopPropagation();
      if (opts.onScore) opts.onScore(item);
    });
    box.appendChild(mark);
  }
  if (typeof opts?.onPick === "function") {
    box.addEventListener("click", (event) => {
      if (event.target instanceof Element && event.target.closest(".v2-item__score, input, button, a")) return;
      opts.onPick(item);
    });
  }
  host.appendChild(box);
  return box;
}

export function innerSVG(raw) {
  const text = String(raw || "");
  const start = text.indexOf(">");
  const end = text.lastIndexOf("</svg>");
  if (start < 0 || end < 0) return "";
  return text.slice(start + 1, end);
}

function unitHash(n) {
  const x = Math.sin(n * 12.9898) * 43758.5453;
  return x - Math.floor(x);
}

function sprayAt(svg, pt, width, color, seed) {
  const radius = Math.max(1.2, width * 8);
  const ns = "http://www.w3.org/2000/svg";
  for (let k = 0; k < 7; k += 1) {
    const n = seed + k * 3;
    const ang = unitHash(n + 1) * Math.PI * 2;
    const dist = radius * Math.sqrt(unitHash(n + 2));
    const dot = radius * (0.045 + 0.05 * unitHash(n + 3));
    const circle = document.createElementNS(ns, "circle");
    circle.setAttribute("cx", String(pt[0] + Math.cos(ang) * dist));
    circle.setAttribute("cy", String(pt[1] + Math.sin(ang) * dist));
    circle.setAttribute("r", String(Math.max(0.05, dot)));
    circle.setAttribute("fill", color);
    circle.setAttribute("fill-opacity", "0.42");
    circle.setAttribute("data-brush", "aspersor");
    svg.appendChild(circle);
  }
}

export function bindInk(svg, item, opts) {
  let drawing = false;
  let path = null;
  let points = [];
  let spraySeed = 1;
  const tool = () => (typeof opts.tool === "function" ? opts.tool() : opts.tool || "draw");
  const color = () => (typeof opts.color === "function" ? opts.color() : opts.color || "#0b0b0c");
  const width = () => (typeof opts.stroke === "function" ? opts.stroke() : opts.stroke || 0.17);
  const dash = () => (typeof opts.dash === "function" ? opts.dash() : Boolean(opts.dash));
  const brush = () => (typeof opts.brush === "function" ? opts.brush() : opts.brush || "grafito");
  const local = (event) => {
    const rect = svg.getBoundingClientRect();
    const x = ((event.clientX - rect.left) / rect.width) * item.w;
    const y = ((event.clientY - rect.top) / rect.height) * item.h;
    return [Math.max(0, Math.min(item.w, x)), Math.max(0, Math.min(item.h, y))];
  };
  svg.addEventListener("pointerdown", (event) => {
    const mode = tool();
    if (mode === "pan") return;
    event.preventDefault();
    drawing = true;
    svg.dataset.drawing = "1";
    svg.setPointerCapture(event.pointerId);
    points = [local(event)];
    if (mode === "erase") {
      eraseAt(svg, points[0], width() * 3);
      return;
    }
    const kind = brush();
    if (kind === "aspersor") {
      spraySeed += 17;
      sprayAt(svg, points[0], width(), color(), spraySeed);
      path = null;
      return;
    }
    path = document.createElementNS("http://www.w3.org/2000/svg", "path");
    path.setAttribute("fill", "none");
    path.setAttribute("stroke", color());
    path.setAttribute("data-brush", kind);
    const thick = kind === "pincel" ? width() * 1.8 : width();
    path.setAttribute("stroke-width", String(thick));
    path.setAttribute("stroke-linecap", kind === "pluma" ? "square" : "round");
    path.setAttribute("stroke-linejoin", kind === "pluma" ? "miter" : "round");
    if (kind === "pincel") path.setAttribute("stroke-opacity", "0.82");
    if (kind === "grafito") path.setAttribute("stroke-opacity", "0.9");
    if (dash()) path.setAttribute("stroke-dasharray", "1.2 0.8");
    path.setAttribute("d", `M ${points[0][0]} ${points[0][1]}`);
    svg.appendChild(path);
  });
  svg.addEventListener("pointermove", (event) => {
    if (!drawing) return;
    const pt = local(event);
    const last = points[points.length - 1];
    const dx = pt[0] - last[0];
    const dy = pt[1] - last[1];
    if (dx * dx + dy * dy < 0.0009) return;
    points.push(pt);
    if (tool() === "erase") {
      eraseAt(svg, pt, width() * 3);
      return;
    }
    if (brush() === "aspersor") {
      spraySeed += 17;
      sprayAt(svg, pt, width(), color(), spraySeed);
      return;
    }
    if (path) path.setAttribute("d", `${path.getAttribute("d")} L ${pt[0]} ${pt[1]}`);
  });
  const end = () => {
    if (!drawing) return;
    drawing = false;
    svg.dataset.drawing = "";
    path = null;
    if (!svg.isConnected) return;
    if (opts.draw) opts.draw(svg, item);
  };
  svg.addEventListener("pointerup", end);
  svg.addEventListener("pointercancel", end);
}

function eraseAt(svg, pt, radius) {
  for (const node of [...svg.querySelectorAll("path, circle")]) {
    if (node.tagName === "circle") {
      const dx = Number(node.getAttribute("cx")) - pt[0];
      const dy = Number(node.getAttribute("cy")) - pt[1];
      if (dx * dx + dy * dy <= radius * radius) node.remove();
      continue;
    }
    const d = node.getAttribute("d") || "";
    const nums = d.match(/-?\d*\.?\d+/g) || [];
    for (let i = 0; i + 1 < nums.length; i += 2) {
      const dx = Number(nums[i]) - pt[0];
      const dy = Number(nums[i + 1]) - pt[1];
      if (dx * dx + dy * dy <= radius * radius) {
        node.remove();
        break;
      }
    }
  }
}

export function svgFromInk(svg, item) {
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${item.w} ${item.h}">${svg.innerHTML}</svg>`;
}

export function svgPlain(svg) {
  const raw = String(svg || "");
  if (!raw) return "";
  const doc = new DOMParser().parseFromString(raw, "image/svg+xml");
  return [...doc.querySelectorAll("text")]
    .map((node) => node.textContent || "")
    .join(" ")
    .replace(/\s+/g, " ")
    .trim();
}

export async function cropItem(sheetEl, item) {
  const box = sheetEl?.querySelector?.(`[data-item="${CSS.escape(item.id)}"]`);
  const ink = box?.querySelector(".v2-item__ink");
  return cropInk(ink, item);
}

export async function cropSVG(svgText, item) {
  const host = document.createElement("div");
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("class", "v2-item__ink");
  svg.setAttribute("viewBox", `0 0 ${item.w} ${item.h}`);
  svg.innerHTML = innerSVG(svgText);
  host.append(svg);
  return cropInk(svg, item);
}

export const REVIEW_PX_PER_MM = 12;
const REVIEW_PNG_MAX_BYTES = 2500000;
const REVIEW_PX_PER_MM_MIN = 8;

async function rasterInk(ink, item, scale) {
  const canvas = document.createElement("canvas");
  canvas.width = Math.max(1, Math.round(item.w * scale));
  canvas.height = Math.max(1, Math.round(item.h * scale));
  const ctx = canvas.getContext("2d");
  ctx.fillStyle = "#ffffff";
  ctx.fillRect(0, 0, canvas.width, canvas.height);
  if (ink) {
    const xml = new XMLSerializer().serializeToString(ink);
    const url = URL.createObjectURL(new Blob([xml], { type: "image/svg+xml" }));
    const img = await loadImage(url);
    ctx.drawImage(img, 0, 0, canvas.width, canvas.height);
    URL.revokeObjectURL(url);
  }
  return canvas;
}

function canvasBlob(canvas, type, quality) {
  return new Promise((resolve) => canvas.toBlob(resolve, type, quality));
}

async function cropInk(ink, item) {
  let canvas = null;
  let blob = null;
  for (let scale = REVIEW_PX_PER_MM; scale >= REVIEW_PX_PER_MM_MIN; scale -= 1) {
    canvas = await rasterInk(ink, item, scale);
    blob = await canvasBlob(canvas, "image/png");
    if (!blob || blob.size <= REVIEW_PNG_MAX_BYTES) return blob;
  }
  if (canvas) {
    const jpeg = await canvasBlob(canvas, "image/jpeg", 0.92);
    if (jpeg && jpeg.size <= REVIEW_PNG_MAX_BYTES) return jpeg;
  }
  return blob;
}

function loadImage(url) {
  return new Promise((resolve, reject) => {
    const img = new Image();
    img.onload = () => resolve(img);
    img.onerror = reject;
    img.src = url;
  });
}

export function pairItems(items, item) {
  if (!item?.pairId) return [item];
  const pair = items.find((row) => row.id === item.pairId);
  return pair ? [item, pair] : [item];
}

function boxInside(inner, outer) {
  return inner.x >= outer.x - 0.05
    && inner.y >= outer.y - 0.05
    && inner.x + inner.w <= outer.x + outer.w + 0.05
    && inner.y + inner.h <= outer.y + outer.h + 0.05;
}

export function nestPairs(items) {
  for (const item of items || []) {
    if (!itemIsAnswer(item.kind) || item.kind === "foto" || item.kind === "mat-respuesta" || !item.pairId) continue;
    const parent = items.find((row) => row.id === item.pairId);
    if (!parent || parent.kind === "mat") continue;
    if (!boxInside(item, parent)) {
      const x = Math.min(parent.x, item.x);
      const y = Math.min(parent.y, item.y);
      const right = Math.max(parent.x + parent.w, item.x + item.w);
      const bottom = Math.max(parent.y + parent.h, item.y + item.h);
      if (!(parent.promptH > 0)) parent.promptH = parent.h;
      parent.x = x;
      parent.y = y;
      parent.w = right - x;
      parent.h = bottom - y;
    } else if (!(parent.promptH > 0) && item.y > parent.y) {
      parent.promptH = item.y - parent.y;
    }
  }
  return items;
}

export function paintOrder(items) {
  const parents = [];
  const answers = [];
  for (const item of items || []) {
    if (itemIsAnswer(item.kind) && item.kind !== "foto") answers.push(item);
    else parents.push(item);
  }
  return parents.concat(answers);
}

export function splitParagraphs(text) {
  return String(text || "")
    .split(/\n\s*\n/)
    .map((part) => part.trim())
    .filter(Boolean);
}

export function snapModuleY(y, lattice) {
  if (lattice === "lines") {
    const n = Math.round((y - CONTENT_Y) / LINE);
    return CONTENT_Y + Math.max(0, n) * LINE;
  }
  const step = ROW + GAP;
  const n = Math.round((y - MARGIN) / step);
  return MARGIN + Math.max(0, n) * step;
}

export function moduleHeight(rows, lattice) {
  const n = Math.max(1, rows);
  if (lattice === "lines") return n * LINE;
  return n * ROW + (n - 1) * GAP;
}

export function snapGrid(n) {
  const i = Math.round((n - MARGIN) / CELL);
  return MARGIN + Math.max(0, i) * CELL;
}

export function snapGridSize(n) {
  return Math.max(CELL, Math.round(n / CELL) * CELL);
}

export function snapModuleBox(item, lattice) {
  if (lattice === "grid") {
    item.x = snapGrid(item.x);
    item.y = snapGrid(item.y);
    item.w = snapGridSize(item.w);
    item.h = snapGridSize(item.h);
    return;
  }
  if (lattice === "lines") {
    item.y = snapModuleY(item.y, "lines");
    const rows = Math.max(1, Math.round(item.h / LINE));
    item.h = moduleHeight(rows, "lines");
    return;
  }
  item.y = snapModuleY(item.y);
  const rows = Math.max(1, Math.round((item.h + GAP) / (ROW + GAP)));
  item.h = moduleHeight(rows);
}

export function snapSheetItems(items, lattice) {
  for (const item of items || []) snapModuleBox(item, lattice);
  for (const item of items || []) {
    if (!itemIsAnswer(item.kind) || item.kind === "foto" || !item.pairId) continue;
    const parent = items.find((row) => row.id === item.pairId);
    if (!parent) continue;
    if (lattice !== "grid") {
      const gap = lattice === "lines" ? 0 : GAP;
      if (parent.promptH > 0) {
        const rows = lattice === "lines"
          ? Math.max(1, Math.round(parent.promptH / LINE))
          : Math.max(1, Math.round((parent.promptH + GAP) / (ROW + GAP)));
        parent.promptH = moduleHeight(rows, lattice);
      }
      item.x = parent.x;
      item.w = parent.w;
      item.y = parent.y + (parent.promptH || 0) + gap;
      parent.h = (parent.promptH || 0) + gap + item.h;
      item.x = Math.min(Math.max(parent.x, item.x), parent.x + parent.w - item.w);
      item.y = Math.min(Math.max(parent.y, item.y), parent.y + parent.h - item.h);
    }
  }
}

export { PAGE_W, PAGE_H, MARGIN, CONTENT_Y, ROW, GAP, CELL, LINE };
