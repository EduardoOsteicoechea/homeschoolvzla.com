import { shellReady } from "/js/app.js";
if (!(await shellReady)) await new Promise(() => {});
import { apiSend } from "/js/lib/api.js";
import { createChatTray } from "/js/lib/chat-tray.js";
import { isPlatformAdmin, refreshAuthSession } from "/js/lib/auth.js";
import { apiFail, requireService } from "/js/lib/productGate.js";
import { blankSheetSVG, cropItem, itemIsAnswer, placeItem, svgFromInk } from "/js/lib/v2-sheet.js";
import { readV2Item, v2ItemKey, writeV2Item } from "/js/lib/v2-store.js";

const root = document.querySelector("[data-v2-clases]");
const banner = root?.querySelector("[data-banner]");
const gate = root?.querySelector("[data-gate]");
const pick = root?.querySelector("[data-pick]");
const sheetEl = root?.querySelector("[data-sheet]");
const actions = root?.querySelector("[data-actions]");
const scoreEl = root?.querySelector("[data-score]");
const state = { studentKey: "", planDay: 56, section: "bib", sheet: 1, data: null };

await requireService("homescool", { requireSubscription: true });
await refreshAuthSession();
if (!isPlatformAdmin()) {
  if (banner instanceof HTMLElement) banner.hidden = true;
  if (gate instanceof HTMLElement) gate.hidden = false;
} else {
  await boot();
}

async function boot() {
  const students = await apiSend("/eoschool/curriculum/students");
  const days = await apiSend("/eoschool/curriculum/homework-v2");
  fillSelect(pick.studentKey, (students.data.students || []).map((row) => [row.studentKey, row.displayName || row.studentKey]));
  fillSelect(pick.planDay, (days.data.days || [56]).map((day) => [String(day), `Día ${day}`]));
  pick.hidden = false;
  pick.addEventListener("submit", (event) => {
    event.preventDefault();
    state.studentKey = pick.studentKey.value;
    state.planDay = Number(pick.planDay.value);
    state.section = pick.section.value || "bib";
    state.sheet = 1;
    void openClass();
  });
  pick.planDay.addEventListener("change", () => void loadSections(Number(pick.planDay.value)));
  pick.querySelector("[data-print]")?.addEventListener("click", () => window.print());
  pick.querySelector("[data-speak]")?.addEventListener("click", () => void speakClass());
  pick.querySelector("[data-dictate]")?.addEventListener("click", () => void speakDictation());
  state.studentKey = pick.studentKey.value;
  await loadSections(Number(pick.planDay.value) || 56);
  await openClass();
}

async function loadSections(day) {
  const res = await apiSend(`/eoschool/curriculum/homework-v2?planDay=${day}`);
  fillSelect(pick.section, (res.data.sections || []).map((row) => [row.id, row.id]));
}

async function openClass() {
  if (banner instanceof HTMLElement) banner.textContent = "Cargando…";
  const q = new URLSearchParams({ studentKey: state.studentKey, planDay: String(state.planDay), section: state.section });
  const res = await apiSend(`/eoschool/curriculum/homework-v2?${q}`);
  if (res.status !== 200) {
    apiFail(res.data?.message || "No se pudo abrir la clase.");
    return;
  }
  state.data = res.data;
  if (!res.data.class) {
    if (banner instanceof HTMLElement) banner.textContent = res.data.message || "Este niño no tiene clase v2 asignada.";
    sheetEl.hidden = true;
    return;
  }
  if (banner instanceof HTMLElement) {
    banner.textContent = res.data.preview ? "Vista previa del día. Asigna la clase en el marketplace para dejarla fija." : (res.data.class.title || "Clase v2");
  }
  const access = res.data.access || {};
  pick.querySelector("[data-speak]").hidden = !access.audio;
  pick.querySelector("[data-dictate]").hidden = !access.dictado;
  if (access.chat && !document.querySelector("[data-v2-chat]")) {
    const open = document.createElement("button");
    open.type = "button";
    open.dataset.v2Chat = "";
    open.textContent = "Chat";
    const chat = createChatTray(() => chat.close());
    document.body.appendChild(chat.tray);
    open.addEventListener("click", () => chat.open());
    pick.appendChild(open);
  }
  paint();
}

