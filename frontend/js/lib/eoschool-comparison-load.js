import { showErrorModal } from "./error-modal.js";
import { pageLoaderNode } from "./page-loader.js";
import { apiSend } from "./api.js";
import { clasesPath } from "./routes.js?v=2";
import { loadComparisonArea } from "./eoschool-grade3-compare.js?v=7";

const AREAS = new Set(["len", "mat", "cie", "ide", "eng"]);
const SVG_NS = "http://www.w3.org/2000/svg";
const ENGLISH_SOURCES = [
  {
    href: "https://www.curriculumnacional.cl/614/w3-propertyvalue-52064.html",
    title: "MINEDUC Chile, propuesta curricular de Inglés, 3.º básico",
    note: "Objetivos de aprendizaje EN03 OA 01 a OA 14 y actitudes. Programa de LatAm elegido para contrastar Inglés.",
  },
  {
    href: "https://educagob.educacionfpydeportes.gob.es/curriculo/curriculo-lomloe/menu-curriculos-basicos/ed-primaria/areas/lengua-extranjera/criterios-evaluacion-segundo-ciclo.html",
    title: "LOMLOE, Lengua Extranjera, Educación Primaria, segundo ciclo",
    note: "Real Decreto 157/2022. Criterios de evaluación de 3.º y 4.º de Primaria.",
  },
];

function compareView(compare) {
  return compare.querySelector('input[name="gaps-pick"]') ? "gaps" : "standards";
}

function activeArea(compare) {
  const view = compareView(compare);
  const checked = compare.querySelector(`input[name="${view}-pick"]:checked`);
  const id = checked?.id || "";
  let area = "";
  if (id.startsWith(`${view}-area-`)) area = id.slice(`${view}-area-`.length);
  else if (id.startsWith(`${view}-topic-`)) area = id.slice(`${view}-topic-`.length).split("-")[0];
  else if (id.startsWith(`${view}-row-`)) area = id.slice(`${view}-row-`.length).split("-")[0];
  return AREAS.has(area) ? area : "";
}

function englishCss(view, topicId, rowIds) {
  const area = `${view}-area-eng`;
  const rules = [
    `#${area}:checked ~ .standards-body .standards-panel[data-area="eng"]{display:flex}`,
    `#${area}:checked ~ .standards-tree label[for="${area}"]{color:var(--color-bg);background:var(--color-text);border-color:var(--color-text)}`,
  ];
  if (topicId) {
    rules.push(
      `#${topicId}:checked ~ .standards-body .standards-panel[data-area="eng"]{display:flex}`,
      `#${topicId}:checked ~ .standards-body .standards-unit:not([data-topic="${topicId.slice(`${view}-topic-`.length)}"]){display:none}`,
      `#${topicId}:checked ~ .standards-tree label[for="${topicId}"]{color:var(--color-bg);background:var(--color-text);border-color:var(--color-text)}`,
    );
  }
  for (const rowId of rowIds || []) {
    const topic = rowId.replace(`${view}-row-`, "").split("-").slice(0, 2).join("-");
    rules.push(
      `#${rowId}:checked ~ .standards-body .standards-panel[data-area="eng"]{display:flex}`,
      `#${rowId}:checked ~ .standards-body .standards-unit:not([data-topic="${topic}"]){display:none}`,
      `#${rowId}:checked ~ .standards-body .standards-row:not([data-row="${rowId.slice(`${view}-row-`.length)}"]){display:none}`,
      `#${rowId}:checked ~ .standards-tree label[for="${rowId}"]{color:var(--color-bg);background:var(--color-text);border-color:var(--color-text)}`,
    );
  }
  return rules.join("");
}

function addPick(compare, view, id) {
  if (document.getElementById(id)) return document.getElementById(id);
  const radio = document.createElement("input");
  radio.className = "standards-pick";
  radio.type = "radio";
  radio.name = `${view}-pick`;
  radio.id = id;
  const tree = compare.querySelector(".standards-tree");
  if (tree) compare.insertBefore(radio, tree);
  else compare.append(radio);
  return radio;
}

