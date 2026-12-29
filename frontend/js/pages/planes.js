import { shellReady } from "/js/app.js?v=4";
if (!(await shellReady)) await new Promise(() => {});
import { apiSend } from "/js/lib/api.js";
import { isPlatformAdmin, refreshAuthSession } from "/js/lib/auth.js";
import { apiFail, requireService } from "/js/lib/productGate.js";
import { setBanner } from "/js/lib/page-loader.js";

const PLANS = [
  { id: "minimo", title: "Mínimo", year: 100, month: 15, text: "Ver la clase, imprimirla y bajar el PDF." },
  { id: "minimo", title: "Mínimo con comparación", year: 150, month: 20, addon: true, text: "El mínimo más la comparación de programas." },
  { id: "estudio", title: "Estudio", year: 400, month: 50, text: "Clases, comparación, guardado, audio, dictado, chat, revisión y progreso." },
  { id: "completo", title: "Completo", year: 500, month: 60, text: "Todo, con portafolio, trabajo semestral y x-ray." },
];

const root = document.querySelector("[data-planes]");
const banner = root.querySelector("[data-banner]");
const gate = root.querySelector("[data-gate]");

await requireService("homescool", { requireSubscription: true });
await refreshAuthSession();
if (!isPlatformAdmin()) {
  banner.hidden = true;
  gate.hidden = false;
} else {
  const list = await apiSend("/eoschool/curriculum/tutors");
  const select = root.querySelector("[name=userId]");
  for (const account of list.data.accounts || []) {
    const option = document.createElement("option");
    option.value = account.userId;
    option.textContent = `${account.displayName || account.username} · ${account.email}`;
    select.appendChild(option);
  }
  root.querySelector("[data-assign]").hidden = false;
  const cards = root.querySelector("[data-cards]");
  cards.hidden = false;
  for (const plan of PLANS) {
    const card = document.createElement("article");
    card.className = "product-dash__card";
    card.innerHTML = `<h2 class="product-dash__card-title">${plan.title}</h2><p class="product-dash__card-desc">${plan.year} $ al año, o ${plan.month} $ al mes. ${plan.text}</p>`;
    const button = document.createElement("button");
    button.type = "button";
    button.textContent = "Asignar";
    button.addEventListener("click", () => void assign(plan));
    card.appendChild(button);
    cards.appendChild(card);
  }
  setBanner(banner, "Asignar un plan marca las casillas de ese usuario. Todavía no hay cobro con tarjeta.");
}

async function assign(plan) {
  const userId = root.querySelector("[name=userId]").value;
  const period = root.querySelector("[name=period]").value;
  const res = await apiSend(`/auth/users/${userId}/services`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ plan: plan.id, period, addon: Boolean(plan.addon) }),
  });
  if (res.status !== 200) apiFail(res.data?.message || "No se asignó el plan.");
  else setBanner(banner, `Plan ${plan.title} asignado.`);
}
