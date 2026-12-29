import { shellReady } from "/js/app.js?v=4";
if (!(await shellReady)) await new Promise(() => {});
import { apiSend } from "/js/lib/api.js";
import { refreshAuthSession } from "/js/lib/auth.js";
import { apiFail, requireService } from "/js/lib/productGate.js";
import { setBanner } from "/js/lib/page-loader.js";
import { blankSheetSVG, itemIsAnswer, itemIsRead, moduleHeight, nestPairs, PAGE_H, PAGE_W, paintOrder, placeItem, sheetLattice, snapModuleBox, snapSheetItems } from "/js/lib/v2-sheet.js?v=28";

const CONTENT_Y = 14;
const MARGIN = 6;
const FROM_DAY = 56;
const LAST_DAY = 200;
const FIRST_WEEK = Math.ceil(FROM_DAY / 5);
const LAST_WEEK = Math.ceil(LAST_DAY / 5);
const LEVELS = [
  ["1er-grado", "1er grado"],
  ["2do-grado", "2do grado"],
  ["3er-grado", "3er grado"],
  ["4to-grado", "4to grado"],
  ["5to-grado", "5to grado"],
  ["6to-grado", "6to grado"],
  ["dt1", "DT1"],
];
const SUBJECTS = [
  ["bib", "Biblia"],
  ["len", "Lenguaje"],
  ["ide", "Identidad"],
  ["cie", "Ciencias"],
  ["mat", "Matemática"],
  ["eng", "Inglés"],
  ["ia", "IA"],
];
const ADD_KINDS = [
  ["titulo", "Título"],
  ["parrafo", "Párrafo"],
  ["blanco", "Blanco"],
  ["pregunta", "Pregunta"],
  ["dictado", "Dictado"],
  ["foto", "Foto"],
  ["tabla", "Tabla de multiplicar"],
  ["multiplicacion", "Multiplicación"],
  ["division", "División"],
  ["redondeo", "Redondeo"],
];
const HANDLES = ["nw", "n", "ne", "e", "se", "s", "sw", "w"];

function linesLatticeDay(day, section) {
  if (!section || section === "mat") return false;
  if (day === 59 || day === 60) return section === "bib";
  return day >= 61;
}

function linesOpenDay(day, section) {
  if (day === 60 && section === "bib") return true;
  return day >= 61 && section && section !== "mat";
}

const root = document.querySelector("[data-v2-creador]");
const banner = root.querySelector("[data-banner]");
const gate = root.querySelector("[data-gate]");
const tools = root.querySelector("[data-tools]");
const stage = root.querySelector("[data-stage]");
const sheetEl = root.querySelector("[data-sheet]");
const preview = root.querySelector("[data-preview]");
const tray = root.querySelector("[data-layers-tray]");
const layersList = root.querySelector("[data-layers-list]");
const editRail = root.querySelector("[data-edit-rail]");
const dataTray = root.querySelector("[data-frag-data]");
const dataFields = root.querySelector("[data-frag-fields]");
const addModal = root.querySelector("[data-add-modal]");
const collapseTools = root.querySelector("[data-collapse=tools]");
const collapseLayers = root.querySelector("[data-collapse=layers]");
const collapseRail = root.querySelector("[data-collapse=rail]");
const collapseData = root.querySelector("[data-collapse=data]");
const RAIL_W = "calc((var(--button-size) * 1.5) + (var(--rail-gap) * 3) + var(--border-width))";
const MODAL_W = "var(--modal-width)";
const COLLAPSED_W = "calc(var(--icon-size) * 1.25)";
const state = {
  id: "",
  title: "Clase nueva",
  level: "3er-grado",
  section: "len",
  week: 12,
  planDay: 56,
  sheet: 1,
  selected: "",
  mode: "sheet",
  tool: "edit",
  showRects: true,
  zoom: 1,
  panX: 0,
  panY: 0,
  objective: "",
  sheets: [{ index: 1, kind: "clase", header: "3er.12.56.len.1.1", lattice: "rows" }],
  items: [],
  pendingMeta: [],
  wantLines: false,
};

await requireService("homescool", { requireSubscription: true });
await refreshAuthSession();
if (gate) gate.remove();
setBanner(banner, "Elige la clase, añade fragmentos y colócalos en la hoja.");
tools.hidden = false;
stage.hidden = false;
tray.hidden = false;
editRail.hidden = false;
collapseTools.hidden = false;
collapseLayers.hidden = false;
collapseRail.hidden = false;
collapseData.hidden = true;
fillTools();
bind();
paintRail();
paint();
layoutBars();
openFromURL();

function weekOf(day) {
  return Math.ceil(day / 5);
}