function twist() {
  const mark = document.createElement("span");
  mark.className = "material-symbols-outlined standards-tree__twist";
  mark.setAttribute("aria-hidden", "true");
  mark.textContent = "chevron_right";
  return mark;
}

function treeLabel(htmlFor, text, leaf) {
  const label = document.createElement("label");
  label.className = leaf ? "standards-tree__label standards-tree__leaf" : "standards-tree__label";
  label.htmlFor = htmlFor;
  label.textContent = text;
  return label;
}

function englishBranch() {
  const branch = document.createElement("details");
  branch.className = "standards-tree__branch";
  const summary = document.createElement("summary");
  summary.className = "standards-tree__summary";
  summary.append(twist(), treeLabel("standards-area-eng", "Inglés"));
  branch.append(summary);
  return branch;
}

function fillEnglishTree(compare, view, data) {
  const tree = compare.querySelector(".standards-tree");
  const branch = [...(tree?.querySelectorAll(":scope > .standards-tree__branch") || [])]
    .find((item) => item.querySelector(":scope > .standards-tree__summary label")?.htmlFor === `${view}-area-eng`);
  if (!branch || branch.dataset.englishReady === "1") return;
  const style = compare.querySelector("style");
  for (const group of data.groups || []) {
    const topicId = `${view}-topic-${group.id}`;
    addPick(compare, view, topicId);
    const topic = document.createElement("details");
    topic.className = "standards-tree__branch";
    const summary = document.createElement("summary");
    summary.className = "standards-tree__summary";
    summary.append(twist(), treeLabel(topicId, group.title || ""));
    topic.append(summary);
    const leaves = document.createElement("div");
    leaves.className = "standards-tree__leaves";
    const rowIds = [];
    for (const row of group.rows || []) {
      const rowId = `${view}-row-${row.id}`;
      addPick(compare, view, rowId);
      rowIds.push(rowId);
      leaves.append(treeLabel(rowId, row.learning || "", true));
    }
    topic.append(leaves);
    branch.append(topic);
    if (style) style.append(englishCss(view, topicId, rowIds));
  }
  branch.dataset.englishReady = "1";
}

function ensureEnglishSources(compare) {
  const list = compare.querySelector(".standards-sources ul");
  if (!list || list.querySelector("[data-eng-source]")) return;
  for (const source of ENGLISH_SOURCES) {
    const item = document.createElement("li");
    item.dataset.engSource = "";
    const link = document.createElement("a");
    link.href = source.href;
    link.rel = "noopener noreferrer";
    link.textContent = source.title;
    const note = document.createElement("span");
    note.textContent = source.note;
    item.append(link, note);
    list.append(item);
  }
}

export function ensureEnglishCompare() {
  for (const compare of document.querySelectorAll(".standards-compare")) {
    const view = compareView(compare);
    if (!compare.querySelector(`#${view}-area-eng`)) {
      addPick(compare, view, `${view}-area-eng`);
      const style = compare.querySelector("style");
      if (style) style.append(englishCss(view));
      const tree = compare.querySelector(".standards-tree");
      if (tree && !tree.querySelector(`label[for="${view}-area-eng"]`)) {
        const branch = englishBranch();
        branch.querySelector("label").htmlFor = `${view}-area-eng`;
        tree.append(branch);
      }
      const main = compare.querySelector(".standards-main");
      if (main && !main.querySelector('.standards-panel[data-area="eng"]')) {
        const panel = document.createElement("section");
        panel.className = "standards-panel";
        panel.dataset.area = "eng";
        panel.setAttribute("aria-label", "Inglés");
        main.append(panel);
      }
      ensureEnglishSources(compare);
    }
    if (compare.dataset.englishTree !== "1") {
      compare.dataset.englishTree = "1";
      void loadComparisonArea("eng").then((data) => fillEnglishTree(compare, view, data)).catch(() => {
        delete compare.dataset.englishTree;
      });
    }
  }
}

