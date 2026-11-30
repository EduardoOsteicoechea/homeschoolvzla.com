import { shellReady, firstStudentKey } from "/js/app.js";
import { routeStudentKey, routeSemester, syncStudentSelect } from "/js/lib/routes.js";
if (!(await shellReady)) await new Promise(() => {});
import { apiSend } from "/js/lib/api.js";
import { isPlatformAdmin, refreshAuthSession } from "/js/lib/auth.js";
import { apiFail, onAstroPageLoad, requireService, setHidden } from "/js/lib/productGate.js";
onAstroPageLoad("eoschool-tutors", async () => {
  const root = document.querySelector("[data-tutors]");
  const banner = root?.querySelector("[data-banner]");
  const gate = root?.querySelector("[data-gate]");
  const list = root?.querySelector("[data-list]");
  if (banner instanceof HTMLElement) {
    banner.hidden = false;
    banner.textContent = "Cargando\u2026";
  }
  const access = await requireService("homescool", { requireSubscription: true });
  await refreshAuthSession();
  if (!access.sessionOk || !access.access.allowed || !isPlatformAdmin()) {
    if (banner instanceof HTMLElement) {
      banner.textContent = !access.sessionOk ? "Inicia sesi\xF3n para continuar." : "Solo el administrador puede gestionar tutores.";
    }
    setHidden(gate, false);
    setHidden(list, true);
    return;
  }
  setHidden(gate, true);
  setHidden(list, false);
  await reload(banner, list);
});
async function reload(banner, list) {
  const { status, data, requestId } = await apiSend("/eoschool/curriculum/tutors", {
    method: "GET"
  });
  if (status < 200 || status >= 300) {
    apiFail("No se pudo cargar tutores.", { requestId });
    return;
  }
  const tutors = data.tutors || [];
  const students = data.students || [];
  if (banner instanceof HTMLElement) {
    banner.textContent = tutors.length ? `${tutors.length} usuario(s) \u2014 marca estudiantes y guarda` : "No hay usuarios verificados para asignar.";
  }
  if (!(list instanceof HTMLElement)) return;
  list.replaceChildren();
  for (const tutor of tutors) {
    list.appendChild(renderTutorCard(tutor, students, banner, list));
  }
}
function renderTutorCard(tutor, students, banner, list) {
  const card = document.createElement("article");
  card.className = "product-dash__card eoschool-tutors__card";
  const head = document.createElement("div");
  head.className = "product-dash__card-head";
  const title = document.createElement("span");
  title.className = "product-dash__card-title";
  title.textContent = tutor.displayName || tutor.username || tutor.email;
  const desc = document.createElement("span");
  desc.className = "product-dash__card-desc";
  desc.textContent = tutor.email;
  head.append(title, desc);
  card.appendChild(head);
  const form = document.createElement("form");
  form.className = "eoschool-tutors__form";
  const assigned = new Set(tutor.studentKeys || []);
  if (!students.length) {
    const empty = document.createElement("p");
    empty.className = "hint";
    empty.textContent = "Registra un estudiante primero.";
    form.appendChild(empty);
  } else {
    for (const s of students) {
      const label = document.createElement("label");
      label.className = "eoschool-tutors__check";
      const input = document.createElement("input");
      input.type = "checkbox";
      input.name = "studentKey";
      input.value = s.studentKey;
      input.checked = assigned.has(s.studentKey);
      const text = document.createElement("span");
      text.textContent = s.displayName || s.studentKey;
      label.append(input, text);
      form.appendChild(label);
    }
  }
  const save = document.createElement("button");
  save.className = "button";
  save.type = "submit";
  save.textContent = "Guardar asignaci\xF3n";
  save.disabled = students.length === 0;
  form.appendChild(save);
  form.addEventListener("submit", async (ev) => {
    ev.preventDefault();
    save.disabled = true;
    const keys = Array.from(form.querySelectorAll('input[name="studentKey"]:checked')).map(
      (el) => el.value
    );
    const { status, data, requestId } = await apiSend(
      `/eoschool/curriculum/tutors/${encodeURIComponent(tutor.userId)}/students`,
      {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ studentKeys: keys })
      }
    );
    if (status < 200 || status >= 300) {
      apiFail(data.message || "No se pudo guardar la asignaci\xF3n.", { requestId });
      save.disabled = false;
      return;
    }
    if (banner instanceof HTMLElement) {
      banner.textContent = `Asignaci\xF3n guardada para ${tutor.email}.`;
    }
    await reload(banner, list);
  });
  card.appendChild(form);
  return card;
}