function daysOf(week) {
  const start = Math.max(FROM_DAY, (week - 1) * 5 + 1);
  const end = Math.min(LAST_DAY, week * 5);
  const days = [];
  for (let day = start; day <= end; day += 1) days.push(day);
  return days;
}

function fillSelect(select, rows, value) {
  select.replaceChildren();
  for (const [id, label] of rows) {
    const option = document.createElement("option");
    option.value = String(id);
    option.textContent = label;
    if (String(id) === String(value)) option.selected = true;
    select.append(option);
  }
}

function fillTools() {
  fillSelect(tools.querySelector("[name=level]"), LEVELS, state.level);
  const weeks = [];
  for (let week = FIRST_WEEK; week <= LAST_WEEK; week += 1) weeks.push([week, `Semana ${week}`]);
  fillSelect(tools.querySelector("[name=week]"), weeks, state.week);
  fillSelect(tools.querySelector("[name=planDay]"), daysOf(state.week).map((day) => [day, `Día ${day}`]), state.planDay);
  fillSelect(tools.querySelector("[name=section]"), SUBJECTS, state.section);
  const lattices = [];
  if (state.section === "mat") lattices.push(["grid", "Reticular"]);
  else if (linesOpenDay(state.planDay, state.section)) lattices.push(["lines", "Líneas"]);
  else {
    lattices.push(["rows", "Filas"], ["grid", "Reticular"]);
    if (linesLatticeDay(state.planDay, state.section)) lattices.push(["lines", "Líneas"]);
  }
  fillSelect(tools.querySelector("[name=lattice]"), lattices, lattice());
  tools.querySelector("[name=title]").value = state.title;
  tools.querySelector("[name=objective]").value = state.objective;
}

function openFromURL() {
  const q = new URLSearchParams(location.search);
  const day = Number(q.get("planDay"));
  const section = String(q.get("section") || "").trim();
  if (!(day >= FROM_DAY && day <= LAST_DAY) || !section) {
    void loadObjective();
    return;
  }
  state.planDay = day;
  state.section = section;
  state.week = weekOf(day);
  state.wantLines = linesOpenDay(day, section) || (q.get("lattice") === "lines" && linesLatticeDay(day, section));
  fillTools();
  void generate();
}

function bind() {
  tools.querySelector("[name=title]").addEventListener("input", (event) => { state.title = event.target.value; });
  tools.querySelector("[name=level]").addEventListener("change", (event) => {
    state.level = event.target.value;
    if (state.level !== "3er-grado") setBanner(banner, "Las hojas publicadas de este creador empiezan en 3er grado, día 56.");
  });
  tools.querySelector("[name=week]").addEventListener("change", (event) => {
    state.week = Number(event.target.value) || FIRST_WEEK;
    const days = daysOf(state.week);
    state.planDay = days.includes(state.planDay) ? state.planDay : days[0];
    state.wantLines = linesOpenDay(state.planDay, state.section) || (state.wantLines && linesLatticeDay(state.planDay, state.section));
    fillTools();
    void generate();
  });
  tools.querySelector("[name=planDay]").addEventListener("change", (event) => {
    state.planDay = Number(event.target.value) || FROM_DAY;
    state.week = weekOf(state.planDay);
    state.wantLines = linesOpenDay(state.planDay, state.section) || (state.wantLines && linesLatticeDay(state.planDay, state.section));
    fillTools();
    void generate();
  });
  tools.querySelector("[name=section]").addEventListener("change", (event) => {
    state.section = event.target.value;
    state.wantLines = linesOpenDay(state.planDay, state.section) || (state.wantLines && linesLatticeDay(state.planDay, state.section));
    void generate();
  });
  tools.querySelector("[name=sheet]").addEventListener("change", (event) => {
    state.sheet = Number(event.target.value) || 1;
    state.selected = "";
    fillTools();
    paint();
  });
  tools.querySelector("[name=lattice]").addEventListener("change", (event) => {
    const next = event.target.value;
    if (next === "lines" && linesLatticeDay(state.planDay, state.section)) {
      state.wantLines = true;
      void generate();
      return;
    }
    if (lattice() === "lines") {
      if (linesOpenDay(state.planDay, state.section)) return;
      state.wantLines = false;
      void generate();
      return;
    }
    const page = state.sheets.find((row) => row.index === state.sheet);
    if (page) page.lattice = next === "grid" ? "grid" : "rows";
    snapSheetItems(pageItems(), lattice());
    paint();
  });
  tools.querySelector("[data-upload-json]").addEventListener("click", () => tools.querySelector("[data-class-json]").click());
  tools.querySelector("[data-download-json]").addEventListener("click", () => void downloadClassJSON());
  tools.querySelector("[data-copy-llm]").addEventListener("click", () => void copyClassLLMDocs());
  tools.querySelector("[data-class-json]").addEventListener("change", (event) => {
    const file = event.target.files?.[0];
    event.target.value = "";
    if (file) void uploadClassJSON(file);
  });
  addModal.querySelector("[data-add-close]").addEventListener("click", () => { addModal.hidden = true; });
  addModal.querySelector("[data-add-meta]").addEventListener("click", addPendingMeta);
  stage.addEventListener("wheel", onWheel, { passive: false });
  stage.addEventListener("pointerdown", onPanStart);
  collapseTools.addEventListener("click", () => toggleCollapse(tools, collapseTools, "Plegar datos de la clase", "Mostrar datos de la clase"));
  collapseLayers.addEventListener("click", () => {
    toggleCollapse(tray, collapseLayers, "Plegar fragmentos", "Mostrar fragmentos");
    paintRail();
    paintLayers();
  });
  collapseRail.addEventListener("click", () => toggleCollapse(editRail, collapseRail, "Plegar edición", "Mostrar edición"));
  collapseData.addEventListener("click", () => toggleCollapse(dataTray, collapseData, "Plegar datos del fragmento", "Mostrar datos del fragmento"));
  window.addEventListener("resize", () => fitSheetFont());
  const menu = document.querySelector(".site-menu");
  if (menu) new MutationObserver(() => layoutBars()).observe(menu, { attributes: true, attributeFilter: ["hidden"] });
}