function placeCard(place) {
  const card = document.createElement("article");
  card.className = `product-dash__card standards-card${place.best ? " standards-card--best" : ""}`;
  const title = document.createElement("p");
  title.className = "standards-card__place";
  title.textContent = place.title || "";
  card.append(title);
  if (place.code) {
    const code = document.createElement("a");
    code.className = "standards-card__code";
    code.href = place.href || "#";
    if (String(place.href || "").startsWith("http")) code.rel = "noopener noreferrer";
    code.textContent = place.code;
    card.append(code);
  }
  const text = document.createElement("p");
  text.className = "standards-card__text";
  text.textContent = place.text || "";
  card.append(text);
  if (place.fitLabel) {
    const fit = document.createElement("span");
    fit.className = `standards-fit standards-fit--${place.fit || ""}`;
    fit.textContent = place.fitLabel;
    card.append(fit);
  }
  const stars = document.createElement("p");
  stars.className = "standards-stars";
  const count = Number(place.stars) || 0;
  stars.setAttribute("aria-label", place.best ? `${count} de 5. La mejor de la fila.` : `${count} de 5.`);
  for (let slot = 0; slot < 5; slot += 1) {
    const star = document.createElement("span");
    star.className = `material-symbols-outlined standards-star${slot < count ? " standards-star--on" : ""}`;
    star.setAttribute("aria-hidden", "true");
    star.textContent = "star";
    stars.append(star);
  }
  card.append(stars);
  return card;
}

function iconButton(name, label) {
  const button = document.createElement("button");
  button.type = "button";
  button.title = label;
  button.setAttribute("aria-label", label);
  const mark = document.createElement("span");
  mark.className = "material-symbols-outlined";
  mark.setAttribute("aria-hidden", "true");
  mark.textContent = name;
  button.append(mark);
  return button;
}

function lessonCard(lesson) {
  const card = document.createElement("article");
  card.className = "product-dash__card standards-card standards-card--class";
  const title = document.createElement("p");
  title.className = "standards-card__place";
  title.textContent = "Clase";
  card.append(title);
  if (!lesson) {
    const empty = document.createElement("p");
    empty.className = "standards-card__text";
    empty.textContent = "Este aprendizaje no está en una clase del plan.";
    card.append(empty);
    return card;
  }
  const where = document.createElement("p");
  where.className = "standards-card__code";
  where.textContent = `Día ${lesson.planDay}${lesson.label ? ` · ${lesson.label}` : ""}`;
  card.append(where);
  if (lesson.tema) {
    const tema = document.createElement("p");
    tema.className = "standards-card__text";
    tema.textContent = lesson.tema;
    card.append(tema);
  }
  if (lesson.topic) {
    const topic = document.createElement("p");
    topic.className = "standards-card__note";
    topic.textContent = lesson.topic;
    card.append(topic);
  }
  const activities = Array.isArray(lesson.activities) ? lesson.activities.filter(Boolean) : [];
  if (activities.length) {
    const list = document.createElement("ul");
    list.className = "standards-card__list";
    for (const line of activities) {
      const item = document.createElement("li");
      item.textContent = line;
      list.append(item);
    }
    card.append(list);
  }
  if (lesson.canDo) {
    const can = document.createElement("p");
    can.className = "standards-card__note";
    can.textContent = lesson.canDo;
    card.append(can);
  }
  if (lesson.hasSheet) {
    const preview = document.createElement("button");
    preview.type = "button";
    preview.className = "standards-card__preview";
    preview.textContent = "Ver la hoja";
    preview.addEventListener("click", () => openSheet(lesson));
    card.append(preview);
  } else {
    const missing = document.createElement("p");
    missing.className = "standards-card__note";
    missing.textContent = "La hoja de esta clase todavía no está.";
    card.append(missing);
  }
  if (lesson.hasSheet && lesson.planDay && lesson.section) card.append(classButton(lesson));
  return card;
}

let classStudent = "";

function classGrade() {
  try {
    const place = JSON.parse(localStorage.getItem("hs-last-place") || "null");
    if (place && place.nivel) return place.nivel;
  } catch {
    /* the class opens in 3er grado */
  }
  return "3er-grado";
}

