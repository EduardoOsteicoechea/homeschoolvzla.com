import { shellReady } from "/js/app.js";
if (!(await shellReady)) await new Promise(() => {});
import { apiSend } from "/js/lib/api.js";
import { isPlatformAdmin, refreshAuthSession } from "/js/lib/auth.js";
import { apiFail, requireService } from "/js/lib/productGate.js";
import { blankSheetSVG, pairItems, placeItem } from "/js/lib/v2-sheet.js";

const root = document.querySelector("[data-v2-creador]");
const banner = root.querySelector("[data-banner]");
const gate = root.querySelector("[data-gate]");
const tools = root.querySelector("[data-tools]");
const sheetEl = root.querySelector("[data-sheet]");
const tray = root.querySelector("[data-layers-tray]");
const layersList = root.querySelector("[data-layers-list]");
const modal = root.querySelector("[data-immerse]");
const state = {
  id: "",
  title: "Clase nueva",
  section: "bib",
  planDay: 56,
  sheet: 1,
  selected: "",
  sheets: [{ index: 1, kind: "clase", header: "3er.12.56.bib.1.1" }],
  items: [],
};

await requireService("homescool", { requireSubscription: true });
await refreshAuthSession();
if (!isPlatformAdmin()) {
  banner.hidden = true;
  gate.hidden = false;
} else {
  banner.textContent = "Coloca ítems desde y = 14 mm. La cabecera y la fila de debajo quedan libres.";
  tools.hidden = false;
  sheetEl.hidden = false;
  tray.hidden = false;
  bind();
  paint();
  openFromURL();
}

function openFromURL() {
  const q = new URLSearchParams(location.search);
  const day = Number(q.get("planDay"));
  const section = String(q.get("section") || "").trim();
  if (!(day >= 56 && day <= 200) || !section) return;
  state.planDay = day;
  state.section = section;
  tools.querySelector("[name=planDay]").value = String(day);
  tools.querySelector("[name=section]").value = section;
  void generate();
}

function bind() {
  tools.querySelector("[name=title]").addEventListener("input", (event) => { state.title = event.target.value; });
  tools.querySelector("[name=section]").addEventListener("input", (event) => { state.section = event.target.value.trim() || "bib"; });
  tools.querySelector("[name=planDay]").addEventListener("input", (event) => { state.planDay = Number(event.target.value) || 56; });
  tools.querySelector("[name=sheet]").addEventListener("change", (event) => {
    state.sheet = Number(event.target.value) || 1;
    state.selected = "";
    paint();
  });
  tools.querySelector("[data-generate]").addEventListener("click", () => void generate());
  tools.querySelector("[data-save]").addEventListener("click", () => void save(false));
  tools.querySelector("[data-publish]").addEventListener("click", () => void save(true));
  tools.querySelector("[data-layers]").addEventListener("click", () => {
    tray.hidden = !tray.hidden;
    paintLayers();
  });
  tools.querySelectorAll("[data-add]").forEach((button) => {
    button.addEventListener("click", () => addItem(button.dataset.add));
  });
  modal.querySelector("[data-immerse-close]").addEventListener("click", () => { modal.hidden = true; });
}

function addItem(kind) {
  const n = state.items.length + 1;
  const y = 14 + ((n - 1) % 8) * 8;
  const item = { id: `i${n}`, kind, sheet: state.sheet, x: 6, y, w: 80, h: kind === "blanco" ? 16 : 12, text: kind === "blanco" ? "" : kind, read: kind !== "respuesta" && kind !== "foto" };
  if (kind === "pregunta") {
    item.pairId = `i${n}-r`;
    state.items.push(item, { id: item.pairId, kind: "respuesta", sheet: state.sheet, x: 6, y: y + 12, w: 80, h: 18, pairId: item.id });
  } else if (kind === "dictado") {
    item.kind = "dictado";
    item.pairId = `i${n}-r`;
    item.h = 24;
    item.w = 260;
    state.items.push(item, { id: item.pairId, kind: "dictado-respuesta", sheet: state.sheet, x: 6, y: 42, w: 260, h: 80, pairId: item.id });
  } else {
    if (kind === "foto") item.w = 120;
    state.items.push(item);
  }
  paint();
}

async function generate() {
  const docs = await fetch("/api/v1/docs");
  if (!docs.ok) {
    apiFail("No se pudo leer la documentación viva.");
    return;
  }
  const res = await apiSend("/eoschool/curriculum/homework-v2/generate", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ planDay: state.planDay, section: state.section }),
  });
  if (res.status !== 200) {
    apiFail(res.data?.message || "No se generó la clase.");
    return;
  }
  loadSheet(res.data.sheet);
}

function loadSheet(sheet) {
  state.id = sheet.id || "";
  state.title = sheet.title || "Clase nueva";
  state.section = sheet.section || state.section;
  state.planDay = sheet.planDay || state.planDay;
  state.sheets = sheet.sheets || state.sheets;
  state.items = sheet.items || [];
  state.sheet = state.sheets[0]?.index || 1;
  state.selected = "";
  tools.querySelector("[name=title]").value = state.title;
  paint();
}

async function save(publish) {
  const docs = await fetch("/api/v1/docs");
  if (!docs.ok) {
    apiFail("No se pudo leer la documentación viva.");
    return;
  }
  const res = await apiSend("/eoschool/curriculum/homework-v2/sheet", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      id: state.id, title: state.title, level: "3er grado", section: state.section,
      planDay: state.planDay, published: false, sheets: state.sheets, items: state.items,
    }),
  });
  if (res.status !== 200) {
    apiFail(res.data?.message || "No se guardó la clase.");
    return;
  }
  state.id = res.data.sheet.id;
  banner.textContent = "Clase guardada.";
  if (!publish) return;
  const pub = await apiSend("/eoschool/curriculum/homework-v2/publish", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ id: state.id }),
  });
  if (pub.status !== 200) apiFail(pub.data?.message || "No se publicó.");
  else banner.textContent = "Clase publicada en el marketplace.";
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

function paint() {
  paintSheets();
  const page = state.sheets.find((row) => row.index === state.sheet) || state.sheets[0];
  sheetEl.replaceChildren();
  sheetEl.appendChild(blankSheetSVG(page?.header || "", true));
  for (const item of state.items.filter((row) => row.sheet === state.sheet)) {
    const box = placeItem(sheetEl, item, { selected: state.selected, ink: false });
    box.addEventListener("click", () => {
      state.selected = item.id;
      paint();
    });
    box.addEventListener("dblclick", () => openItem(item));
  }
  paintLayers();
}

function paintLayers() {
  layersList.replaceChildren();
  for (const item of state.items.filter((row) => row.sheet === state.sheet)) {
    const row = document.createElement("button");
    row.type = "button";
    row.textContent = `${item.kind} · ${item.id}`;
    if (item.id === state.selected) row.setAttribute("aria-current", "true");
    row.addEventListener("click", () => {
      state.selected = item.id;
      paint();
    });
    row.addEventListener("dblclick", () => openItem(item));
    layersList.appendChild(row);
  }
}

function openItem(item) {
  const body = modal.querySelector("[data-immerse-body]");
  body.replaceChildren();
  for (const piece of pairItems(state.items, item)) {
    const p = document.createElement("p");
    p.textContent = piece.text || piece.kind;
    body.appendChild(p);
  }
  modal.hidden = false;
}
