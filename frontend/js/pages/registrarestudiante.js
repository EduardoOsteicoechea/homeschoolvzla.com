import { shellReady, firstStudentKey } from "/js/app.js?v=3";
import { routeStudentKey, routeSemester, syncStudentSelect } from "/js/lib/routes.js";
if (!(await shellReady)) await new Promise(() => {});
import { isPlatformAdmin } from "/js/lib/auth.js";
import { createCurriculumStudent } from "/js/lib/eoschool-curriculum-api.js";
import { apiFail, onAstroPageLoad, requireService, setHidden } from "/js/lib/productGate.js";
import { setBanner } from "/js/lib/page-loader.js";
onAstroPageLoad("eoschool-student-register", async () => {
  const root = document.querySelector("[data-register-student]");
  const banner = root?.querySelector("[data-banner]");
  const gate = root?.querySelector("[data-gate]");
  const form = root?.querySelector("[data-form]");
  const resultEl = root?.querySelector("[data-result]");
  if (banner instanceof HTMLElement) {
    banner.hidden = false;
    setBanner(banner, "Cargando\u2026");
  }
  const access = await requireService("homescool", { requireSubscription: true });
  if (!access.sessionOk || !access.access.allowed || !isPlatformAdmin()) {
    if (banner instanceof HTMLElement) {
      setBanner(banner, !access.sessionOk ? "Inicia sesión para continuar." : !isPlatformAdmin() ? "Solo el administrador registra estudiantes." : "Necesitas suscripción Homescool.");
    }
    setHidden(gate, false);
    setHidden(form, true);
    return;
  }
  setHidden(gate, true);
  setHidden(form, false);
  if (banner instanceof HTMLElement) banner.hidden = true;
  const photoInput = form?.querySelector("[data-photo-input]");
  const photoTrigger = form?.querySelector("[data-photo-trigger]");
  const photoPreview = form?.querySelector("[data-photo-preview]");
  const photoPlaceholder = form?.querySelector("[data-photo-placeholder]");
  let previewUrl = "";
  photoTrigger?.addEventListener("click", () => photoInput?.click());
  photoInput?.addEventListener("change", () => {
    const file = photoInput.files?.[0];
    if (!(file instanceof File) || !photoPreview) return;
    if (previewUrl) URL.revokeObjectURL(previewUrl);
    previewUrl = URL.createObjectURL(file);
    photoPreview.src = previewUrl;
    photoPreview.hidden = false;
    if (photoPlaceholder) photoPlaceholder.hidden = true;
  });
  form?.addEventListener("submit", async (event) => {
    event.preventDefault();
    const fd = new FormData(event.target);
    const photo = fd.get("photo");
    const res = await createCurriculumStudent({
      firstName: String(fd.get("firstName") || "").trim(),
      lastName: String(fd.get("lastName") || "").trim(),
      age: Number(fd.get("age") || 0),
      grade: String(fd.get("grade") || "").trim(),
      photo: photo instanceof File && photo.size > 0 ? photo : null
    });
    if (!res.ok) {
      apiFail(res.error, { requestId: res.requestId });
      return;
    }
    if (resultEl instanceof HTMLElement) {
      resultEl.hidden = false;
      resultEl.textContent = `Registrado: ${res.student.displayName} (${res.student.studentKey}).`;
    }
    window.location.href = `/app/gestionarestudiantes?studentKey=${encodeURIComponent(res.student.studentKey)}`;
  });
});