async function classStudentKey() {
  if (classStudent) return classStudent;
  try {
    const place = JSON.parse(localStorage.getItem("hs-last-place") || "null");
    if (place && place.student) {
      classStudent = place.student;
      return classStudent;
    }
  } catch {
    /* ask the account for a student */
  }
  const res = await apiSend("/eoschool/curriculum/students");
  classStudent = res.status === 200 ? res.data.students?.[0]?.studentKey || "" : "";
  return classStudent;
}

function classButton(lesson) {
  const day = Number(lesson.planDay);
  const week = String(Math.max(1, Math.ceil(day / 5)));
  const tail = [classGrade(), week, String(day), lesson.section];
  const link = document.createElement("a");
  link.className = "standards-card__preview";
  link.textContent = "Clase";
  link.href = "/app/v2/clases";
  void classStudentKey().then((student) => {
    if (student) link.href = clasesPath(student, tail);
  });
  return link;
}

async function copyCode(value) {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(value);
      return true;
    }
  } catch {
    /* the textarea below copies when the clipboard API is blocked */
  }
  try {
    const area = document.createElement("textarea");
    area.value = value;
    document.body.append(area);
    area.select();
    const ok = document.execCommand("copy");
    area.remove();
    return ok;
  } catch {
    return false;
  }
}

function codeLine(value) {
  const line = document.createElement("p");
  line.className = "standards-code";
  const text = document.createElement("span");
  text.className = "standards-code__text";
  text.textContent = value || "";
  const button = document.createElement("button");
  button.type = "button";
  button.className = "standards-code__copy";
  button.title = "Copiar código";
  button.setAttribute("aria-label", "Copiar código");
  const icon = document.createElement("span");
  icon.className = "material-symbols-outlined";
  icon.setAttribute("aria-hidden", "true");
  icon.textContent = "content_copy";
  button.append(icon);
  let timer = 0;
  button.addEventListener("click", (event) => {
    event.preventDefault();
    event.stopPropagation();
    void copyCode(value).then((ok) => {
      icon.textContent = ok ? "check" : "content_copy";
      button.title = ok ? "Copiado" : "Copiar código";
      button.setAttribute("aria-label", ok ? "Copiado" : "No se pudo copiar");
      window.clearTimeout(timer);
      timer = window.setTimeout(() => {
        icon.textContent = "content_copy";
        button.title = "Copiar código";
        button.setAttribute("aria-label", "Copiar código");
      }, 1500);
    });
  });
  line.append(text, button);
  return line;
}

function unitHead(title, code) {
  const head = document.createElement("div");
  head.className = "standards-unit__head";
  const heading = document.createElement("h3");
  heading.className = "standards-unit__title";
  heading.textContent = title || "";
  head.append(heading);
  if (code) head.append(codeLine(code));
  return head;
}

function comparisonRowNode(row) {
  const line = document.createElement("div");
  line.className = `standards-row standards-row--${row.tone || "a"}`;
  if (row.id) line.dataset.row = row.id;
  if (row.code) line.dataset.code = row.code;
  if (row.code) line.append(codeLine(row.code));
  const places = row.places || [];
  const ours = places.find((place) => place.title === "Homeschool Venezuela");
  const countries = places.filter((place) => place !== ours);
  const board = document.createElement("div");
  board.className = "standards-row__board";
  const grid = document.createElement("div");
  grid.className = "standards-row__places";
  for (const place of countries) grid.append(placeCard(place));
  const oursWrap = document.createElement("div");
  oursWrap.className = "standards-row__ours";
  if (ours) oursWrap.append(placeCard(ours));
  const classWrap = document.createElement("div");
  classWrap.className = "standards-row__class";
  classWrap.append(lessonCard(row.lesson));
  board.append(grid, oursWrap, classWrap);
  const mark = document.createElement("p");
  mark.className = "standards-row__mark";
  line.append(board, mark);
  return line;
}

