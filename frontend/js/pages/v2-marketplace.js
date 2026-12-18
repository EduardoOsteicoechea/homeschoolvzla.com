import { shellReady } from "/js/app.js";
if (!(await shellReady)) await new Promise(() => {});
import { apiSend } from "/js/lib/api.js";
import { isPlatformAdmin, refreshAuthSession } from "/js/lib/auth.js";
import { apiFail, requireService } from "/js/lib/productGate.js";
import { blankSheetSVG, placeItem } from "/js/lib/v2-sheet.js";

const root = document.querySelector("[data-v2-market]");
const banner = root.querySelector("[data-banner]");
const gate = root.querySelector("[data-gate]");
let sort = "author";
let chosen = "";

await requireService("homescool", { requireSubscription: true });
await refreshAuthSession();
if (!isPlatformAdmin()) {
  banner.hidden = true;
  gate.hidden = false;
} else {
  root.querySelector("[data-tools]").hidden = false;
  root.querySelector("[data-tutor]").hidden = false;
  root.querySelector("[data-offer]").hidden = false;
  root.querySelector("[data-message]").hidden = false;
  root.querySelector("[data-request]").hidden = false;
  root.querySelectorAll("[data-sort]").forEach((button) => {
    button.addEventListener("click", () => {
      sort = button.dataset.sort;
      void load();
    });
  });
  bindForm("[data-tutor]", "/eoschool/curriculum/homework-v2/tutor");
  bindForm("[data-offer]", "/eoschool/curriculum/homework-v2/offer");
  bindForm("[data-message]", "/eoschool/curriculum/homework-v2/message");
  bindForm("[data-request]", "/eoschool/curriculum/homework-v2/request");
  const students = await apiSend("/eoschool/curriculum/students");
  const select = root.querySelector("[data-assign-form] [name=studentKey]");
  for (const row of students.data.students || []) {
    const option = document.createElement("option");
    option.value = row.studentKey;
    option.textContent = row.displayName || row.studentKey;
    select.appendChild(option);
  }
  root.querySelector("[data-assign-form]").addEventListener("submit", (event) => {
    event.preventDefault();
    void assign();
  });
  await load();
}

function bindForm(sel, path) {
  root.querySelector(sel).addEventListener("submit", async (event) => {
    event.preventDefault();
    const form = event.currentTarget;
    const body = Object.fromEntries(new FormData(form).entries());
    const res = await apiSend(path, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
    if (res.status !== 200) apiFail(res.data?.message || "No se guardó.");
    else {
      form.reset();
      await load();
    }
  });
}

async function load() {
  const res = await apiSend(`/eoschool/curriculum/homework-v2/marketplace?sort=${sort}`);
  if (res.status !== 200) {
    apiFail(res.data?.message || "No se pudo abrir el marketplace.");
    return;
  }
  banner.textContent = "Clases por autor. El uso acredita al autor. La plataforma se queda el mínimo.";
  const grid = root.querySelector("[data-classes]");
  grid.replaceChildren();
  for (const sheet of res.data.classes || []) {
    const card = document.createElement("article");
    card.className = "product-dash__card";
    const title = document.createElement("h2");
    title.className = "product-dash__card-title";
    title.textContent = sheet.title;
    const desc = document.createElement("p");
    desc.className = "product-dash__card-desc";
    desc.textContent = `${sheet.author} · usos ${sheet.uses || 0} · ${sheet.section || ""}`;
    const preview = document.createElement("div");
    preview.className = "v2-sheet v2-sheet--mini";
    const page = sheet.sheets?.[0];
    preview.appendChild(blankSheetSVG(page?.header || "", false));
    for (const item of (sheet.items || []).filter((row) => row.sheet === (page?.index || 1)).slice(0, 12)) {
      placeItem(preview, item, { ink: false });
    }
    const pick = document.createElement("button");
    pick.type = "button";
    pick.textContent = "Elegir";
    pick.addEventListener("click", () => {
      chosen = sheet.id;
      root.querySelector("[data-assign]").showModal();
    });
    card.append(title, desc, preview, pick);
    grid.appendChild(card);
  }
  const side = root.querySelector("[data-side]");
  side.replaceChildren();
  side.append(listBlock("Tutores", res.data.tutors), listBlock("Ofertas", res.data.offers), listBlock("Pedidos", res.data.requests));
}

function listBlock(title, rows) {
  const box = document.createElement("section");
  const h = document.createElement("h2");
  h.className = "product-dash__card-title";
  h.textContent = title;
  box.appendChild(h);
  for (const row of rows || []) {
    const p = document.createElement("p");
    p.className = "hint";
    p.textContent = Object.values(row).filter((value) => typeof value === "string").join(" · ");
    box.appendChild(p);
  }
  return box;
}

async function assign() {
  const form = root.querySelector("[data-assign-form]");
  const res = await apiSend("/eoschool/curriculum/homework-v2/assign", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      sheetId: chosen,
      studentKey: form.studentKey.value,
      level: form.level.value,
      planDay: Number(form.planDay.value),
      section: form.section.value,
    }),
  });
  if (res.status !== 200) apiFail(res.data?.message || "No se asignó.");
  else {
    root.querySelector("[data-assign]").close();
    banner.textContent = "Clase asignada. El autor recibió el crédito de ese uso.";
  }
}
