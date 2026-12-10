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
const INK_SIMPLIFY_EPS = 0.08;
const INK_FILL_EPS = 0.1;
const HOMEWORK_LAYER_IDS = ["original"];
function emptyHomeworkLayers() {
  return { original: [] };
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
function homeworkInkAllowed(x, y) {
  return Number.isFinite(x) && Number.isFinite(y) && x >= 0 && y >= 0 && x <= HOMEWORK_PAGE_W && y <= HOMEWORK_PAGE_H;
}
function clipStroke(points) {
  if (!points || points.length < 2) return [];
  return [points];
}
function fmtCoord(value) {
  const rounded = Math.round(Number(value) * 100) / 100;
  if (!Number.isFinite(rounded) || Object.is(rounded, -0)) return "0";
  return String(rounded);
}
function simplifyPoints(points, eps = INK_SIMPLIFY_EPS) {
  if (!points || points.length <= 2 || !(eps > 0)) return points ? points.slice() : [];
  const minStep = eps * 0.8;
  const minSq = minStep * minStep;
  const filtered = [points[0]];
  let last = points[0];
  for (let i = 1; i < points.length - 1; i += 1) {
    const pt = points[i];
    const dx = pt.x - last.x;
    const dy = pt.y - last.y;
    if (dx * dx + dy * dy >= minSq) {
      filtered.push(pt);
      last = pt;
    }
  }
  filtered.push(points[points.length - 1]);
  const m = filtered.length;
  if (m <= 2) return filtered;
  const keep = new Uint8Array(m);
  keep[0] = 1;
  keep[m - 1] = 1;
  const epsSq = eps * eps;
  const stack = [[0, m - 1]];
  while (stack.length) {
    const [lo, hi] = stack.pop();
    if (hi - lo <= 1) continue;
    const ax = filtered[lo].x;
    const ay = filtered[lo].y;
    const dx = filtered[hi].x - ax;
    const dy = filtered[hi].y - ay;
    const lenSq = dx * dx + dy * dy;
    let bestIdx = -1;
    let bestDistSq = -1;
    for (let i = lo + 1; i < hi; i += 1) {
      const px = filtered[i].x;
      const py = filtered[i].y;
      let dSq;
      if (lenSq <= 1e-12) {
        const ex = px - ax;
        const ey = py - ay;
        dSq = ex * ex + ey * ey;
      } else {
        let t = ((px - ax) * dx + (py - ay) * dy) / lenSq;
        if (t < 0) t = 0;
        else if (t > 1) t = 1;
        const ex = px - (ax + t * dx);
        const ey = py - (ay + t * dy);
        dSq = ex * ex + ey * ey;
      }
      if (dSq > bestDistSq) {
        bestDistSq = dSq;
        bestIdx = i;
      }
    }
    if (bestIdx >= 0 && bestDistSq > epsSq) {
      keep[bestIdx] = 1;
      stack.push([lo, bestIdx], [bestIdx, hi]);
    }
  }
  const out = [];
  for (let i = 0; i < m; i += 1) {
    if (keep[i]) out.push(filtered[i]);
  }
  return out;
}
function pathFromPoints(points) {
  let d = "";
  for (let i = 0; i < points.length; i += 1) {
    d += `${i === 0 ? "M" : "L"}${fmtCoord(points[i].x)} ${fmtCoord(points[i].y)}`;
  }
  return d;
}
function smoothD(points) {
  if (points.length < 3) return pathFromPoints(points);
  let d = `M${fmtCoord(points[0].x)} ${fmtCoord(points[0].y)}`;
  for (let i = 1; i < points.length - 1; i += 1) {
    const p = points[i];
    const n = points[i + 1];
    d += `Q${fmtCoord(p.x)} ${fmtCoord(p.y)} ${fmtCoord((p.x + n.x) / 2)} ${fmtCoord((p.y + n.y) / 2)}`;
  }
  const last = points[points.length - 1];
  return `${d}L${fmtCoord(last.x)} ${fmtCoord(last.y)}`;
}
function unitHash(n) {
  const x = Math.sin(n * 127.1 + 311.7) * 43758.5453;
  return x - Math.floor(x);
}
function resamplePoints(points, step) {
  if (!points || points.length < 2) return points ? points.map((point) => ({ x: point.x, y: point.y })) : [];
  const gap = Math.max(step, 0.05);
  const out = [{ x: points[0].x, y: points[0].y }];
  let prev = points[0];
  let remain = 0;
  for (let i = 1; i < points.length; i += 1) {
    const dx = points[i].x - prev.x;
    const dy = points[i].y - prev.y;
    const dist = Math.hypot(dx, dy);
    if (dist < 1e-6) continue;
    const ux = dx / dist;
    const uy = dy / dist;
    let walked = gap - remain;
    while (walked <= dist) {
      out.push({ x: prev.x + ux * walked, y: prev.y + uy * walked });
      walked += gap;
    }
    remain = dist - (walked - gap);
    prev = points[i];
  }
  const last = points[points.length - 1];
  const tail = out[out.length - 1];
  if (Math.hypot(last.x - tail.x, last.y - tail.y) > 0.02) out.push({ x: last.x, y: last.y });
  return out;
}
function normalsOf(points) {
  return points.map((point, i) => {
    const a = points[Math.max(0, i - 1)];
    const b = points[Math.min(points.length - 1, i + 1)];
    const dx = b.x - a.x;
    const dy = b.y - a.y;
    const len = Math.hypot(dx, dy) || 1;
    return { x: -dy / len, y: dx / len, theta: Math.atan2(dy, dx) };
  });
}
function loadsOf(points) {
  const raw = points.map((point, i) => {
    const prev = points[Math.max(0, i - 1)];
    const next = points[Math.min(points.length - 1, i + 1)];
    const speed = Math.hypot(next.x - prev.x, next.y - prev.y);
    return Math.max(0.22, Math.min(1, 1.15 / (0.45 + speed)));
  });
  return raw.map((value, i) => {
    const a = raw[Math.max(0, i - 1)];
    const b = raw[Math.min(raw.length - 1, i + 1)];
    return (a + value + b) / 3;
  });
}
function ribbonD(points, radii) {
  if (points.length < 2) return "";
  const left = [];
  const right = [];
  for (let i = 0; i < points.length; i += 1) {
    const a = points[Math.max(0, i - 1)];
    const b = points[Math.min(points.length - 1, i + 1)];
    let dx = b.x - a.x;
    let dy = b.y - a.y;
    const len = Math.hypot(dx, dy) || 1;
    dx /= len;
    dy /= len;
    const r = Math.max(0.04, radii[i] || 0);
    left.push({ x: points[i].x - dy * r, y: points[i].y + dx * r });
    right.push({ x: points[i].x + dy * r, y: points[i].y - dx * r });
  }
  const fmt = (point) => `${point.x.toFixed(2)} ${point.y.toFixed(2)}`;
  let d = `M ${fmt(left[0])}`;
  for (let i = 1; i < left.length; i += 1) d += ` L ${fmt(left[i])}`;
  for (let i = right.length - 1; i >= 0; i -= 1) d += ` L ${fmt(right[i])}`;
  return `${d} Z`;
}
function circleD(cx, cy, r) {
  const x1 = (cx - r).toFixed(2);
  const x2 = (cx + r).toFixed(2);
  const y = cy.toFixed(2);
  const rad = Math.max(r, 0.05).toFixed(2);
  return `M ${x1} ${y} A ${rad} ${rad} 0 1 0 ${x2} ${y} A ${rad} ${rad} 0 1 0 ${x1} ${y} Z`;
}
function filled(d, color, opacity, stamp) {
  return { d, fill: color, stroke: "none", width: 0, opacity, stamp };
}
function graphiteShapes(points, width, color) {
  const samples = resamplePoints(points, Math.max(0.35, width * 1.4));
  const load = loadsOf(samples);
  const norms = normalsOf(samples);
  return [0, 1, 2].map((strand) => {
    const shifted = samples.map((point, i) => {
      const wobble = (unitHash(i * 13 + strand * 97) - 0.5) * width * (1.6 - load[i]);
      return { x: point.x + norms[i].x * wobble, y: point.y + norms[i].y * wobble };
    });
    const radii = load.map((value) => width * (0.28 + 0.45 * value) * (strand === 1 ? 0.7 : 1));
    return filled(ribbonD(shifted, radii), color, 0.38, strand > 0);
  }).filter((shape) => shape.d);
}
function sprayShapes(points, width, color) {
  const radius = Math.max(1.2, width * 8);
  const anchors = [];
  let last = null;
  for (const point of points) {
    if (anchors.length >= 240) break;
    const moved = last ? Math.hypot(point.x - last.x, point.y - last.y) : radius;
    if (!last || moved >= radius * 0.5 || moved < 0.2) {
      anchors.push(point);
      if (moved >= 0.2) last = point;
    }
  }
  const shapes = [];
  let n = 0;
  for (const point of anchors) {
    for (let k = 0; k < 7 && shapes.length < 1600; k += 1) {
      const ang = unitHash(n + 1) * Math.PI * 2;
      const dist = radius * Math.sqrt(unitHash(n + 2));
      const dot = radius * (0.045 + 0.05 * unitHash(n + 3));
      shapes.push(filled(
        circleD(point.x + Math.cos(ang) * dist, point.y + Math.sin(ang) * dist, dot),
        color,
        0.42,
        shapes.length > 0,
      ));
      n += 3;
    }
  }
  return shapes;
}
function brushRibbon(points, width, color) {
  const size = Math.max(0.45, width * 3.5);
  const samples = resamplePoints(points, Math.max(0.3, size * 0.25));
  const load = loadsOf(samples);
  const norms = normalsOf(samples);
  const total = Math.max(1, samples.length - 1);
  return [-1, 0, 1].map((strand) => {
    const shifted = samples.map((point, i) => ({
      x: point.x + norms[i].x * strand * size * 0.22,
      y: point.y + norms[i].y * strand * size * 0.22,
    }));
    const radii = load.map((value, i) => {
      const t = i / total;
      const taper = Math.min(1, t / 0.12, (1 - t) / 0.18);
      return size * (0.25 + 0.75 * value) * taper * (strand === 0 ? 1 : 0.45);
    });
    return filled(ribbonD(shifted, radii), color, strand === 0 ? 0.8 : 0.35, strand !== 0);
  }).filter((shape) => shape.d);
}
function penRibbon(points, width, color) {
  const nib = (40 * Math.PI) / 180;
  const samples = resamplePoints(points, Math.max(0.25, width));
  const norms = normalsOf(samples);
  const long = Math.max(0.45, width * 3.4);
  const short = Math.max(0.12, width * 0.4);
  const radii = norms.map((norm) => long * Math.abs(Math.sin(norm.theta - nib)) + short * Math.abs(Math.cos(norm.theta - nib)));
  if (radii.length) {
    radii[0] *= 0.35;
    radii[radii.length - 1] *= 0.35;
  }
  const d = ribbonD(samples, radii);
  return d ? [filled(d, color, 1, false)] : [];
}
function brushShapes(path) {
  if (path.baked && path.d) {
    return [{
      d: path.d,
      fill: path.fill || "none",
      stroke: path.stroke || "none",
      width: path.width || 0,
      opacity: strokeOpacity(path.opacity),
      stamp: false,
    }];
  }
  const raw = path.points && path.points.length ? path.points : pointsFromPath(path.d || "");
  if (!raw.length) return [];
  const points = raw.length === 1 ? [raw[0], { x: raw[0].x + 0.02, y: raw[0].y }] : raw;
  const width = Number(path.width) > 0 ? Number(path.width) : INK_WIDTH;
  const color = strokeColor(path.color);
  return [{
    d: pathFromPoints(points),
    draw: smoothD(points),
    fill: "none",
    stroke: color,
    width,
    opacity: strokeOpacity(path.opacity),
    stamp: false,
  }];
}
function spineAttr(points) {
  return (points || []).map((point) => `${point.x.toFixed(2)},${point.y.toFixed(2)}`).join(" ");
}
function shapeMarkup(shape, path) {
  const mark = shape.stamp
    ? ` data-stamp="1"`
    : "";
  const theme = path.theme === "dark" ? "dark" : "light";
  const region = path.region ? ` data-region="${String(path.region).replace(/"/g, "")}"` : "";
  const strokeId = /^s[a-z0-9]{8,40}$/.test(path.strokeId || "") ? ` data-stroke="${path.strokeId}"` : "";
  const fillOpacity = shape.fill === "none" ? 1 : shape.opacity;
  if (shape.fill !== "none" && shape.stroke === "none" && !shape.stamp) {
    const alpha = fillOpacity < 1 ? ` fill-opacity="${fillOpacity}"` : "";
    return `<path d="${shape.d}" fill="${shape.fill}"${alpha} stroke="none" data-theme="${theme}"${region}${strokeId}/>`;
  }
  const strokeOpacityValue = shape.stroke === "none" ? 1 : shape.opacity;
  return `<path d="${shape.d}" fill="${shape.fill}" fill-opacity="${fillOpacity}" stroke="${shape.stroke}" stroke-opacity="${strokeOpacityValue}" stroke-width="${shape.width || 0}" stroke-linecap="round" stroke-linejoin="round" data-theme="${theme}"${region}${strokeId}${mark}/>`;
}
function inkSvgFromLayers(layers) {
  const groups = HOMEWORK_LAYER_IDS.map((id) => {
    const body = layers[id].flatMap((path) => brushShapes(path).map((shape) => shapeMarkup(shape, path))).join("");
    return `<g data-layer="${id}">${body}</g>`;
  }).join("");
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${HOMEWORK_PAGE_W} ${HOMEWORK_PAGE_H}">${groups}</svg>`;
}
const INK_FLIP_FILTER = `<defs><filter id="hs-ink-flip" color-interpolation-filters="sRGB"><feColorMatrix type="matrix" values="-1 0 0 0 1 0 -1 0 0 1 0 0 -1 0 1 0 0 0 1 0"/><feColorMatrix type="hueRotate" values="180"/></filter></defs>`;

function inkForLightPaper(inner) {
  if (!inner.includes('data-theme="dark"')) return inner;
  return inner.replace(/<path\b([^>]*?)\/>/gi, (full, attrs) => {
    if (!/data-theme="dark"/.test(attrs) || /\bfilter=/.test(attrs)) return full;
    return `<path${attrs} filter="url(#hs-ink-flip)"/>`;
  });
}

function printSvgDocument(backgroundSvg, inkSvg) {
  const background = String(backgroundSvg || "");
  const ink = String(inkSvg || "");
  const inner = ink.replace(/^[\s\S]*?<svg\b[^>]*>/i, "").replace(/<\/svg>\s*$/i, "");
  const painted = inkForLightPaper(inner);
  let sheet = /<\/svg>\s*$/i.test(background)
    ? background.replace(/<\/svg>\s*$/i, `${painted}</svg>`)
    : background;
  if (painted !== inner && /<svg\b/i.test(sheet)) {
    sheet = sheet.replace(/<svg\b[^>]*>/i, (open) => `${open}${INK_FLIP_FILTER}`);
  }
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
  const re = /<g\b[^>]*\bdata-layer="[^"]*"[^>]*>([\s\S]*?)<\/g>/gi;
  const all = [];
  let match;
  while ((match = re.exec(svg))) all.push(...pathsFromInk(`<svg>${match[1] ?? ""}</svg>`));
  layers.original = all;
  return layers;
}
function spineFromAttr(raw) {
  if (!raw) return [];
  const out = [];
  for (const pair of raw.split(" ")) {
    const [xs, ys] = pair.split(",");
    const x = Number(xs);
    const y = Number(ys);
    if (Number.isFinite(x) && Number.isFinite(y)) out.push({ x, y });
  }
  return out;
}
function pathsFromInk(svg) {
  const out = [];
  const re = /<path\b([^>]*)\/?>/gi;
  let match;
  while (match = re.exec(svg)) {
    const attrs = match[1] ?? "";
    const brush = /data-brush="(grafito|aspersor|pincel|pluma)"/.exec(attrs)?.[1] || "";
    const spine = spineFromAttr(/data-spine="([^"]+)"/.exec(attrs)?.[1]);
    const marked = Number(/data-width="([^"]+)"/.exec(attrs)?.[1]);
    const stroked = Number(/(?:\sstroke-width|^stroke-width)="([^"]+)"/.exec(` ${attrs}`)?.[1]);
    const width = Number.isFinite(marked) && marked > 0 ? marked : (Number.isFinite(stroked) ? stroked : INK_WIDTH);
    const strokeValue = /(?:\sstroke|^stroke)="([^"]+)"/.exec(` ${attrs}`)?.[1];
    const fillValue = /(?:\sfill|^fill)="([^"]+)"/.exec(` ${attrs}`)?.[1];
    const color = strokeColor(strokeValue && strokeValue !== "none" ? strokeValue : fillValue);
    const fill = fillValue || "none";
    const opacity = strokeOpacity((fill !== "none"
      ? /(?:\sfill-opacity|^fill-opacity)="([^"]+)"/
      : /(?:\sstroke-opacity|^stroke-opacity)="([^"]+)"/).exec(` ${attrs}`)?.[1]);
    const theme = /data-theme="dark"/.test(attrs) ? "dark" : "light";
    const region = /data-region="([^"]*)"/.exec(attrs)?.[1] || "";
    const strokeId = /data-stroke="(s[a-z0-9]{8,40})"/.exec(attrs)?.[1] || "";
    if (/data-stamp="1"/.test(attrs) && brush && spine.length >= 2) continue;
    if (brush && spine.length >= 2) {
      const reduced = spine.length > 40 ? simplifyPoints(spine, INK_SIMPLIFY_EPS) : spine;
      out.push({ d: pathFromPoints(reduced), width, color, opacity, brush, points: reduced, theme, region, strokeId });
      continue;
    }
    const d = /(?:\sd|^d)="([^"]+)"/.exec(` ${attrs}`)?.[1] ?? "";
    if (!d) continue;
    const drawn = d.includes(".") ? d : d.replace(/(\d),(\d{2})(?=\s|[ML]|$)/g, "$1.$2");
    const points = pointsFromPath(drawn);
    const stroke = strokeValue || "none";
    if (fill !== "none" || /[ZA]/i.test(d)) {
      const ring = /^#[0-9a-f]{3}([0-9a-f]{3})?$/i.test(fill) && stroke === "none" && /^\s*M[^MA-Za-z]*(L[^MA-Za-z]*)*Z?\s*$/.test(d);
      const reduced = ring && points.length > 3 ? simplifyPoints(points, INK_FILL_EPS) : points;
      const keep = ring && reduced.length >= 3 && reduced !== points;
      out.push({
        d: keep ? `${pathFromPoints(reduced)}Z` : d,
        width: Number.isFinite(stroked) ? stroked : 0,
        color,
        opacity,
        fill,
        stroke,
        points: keep ? reduced : points,
        baked: true,
        theme,
        region,
        strokeId,
      });
      continue;
    }
    if (!/^[ML0-9\s.,-]+$/.test(drawn) || points.length < 2) continue;
    const inkWidth = Number.isFinite(width) && width > 0 ? width : INK_WIDTH;
    const reduced = points.length > 40 ? simplifyPoints(points, INK_SIMPLIFY_EPS) : points;
    out.push({ d: reduced === points ? drawn : pathFromPoints(reduced), width: inkWidth, color, opacity, points: reduced, theme, region, strokeId });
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
    for (const run of clipStroke(simplifyPoints(state.drawing, INK_SIMPLIFY_EPS), columns)) {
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
  brushShapes,
  pathFromPoints,
  pathsFromInk,
  simplifyPoints,
  smoothD,
  showCurriculumHomework
};