export function paintComparisonRow(host, row) {
  host.replaceChildren();
  const unit = document.createElement("section");
  unit.className = "standards-unit";
  if (row.unitTitle || row.unitCode) unit.append(unitHead(row.unitTitle, row.unitCode));
  unit.append(comparisonRowNode(row));
  host.append(unit);
  equalizeBoards(host);
  requestAnimationFrame(() => equalizeBoards(host));
}

function renderArea(panel, data) {
  panel.replaceChildren();
  for (const group of data.groups || []) {
    const unit = document.createElement("section");
    unit.className = "standards-unit";
    unit.dataset.topic = group.id;
    unit.append(unitHead(group.title, group.code));
    for (const row of group.rows || []) unit.append(comparisonRowNode(row));
    panel.append(unit);
  }
  equalizeBoards(panel);
  panel.dataset.comparisonLoaded = "1";
  delete panel.dataset.comparisonLoading;
  panel.classList.add("is-open");
}

function paintLoading(panel) {
  panel.replaceChildren(pageLoaderNode());
}

let sheetModal = null;
let sheetFit = null;
let sheetStage = null;
let sheetPages = [];
let sheetIndex = 0;
let sheetZoom = 1;
let sheetPanX = 0;
let sheetPanY = 0;
let sheetDrag = null;
let sheetPageLabel = null;

function clampZoom(value) {
  return Math.min(6, Math.max(0.25, value));
}

function applySheet() {
  if (!sheetFit) return;
  sheetFit.style.transformOrigin = "0 0";
  sheetFit.style.transform = `translate(${sheetPanX}px, ${sheetPanY}px) scale(${sheetZoom})`;
}

function fitSheet() {
  const page = sheetFit?.firstElementChild;
  if (!sheetStage || !(page instanceof HTMLElement)) return;
  const width = sheetStage.clientWidth;
  const height = sheetStage.clientHeight;
  const naturalW = page.offsetWidth;
  const naturalH = page.offsetHeight;
  if (!width || !height || !naturalW || !naturalH) return;
  sheetZoom = Math.min(width / naturalW, height / naturalH);
  sheetPanX = (width - naturalW * sheetZoom) / 2;
  sheetPanY = (height - naturalH * sheetZoom) / 2;
  applySheet();
}

function stepSheetZoom(factor) {
  if (!sheetStage) return;
  const next = clampZoom(sheetZoom * factor);
  const cx = sheetStage.clientWidth / 2;
  const cy = sheetStage.clientHeight / 2;
  sheetPanX = cx - ((cx - sheetPanX) * next) / sheetZoom;
  sheetPanY = cy - ((cy - sheetPanY) * next) / sheetZoom;
  sheetZoom = next;
  applySheet();
}

function svgPage(markup) {
  const parsed = new DOMParser().parseFromString(String(markup || ""), "image/svg+xml");
  const node = parsed.documentElement;
  if (!node || node.namespaceURI !== SVG_NS || node.localName !== "svg") return null;
  const svg = document.importNode(node, true);
  svg.setAttribute("preserveAspectRatio", "xMidYMid meet");
  svg.style.width = "48rem";
  svg.style.height = "37.1rem";
  return svg;
}

function showSheetPage() {
  if (!sheetFit) return;
  sheetStage?.querySelector(":scope > .page-loader")?.remove();
  sheetFit.replaceChildren();
  const svg = svgPage(sheetPages[sheetIndex] || "");
  if (svg) sheetFit.append(svg);
  if (sheetPageLabel) {
    sheetPageLabel.textContent = sheetPages.length > 1 ? `${sheetIndex + 1} / ${sheetPages.length}` : "";
    sheetPageLabel.hidden = sheetPages.length < 2;
  }
  for (const label of ["Hoja anterior", "Hoja siguiente"]) {
    const button = sheetModal?.querySelector(`[aria-label="${label}"]`);
    if (button) button.hidden = sheetPages.length < 2;
  }
  requestAnimationFrame(() => fitSheet());
}

function closeSheet() {
  if (!sheetModal) return;
  sheetModal.hidden = true;
  sheetDrag = null;
  sheetPages = [];
  if (sheetFit) sheetFit.replaceChildren();
}