function joinLeft(parts) {
  return parts.length === 1 ? parts[0] : `calc(${parts.join(" + ")})`;
}

function barOpen(panel) {
  return !panel.hidden;
}

function barCollapsed(panel) {
  return panel.dataset.collapsed === "true";
}

function barWidth(panel, openW) {
  return barCollapsed(panel) ? COLLAPSED_W : openW;
}

function showDataTray(on) {
  dataTray.hidden = !on;
  collapseData.hidden = !on;
}

function layoutBars() {
  const parts = [RAIL_W];
  if (document.querySelector(".site-menu:not([hidden])")) parts.push(MODAL_W);
  tools.style.left = joinLeft(parts);
  if (barOpen(tools)) parts.push(barWidth(tools, MODAL_W));
  collapseTools.style.left = joinLeft(parts);
  tray.style.left = joinLeft(parts);
  if (barOpen(tray)) parts.push(barWidth(tray, MODAL_W));
  collapseLayers.style.left = joinLeft(parts);
  editRail.style.left = joinLeft(parts);
  if (barOpen(editRail)) parts.push(barWidth(editRail, RAIL_W));
  collapseRail.style.left = joinLeft(parts);
  dataTray.style.left = joinLeft(parts);
  if (barOpen(dataTray)) parts.push(barWidth(dataTray, MODAL_W));
  collapseData.style.left = joinLeft(parts);
  const main = document.querySelector("main");
  if (main) main.style.marginLeft = joinLeft(parts);
}

function setCollapsed(panel, button, collapsed, closeLabel, openLabel) {
  panel.dataset.collapsed = collapsed ? "true" : "false";
  button.setAttribute("aria-expanded", String(!collapsed));
  button.setAttribute("aria-label", collapsed ? openLabel : closeLabel);
  button.querySelector(".material-symbols-outlined").textContent = collapsed ? "chevron_right" : "chevron_left";
}

function toggleCollapse(panel, button, closeLabel, openLabel) {
  setCollapsed(panel, button, !barCollapsed(panel), closeLabel, openLabel);
  layoutBars();
}

function railButton(title, onClick, icon, pressed) {
  const button = document.createElement("button");
  button.type = "button";
  button.title = title;
  button.setAttribute("aria-label", title);
  const mark = document.createElement("span");
  mark.className = "material-symbols-outlined";
  mark.setAttribute("aria-hidden", "true");
  mark.textContent = icon;
  button.append(mark);
  if (pressed !== undefined) button.setAttribute("aria-pressed", String(pressed));
  button.addEventListener("click", onClick);
  return button;
}

