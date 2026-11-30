import { shellReady, firstStudentKey } from "/js/app.js";
import { routeStudentKey, routeSemester, syncStudentSelect } from "/js/lib/routes.js";
if (!(await shellReady)) await new Promise(() => {});
import {
  fetchCurriculumPortfolioPreview,
  fetchCurriculumStudents
} from "/js/lib/eoschool-curriculum-api.js";
import { apiFail, onAstroPageLoad, requireService, setHidden } from "/js/lib/productGate.js";
onAstroPageLoad("eoschool-portfolio", async () => {
  const root = document.querySelector("[data-portfolio]");
  const banner = root?.querySelector("[data-banner]");
  const gate = root?.querySelector("[data-gate]");
  const authed = root?.querySelector("[data-authed]");
  const select = root?.querySelector("[data-student-select]");
  const statusEl = root?.querySelector("[data-status]");
  const frame = root?.querySelector("[data-pdf-frame]");
  const btn = root?.querySelector("[data-generate]");
  if (banner instanceof HTMLElement) {
    banner.hidden = false;
    banner.textContent = "Cargando\u2026";
  }
  const access = await requireService("homescool", { requireSubscription: true });
  if (!access.sessionOk || !access.access.allowed) {
    if (banner instanceof HTMLElement) {
      banner.textContent = access.sessionOk ? "Necesitas suscripci\xF3n Homescool." : "Inicia sesi\xF3n para continuar.";
    }
    setHidden(gate, false);
    setHidden(authed, true);
    return;
  }
  setHidden(gate, true);
  setHidden(authed, false);
  if (banner instanceof HTMLElement) banner.hidden = true;
  const studentsRes = await fetchCurriculumStudents();
  if (!studentsRes.ok) {
    apiFail("No se pudo cargar estudiantes.", { requestId: studentsRes.requestId });
  } else if (select) {
    select.replaceChildren();
    const qKey = routeStudentKey();
    for (const s of studentsRes.data.students) {
      const opt = document.createElement("option");
      opt.value = s.studentKey;
      opt.textContent = s.displayName;
      if (s.studentKey === qKey) opt.selected = true;
      select.append(opt);
    }
  }
  btn?.addEventListener("click", async () => {
    const studentKey = select?.value?.trim();
    if (!studentKey) {
      apiFail("Selecciona un estudiante.", { local: true });
      return;
    }
    if (statusEl instanceof HTMLElement) statusEl.textContent = "Generando PDF\u2026";
    const res = await fetchCurriculumPortfolioPreview(studentKey);
    if (!res.ok || !res.pdfBytes) {
      apiFail(res.error || "Error", { requestId: res.requestId });
      if (statusEl instanceof HTMLElement) statusEl.textContent = "";
      return;
    }
    const blob = new Blob([res.pdfBytes], { type: "application/pdf" });
    const url = URL.createObjectURL(blob);
    if (frame) {
      frame.src = url;
      frame.hidden = false;
    }
    if (statusEl instanceof HTMLElement) statusEl.textContent = "Listo.";
  });
});