function paint() {
  const data = state.data;
  const klass = data.class;
  const page = (klass.sheets || []).find((row) => row.index === state.sheet) || klass.sheets?.[0];
  sheetEl.replaceChildren();
  sheetEl.hidden = false;
  sheetEl.appendChild(blankSheetSVG(page?.header || "", false));
  const works = new Map((data.works || []).map((row) => [`${row.sheet}|${row.itemId}`, row]));
  for (const item of klass.items || []) {
    if (item.sheet !== (page?.index || 1)) continue;
    const work = works.get(`${item.sheet}|${item.id}`);
    placeItem(sheetEl, item, {
      svg: work?.svg,
      score: work?.score,
      photoUrl: item.kind === "foto" ? `/api/eoschool/curriculum/homework-v2/photo?studentKey=${encodeURIComponent(state.studentKey)}&planDay=${state.planDay}&section=${state.section}&sheet=${item.sheet}&item=${item.id}` : "",
      ink: data.access?.guardar !== false,
      draw: data.access?.guardar === false ? null : (svg) => void saveItem(item, svg),
      onPhoto: data.access?.guardar === false ? null : (row, file) => void savePhoto(row, file),
    });
    if (work?.svg) {
      const key = v2ItemKey(state.studentKey, state.planDay, state.section, item.sheet, item.id);
      void writeV2Item(key, work);
    } else {
      void restoreLocal(item);
    }
  }
  paintSheets(klass.sheets || []);
  if (scoreEl instanceof HTMLElement) {
    const avg = data.score?.average;
    scoreEl.hidden = avg == null;
    scoreEl.textContent = avg == null ? "" : `Promedio de esta materia: ${avg}.`;
  }
}

async function restoreLocal(item) {
  const key = v2ItemKey(state.studentKey, state.planDay, state.section, item.sheet, item.id);
  const local = await readV2Item(key);
  if (!local?.svg) return;
  const box = sheetEl.querySelector(`[data-item="${CSS.escape(item.id)}"] .v2-item__ink`);
  if (box && !box.innerHTML.trim()) {
    const start = local.svg.indexOf(">");
    const end = local.svg.lastIndexOf("</svg>");
    if (start >= 0 && end > start) box.innerHTML = local.svg.slice(start + 1, end);
  }
}

function paintSheets(sheets) {
  actions.replaceChildren();
  actions.hidden = false;
  for (const page of sheets) {
    const button = document.createElement("button");
    button.type = "button";
    button.textContent = String(page.index);
    button.addEventListener("click", () => {
      state.sheet = page.index;
      paint();
    });
    actions.appendChild(button);
  }
  const items = (state.data.class.items || []).filter((item) => item.sheet === state.sheet && itemIsAnswer(item.kind) && item.kind !== "foto");
  for (const item of items) {
    const review = document.createElement("button");
    review.type = "button";
    review.textContent = `Revisar ${item.id}`;
    review.hidden = state.data.access?.revision === false;
    review.addEventListener("click", () => void reviewItem(item));
    actions.appendChild(review);
  }
}

async function saveItem(item, svg) {
  if (state.data.access?.guardar === false) return;
  const raw = svgFromInk(svg, item);
  const key = v2ItemKey(state.studentKey, state.planDay, state.section, item.sheet, item.id);
  await writeV2Item(key, { svg: raw, rev: Date.now() });
  const res = await apiSend("/eoschool/curriculum/homework-v2/item", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      studentKey: state.studentKey, planDay: state.planDay, section: state.section,
      sheet: item.sheet, itemId: item.id, kind: item.kind, pairId: item.pairId || "",
      x: item.x, y: item.y, w: item.w, h: item.h, svg: raw, rev: 0,
    }),
  });
  if (res.status !== 200) apiFail(res.data?.message || "No se guardó el ítem.");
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
  if (banner instanceof HTMLElement) banner.textContent = "Revisando…";
  const res = await apiSend("/eoschool/curriculum/homework-v2/review-item", { method: "POST", body, timeoutMs: 120000 });
  if (res.status !== 200) {
    apiFail(res.data?.message || "No se revisó el ítem.");
    return;
  }
  await openClass();
}

async function speakClass() {
  const texts = (state.data.class.items || []).filter((item) => item.sheet === state.sheet && item.text).map((item) => item.text);
  await playSpeak(texts.join(" "));
}

async function speakDictation() {
  if (state.data.access?.dictado === false) return;
  const item = (state.data.class.items || []).find((row) => row.sheet === state.sheet && row.kind === "dictado");
  if (!item?.text) return;
  await playSpeak(item.text);
}

async function playSpeak(text) {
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

function fillSelect(select, rows) {
  if (!(select instanceof HTMLSelectElement)) return;
  select.replaceChildren();
  for (const [value, label] of rows) {
    const option = document.createElement("option");
    option.value = value;
    option.textContent = label;
    select.appendChild(option);
  }
}