function paintRail() {
  const railLabel = editRail.querySelector(".v2-bar-label");
  editRail.replaceChildren(
    ...(railLabel ? [railLabel] : []),
    railButton("Añadir", openAddModal, "add"),
    railButton("Fragmentos", () => {
      toggleCollapse(tray, collapseLayers, "Plegar fragmentos", "Mostrar fragmentos");
      paintRail();
      paintLayers();
    }, "layers", !barCollapsed(tray)),
    railButton("Mover", () => {
      state.tool = state.tool === "pan" ? "edit" : "pan";
      paintRail();
      paint();
    }, "pan_tool", state.tool === "pan"),
    railButton(state.showRects ? "Ocultar rectángulos de fragmentos" : "Mostrar rectángulos de fragmentos", () => {
      state.showRects = !state.showRects;
      paintRail();
      paint();
    }, state.showRects ? "crop_free" : "hide_image", state.showRects),
    railButton("Clase inmersiva", () => setMode("class"), "auto_stories", state.mode === "class"),
    railButton("Par inmersivo", () => setMode("pair"), "vertical_split", state.mode === "pair"),
    railButton("Actividad inmersiva", () => setMode("activity"), "quiz", state.mode === "activity"),
    railButton("Hoja", () => setMode("sheet"), "description", state.mode === "sheet"),
    railButton("Subir JSON", () => tools.querySelector("[data-class-json]").click(), "upload_file"),
    railButton("Bajar JSON", () => void downloadClassJSON(), "download"),
    railButton("Copiar doc para LLM", () => void copyClassLLMDocs(), "content_copy"),
    railButton("Guardar borrador", () => void save(false), "save"),
    railButton("Publicar", () => void save(true), "publish"),
  );
}

function setMode(mode) {
  state.mode = mode;
  paintRail();
  paint();
}

function openAddModal() {
  const host = addModal.querySelector("[data-add-kinds]");
  host.replaceChildren();
  for (const [kind, label] of ADD_KINDS) {
    const button = document.createElement("button");
    button.type = "button";
    button.textContent = label;
    button.addEventListener("click", () => {
      addItem(kind);
      addModal.hidden = true;
    });
    host.append(button);
  }
  paintPendingMeta();
  addModal.hidden = false;
}

function addPendingMeta() {
  const key = addModal.querySelector("[name=metaKey]").value.trim();
  const value = addModal.querySelector("[name=metaValue]").value.trim();
  if (!key) return;
  state.pendingMeta.push({ key, value });
  addModal.querySelector("[name=metaKey]").value = "";
  addModal.querySelector("[name=metaValue]").value = "";
  paintPendingMeta();
}

function paintPendingMeta() {
  const list = addModal.querySelector("[data-add-meta-list]");
  list.replaceChildren();
  for (const row of state.pendingMeta) {
    const p = document.createElement("p");
    p.textContent = `${row.key}: ${row.value}`;
    list.append(p);
  }
}

function nextId() {
  return `i${Date.now().toString(36)}${state.items.length + 1}`;
}

function centerBox(w, h) {
  return {
    x: Math.max(MARGIN, (PAGE_W - w) / 2),
    y: Math.max(CONTENT_Y, (PAGE_H - h) / 2),
    w,
    h,
  };
}

function addItem(kind) {
  const meta = state.pendingMeta.slice();
  state.pendingMeta = [];
  const id = nextId();
  if (kind === "pregunta" || kind === "dictado" || kind === "multiplicacion" || kind === "division" || kind === "redondeo") {
    const promptH = kind === "dictado" ? moduleHeight(6, lattice()) : moduleHeight(4, lattice());
    const answerH = kind === "dictado" ? moduleHeight(20, lattice()) : moduleHeight(kind === "pregunta" ? 4 : 2, lattice());
    const gap = lattice() === "lines" || lattice() === "grid" ? 0 : 1;
    const w = kind === "dictado" ? 200 : 90;
    const box = centerBox(w, promptH + gap + answerH);
    snapModuleBox(box, lattice());
    const prompt = {
      id, kind: kind === "pregunta" ? "pregunta" : kind, sheet: state.sheet,
      ...box, h: promptH + gap + answerH, promptH, text: kind, read: true, pairId: `${id}-r`,
      questionType: "", objective: state.objective, hint: "", meta,
    };
    const answerKind = kind === "dictado" ? "dictado-respuesta" : "respuesta";
    state.items.push(prompt, {
      id: prompt.pairId, kind: answerKind, sheet: state.sheet,
      x: box.x, y: box.y + promptH + gap, w, h: answerH, pairId: prompt.id,
    });
    state.selected = prompt.id;
  } else {
    const w = kind === "foto" || kind === "tabla" ? 120 : 90;
    const h = kind === "blanco" || kind === "foto" || kind === "tabla" ? 28 : 16;
    const box = centerBox(w, h);
    snapModuleBox(box, lattice());
    state.items.push({
      id, kind, sheet: state.sheet, ...box,
      text: kind === "blanco" ? "" : kind,
      read: kind !== "foto",
      meta,
    });
    state.selected = id;
  }
  state.mode = "sheet";
  showDataTray(true);
  paintRail();
  paint();
}

