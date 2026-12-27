import { studentPath, routeSemester, routeStudentKey } from "/js/lib/routes.js";
import {
  fetchCurriculumPortfolioPreview,
  fetchCurriculumSemesterWorkPreview,
  fetchCurriculumStudents
} from "/js/lib/eoschool-curriculum-api.js";
import { showErrorModal } from "/js/lib/error-modal.js";
import { requireService, setHidden } from "/js/lib/productGate.js";
import { setBanner } from "/js/lib/page-loader.js";

let pickHost = null;
let pickButton = null;

function closePick() {
  if (pickHost) pickHost.hidden = true;
  if (pickButton) pickButton.setAttribute("aria-pressed", "false");
  pickButton = null;
}

function ensurePick() {
  if (pickHost) return pickHost;
  pickHost = document.createElement("div");
  pickHost.className = "sheet-pick";
  pickHost.hidden = true;
  pickHost.addEventListener("click", (event) => {
    if (event.target === pickHost) closePick();
  });
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape") closePick();
  });
  document.body.append(pickHost);
  return pickHost;
}

function openPick(button, title, options, current, onPick) {
  const host = ensurePick();
  closePick();
  pickButton = button;
  button.setAttribute("aria-pressed", "true");
  const dialog = document.createElement("div");
  dialog.className = "sheet-pick__dialog";
  dialog.setAttribute("role", "dialog");
  dialog.setAttribute("aria-modal", "true");
  dialog.setAttribute("aria-label", title);
  const heading = document.createElement("p");
  heading.className = "sheet-pick__title";
  heading.textContent = title;
  const list = document.createElement("div");
  list.className = "sheet-pick__options";
  for (const option of options) {
    const item = document.createElement("button");
    item.type = "button";
    item.textContent = option.label;
    item.setAttribute("aria-pressed", String(option.value === current));
    item.addEventListener("click", () => {
      closePick();
      onPick(option.value);
    });
    list.append(item);
  }
  if (!options.length) {
    const empty = document.createElement("p");
    empty.className = "hint";
    empty.textContent = "Sin estudiantes.";
    list.append(empty);
  }
  dialog.append(heading, list);
  host.replaceChildren(dialog);
  host.hidden = false;
  list.querySelector("button")?.focus();
}

function railButton(label, icon) {
  const button = document.createElement("button");
  button.type = "button";
  button.title = label;
  button.setAttribute("aria-label", label);
  button.setAttribute("aria-pressed", "false");
  const mark = document.createElement("span");
  mark.className = "material-symbols-outlined";
  mark.setAttribute("aria-hidden", "true");
  mark.textContent = icon;
  button.append(mark);
  return button;
}

function downloadPdf(bytes, name) {
  const url = URL.createObjectURL(new Blob([bytes], { type: "application/pdf" }));
  const link = document.createElement("a");
  link.href = url;
  link.download = name;
  document.body.append(link);
  link.click();
  link.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 2000);
}

function fail(message, requestId) {
  showErrorModal({
    message: message || "No se pudo armar el PDF.",
    requestId: requestId || "",
    local: true
  });
}

export async function mountSheetPreview(root) {
  const banner = root?.querySelector("[data-banner]");
  const gate = root?.querySelector("[data-gate]");
  const frame = root?.querySelector("[data-pdf-frame]");
  if (banner instanceof HTMLElement) setBanner(banner, "Cargando…");
  const access = await requireService("homescool", { requireSubscription: true });
  if (!access.sessionOk || !access.access.allowed) {
    if (banner instanceof HTMLElement) {
      setBanner(banner, access.sessionOk ? "Necesitas suscripción Homescool." : "Inicia sesión para continuar.");
    }
    setHidden(gate, false);
    return;
  }
  setHidden(gate, true);
  const kind = root?.dataset.sheetKind === "work" ? "work" : "portfolio";
  const studentKey = routeStudentKey();
  const semester = routeSemester();
  const fileName = `${kind === "work" ? "trabajo-semestral" : "portafolio"}-${studentKey}-semestre-${semester}.pdf`;
  const fetchPdf = kind === "work" ? fetchCurriculumSemesterWorkPreview : fetchCurriculumPortfolioPreview;
  let students = [];
  try {
    const studentsRes = await fetchCurriculumStudents();
    students = studentsRes.ok ? studentsRes.data.students || [] : [];
    if (!studentsRes.ok) fail("No se pudo cargar estudiantes.", studentsRes.requestId);
  } catch (err) {
    fail(err instanceof Error ? err.message : "No se pudo cargar estudiantes.");
  }

  let shownURL = "";
  let ready = null;
  let job = null;

  function showPdf(bytes) {
    if (shownURL) URL.revokeObjectURL(shownURL);
    shownURL = URL.createObjectURL(new Blob([bytes], { type: "application/pdf" }));
    if (frame) {
      frame.hidden = false;
      frame.src = shownURL;
    }
    if (banner instanceof HTMLElement) banner.hidden = true;
  }

  function loadPreview() {
    ready = null;
    if (frame) frame.hidden = true;
    if (banner instanceof HTMLElement) {
      banner.hidden = false;
      setBanner(banner, "Cargando…");
    }
    const current = fetchPdf(studentKey, semester);
    job = current;
    current.then((res) => {
      if (job !== current) return;
      job = null;
      if (!res.ok || !res.pdfBytes) {
        if (banner instanceof HTMLElement) setBanner(banner, res.error || "No se pudo armar el PDF.");
        fail(res.error, res.requestId);
        return;
      }
      ready = res.pdfBytes;
      showPdf(res.pdfBytes);
    }).catch((err) => {
      if (job !== current) return;
      job = null;
      const message = err instanceof Error ? err.message : "No se pudo armar el PDF.";
      if (banner instanceof HTMLElement) setBanner(banner, message);
      fail(message);
    });
    return current;
  }

  async function printPdf() {
    if (!ready) {
      const pending = job || loadPreview();
      try {
        await pending;
      } catch {
        return;
      }
    }
    if (!ready) return;
    downloadPdf(ready, fileName);
  }

  function go(nextKey, nextSemester) {
    const next = studentPath(nextKey, [String(nextSemester)]);
    if (next !== location.pathname) location.assign(next);
  }

  const semesterButton = railButton("Semestre", "calendar_month");
  semesterButton.addEventListener("click", () => {
    openPick(semesterButton, "Semestre", [
      { value: "1", label: "1.er semestre" },
      { value: "2", label: "2.º semestre" }
    ], String(semester), (value) => go(studentKey, value));
  });
  const kidButton = railButton("Niño", "person");
  kidButton.addEventListener("click", () => {
    openPick(
      kidButton,
      "Niño",
      students.map((student) => ({
        value: student.studentKey,
        label: student.displayName || student.studentKey
      })),
      studentKey,
      (value) => go(value, semester)
    );
  });
  const printButton = railButton("Imprimir", "print");
  printButton.addEventListener("click", () => {
    void printPdf();
  });
  document.querySelector("[data-site-rail-tools]")?.replaceChildren(semesterButton, kidButton, printButton);
  if (!studentKey) {
    if (banner instanceof HTMLElement) setBanner(banner, "Elige un estudiante.");
    return;
  }
  loadPreview();
}