function ensureSheetModal() {
  if (sheetModal) return;
  sheetModal = document.createElement("div");
  sheetModal.className = "homework-task__modal standards-sheet";
  sheetModal.hidden = true;
  const dialog = document.createElement("div");
  dialog.className = "homework-task__dialog standards-sheet__dialog";
  dialog.setAttribute("role", "dialog");
  dialog.setAttribute("aria-modal", "true");
  dialog.setAttribute("aria-labelledby", "standards-sheet-title");
  const head = document.createElement("div");
  head.className = "homework-task__dialog-head standards-sheet__head";
  const title = document.createElement("p");
  title.className = "homework-task__dialog-title";
  title.id = "standards-sheet-title";
  const zoomOut = iconButton("zoom_out", "Alejar");
  const zoomIn = iconButton("zoom_in", "Acercar");
  const pan = iconButton("pan_tool", "Mover");
  pan.setAttribute("aria-pressed", "true");
  const fit = iconButton("fit_screen", "Ajustar");
  const prev = iconButton("chevron_left", "Hoja anterior");
  const next = iconButton("chevron_right", "Hoja siguiente");
  sheetPageLabel = document.createElement("p");
  sheetPageLabel.className = "standards-sheet__page";
  const close = iconButton("close", "Cerrar");
  head.append(title, zoomOut, zoomIn, pan, fit, prev, sheetPageLabel, next, close);
  sheetStage = document.createElement("div");
  sheetStage.className = "standards-sheet__stage";
  sheetStage.dataset.pan = "true";
  sheetFit = document.createElement("div");
  sheetFit.className = "standards-sheet__fit";
  sheetStage.append(sheetFit);
  dialog.append(head, sheetStage);
  sheetModal.append(dialog);
  document.body.append(sheetModal);

  zoomOut.addEventListener("click", () => stepSheetZoom(1 / 1.25));
  zoomIn.addEventListener("click", () => stepSheetZoom(1.25));
  fit.addEventListener("click", () => fitSheet());
  pan.addEventListener("click", () => {
    const on = pan.getAttribute("aria-pressed") !== "true";
    pan.setAttribute("aria-pressed", String(on));
    sheetStage.dataset.pan = String(on);
  });
  prev.addEventListener("click", () => {
    if (sheetIndex <= 0) return;
    sheetIndex -= 1;
    showSheetPage();
  });
  next.addEventListener("click", () => {
    if (sheetIndex >= sheetPages.length - 1) return;
    sheetIndex += 1;
    showSheetPage();
  });
  close.addEventListener("click", () => closeSheet());
  sheetModal.addEventListener("click", (event) => {
    if (event.target === sheetModal) closeSheet();
  });
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && sheetModal && !sheetModal.hidden) closeSheet();
  });
  sheetStage.addEventListener("pointerdown", (event) => {
    if (sheetStage.dataset.pan !== "true" || event.button !== 0) return;
    sheetDrag = { id: event.pointerId, x: event.clientX, y: event.clientY };
    sheetStage.setPointerCapture(event.pointerId);
    sheetStage.dataset.panning = "true";
  });
  sheetStage.addEventListener("pointermove", (event) => {
    if (!sheetDrag || sheetDrag.id !== event.pointerId) return;
    sheetPanX += event.clientX - sheetDrag.x;
    sheetPanY += event.clientY - sheetDrag.y;
    sheetDrag.x = event.clientX;
    sheetDrag.y = event.clientY;
    applySheet();
  });
  const endDrag = (event) => {
    if (!sheetDrag || sheetDrag.id !== event.pointerId) return;
    sheetDrag = null;
    delete sheetStage.dataset.panning;
  };
  sheetStage.addEventListener("pointerup", endDrag);
  sheetStage.addEventListener("pointercancel", endDrag);
}