async function loadObjective() {
  state.objective = "";
  try {
    const res = await fetch(`/eoschool/requirements/curriculum/day-sheets/d${state.planDay}.mppe-day.json`);
    if (res.ok) {
      const doc = await res.json();
      const row = (doc.sections || []).find((section) => section.id === state.section);
      state.objective = row?.learning || row?.objective || "";
    }
  } catch (e) {}
  tools.querySelector("[name=objective]").value = state.objective;
}

async function generate() {
  await loadObjective();
  if (state.level !== "3er-grado") return;
  const docs = await fetch("/api/v1/docs");
  if (!docs.ok) {
    apiFail("No se pudo leer la documentación viva.");
    return;
  }
  const payload = { planDay: state.planDay, section: state.section };
  if (state.wantLines && linesLatticeDay(state.planDay, state.section)) payload.lattice = "lines";
  const res = await apiSend("/eoschool/curriculum/homework-v2/generate", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  });
  if (res.status !== 200) {
    apiFail(res.data?.message || "No se generó la clase.");
    return;
  }
  loadSheet(res.data.sheet);
}

async function uploadClassJSON(file) {
  const docs = await fetch("/api/v1/docs");
  if (!docs.ok) {
    apiFail("No se pudo leer la documentación viva.");
    return;
  }
  let body;
  try {
    body = JSON.parse(await file.text());
  } catch (e) {
    apiFail("El archivo no es JSON.");
    return;
  }
  const res = await apiSend("/eoschool/curriculum/homework-v2/from-json", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (res.status !== 200) {
    apiFail(res.data?.message || "No se generó la clase desde el JSON.");
    return;
  }
  if (res.data.sheet?.planDay) {
    state.planDay = res.data.sheet.planDay;
    state.week = weekOf(state.planDay);
  }
  if (res.data.sheet?.section) state.section = res.data.sheet.section;
  if (res.data.objective) state.objective = res.data.objective;
  else await loadObjective();
  loadSheet(res.data.sheet);
  if (res.data.objective) {
    state.objective = res.data.objective;
    tools.querySelector("[name=objective]").value = state.objective;
  }
  setBanner(banner, "Clase generada desde el JSON.");
}

async function downloadClassJSON() {
  const docs = await fetch("/api/v1/docs");
  if (!docs.ok) {
    apiFail("No se pudo leer la documentación viva.");
    return;
  }
  const level = LEVELS.find(([id]) => id === state.level)?.[1] || "3er grado";
  const res = await apiSend("/eoschool/curriculum/homework-v2/class-json", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      id: state.id, title: state.title, level, section: state.section,
      planDay: state.planDay, published: false, sheets: state.sheets, items: nestPairs(state.items),
    }),
  });
  if (res.status !== 200 || !res.data?.format) {
    apiFail(res.data?.message || "No se pudo bajar el JSON de la clase.");
    return;
  }
  if (state.objective && !res.data.objective) res.data.objective = state.objective;
  const blob = new Blob([`${JSON.stringify(res.data, null, 2)}\n`], { type: "application/json" });
  const link = document.createElement("a");
  link.href = URL.createObjectURL(blob);
  link.download = `d${state.planDay}-${state.section}-clase.json`;
  link.click();
  URL.revokeObjectURL(link.href);
  setBanner(banner, "JSON de la clase bajado.");
}

async function copyClassLLMDocs() {
  const docs = await fetch("/api/v1/docs");
  if (!docs.ok) {
    apiFail("No se pudo leer la documentación viva.");
    return;
  }
  const catalog = await docs.json();
  const text = catalog?.payloadSchema?.homeworkV2?.llm || catalog?.payloadSchema?.homeworkV2?.classJson?.llm || "";
  if (!text) {
    apiFail("La documentación viva no trae el texto para el LLM.");
    return;
  }
  try {
    await navigator.clipboard.writeText(text);
  } catch (e) {
    apiFail("No se pudo copiar la documentación.");
    return;
  }
  setBanner(banner, "Documentación para LLM copiada.");
}

function loadSheet(sheet) {
  state.id = sheet.id || "";
  state.title = sheet.title || "Clase nueva";
  state.section = sheet.section || state.section;
  state.planDay = sheet.planDay || state.planDay;
  state.week = weekOf(state.planDay);
  state.sheets = sheet.sheets || state.sheets;
  state.items = nestPairs(sheet.items || []);
  for (const page of state.sheets) {
    page.lattice = sheetLattice(state.section, page.lattice);
    snapSheetItems(state.items.filter((item) => item.sheet === page.index), page.lattice);
  }
  state.sheet = state.sheets[0]?.index || 1;
  state.selected = "";
  state.mode = "sheet";
  fillTools();
  tools.querySelector("[name=title]").value = state.title;
  paint();
}

