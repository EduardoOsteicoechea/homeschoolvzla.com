import { shellReady, firstStudentKey } from "/js/app.js";
import { routeStudentKey, routeSemester, syncStudentSelect } from "/js/lib/routes.js";
if (!(await shellReady)) await new Promise(() => {});
import {
  fetchCurriculumProgress,
  fetchCurriculumStudents,
  putCurriculumSemesterWorks
} from "/js/lib/eoschool-curriculum-api.js";
import { apiFail, onAstroPageLoad, requireService, setHidden } from "/js/lib/productGate.js";
onAstroPageLoad("eoschool-proyecto-semestral", async () => {
  const root = document.querySelector("[data-proyecto-semestral]");
  const banner = root?.querySelector("[data-banner]");
  const gate = root?.querySelector("[data-gate]");
  const authed = root?.querySelector("[data-authed]");
  const select = root?.querySelector("[data-student-select]");
  const statusEl = root?.querySelector("[data-status]");
  if (banner instanceof HTMLElement) banner.textContent = "Cargando\u2026";
  const result = await requireService("homescool", { requireSubscription: true });
  if (!result.sessionOk || !result.access.allowed) {
    if (banner instanceof HTMLElement) {
      banner.textContent = result.sessionOk ? "Necesitas suscripci\xF3n Homescool." : "Inicia sesi\xF3n para continuar.";
    }
    setHidden(gate, false);
    setHidden(authed, true);
    return;
  }
  if (banner instanceof HTMLElement) banner.hidden = true;
  setHidden(gate, true);
  setHidden(authed, false);
  if (!select || !root) return;
  const students = await fetchCurriculumStudents();
  const list = students.ok ? students.data.students : [];
  select.replaceChildren();
  for (const student of list) {
    const option = document.createElement("option");
    option.value = student.studentKey;
    option.textContent = student.displayName || student.studentKey;
    select.append(option);
  }
  syncStudentSelect(select);
  const semester = routeSemester();
  const input = root.querySelector("[data-sem]");
  let otherUrl = "";
  async function load() {
    const loaded = await fetchCurriculumProgress(select.value);
    if (!loaded.ok) {
      apiFail("No se pudieron leer los trabajos.", { requestId: loaded.requestId });
      return;
    }
    const works = loaded.data.semesterWorks ?? [];
    const other = semester === 1 ? 2 : 1;
    if (input) input.value = works.find((work) => work.semester === semester)?.driveUrl ?? "";
    otherUrl = works.find((work) => work.semester === other)?.driveUrl ?? "";
  }
  select.addEventListener("change", () => {
    void load().catch((err) => {
      apiFail(err instanceof Error ? err.message : "No se pudieron leer los trabajos.");
    });
  });
  root.querySelector("[data-save]")?.addEventListener("click", () => {
    const mine = input?.value.trim() ?? "";
    const works = [
      { semester, driveUrl: mine },
      { semester: semester === 1 ? 2 : 1, driveUrl: otherUrl }
    ].filter((work) => work.driveUrl !== "");
    void putCurriculumSemesterWorks({ studentKey: select.value, works }).then(() => {
      if (statusEl) statusEl.textContent = mine ? "Enlace guardado." : "Sin enlace. Este trabajo queda pendiente.";
    }).catch((err) => {
      const requestId = err && typeof err === "object" && "requestId" in err ? String(err.requestId ?? "") : "";
      apiFail(err instanceof Error ? err.message : "No se pudieron guardar los enlaces.", { requestId });
    });
  });
  if (select.value) await load();
});

if (routeSemester() === 2) {
  const swaps = [["Trabajo semestral 1", "Trabajo semestral 2"], ["El primer semestre", "El segundo semestre"], ["1.er semestre", "2.º semestre"]];
  document.title = "Trabajo semestral 2";
  document.querySelector("[data-proyecto-semestral]")?.setAttribute("data-semester", "2");
  const walker = document.createTreeWalker(document.querySelector("main"), NodeFilter.SHOW_TEXT);
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    for (const [from, to] of swaps) node.nodeValue = node.nodeValue.replace(from, to);
  }
}
