import { shellReady } from "/js/app.js?v=3";
import { routeStudentKey, routeSemester, syncStudentSelect } from "/js/lib/routes.js";
if (!(await shellReady)) await new Promise(() => {});
import { currentSession, isPlatformAdmin, refreshAuthSession } from "/js/lib/auth.js";
import { fetchCurriculumProgress, fetchCurriculumStudents } from "/js/lib/eoschool-curriculum-api.js";
import { olivePendingItems } from "/js/lib/eoschool-olive-pending.js";
import { apiFail, onAstroPageLoad, requireService, setHidden } from "/js/lib/productGate.js";
import { setBanner } from "/js/lib/page-loader.js";
function paintPending(list, studentKey) {
  return fetchCurriculumProgress(studentKey).then((loaded) => {
    if (!loaded.ok) {
      apiFail("No se pudo leer lo cargado en eoschool.", { requestId: loaded.requestId });
      return;
    }
    const items = olivePendingItems(loaded.data);
    list.replaceChildren();
    for (const item of items) {
      const li = document.createElement("li");
      if (item.pending) li.className = "eoschool-pending";
      li.textContent = `${item.label}. ${item.detail}`;
      list.append(li);
    }
  });
}
onAstroPageLoad("eoschool-hub", async () => {
  const root = document.querySelector("[data-eoschool-hub]");
  const banner = root?.querySelector("[data-banner]");
  const gate = root?.querySelector("[data-gate]");
  const authed = root?.querySelector("[data-authed]");
  const tutorsCard = root?.querySelector("[data-admin-tutors]");
  const pendingList = root?.querySelector("[data-pending-list]");
  const pendingStudent = root?.querySelector("[data-pending-student]");
  if (banner instanceof HTMLElement) {
    banner.hidden = false;
    setBanner(banner, "Cargando\u2026");
  }
  const result = await requireService("homescool", { requireSubscription: true });
  await refreshAuthSession();
  if (!result.sessionOk || !result.access.allowed) {
    if (banner instanceof HTMLElement) {
      setBanner(banner, result.sessionOk ? "Necesitas suscripci\xF3n Homescool." : "Inicia sesi\xF3n para continuar.");
    }
    setHidden(gate, false);
    setHidden(authed, true);
  } else {
    if (banner instanceof HTMLElement) banner.hidden = true;
    setHidden(gate, true);
    setHidden(authed, false);
    setHidden(tutorsCard, !isPlatformAdmin());
    const role = currentSession()?.role || "";
    setHidden(root?.querySelector("[data-admin-register]"), role !== "admin");
    setHidden(root?.querySelector("[data-staff-students]"), role !== "tutor" && role !== "coordinator" && role !== "admin");
    if (pendingList && pendingStudent) {
      const students = await fetchCurriculumStudents();
      const rows = students.ok ? students.data.students : [];
      pendingStudent.replaceChildren();
      for (const student of rows) {
        const option = document.createElement("option");
        option.value = student.studentKey;
        option.textContent = student.displayName || student.studentKey;
        pendingStudent.append(option);
      }
      if (rows.length === 0) {
        const option = document.createElement("option");
        option.value = "elias-osteicoechea";
        option.textContent = "Estudiante";
        pendingStudent.append(option);
      }
      pendingStudent.addEventListener("change", () => {
        void paintPending(pendingList, pendingStudent.value).catch((err) => {
          apiFail(err instanceof Error ? err.message : "No se pudo leer lo cargado en eoschool.");
        });
      });
      try {
        await paintPending(pendingList, pendingStudent.value);
      } catch (err) {
        apiFail(err instanceof Error ? err.message : "No se pudo leer lo cargado en eoschool.");
      }
    }
  }
});