async function save(publish) {
  const docs = await fetch("/api/v1/docs");
  if (!docs.ok) {
    apiFail("No se pudo leer la documentación viva.");
    return;
  }
  const level = LEVELS.find(([id]) => id === state.level)?.[1] || "3er grado";
  const res = await apiSend("/eoschool/curriculum/homework-v2/sheet", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      id: state.id, title: state.title, level, section: state.section,
      planDay: state.planDay, published: false, sheets: state.sheets, items: nestPairs(state.items),
    }),
  });
  if (res.status !== 200) {
    apiFail(res.data?.message || "No se guardó la clase.");
    return;
  }
  state.id = res.data.sheet.id;
  setBanner(banner, "Borrador guardado.");
  if (!publish) return;
  const pub = await apiSend("/eoschool/curriculum/homework-v2/publish", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ id: state.id }),
  });
  if (pub.status !== 200) apiFail(pub.data?.message || "No se publicó.");
  else setBanner(banner, "Clase publicada en el marketplace.");
}

function paintSheets() {
  const select = tools.querySelector("[name=sheet]");
  const current = state.sheets.some((row) => row.index === state.sheet) ? state.sheet : (state.sheets[0]?.index || 1);
  state.sheet = current;
  select.replaceChildren();
  for (const page of state.sheets) {
    const option = document.createElement("option");
    option.value = String(page.index);
    option.textContent = `Hoja ${page.index} · ${page.kind || "hoja"}`;
    if (page.index === state.sheet) option.selected = true;
    select.append(option);
  }
}

function applyView() {
  sheetEl.style.transform = `translate(${state.panX}px, ${state.panY}px) scale(${state.zoom})`;
}

function onWheel(event) {
  if (window.matchMedia("(max-width: 47.999rem)").matches) return;
  event.preventDefault();
  const next = state.zoom + (event.deltaY < 0 ? 0.1 : -0.1);
  state.zoom = Math.max(0.4, Math.min(3, Math.round(next * 10) / 10));
  applyView();
}

function onPanStart(event) {
  if (state.tool !== "pan" || state.mode !== "sheet") return;
  event.preventDefault();
  const startX = event.clientX - state.panX;
  const startY = event.clientY - state.panY;
  const move = (ev) => {
    state.panX = ev.clientX - startX;
    state.panY = ev.clientY - startY;
    applyView();
  };
  const up = () => {
    window.removeEventListener("pointermove", move);
    window.removeEventListener("pointerup", up);
  };
  window.addEventListener("pointermove", move);
  window.addEventListener("pointerup", up);
}

function pageItems() {
  return state.items.filter((row) => row.sheet === state.sheet);
}

function selectedItem() {
  return state.items.find((row) => row.id === state.selected) || null;
}

function selectItem(id, cycle) {
  const item = state.items.find((row) => row.id === id);
  if (cycle && item && state.selected === id && item.pairId) state.selected = item.pairId;
  else state.selected = id;
  showDataTray(Boolean(state.selected));
  paint();
}

function paint() {
  paintSheets();
  applyView();
  stage.dataset.tool = state.tool;
  stage.dataset.rects = state.showRects ? "on" : "off";
  const sheetOn = state.mode === "sheet";
  sheetEl.hidden = !sheetOn;
  preview.hidden = sheetOn;
  if (!sheetOn) {
    paintPreview();
    paintLayers();
    paintData();
    layoutBars();
    return;
  }
  const page = state.sheets.find((row) => row.index === state.sheet) || state.sheets[0];
  for (const item of pageItems()) snapModuleBox(item, lattice());
  sheetEl.replaceChildren();
  sheetEl.dataset.lattice = lattice();
  fitSheetFont();
  sheetEl.appendChild(blankSheetSVG(page?.header || "", lattice(), state.planDay));
  const selected = selectedItem();
  const pair = selected ? (parentOf(selected) || pairOf(selected)) : null;
  for (const item of paintOrder(pageItems())) {
    const box = placeItem(sheetEl, item, { selected: state.selected, ink: false, lattice: lattice() });
    if (pair && item.id === pair.id) box.classList.add("v2-item--pair");
    box.addEventListener("pointerdown", (event) => onItemDown(event, item));
    box.addEventListener("click", (event) => onItemClick(event, item));
    if (item.id === state.selected && state.tool !== "pan") paintHandles(box, item);
  }
  paintLayers();
  paintData();
  layoutBars();
}

