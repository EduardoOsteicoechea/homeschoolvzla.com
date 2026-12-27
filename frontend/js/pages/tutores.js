import { shellReady } from "/js/app.js?v=3";
if (!(await shellReady)) await new Promise(() => {});
import { apiSend } from "/js/lib/api.js";
import { currentSession } from "/js/lib/auth.js";
import { apiFail, onAstroPageLoad, requireService, setHidden } from "/js/lib/productGate.js";
import { setBanner } from "/js/lib/page-loader.js";

onAstroPageLoad("tutores", async () => {
  const root = document.querySelector("[data-tutores]");
  const banner = root?.querySelector("[data-banner]");
  const gate = root?.querySelector("[data-gate]");
  const list = root?.querySelector("[data-list]");
  if (banner instanceof HTMLElement) {
    banner.hidden = false;
    setBanner(banner, "Cargando…");
  }
  const access = await requireService("homescool", { requireSubscription: true });
  if (!access.sessionOk || !access.access.allowed || currentSession()?.role !== "coordinator") {
    if (banner instanceof HTMLElement) {
      setBanner(banner, !access.sessionOk ? "Inicia sesión para continuar." : "Solo el coordinador ve los estudiantes de sus tutores.");
    }
    setHidden(gate, false);
    setHidden(list, true);
    return;
  }
  setHidden(gate, true);
  const { status, data, requestId } = await apiSend("/eoschool/curriculum/my-tutors");
  if (status < 200 || status >= 300) {
    apiFail(data.message || "No se pudieron cargar los tutores.", { requestId });
    return;
  }
  const tutors = data.tutors || [];
  if (banner instanceof HTMLElement) {
    setBanner(banner, tutors.length ? `${tutors.length} tutor(es)` : "Todavía no tienes tutores asignados.");
  }
  if (!(list instanceof HTMLElement)) return;
  setHidden(list, false);
  list.replaceChildren();
  for (const tutor of tutors) {
    const card = document.createElement("article");
    card.className = "product-dash__card";
    const title = document.createElement("h2");
    title.className = "product-dash__card-title";
    title.textContent = tutor.displayName || tutor.email;
    const desc = document.createElement("p");
    desc.className = "product-dash__card-desc";
    desc.textContent = tutor.email || "";
    const names = document.createElement("ul");
    const students = tutor.students || [];
    if (!students.length) {
      const item = document.createElement("li");
      item.textContent = "Sin estudiantes asignados.";
      names.append(item);
    } else {
      for (const student of students) {
        const item = document.createElement("li");
        item.textContent = student.displayName || student.studentKey;
        names.append(item);
      }
    }
    card.append(title, desc, names);
    list.append(card);
  }
});