async function openSheet(lesson) {
  ensureSheetModal();
  const title = sheetModal.querySelector("#standards-sheet-title");
  if (title) title.textContent = `Día ${lesson.planDay}${lesson.label ? ` · ${lesson.label}` : ""}`;
  sheetPages = [];
  sheetIndex = 0;
  if (sheetFit) sheetFit.replaceChildren();
  if (sheetStage) {
    sheetStage.querySelector(":scope > .page-loader")?.remove();
    sheetStage.append(pageLoaderNode());
  }
  if (sheetPageLabel) {
    sheetPageLabel.textContent = "";
    sheetPageLabel.hidden = true;
  }
  sheetModal.hidden = false;
  const res = await apiSend(`/eoschool/curriculum/comparison/sheet?${new URLSearchParams({
    planDay: String(lesson.planDay),
    section: lesson.section || "",
  })}`);
  if (sheetModal.hidden) return;
  if (res.status < 200 || res.status >= 300 || !Array.isArray(res.data?.pages) || !res.data.pages.length) {
    closeSheet();
    showErrorModal({
      message: res.data?.message || "No se pudo abrir la hoja.",
      requestId: res.requestId,
    });
    return;
  }
  sheetPages = res.data.pages;
  sheetIndex = 0;
  showSheetPage();
}

const SEARCH_AREAS = ["len", "mat", "cie", "ide", "eng"];
let searchTicket = 0;

function foldQuery(value) {
  return String(value || "")
    .toLowerCase()
    .normalize("NFD")
    .replace(/\p{M}/gu, "")
    .replace(/[^a-z0-9]+/g, " ")
    .trim();
}

function queryHits(query, parts) {
  const folded = foldQuery(query);
  if (!folded) return true;
  const hay = foldQuery(parts.filter(Boolean).join(" "));
  const words = folded.split(/\s+/).filter(Boolean);
  if (words.every((word) => hay.includes(word))) return true;
  return hay.replace(/ /g, "").includes(folded.replace(/ /g, ""));
}

function searchNote(text) {
  const note = document.createElement("p");
  note.className = "eoschool-curriculum-modal__copy";
  note.textContent = text;
  return note;
}

async function applySearch(compare, raw, results) {
  const query = String(raw || "").trim();
  const ticket = ++searchTicket;
  const panels = [...compare.querySelectorAll(".standards-panel")];
  if (!query) {
    results.hidden = true;
    results.replaceChildren();
    compare.classList.remove("is-searching");
    for (const panel of panels) panel.style.display = "";
    return;
  }
  compare.classList.add("is-searching");
  for (const panel of panels) panel.style.display = "none";
  results.hidden = false;
  results.replaceChildren(pageLoaderNode());
  try {
    const loaded = await Promise.all(SEARCH_AREAS.map((id) => loadComparisonArea(id).catch(() => null)));
    if (ticket !== searchTicket) return;
    results.replaceChildren();
    let hits = 0;
    for (const data of loaded) {
      if (!data) continue;
      const grade = data.grade || "3er grado";
      const subject = data.title || data.area || "";
      for (const group of data.groups || []) {
        const rows = (group.rows || []).filter((row) => queryHits(query, [
          grade,
          data.area,
          subject,
          group.title,
          group.code,
          row.learning,
          row.code,
        ]));
        if (!rows.length) continue;
        hits += rows.length;
        const unit = document.createElement("section");
        unit.className = "standards-hit";
        unit.append(unitHead(`${subject} · ${group.title || ""}`.trim(), group.code));
        for (const row of rows) unit.append(comparisonRowNode(row));
        results.append(unit);
      }
    }
    if (!hits) results.append(searchNote("Nada coincide."));
    equalizeBoards(results);
    requestAnimationFrame(() => equalizeBoards(results));
  } catch {
    if (ticket !== searchTicket) return;
    results.replaceChildren(searchNote("No se pudo buscar."));
  }
}