function paintPreview() {
  preview.replaceChildren();
  const reads = pageItems().filter((item) => itemIsRead(item.kind) || item.kind === "unidad");
  const asks = pageItems().filter((item) => itemIsAnswer(item.kind) && item.kind !== "foto");
  if (state.mode === "class" || state.mode === "pair") {
    for (const item of reads) {
      const p = document.createElement("p");
      p.textContent = item.text || item.kind;
      preview.append(p);
    }
  }
  if (state.mode === "activity" || state.mode === "pair") {
    for (const item of asks) {
      const p = document.createElement("p");
      const prompt = state.items.find((row) => row.id === item.pairId);
      p.textContent = prompt?.text || item.kind;
      preview.append(p);
    }
  }
}

function paintHandles(box, item) {
  for (const name of HANDLES) {
    const handle = document.createElement("button");
    handle.type = "button";
    handle.className = `v2-handle v2-handle--${name}`;
    handle.setAttribute("aria-label", `Redimensionar ${name}`);
    handle.addEventListener("pointerdown", (event) => onResizeDown(event, item, name));
    box.append(handle);
  }
}

function sheetPoint(event) {
  const rect = sheetEl.getBoundingClientRect();
  return {
    x: ((event.clientX - rect.left) / rect.width) * PAGE_W,
    y: ((event.clientY - rect.top) / rect.height) * PAGE_H,
  };
}

function pairOf(item) {
  if (!item?.pairId) return null;
  return state.items.find((row) => row.id === item.pairId) || null;
}

function parentOf(item) {
  if (!item || !itemIsAnswer(item.kind) || item.kind === "foto") return null;
  return pairOf(item);
}

function lattice() {
  const page = state.sheets.find((row) => row.index === state.sheet) || state.sheets[0];
  return sheetLattice(state.section, page?.lattice);
}

function fitSheetFont() {
  const width = sheetEl.clientWidth;
  if (!(width > 0)) return;
  const root = parseFloat(getComputedStyle(document.documentElement).fontSize) || 16;
  const mm = width / PAGE_W;
  const type = lattice() === "lines" ? 4 : 3;
  const step = lattice() === "grid" ? 3 : lattice() === "lines" ? 6 : 4;
  sheetEl.style.fontSize = `${(type * mm) / root}rem`;
  sheetEl.style.lineHeight = `${(step * mm) / root}rem`;
}

function clampItem(item) {
  item.w = Math.max(8, item.w);
  item.h = Math.max(6, item.h);
  snapModuleBox(item, lattice());
  item.x = Math.min(Math.max(MARGIN, item.x), PAGE_W - MARGIN - item.w);
  item.y = Math.min(Math.max(CONTENT_Y, item.y), PAGE_H - MARGIN - item.h);
  snapModuleBox(item, lattice());
}

function containAnswer(parent, answer) {
  if (!parent || !answer) return;
  answer.w = Math.min(Math.max(8, answer.w), parent.w);
  answer.h = Math.min(Math.max(6, answer.h), parent.h);
  answer.x = Math.min(Math.max(parent.x, answer.x), parent.x + parent.w - answer.w);
  answer.y = Math.min(Math.max(parent.y, answer.y), parent.y + parent.h - answer.h);
}

let dragMoved = false;
let freshSelect = false;

function onItemClick(event, item) {
  if (state.tool === "pan" || event.target.closest(".v2-handle") || dragMoved || freshSelect) {
    freshSelect = false;
    return;
  }
  if (state.selected === item.id && item.pairId) selectItem(item.id, true);
}

function onItemDown(event, item) {
  if (state.tool === "pan") return;
  if (event.target.closest(".v2-handle")) return;
  event.preventDefault();
  event.stopPropagation();
  dragMoved = false;
  freshSelect = state.selected !== item.id;
  if (freshSelect) selectItem(item.id, false);
  const current = selectedItem();
  if (!current) return;
  const start = sheetPoint(event);
  const ox = current.x;
  const oy = current.y;
  const answer = parentOf(current) ? null : pairOf(current);
  const ax = answer?.x;
  const ay = answer?.y;
  const move = (ev) => {
    dragMoved = true;
    const now = sheetPoint(ev);
    current.x = ox + (now.x - start.x);
    current.y = oy + (now.y - start.y);
    if (parentOf(current)) {
      containAnswer(parentOf(current), current);
      snapModuleBox(current, lattice());
      containAnswer(parentOf(current), current);
    } else {
      clampItem(current);
      if (answer && itemIsAnswer(answer.kind)) {
        answer.x = ax + (current.x - ox);
        answer.y = ay + (current.y - oy);
        snapModuleBox(answer, lattice());
        containAnswer(current, answer);
      }
    }
    paint();
  };
  const up = () => {
    window.removeEventListener("pointermove", move);
    window.removeEventListener("pointerup", up);
  };
  window.addEventListener("pointermove", move);
  window.addEventListener("pointerup", up);
}

