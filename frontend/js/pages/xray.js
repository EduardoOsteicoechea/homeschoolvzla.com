import { shellReady } from "/js/app.js";
if (!(await shellReady)) await new Promise(() => {});
import { apiSend } from "/js/lib/api.js";
import { isPlatformAdmin, refreshAuthSession } from "/js/lib/auth.js";
import { apiFail, requireService } from "/js/lib/productGate.js";

const root = document.querySelector("[data-xray]");
const banner = root.querySelector("[data-banner]");
const gate = root.querySelector("[data-gate]");
const pick = root.querySelector("[data-pick]");
const out = root.querySelector("[data-out]");

await requireService("homescool", { requireSubscription: true });
await refreshAuthSession();
if (!isPlatformAdmin()) {
  banner.hidden = true;
  gate.hidden = false;
} else {
  const students = await apiSend("/eoschool/curriculum/students");
  for (const row of students.data.students || []) {
    const option = document.createElement("option");
    option.value = row.studentKey;
    option.textContent = row.displayName || row.studentKey;
    pick.studentKey.appendChild(option);
  }
  pick.hidden = false;
  banner.textContent = "Estadística, progreso y puntos fuertes o débiles de las clases v2.";
  pick.addEventListener("submit", (event) => {
    event.preventDefault();
    void load(pick.studentKey.value);
  });
  if (pick.studentKey.value) await load(pick.studentKey.value);
}

async function load(studentKey) {
  const res = await apiSend(`/eoschool/curriculum/homework-v2/xray?studentKey=${encodeURIComponent(studentKey)}`);
  if (res.status !== 200) {
    apiFail(res.data?.message || "No se pudo abrir x-ray.");
    return;
  }
  out.replaceChildren();
  out.append(
    block("Estadística", JSON.stringify(res.data.stats)),
    block("Progreso", (res.data.progress || []).map((row) => `Día ${row.planDay} ${row.section}: ${row.average}`).join(". ")),
    block("En general", `${(res.data.overall?.strong || []).join(" ")} ${(res.data.overall?.weak || []).join(" ")}`),
    block("Por materia", (res.data.bySection || []).map((row) => `${row.name}: ${row.average}`).join(". ")),
    block("Por tema", (res.data.byTopic || []).map((row) => `${row.name}: ${row.average}`).join(". ")),
  );
}

function block(title, text) {
  const card = document.createElement("article");
  card.className = "product-dash__card";
  const h = document.createElement("h2");
  h.className = "product-dash__card-title";
  h.textContent = title;
  const p = document.createElement("p");
  p.className = "product-dash__card-desc";
  p.textContent = text || "Todavía no hay notas v2.";
  card.append(h, p);
  return card;
}