function ensureSearch(root) {
  const compare = root.querySelector(".standards-compare");
  const body = compare?.querySelector(".standards-body");
  if (!compare || !body || body.querySelector("[data-compare-search]")) return;
  const bar = document.createElement("form");
  bar.className = "standards-find";
  bar.dataset.compareSearch = "";
  bar.setAttribute("role", "search");
  bar.addEventListener("submit", (event) => event.preventDefault());
  const input = document.createElement("input");
  input.type = "search";
  input.placeholder = "Código, nivel, materia o tema";
  input.setAttribute("aria-label", "Buscar por código, nivel, materia, tema o subtema");
  const results = document.createElement("div");
  results.className = "standards-search";
  results.hidden = true;
  input.addEventListener("input", () => { void applySearch(compare, input.value, results); });
  bar.append(input);
  body.prepend(results);
  body.prepend(bar);
}

function hydratePanel(compare, area) {
  const panel = compare.querySelector(`.standards-panel[data-area="${area}"]`);
  if (!panel || panel.dataset.comparisonLoaded === "1" || panel.dataset.comparisonLoading === "1") return;
  for (const other of compare.querySelectorAll(".standards-panel.is-open")) {
    if (other !== panel) other.classList.remove("is-open");
  }
  panel.dataset.comparisonLoading = "1";
  paintLoading(panel);
  panel.classList.add("is-open");
  loadComparisonArea(area).then((data) => {
    if (panel.dataset.comparisonLoaded === "1") return;
    renderArea(panel, data);
  }).catch((error) => {
    delete panel.dataset.comparisonLoading;
    panel.classList.remove("is-open");
    panel.replaceChildren();
    showErrorModal({ message: error instanceof Error ? error.message : "No se pudo cargar la comparación.", requestId: error?.requestId });
  });
}

function ensureActive() {
  ensureEnglishCompare();
  const standardsView = document.querySelector("#curriculum-view-standards");
  const gapsView = document.querySelector("#curriculum-view-gaps");
  if (!standardsView || standardsView.checked) {
    const compare = document.querySelector(".eoschool-curriculum__standards .standards-compare");
    if (compare) {
      const area = activeArea(compare);
      if (area) hydratePanel(compare, area);
    }
  }
  if (gapsView?.checked) {
    const compare = document.querySelector(".eoschool-curriculum__gaps .standards-compare");
    if (compare && activeArea(compare) === "eng") hydratePanel(compare, "eng");
  }
}

function equalizeBoards(root) {
  const px = parseFloat(getComputedStyle(document.documentElement).fontSize) || 16;
  for (const places of root.querySelectorAll(".standards-row__places")) {
    const cards = [...places.querySelectorAll(":scope > .standards-card")];
    if (cards.length < 2 || places.clientHeight < 1) continue;
    const previous = cards.map((card) => card.style.minHeight);
    for (const card of cards) card.style.minHeight = "0";
    const gap = parseFloat(getComputedStyle(places).rowGap) || 0;
    let tallest = 0;
    for (const card of cards) tallest = Math.max(tallest, card.getBoundingClientRect().height);
    const half = Math.max(0, (places.clientHeight - gap) / 2);
    const rem = Math.max(tallest, half) / px;
    const prevRem = parseFloat(previous[0]);
    const next = Number.isFinite(prevRem) && Math.abs(prevRem - rem) < 0.05 ? previous[0] : `${rem}rem`;
    for (let i = 0; i < cards.length; i += 1) cards[i].style.minHeight = next || previous[i];
  }
}

export function initComparisonLoad() {
  ensureEnglishCompare();
  const root = document.querySelector(".eoschool-curriculum__standards");
  const gaps = document.querySelector(".eoschool-curriculum__gaps");
  if (!root && !gaps) return;
  const host = root || gaps;
  if (host.dataset.comparisonBound !== "true") {
    host.dataset.comparisonBound = "true";
    document.addEventListener("change", () => ensureActive());
    host.addEventListener("click", () => queueMicrotask(() => ensureActive()));
    gaps?.addEventListener("click", () => queueMicrotask(() => ensureActive()));
    if (typeof ResizeObserver === "function") {
      const observer = new ResizeObserver(() => equalizeBoards(host));
      observer.observe(host);
      if (gaps && gaps !== host) observer.observe(gaps);
    }
  }
  if (root) ensureSearch(root);
  ensureActive();
}