function onResizeDown(event, item, handle) {
  if (state.tool === "pan") return;
  event.preventDefault();
  event.stopPropagation();
  state.selected = item.id;
  const start = sheetPoint(event);
  const box = { x: item.x, y: item.y, w: item.w, h: item.h };
  const move = (ev) => {
    const now = sheetPoint(ev);
    const dx = now.x - start.x;
    const dy = now.y - start.y;
    item.x = box.x;
    item.y = box.y;
    item.w = box.w;
    item.h = box.h;
    if (handle.includes("e")) item.w = box.w + dx;
    if (handle.includes("s")) item.h = box.h + dy;
    if (handle.includes("w")) {
      item.x = box.x + dx;
      item.w = box.w - dx;
    }
    if (handle.includes("n")) {
      item.y = box.y + dy;
      item.h = box.h - dy;
    }
    const parent = parentOf(item);
    if (parent) {
      containAnswer(parent, item);
      snapModuleBox(item, lattice());
      containAnswer(parent, item);
    } else {
      clampItem(item);
      const answer = pairOf(item);
      if (answer && itemIsAnswer(answer.kind)) {
        snapModuleBox(answer, lattice());
        containAnswer(item, answer);
      }
    }
    paint();
  };
  const up = () => {
    window.removeEventListener("pointermove", move);
    window.removeEventListener("pointerup", up);
  };
  window.addEventListener("pointermove", move);
  window.addEventListener("pointerup", up);
}

function paintLayers() {
  layersList.replaceChildren();
  const items = pageItems();
  const nested = new Set();
  for (const item of items) {
    if (itemIsAnswer(item.kind) && item.kind !== "foto" && item.pairId) nested.add(item.id);
  }
  for (const item of items) {
    if (nested.has(item.id)) continue;
    appendLayer(item, false);
    const answer = pairOf(item);
    if (answer && nested.has(answer.id) && answer.sheet === item.sheet) appendLayer(answer, true);
  }
}

function appendLayer(item, sub) {
  const row = document.createElement("button");
  row.type = "button";
  if (sub) row.className = "v2-layers__sub";
  row.textContent = `${item.kind} · ${item.id}`;
  if (item.id === state.selected) row.setAttribute("aria-current", "true");
  row.addEventListener("click", () => selectItem(item.id, false));
  layersList.appendChild(row);
}

function field(label, value, onInput, multiline) {
  const wrap = document.createElement("label");
  wrap.textContent = label;
  const input = document.createElement(multiline ? "textarea" : "input");
  input.value = value || "";
  input.addEventListener("input", () => onInput(input.value));
  wrap.append(input);
  return wrap;
}

function paintData() {
  const item = selectedItem();
  showDataTray(Boolean(item));
  dataFields.replaceChildren();
  if (!item) return;
  const title = document.createElement("h2");
  title.className = "v2-layers__title";
  title.textContent = item.kind;
  dataFields.append(title);
  dataFields.append(field("Texto", item.text, (value) => { item.text = value; paintSheetText(item); }, true));
  if (item.kind === "pregunta" || item.kind === "mat" || item.kind === "multiplicacion" || item.kind === "division" || item.kind === "redondeo") {
    const type = document.createElement("label");
    type.textContent = "Tipo de pregunta";
    const select = document.createElement("select");
    for (const kind of ["", "identificacion", "si-no", "frase-corta", "evidencia", "recomendacion"]) {
      const option = document.createElement("option");
      option.value = kind;
      option.textContent = kind || "Sin tipo";
      if ((item.questionType || "") === kind) option.selected = true;
      select.append(option);
    }
    select.addEventListener("change", () => { item.questionType = select.value; });
    type.append(select);
    dataFields.append(type);
    dataFields.append(field("Objetivo de aprendizaje", item.objective, (value) => { item.objective = value; }, true));
    dataFields.append(field("Pista de respuesta", item.hint, (value) => { item.hint = value; }, true));
  }
  const metaTitle = document.createElement("p");
  metaTitle.textContent = "Campos extra";
  dataFields.append(metaTitle);
  item.meta = item.meta || [];
  item.meta.forEach((row, index) => {
    dataFields.append(field(row.key || `Campo ${index + 1}`, row.value, (value) => { row.value = value; }));
  });
  const add = document.createElement("button");
  add.type = "button";
  add.textContent = "Añadir campo";
  add.addEventListener("click", () => {
    item.meta.push({ key: `campo${item.meta.length + 1}`, value: "" });
    paintData();
  });
  dataFields.append(add);
}

function paintSheetText(item) {
  const box = sheetEl.querySelector(`[data-item="${CSS.escape(item.id)}"] .v2-item__text`);
  if (box) box.textContent = item.text || "";
}
